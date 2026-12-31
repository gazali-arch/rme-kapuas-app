package auth

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// Dengan PostgreSQL sungguhan (dilewati tanpa DATABASE_URL_UJI): migrasi 00068 menerima jenis baru dan menolak jenis asing;
// klaim kode TOTP serentak dari dua instance menghasilkan tepat satu pemenang; baris yang jendelanya sudah lewat
// (sebelum pembersihan berjalan) mulai lagi dari jumlah 1; kunci yang tersimpan adalah HMAC, bukan kode atau ID akun.
func TestPostgresKlaimKodeTOTP(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL_UJI")
	if dsn == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := db.Buka(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM percobaan_gagal`)
		if err := db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})

	kunci := kunciUji(t)
	jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	baru := func() *TOTP {
		tt := NewTOTP(kunci, "uji")
		tt.PakaiPenyimpanPercobaan(&PgPercobaan{Pool: pool, Kunci: kunci})
		tt.sekarang = func() time.Time { return jam }
		return tt
	}
	a, b := baru(), baru() // dua proses yang berbagi satu database

	var wg sync.WaitGroup
	var mu sync.Mutex
	menang := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			x := a
			if i%2 == 1 {
				x = b
			}
			ok, err := x.klaimKode("u-pg", "123456")
			if err != nil {
				t.Errorf("klaimKode: %v", err)
				return
			}
			if ok {
				mu.Lock()
				menang++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if menang != 1 {
		t.Fatalf("pemenang = %d, want tepat 1", menang)
	}
	var jumlah int
	var hashTersimpan string
	if err := pool.QueryRow(ctx, `SELECT jumlah, kunci_hash FROM percobaan_gagal WHERE jenis = 'totp_pakai'`).Scan(&jumlah, &hashTersimpan); err != nil {
		t.Fatal(err)
	}
	if jumlah != 20 || len(hashTersimpan) != 64 || hashTersimpan == kunciHash("totp_pakai", "u-pg\x00123456") {
		t.Errorf("baris klaim: jumlah %d (want 20 percobaan), kunci_hash %q (harus HMAC, bukan SHA-256 polos)", jumlah, hashTersimpan)
	}

	// Jendela (2 menit) lewat: baris yang masih ada di tabel (belum dibersihkan) mulai lagi dari 1, kode diterima lagi.
	// Pakai ulang terakhir ada di jam, jadi sampai = jam + 2 menit.
	jam = jam.Add(masaKlaimKode + time.Second)
	if ok, err := b.klaimKode("u-pg", "123456"); err != nil || !ok {
		t.Fatalf("kode yang sama setelah jendela lewat = %v %v, want diterima", ok, err)
	}
	if err := pool.QueryRow(ctx, `SELECT jumlah FROM percobaan_gagal WHERE jenis = 'totp_pakai'`).Scan(&jumlah); err != nil || jumlah != 1 {
		t.Fatalf("jumlah setelah jendela lewat = %d %v, want kembali ke 1", jumlah, err)
	}
	if ok, _ := a.klaimKode("u-pg", "123456"); ok {
		t.Error("pakai ulang tepat setelah klaim baru harus ditolak")
	}

	// Jenis baru diterima CHECK; jenis asing ditolak.
	pg := &PgPercobaan{Pool: pool}
	for _, jenis := range []string{"totp_pakai", "demo_ip", "verifikasi_gagal"} {
		if _, err := pg.Catat(ctx, jenis, "kunci-uji", jam, jam.Add(time.Minute)); err != nil {
			t.Errorf("jenis %s ditolak: %v", jenis, err)
		}
	}
	if _, err := pg.Catat(ctx, "jenis_asing", "kunci-uji", jam, jam.Add(time.Minute)); err == nil {
		t.Error("jenis asing harus ditolak CHECK")
	}
}
