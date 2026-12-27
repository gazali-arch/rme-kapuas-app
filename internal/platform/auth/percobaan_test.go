package auth

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// simpanPalsu meniru PgPercobaan di memori: dipakai untuk menguji Limiter dan Service tanpa database. Dua Limiter atau
// Service yang memakai satu simpanPalsu berperilaku seperti dua proses yang berbagi PostgreSQL (atau satu proses
// sebelum dan sesudah restart).
type simpanPalsu struct {
	mu    sync.Mutex
	baris map[string]*percobaan
	galat error // galat baca dan tulis
	// galatTulis hanya menggagalkan Catat dan Reset (baca tetap berhasil), mis. replika hanya-baca atau timeout tulis.
	galatTulis error
}

func baruSimpanPalsu() *simpanPalsu { return &simpanPalsu{baris: map[string]*percobaan{}} }

func (s *simpanPalsu) Baca(_ context.Context, jenis, kunci string) (int, time.Time, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.galat != nil {
		return 0, time.Time{}, false, s.galat
	}
	b := s.baris[kunciHash(jenis, kunci)]
	if b == nil {
		return 0, time.Time{}, false, nil
	}
	return b.n, b.sampai, true, nil
}

func (s *simpanPalsu) Catat(_ context.Context, jenis, kunci string, sekarang, sampai time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.galat != nil {
		return 0, s.galat
	}
	if s.galatTulis != nil {
		return 0, s.galatTulis
	}
	k := kunciHash(jenis, kunci)
	b := s.baris[k]
	if b == nil || b.sampai.Before(sekarang) {
		b = &percobaan{}
		s.baris[k] = b
	}
	b.n++
	b.sampai = sampai
	return b.n, nil
}

func (s *simpanPalsu) Reset(_ context.Context, jenis, kunci string, sekarang time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.galat != nil {
		return s.galat
	}
	if s.galatTulis != nil {
		return s.galatTulis
	}
	if b := s.baris[kunciHash(jenis, kunci)]; b != nil {
		b.n, b.sampai = 0, sekarang
	}
	return nil
}

func limiterSimpan(p PenyimpanPercobaan, jam *time.Time) *Limiter {
	l := NewLimiter(5, 15*time.Minute)
	l.now = func() time.Time { return *jam }
	l.PakaiPenyimpan("masuk_user", p)
	return l
}

func TestLimiterPenyimpanBlokirDanKedaluwarsa(t *testing.T) {
	jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	p := baruSimpanPalsu()
	l := limiterSimpan(p, &jam)
	for i := 1; i <= 5; i++ {
		if l.Terblokir("k") {
			t.Fatalf("terblokir sebelum gagal ke-%d", i)
		}
		if n := l.Gagal("k"); n != i {
			t.Fatalf("Gagal ke-%d = %d", i, n)
		}
	}
	if !l.Terblokir("k") || l.Jumlah("k") != 5 {
		t.Fatalf("setelah 5 gagal: terblokir=%v jumlah=%d", l.Terblokir("k"), l.Jumlah("k"))
	}
	if l.Terblokir("lain") {
		t.Error("kunci lain ikut terblokir")
	}
	// Restart: pembatas baru dengan penyimpan yang sama langsung melihat blokir.
	if !limiterSimpan(p, &jam).Terblokir("k") {
		t.Error("blokir hilang pada pembatas baru (restart)")
	}
	jam = jam.Add(16 * time.Minute)
	if l.Terblokir("k") || l.Jumlah("k") != 0 {
		t.Error("blokir harus berakhir setelah jendela")
	}
	if n := l.Gagal("k"); n != 1 {
		t.Errorf("gagal setelah jendela lewat = %d, want 1", n)
	}
	l.Reset("k")
	if l.Jumlah("k") != 0 || l.Terblokir("k") {
		t.Error("Reset harus mengosongkan hitungan")
	}
}

// Kegagalan membaca penyimpan tidak boleh membuka blokir.
func TestLimiterPenyimpanBacaGagalTertutup(t *testing.T) {
	jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	p := baruSimpanPalsu()
	p.galat = errors.New("database mati")
	l := limiterSimpan(p, &jam)
	if !l.Terblokir("k") {
		t.Error("galat baca harus dianggap terblokir")
	}
	if l.Jumlah("k") < AmbangCaptcha {
		t.Error("galat baca: Jumlah harus memicu captcha")
	}
}

// Penulisan yang gagal tidak boleh membuat tebakan berulang lolos: kegagalan dihitung di memori proses sebagai cadangan,
// sehingga hitungan terus naik (pemanggil yang memblokir pada n > batas tetap bekerja) dan kunci akhirnya terblokir.
func TestLimiterPenyimpanTulisGagalTetapMenghitung(t *testing.T) {
	jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	p := baruSimpanPalsu()
	p.galatTulis = errors.New("replika hanya-baca")
	l := limiterSimpan(p, &jam)
	for i := 1; i <= 6; i++ {
		if n := l.Gagal("k"); n != i {
			t.Fatalf("Gagal ke-%d saat tulis gagal = %d, want %d", i, n, i)
		}
	}
	if !l.Terblokir("k") {
		t.Error("setelah 5 kegagalan yang tak tertulis, kunci harus terblokir lewat hitungan memori")
	}
	if l.Terblokir("lain") {
		t.Error("kunci lain ikut terblokir")
	}
	if l.Jumlah("k") < AmbangCaptcha {
		t.Errorf("Jumlah = %d saat tulis gagal, want minimal ambang captcha (%d)", l.Jumlah("k"), AmbangCaptcha)
	}
	l.Reset("k") // Reset juga gagal ditulis, tetapi hitungan memori dikosongkan
	if l.Terblokir("k") || l.Jumlah("k") != 0 {
		t.Error("Reset harus mengosongkan hitungan memori")
	}
}

// Sebagian kegagalan tertulis dan sisanya tidak: hitungan penyimpan dan memori tidak dijumlahkan, jadi tidak ada
// penguncian palsu, dan kunci tetap terkunci begitu salah satunya mencapai batas.
func TestLimiterPenyimpanTulisSebagianGagal(t *testing.T) {
	jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	p := baruSimpanPalsu()
	l := limiterSimpan(p, &jam)
	for i := 0; i < 4; i++ {
		l.Gagal("k")
	}
	if l.Terblokir("k") || l.Jumlah("k") != 4 {
		t.Fatalf("4 tertulis: terblokir=%v jumlah=%d", l.Terblokir("k"), l.Jumlah("k"))
	}
	p.galatTulis = errors.New("timeout tulis")
	for i := 0; i < 5; i++ {
		l.Gagal("k")
	}
	if !l.Terblokir("k") {
		t.Error("kunci harus terblokir setelah 5 kegagalan tak tertulis di memori")
	}
}

// Dengan kunci aplikasi, kunci dihitung HMAC: berbeda dari SHA-256 polos, stabil, dan terikat jenis.
func TestKunciHashDenganKunciAplikasi(t *testing.T) {
	k := kunciUji(t)
	a, b := &PgPercobaan{Kunci: k}, &PgPercobaan{}
	h := a.kunciHash("masuk_ip", "10.1.2.3")
	if len(h) != 64 || h == b.kunciHash("masuk_ip", "10.1.2.3") || h != a.kunciHash("masuk_ip", "10.1.2.3") || h == a.kunciHash("masuk_user", "10.1.2.3") {
		t.Errorf("HMAC tidak sesuai harapan: %q", h)
	}
}

// Kunci asli tidak boleh tersimpan: hanya hash.
func TestKunciHashTidakMemuatKunciAsli(t *testing.T) {
	h := kunciHash("masuk_user", "10.1.2.3|budi.santoso")
	if len(h) != 64 || strings.Contains(h, "budi") || strings.Contains(h, "10.1.2.3") {
		t.Errorf("hash = %q", h)
	}
	if kunciHash("masuk_user", "a") == kunciHash("masuk_ip", "a") {
		t.Error("jenis berbeda harus menghasilkan hash berbeda")
	}
}

// Dua layanan yang berbagi penyimpan (restart atau dua instance): lima salah sandi di satu menutup yang lain.
func TestServiceBlokirMasukTahanRestart(t *testing.T) {
	p := baruSimpanPalsu()
	buat := func() *Service {
		users := NewMemUsers(User{ID: "u1", Username: "siti.uji", Nama: "Siti", PasswordHash: "h:benar", Aktif: true, Penugasan: []Penugasan{{Peran: "perawat"}}})
		svc, err := NewService(users, cepat{}, 30*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		svc.PakaiPenyimpanPercobaan(p)
		return svc
	}
	a := buat()
	for i := 0; i < 5; i++ {
		_, _ = a.Masuk(Permintaan{Username: "siti.uji", Password: "salah", IP: "9.9.9.9", CaptchaID: "x", Captcha: "x"})
	}
	b := buat()
	if _, err := b.Masuk(Permintaan{Username: "siti.uji", Password: "benar", IP: "9.9.9.9"}); !errors.Is(err, ErrDiblokir) {
		t.Fatalf("masuk dengan sandi benar setelah 5 gagal pada instance lain = %v, want ErrDiblokir", err)
	}
	// IP lain tidak ikut terblokir untuk kunci pengguna+IP.
	if _, err := b.Masuk(Permintaan{Username: "siti.uji", Password: "benar", IP: "8.8.8.8"}); err != nil {
		t.Errorf("IP lain = %v, want berhasil", err)
	}
}
