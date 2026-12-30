package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// hasherUji meniru Argon2id dengan cepat agar tes tidak lambat. Hasher asli diuji di paket auth.
type hasherUji struct{}

func (hasherUji) Hash(p string) (string, error) { return "uji$" + p, nil }
func (hasherUji) Verify(p, enc string) (bool, error) {
	return strings.TrimPrefix(enc, "uji$") == p && strings.HasPrefix(enc, "uji$"), nil
}

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env = "staging"
	cfg.Version = "uji"
	cfg.DemoPassword = "demo"
	cfg.TampilSandiDemo = true
	if registriUji == nil {
		// Semua uji HTTP berjalan dengan registri QR (palsu) aktif, seperti produksi; uji yang butuh perilaku khusus
		// memasangnya sendiri lebih dulu lewat pasangRegistri.
		registriUji = &registriPalsu{}
		t.Cleanup(func() { registriUji = nil })
	}
	h, err := newHandler(cfg, hasherUji{}, nil)
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

// klien membawa cookie sesi. ikuti mengikuti pengalihan; tahan tidak.
type klien struct {
	srv          *httptest.Server
	ikuti, tahan *http.Client
}

func tamu(t *testing.T, srv *httptest.Server) *klien {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &klien{srv: srv,
		ikuti: &http.Client{Jar: jar},
		tahan: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (k *klien) do(t *testing.T, c *http.Client, method, path string, form url.Values, header map[string]string) (int, string, http.Header) {
	t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, k.srv.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept-Encoding", "identity")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for kk, v := range header {
		req.Header.Set(kk, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header
}

func (k *klien) get(t *testing.T, path string, header map[string]string) (int, string, http.Header) {
	return k.do(t, k.ikuti, http.MethodGet, path, nil, header)
}

func (k *klien) getTahan(t *testing.T, path string) (int, string, http.Header) {
	return k.do(t, k.tahan, http.MethodGet, path, nil, nil)
}

func (k *klien) post(t *testing.T, path string, form url.Values, header map[string]string) (int, string) {
	c, b, _ := k.do(t, k.tahan, http.MethodPost, path, form, header)
	return c, b
}

type jawabMasuk struct {
	OK   bool   `json:"ok"`
	Next string `json:"next"`
	Msg  string `json:"msg"`
}

func (k *klien) masukCoba(t *testing.T, user, sandi string) (int, jawabMasuk, http.Header) {
	t.Helper()
	code, body, h := k.do(t, k.tahan, http.MethodPost, "/login/rme", url.Values{"username": {user}, "password": {sandi}, "unit": {"Puskesmas Mantangai"}}, nil)
	var j jawabMasuk
	if err := json.Unmarshal([]byte(body), &j); err != nil {
		t.Fatalf("jawaban masuk bukan JSON: %v (%s)", err, body)
	}
	return code, j, h
}

func masuk(t *testing.T, srv *httptest.Server, user string) *klien {
	t.Helper()
	k := tamu(t, srv)
	code, j, _ := k.masukCoba(t, user, "demo")
	if code != http.StatusOK || !j.OK {
		t.Fatalf("masuk %s gagal: %d %+v", user, code, j)
	}
	return k
}

func TestHalamanPublikDapatDibuka(t *testing.T) {
	srv := testServer(t)
	k := tamu(t, srv)
	for _, path := range []string{
		"/", "/healthz", "/robots.txt", "/rencana", "/rencana/rme", "/rencana/rme/bantuan", "/login/rme", "/login/dinkes", "/public/cek-qr",
		"/public/kecamatan/62.03.01", "/public/wilker/pkm-mantangai", "/public/puskesmas/pkm-mantangai",
	} {
		code, body, _ := k.get(t, path, nil)
		if code != http.StatusOK || strings.Contains(body, "Terjadi gangguan") {
			t.Errorf("GET %s = %d", path, code)
		}
	}
	for _, path := range []string{"/public/wilker/tidak-ada", "/public/kecamatan/00"} {
		if code, _, _ := k.get(t, path, nil); code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, code)
		}
	}
}

func TestLoketUntukPeranLoket(t *testing.T) {
	k := masuk(t, testServer(t), "loket1")
	for _, path := range []string{
		"/rme/loket", "/rme/loket/pasien-baru", "/rme/loket/antrean", "/rme/loket/kasir", "/rme/loket/kasir/V-0002", "/rme/loket/daftar/P-0001",
		"/rme/loket/tiket/V-0001", "/rme/loket/pasien/P-0001", "/rme/pengaturan", "/rme/pengaturan/preferensi", "/rme/pengaturan/panduan",
	} {
		if code, body, _ := k.get(t, path, nil); code != http.StatusOK || strings.Contains(body, "Terjadi gangguan") {
			t.Errorf("GET %s = %d", path, code)
		}
	}
	for _, path := range []string{"/rme/loket/tiket/V-9999", "/rme/loket/pasien/P-9999", "/rme/pengaturan/tidak-ada"} {
		if code, _, _ := k.get(t, path, nil); code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, code)
		}
	}
}

func TestRawatJalanUntukDokter(t *testing.T) {
	k := masuk(t, testServer(t), "dokter1")
	for _, path := range []string{
		"/rme/poli", "/rme/poli?poli=KIA", "/rme/loket/pasien/P-0001", "/rme/poli/saran/icd?v=V-0001&q=hipertensi",
		"/rme/poli/saran/obat?v=V-0001&q=paracetamol", "/rme/pengaturan/preferensi",
	} {
		if code, body, _ := k.get(t, path, nil); code != http.StatusOK || strings.Contains(body, "Terjadi gangguan") {
			t.Errorf("GET %s = %d", path, code)
		}
	}
	if code, _, _ := k.get(t, "/rme/poli/periksa/V-9999", nil); code != http.StatusNotFound {
		t.Errorf("kunjungan tidak ada = %d, want 404", code)
	}
}

func TestAdministrasiUntukAdmin(t *testing.T) {
	k := masuk(t, testServer(t), "admin1")
	for _, path := range []string{"/rme/admin", "/rme/admin/jadwal", "/rme/admin/fitur", "/rme/admin/pegawai", "/rme/admin/ruang", "/rme/admin/bridging", "/rme/admin/koneksi", "/rme/admin/jejak"} {
		if code, _, _ := k.get(t, path, nil); code != http.StatusOK {
			t.Errorf("GET %s = %d", path, code)
		}
	}
	if code, _, _ := k.get(t, "/rme/admin/tidak-ada", nil); code != http.StatusNotFound {
		t.Errorf("submenu tidak ada = %d, want 404", code)
	}
	_, body, _ := k.get(t, "/rme/admin/koneksi", nil)
	for _, terlarang := range []string{"password", "token", "secret", "client_id", "api key"} {
		if strings.Contains(strings.ToLower(body), terlarang) {
			t.Errorf("status koneksi memuat %q; kredensial hanya diisi di halaman Akun bridging", terlarang)
		}
	}
	if !strings.Contains(body, "Dikelola A-Dinkes") {
		t.Error("harus menyatakan kredensial Dukcapil dikelola A-Dinkes")
	}
}

func TestBelumMasukDialihkanKeLogin(t *testing.T) {
	srv := testServer(t)
	k := tamu(t, srv)
	for _, path := range []string{"/rme/loket", "/rme/poli", "/rme/admin/jadwal", "/rme/pengaturan/preferensi", "/rme/poli/periksa/V-0001"} {
		code, _, h := k.getTahan(t, path)
		if code != http.StatusSeeOther || !strings.HasPrefix(h.Get("Location"), "/login/rme?next=") {
			t.Errorf("GET %s tanpa sesi = %d, Location %q", path, code, h.Get("Location"))
		}
	}
	if code, _ := k.post(t, "/rme/poli/V-0001/simpan/anamnesis", url.Values{"keluhan_utama": {"x"}}, map[string]string{"X-Autosave": "1"}); code != http.StatusUnauthorized {
		t.Errorf("simpan otomatis tanpa sesi = %d, want 401", code)
	}
	if code, _ := k.post(t, "/rme/poli/V-0001/mulai", nil, nil); code != http.StatusSeeOther {
		t.Errorf("POST tanpa sesi harus dialihkan, dapat %d", code)
	}
	if code, _, _ := k.getTahan(t, "/rme/poli/saran/icd?q=ispa"); code != http.StatusSeeOther {
		t.Errorf("saran ICD tanpa sesi harus dialihkan, dapat %d", code)
	}
}

func TestPemisahanPeran(t *testing.T) {
	srv := testServer(t)
	tests := []struct {
		user, path string
		want       int
	}{
		// Loket dan Kasir dilarang melihat isi pemeriksaan (AGENTS 3.2).
		{"loket1", "/rme/poli", http.StatusForbidden},
		{"loket1", "/rme/poli/periksa/V-0001", http.StatusForbidden},
		{"loket1", "/rme/poli/saran/icd?q=ispa", http.StatusForbidden},
		{"loket1", "/rme/admin/jadwal", http.StatusForbidden},
		{"loket1", "/rme/loket/kasir", http.StatusOK},
		// Tenaga medis tidak memegang loket dan kasir.
		{"dokter1", "/rme/loket", http.StatusForbidden},
		{"dokter1", "/rme/loket/kasir", http.StatusForbidden},
		{"dokter1", "/rme/loket/kuitansi/V-0002", http.StatusForbidden},
		{"dokter1", "/rme/admin/jadwal", http.StatusForbidden},
		{"dokter1", "/rme/poli", http.StatusOK},
		{"perawat1", "/rme/poli/periksa/V-0003", http.StatusOK},
		{"bidan1", "/rme/poli/periksa/V-0003", http.StatusOK},
		// Admin dan Kapus tidak melihat isi pemeriksaan.
		{"admin1", "/rme/poli/periksa/V-0003", http.StatusForbidden},
		{"admin1", "/rme/loket", http.StatusForbidden},
		{"kapus1", "/rme/poli/periksa/V-0003", http.StatusForbidden},
		{"kapus1", "/rme/admin/fitur", http.StatusOK},
	}
	for _, tc := range tests {
		k := masuk(t, srv, tc.user)
		if code, _, _ := k.get(t, tc.path, nil); code != tc.want {
			t.Errorf("%s GET %s = %d, want %d", tc.user, tc.path, code, tc.want)
		}
	}
	// Tulis juga ditolak, bukan hanya baca.
	k := masuk(t, srv, "loket1")
	if code, _ := k.post(t, "/rme/poli/V-0003/mulai", nil, nil); code != http.StatusForbidden {
		t.Errorf("loket1 POST mulai periksa = %d, want 403", code)
	}
	if code, body := k.post(t, "/rme/poli/V-0003/simpan/anamnesis", url.Values{"keluhan_utama": {"x"}}, map[string]string{"X-Autosave": "1"}); code != http.StatusForbidden || !strings.Contains(body, "tidak berhak") {
		t.Errorf("loket1 autosave = %d %s", code, body)
	}
	d := masuk(t, srv, "dokter1")
	if code, _ := d.post(t, "/rme/loket/pasien-baru", url.Values{"nama": {"x"}}, nil); code != http.StatusForbidden {
		t.Errorf("dokter1 POST pasien baru = %d, want 403", code)
	}
}

func TestMasukKeluarDanPesanNetral(t *testing.T) {
	srv := testServer(t)
	k := tamu(t, srv)
	var pesan []string
	for _, c := range []struct{ user, sandi string }{{"dokter1", "salah"}, {"tidak-ada", "demo"}, {"nonaktif1", "demo"}} {
		code, j, _ := k.masukCoba(t, c.user, c.sandi)
		if code != http.StatusUnauthorized || j.OK {
			t.Errorf("masuk %s: %d %+v, want 401", c.user, code, j)
		}
		pesan = append(pesan, j.Msg)
	}
	if pesan[0] != pesan[1] || pesan[1] != pesan[2] || pesan[0] == "" {
		t.Errorf("pesan gagal harus sama untuk semua sebab (anti-enumerasi): %q", pesan)
	}
	if code, _, _ := k.getTahan(t, "/rme/poli"); code != http.StatusSeeOther {
		t.Error("login gagal tidak boleh membuat sesi")
	}

	code, j, h := k.masukCoba(t, "DOKTER1", "demo") // nama pengguna tidak peka huruf besar
	if code != http.StatusOK || !j.OK || j.Next != "/rme/poli" {
		t.Fatalf("masuk dokter1: %d %+v", code, j)
	}
	ck := strings.Join(h.Values("Set-Cookie"), ";")
	for _, want := range []string{"rme-sesi=", "HttpOnly", "SameSite=Strict"} {
		if !strings.Contains(ck, want) {
			t.Errorf("cookie sesi tanpa %q: %s", want, ck)
		}
	}
	if code, _, _ := k.get(t, "/rme/poli", nil); code != http.StatusOK {
		t.Errorf("setelah masuk /rme/poli = %d", code)
	}
	if code, _ := k.post(t, "/keluar", nil, nil); code != http.StatusSeeOther {
		t.Errorf("keluar = %d", code)
	}
	if code, _, _ := k.getTahan(t, "/rme/poli"); code != http.StatusSeeOther {
		t.Errorf("setelah keluar /rme/poli = %d, want 303", code)
	}
}

func TestMasukMengarahkanSesuaiPeranDanNext(t *testing.T) {
	srv := testServer(t)
	for user, want := range map[string]string{"loket1": "/rme/loket", "dokter1": "/rme/poli", "admin1": "/rme/admin/jadwal", "kapus1": "/rme/dasbor"} {
		_, j, _ := tamu(t, srv).masukCoba(t, user, "demo")
		if j.Next != want {
			t.Errorf("%s: next = %q, want %q", user, j.Next, want)
		}
	}
	k := tamu(t, srv)
	code, _, _ := k.do(t, k.tahan, http.MethodPost, "/login/rme", url.Values{"username": {"dokter1"}, "password": {"demo"}, "next": {"https://jahat.example/"}}, nil)
	if code != http.StatusOK {
		t.Fatal(code)
	}
	k2 := tamu(t, srv)
	_, body, _ := k2.do(t, k2.tahan, http.MethodPost, "/login/rme", url.Values{"username": {"dokter1"}, "password": {"demo"}, "next": {"//jahat.example/"}}, nil)
	if strings.Contains(body, "jahat") {
		t.Errorf("next di luar /rme/ harus diabaikan: %s", body)
	}
	k3 := tamu(t, srv)
	_, body, _ = k3.do(t, k3.tahan, http.MethodPost, "/login/rme", url.Values{"username": {"dokter1"}, "password": {"demo"}, "next": {"/rme/poli/periksa/V-0003"}}, nil)
	if !strings.Contains(body, "/rme/poli/periksa/V-0003") {
		t.Errorf("next internal harus dipakai: %s", body)
	}
}

func TestPembatasanPercobaanMasuk(t *testing.T) {
	srv := testServer(t)
	k := tamu(t, srv)
	for i := 0; i < 5; i++ {
		if code, _, _ := k.masukCoba(t, "loket1", "salah"); code != http.StatusUnauthorized {
			t.Fatalf("percobaan %d = %d, want 401", i+1, code)
		}
	}
	code, j, _ := k.masukCoba(t, "loket1", "demo") // sandi benar, tetap diblokir
	if code != http.StatusTooManyRequests || j.OK {
		t.Errorf("setelah 5 gagal: %d %+v, want 429", code, j)
	}
	// Akun lain dari klien yang sama tidak terkunci oleh pembatas per-akun, tetapi akun yang diserang tetap aman.
	if code, _, _ := tamu(t, srv).masukCoba(t, "dokter1", "demo"); code != http.StatusOK {
		t.Errorf("akun lain = %d, want 200", code)
	}
}

func TestGantiPeran(t *testing.T) {
	srv := testServer(t)
	k := masuk(t, srv, "kapus1") // peran: kapus lalu dokter
	if code, _, _ := k.get(t, "/rme/admin/jadwal", nil); code != http.StatusOK {
		t.Fatalf("kapus: admin = %d", code)
	}
	if code, _, _ := k.get(t, "/rme/poli", nil); code != http.StatusForbidden {
		t.Errorf("kapus: poli = %d, want 403", code)
	}
	if code, _ := k.post(t, "/rme/peran", url.Values{"peran": {"loket_kasir"}}, nil); code != http.StatusForbidden {
		t.Errorf("peran yang tidak ditugaskan harus ditolak, dapat %d", code)
	}
	if code, _, _ := k.get(t, "/rme/admin/jadwal", nil); code != http.StatusOK {
		t.Error("peran gagal diganti tidak boleh mengubah peran aktif")
	}
	if code, _ := k.post(t, "/rme/peran", url.Values{"peran": {"dokter"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("ganti ke dokter = %d", code)
	}
	if code, _, _ := k.get(t, "/rme/poli", nil); code != http.StatusOK {
		t.Errorf("dokter: poli = %d", code)
	}
	if code, _, _ := k.get(t, "/rme/admin/jadwal", nil); code != http.StatusForbidden {
		t.Errorf("setelah jadi dokter, admin = %d, want 403 (izin dari satu peran aktif, bukan gabungan)", code)
	}
}

func TestJejakHanyaDiAdministrasi(t *testing.T) {
	srv := testServer(t)
	_, _, _ = tamu(t, srv).masukCoba(t, "loket1", "salah")
	kl := masuk(t, srv, "loket1")
	_, body, _ := kl.get(t, "/rme/loket", nil)
	if strings.Contains(body, "Cuplikan audit log") || strings.Contains(body, "FAILED_LOGIN") {
		t.Error("Loket tidak boleh menampilkan jejak aktivitas")
	}
	if code, _, _ := kl.get(t, "/rme/admin/jejak", nil); code != http.StatusForbidden {
		t.Errorf("loket membuka jejak = %d, want 403", code)
	}
	ka := masuk(t, srv, "admin1")
	_, body, _ = ka.get(t, "/rme/admin/jejak", nil)
	for _, want := range []string{"FAILED_LOGIN", "LOGIN", "loket_kasir"} {
		if !strings.Contains(body, want) {
			t.Errorf("jejak aktivitas tanpa %q", want)
		}
	}
	if strings.Contains(body, "salah") {
		t.Error("kata sandi yang salah tidak boleh tercatat di jejak")
	}
}

func TestJejakTerpisahPerPuskesmas(t *testing.T) {
	srv := testServer(t)
	kp := tamu(t, srv)
	if code, _, _ := kp.do(t, kp.tahan, http.MethodPost, "/login/rme", url.Values{"username": {"bidan1"}, "password": {"demo"}, "unit": {"Puskesmas Palingkau"}}, nil); code != http.StatusOK {
		t.Fatalf("masuk bidan1 di Palingkau = %d", code)
	}
	ka := masuk(t, srv, "admin1") // Mantangai
	_, body, _ := ka.get(t, "/rme/admin/jejak", nil)
	if strings.Contains(body, "bidan1") {
		t.Error("jejak Puskesmas lain tidak boleh tampil di Administrasi Mantangai")
	}
	if !strings.Contains(body, "admin1") || !strings.Contains(body, "Puskesmas Mantangai") {
		t.Error("jejak harus menampilkan akun pelaku dan nama Puskesmas")
	}
}

func TestCaptchaMunculSetelahTigaGagal(t *testing.T) {
	k := tamu(t, testServer(t))
	for i := 0; i < 3; i++ {
		_, _, _ = k.masukCoba(t, "perawat1", "salah")
	}
	_, body, _ := k.do(t, k.tahan, http.MethodPost, "/login/rme", url.Values{"username": {"perawat1"}, "password": {"demo"}, "unit": {"Puskesmas Mantangai"}}, nil)
	if !strings.Contains(body, `"captcha":"data:image/svg+xml;base64,`) || strings.Contains(body, `"ok":true`) {
		t.Errorf("setelah 3 gagal, sandi benar tanpa Captcha harus ditolak dan Captcha dikirim: %s", body)
	}
	_, page, _ := k.get(t, "/login/rme", nil)
	if !strings.Contains(page, `id="captcha-box"`) {
		t.Error("layar masuk harus punya tempat Captcha")
	}
}

func TestPeringatanSesi(t *testing.T) {
	srv := testServer(t)
	k := masuk(t, srv, "perawat1")
	_, body, _ := k.get(t, "/rme/poli", nil)
	if !strings.Contains(body, `data-idle-ms="1800000"`) || !strings.Contains(body, `id="sesi-peringatan"`) {
		t.Error("layar kerja harus membawa batas diam 30 menit dan dialog peringatan sesi")
	}
	if code, _ := k.post(t, "/rme/sesi", nil, map[string]string{"X-Fragment": "1"}); code != http.StatusNoContent {
		t.Errorf("perpanjang sesi = %d, want 204", code)
	}
	if code, _ := tamu(t, srv).post(t, "/rme/sesi", nil, map[string]string{"X-Fragment": "1"}); code != http.StatusUnauthorized {
		t.Errorf("perpanjang tanpa sesi = %d, want 401", code)
	}
}

func TestKelolaAkunTanpaDatabase(t *testing.T) {
	srv := testServer(t)
	ka := masuk(t, srv, "admin1")
	_, body, _ := ka.get(t, "/rme/admin/akun", nil)
	if !strings.Contains(body, "tersambung ke database") {
		t.Error("tanpa database halaman akun harus menjelaskan bahwa fitur butuh database")
	}
	if code, _ := ka.post(t, "/rme/admin/akun/buat", url.Values{"username": {"x.uji"}, "nama": {"X"}, "peran": {"perawat"}}, nil); code != http.StatusServiceUnavailable {
		t.Errorf("buat akun tanpa database = %d, want 503", code)
	}
	if code, _ := masuk(t, srv, "kapus1").post(t, "/rme/admin/akun/buat", url.Values{"username": {"x.uji"}}, nil); code != http.StatusForbidden {
		t.Errorf("kapus mengubah akun = %d, want 403 (hanya admin_puskesmas)", code)
	}
}

func TestMasterDataDiAdministrasi(t *testing.T) {
	k := masuk(t, testServer(t), "admin1")
	for path, want := range map[string]string{
		"/rme/admin/diagnosa?q=J06":      "J06",
		"/rme/admin/obat?q=parasetamol":  "KFA",
		"/rme/admin/tindakan":            "tarif-grup",
		"/rme/admin/wilayah":             "Penduduk",
		"/rme/admin/puskesmas":           "Puskesmas Mantangai",
		"/rme/admin/lainnya":             "Laboratorium",
		"/rme/admin/diagnosa?q=zzzzqqqq": "Tidak ada diagnosis",
		"/rme/admin/jadwal":              "Master data",
	} {
		code, body, _ := k.get(t, path, nil)
		if code != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("GET %s = %d, tanpa %q", path, code, want)
		}
	}
}

func TestMasterPegawaiContoh(t *testing.T) {
	k := masuk(t, testServer(t), "admin1")
	_, body, _ := k.get(t, "/rme/admin/pegawai", nil)
	for _, want := range []string{"Kelompok pegawai", "Nomor IHS", "IHS-CONTOH-0001", "data contoh fiktif"} {
		if !strings.Contains(body, want) {
			t.Errorf("master pegawai tanpa %q", want)
		}
	}
	if strings.Contains(body, "(mutasi)") {
		t.Error("pegawai nonaktif tidak boleh tampil pada saringan Aktif")
	}
	_, body, _ = k.get(t, "/rme/admin/pegawai?status=nonaktif", nil)
	if !strings.Contains(body, "(mutasi)") {
		t.Error("saringan Nonaktif harus menampilkan pegawai nonaktif")
	}
	_, body, _ = k.get(t, "/rme/admin/pegawai?q=bidan&kelompok=TENAGA+KEPERAWATAN+-+Bidan", nil)
	if !strings.Contains(body, "Bidan Contoh Enam") || strings.Contains(body, "Perawat Contoh Empat") {
		t.Error("saringan kelompok dan pencarian tidak bekerja")
	}
}

func TestDockEkosistemDanProfilUnit(t *testing.T) {
	srv := testServer(t)
	_, body, _ := tamu(t, srv).get(t, "/", nil)
	i := strings.Index(body, `class="macos-dock"`)
	if i < 0 {
		t.Fatal("dock tidak ada")
	}
	dock := body[i:]
	dock = dock[:strings.Index(dock, "</nav>")]
	for _, want := range []string{"e-PKP", "e-BLUD", "SIMUTU", "SatuData", "belum tersambung", `href="https://pkp-puskesmas.vercel.app/login"`, `href="https://blud-kapuas-uji.onrender.com/"`} {
		if !strings.Contains(dock, want) {
			t.Errorf("dock tanpa %q", want)
		}
	}
	if strings.Contains(dock, "/login/") {
		t.Error("dock tidak boleh mengulang pintu Masuk Petugas")
	}
	k := masuk(t, srv, "admin1")
	_, body, _ = k.get(t, "/rme/admin/puskesmas", nil)
	if !strings.Contains(body, "Puskesmas Mantangai") || strings.Contains(body, "Puskesmas Palingkau") {
		t.Error("admin Puskesmas hanya boleh melihat profil Puskesmasnya sendiri")
	}
}

func TestDockMemakaiAlamatHTTPS(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env, cfg.Version, cfg.DemoPassword = "staging", "uji", "demo"
	cfg.TampilSandiDemo = true
	cfg.URLEPKP, cfg.URLEBLUD = "https://epkp.contoh.go.id/", "javascript:alert(1)"
	h, err := newHandler(cfg, hasherUji{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	_, body, _ := tamu(t, srv).get(t, "/", nil)
	if !strings.Contains(body, `href="https://epkp.contoh.go.id/"`) || !strings.Contains(body, `rel="noopener noreferrer"`) {
		t.Error("e-PKP harus tertaut ke alamat https yang diatur")
	}
	if strings.Contains(body, "javascript:") {
		t.Error("alamat bukan https tidak boleh dipakai")
	}
}

func TestKeluarDenganKonfirmasi(t *testing.T) {
	k := masuk(t, testServer(t), "dokter1")
	code, body, _ := k.get(t, "/rme/keluar", nil)
	if code != http.StatusOK || !strings.Contains(body, "Keluar dari akun?") || !strings.Contains(body, `action="/keluar"`) {
		t.Fatalf("halaman konfirmasi keluar: %d", code)
	}
	if code, _, _ := k.get(t, "/rme/poli", nil); code != http.StatusOK {
		t.Errorf("membuka halaman konfirmasi tidak boleh mengakhiri sesi: %d", code)
	}
	if code, _, _ := tamu(t, testServer(t)).getTahan(t, "/rme/keluar"); code != http.StatusSeeOther {
		t.Errorf("tanpa sesi /rme/keluar = %d, want 303", code)
	}
}

func TestAlurPemeriksaanDanSimpanOtomatis(t *testing.T) {
	k := masuk(t, testServer(t), "dokter1")
	if code, _ := k.post(t, "/rme/poli/V-0004/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("mulai = %d", code)
	}
	auto := map[string]string{"X-Autosave": "1"}
	code, body := k.post(t, "/rme/poli/V-0004/simpan/fisik", url.Values{"td_sis": {"80"}, "td_dia": {"120"}}, auto)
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
	_, html, _ := k.do(t, k.ikuti, http.MethodPost, "/rme/poli/V-0004/selesai", url.Values{}, nil)
	if !strings.Contains(html, "Tetap selesaikan pemeriksaan") {
		t.Error("peringatan kesiapan tidak tampil")
	}
	// Menyelesaikan = menandatangani: PIN salah ditolak, PIN benar mengunci dengan tanda tangan pemeriksa.
	if code, page := k.post(t, "/rme/poli/V-0004/selesai", url.Values{"tetap": {"1"}, "pin": {"000000"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "PIN tanda tangan tidak sesuai") {
		t.Errorf("PIN salah = %d, want 422", code)
	}
	if code, _ := k.post(t, "/rme/poli/V-0004/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Errorf("tetap selesaikan = %d", code)
	}
	if _, page, _ := k.get(t, "/rme/poli/periksa/V-0004", nil); !strings.Contains(page, "Ditandatangani secara elektronik") || !strings.Contains(page, "dr. Contoh A") {
		t.Error("pemeriksaan selesai harus menampilkan tanda tangan pemeriksa")
	}
	if code, _ := k.post(t, "/rme/poli/V-0004/simpan/anamnesis", url.Values{"keluhan_utama": {"x"}}, auto); code != http.StatusConflict {
		t.Errorf("simpan setelah selesai = %d, want 409", code)
	}
}

func TestGantiUnitTidakMenjadiOpenRedirect(t *testing.T) {
	k := masuk(t, testServer(t), "loket1")
	for ke, want := range map[string]string{
		"https://jahat.example/": "/rme/loket", "//jahat.example/": "/rme/loket", "/rme/../x": "/rme/loket", "/lain": "/rme/loket", "": "/rme/loket",
		"/rme/pengaturan/preferensi": "/rme/pengaturan/preferensi",
	} {
		code, _, h := k.getTahan(t, "/rme/unit?u=pkm-basarang&ke="+url.QueryEscape(ke))
		if code != http.StatusSeeOther || h.Get("Location") != want {
			t.Errorf("ke=%q: %d Location = %q, want %q", ke, code, h.Get("Location"), want)
		}
	}
}

func TestPetaWilayahKerjaDanHeaderKeamanan(t *testing.T) {
	srv := testServer(t)
	k := tamu(t, srv)
	total := 0
	for _, id := range []string{"pkm-mantangai", "pkm-danau-rawah", "pkm-palingkau", "pkm-basarang"} {
		code, body, _ := k.get(t, "/public/wilker/"+id, map[string]string{"X-Fragment": "1"})
		if code != http.StatusOK || !strings.Contains(body, `class="desa w`) {
			t.Errorf("wilker %s: kode %d, tanpa desa", id, code)
		}
		total += strings.Count(body, `class="desa w`)
	}
	if total == 0 {
		t.Error("tidak ada desa pada peta wilayah kerja")
	}
	_, _, h := k.get(t, "/", nil)
	if csp := h.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline") {
		t.Errorf("CSP tidak ketat: %q", csp)
	}
	if h.Get("X-Robots-Tag") == "" {
		t.Error("lingkungan uji harus mengirim X-Robots-Tag noindex")
	}
	_, robots, _ := k.get(t, "/robots.txt", nil)
	if !strings.Contains(robots, "Disallow: /") {
		t.Errorf("robots.txt staging harus melarang: %q", robots)
	}
}

// Layar masuk tanpa pilihan Puskesmas, dengan sapaan per aplikasi dan tautan lupa kata sandi.
func TestLayarMasukTanpaPilihanPuskesmas(t *testing.T) {
	srv := testServer(t)
	k := tamu(t, srv)
	for portal, sapaan := range map[string]string{"rme": "Puskesmas", "posyandu": "Kader Posyandu", "pustu": "Pustu dan Poskesdes",
		"dinkes": "Dinas Kesehatan Kab. Kapuas", "labkesda": "Labkesda Kab. Kapuas", "gfk": "GFK Kapuas"} {
		code, page, _ := k.get(t, "/login/"+portal, nil)
		if code != http.StatusOK || !strings.Contains(page, `<span id="welcome-unit">`+sapaan+`</span>`) {
			t.Errorf("/login/%s = %d tanpa sapaan %q", portal, code, sapaan)
		}
		if strings.Contains(page, `<select id="unit"`) {
			t.Errorf("/login/%s masih memuat pilihan Puskesmas", portal)
		}
		if !strings.Contains(page, "/login/"+portal+"/lupa-sandi") {
			t.Errorf("/login/%s tanpa tautan lupa kata sandi", portal)
		}
	}
	if code, page, _ := k.get(t, "/login/rme/lupa-sandi", nil); code != http.StatusOK || !strings.Contains(page, "Reset sandi") {
		t.Errorf("halaman lupa kata sandi = %d", code)
	}
	if _, page, _ := k.get(t, "/login/rme?unit=pkm-palingkau", nil); !strings.Contains(page, `name="unit" value="pkm-palingkau"`) {
		t.Error("tautan dari profil Puskesmas harus membawa preferensi Puskesmas")
	}
}

// TestAturPIN: PIN tanda tangan diatur dengan kata sandi; PIN lemah ditolak.
func TestAturPIN(t *testing.T) {
	k := masuk(t, testServer(t), "perawat1")
	if _, page, _ := k.get(t, "/rme/pengaturan/pin", nil); !strings.Contains(page, "PIN sudah diatur") {
		t.Error("akun contoh punya PIN awal")
	}
	for _, c := range []struct {
		sandi, pin, ulangi string
		want               int
	}{
		{"salah", "482915", "482915", http.StatusUnprocessableEntity},
		{"demo", "123456", "123456", http.StatusUnprocessableEntity},
		{"demo", "111111", "111111", http.StatusUnprocessableEntity},
		{"demo", "48291", "48291", http.StatusUnprocessableEntity},
		{"demo", "482915", "482916", http.StatusUnprocessableEntity},
		{"demo", "482915", "482915", http.StatusOK},
	} {
		if code, _ := k.post(t, "/rme/pengaturan/pin", url.Values{"sandi": {c.sandi}, "pin": {c.pin}, "ulangi": {c.ulangi}}, nil); code != c.want {
			t.Errorf("atur PIN %+v = %d, want %d", c, code, c.want)
		}
	}
}

// Pita prototipe menampilkan peran aktif sesi, bukan peran contoh yang tetap.
func TestPitaPeranAktif(t *testing.T) {
	srv := testServer(t)
	for user, want := range map[string]string{"perawat1": "perawat", "dokter1": "dokter"} {
		if _, page, _ := masuk(t, srv, user).get(t, "/rme/poli", nil); !strings.Contains(page, "Peran aktif: <strong>"+want+"</strong>") {
			t.Errorf("%s: pita tidak menampilkan peran %s", user, want)
		}
	}
	if _, page, _ := masuk(t, srv, "loket1").get(t, "/rme/loket", nil); !strings.Contains(page, "Peran aktif: <strong>loket_kasir</strong>") {
		t.Error("loket: pita peran salah")
	}
}

// TestInfoFasyankesPublik: halaman kecamatan dan beranda memuat jumlah fasilitas dan tenaga kesehatan (agregat, sumber
// Dinas Kesehatan) tanpa nama apotek atau alamat.
func TestInfoFasyankesPublik(t *testing.T) {
	srv := testServer(t)
	k := tamu(t, srv)
	code, page, _ := k.get(t, "/public/kecamatan/62.03.01", nil)
	if code != http.StatusOK || !strings.Contains(page, "Fasilitas dan tenaga kesehatan") || !strings.Contains(page, "Rumah bersalin") || !strings.Contains(page, "Dinas Kesehatan Kab. Kapuas") {
		t.Fatalf("kecamatan Selat = %d, harus memuat fasilitas dan tenaga kesehatan", code)
	}
	if strings.Contains(page, "Sejahtera") || strings.Contains(page, "Jl.Barito") {
		t.Error("nama dan alamat apotek tidak boleh tampil")
	}
	// Beranda tidak lagi memuat panel total kabupaten; angkanya tampil di tooltip peta (data-tip kecamatan dan desa).
	code, page, _ = k.get(t, "/", nil)
	if code != http.StatusOK || strings.Contains(page, "Fasilitas dan tenaga kesehatan kabupaten") || strings.Contains(page, "RSUD dr. H. Soemarno") {
		t.Errorf("beranda = %d, tidak boleh lagi memuat panel fasilitas kabupaten", code)
	}
	if !strings.Contains(page, "Fasilitas kesehatan Kec. Selat (2026)") || !strings.Contains(page, "Rumah sakit 1 · Rumah bersalin 51") {
		t.Error("tooltip peta kecamatan harus memuat fasilitas kesehatan kecamatan")
	}
	_, page, _ = k.get(t, "/public/kecamatan/62.03.01", nil)
	if strings.Count(page, "Fasilitas kesehatan Kec. Selat (2026)") < 2 || !strings.Contains(page, "Apotek 29") {
		t.Error("tooltip desa harus memuat fasilitas kesehatan kecamatannya")
	}
}
