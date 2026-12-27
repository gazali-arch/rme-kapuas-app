package dokumen

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// simpanBersama meniru penyimpan PostgreSQL yang dibagi dua proses.
type simpanBersama struct {
	mu sync.Mutex
	n  map[string]int
	s  map[string]time.Time
}

func (b *simpanBersama) Baca(_ context.Context, jenis, kunci string) (int, time.Time, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n, ok := b.n[jenis+kunci]
	return n, b.s[jenis+kunci], ok, nil
}

func (b *simpanBersama) Catat(_ context.Context, jenis, kunci string, sekarang, sampai time.Time) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := jenis + kunci
	if s, ok := b.s[k]; !ok || s.Before(sekarang) {
		b.n[k] = 0
	}
	b.n[k]++
	b.s[k] = sampai
	return b.n[k], nil
}

func (b *simpanBersama) Reset(_ context.Context, jenis, kunci string, sekarang time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.n[jenis+kunci], b.s[jenis+kunci] = 0, sekarang
	return nil
}

var _ auth.PenyimpanPercobaan = (*simpanBersama)(nil)

// Lima PIN salah pada satu proses menutup kode itu di proses lain (atau setelah restart) yang memakai penyimpan sama,
// dan kode lain tetap terbuka.
func TestPINSalahDibagiLewatPenyimpan(t *testing.T) {
	jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	bersama := &simpanBersama{n: map[string]int{}, s: map[string]time.Time{}}
	a, sb := siapkanSBBK(t)
	a.Now = func() time.Time { return jam }
	a.PakaiPenyimpanPercobaan(bersama)
	kode := a.Pen.Kode(JenisSBBK, sb.Nomor)
	for i := 0; i < 5; i++ {
		if _, err := a.BukaRincian(kode, "000000"); !errors.Is(err, ErrPIN) {
			t.Fatalf("PIN salah ke-%d = %v", i+1, err)
		}
	}
	// Proses kedua (atau sesudah restart): objek baru atas data yang sama dan penyimpan yang sama.
	b := &Pemeriksa{Pen: a.Pen, Lk: a.Lk, Apotek: a.Apotek, Now: func() time.Time { return jam }}
	b.PakaiPenyimpanPercobaan(bersama)
	if _, err := b.BukaRincian(kode, b.Pen.PIN(JenisSBBK, sb.Nomor)); !errors.Is(err, ErrTerblokir) {
		t.Fatalf("PIN benar pada proses lain setelah 5 salah = %v, want ErrTerblokir", err)
	}
	jam = jam.Add(16 * time.Minute)
	if _, err := b.BukaRincian(kode, b.Pen.PIN(JenisSBBK, sb.Nomor)); err != nil {
		t.Fatalf("setelah jendela lewat = %v, want berhasil", err)
	}
}
