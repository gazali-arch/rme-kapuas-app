package publicportal

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
)

func lajuUji(maks, kapasitas int, jam *time.Time) *pembatasLaju {
	p := newPembatasLaju(maks, time.Minute, kapasitas)
	p.now = func() time.Time { return *jam }
	return p
}

func TestPembatasLajuBatasDanJendela(t *testing.T) {
	jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	p := lajuUji(3, 100, &jam)
	for i := 0; i < 3; i++ {
		if ok, _ := p.Izinkan("a"); !ok {
			t.Fatalf("akses %d harus diizinkan", i+1)
		}
	}
	jam = jam.Add(20 * time.Second)
	ok, tunggu := p.Izinkan("a")
	if ok || tunggu != 40 {
		t.Fatalf("akses ke-4 = %v tunggu %d, want ditolak dan 40 detik", ok, tunggu)
	}
	if ok, _ := p.Izinkan("b"); !ok {
		t.Error("kunci lain tidak boleh terkena")
	}
	jam = jam.Add(40 * time.Second) // jendela berganti
	if ok, _ := p.Izinkan("a"); !ok {
		t.Error("jendela baru harus mengizinkan lagi")
	}
	// Retry-After minimal 1 detik walau sisa jendela di bawah satu detik.
	jam = jam.Add(59*time.Second + 900*time.Millisecond)
	p.Izinkan("a")
	p.Izinkan("a")
	if ok, tunggu := p.Izinkan("a"); ok || tunggu != 1 {
		t.Errorf("sisa di bawah satu detik: ok=%v tunggu=%d, want ditolak dan 1", ok, tunggu)
	}
}

// Tabel penuh: kunci baru yang tidak muat memakai satu bucket limpahan bersama dengan batas yang sama, sehingga banjir alamat
// tetap terkendali tanpa menambah memori; entri kedaluwarsa dibuang dan alamat baru kembali dilacak sendiri.
func TestPembatasLajuTabelPenuhMemakaiBucketLimpahan(t *testing.T) {
	jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	p := lajuUji(5, 3, &jam)
	for i := 0; i < 3; i++ {
		p.Izinkan(fmt.Sprintf("ip-%d", i))
	}
	// Alamat ke-4 dan seterusnya berbagi satu bucket (batas 5 per menit untuk seluruhnya).
	diizinkan := 0
	for i := 3; i < 3+50; i++ {
		if ok, _ := p.Izinkan(fmt.Sprintf("ip-%d", i)); ok {
			diizinkan++
		}
	}
	if diizinkan != 5 {
		t.Errorf("alamat di luar kapasitas yang diizinkan = %d, want 5 (satu bucket bersama)", diizinkan)
	}
	if n := p.ukuran(); n > 4 {
		t.Errorf("tabel berisi %d kunci, want paling banyak kapasitas+1 = 4", n)
	}
	// Alamat yang sudah dilacak tetap memakai jatahnya sendiri, tidak terseret limpahan.
	if ok, _ := p.Izinkan("ip-0"); !ok {
		t.Error("alamat yang sudah dilacak harus tetap memakai jatah sendiri")
	}
	// Jendela berganti: entri lama dapat dibuang sehingga alamat baru kembali dilacak sendiri.
	jam = jam.Add(2 * time.Minute)
	if ok, _ := p.Izinkan("ip-baru"); !ok {
		t.Fatal("alamat baru setelah jendela berganti harus diizinkan")
	}
	for i := 0; i < 4; i++ {
		p.Izinkan("ip-baru")
	}
	if ok, _ := p.Izinkan("ip-baru"); ok {
		t.Error("alamat baru harus punya jatah sendiri (6 akses > 5)")
	}
	if ok, _ := p.Izinkan("ip-lain"); !ok {
		t.Error("alamat lain tidak boleh terseret jatah ip-baru setelah tabel kosong kembali")
	}
}

// Sapuan entri kedaluwarsa tidak dilakukan pada tiap permintaan saat tabel penuh oleh entri aktif (biaya O(N) per permintaan).
func TestPembatasLajuSapuanTerbatasSekaliPerDetik(t *testing.T) {
	jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	p := lajuUji(5, 1000, &jam)
	for i := 0; i < 1000; i++ {
		p.Izinkan(fmt.Sprintf("ip-%d", i))
	}
	mulai := time.Now()
	for i := 0; i < 20000; i++ {
		p.Izinkan(fmt.Sprintf("baru-%d", i%5000)) // tabel penuh entri aktif
	}
	if d := time.Since(mulai); d > 3*time.Second {
		t.Errorf("20 ribu permintaan pada tabel penuh memakan %v; sapuan tampaknya berjalan pada tiap permintaan", d)
	}
	if n := p.ukuran(); n > 1001 {
		t.Errorf("tabel melebihi kapasitas+1: %d", n)
	}
}

func TestPembatasLajuSerentak(t *testing.T) {
	p := newPembatasLaju(100, time.Minute, 50)
	var wg sync.WaitGroup
	var mu sync.Mutex
	diizinkan := 0
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				if ok, _ := p.Izinkan("sama"); ok {
					mu.Lock()
					diizinkan++
					mu.Unlock()
				}
				p.Izinkan(fmt.Sprintf("ip-%d-%d", g, i))
			}
		}()
	}
	wg.Wait()
	if diizinkan != 100 {
		t.Errorf("akses yang diizinkan untuk satu kunci = %d, want tepat 100", diizinkan)
	}
	if n := p.ukuran(); n > 51 {
		t.Errorf("tabel melebihi kapasitas+1: %d", n)
	}
}

// Pemasangan limiter pada Handler: kegagalan verifikasi memakai jendela tetap 15 menit dengan batas 30; login prototipe
// memakai jendela bergeser dengan batas 5 (kredensial).
func TestLimiterHandlerTerpasangSesuaiRancangan(t *testing.T) {
	h := New(config.Config{}, nil, nil, nil)
	jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	h.gagalVerif.AturJam(func() time.Time { return jam })
	h.lim.AturJam(func() time.Time { return jam })

	// Satu kegagalan tiap 4 menit selama 3 jam: jendela tetap tidak pernah menampung lebih dari 4 kegagalan.
	for i := 0; i < 45; i++ {
		h.gagalVerif.Gagal("203.0.113.5")
		if h.gagalVerif.Terblokir("203.0.113.5") {
			t.Fatalf("kegagalan jarang (1 per 4 menit) memblokir pada ke-%d: jendela tidak tetap", i+1)
		}
		jam = jam.Add(4 * time.Minute)
	}
	// 30 kegagalan cepat memblokir tepat pada yang ke-30.
	for i := 0; i < 29; i++ {
		h.gagalVerif.Gagal("203.0.113.6")
	}
	if h.gagalVerif.Terblokir("203.0.113.6") {
		t.Fatal("29 kegagalan tidak boleh memblokir")
	}
	h.gagalVerif.Gagal("203.0.113.6")
	if !h.gagalVerif.Terblokir("203.0.113.6") {
		t.Fatal("kegagalan ke-30 harus memblokir")
	}
	// Login prototipe: 5 kegagalan memblokir.
	for i := 0; i < 5; i++ {
		h.lim.Gagal("203.0.113.7")
	}
	if !h.lim.Terblokir("203.0.113.7") {
		t.Error("login prototipe harus terblokir setelah 5 kegagalan")
	}
}
