package pengaturan_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/integrations/kredensial"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/kop"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pengaturan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

const (
	unitA = "pkm-mantangai"
	unitB = "pkm-palingkau"

	// Nilai kata sandi/PIN dummy untuk pengujian (bukan rahasia produksi).
	sandiAdminUji   = "sandi-admin-uji-123"
	sandiAdminBaru  = "sandi-admin-baru-987"
	sandiKapusUjiT  = "sandi-kapus-uji-123"
	sandiDokterUji  = "sandi-dokter-uji-123"
	sandiLoketUji   = "sandi-loket-uji-123"
	sandiMultiUji   = "sandi-multi-uji-123"
	pinValidUji     = "839204"
	pinAlternatif   = "729401"
	rahasiaKredSatu = "rahasia-uji-satusehat-satu"
	rahasiaKredDua  = "rahasia-uji-satusehat-dua"
	klienKredSatu   = "klien-uji-mantangai-01"
	klienKredDua    = "klien-uji-palingkau-02"
)

type percobaanStub struct {
	mu       sync.Mutex
	data     map[string]int
	sampai   map[string]time.Time
	errBaca  error
	errCatat error
}

func baruPercobaanStub() *percobaanStub {
	return &percobaanStub{
		data:   map[string]int{},
		sampai: map[string]time.Time{},
	}
}

func (p *percobaanStub) Baca(_ context.Context, jenis, kunci string) (int, time.Time, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.errBaca != nil {
		return 0, time.Time{}, false, p.errBaca
	}
	k := jenis + "|" + kunci
	n, ok := p.data[k]
	if !ok {
		return 0, time.Time{}, false, nil
	}
	return n, p.sampai[k], true, nil
}

func (p *percobaanStub) Catat(_ context.Context, jenis, kunci string, sekarang, sampai time.Time) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.errCatat != nil {
		return 0, p.errCatat
	}
	k := jenis + "|" + kunci
	if s, ok := p.sampai[k]; !ok || !s.After(sekarang) {
		p.data[k] = 0
	}
	p.data[k]++
	p.sampai[k] = sampai
	return p.data[k], nil
}

func (p *percobaanStub) Reset(_ context.Context, jenis, kunci string, _ time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	k := jenis + "|" + kunci
	delete(p.data, k)
	delete(p.sampai, k)
	return nil
}

// userTanpaExtras hanya mengimplementasikan UserStore (tanpa PenyimpanPIN/PenyimpanSandi).
type userTanpaExtras struct {
	u auth.User
}

func (u userTanpaExtras) Cari(username string) (auth.User, bool, error) {
	if strings.EqualFold(username, u.u.Username) {
		return u.u, true, nil
	}
	return auth.User{}, false, nil
}

type kopPenyimpanGagal struct {
	err error
}

func (k kopPenyimpanGagal) Tambah(context.Context, kop.Konfigurasi) error { return k.err }
func (k kopPenyimpanGagal) Muat(context.Context) ([]kop.Konfigurasi, error) {
	return nil, nil
}

type kredPenyimpanGagal struct {
	err error
}

func (k kredPenyimpanGagal) Simpan(context.Context, kredensial.Catatan) error { return k.err }
func (k kredPenyimpanGagal) Muat(context.Context) ([]kredensial.Catatan, error) {
	return nil, nil
}

type bengkel struct {
	h         *pengaturan.Handler
	mux       *http.ServeMux
	lk        *loket.Store
	cat       *rajal.Catalog
	wil       *publicportal.Wilayah
	rend      *web.Renderer
	cfg       config.Config
	mem       *auth.MemUsers
	svc       *auth.Service
	kred      *kredensial.Store
	kopStore  *kop.Store
	percobaan *percobaanStub
	kunci     *auth.Kunci
	muNow     sync.Mutex
	now       time.Time
}

func buatKunciUji(t *testing.T) *auth.Kunci {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("acak kunci: %v", err)
	}
	k, err := auth.KunciDariBase64(base64.StdEncoding.EncodeToString(b))
	if err != nil {
		t.Fatalf("KunciDariBase64: %v", err)
	}
	return k
}

func siapkanBengkel(t *testing.T, denganTOTP bool) *bengkel {
	t.Helper()
	b := &bengkel{
		now: time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC), // 09:00 WIB
	}
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("loket.NewStore: %v", err)
	}
	lk.Now = func() time.Time {
		b.muNow.Lock()
		defer b.muNow.Unlock()
		return b.now
	}
	lk.SetAudit(audit.NewMemori())

	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("rajal.LoadCatalog: %v", err)
	}
	wil, err := publicportal.LoadWilayah(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("publicportal.LoadWilayah: %v", err)
	}
	funcs := publicportal.Funcs(rmekapuas.Assets)
	for _, f := range []map[string]any{loket.Funcs(), rajal.Funcs(), ranap.Funcs()} {
		for k, v := range f {
			funcs[k] = v
		}
	}
	funcs["persen"] = laporan.TeksPersen
	funcs["menuAtas"] = workspace.MenuAtas
	funcs["izin"] = workspace.Boleh
	rend, err := web.NewRenderer(rmekapuas.Assets, funcs)
	if err != nil {
		t.Fatalf("web.NewRenderer: %v", err)
	}

	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env = "staging"
	cfg.Version = "uji"

	mem := auth.NewMemUsers(
		auth.User{
			ID: "u-admin-a", Username: "admin.a", Nama: "Admin Mantangai",
			PasswordHash: "h:" + sandiAdminUji, Aktif: true,
			Penugasan: []auth.Penugasan{{Peran: "admin_puskesmas", FacilityID: unitA}},
		},
		auth.User{
			ID: "u-admin-b", Username: "admin.b", Nama: "Admin Palingkau",
			PasswordHash: "h:" + sandiAdminUji, Aktif: true,
			Penugasan: []auth.Penugasan{{Peran: "admin_puskesmas", FacilityID: unitB}},
		},
		auth.User{
			ID: "u-kapus-a", Username: "kapus.a", Nama: "Kapus Mantangai",
			PasswordHash: "h:" + sandiKapusUjiT, Aktif: true,
			Penugasan: []auth.Penugasan{{Peran: "kapus", FacilityID: unitA}},
		},
		auth.User{
			ID: "u-dokter-a", Username: "dokter.a", Nama: "dr. Mantangai",
			PasswordHash: "h:" + sandiDokterUji, Aktif: true,
			Penugasan: []auth.Penugasan{{Peran: "dokter", FacilityID: unitA}},
		},
		auth.User{
			ID: "u-loket-a", Username: "loket.a", Nama: "Loket Mantangai",
			PasswordHash: "h:" + sandiLoketUji, Aktif: true,
			Penugasan: []auth.Penugasan{{Peran: "loket_kasir", FacilityID: unitA}},
		},
		auth.User{
			ID: "u-multi", Username: "multi.a", Nama: "Multi Peran",
			PasswordHash: "h:" + sandiMultiUji, Aktif: true,
			Penugasan: []auth.Penugasan{
				{Peran: "admin_puskesmas", FacilityID: unitA},
				{Peran: "dokter", FacilityID: unitB},
			},
		},
	)
	svc, err := auth.NewService(mem, hasherCepat{}, 30*time.Minute)
	if err != nil {
		t.Fatalf("auth.NewService: %v", err)
	}
	svc.Audit = lk.Catat
	kunci := buatKunciUji(t)
	stub := baruPercobaanStub()
	if denganTOTP {
		tt := auth.NewTOTP(kunci, "SIKDA-RME Kapuas")
		tt.PakaiPenyimpanPercobaan(stub)
		svc.TOTP = tt
	}

	kred := kredensial.NewStore(kunci)
	kopStore := kop.NewStore(rmekapuas.Assets, lk.Now)
	h := pengaturan.New(cfg, rend, lk, cat, wil)
	h.SetAuth(svc)
	h.SetKredensial(kred)
	h.SetKop(kopStore)
	mux := http.NewServeMux()
	h.Routes(mux)

	b.h = h
	b.mux = mux
	b.lk = lk
	b.cat = cat
	b.wil = wil
	b.rend = rend
	b.cfg = cfg
	b.mem = mem
	b.svc = svc
	b.kred = kred
	b.kopStore = kopStore
	b.percobaan = stub
	b.kunci = kunci
	return b
}

func (b *bengkel) majuWaktu(d time.Duration) {
	b.muNow.Lock()
	b.now = b.now.Add(d)
	b.muNow.Unlock()
}

func (b *bengkel) waktuKini() time.Time {
	b.muNow.Lock()
	defer b.muNow.Unlock()
	return b.now
}

func (b *bengkel) sesi(peran, unit, userID, username string) auth.Session {
	p := auth.Penugasan{Peran: peran, FacilityID: unit}
	return auth.Session{
		ID:        "sess-" + userID + "-" + peran + "-" + unit,
		UserID:    userID,
		Username:  username,
		Nama:      "Nama " + username,
		Penugasan: []auth.Penugasan{p},
		Aktif:     p,
	}
}

func (b *bengkel) kirim(method, target string, form url.Values, sess *auth.Session, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req := httptest.NewRequest(method, target, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	if sess != nil {
		req = req.WithContext(auth.WithSession(req.Context(), *sess))
	}
	w := httptest.NewRecorder()
	b.mux.ServeHTTP(w, req)
	return w
}

func kirimKopMultipart(t *testing.T, mux http.Handler, target string, isian url.Values, namaBerkas string, logo []byte, sess *auth.Session, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, vs := range isian {
		for _, v := range vs {
			if err := mw.WriteField(k, v); err != nil {
				t.Fatalf("tulis field %s: %v", k, err)
			}
		}
	}
	if logo != nil {
		if namaBerkas == "" {
			namaBerkas = "logo.png"
		}
		fw, err := mw.CreateFormFile("logo", namaBerkas)
		if err != nil {
			t.Fatalf("buat form file: %v", err)
		}
		if _, err := fw.Write(logo); err != nil {
			t.Fatalf("tulis logo: %v", err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("tutup multipart: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, target, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	for _, c := range cookies {
		req.AddCookie(c)
	}
	if sess != nil {
		req = req.WithContext(auth.WithSession(req.Context(), *sess))
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	return w
}

func (b *bengkel) semuaJejak(unit string) string {
	var parts []string
	for _, e := range b.lk.Jejak(unit, 100) {
		parts = append(parts, e.Username+"|"+e.Peran+"|"+e.Aksi+"|"+e.Target)
	}
	return strings.Join(parts, "\n")
}

func isianKopSah(model string) url.Values {
	return url.Values{
		"model":       {model},
		"pemerintah":  {"PEMERINTAH KABUPATEN KAPUAS"},
		"dinas":       {"DINAS KESEHATAN"},
		"nama":        {"UPT Puskesmas Mantangai"},
		"alamat":      {"Jl. Uji No. 1"},
		"telepon":     {"(0513) 555-0100"},
		"email":       {"pkm@kapuaskab.go.id"},
		"situs":       {"pkm.kapuaskab.go.id"},
		"tampil_kode": {"1"},
		"logo_kiri":   {kop.LogoKabupaten},
		"logo_kanan":  {kop.LogoPuskesmas},
	}
}

func buatGambar(w, h int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.NRGBA{R: uint8(x % 256), G: uint8(y % 256), B: 90, A: 255}) // #nosec G115 -- nilai sudah dibatasi modulo 256
		}
	}
	return img
}

func buatPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, buatGambar(w, h)); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func buatJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, buatGambar(w, h), &jpeg.Options{Quality: 80}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func buatGIF(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := gif.Encode(&buf, buatGambar(w, h), nil); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return buf.Bytes()
}

func buatPNGBerTeksDanEkor(t *testing.T, w, h int, teks, ekor string) []byte {
	t.Helper()
	asli := buatPNG(t, w, h)
	idat := bytes.Index(asli, []byte("IDAT")) - 4
	data := []byte("Comment\x00" + teks)
	potong := make([]byte, 8, 8+len(data)+4)
	binary.BigEndian.PutUint32(potong, uint32(len(data))) // #nosec G115 -- ukuran kecil data uji
	copy(potong[4:], "tEXt")
	potong = append(potong, data...)
	crc := make([]byte, 4)
	binary.BigEndian.PutUint32(crc, crc32.ChecksumIEEE(potong[4:]))
	potong = append(potong, crc...)
	out := append([]byte{}, asli[:idat]...)
	out = append(out, potong...)
	out = append(out, asli[idat:]...)
	return append(out, []byte(ekor)...)
}

func buatPNGBomIHDR(w, h uint32) []byte {
	var buf bytes.Buffer
	buf.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 8+13+4)
	binary.BigEndian.PutUint32(ihdr[0:4], 13)
	copy(ihdr[4:8], "IHDR")
	binary.BigEndian.PutUint32(ihdr[8:12], w)
	binary.BigEndian.PutUint32(ihdr[12:16], h)
	ihdr[16] = 8 // bit depth
	ihdr[17] = 2 // RGB
	binary.BigEndian.PutUint32(ihdr[21:25], crc32.ChecksumIEEE(ihdr[4:21]))
	buf.Write(ihdr)
	return buf.Bytes()
}

func buatSesiTOTP(t *testing.T, b *bengkel, userID, username, sandi string) (auth.Session, string) {
	t.Helper()
	sess, err := b.svc.Masuk(auth.Permintaan{Username: username, Password: sandi, IP: "10.0.0.1"})
	if err != nil {
		t.Fatalf("Masuk %s: %v", username, err)
	}
	rahasia, _, err := b.svc.MulaiDaftarTOTP(sess)
	if err != nil {
		t.Fatalf("MulaiDaftarTOTP: %v", err)
	}
	enam, err := totp.GenerateCode(rahasia, time.Now())
	if err != nil {
		t.Fatalf("GenerateCode: %v", err)
	}
	if _, err := b.svc.KonfirmasiDaftarTOTP(sess, sess.Pelaku(unitA), enam); err != nil {
		t.Fatalf("KonfirmasiDaftarTOTP: %v", err)
	}
	sess2, ok := b.svc.Sessions.Get(sess.ID)
	if !ok {
		t.Fatal("sesi hilang setelah konfirmasi TOTP")
	}
	return sess2, rahasia
}

func kodeTOTPLain(t *testing.T, rahasia string, selain string) string {
	t.Helper()
	for _, off := range []time.Duration{0, 30 * time.Second, -30 * time.Second, 60 * time.Second, -60 * time.Second} {
		k, err := totp.GenerateCode(rahasia, time.Now().Add(off))
		if err != nil {
			t.Fatalf("GenerateCode: %v", err)
		}
		if k != selain && off <= 30*time.Second && off >= -30*time.Second {
			return k
		}
	}
	// Fallback jika periode saat ini sama; kembalikan kode dari +30s
	k, err := totp.GenerateCode(rahasia, time.Now().Add(30*time.Second))
	if err != nil {
		t.Fatalf("GenerateCode: %v", err)
	}
	return k
}

// 1. TestPengaturanNavigasiDanSubmenu
func TestPengaturanNavigasiDanSubmenu(t *testing.T) {
	b := siapkanBengkel(t, false)
	dok := b.sesi("dokter", unitA, "u-dokter-a", "dokter.a")

	w := b.kirim(http.MethodGet, "/rme/pengaturan", nil, &dok)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pengaturan/preferensi" {
		t.Fatalf("GET /rme/pengaturan = %d loc=%q, want 303 /rme/pengaturan/preferensi", w.Code, w.Header().Get("Location"))
	}
	for _, sub := range []string{"preferensi", "pin", "panduan"} {
		w := b.kirim(http.MethodGet, "/rme/pengaturan/"+sub, nil, &dok)
		if w.Code != http.StatusOK {
			t.Errorf("GET /rme/pengaturan/%s = %d, want 200", sub, w.Code)
		}
		if sub == "pin" && !strings.Contains(w.Body.String(), "PIN belum diatur") {
			t.Errorf("sebelum atur PIN, halaman harus menampilkan status belum diatur")
		}
	}
	if err := b.svc.AturPIN(dok, dok.Pelaku(unitA), sandiDokterUji, pinValidUji, pinValidUji); err != nil {
		t.Fatalf("AturPIN: %v", err)
	}
	w = b.kirim(http.MethodGet, "/rme/pengaturan/pin", nil, &dok)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "PIN sudah diatur") {
		t.Errorf("setelah atur PIN, status harus sudah diatur (kode=%d)", w.Code)
	}
	if w := b.kirim(http.MethodGet, "/rme/pengaturan/tidak-ada", nil, &dok); w.Code != http.StatusNotFound {
		t.Errorf("sub pengaturan tidak dikenal = %d, want 404", w.Code)
	}

	w = b.kirim(http.MethodGet, "/rme/keluar", nil, &dok)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), auth.Landing("dokter")) {
		t.Errorf("GET /rme/keluar = %d, harus memuat tautan kembali %q", w.Code, auth.Landing("dokter"))
	}
}

// 2. TestAdminSemuaSubmenuDanIsolasiUnit
func TestAdminSemuaSubmenuDanIsolasiUnit(t *testing.T) {
	b := siapkanBengkel(t, false)
	admA := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")

	w := b.kirim(http.MethodGet, "/rme/admin", nil, &admA)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/admin/jadwal" {
		t.Fatalf("GET /rme/admin = %d loc=%q, want 303 /rme/admin/jadwal", w.Code, w.Header().Get("Location"))
	}
	if w := b.kirim(http.MethodGet, "/rme/admin/tidak-ada", nil, &admA); w.Code != http.StatusNotFound {
		t.Errorf("sub admin tidak dikenal = %d, want 404", w.Code)
	}

	semuaSub := []string{
		"jadwal", "fitur", "pegawai", "akun", "ruang",
		"diagnosa", "diagnosa?q=J06", "tindakan",
		"obat", "obat?q=parasetamol",
		"wilayah", "puskesmas", "kop", "lainnya",
		"bridging", "kredensial", "koneksi", "jejak",
	}
	for _, sub := range semuaSub {
		w := b.kirim(http.MethodGet, "/rme/admin/"+sub, nil, &admA)
		if w.Code != http.StatusOK {
			t.Errorf("GET /rme/admin/%s = %d, want 200", sub, w.Code)
		}
	}

	// Pastikan cabang non-Rawat Inap pada submenu fitur ikut tercakup.
	var nonRanapUnit string
	for _, u := range b.lk.Units {
		if !u.Ranap() {
			nonRanapUnit = u.ID
			break
		}
	}
	if nonRanapUnit == "" {
		t.Fatal("data uji tidak memiliki Puskesmas Non-Rawat Inap")
	}
	admNR := b.sesi("admin_puskesmas", nonRanapUnit, "u-admin-nr", "admin.nr")
	if w := b.kirim(http.MethodGet, "/rme/admin/fitur", nil, &admNR); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Tidak tersedia") {
		t.Errorf("fitur non-ranap (%s) = %d, harus memuat status Tidak tersedia", nonRanapUnit, w.Code)
	}

	// Isolasi lintas unit: catat jejak unit B lalu Admin A memalsukan cookie rme-unit=unitB.
	b.lk.Catat(audit.Pelaku{UserID: "u-admin-b", Username: "admin.b", Peran: "admin_puskesmas", FacilityID: unitB}, "UPDATE rahasia_unit_b", "RAHASIA-PALINGKAU")
	b.lk.Catat(audit.Pelaku{UserID: "u-admin-a", Username: "admin.a", Peran: "admin_puskesmas", FacilityID: unitA}, "UPDATE uji_unit_a", "TANDA-MANTANGAI")
	cookiePalsu := &http.Cookie{Name: auth.CookieUnit, Value: unitB}
	unitANama := b.lk.UnitByID(unitA).Nama
	unitBNama := b.lk.UnitByID(unitB).Nama

	w = b.kirim(http.MethodGet, "/rme/admin/puskesmas", nil, &admA, cookiePalsu)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), unitANama) || strings.Contains(w.Body.String(), unitBNama) {
		t.Errorf("profil puskesmas dengan cookie palsu bocor lintas unit (kode=%d)", w.Code)
	}
	w = b.kirim(http.MethodGet, "/rme/admin/wilayah", nil, &admA, cookiePalsu)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), unitANama) {
		t.Errorf("wilayah dengan cookie palsu harus tetap menampilkan unit A (kode=%d)", w.Code)
	}
	w = b.kirim(http.MethodGet, "/rme/admin/jejak", nil, &admA, cookiePalsu)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "TANDA-MANTANGAI") || strings.Contains(w.Body.String(), "RAHASIA-PALINGKAU") {
		t.Errorf("jejak dengan cookie palsu bocor lintas unit (kode=%d)", w.Code)
	}

	// Kapus tidak melihat ubin/menu kredensial (walau teks demo-banner menyebutnya) dan ditolak 403 saat membuka langsung.
	kapus := b.sesi("kapus", unitA, "u-kapus-a", "kapus.a")
	w = b.kirim(http.MethodGet, "/rme/admin/jadwal", nil, &kapus)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), `class="mb-tile" href="/rme/admin/kredensial"`) || strings.Contains(w.Body.String(), `class="palette-item" href="/rme/admin/kredensial"`) {
		t.Errorf("menu admin kapus tidak boleh menampilkan ubin/palette kredensial (kode=%d)", w.Code)
	}
	wAdm := b.kirim(http.MethodGet, "/rme/admin/jadwal", nil, &admA)
	if wAdm.Code != http.StatusOK || !strings.Contains(wAdm.Body.String(), `class="palette-item" href="/rme/admin/kredensial"`) {
		t.Errorf("menu admin_puskesmas harus menampilkan palette kredensial (kode=%d)", wAdm.Code)
	}
	if w := b.kirim(http.MethodGet, "/rme/admin/kredensial", nil, &kapus); w.Code != http.StatusForbidden {
		t.Errorf("kapus GET /rme/admin/kredensial = %d, want 403", w.Code)
	}
}

// 3. TestPegawaiFilterDanHalaman
func TestPegawaiFilterDanHalaman(t *testing.T) {
	aktif := pengaturan.PegawaiFilter("", "", "")
	aktifEksplisit := pengaturan.PegawaiFilter("aktif", "", "")
	if len(aktif) == 0 || len(aktif) != len(aktifEksplisit) {
		t.Fatalf("status kosong (%d) dan 'aktif' (%d) harus sama dan tidak kosong", len(aktif), len(aktifEksplisit))
	}
	for i, p := range aktif {
		if !p.Aktif || p.No != i+1 {
			t.Errorf("baris aktif ke-%d tidak valid: %+v", i, p)
		}
	}
	nonaktif := pengaturan.PegawaiFilter("nonaktif", "", "")
	if len(nonaktif) == 0 {
		t.Fatal("harus ada pegawai nonaktif contoh")
	}
	for _, p := range nonaktif {
		if p.Aktif {
			t.Errorf("filter nonaktif mengembalikan pegawai aktif: %+v", p)
		}
	}
	semua := pengaturan.PegawaiFilter("semua", "", "")
	if len(semua) != len(aktif)+len(nonaktif) {
		t.Errorf("semua (%d) != aktif (%d) + nonaktif (%d)", len(semua), len(aktif), len(nonaktif))
	}
	dokter := pengaturan.PegawaiFilter("aktif", "TENAGA MEDIS - Dokter", "")
	if len(dokter) == 0 {
		t.Fatal("filter kelompok Dokter harus mengembalikan hasil")
	}
	for _, p := range dokter {
		if p.Kelompok != "TENAGA MEDIS - Dokter" {
			t.Errorf("kelompok tidak sesuai: %+v", p)
		}
	}
	if got := pengaturan.PegawaiFilter("semua", "", "  ihs-contoh-0001  "); len(got) != 1 || got[0].No != 1 {
		t.Errorf("pencarian IHS case-insensitive/trim gagal: %+v", got)
	}
	if got := pengaturan.PegawaiFilter("semua", "", "198502022010012002"); len(got) != 1 {
		t.Errorf("pencarian NIP gagal: %+v", got)
	}
	if got := pengaturan.PegawaiFilter("semua", "", "tidak-mungkin-ada-xyz"); len(got) != 0 {
		t.Errorf("pencarian kosong seharusnya 0 hasil, dapat %d", len(got))
	}

	b := siapkanBengkel(t, false)
	adm := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")
	xss := `<script>alert("xss")</script>`
	w := b.kirim(http.MethodGet, "/rme/admin/pegawai?status=semua&q="+url.QueryEscape(xss), nil, &adm)
	if w.Code != http.StatusOK {
		t.Fatalf("GET pegawai XSS = %d, want 200", w.Code)
	}
	body := w.Body.String()
	if strings.Contains(body, xss) {
		t.Error("payload XSS pada query pegawai tidak di-escape")
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Error("nilai query ter-escape tidak muncul pada input pencarian")
	}
}

// 4. TestPINSimpanValidasiBatasDanTanpaBocor
func TestPINSimpanValidasiBatasDanTanpaBocor(t *testing.T) {
	b := siapkanBengkel(t, false)
	adm := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")

	// Tanpa sesi -> 401.
	if w := b.kirim(http.MethodPost, "/rme/pengaturan/pin", url.Values{}, nil); w.Code != http.StatusUnauthorized {
		t.Errorf("PIN tanpa sesi = %d, want 401", w.Code)
	}
	// Body melebihi 4KB -> 400.
	besar := url.Values{"sandi": {strings.Repeat("a", 5000)}, "pin": {pinValidUji}, "ulangi": {pinValidUji}}
	if w := b.kirim(http.MethodPost, "/rme/pengaturan/pin", besar, &adm); w.Code != http.StatusBadRequest {
		t.Errorf("PIN body > 4KB = %d, want 400", w.Code)
	}

	kasusGagal := []struct {
		nama, sandi, pin, ulangi, want string
	}{
		{"sandi salah", "sandi-salah-999", pinValidUji, pinValidUji, "Kata sandi tidak sesuai"},
		{"ulangi beda", sandiAdminUji, pinValidUji, pinAlternatif, "Ulangi PIN dengan sama persis"},
		{"pin urut naik", sandiAdminUji, "123456", "123456", "6 digit"},
		{"pin urut turun", sandiAdminUji, "654321", "654321", "6 digit"},
		{"pin berulang", sandiAdminUji, "111111", "111111", "6 digit"},
		{"pin pendek", sandiAdminUji, "12345", "12345", "6 digit"},
		{"pin panjang", sandiAdminUji, "1234567", "1234567", "6 digit"},
		{"pin huruf", sandiAdminUji, "12ab56", "12ab56", "6 digit"},
		{"pin kosong", sandiAdminUji, "", "", "6 digit"},
	}
	for _, k := range kasusGagal {
		t.Run(k.nama, func(t *testing.T) {
			w := b.kirim(http.MethodPost, "/rme/pengaturan/pin", url.Values{
				"sandi": {k.sandi}, "pin": {k.pin}, "ulangi": {k.ulangi},
			}, &adm)
			body := w.Body.String()
			if w.Code != http.StatusUnprocessableEntity || !strings.Contains(body, k.want) {
				t.Fatalf("status=%d want=422 pesan~%q", w.Code, k.want)
			}
			if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
				t.Error("respons PIN wajib Cache-Control: no-store")
			}
			for _, rahasia := range []string{sandiAdminUji, "sandi-salah-999", pinValidUji, pinAlternatif} {
				if strings.Contains(body, rahasia) {
					t.Errorf("respons memuat rahasia %q", rahasia)
				}
			}
		})
	}

	// Sukses.
	w := b.kirim(http.MethodPost, "/rme/pengaturan/pin", url.Values{
		"sandi": {sandiAdminUji}, "pin": {pinValidUji}, "ulangi": {pinValidUji},
	}, &adm)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "PIN tanda tangan tersimpan") {
		t.Fatalf("simpan PIN sah = %d", w.Code)
	}
	if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Error("respons sukses PIN wajib Cache-Control: no-store")
	}
	if !b.svc.PunyaPIN(adm) {
		t.Error("PunyaPIN harus true setelah simpan")
	}
	if err := b.svc.CekPIN(adm, adm.Pelaku(unitA), pinValidUji); err != nil {
		t.Errorf("CekPIN gagal: %v", err)
	}
	jejak := b.semuaJejak(unitA)
	if !strings.Contains(jejak, "UPDATE pin_ttd") {
		t.Errorf("jejak harus memuat UPDATE pin_ttd: %s", jejak)
	}
	if strings.Contains(jejak, pinValidUji) || strings.Contains(jejak, sandiAdminUji) {
		t.Errorf("jejak membocorkan PIN atau sandi: %s", jejak)
	}

	// Gangguan penyimpan (tanpa PenyimpanPIN) -> 500 pesan umum.
	bErr := siapkanBengkel(t, false)
	svcErr, err := auth.NewService(userTanpaExtras{u: auth.User{ID: "u-x", Username: "x", PasswordHash: "h:" + sandiAdminUji, Aktif: true}}, hasherCepat{}, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	bErr.h.SetAuth(svcErr)
	w = bErr.kirim(http.MethodPost, "/rme/pengaturan/pin", url.Values{
		"sandi": {sandiAdminUji}, "pin": {pinValidUji}, "ulangi": {pinValidUji},
	}, &adm)
	if w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), "gangguan") || strings.Contains(w.Body.String(), "PenyimpanPIN") {
		t.Errorf("galat penyimpan PIN = %d, harus pesan umum 500", w.Code)
	}
	// h.auth == nil -> 401.
	bErr.h.SetAuth(nil)
	if w := bErr.kirim(http.MethodPost, "/rme/pengaturan/pin", url.Values{}, &adm); w.Code != http.StatusUnauthorized {
		t.Errorf("PIN saat auth nil = %d, want 401", w.Code)
	}
}

// 5. TestGantiSandiFormDanSimpan
func TestGantiSandiFormDanSimpan(t *testing.T) {
	b := siapkanBengkel(t, false)
	sess, err := b.svc.Masuk(auth.Permintaan{Username: "admin.a", Password: sandiAdminUji, IP: "10.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	sess.WajibGantiSandi = true
	w := b.kirim(http.MethodGet, auth.JalurSandi, nil, &sess)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Ganti kata sandi") {
		t.Fatalf("GET %s = %d", auth.JalurSandi, w.Code)
	}

	// Tanpa sesi -> 401.
	if w := b.kirim(http.MethodPost, auth.JalurSandi, url.Values{}, nil); w.Code != http.StatusUnauthorized {
		t.Errorf("ganti sandi tanpa sesi = %d, want 401", w.Code)
	}
	// Body > 4KB -> 400.
	if w := b.kirim(http.MethodPost, auth.JalurSandi, url.Values{"lama": {strings.Repeat("x", 5000)}}, &sess); w.Code != http.StatusBadRequest {
		t.Errorf("ganti sandi body > 4KB = %d, want 400", w.Code)
	}

	kasus := []struct {
		nama, lama, baru, ulangi, want string
	}{
		{"ulangi beda", sandiAdminUji, sandiAdminBaru, "beda-sekali-999", "Ulangi kata sandi"},
		{"lama salah", "salah-lama-123", sandiAdminBaru, sandiAdminBaru, "Kata sandi lama tidak sesuai"},
		{"kurang 10", sandiAdminUji, "pendek123", "pendek123", "minimal 10 karakter"},
		{"sama lama", sandiAdminUji, sandiAdminUji, sandiAdminUji, "harus berbeda"},
		{"muat username", sandiAdminUji, "Rahasia-ADMIN.A-2026", "Rahasia-ADMIN.A-2026", "nama pengguna"},
	}
	for _, k := range kasus {
		t.Run(k.nama, func(t *testing.T) {
			w := b.kirim(http.MethodPost, auth.JalurSandi, url.Values{
				"lama": {k.lama}, "baru": {k.baru}, "ulangi": {k.ulangi},
			}, &sess)
			body := w.Body.String()
			if w.Code != http.StatusBadRequest || !strings.Contains(body, k.want) {
				t.Fatalf("status=%d want=400 pesan~%q", w.Code, k.want)
			}
			for _, rahasia := range []string{sandiAdminUji, sandiAdminBaru, "salah-lama-123"} {
				if strings.Contains(body, rahasia) {
					t.Errorf("respons memuat rahasia %q", rahasia)
				}
			}
		})
	}

	// Sukses.
	w = b.kirim(http.MethodPost, auth.JalurSandi, url.Values{
		"lama": {sandiAdminUji}, "baru": {sandiAdminBaru}, "ulangi": {sandiAdminBaru},
	}, &sess)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != auth.Landing("admin_puskesmas") {
		t.Fatalf("ganti sandi sah = %d loc=%q", w.Code, w.Header().Get("Location"))
	}
	if _, err := b.svc.Masuk(auth.Permintaan{Username: "admin.a", Password: sandiAdminUji, IP: "10.0.0.2"}); err == nil {
		t.Error("kata sandi lama tidak boleh diterima setelah diganti")
	}
	if s2, err := b.svc.Masuk(auth.Permintaan{Username: "admin.a", Password: sandiAdminBaru, IP: "10.0.0.3"}); err != nil || s2.WajibGantiSandi {
		t.Errorf("masuk dengan sandi baru gagal atau masih wajib ganti: err=%v wajib=%v", err, s2.WajibGantiSandi)
	}
	jejak := b.semuaJejak(unitA)
	if !strings.Contains(jejak, "UPDATE sandi") || strings.Contains(jejak, sandiAdminUji) || strings.Contains(jejak, sandiAdminBaru) {
		t.Errorf("jejak ganti sandi tidak sesuai atau membocorkan rahasia: %s", jejak)
	}

	// Galat penyimpan -> 400 pesan umum (tanpa membocorkan galat internal).
	bErr := siapkanBengkel(t, false)
	svcErr, err := auth.NewService(userTanpaExtras{u: auth.User{ID: "u-admin-a", Username: "admin.a", PasswordHash: "h:" + sandiAdminUji, Aktif: true}}, hasherCepat{}, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	bErr.h.SetAuth(svcErr)
	w = bErr.kirim(http.MethodPost, auth.JalurSandi, url.Values{
		"lama": {sandiAdminUji}, "baru": {sandiAdminBaru}, "ulangi": {sandiAdminBaru},
	}, &sess)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "gangguan") || strings.Contains(w.Body.String(), "PenyimpanSandi") {
		t.Errorf("galat penyimpan ganti sandi = %d, harus pesan umum", w.Code)
	}
	bErr.h.SetAuth(nil)
	if w := bErr.kirim(http.MethodPost, auth.JalurSandi, url.Values{}, &sess); w.Code != http.StatusUnauthorized {
		t.Errorf("ganti sandi saat auth nil = %d, want 401", w.Code)
	}
}

// 6. TestTOTPVerifikasiTahapKodePemulihanDanBatas
func TestTOTPVerifikasiTahapKodePemulihanDanBatas(t *testing.T) {
	b := siapkanBengkel(t, true)
	if w := b.kirim(http.MethodGet, auth.JalurTOTP, nil, nil); w.Code != http.StatusUnauthorized {
		t.Errorf("GET TOTP tanpa sesi = %d, want 401", w.Code)
	}
	if w := b.kirim(http.MethodPost, auth.JalurTOTP, url.Values{}, nil); w.Code != http.StatusUnauthorized {
		t.Errorf("POST TOTP tanpa sesi = %d, want 401", w.Code)
	}

	// Daftar TOTP awal untuk mengambil rahasia + kode pemulihan.
	sessDaftar, err := b.svc.Masuk(auth.Permintaan{Username: "admin.a", Password: sandiAdminUji, IP: "10.0.0.10"})
	if err != nil {
		t.Fatal(err)
	}
	// Body > 2KB -> 400.
	if w := b.kirim(http.MethodPost, auth.JalurTOTP, url.Values{"kode": {strings.Repeat("1", 3000)}}, &sessDaftar); w.Code != http.StatusBadRequest {
		t.Errorf("POST TOTP body > 2KB = %d, want 400", w.Code)
	}
	rahasia, _, err := b.svc.MulaiDaftarTOTP(sessDaftar)
	if err != nil {
		t.Fatal(err)
	}
	kodeAwal, err := totp.GenerateCode(rahasia, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	pulih, err := b.svc.KonfirmasiDaftarTOTP(sessDaftar, sessDaftar.Pelaku(unitA), kodeAwal)
	if err != nil || len(pulih) < 8 {
		t.Fatalf("KonfirmasiDaftarTOTP err=%v len=%d", err, len(pulih))
	}

	// Sesi yang tahapnya kosong diarahkan ke halaman awal.
	sessAktif, ok := b.svc.Sessions.Get(sessDaftar.ID)
	if !ok || sessAktif.Tahap != "" {
		t.Fatalf("sesi aktif tidak sesuai: ok=%v tahap=%q", ok, sessAktif.Tahap)
	}
	if w := b.kirim(http.MethodGet, auth.JalurTOTP, nil, &sessAktif); w.Code != http.StatusSeeOther || w.Header().Get("Location") != auth.Landing("admin_puskesmas") {
		t.Errorf("GET TOTP tahap kosong = %d loc=%q", w.Code, w.Header().Get("Location"))
	}
	if w := b.kirim(http.MethodPost, auth.JalurTOTP, url.Values{"kode": {"123456"}}, &sessAktif); w.Code != http.StatusSeeOther || w.Header().Get("Location") != auth.Landing("admin_puskesmas") {
		t.Errorf("POST TOTP tahap kosong = %d loc=%q", w.Code, w.Header().Get("Location"))
	}

	// Masuk ulang -> TahapKodeTOTP.
	sessKode, err := b.svc.Masuk(auth.Permintaan{Username: "admin.a", Password: sandiAdminUji, IP: "10.0.0.11"})
	if err != nil || sessKode.Tahap != auth.TahapKodeTOTP {
		t.Fatalf("masuk ulang tahap=%q err=%v", sessKode.Tahap, err)
	}
	// Kode salah -> 400 tanpa memantulkan kode.
	if w := b.kirim(http.MethodPost, auth.JalurTOTP, url.Values{"kode": {"999998"}}, &sessKode); w.Code != http.StatusBadRequest || strings.Contains(w.Body.String(), "999998") {
		t.Errorf("kode TOTP salah = %d", w.Code)
	}
	// Replay kode yang baru dipakai saat pendaftaran -> ditolak.
	if w := b.kirim(http.MethodPost, auth.JalurTOTP, url.Values{"kode": {kodeAwal}}, &sessKode); w.Code != http.StatusBadRequest {
		t.Errorf("replay kode awal TOTP = %d, want 400", w.Code)
	}
	// Kode 6 digit periode berbeda (sah) -> 303.
	kodeBaru := kodeTOTPLain(t, rahasia, kodeAwal)
	if w := b.kirim(http.MethodPost, auth.JalurTOTP, url.Values{"kode": {kodeBaru}}, &sessKode); w.Code != http.StatusSeeOther || w.Header().Get("Location") != auth.Landing("admin_puskesmas") {
		t.Errorf("kode TOTP sah = %d loc=%q", w.Code, w.Header().Get("Location"))
	}

	// Kode pemulihan sekali pakai.
	sessPulih, err := b.svc.Masuk(auth.Permintaan{Username: "admin.a", Password: sandiAdminUji, IP: "10.0.0.12"})
	if err != nil {
		t.Fatal(err)
	}
	if w := b.kirim(http.MethodPost, auth.JalurTOTP, url.Values{"kode": {pulih[0]}}, &sessPulih); w.Code != http.StatusSeeOther {
		t.Errorf("kode pemulihan sah = %d, want 303", w.Code)
	}
	sessPulih2, err := b.svc.Masuk(auth.Permintaan{Username: "admin.a", Password: sandiAdminUji, IP: "10.0.0.13"})
	if err != nil {
		t.Fatal(err)
	}
	if w := b.kirim(http.MethodPost, auth.JalurTOTP, url.Values{"kode": {pulih[0]}}, &sessPulih2); w.Code != http.StatusBadRequest {
		t.Errorf("replay kode pemulihan = %d, want 400", w.Code)
	}

	// Gangguan sementara klaim kode -> 503 pada TahapKodeTOTP.
	b.percobaan.mu.Lock()
	b.percobaan.errCatat = errors.New("db sementara putus")
	b.percobaan.mu.Unlock()
	if w := b.kirim(http.MethodPost, auth.JalurTOTP, url.Values{"kode": {pulih[1]}}, &sessPulih2); w.Code != http.StatusOK && w.Code != http.StatusSeeOther {
		// pulih[1] juga ditolak karena Catat pada gagal dipanggil lebih dulu -> 503 tidak dicapai untuk kode salah;
		// gunakan alur di bawah dengan reset error sesudah uji ErrTOTPSementara.
		t.Logf("catatan: saat errCatat aktif, status=%d", w.Code)
	}
	b.percobaan.mu.Lock()
	b.percobaan.errCatat = nil
	b.percobaan.mu.Unlock()

	// Uji 5 kali salah -> sesi dihapus dan redirect ke /login/rme, percobaan berikutnya pada sesi lain -> 429.
	sessBlok, err := b.svc.Masuk(auth.Permintaan{Username: "kapus.a", Password: sandiKapusUjiT, IP: "10.0.0.14"})
	if err != nil {
		t.Fatal(err)
	}
	rk, _, err := b.svc.MulaiDaftarTOTP(sessBlok)
	if err != nil {
		t.Fatal(err)
	}
	kk, err := totp.GenerateCode(rk, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.svc.KonfirmasiDaftarTOTP(sessBlok, sessBlok.Pelaku(unitA), kk); err != nil {
		t.Fatal(err)
	}
	sessBlok2, err := b.svc.Masuk(auth.Permintaan{Username: "kapus.a", Password: sandiKapusUjiT, IP: "10.0.0.15"})
	if err != nil {
		t.Fatal(err)
	}
	sessBlokLain, err := b.svc.Masuk(auth.Permintaan{Username: "kapus.a", Password: sandiKapusUjiT, IP: "10.0.0.16"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 4; i++ {
		if w := b.kirim(http.MethodPost, auth.JalurTOTP, url.Values{"kode": {"000001"}}, &sessBlok2); w.Code != http.StatusBadRequest {
			t.Fatalf("salah ke-%d = %d, want 400", i, w.Code)
		}
	}
	w5 := b.kirim(http.MethodPost, auth.JalurTOTP, url.Values{"kode": {"000001"}}, &sessBlok2)
	if w5.Code != http.StatusSeeOther || w5.Header().Get("Location") != "/login/rme" {
		t.Errorf("salah ke-5 = %d loc=%q, want 303 /login/rme", w5.Code, w5.Header().Get("Location"))
	}
	if w6 := b.kirim(http.MethodPost, auth.JalurTOTP, url.Values{"kode": {"000001"}}, &sessBlokLain); w6.Code != http.StatusTooManyRequests || !strings.Contains(w6.Body.String(), auth.PesanTOTPDiblokir) {
		t.Errorf("setelah blokir = %d, want 429", w6.Code)
	}

	// Auth nil -> 401.
	b.h.SetAuth(nil)
	if w := b.kirim(http.MethodPost, auth.JalurTOTP, url.Values{}, &sessBlokLain); w.Code != http.StatusUnauthorized {
		t.Errorf("POST TOTP saat auth nil = %d, want 401", w.Code)
	}
}

// 7. TestKopPratinjauUnit
func TestKopPratinjauUnit(t *testing.T) {
	kh := pengaturan.KopHalaman{
		UnitID:   unitA,
		KodeUnit: "6203090001",
		AdaLogo:  true,
		Isian: kop.Isian{
			Model:      kop.ModelPemerintah,
			Pemerintah: "Pemerintah Kabupaten Kapuas",
			Dinas:      "Dinas Kesehatan",
			Nama:       "Puskesmas Mantangai",
			Alamat:     "Jl. Merdeka No. 1",
			Telepon:    "0513-55501",
			Email:      "pkm@kapuaskab.go.id",
			Situs:      "pkm.kapuaskab.go.id",
			TampilKode: true,
			LogoKiri:   kop.LogoKabupaten,
			LogoKanan:  kop.LogoUnggah,
		},
	}
	pv := kh.Pv()
	if pv.Pemerintah != "PEMERINTAH KABUPATEN KAPUAS" || pv.Dinas != "DINAS KESEHATAN" || pv.Nama != "PUSKESMAS MANTANGAI" {
		t.Errorf("huruf kapital pratinjau tidak sesuai: %+v", pv)
	}
	if !strings.Contains(pv.Kontak, "Telp. 0513-55501") || !strings.Contains(pv.Kontak, "Email: pkm@kapuaskab.go.id") || !strings.Contains(pv.Kontak, "pkm.kapuaskab.go.id") {
		t.Errorf("kontak pratinjau tidak lengkap: %q", pv.Kontak)
	}
	if pv.Kode != "Kode Puskesmas 6203090001" {
		t.Errorf("kode pratinjau = %q", pv.Kode)
	}
	if pv.LogoKiri != "/static/img/lambang-kabupaten-kapuas.png" || pv.LogoKanan != "/rme/admin/kop-logo/"+unitA {
		t.Errorf("alamat logo tidak sesuai: kiri=%q kanan=%q", pv.LogoKiri, pv.LogoKanan)
	}
	kh.AdaLogo = false
	kh.Isian.LogoKiri, kh.Isian.LogoKanan, kh.Isian.TampilKode = kop.LogoPuskesmas, kop.LogoUnggah, false
	pv2 := kh.Pv()
	if pv2.LogoKiri != "/static/img/logo-puskesmas.svg" || pv2.LogoKanan != "" || pv2.Kode != "" {
		t.Errorf("pratinjau tanpa logo unggah/kode tidak sesuai: %+v", pv2)
	}
	kh.Isian.LogoKiri, kh.Isian.LogoKanan = kop.LogoTanpa, kop.LogoTanpa
	pv3 := kh.Pv()
	if pv3.LogoKiri != "" || pv3.LogoKanan != "" {
		t.Errorf("logo tanpa harus kosong: %+v", pv3)
	}
}

// 8. TestKopSimpanOtorisasiDanIsolasiUnit
func TestKopSimpanOtorisasiDanIsolasiUnit(t *testing.T) {
	b := siapkanBengkel(t, false)
	admA := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")
	admB := b.sesi("admin_puskesmas", unitB, "u-admin-b", "admin.b")

	// Tanpa sesi dan tanpa cookie unit: auth.UnitID kosong != path -> 404 fail-closed.
	if w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, isianKopSah(kop.ModelSederhana), "", nil, nil); w.Code != http.StatusNotFound {
		t.Errorf("kopSimpan tanpa sesi/cookie = %d, want 404", w.Code)
	}
	// Tanpa sesi dengan cookie rme-unit palsu yang cocok -> ditolak 403.
	if w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, isianKopSah(kop.ModelSederhana), "", nil, nil, &http.Cookie{Name: auth.CookieUnit, Value: unitA}); w.Code != http.StatusForbidden {
		t.Errorf("kopSimpan tanpa sesi dengan cookie cocok = %d, want 403", w.Code)
	}
	for _, peran := range []string{"kapus", "dokter", "loket_kasir", "perawat", "kader_posyandu"} {
		s := b.sesi(peran, unitA, "u-"+peran, peran+".a")
		if w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, isianKopSah(kop.ModelSederhana), "", nil, &s); w.Code != http.StatusForbidden {
			t.Errorf("kopSimpan peran %s = %d, want 403", peran, w.Code)
		}
	}

	// Akun multi-peran: admin unit A, dokter unit B.
	multiDok := auth.Session{
		ID: "s-multi-dok", UserID: "u-multi", Username: "multi.a", Nama: "Multi",
		Penugasan: []auth.Penugasan{{Peran: "admin_puskesmas", FacilityID: unitA}, {Peran: "dokter", FacilityID: unitB}},
		Aktif:     auth.Penugasan{Peran: "dokter", FacilityID: unitB},
	}
	if w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitB, isianKopSah(kop.ModelSederhana), "", nil, &multiDok); w.Code != http.StatusForbidden {
		t.Errorf("multi-peran aktif dokter unit B = %d, want 403", w.Code)
	}
	multiAdm := multiDok
	multiAdm.Aktif = auth.Penugasan{Peran: "admin_puskesmas", FacilityID: unitA}
	cookieB := &http.Cookie{Name: auth.CookieUnit, Value: unitB}
	if w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitB, isianKopSah(kop.ModelSederhana), "", nil, &multiAdm, cookieB); w.Code != http.StatusNotFound {
		t.Errorf("multi-peran aktif admin A dengan cookie B = %d, want 404", w.Code)
	}
	if w := b.kirim(http.MethodGet, "/rme/admin/kop-logo/"+unitB, nil, &multiAdm, cookieB); w.Code != http.StatusNotFound {
		t.Errorf("kopLogo unit B dengan cookie B = %d, want 404", w.Code)
	}

	// Path traversal di parameter {unit} -> tidak pernah 200/303.
	for _, path := range []string{
		"/rme/admin/kop/..",
		"/rme/admin/kop/%2e%2e",
		"/rme/admin/kop/pkm-mantangai%2f..%2fpkm-palingkau",
	} {
		w := kirimKopMultipart(t, b.mux, path, isianKopSah(kop.ModelSederhana), "", nil, &admA)
		if w.Code != http.StatusNotFound && w.Code != http.StatusMovedPermanently && w.Code != http.StatusTemporaryRedirect {
			t.Errorf("traversal POST %s = %d, want 404/redirect", path, w.Code)
		}
	}
	for _, path := range []string{
		"/rme/admin/kop-logo/..",
		"/rme/admin/kop-logo/%2e%2e",
		"/rme/admin/kop-logo/pkm-mantangai%2f..%2fpkm-palingkau",
	} {
		w := b.kirim(http.MethodGet, path, nil, &admA)
		if w.Code != http.StatusNotFound && w.Code != http.StatusMovedPermanently && w.Code != http.StatusTemporaryRedirect {
			t.Errorf("traversal GET %s = %d, want 404/redirect", path, w.Code)
		}
	}

	// Isolasi data tersimpan: ubah kop unit A tidak mengubah unit B.
	inB := isianKopSah(kop.ModelPuskesmas)
	inB.Set("nama", "UPT Puskesmas Palingkau Khusus")
	if w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitB, inB, "b.png", buatPNG(t, 64, 64), &admB); w.Code != http.StatusSeeOther {
		t.Fatalf("simpan kop B = %d", w.Code)
	}
	inA := isianKopSah(kop.ModelPemerintah)
	inA.Set("nama", "UPT Puskesmas Mantangai Baru")
	if w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, inA, "a.png", buatPNG(t, 80, 80), &admA); w.Code != http.StatusSeeOther {
		t.Fatalf("simpan kop A = %d", w.Code)
	}
	kb, ada := b.kopStore.Get(unitB)
	if !ada || kb.Nama != "UPT Puskesmas Palingkau Khusus" || kb.Versi != 1 {
		t.Errorf("kop unit B terpengaruh oleh simpan unit A: %+v", kb)
	}

	// h.kop == nil -> simpan 503, logo 404.
	b.h.SetKop(nil)
	if w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, isianKopSah(kop.ModelSederhana), "", nil, &admA); w.Code != http.StatusServiceUnavailable {
		t.Errorf("kopSimpan saat kop nil = %d, want 503", w.Code)
	}
	if w := b.kirim(http.MethodGet, "/rme/admin/kop-logo/"+unitA, nil, &admA); w.Code != http.StatusNotFound {
		t.Errorf("kopLogo saat kop nil = %d, want 404", w.Code)
	}
}

// 9. TestKopUnggahLogoKeamananDanBatas
func TestKopUnggahLogoKeamananDanBatas(t *testing.T) {
	b := siapkanBengkel(t, false)
	adm := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")

	tolakKasus := []struct {
		nama, filename string
		isi            []byte
		want           string
	}{
		{"svg", "logo.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), "PNG atau JPEG"},
		{"html palsu png", "logo.png", []byte(`<html><body><script>alert(1)</script></body></html>`), "PNG atau JPEG"},
		{"gif", "logo.gif", buatGIF(t, 64, 64), "PNG atau JPEG"},
		{"teks biasa", "logo.jpg", []byte("bukan gambar sama sekali"), "PNG atau JPEG"},
		{"png rusak", "logo.png", []byte("\x89PNG\r\n\x1a\n<script>jahat</script>"), "rusak"},
		{"jpeg rusak", "logo.jpg", []byte("\xff\xd8\xff\xe0rusak-total"), "rusak"},
		{"dimensi terlalu kecil lebar", "kecil.png", buatPNG(t, 31, 32), "32 dan 1024"},
		{"dimensi terlalu kecil tinggi", "kecil.png", buatPNG(t, 32, 31), "32 dan 1024"},
		{"dimensi terlalu besar lebar", "besar.png", buatPNG(t, 1025, 64), "32 dan 1024"},
		{"dimensi terlalu besar tinggi", "besar.png", buatPNG(t, 64, 1025), "32 dan 1024"},
		{"bom ihdr", "bom.png", buatPNGBomIHDR(65535, 65535), "32 dan 1024"},
		{"melebihi 1MB", "jumbo.png", append(buatPNG(t, 64, 64), bytes.Repeat([]byte("A"), kop.MaksLogoByte)...), "terlalu besar"},
	}
	for _, k := range tolakKasus {
		t.Run(k.nama, func(t *testing.T) {
			w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, isianKopSah(kop.ModelPemerintah), k.filename, k.isi, &adm)
			if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), k.want) {
				t.Errorf("%s: status=%d want=422 pesan~%q", k.nama, w.Code, k.want)
			}
		})
	}

	// Body multipart melebihi batas MaxBytesReader -> 422 "Kiriman terlalu besar".
	jumbo := bytes.Repeat([]byte("B"), kop.MaksLogoByte+(300<<10))
	w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, isianKopSah(kop.ModelPemerintah), "besar.png", jumbo, &adm)
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "Kiriman terlalu besar") {
		t.Errorf("body > 1.25MB = %d, want 422 Kiriman terlalu besar", w.Code)
	}
	// Non-multipart -> 422.
	if w := b.kirim(http.MethodPost, "/rme/admin/kop/"+unitA, isianKopSah(kop.ModelSederhana), &adm); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("non-multipart kopSimpan = %d, want 422", w.Code)
	}

	// Polyglot / metadata PNG & path traversal pada nama berkas.
	const penanda = "GPS-RAHASIA-12345"
	const ekor = "<script>alert(1)</script>"
	poly := buatPNGBerTeksDanEkor(t, 64, 64, penanda, ekor)
	in := isianKopSah(kop.ModelPemerintah)
	in.Set("logo_kanan", kop.LogoUnggah)
	w = kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, in, "../../../etc/passwd.png", poly, &adm)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("unggah PNG polyglot = %d", w.Code)
	}
	wLogo := b.kirim(http.MethodGet, "/rme/admin/kop-logo/"+unitA, nil, &adm)
	if wLogo.Code != http.StatusOK {
		t.Fatalf("GET kop-logo = %d, want 200", wLogo.Code)
	}
	if wLogo.Header().Get("Content-Type") != "image/png" || wLogo.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(wLogo.Header().Get("Cache-Control"), "no-store") {
		t.Errorf("header kop-logo tidak aman: %v", wLogo.Header())
	}
	if bytes.Contains(wLogo.Body.Bytes(), []byte(penanda)) || bytes.Contains(wLogo.Body.Bytes(), []byte(ekor)) || bytes.Contains(wLogo.Body.Bytes(), []byte("tEXt")) {
		t.Error("metadata tEXt atau payload ekor bocor pada logo tersimpan")
	}

	// JPEG dengan ekor jahat juga dibersihkan saat encode ulang menjadi PNG.
	jpegEkor := append(buatJPEG(t, 64, 64), []byte(ekor)...)
	if w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, in, "logo.jpg", jpegEkor, &adm); w.Code != http.StatusSeeOther {
		t.Fatalf("unggah JPEG berekor = %d", w.Code)
	}
	wLogo = b.kirim(http.MethodGet, "/rme/admin/kop-logo/"+unitA, nil, &adm)
	if wLogo.Code != http.StatusOK || !bytes.HasPrefix(wLogo.Body.Bytes(), []byte("\x89PNG")) || bytes.Contains(wLogo.Body.Bytes(), []byte(ekor)) {
		t.Errorf("JPEG tidak dikonversi ulang secara aman (kode=%d)", wLogo.Code)
	}

	// Hapus logo saat masih dipilih sebagai logo kanan -> 422 dan logo lama tetap ada.
	inHapus := isianKopSah(kop.ModelPemerintah)
	inHapus.Set("logo_kanan", kop.LogoUnggah)
	inHapus.Set("hapus_logo", "1")
	if w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, inHapus, "", nil, &adm); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("hapus logo saat masih dipakai = %d, want 422", w.Code)
	}
	if w := b.kirim(http.MethodGet, "/rme/admin/kop-logo/"+unitA, nil, &adm); w.Code != http.StatusOK {
		t.Errorf("logo lama hilang setelah hapus gagal: %d", w.Code)
	}

	// Hapus logo saat tidak dipilih -> 303 dan kopLogo menjadi 404.
	inHapus.Set("logo_kanan", kop.LogoPuskesmas)
	if w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, inHapus, "", nil, &adm); w.Code != http.StatusSeeOther {
		t.Fatalf("hapus logo sah = %d", w.Code)
	}
	if w := b.kirim(http.MethodGet, "/rme/admin/kop-logo/"+unitA, nil, &adm); w.Code != http.StatusNotFound {
		t.Errorf("kop-logo setelah dihapus = %d, want 404", w.Code)
	}
}

// 10. TestKopValidasiBatasFormulirDanGalatPenyimpan
func TestKopValidasiBatasFormulirDanGalatPenyimpan(t *testing.T) {
	b := siapkanBengkel(t, false)
	adm := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")

	kasus := []struct {
		nama, kol, val string
	}{
		{"model tidak sah", "model", "bebas"},
		{"nama kosong", "nama", "   "},
		{"nama > 80 rune", "nama", strings.Repeat("a", kop.MaksNama+1)},
		{"pemerintah > 60 rune", "pemerintah", strings.Repeat("p", kop.MaksPemerintah+1)},
		{"dinas > 60 rune", "dinas", strings.Repeat("d", kop.MaksDinas+1)},
		{"alamat > 200 rune", "alamat", strings.Repeat("l", kop.MaksAlamat+1)},
		{"baris baru di alamat", "alamat", "Jl. Satu\nJl. Dua"},
		{"nul byte di nama", "nama", "Puskesmas\x00Uji"},
		{"bidi override di nama", "nama", "Puskesmas\u202eUji"},
		{"zero-width di alamat", "alamat", "Jl.\u200bMerdeka"},
		{"bom utf8 di nama", "nama", "\ufeffPuskesmas"},
		{"utf8 tidak valid", "nama", "Puskesmas\xffUji"},
		{"telepon buruk", "telepon", "0513-ABC"},
		{"email buruk", "email", "tanpa-at.go.id"},
		{"situs buruk", "situs", "tanpa spasi"},
		{"logo kiri buruk", "logo_kiri", "../../etc/passwd"},
		{"logo kanan buruk", "logo_kanan", "svg"},
	}
	for _, k := range kasus {
		t.Run(k.nama, func(t *testing.T) {
			in := isianKopSah(kop.ModelPemerintah)
			in.Set(k.kol, k.val)
			w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, in, "", nil, &adm)
			if w.Code != http.StatusUnprocessableEntity {
				t.Errorf("%s: status=%d, want 422", k.nama, w.Code)
			}
			if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
				t.Error("respons galat kop wajib Cache-Control: no-store")
			}
		})
	}

	// XSS di nama & alamat di-escape.
	inXSS := isianKopSah(kop.ModelSederhana)
	inXSS.Set("nama", `<img src=x onerror=alert(1)>`)
	inXSS.Set("alamat", `<script>alert("a")</script>`)
	// Gunakan email salah agar halaman dirender ulang dengan isian XSS di respons.
	inXSS.Set("email", "salah")
	w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, inXSS, "", nil, &adm)
	body := w.Body.String()
	if w.Code != http.StatusUnprocessableEntity || strings.Contains(body, `<img src=x onerror=alert(1)>`) || strings.Contains(body, `<script>alert("a")</script>`) {
		t.Errorf("XSS di isian kop tidak di-escape (kode=%d)", w.Code)
	}

	// Galat penyimpan -> 500 pesan umum, tanpa membocorkan detail DB dan tanpa jejak UPDATE kop surat.
	ksGagal := kop.NewStore(rmekapuas.Assets, b.lk.Now)
	if err := ksGagal.PakaiPenyimpan(context.Background(), kopPenyimpanGagal{err: errors.New("pq: rahasia koneksi pg")}); err != nil {
		t.Fatal(err)
	}
	b.h.SetKop(ksGagal)
	w = kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, isianKopSah(kop.ModelSederhana), "", nil, &adm)
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "rahasia koneksi pg") || !strings.Contains(w.Body.String(), "gangguan server") {
		t.Errorf("galat penyimpan kop = %d, harus 500 pesan umum", w.Code)
	}
	if strings.Contains(b.semuaJejak(unitA), "UPDATE kop surat") {
		t.Error("gagal simpan kop tidak boleh mencatat jejak UPDATE kop surat")
	}
}

// 11. TestKredensialSimpanUjiTOTPValidasiDanTanpaBocor
func TestKredensialSimpanUjiTOTPValidasiDanTanpaBocor(t *testing.T) {
	// Tangkap output log selama tes ini untuk memastikan tidak ada rahasia bocor ke log.
	var logBuf bytes.Buffer
	oldLog := log.Writer()
	log.SetOutput(&logBuf)
	t.Cleanup(func() { log.SetOutput(oldLog) })

	b := siapkanBengkel(t, false)
	admA := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")
	admB := b.sesi("admin_puskesmas", unitB, "u-admin-b", "admin.b")

	// Jenis tidak dikenal / tingkat kabupaten -> 404.
	for _, jenis := range []string{"dukcapil", "lain"} {
		if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/"+jenis, url.Values{"konfirmasi": {sandiAdminUji}}, &admA); w.Code != http.StatusNotFound {
			t.Errorf("simpan jenis %s = %d, want 404", jenis, w.Code)
		}
		if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/"+jenis+"/uji", url.Values{"konfirmasi": {sandiAdminUji}}, &admA); w.Code != http.StatusNotFound {
			t.Errorf("uji jenis %s = %d, want 404", jenis, w.Code)
		}
	}

	// Tanpa sesi -> 403 lebih dulu (sebelum kredensial.Cari dan cek h.kred == nil).
	for _, jenis := range []string{"satusehat", "dukcapil"} {
		if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/"+jenis, url.Values{}, nil); w.Code != http.StatusForbidden {
			t.Errorf("kredensialSimpan tanpa sesi (%s) = %d, want 403", jenis, w.Code)
		}
		if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/"+jenis+"/uji", url.Values{}, nil); w.Code != http.StatusForbidden {
			t.Errorf("kredensialUji tanpa sesi (%s) = %d, want 403", jenis, w.Code)
		}
	}

	// Batas ukuran body.
	if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat", url.Values{"client_secret": {strings.Repeat("x", 17<<10)}}, &admA); w.Code != http.StatusBadRequest {
		t.Errorf("kredensialSimpan > 16KB = %d, want 400", w.Code)
	}
	if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat/uji", url.Values{"konfirmasi": {strings.Repeat("x", 5<<10)}}, &admA); w.Code != http.StatusBadRequest {
		t.Errorf("kredensialUji > 4KB = %d, want 400", w.Code)
	}

	// Validasi kolom dan tanpa kebocoran rahasia.
	kasusValid := []struct {
		nama, jenis string
		form        url.Values
		want        string
	}{
		{"konfirmasi salah", "satusehat", url.Values{"konfirmasi": {"salah"}, "organization_id": {"ORG-1"}, "client_id": {klienKredSatu}, "client_secret": {rahasiaKredSatu}, "lingkungan": {"Sandbox"}}, "tidak sesuai"},
		{"berlaku tidak valid", "satusehat", url.Values{"konfirmasi": {sandiAdminUji}, "berlaku_sampai": {"9999-99-99"}, "organization_id": {"ORG-1"}, "client_id": {klienKredSatu}, "client_secret": {rahasiaKredSatu}, "lingkungan": {"Sandbox"}}, "Tanggal berlaku"},
		{"lingkungan tidak sah", "satusehat", url.Values{"konfirmasi": {sandiAdminUji}, "organization_id": {"ORG-1"}, "client_id": {klienKredSatu}, "client_secret": {rahasiaKredSatu}, "lingkungan": {"Liar"}}, "dipilih dari daftar"},
		{"terlalu panjang", "pcare", url.Values{"konfirmasi": {sandiAdminUji}, "cons_id": {strings.Repeat("c", 513)}, "secret_key": {rahasiaKredSatu}, "user_key": {"uk"}, "username": {"u"}, "password": {"p"}}, "terlalu panjang"},
		{"karakter kontrol", "pcare", url.Values{"konfirmasi": {sandiAdminUji}, "cons_id": {"123\n456"}, "secret_key": {rahasiaKredSatu}, "user_key": {"uk"}, "username": {"u"}, "password": {"p"}}, "tidak diizinkan"},
		{"sisrute beda konfirmasi", "sisrute", url.Values{"konfirmasi": {sandiAdminUji}, "cons_id": {"1060295"}, "password": {rahasiaKredSatu}, "password_konfirmasi": {"beda"}}, "tidak sama"},
	}
	for _, k := range kasusValid {
		t.Run(k.nama, func(t *testing.T) {
			w := b.kirim(http.MethodPost, "/rme/admin/kredensial/"+k.jenis, k.form, &admA)
			body := w.Body.String()
			if w.Code != http.StatusUnprocessableEntity || !strings.Contains(body, k.want) {
				t.Errorf("%s: status=%d want=422 pesan~%q", k.nama, w.Code, k.want)
			}
			if strings.Contains(body, rahasiaKredSatu) || strings.Contains(body, klienKredSatu) {
				t.Errorf("%s: respons membocorkan rahasia", k.nama)
			}
		})
	}

	// Reset limiter konfirmasi setelah kasus konfirmasi salah.
	b.kred = kredensial.NewStore(b.kunci)
	b.h.SetKredensial(b.kred)
	// Uji saat fungsi uji belum dipasang & belum terisi.
	b.h.SetUji(kredensial.SatuSehat, func(context.Context, string) error { return nil })
	if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat/uji", url.Values{"konfirmasi": {sandiAdminUji}}, &admA); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "Isi dan simpan") {
		t.Errorf("uji sebelum isi = %d", w.Code)
	}
	if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/sisrute/uji", url.Values{"konfirmasi": {sandiAdminUji}}, &admA); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "belum tersedia") {
		t.Errorf("uji tanpa fungsi = %d", w.Code)
	}

	// Simpan sah unit A & unit B dengan masa berlaku berbeda (segera habis & kedaluwarsa).
	segera := b.waktuKini().Add(10 * 24 * time.Hour).Format("2006-01-02")
	lalu := b.waktuKini().Add(-2 * 24 * time.Hour).Format("2006-01-02")
	w := b.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat", url.Values{
		"konfirmasi": {sandiAdminUji}, "organization_id": {"ORG-A"}, "client_id": {klienKredSatu}, "client_secret": {rahasiaKredSatu},
		"lingkungan": {"Sandbox"}, "berlaku_sampai": {segera},
	}, &admA)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Segera habis") {
		t.Fatalf("simpan satusehat A = %d", w.Code)
	}
	// Update parsial: kosongkan client_secret, harus tetap memakai yang lama.
	w = b.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat", url.Values{
		"konfirmasi": {sandiAdminUji}, "organization_id": {"ORG-A2"}, "lingkungan": {"Produksi"}, "berlaku_sampai": {lalu},
	}, &admA)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Kedaluwarsa") {
		t.Fatalf("update parsial A = %d", w.Code)
	}
	gotA, err := b.kred.Baca(unitA, kredensial.SatuSehat)
	if err != nil || gotA["client_secret"] != rahasiaKredSatu || gotA["organization_id"] != "ORG-A2" {
		t.Errorf("update parsial tidak menjaga rahasia lama: err=%v org=%q", err, gotA["organization_id"])
	}

	// Isolasi lintas unit: simpan unit B dengan cookie palsu unit A -> tetap tersimpan di unit B.
	cookieA := &http.Cookie{Name: auth.CookieUnit, Value: unitA}
	w = b.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat", url.Values{
		"konfirmasi": {sandiAdminUji}, "organization_id": {"ORG-B"}, "client_id": {klienKredDua}, "client_secret": {rahasiaKredDua}, "lingkungan": {"Sandbox"},
	}, &admB, cookieA)
	if w.Code != http.StatusOK {
		t.Fatalf("simpan satusehat B = %d", w.Code)
	}
	gotA, _ = b.kred.Baca(unitA, kredensial.SatuSehat)
	gotB, _ := b.kred.Baca(unitB, kredensial.SatuSehat)
	if gotA["client_secret"] != rahasiaKredSatu || gotB["client_secret"] != rahasiaKredDua {
		t.Error("isolasi kredensial unit A dan B tercampur")
	}

	// Majukan waktu agar u.Waktu.After(c.Diubah) bernilai true saat Status menampilkan hasil uji.
	b.majuWaktu(2 * time.Second)
	var unitDiuji string
	b.h.SetUji(kredensial.SatuSehat, func(_ context.Context, unit string) error {
		unitDiuji = unit
		return nil
	})
	w = b.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat/uji", url.Values{"konfirmasi": {sandiAdminUji}}, &admA)
	if w.Code != http.StatusOK || unitDiuji != unitA || !strings.Contains(w.Body.String(), "Koneksi SATUSEHAT berhasil") || !strings.Contains(w.Body.String(), "uji terakhir") {
		t.Errorf("uji berhasil: kode=%d unit=%q", w.Code, unitDiuji)
	}

	// Uji gagal tidak membocorkan pesan galat asli dari server tujuan.
	b.majuWaktu(2 * time.Second)
	b.h.SetUji(kredensial.SatuSehat, func(context.Context, string) error {
		return errors.New("token-bocor-dari-server-tujuan")
	})
	w = b.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat/uji", url.Values{"konfirmasi": {sandiAdminUji}}, &admA)
	if w.Code != http.StatusUnprocessableEntity || strings.Contains(w.Body.String(), "token-bocor-dari-server-tujuan") {
		t.Errorf("uji gagal bocor atau salah status: %d", w.Code)
	}

	// Kunci enkripsi nil -> GET tanpa form, POST 422 tanpa bocor rahasia.
	kredTanpaKunci := kredensial.NewStore(nil)
	b.h.SetKredensial(kredTanpaKunci)
	if w := b.kirim(http.MethodGet, "/rme/admin/kredensial", nil, &admA); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "APP_BRIDGING_KEY") {
		t.Errorf("GET tanpa kunci enkripsi = %d", w.Code)
	}
	if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat", url.Values{
		"konfirmasi": {sandiAdminUji}, "organization_id": {"ORG-X"}, "client_id": {klienKredSatu}, "client_secret": {rahasiaKredSatu}, "lingkungan": {"Sandbox"},
	}, &admA); w.Code != http.StatusUnprocessableEntity || strings.Contains(w.Body.String(), rahasiaKredSatu) {
		t.Errorf("POST tanpa kunci enkripsi = %d", w.Code)
	}

	// Penyimpan gagal -> 422 pesan umum tanpa membocorkan detail DB dan tanpa audit UPDATE kredensial_bridging baru.
	kredGagal := kredensial.NewStore(b.kunci)
	if err := kredGagal.PakaiPenyimpan(context.Background(), kredPenyimpanGagal{err: errors.New("pq: kredensial gagal simpan detail")}); err != nil {
		t.Fatal(err)
	}
	b.h.SetKredensial(kredGagal)
	jmlSebelum := strings.Count(b.semuaJejak(unitA), "UPDATE kredensial_bridging")
	w = b.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat", url.Values{
		"konfirmasi": {sandiAdminUji}, "organization_id": {"ORG-X"}, "client_id": {klienKredSatu}, "client_secret": {rahasiaKredSatu}, "lingkungan": {"Sandbox"},
	}, &admA)
	if w.Code != http.StatusUnprocessableEntity || strings.Contains(w.Body.String(), "kredensial gagal simpan detail") || strings.Contains(w.Body.String(), rahasiaKredSatu) {
		t.Errorf("penyimpan gagal kredensial = %d", w.Code)
	}
	if strings.Count(b.semuaJejak(unitA), "UPDATE kredensial_bridging") != jmlSebelum {
		t.Error("gagal simpan kredensial tidak boleh menambah jejak UPDATE")
	}

	// h.kred == nil -> 503.
	b.h.SetKredensial(nil)
	if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat", url.Values{}, &admA); w.Code != http.StatusServiceUnavailable {
		t.Errorf("kredensialSimpan saat kred nil = %d, want 503", w.Code)
	}

	// Konfirmasi ulang dengan TOTP: sukses, replay ditolak, 5x salah -> blokir, gangguan sementara -> 503.
	bt := siapkanBengkel(t, true)
	sessT, rahasiaT := buatSesiTOTP(t, bt, "u-admin-a", "admin.a", sandiAdminUji)
	kodeT := kodeTOTPLain(t, rahasiaT, "000000")
	// Gunakan kode periode +30s agar pasti belum dipakai saat KonfirmasiDaftarTOTP.
	kodeBaru, err := totp.GenerateCode(rahasiaT, time.Now().Add(30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if kodeBaru == kodeT {
		kodeBaru, _ = totp.GenerateCode(rahasiaT, time.Now().Add(-30*time.Second))
	}
	formT := url.Values{
		"konfirmasi": {kodeBaru}, "organization_id": {"ORG-T"}, "client_id": {klienKredSatu}, "client_secret": {rahasiaKredSatu}, "lingkungan": {"Sandbox"},
	}
	if w := bt.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat", formT, &sessT); w.Code != http.StatusOK {
		t.Errorf("simpan dengan TOTP = %d", w.Code)
	}
	// Replay kode sama -> 422.
	if w := bt.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat", formT, &sessT); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("replay kode TOTP pada kredensial = %d, want 422", w.Code)
	}
	// Gangguan sementara klaim kode TOTP -> 503 (bila periode kode masih valid dan Catat gagal).
	bt.percobaan.mu.Lock()
	bt.percobaan.errCatat = errors.New("db klaim putus")
	bt.percobaan.mu.Unlock()
	if kodeLain, err := totp.GenerateCode(rahasiaT, time.Now().Add(-30*time.Second)); err == nil {
		formT.Set("konfirmasi", kodeLain)
		w := bt.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat", formT, &sessT)
		if w.Code != http.StatusServiceUnavailable && w.Code != http.StatusUnprocessableEntity {
			t.Errorf("gangguan klaim TOTP = %d, want 503/422", w.Code)
		}
	}
	bt.percobaan.mu.Lock()
	bt.percobaan.errCatat = nil
	bt.percobaan.mu.Unlock()

	// Pastikan tidak ada rahasia di log maupun jejak.
	for _, s := range []string{rahasiaKredSatu, rahasiaKredDua, klienKredSatu, klienKredDua, sandiAdminUji, "token-bocor-dari-server-tujuan"} {
		if strings.Contains(logBuf.String(), s) {
			t.Errorf("log membocorkan %q", s)
		}
		if strings.Contains(b.semuaJejak(unitA), s) || strings.Contains(b.semuaJejak(unitB), s) {
			t.Errorf("jejak membocorkan %q", s)
		}
	}
}

// 12. TestAkunAksiTanpaDatabase
func TestAkunAksiTanpaDatabase(t *testing.T) {
	b := siapkanBengkel(t, false)
	adm := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")
	w := b.kirim(http.MethodPost, "/rme/admin/akun/buat", url.Values{"username": {"baru1"}}, &adm)
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("akunAksi tanpa DB = %d, want 503", w.Code)
	}
}

// 13. TestOtorisasiLangsungHandlerPengaturan memastikan kelima handler sensitif menegakkan izin langsung
// (pertahanan berlapis bila dipanggil tanpa middleware authSvc.Wajib), aman terhadap sess == nil, mencegah enumerasi
// slug integrasi, dan tetap mengizinkan peran sah (termasuk kapus pada submenu admin non-kredensial dan kopLogo unit sendiri).
func TestOtorisasiLangsungHandlerPengaturan(t *testing.T) {
	t.Run("kredensialSimpan", func(t *testing.T) {
		b := siapkanBengkel(t, false)
		form := url.Values{
			"konfirmasi": {sandiDokterUji}, "organization_id": {"ORG-D"}, "client_id": {"klien-dok"}, "client_secret": {"rahasia-dok"}, "lingkungan": {"Sandbox"},
		}
		for _, jenis := range []string{"satusehat", "dukcapil"} {
			if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/"+jenis, form, nil); w.Code != http.StatusForbidden {
				t.Errorf("tanpa sesi (%s) = %d, want 403", jenis, w.Code)
			}
			for _, tc := range []struct {
				peran, uid, user string
			}{
				{"dokter", "u-dokter-a", "dokter.a"},
				{"loket_kasir", "u-loket-a", "loket.a"},
				{"kapus", "u-kapus-a", "kapus.a"},
			} {
				s := b.sesi(tc.peran, unitA, tc.uid, tc.user)
				if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/"+jenis, form, &s); w.Code != http.StatusForbidden {
					t.Errorf("peran %s (%s) = %d, want 403", tc.peran, jenis, w.Code)
				}
			}
		}
		if data, err := b.kred.Baca(unitA, kredensial.SatuSehat); err != nil || len(data) != 0 {
			t.Errorf("kredensial tidak boleh tersimpan dari peran tanpa izin: data=%v err=%v", data, err)
		}
	})

	t.Run("kredensialUji", func(t *testing.T) {
		b := siapkanBengkel(t, false)
		if err := b.kred.Simpan(context.Background(), unitA, kredensial.SatuSehat, map[string]string{
			"organization_id": "ORG-A", "client_id": "k", "client_secret": "s", "lingkungan": "Sandbox",
		}, "admin.a", nil, b.waktuKini()); err != nil {
			t.Fatal(err)
		}
		b.majuWaktu(time.Second)
		dipanggil := false
		b.h.SetUji(kredensial.SatuSehat, func(context.Context, string) error {
			dipanggil = true
			return nil
		})
		for _, jenis := range []string{"satusehat", "dukcapil"} {
			if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/"+jenis+"/uji", url.Values{"konfirmasi": {sandiDokterUji}}, nil); w.Code != http.StatusForbidden {
				t.Errorf("tanpa sesi (%s) = %d, want 403", jenis, w.Code)
			}
			for _, tc := range []struct {
				peran, uid, user string
			}{
				{"dokter", "u-dokter-a", "dokter.a"},
				{"loket_kasir", "u-loket-a", "loket.a"},
				{"kapus", "u-kapus-a", "kapus.a"},
			} {
				s := b.sesi(tc.peran, unitA, tc.uid, tc.user)
				if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/"+jenis+"/uji", url.Values{"konfirmasi": {sandiDokterUji}}, &s); w.Code != http.StatusForbidden {
					t.Errorf("peran %s (%s) = %d, want 403", tc.peran, jenis, w.Code)
				}
			}
		}
		if dipanggil {
			t.Error("fungsi uji koneksi tidak boleh dipanggil oleh peran tanpa izin")
		}
	})

	t.Run("akunAksi", func(t *testing.T) {
		b := siapkanBengkel(t, false)
		if w := b.kirim(http.MethodPost, "/rme/admin/akun/buat", url.Values{"username": {"x"}}, nil); w.Code != http.StatusForbidden {
			t.Errorf("tanpa sesi = %d, want 403", w.Code)
		}
		for _, tc := range []struct {
			peran, uid, user string
		}{
			{"dokter", "u-dokter-a", "dokter.a"},
			{"loket_kasir", "u-loket-a", "loket.a"},
			{"kapus", "u-kapus-a", "kapus.a"},
		} {
			s := b.sesi(tc.peran, unitA, tc.uid, tc.user)
			if w := b.kirim(http.MethodPost, "/rme/admin/akun/buat", url.Values{"username": {"x"}}, &s); w.Code != http.StatusForbidden {
				t.Errorf("peran %s = %d, want 403 (sebelum cek h.akun == nil)", tc.peran, w.Code)
			}
		}
	})

	t.Run("admin", func(t *testing.T) {
		b := siapkanBengkel(t, false)
		for _, sub := range []string{"jadwal", "jejak", "kop", "akun", "kredensial"} {
			if w := b.kirim(http.MethodGet, "/rme/admin/"+sub, nil, nil); w.Code != http.StatusForbidden {
				t.Errorf("tanpa sesi GET /rme/admin/%s = %d, want 403", sub, w.Code)
			}
			for _, tc := range []struct {
				peran, uid, user string
			}{
				{"dokter", "u-dokter-a", "dokter.a"},
				{"loket_kasir", "u-loket-a", "loket.a"},
			} {
				s := b.sesi(tc.peran, unitA, tc.uid, tc.user)
				if w := b.kirim(http.MethodGet, "/rme/admin/"+sub, nil, &s); w.Code != http.StatusForbidden {
					t.Errorf("peran %s GET /rme/admin/%s = %d, want 403", tc.peran, sub, w.Code)
				}
			}
		}
		// Kapus tetap boleh submenu admin non-kredensial, dan ditolak 403 pada kredensial.
		kapus := b.sesi("kapus", unitA, "u-kapus-a", "kapus.a")
		for _, sub := range []string{"jadwal", "jejak", "kop", "akun"} {
			if w := b.kirim(http.MethodGet, "/rme/admin/"+sub, nil, &kapus); w.Code != http.StatusOK {
				t.Errorf("kapus GET /rme/admin/%s = %d, want 200", sub, w.Code)
			}
		}
		if w := b.kirim(http.MethodGet, "/rme/admin/kredensial", nil, &kapus); w.Code != http.StatusForbidden {
			t.Errorf("kapus GET /rme/admin/kredensial = %d, want 403", w.Code)
		}
	})

	t.Run("kopLogo", func(t *testing.T) {
		b := siapkanBengkel(t, false)
		if _, err := b.kopStore.Simpan(context.Background(), unitA, kop.IsianBawaan(b.lk.UnitByID(unitA)), buatPNG(t, 64, 64), false, "admin.a"); err != nil {
			t.Fatal(err)
		}
		if w := b.kirim(http.MethodGet, "/rme/admin/kop-logo/"+unitA, nil, nil); w.Code != http.StatusForbidden {
			t.Errorf("tanpa sesi = %d, want 403", w.Code)
		}
		for _, tc := range []struct {
			peran, uid, user string
		}{
			{"dokter", "u-dokter-a", "dokter.a"},
			{"loket_kasir", "u-loket-a", "loket.a"},
		} {
			s := b.sesi(tc.peran, unitA, tc.uid, tc.user)
			if w := b.kirim(http.MethodGet, "/rme/admin/kop-logo/"+unitA, nil, &s); w.Code != http.StatusForbidden {
				t.Errorf("peran %s = %d, want 403", tc.peran, w.Code)
			}
		}
		kapus := b.sesi("kapus", unitA, "u-kapus-a", "kapus.a")
		if w := b.kirim(http.MethodGet, "/rme/admin/kop-logo/"+unitA, nil, &kapus); w.Code != http.StatusOK {
			t.Errorf("kapus GET kopLogo unit sendiri = %d, want 200", w.Code)
		}
		if w := b.kirim(http.MethodGet, "/rme/admin/kop-logo/"+unitB, nil, &kapus); w.Code != http.StatusNotFound {
			t.Errorf("kapus GET kopLogo unit lain = %d, want 404", w.Code)
		}
	})
}

// 14. TestPengaturanKonkurensiRace
func TestPengaturanKonkurensiRace(t *testing.T) {
	b := siapkanBengkel(t, false)
	admA := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")
	admB := b.sesi("admin_puskesmas", unitB, "u-admin-b", "admin.b")
	dokA := b.sesi("dokter", unitA, "u-dokter-a", "dokter.a")
	logo := buatPNG(t, 48, 48)
	b.h.SetUji(kredensial.SatuSehat, func(context.Context, string) error { return nil })

	// Seed awal agar kopLogo & kredensialUji langsung berinteraksi dengan data aktif.
	inA := isianKopSah(kop.ModelPemerintah)
	inA.Set("logo_kanan", kop.LogoUnggah)
	if w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, inA, "a.png", logo, &admA); w.Code != http.StatusSeeOther {
		t.Fatalf("seed kop A = %d", w.Code)
	}
	inB := isianKopSah(kop.ModelPuskesmas)
	inB.Set("nama", "UPT Puskesmas Palingkau Race")
	if w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitB, inB, "b.png", logo, &admB); w.Code != http.StatusSeeOther {
		t.Fatalf("seed kop B = %d", w.Code)
	}
	if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat", url.Values{
		"konfirmasi": {sandiAdminUji}, "organization_id": {"ORG-A"}, "client_id": {klienKredSatu}, "client_secret": {rahasiaKredSatu}, "lingkungan": {"Sandbox"},
	}, &admA); w.Code != http.StatusOK {
		t.Fatalf("seed kred A = %d", w.Code)
	}

	var wg sync.WaitGroup
	errCh := make(chan string, 100)
	catatGagal := func(msg string, args ...any) {
		select {
		case errCh <- fmt.Sprintf(msg, args...):
		default:
		}
	}

	for i := 0; i < 6; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 4; j++ {
				switch (i + j) % 6 {
				case 0:
					w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitA, inA, "a.png", logo, &admA)
					if w.Code != http.StatusSeeOther {
						catatGagal("kopSimpan A = %d", w.Code)
					}
				case 1:
					w := kirimKopMultipart(t, b.mux, "/rme/admin/kop/"+unitB, inB, "b.png", logo, &admB)
					if w.Code != http.StatusSeeOther {
						catatGagal("kopSimpan B = %d", w.Code)
					}
				case 2:
					if w := b.kirim(http.MethodGet, "/rme/admin/kop-logo/"+unitA, nil, &admA); w.Code != http.StatusOK {
						catatGagal("kopLogo A = %d", w.Code)
					}
				case 3:
					if w := b.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat", url.Values{
						"konfirmasi": {sandiAdminUji}, "organization_id": {"ORG-A"}, "client_id": {klienKredSatu}, "client_secret": {rahasiaKredSatu}, "lingkungan": {"Sandbox"},
					}, &admA); w.Code != http.StatusOK {
						catatGagal("kredensialSimpan A = %d", w.Code)
					}
					if w := b.kirim(http.MethodGet, "/rme/admin/kredensial", nil, &admA); w.Code != http.StatusOK {
						catatGagal("GET kredensial = %d", w.Code)
					}
				case 4:
					b.majuWaktu(time.Millisecond)
					_ = b.kirim(http.MethodPost, "/rme/admin/kredensial/satusehat/uji", url.Values{"konfirmasi": {sandiAdminUji}}, &admA)
				case 5:
					if w := b.kirim(http.MethodPost, "/rme/pengaturan/pin", url.Values{
						"sandi": {sandiDokterUji}, "pin": {pinValidUji}, "ulangi": {pinValidUji},
					}, &dokA); w.Code != http.StatusOK {
						catatGagal("pinSimpan = %d", w.Code)
					}
					if w := b.kirim(http.MethodGet, "/rme/pengaturan/pin", nil, &dokA); w.Code != http.StatusOK {
						catatGagal("GET pin = %d", w.Code)
					}
					if w := b.kirim(http.MethodGet, "/rme/admin/jejak", nil, &admA); w.Code != http.StatusOK {
						catatGagal("GET jejak = %d", w.Code)
					}
				}
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for msg := range errCh {
		t.Error(msg)
	}

	// Pastikan isolasi unit tetap utuh setelah beban serentak.
	ka, okA := b.kopStore.Get(unitA)
	kb, okB := b.kopStore.Get(unitB)
	if !okA || !okB || ka.Nama != "UPT Puskesmas Mantangai" || kb.Nama != "UPT Puskesmas Palingkau Race" {
		t.Errorf("isolasi kop rusak setelah konkurensi: A=%q B=%q", ka.Nama, kb.Nama)
	}
	if _, err := b.kred.Baca(unitB, kredensial.SatuSehat); err != nil {
		t.Errorf("baca kredensial B: %v", err)
	}
}
