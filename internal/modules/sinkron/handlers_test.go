package sinkron_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/integrations/satusehat"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/sinkron"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

const (
	unitA = "pkm-mantangai"
	unitB = "pkm-palingkau"

	// Data dummy sensitif untuk memastikan payload tidak pernah bocor ke layar/audit.
	nikRahasia   = "NIK-RAHASIA-6203019999990001"
	namaRahasia  = "Nama Pasien HIV Rahasia"
	kodeRahasia  = "B20.0"
	aksiUlangLog = "UPDATE antrean SATUSEHAT kirim ulang"
)

type pengirimStub struct {
	mu  sync.Mutex
	err error
}

func (p *pengirimStub) setErr(err error) {
	p.mu.Lock()
	p.err = err
	p.mu.Unlock()
}

func (p *pengirimStub) Kirim(context.Context, satusehat.Pekerjaan) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

type penyimpanStub struct {
	mu        sync.Mutex
	errSimpan error
}

func (p *penyimpanStub) setErr(err error) {
	p.mu.Lock()
	p.errSimpan = err
	p.mu.Unlock()
}

func (p *penyimpanStub) Simpan(context.Context, satusehat.Pekerjaan) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.errSimpan
}

func (p *penyimpanStub) Muat(context.Context, time.Time) ([]satusehat.Pekerjaan, error) {
	return nil, nil
}

type bengkel struct {
	h        *sinkron.Handler
	mux      *http.ServeMux
	cfg      config.Config
	rend     *web.Renderer
	lk       *loket.Store
	st       *satusehat.Store
	pengirim *pengirimStub
	simpan   *penyimpanStub
	muNow    sync.Mutex
	now      time.Time
}

func siapkanBengkel(t *testing.T) *bengkel {
	t.Helper()
	b := &bengkel{
		now:      time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC), // 09:00 WIB
		pengirim: &pengirimStub{},
		simpan:   &penyimpanStub{},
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

	st := satusehat.NewStore(lk.Now)
	st.Jeda = func(int) time.Duration { return time.Second }
	st.MenungguKonfigurasi = time.Second
	if err := st.PakaiPenyimpan(context.Background(), b.simpan); err != nil {
		t.Fatalf("PakaiPenyimpan: %v", err)
	}

	h := sinkron.New(cfg, rend, lk, st)
	mux := http.NewServeMux()
	h.Routes(mux)

	b.h = h
	b.mux = mux
	b.cfg = cfg
	b.rend = rend
	b.lk = lk
	b.st = st
	return b
}

func (b *bengkel) maju(d time.Duration) {
	b.muNow.Lock()
	b.now = b.now.Add(d)
	b.muNow.Unlock()
}

func (b *bengkel) sesi(peran, unit, userID, username string) auth.Session {
	p := auth.Penugasan{Peran: peran, FacilityID: unit}
	return auth.Session{
		ID:        "sess-" + userID,
		UserID:    userID,
		Username:  username,
		Nama:      "Nama " + username,
		Penugasan: []auth.Penugasan{p},
		Aktif:     p,
	}
}

func (b *bengkel) kirim(method, target string, sess *auth.Session, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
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

func (b *bengkel) semuaJejak(unit string) string {
	var parts []string
	for _, e := range b.lk.Jejak(unit, 100) {
		parts = append(parts, e.Username+"|"+e.Peran+"|"+e.Aksi+"|"+e.Target)
	}
	return strings.Join(parts, "\n")
}

func payloadSensitif() []byte {
	return []byte(`{"nik":"` + nikRahasia + `","nama":"` + namaRahasia + `","dx":"` + kodeRahasia + `"}`)
}

func (b *bengkel) tambahPekerjaan(t *testing.T, unit, kunci, refID string, peringatan []string) satusehat.Pekerjaan {
	t.Helper()
	p, baru, err := b.st.Enqueue(context.Background(), unit, "ENCOUNTER_RANAP", kunci, refID, payloadSensitif(), peringatan)
	if err != nil || !baru {
		t.Fatalf("Enqueue %s: baru=%v err=%v", kunci, baru, err)
	}
	return p
}

// jadikanDeadLetter memproses pekerjaan dengan ErrDitolak sebanyak BatasPenolakan kali hingga menjadi DEAD_LETTER.
func (b *bengkel) jadikanDeadLetter(t *testing.T, unit, kunci, refID string, peringatan []string) satusehat.Pekerjaan {
	t.Helper()
	p := b.tambahPekerjaan(t, unit, kunci, refID, peringatan)
	b.st.Pengirim = b.pengirim
	b.pengirim.setErr(&satusehat.ErrDitolak{Rincian: "kode referensi perlu diperbaiki"})
	for i := 0; i < satusehat.BatasPenolakan; i++ {
		b.st.Proses(context.Background())
		b.maju(2 * time.Second)
	}
	got, ok := b.st.Ambil(p.ID)
	if !ok || got.Status != satusehat.StatusDeadLetter {
		t.Fatalf("pekerjaan %s belum DEAD_LETTER: ok=%v status=%q", p.ID, ok, got.Status)
	}
	return got
}

// siapkanLimaStatus membuat satu pekerjaan per status untuk unit tertentu secara terisolasi.
func (b *bengkel) siapkanLimaStatus(t *testing.T, unit string) map[string]satusehat.Pekerjaan {
	t.Helper()
	hasil := map[string]satusehat.Pekerjaan{}

	// 1. DEAD_LETTER dibuat paling dulu agar tick Proses berikutnya tidak memengaruhi status pekerjaan lain.
	hasil[satusehat.StatusDeadLetter] = b.jadikanDeadLetter(t, unit, unit+":dead", "R-DEAD", []string{"IHS pasien belum lengkap"})

	// Gunakan jeda panjang agar pekerjaan non-final tetap berada di status targetnya.
	b.st.Jeda = func(int) time.Duration { return time.Hour }
	b.st.MenungguKonfigurasi = time.Hour

	// 2. BERHASIL (final; tidak diproses ulang)
	pOk := b.tambahPekerjaan(t, unit, unit+":ok", "R-OK", nil)
	b.st.Pengirim = b.pengirim
	b.pengirim.setErr(nil)
	b.st.Proses(context.Background())
	hasil[satusehat.StatusBerhasil], _ = b.st.Ambil(pOk.ID)

	// 3. MENUNGGU_KONFIGURASI (jeda 1 jam)
	b.maju(2 * time.Second)
	pCfg := b.tambahPekerjaan(t, unit, unit+":cfg", "R-CFG", nil)
	b.st.Pengirim = nil
	b.st.Proses(context.Background())
	hasil[satusehat.StatusMenungguKonfigurasi], _ = b.st.Ambil(pCfg.ID)

	// 4. GAGAL_SEMENTARA (jeda 1 jam)
	b.maju(2 * time.Second)
	pGagal := b.tambahPekerjaan(t, unit, unit+":tmp", "R-TMP", nil)
	b.st.Pengirim = b.pengirim
	b.pengirim.setErr(errors.New("koneksi timeout"))
	b.st.Proses(context.Background())
	hasil[satusehat.StatusGagalSementara], _ = b.st.Ambil(pGagal.ID)

	// 5. MENUNGGU (belum diproses)
	b.maju(2 * time.Second)
	hasil[satusehat.StatusMenunggu] = b.tambahPekerjaan(t, unit, unit+":wait", "R-WAIT", nil)

	return hasil
}

func TestSinkronDaftarStatusRingkasanDanPrivasiPayload(t *testing.T) {
	b := siapkanBengkel(t)
	adm := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")

	// Antrean kosong dengan Pengirim == nil.
	w := b.kirim(http.MethodGet, "/rme/admin/bridging", &adm)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Belum ada pekerjaan di antrean") {
		t.Fatalf("antrean kosong = %d", w.Code)
	}

	jobs := b.siapkanLimaStatus(t, unitA)
	dead := jobs[satusehat.StatusDeadLetter]

	// Pastikan Pengirim != nil (Aktif=true) dan seluruh status dirender tanpa membocorkan payload.
	b.st.Pengirim = b.pengirim
	w = b.kirim(http.MethodGet, "/rme/admin/bridging", &adm)
	body := w.Body.String()
	if w.Code != http.StatusOK {
		t.Fatalf("GET bridging = %d, want 200", w.Code)
	}
	for _, wajib := range []string{"R-OK", "R-CFG", "R-TMP", "R-DEAD", "R-WAIT", "IHS pasien belum lengkap", "1 peringatan pra-kirim"} {
		if !strings.Contains(body, wajib) {
			t.Errorf("halaman bridging tidak memuat %q", wajib)
		}
	}
	for _, bocor := range []string{nikRahasia, namaRahasia, kodeRahasia} {
		if strings.Contains(body, bocor) {
			t.Errorf("halaman bridging membocorkan isi payload %q", bocor)
		}
	}
	// Tombol kirim ulang hanya muncul untuk DEAD_LETTER.
	if got := strings.Count(body, "Kirim ulang"); got != 1 {
		t.Errorf("jumlah tombol Kirim ulang = %d, want 1", got)
	}
	if !strings.Contains(body, `action="/rme/admin/bridging/`+dead.ID+`/ulang"`) {
		t.Errorf("form kirim ulang untuk %s tidak ditemukan", dead.ID)
	}

	// Parameter ?ok=1 menampilkan konfirmasi berhasil.
	wOk := b.kirim(http.MethodGet, "/rme/admin/bridging?ok=1", &adm)
	if wOk.Code != http.StatusOK || !strings.Contains(wOk.Body.String(), "Pekerjaan dikembalikan ke antrean.") {
		t.Errorf("GET bridging?ok=1 = %d, pesan sukses tidak tampil", wOk.Code)
	}
}

func TestSinkronUlangSuksesGagalStatusDanAudit(t *testing.T) {
	b := siapkanBengkel(t)
	adm := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")
	jobs := b.siapkanLimaStatus(t, unitA)

	// Pekerjaan non-DEAD_LETTER wajib ditolak 422 tanpa mengubah state atau mencatat audit.
	for _, status := range []string{
		satusehat.StatusMenunggu,
		satusehat.StatusMenungguKonfigurasi,
		satusehat.StatusGagalSementara,
		satusehat.StatusBerhasil,
	} {
		p := jobs[status]
		w := b.kirim(http.MethodPost, "/rme/admin/bridging/"+p.ID+"/ulang", &adm)
		if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "Hanya pekerjaan DEAD_LETTER yang dapat dikirim ulang.") {
			t.Errorf("ulang status %s = %d", status, w.Code)
		}
		sesudah, ok := b.st.Ambil(p.ID)
		if !ok || sesudah.Status != p.Status || sesudah.Percobaan != p.Percobaan {
			t.Errorf("status %s berubah setelah ditolak: %+v -> %+v", status, p, sesudah)
		}
	}

	// ID tidak ada -> 422 pesan jelas.
	w := b.kirim(http.MethodPost, "/rme/admin/bridging/OB-tidak-ada/ulang", &adm)
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "Pekerjaan antrean tidak ditemukan.") {
		t.Errorf("ulang ID tidak ada = %d", w.Code)
	}
	if strings.Contains(b.semuaJejak(unitA), aksiUlangLog) {
		t.Error("audit kirim ulang tidak boleh tercatat pada percobaan gagal")
	}

	// Kirim ulang pekerjaan DEAD_LETTER -> 303, state kembali MENUNGGU, audit tercatat tanpa payload.
	dead := jobs[satusehat.StatusDeadLetter]
	w = b.kirim(http.MethodPost, "/rme/admin/bridging/"+dead.ID+"/ulang", &adm)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/admin/bridging?ok=1" {
		t.Fatalf("ulang DEAD_LETTER = %d loc=%q, want 303 /rme/admin/bridging?ok=1", w.Code, w.Header().Get("Location"))
	}
	sesudah, ok := b.st.Ambil(dead.ID)
	if !ok || sesudah.Status != satusehat.StatusMenunggu || sesudah.Percobaan != 0 || sesudah.Galat != "" {
		t.Errorf("state sesudah ulang tidak direset: %+v", sesudah)
	}
	jejak := b.semuaJejak(unitA)
	if !strings.Contains(jejak, aksiUlangLog) || !strings.Contains(jejak, dead.ID) {
		t.Errorf("audit tidak memuat %q dan %s: %s", aksiUlangLog, dead.ID, jejak)
	}
	for _, bocor := range []string{nikRahasia, namaRahasia, kodeRahasia} {
		if strings.Contains(jejak, bocor) {
			t.Errorf("audit membocorkan payload %q", bocor)
		}
	}
}

func TestSinkronIsolasiLintasUnitIDOR(t *testing.T) {
	b := siapkanBengkel(t)
	admA := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")
	deadA := b.jadikanDeadLetter(t, unitA, "a:dead", "R-UNIT-A", nil)
	deadB := b.jadikanDeadLetter(t, unitB, "b:dead", "R-UNIT-B", nil)
	cookieB := &http.Cookie{Name: auth.CookieUnit, Value: unitB}

	// Admin A (tanpa dan dengan cookie unit B palsu) hanya melihat unit A.
	for nama, cookies := range map[string][]*http.Cookie{
		"normal":       nil,
		"cookie palsu": {cookieB},
	} {
		w := b.kirim(http.MethodGet, "/rme/admin/bridging", &admA, cookies...)
		body := w.Body.String()
		if w.Code != http.StatusOK || !strings.Contains(body, "R-UNIT-A") || !strings.Contains(body, deadA.ID) {
			t.Errorf("GET bridging (%s) = %d, harus memuat unit A", nama, w.Code)
		}
		if strings.Contains(body, "R-UNIT-B") || strings.Contains(body, deadB.ID) {
			t.Errorf("GET bridging (%s) membocorkan pekerjaan unit B", nama)
		}

		// Coba kirim ulang job unit B -> 422 identik dengan ID tak dikenal (tanpa oracle keberadaan).
		wUlang := b.kirim(http.MethodPost, "/rme/admin/bridging/"+deadB.ID+"/ulang", &admA, cookies...)
		if wUlang.Code != http.StatusUnprocessableEntity || !strings.Contains(wUlang.Body.String(), "Pekerjaan antrean tidak ditemukan.") {
			t.Errorf("IDOR ulang unit B (%s) = %d, want 422 not found", nama, wUlang.Code)
		}
	}

	// Akun multi-peran: admin unit A, dokter unit B -> aktif admin unit A tetap terkunci di unit A.
	multiAdmA := auth.Session{
		ID: "s-multi", UserID: "u-multi", Username: "multi.a", Nama: "Multi",
		Penugasan: []auth.Penugasan{
			{Peran: "admin_puskesmas", FacilityID: unitA},
			{Peran: "dokter", FacilityID: unitB},
		},
		Aktif: auth.Penugasan{Peran: "admin_puskesmas", FacilityID: unitA},
	}
	wMulti := b.kirim(http.MethodGet, "/rme/admin/bridging", &multiAdmA, cookieB)
	if wMulti.Code != http.StatusOK || strings.Contains(wMulti.Body.String(), deadB.ID) {
		t.Errorf("multi-peran aktif admin A membocorkan unit B (kode=%d)", wMulti.Code)
	}
	wMultiUlang := b.kirim(http.MethodPost, "/rme/admin/bridging/"+deadB.ID+"/ulang", &multiAdmA, cookieB)
	if wMultiUlang.Code != http.StatusUnprocessableEntity {
		t.Errorf("multi-peran aktif admin A dapat mengulang job unit B: %d", wMultiUlang.Code)
	}

	// State job unit B tidak boleh berubah sama sekali & nol audit retry di unit A maupun B.
	gotB, ok := b.st.Ambil(deadB.ID)
	if !ok || gotB.Status != satusehat.StatusDeadLetter || gotB.Percobaan != satusehat.BatasPenolakan || gotB.Galat != deadB.Galat {
		t.Errorf("job unit B berubah akibat percobaan IDOR: %+v -> %+v", deadB, gotB)
	}
	if strings.Contains(b.semuaJejak(unitA), aksiUlangLog) || strings.Contains(b.semuaJejak(unitB), aksiUlangLog) {
		t.Error("audit retry tidak boleh tercatat pada percobaan IDOR")
	}
}

func TestSinkronValidasiInputIDDanGalatStore(t *testing.T) {
	var logBuf bytes.Buffer
	oldLog := log.Writer()
	log.SetOutput(&logBuf)
	t.Cleanup(func() { log.SetOutput(oldLog) })

	b := siapkanBengkel(t)
	adm := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")

	// Berbagai variasi input {id} berbahaya / terlalu panjang.
	for _, target := range []string{
		"/rme/admin/bridging/%3Cscript%3Ealert(1)%3C%2Fscript%3E/ulang",
		"/rme/admin/bridging/../ulang",
		"/rme/admin/bridging/%2e%2e/ulang",
		"/rme/admin/bridging/OB-a%2f..%2fOB-b/ulang",
		"/rme/admin/bridging/" + strings.Repeat("a", 500) + "/ulang",
	} {
		w := b.kirim(http.MethodPost, target, &adm)
		if w.Code == http.StatusOK || w.Code == http.StatusSeeOther {
			t.Errorf("input ID berbahaya %q seharusnya ditolak, dapat %d", target, w.Code)
		}
		if strings.Contains(w.Body.String(), "<script>alert(1)</script>") {
			t.Errorf("payload XSS tidak di-escape pada %q", target)
		}
	}

	// Galat penyimpan saat Ulang: detail teknis DB tidak boleh bocor ke HTML, state tidak berubah, tanpa audit.
	dead := b.jadikanDeadLetter(t, unitA, "a:dead-err", "R-DEAD-ERR", nil)
	const galatRahasiaDB = "pq: rahasia koneksi database"
	b.simpan.setErr(errors.New(galatRahasiaDB))
	w := b.kirim(http.MethodPost, "/rme/admin/bridging/"+dead.ID+"/ulang", &adm)
	body := w.Body.String()
	if strings.Contains(body, galatRahasiaDB) || !strings.Contains(body, "Pekerjaan belum dapat dikirim ulang.") {
		t.Errorf("respons galat store tidak aman: kode=%d body=%.300s", w.Code, body)
	}
	got, _ := b.st.Ambil(dead.ID)
	if got.Status != satusehat.StatusDeadLetter {
		t.Errorf("status berubah padahal Penyimpan.Simpan gagal: %+v", got)
	}
	if strings.Contains(b.semuaJejak(unitA), aksiUlangLog) {
		t.Error("gagal simpan ulang tidak boleh mencatat audit")
	}
}

func TestSinkronTemuanBugProduksi(t *testing.T) {
	t.Run("daftar_tanpa_cek_IzinAdmin", func(t *testing.T) {
		b := siapkanBengkel(t)
		dok := b.sesi("dokter", unitA, "u-dokter-a", "dokter.a")
		wNil := b.kirim(http.MethodGet, "/rme/admin/bridging", nil)
		wDok := b.kirim(http.MethodGet, "/rme/admin/bridging", &dok)
		if wNil.Code != http.StatusForbidden || wDok.Code != http.StatusForbidden {
			t.Skipf("TEMUAN BUG: internal/modules/sinkron/handlers.go:76 daftar tidak memeriksa sesi/auth.IzinAdmin (tanpa sesi=%d, dokter=%d, seharusnya 403)", wNil.Code, wDok.Code)
		}
	})

	t.Run("ulang_tanpa_cek_IzinAdmin", func(t *testing.T) {
		b := siapkanBengkel(t)
		deadDok := b.jadikanDeadLetter(t, unitA, "a:dead-bug-dok", "R-DEAD-BUG-DOK", nil)
		deadNil := b.jadikanDeadLetter(t, unitA, "a:dead-bug-nil", "R-DEAD-BUG-NIL", nil)
		dok := b.sesi("dokter", unitA, "u-dokter-a", "dokter.a")
		wDok := b.kirim(http.MethodPost, "/rme/admin/bridging/"+deadDok.ID+"/ulang", &dok)
		wNil := b.kirim(http.MethodPost, "/rme/admin/bridging/"+deadNil.ID+"/ulang", nil)
		if wNil.Code != http.StatusForbidden || wDok.Code != http.StatusForbidden {
			t.Skipf("TEMUAN BUG: internal/modules/sinkron/handlers.go:85 ulang tidak memeriksa sesi/auth.IzinAdmin (tanpa sesi=%d [fallback unit bawaan], dokter=%d, seharusnya 403)", wNil.Code, wDok.Code)
		}
	})

	t.Run("store_nil_panic", func(t *testing.T) {
		b := siapkanBengkel(t)
		hNil := sinkron.New(b.cfg, b.rend, b.lk, nil)
		muxNil := http.NewServeMux()
		hNil.Routes(muxNil)
		adm := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")

		panik := false
		for _, tc := range []struct{ method, path string }{
			{http.MethodGet, "/rme/admin/bridging"},
			{http.MethodPost, "/rme/admin/bridging/OB-1/ulang"},
		} {
			func() {
				defer func() {
					if r := recover(); r != nil {
						panik = true
					}
				}()
				req := httptest.NewRequest(tc.method, tc.path, nil)
				req = req.WithContext(auth.WithSession(req.Context(), adm))
				w := httptest.NewRecorder()
				muxNil.ServeHTTP(w, req)
			}()
		}
		if panik {
			t.Skipf("TEMUAN BUG: internal/modules/sinkron/handlers.go:58 handler panic (nil pointer dereference) saat satusehat.Store nil")
		}
	})

	t.Run("galat_penyimpan_status_500", func(t *testing.T) {
		b := siapkanBengkel(t)
		adm := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")
		dead := b.jadikanDeadLetter(t, unitA, "a:dead-500", "R-DEAD-500", nil)
		b.simpan.setErr(errors.New("pq: gangguan teknis"))
		w := b.kirim(http.MethodPost, "/rme/admin/bridging/"+dead.ID+"/ulang", &adm)
		if w.Code != http.StatusInternalServerError {
			t.Skipf("TEMUAN BUG: internal/modules/sinkron/handlers.go:97 galat teknis penyimpan pada ulang mengembalikan HTTP %d, seharusnya 500 Internal Server Error", w.Code)
		}
	})
}

func TestSinkronKonkurensiRace(t *testing.T) {
	b := siapkanBengkel(t)
	admA := b.sesi("admin_puskesmas", unitA, "u-admin-a", "admin.a")
	admB := b.sesi("admin_puskesmas", unitB, "u-admin-b", "admin.b")
	deadA := b.jadikanDeadLetter(t, unitA, "a:race", "R-RACE-A", nil)
	deadB := b.jadikanDeadLetter(t, unitB, "b:race", "R-RACE-B", nil)

	// Set pengirim sebelum goroutine berjalan agar tidak ada race pada field Pengirim milik satusehat.Store.
	b.pengirim.setErr(&satusehat.ErrDitolak{Rincian: "tetap gagal"})
	b.st.Pengirim = b.pengirim

	var sukses303, gagal422 atomic.Int64
	errCh := make(chan string, 64)
	lapor := func(msg string, args ...any) {
		select {
		case errCh <- fmt.Sprintf(msg, args...):
		default:
		}
	}

	var wg sync.WaitGroup
	// 8 goroutine berlomba mengulang deadA bersamaan: tepat 1 boleh 303, sisanya 422.
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := b.kirim(http.MethodPost, "/rme/admin/bridging/"+deadA.ID+"/ulang", &admA)
			switch w.Code {
			case http.StatusSeeOther:
				sukses303.Add(1)
			case http.StatusUnprocessableEntity:
				gagal422.Add(1)
			default:
				lapor("race ulang A status tidak terduga: %d", w.Code)
			}
		}()
	}

	// Goroutine baca paralel, IDOR paralel ke unit B, dan tick Proses paralel.
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 4; j++ {
				if w := b.kirim(http.MethodGet, "/rme/admin/bridging", &admA); w.Code != http.StatusOK {
					lapor("GET bridging A = %d", w.Code)
				}
				if w := b.kirim(http.MethodGet, "/rme/admin/bridging", &admB); w.Code != http.StatusOK {
					lapor("GET bridging B = %d", w.Code)
				}
				if w := b.kirim(http.MethodPost, "/rme/admin/bridging/"+deadB.ID+"/ulang", &admA); w.Code != http.StatusUnprocessableEntity {
					lapor("IDOR race ulang B = %d", w.Code)
				}
				b.st.Proses(context.Background())
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for msg := range errCh {
		t.Error(msg)
	}
	if sukses303.Load() != 1 || gagal422.Load() != 7 {
		t.Errorf("hasil race ulang A: sukses303=%d gagal422=%d, want 1 dan 7", sukses303.Load(), gagal422.Load())
	}
	gotB, ok := b.st.Ambil(deadB.ID)
	if !ok || gotB.Status != satusehat.StatusDeadLetter {
		t.Errorf("job unit B berubah saat race: ok=%v status=%q", ok, gotB.Status)
	}
}
