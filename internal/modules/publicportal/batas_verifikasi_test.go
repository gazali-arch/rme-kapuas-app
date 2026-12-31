package publicportal_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/dokumen"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// regUji menggantikan registri QR: kode yang terdaftar dijawab, selain itu tidak ditemukan.
type regUji struct {
	mu    sync.Mutex
	baris map[string]dokumen.Terdaftar
}

func (r *regUji) Daftarkan(_ context.Context, rg dokumen.Ringkasan, terbit time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.baris == nil {
		r.baris = map[string]dokumen.Terdaftar{}
	}
	r.baris[rg.Info.Kode] = dokumen.Terdaftar{Ringkasan: rg, Terbit: terbit}
	return nil
}

func (r *regUji) CariKode(_ context.Context, kode string) (dokumen.Terdaftar, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ada := r.baris[kode]
	return x, ada, nil
}

func (r *regUji) UbahStatus(context.Context, string, string, string, string, string, time.Time) (int64, error) {
	return 0, nil
}

// simpanUji meniru tabel percobaan_gagal (dua handler yang memakainya berperilaku seperti dua proses atau sebelum dan
// sesudah restart). galat membuat baca dan tulis gagal.
type simpanUji struct {
	mu    sync.Mutex
	baris map[string]*struct {
		n      int
		sampai time.Time
	}
	galat error
}

func (s *simpanUji) kunci(jenis, kunci string) string { return jenis + "\x00" + kunci }

func (s *simpanUji) Baca(_ context.Context, jenis, kunci string) (int, time.Time, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.galat != nil {
		return 0, time.Time{}, false, s.galat
	}
	b := s.baris[s.kunci(jenis, kunci)]
	if b == nil {
		return 0, time.Time{}, false, nil
	}
	return b.n, b.sampai, true, nil
}

func (s *simpanUji) Catat(_ context.Context, jenis, kunci string, sekarang, sampai time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.galat != nil {
		return 0, s.galat
	}
	if s.baris == nil {
		s.baris = map[string]*struct {
			n      int
			sampai time.Time
		}{}
	}
	k := s.kunci(jenis, kunci)
	b := s.baris[k]
	if b == nil || b.sampai.Before(sekarang) {
		b = &struct {
			n      int
			sampai time.Time
		}{}
		s.baris[k] = b
	}
	b.n++
	b.sampai = sampai
	return b.n, nil
}

func (s *simpanUji) Reset(_ context.Context, jenis, kunci string, sekarang time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.galat != nil {
		return s.galat
	}
	if b := s.baris[s.kunci(jenis, kunci)]; b != nil {
		b.n, b.sampai = 0, sekarang
	}
	return nil
}

func (s *simpanUji) setGalat(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.galat = err
}

type lingkunganUji struct {
	mux *http.ServeMux
	h   *publicportal.Handler
	reg *regUji
	pen dokumen.Penanda
}

func bangunLingkungan(t *testing.T, cfg config.Config, simpan *simpanUji) *lingkunganUji {
	t.Helper()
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
		t.Fatalf("NewRenderer: %v", err)
	}
	w, pkm := muat(t)
	h := publicportal.New(cfg, rend, w, pkm)
	if simpan != nil {
		h.PakaiPenyimpanPercobaan(simpan)
	}
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	reg := &regUji{}
	pen := dokumen.NewPenanda([]byte("kunci-uji-batas"))
	h.SetDokumen(&dokumen.Pemeriksa{Pen: pen, Lk: lk, Now: lk.Now, Reg: reg})
	mux := http.NewServeMux()
	h.Routes(mux)
	return &lingkunganUji{mux: mux, h: h, reg: reg, pen: pen}
}

// daftarkan membuat dokumen terdaftar di registri dan mengembalikan kode dan PIN-nya.
func (l *lingkunganUji) daftarkan(t *testing.T, nomor string) (kode, pin string) {
	t.Helper()
	kode, pin = l.pen.Kode(dokumen.JenisKuitansi, nomor), l.pen.PIN(dokumen.JenisKuitansi, nomor)
	err := l.reg.Daftarkan(context.Background(), dokumen.Ringkasan{Jenis: dokumen.JenisKuitansi, Unit: "pkm-mantangai", Info: dokumen.Info{
		Kode: kode, Jenis: "Kuitansi Retribusi", Nomor: nomor, Faskes: "Puskesmas Mantangai", NamaSamar: "B*** S***", Ditandatangani: true, SidikSah: true}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return kode, pin
}

// kirim mengirim satu permintaan. remote adalah alamat sambungan; xff mengisi X-Forwarded-For bila tidak kosong.
func (l *lingkunganUji) kirim(method, path, remote, xff string, form url.Values) *httptest.ResponseRecorder {
	var r *http.Request
	if form != nil {
		r = httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	r.RemoteAddr = remote
	if xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	rec := httptest.NewRecorder()
	l.mux.ServeHTTP(rec, r)
	return rec
}

func kodeAcak(i int) string { return fmt.Sprintf("%022d", i) } // 22 karakter, tidak terdaftar

func TestBatasVerifikasiKodeTidakDitemukanMemblokirAlamat(t *testing.T) {
	l := bangunLingkungan(t, config.Config{TrustProxy: true}, nil)
	kodeSah, _ := l.daftarkan(t, "KW/MANTANGAI/2026/12/0001")
	const proxy = "172.18.0.3:40000"
	for i := 0; i < 30; i++ {
		if rec := l.kirim("GET", "/public/verify-qr/"+kodeAcak(i), proxy, "203.0.113.5", nil); rec.Code != http.StatusNotFound {
			t.Fatalf("kode acak ke-%d = %d, want 404", i+1, rec.Code)
		}
	}
	rec := l.kirim("GET", "/public/verify-qr/"+kodeAcak(99), proxy, "203.0.113.5", nil)
	var tunggu1 int
	_, errTunggu := fmt.Sscanf(rec.Header().Get("Retry-After"), "%d", &tunggu1)
	if rec.Code != http.StatusTooManyRequests || errTunggu != nil || tunggu1 < 800 || tunggu1 > 900 || !strings.Contains(rec.Body.String(), "Terlalu banyak pemeriksaan") {
		t.Fatalf("setelah 30 kegagalan = %d Retry-After %q (want 800..900 detik sampai jendela tetap berakhir): %.200s", rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "tidak ditemukan") || strings.Contains(rec.Body.String(), "Dokumen sah") {
		t.Error("jawaban 429 tidak boleh mengungkap ada tidaknya dokumen")
	}
	// Alamat yang sama juga diblokir untuk dokumen yang sah, untuk POST PIN, dan untuk cek cepat.
	if rec := l.kirim("GET", "/public/verify-qr/"+kodeSah, proxy, "203.0.113.5", nil); rec.Code != http.StatusTooManyRequests {
		t.Errorf("dokumen sah dari alamat terblokir = %d, want 429", rec.Code)
	}
	if rec := l.kirim("POST", "/public/verify-qr/"+kodeSah, proxy, "203.0.113.5", url.Values{"pin": {"0000"}}); rec.Code != http.StatusTooManyRequests {
		t.Errorf("POST PIN dari alamat terblokir = %d, want 429", rec.Code)
	}
	rec = l.kirim("GET", "/public/cek-qr?kode="+kodeSah, proxy, "203.0.113.5", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Terlalu banyak pemeriksaan") || rec.Header().Get("Retry-After") == "" {
		t.Errorf("cek cepat dari alamat terblokir = %d: %.200s", rec.Code, rec.Body.String())
	}
	// Alamat lain di balik proxy yang sama (instansi lain) tidak terkena.
	if rec := l.kirim("GET", "/public/verify-qr/"+kodeSah, proxy, "203.0.113.6", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Dokumen sah") {
		t.Errorf("alamat lain = %d, want 200 dan dokumen sah", rec.Code)
	}
	// Header buatan klien di kiri tidak mengganti kunci: tetap alamat paling kanan yang dilihat proxy.
	if rec := l.kirim("GET", "/public/verify-qr/"+kodeSah, proxy, "198.51.100.77, 203.0.113.5", nil); rec.Code != http.StatusTooManyRequests {
		t.Errorf("XFF palsu di kiri menghindari blokir: %d, want 429", rec.Code)
	}
}

// Tanpa APP_TRUST_PROXY, X-Forwarded-For tidak dipercaya: mengganti header tidak menghindari blokir.
func TestBatasVerifikasiTanpaProxyAbaikanXFF(t *testing.T) {
	l := bangunLingkungan(t, config.Config{}, nil)
	for i := 0; i < 30; i++ {
		l.kirim("GET", "/public/verify-qr/"+kodeAcak(i), "203.0.113.5:51000", fmt.Sprintf("10.0.0.%d", i), nil)
	}
	if rec := l.kirim("GET", "/public/verify-qr/"+kodeAcak(99), "203.0.113.5:51000", "10.9.9.9", nil); rec.Code != http.StatusTooManyRequests {
		t.Errorf("XFF berganti-ganti tanpa proxy tepercaya menghindari blokir: %d, want 429", rec.Code)
	}
	if rec := l.kirim("GET", "/public/verify-qr/"+kodeAcak(99), "203.0.113.6:51000", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("alamat sambungan lain = %d, want 404 (belum terblokir)", rec.Code)
	}
}

// Dokumen yang ditemukan tidak mengurangi jatah kegagalan: banyak staf berbagi satu alamat publik tetap dapat memeriksa.
func TestBatasVerifikasiAksesSahTidakMenghabiskanJatahKegagalan(t *testing.T) {
	l := bangunLingkungan(t, config.Config{}, nil)
	kode, _ := l.daftarkan(t, "KW/MANTANGAI/2026/12/0002")
	for i := 0; i < 150; i++ {
		if rec := l.kirim("GET", "/public/verify-qr/"+kode, "203.0.113.5:51000", "", nil); rec.Code != http.StatusOK {
			t.Fatalf("akses sah ke-%d = %d, want 200", i+1, rec.Code)
		}
	}
	// Beberapa salah ketik di antaranya tetap dalam jatah.
	for i := 0; i < 10; i++ {
		l.kirim("GET", "/public/verify-qr/"+kodeAcak(i), "203.0.113.5:51000", "", nil)
	}
	if rec := l.kirim("GET", "/public/verify-qr/"+kode, "203.0.113.5:51000", "", nil); rec.Code != http.StatusOK {
		t.Errorf("setelah 10 salah ketik = %d, want 200", rec.Code)
	}
}

// PIN salah menghabiskan jatah kegagalan alamat (selain batas 5 per dokumen); PIN yang benar tidak.
func TestBatasVerifikasiPINSalahMenghabiskanJatah(t *testing.T) {
	l := bangunLingkungan(t, config.Config{}, nil)
	const remote = "203.0.113.5:51000"
	var kodeTerakhir string
	for d := 0; d < 6; d++ {
		kode, pin := l.daftarkan(t, fmt.Sprintf("KW/MANTANGAI/2026/12/%04d", 100+d))
		kodeTerakhir = kode
		for p := 0; p < 5; p++ {
			salah := "0000"
			if pin == "0000" {
				salah = "1111"
			}
			l.kirim("POST", "/public/verify-qr/"+kode, remote, "", url.Values{"pin": {salah}})
		}
	}
	rec := l.kirim("GET", "/public/verify-qr/"+kodeTerakhir, remote, "", nil)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("setelah 30 PIN salah = %d, want 429", rec.Code)
	}
	// Alamat lain tidak terkena, dan PIN yang benar dari alamat lain tetap membuka dokumen (bukan 429).
	kode, pin := l.daftarkan(t, "KW/MANTANGAI/2026/12/0200")
	if rec := l.kirim("POST", "/public/verify-qr/"+kode, "203.0.113.9:51000", "", url.Values{"pin": {pin}}); rec.Code == http.StatusTooManyRequests {
		t.Errorf("alamat lain terkena blokir: %d", rec.Code)
	}
}

// Tingkat 2: 300 akses per menit per alamat; alamat lain tidak terkena; Retry-After menyatakan sisa jendela.
func TestBatasVerifikasiLajuPerMenit(t *testing.T) {
	l := bangunLingkungan(t, config.Config{}, nil)
	kode, _ := l.daftarkan(t, "KW/MANTANGAI/2026/12/0003")
	for i := 0; i < 300; i++ {
		if rec := l.kirim("GET", "/public/verify-qr/"+kode, "203.0.113.5:51000", "", nil); rec.Code != http.StatusOK {
			t.Fatalf("akses ke-%d = %d, want 200", i+1, rec.Code)
		}
	}
	rec := l.kirim("GET", "/public/verify-qr/"+kode, "203.0.113.5:51000", "", nil)
	var tunggu int
	if _, err := fmt.Sscanf(rec.Header().Get("Retry-After"), "%d", &tunggu); rec.Code != http.StatusTooManyRequests || err != nil || tunggu < 1 || tunggu > 60 {
		t.Fatalf("akses ke-301 = %d Retry-After %q, want 429 dan 1..60 detik", rec.Code, rec.Header().Get("Retry-After"))
	}
	if rec := l.kirim("GET", "/public/verify-qr/"+kode, "203.0.113.6:51000", "", nil); rec.Code != http.StatusOK {
		t.Errorf("alamat lain = %d, want 200", rec.Code)
	}
}

// Penyimpan percobaan tidak terbaca: pembatas verifikasi tidak memblokir (layanan verifikasinya sendiri gagal-tertutup 503),
// sedangkan pembatas login prototipe tetap gagal-tertutup.
func TestBatasVerifikasiBukaBilaPenyimpanRusak(t *testing.T) {
	simpan := &simpanUji{}
	l := bangunLingkungan(t, config.Config{}, simpan)
	kode, _ := l.daftarkan(t, "KW/MANTANGAI/2026/12/0004")
	simpan.setGalat(errors.New("PostgreSQL mati"))
	if rec := l.kirim("GET", "/public/verify-qr/"+kode, "203.0.113.5:51000", "", nil); rec.Code != http.StatusOK {
		t.Errorf("verifikasi saat penyimpan percobaan rusak = %d, want 200 (bukan 429 menyesatkan)", rec.Code)
	}
	rec := l.kirim("POST", "/login/rme", "203.0.113.5:51000", "", url.Values{"username": {"demo"}, "password": {"demo"}})
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("login prototipe saat penyimpan rusak = %d, want 429 (gagal-tertutup)", rec.Code)
	}
}

// Login prototipe: lima gagal memblokir, hitungannya tahan restart (penyimpan bersama), dan alamat lain tidak terkena.
func TestLoginPrototipeDibatasiDiPenyimpanBersama(t *testing.T) {
	simpan := &simpanUji{}
	cfg := config.Config{Env: "staging"}
	a := bangunLingkungan(t, cfg, simpan)
	salah := url.Values{"username": {"demo"}, "password": {"salah"}}
	for i := 0; i < 5; i++ {
		if rec := a.kirim("POST", "/login/rme", "203.0.113.5:51000", "", salah); rec.Code != http.StatusUnauthorized {
			t.Fatalf("gagal ke-%d = %d, want 401", i+1, rec.Code)
		}
	}
	if rec := a.kirim("POST", "/login/rme", "203.0.113.5:51000", "", url.Values{"username": {"demo"}, "password": {"demo"}}); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("setelah 5 gagal, kredensial benar = %d, want 429", rec.Code)
	}
	b := bangunLingkungan(t, cfg, simpan) // proses baru memakai penyimpan yang sama
	if rec := b.kirim("POST", "/login/rme", "203.0.113.5:51000", "", url.Values{"username": {"demo"}, "password": {"demo"}}); rec.Code != http.StatusTooManyRequests {
		t.Errorf("setelah restart = %d, want 429 (hitungan di penyimpan bersama)", rec.Code)
	}
	if rec := b.kirim("POST", "/login/rme", "203.0.113.6:51000", "", url.Values{"username": {"demo"}, "password": {"demo"}}); rec.Code != http.StatusOK {
		t.Errorf("alamat lain = %d, want 200", rec.Code)
	}
}

// Login prototipe demo/demo dan dasbor /demo hanya ada di staging atau tanpa database; tidak ada di produksi.
func TestLoginPrototipeTidakAdaDiProduksi(t *testing.T) {
	demo := url.Values{"username": {"demo"}, "password": {"demo"}}
	for nama, tc := range map[string]struct {
		cfg   config.Config
		aktif bool
	}{
		"produksi dengan database":   {config.Config{Env: "production", DatabaseURL: "postgres://x"}, false},
		"env kosong dengan database": {config.Config{DatabaseURL: "postgres://x"}, false},
		"staging dengan database":    {config.Config{Env: "staging", DatabaseURL: "postgres://x"}, true},
		"tanpa database":             {config.Config{Env: "production"}, true},
	} {
		t.Run(nama, func(t *testing.T) {
			l := bangunLingkungan(t, tc.cfg, nil)
			login := l.kirim("POST", "/login/rme", "203.0.113.5:51000", "", demo)
			dasbor := l.kirim("GET", "/demo/rme", "203.0.113.5:51000", "", nil)
			if tc.aktif {
				if login.Code != http.StatusOK || dasbor.Code != http.StatusOK {
					t.Errorf("login %d, dasbor %d, want 200 keduanya", login.Code, dasbor.Code)
				}
				return
			}
			if login.Code != http.StatusNotFound || dasbor.Code != http.StatusNotFound {
				t.Errorf("login %d, dasbor %d, want 404 keduanya", login.Code, dasbor.Code)
			}
			if strings.Contains(login.Body.String(), "/demo/") {
				t.Error("jawaban login memuat tujuan /demo/ di produksi")
			}
		})
	}
}

// Setiap pintu pemeriksaan menghitung kode yang tidak ditemukan: cek cepat dan POST PIN pada kode asing sama dengan GET.
func TestBatasVerifikasiSemuaPintuMenghitungKegagalan(t *testing.T) {
	pintu := map[string]func(l *lingkunganUji, i int, remote string){
		"cek cepat": func(l *lingkunganUji, i int, remote string) {
			l.kirim("GET", "/public/cek-qr?kode="+kodeAcak(i), remote, "", nil)
		},
		"POST PIN": func(l *lingkunganUji, i int, remote string) {
			l.kirim("POST", "/public/verify-qr/"+kodeAcak(i), remote, "", url.Values{"pin": {"0000"}})
		},
	}
	for nama, kirimGagal := range pintu {
		t.Run(nama, func(t *testing.T) {
			l := bangunLingkungan(t, config.Config{}, nil)
			kode, _ := l.daftarkan(t, "KW/MANTANGAI/2026/12/0005")
			for i := 0; i < 30; i++ {
				kirimGagal(l, i, "203.0.113.5:51000")
			}
			if rec := l.kirim("GET", "/public/verify-qr/"+kode, "203.0.113.5:51000", "", nil); rec.Code != http.StatusTooManyRequests {
				t.Errorf("setelah 30 kegagalan lewat %s = %d, want 429", nama, rec.Code)
			}
			if rec := l.kirim("GET", "/public/verify-qr/"+kode, "203.0.113.6:51000", "", nil); rec.Code != http.StatusOK {
				t.Errorf("alamat lain = %d, want 200", rec.Code)
			}
		})
	}
}
