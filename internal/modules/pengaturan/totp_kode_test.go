package pengaturan_test

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/manajemen"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pengaturan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// sandiKapusUji adalah sandi akun uji kapus.uji; konstanta bernama agar tidak terbaca sebagai rahasia oleh gitleaks.
const sandiKapusUji = "sandi-kapus-123"

type hasherCepat struct{}

func (hasherCepat) Hash(p string) (string, error)    { return "h:" + p, nil }
func (hasherCepat) Verify(p, e string) (bool, error) { return e == "h:"+p, nil }

// penyimpanKode melengkapi MemUsers dengan penyimpan kode pasang (meniru semantik SQL).
type penyimpanKode struct {
	*auth.MemUsers
	mu     sync.Mutex
	hash   map[int64]string
	pakai  map[int64]bool
	hingga time.Time
}

func (p *penyimpanKode) KodePasangAktif(userID string, sekarang time.Time) (auth.KodePasang, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, h := range p.hash {
		if !p.pakai[id] && p.hingga.After(sekarang) {
			return auth.KodePasang{ID: id, Hash: h, Kedaluwarsa: p.hingga}, true, nil
		}
	}
	return auth.KodePasang{}, false, nil
}

func (p *penyimpanKode) PakaiKodePasang(id int64, _ time.Time) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pakai[id] {
		return false, nil
	}
	p.pakai[id] = true
	return true, nil
}

func (p *penyimpanKode) CatatGagalKodePasang(int64) error { return nil }

type bengkelTOTP struct {
	mux  http.Handler
	svc  *auth.Service
	sess auth.Session
}

// siapkanTOTP merangkai halaman /rme/totp. denganKode memakai penyimpan kode pasang (seperti Postgres); tanpa itu
// penyimpanan memori (perilaku lama). punyaTOTP menandai akun yang sudah memasang autentikator.
func siapkanTOTP(t *testing.T, denganKode, punyaTOTP bool) (bengkelTOTP, string) {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	wil, err := publicportal.LoadWilayah(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	funcs := publicportal.Funcs(rmekapuas.Assets)
	for _, f := range []map[string]any{loket.Funcs(), rajal.Funcs(), ranap.Funcs(), manajemen.Funcs()} {
		for k, v := range f {
			funcs[k] = v
		}
	}
	funcs["persen"] = laporan.TeksPersen
	funcs["menuAtas"] = workspace.MenuAtas
	funcs["izin"] = workspace.Boleh
	rend, err := web.NewRenderer(rmekapuas.Assets, funcs)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env = "staging"

	mem := auth.NewMemUsers(auth.User{ID: "u-kapus", Username: "kapus.uji", Nama: "Kapus", PasswordHash: "h:sandi-kapus-123", Aktif: true, PunyaTOTP: punyaTOTP,
		Penugasan: []auth.Penugasan{{Peran: "kapus", FacilityID: "pkm-mantangai"}}})
	var users auth.UserStore = mem
	var kode string
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	kunci, err := auth.KunciDariBase64(base64.StdEncoding.EncodeToString(b))
	if err != nil {
		t.Fatal(err)
	}
	if denganKode {
		pk := &penyimpanKode{MemUsers: mem, hash: map[int64]string{}, pakai: map[int64]bool{}, hingga: time.Now().Add(auth.MasaBerlakuKodePasang)}
		if kode, err = auth.KodePasangAcak(); err != nil {
			t.Fatal(err)
		}
		h, err := auth.HashKodePasang(hasherCepat{}, kunci, "u-kapus", kode)
		if err != nil {
			t.Fatal(err)
		}
		pk.hash[1] = h
		users = pk
	}
	svc, err := auth.NewService(users, hasherCepat{}, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	svc.TOTP = auth.NewTOTP(kunci, "SIKDA-RME Kapuas")
	sess, err := svc.Masuk(auth.Permintaan{Username: "kapus.uji", Password: sandiKapusUji, IP: "3.3.3.3"})
	if err != nil {
		t.Fatal(err)
	}
	h := pengaturan.New(cfg, rend, lk, cat, wil)
	h.SetAuth(svc)
	mux := http.NewServeMux()
	h.Routes(mux)
	return bengkelTOTP{mux: mux, svc: svc, sess: sess}, kode
}

// kirim meniru middleware: sesi dibaca ulang dari penyimpanan sesi pada setiap permintaan.
func (b bengkelTOTP) kirim(t *testing.T, method string, form url.Values) (int, string, http.Header) {
	t.Helper()
	var r *http.Request
	if method == http.MethodPost {
		r = httptest.NewRequest(method, "/rme/totp", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		r = httptest.NewRequest(method, "/rme/totp", nil)
	}
	sess, ok := b.svc.Sessions.Get(b.sess.ID)
	if !ok {
		t.Fatal("sesi hilang")
	}
	r = r.WithContext(auth.WithSession(r.Context(), sess))
	w := httptest.NewRecorder()
	b.mux.ServeHTTP(w, r)
	return w.Code, w.Body.String(), w.Header()
}

var reRahasia = regexp.MustCompile(`Kode rahasia: <code class="mono">([A-Z2-7]+)</code>`)

func TestTOTPTanpaKodePasangTidakAdaQRDanRahasia(t *testing.T) {
	b, kode := siapkanTOTP(t, true, false)
	code, body, _ := b.kirim(t, http.MethodGet, nil)
	if code != http.StatusOK || !strings.Contains(body, "Masukkan kode pemasangan") {
		t.Fatalf("GET = %d, harus meminta kode pemasangan", code)
	}
	for _, bocor := range []string{"data:image/png", "Kode rahasia", "Kode 6 angka"} {
		if strings.Contains(body, bocor) {
			t.Errorf("tanpa kode, respons memuat %q", bocor)
		}
	}
	// Mengirim kode TOTP 6 angka tanpa kode pasang juga ditolak tanpa membuat rahasia.
	code, body, _ = b.kirim(t, http.MethodPost, url.Values{"kode": {"123456"}})
	if code != http.StatusBadRequest || !strings.Contains(body, "Kode pemasangan tidak berlaku. Hubungi Tim IT.") || strings.Contains(body, "data:image/png") {
		t.Errorf("POST 6 angka tanpa kode pasang = %d, tak boleh memuat QR", code)
	}
	if strings.Contains(body, "123456") || strings.Contains(body, kode) {
		t.Error("respons galat tidak boleh memuat kode yang diketik")
	}
}

func TestTOTPDenganKodePasangBenarQRTampilDanSelesai(t *testing.T) {
	b, kode := siapkanTOTP(t, true, false)
	code, body, _ := b.kirim(t, http.MethodPost, url.Values{"kode": {"00000000"}})
	if code != http.StatusBadRequest || !strings.Contains(body, "Kode pemasangan tidak berlaku. Hubungi Tim IT.") || strings.Contains(body, "data:image/png") {
		t.Fatalf("kode salah = %d", code)
	}
	if strings.Contains(body, "00000000") {
		t.Error("kode yang diketik tidak boleh dipantulkan ke respons")
	}
	code, _, hd := b.kirim(t, http.MethodPost, url.Values{"kode": {kode}})
	if code != http.StatusSeeOther || hd.Get("Location") != auth.JalurTOTP {
		t.Fatalf("kode benar = %d ke %q", code, hd.Get("Location"))
	}
	code, body, _ = b.kirim(t, http.MethodGet, nil)
	m := reRahasia.FindStringSubmatch(body)
	if code != http.StatusOK || m == nil || !strings.Contains(body, `src="data:image/png;base64,`) {
		t.Fatalf("setelah kode benar GET = %d; rahasia dan QR harus tampil", code)
	}
	if strings.Contains(body, kode) {
		t.Error("kode pasang tidak boleh ada di halaman")
	}
	// Muat ulang tidak meminta kode lagi dan tidak mengganti rahasia.
	if _, body2, _ := b.kirim(t, http.MethodGet, nil); !strings.Contains(body2, m[1]) {
		t.Error("memuat ulang halaman tidak boleh mengganti rahasia")
	}
	enam, err := totp.GenerateCode(m[1], time.Now())
	if err != nil {
		t.Fatal(err)
	}
	code, body, _ = b.kirim(t, http.MethodPost, url.Values{"kode": {enam}})
	if code != http.StatusOK || strings.Count(body, "<li>") < 8 {
		t.Fatalf("konfirmasi TOTP = %d, kode pemulihan tidak tampil", code)
	}
}

func TestTOTPLimaKodePasangSalahMemblokir(t *testing.T) {
	b, kode := siapkanTOTP(t, true, false)
	for i := 1; i <= 5; i++ {
		if code, _, _ := b.kirim(t, http.MethodPost, url.Values{"kode": {"00000000"}}); code != http.StatusBadRequest {
			t.Fatalf("salah ke-%d = %d", i, code)
		}
	}
	code, body, _ := b.kirim(t, http.MethodPost, url.Values{"kode": {kode}})
	if code != http.StatusTooManyRequests || !strings.Contains(body, auth.PesanTOTPDiblokir) || strings.Contains(body, "data:image/png") {
		t.Errorf("kode benar saat diblokir = %d", code)
	}
}

func TestTOTPAkunDenganTOTPAktifTidakDiminta(t *testing.T) {
	b, _ := siapkanTOTP(t, true, true)
	code, body, _ := b.kirim(t, http.MethodGet, nil)
	if code != http.StatusOK || !strings.Contains(body, "Masukkan kode autentikator") || strings.Contains(body, "kode pemasangan") {
		t.Errorf("akun ber-TOTP: %d; tidak boleh diminta kode pemasangan", code)
	}
}

func TestTOTPPenyimpananMemoriPerilakuLama(t *testing.T) {
	b, _ := siapkanTOTP(t, false, false)
	code, body, _ := b.kirim(t, http.MethodGet, nil)
	if code != http.StatusOK || strings.Contains(body, "kode pemasangan") || !strings.Contains(body, `src="data:image/png;base64,`) || reRahasia.FindStringSubmatch(body) == nil {
		t.Errorf("tanpa penyimpan kode pasang: %d; QR dan rahasia harus langsung tampil", code)
	}
}
