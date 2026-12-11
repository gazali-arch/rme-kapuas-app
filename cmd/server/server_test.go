package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
)

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	cfg := config.Load()
	cfg.Env = "staging"
	cfg.Version = "uji"
	h, err := newHandler(cfg)
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, srv *httptest.Server, path string, header map[string]string) (int, string, http.Header) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	req.Header.Set("Accept-Encoding", "identity")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header
}

func post(t *testing.T, srv *httptest.Server, path string, form url.Values, header map[string]string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept-Encoding", "identity")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestHalamanUtamaDapatDibuka(t *testing.T) {
	srv := testServer(t)
	for _, path := range []string{
		"/", "/healthz", "/robots.txt", "/rencana", "/rencana/rme", "/rencana/rme/bantuan", "/login/rme", "/public/cek-qr",
		"/public/kecamatan/62.03.01", "/public/wilker/pkm-mantangai", "/public/puskesmas/pkm-mantangai",
		"/rme/loket", "/rme/loket/pasien-baru", "/rme/loket/antrean", "/rme/loket/kasir", "/rme/loket/kasir/V-0002",
		"/rme/loket/daftar/P-0001", "/rme/loket/tiket/V-0001", "/rme/loket/pasien/P-0001", "/rme/poli", "/rme/poli?poli=KIA",
		"/rme/pengaturan", "/rme/pengaturan/preferensi", "/rme/pengaturan/panduan", "/rme/admin", "/rme/admin/jadwal", "/rme/admin/fitur",
		"/rme/admin/pegawai", "/rme/admin/ruang", "/rme/admin/bridging", "/rme/admin/koneksi",
		"/rme/poli/saran/icd?v=V-0001&q=hipertensi", "/rme/poli/saran/obat?v=V-0001&q=paracetamol",
	} {
		code, body, _ := get(t, srv, path, nil)
		if code != http.StatusOK {
			t.Errorf("GET %s = %d", path, code)
		}
		if strings.Contains(body, "Terjadi gangguan") {
			t.Errorf("GET %s menampilkan galat server", path)
		}
	}
	for _, path := range []string{"/rme/loket/tiket/V-9999", "/rme/loket/pasien/P-9999", "/public/wilker/tidak-ada", "/public/kecamatan/00", "/rme/poli/periksa/V-9999", "/rme/pengaturan/tidak-ada", "/rme/admin/tidak-ada"} {
		if code, _, _ := get(t, srv, path, nil); code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, code)
		}
	}
}

func TestSemuaPuskesmasPunyaPetaWilayahKerja(t *testing.T) {
	srv := testServer(t)
	_, home, _ := get(t, srv, "/", nil)
	if n := strings.Count(home, `data-frag="#peta-area"`); n == 0 {
		t.Fatal("beranda tidak memuat tautan peta")
	}
	total := 0
	for _, id := range []string{"pkm-mantangai", "pkm-danau-rawah", "pkm-palingkau", "pkm-basarang"} {
		code, body, _ := get(t, srv, "/public/wilker/"+id, map[string]string{"X-Fragment": "1"})
		if code != http.StatusOK || !strings.Contains(body, `class="desa w`) {
			t.Errorf("wilker %s: kode %d, tanpa desa", id, code)
		}
		total += strings.Count(body, `class="desa w`)
	}
	if total == 0 {
		t.Error("tidak ada desa pada peta wilayah kerja")
	}
}

func TestHeaderKeamanan(t *testing.T) {
	srv := testServer(t)
	_, _, h := get(t, srv, "/", nil)
	if csp := h.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline") {
		t.Errorf("CSP tidak ketat: %q", csp)
	}
	if h.Get("X-Robots-Tag") == "" {
		t.Error("lingkungan uji harus mengirim X-Robots-Tag noindex")
	}
	_, robots, _ := get(t, srv, "/robots.txt", nil)
	if !strings.Contains(robots, "Disallow: /") {
		t.Errorf("robots.txt staging harus melarang: %q", robots)
	}
}

func TestAlurPemeriksaanDanSimpanOtomatis(t *testing.T) {
	srv := testServer(t)
	if code, _ := post(t, srv, "/rme/poli/V-0004/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("mulai = %d", code)
	}
	auto := map[string]string{"X-Autosave": "1"}
	code, body := post(t, srv, "/rme/poli/V-0004/simpan/fisik", url.Values{"td_sis": {"80"}, "td_dia": {"120"}}, auto)
	if code != http.StatusOK {
		t.Fatalf("simpan otomatis = %d: %s", code, body)
	}
	var j struct {
		OK   bool                         `json:"ok"`
		Stat map[string]map[string]string `json:"stat"`
		Err  map[string]string            `json:"err"`
	}
	if err := json.Unmarshal([]byte(body), &j); err != nil || !j.OK {
		t.Fatalf("JSON tidak valid: %v %s", err, body)
	}
	if j.Err["td_dia"] == "" || j.Stat["fisik"]["Kelas"] != "warn" {
		t.Errorf("validasi tekanan darah tidak terbaca: %+v", j)
	}
	// Peringatan kesiapan bersifat lunak: menyelesaikan tanpa lengkap tetap bisa dengan tetap=1.
	code, body = post(t, srv, "/rme/poli/V-0004/selesai", nil, nil)
	if code != http.StatusOK || !strings.Contains(body, "Tetap selesaikan pemeriksaan") {
		t.Errorf("peringatan kesiapan tidak tampil: %d", code)
	}
	if code, _ := post(t, srv, "/rme/poli/V-0004/selesai", url.Values{"tetap": {"1"}}, nil); code != http.StatusSeeOther {
		t.Errorf("tetap selesaikan = %d", code)
	}
	if code, _ := post(t, srv, "/rme/poli/V-0004/simpan/anamnesis", url.Values{"keluhan_utama": {"x"}}, auto); code != http.StatusConflict {
		t.Errorf("simpan setelah selesai = %d, want 409", code)
	}
}

func TestGantiUnitTidakMenjadiOpenRedirect(t *testing.T) {
	srv := testServer(t)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for ke, want := range map[string]string{
		"https://jahat.example/": "/rme/loket", "//jahat.example/": "/rme/loket", "/rme/../x": "/rme/loket", "/lain": "/rme/loket", "": "/rme/loket",
		"/rme/pengaturan/preferensi": "/rme/pengaturan/preferensi",
	} {
		resp, err := client.Get(srv.URL + "/rme/unit?u=pkm-basarang&ke=" + url.QueryEscape(ke))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if got := resp.Header.Get("Location"); got != want {
			t.Errorf("ke=%q: Location = %q, want %q", ke, got, want)
		}
	}
}

func TestAdminTidakMemuatKredensial(t *testing.T) {
	srv := testServer(t)
	_, body, _ := get(t, srv, "/rme/admin/koneksi", nil)
	for _, terlarang := range []string{"password", "token", "secret", "client_id", "api key"} {
		if strings.Contains(strings.ToLower(body), terlarang) {
			t.Errorf("halaman status koneksi memuat %q; kredensial hanya di A-Dinkes", terlarang)
		}
	}
	if !strings.Contains(body, "Dikelola A-Dinkes") {
		t.Error("harus menyatakan koneksi dikelola A-Dinkes")
	}
}
