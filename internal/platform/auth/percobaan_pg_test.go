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

// Dengan PostgreSQL sungguhan (dilewati tanpa DATABASE_URL_UJI): migrasi 00065, penambahan atomik di bawah permintaan
// serentak, mulai lagi setelah jendela lewat, reset, dan hitungan yang terlihat oleh penyimpan kedua (instance lain).
func TestPostgresPercobaanGagal(t *testing.T) {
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
		_ = db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets)
	})
	a, b := &PgPercobaan{Pool: pool}, &PgPercobaan{Pool: pool}
	jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	window := 15 * time.Minute

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := a.Catat(ctx, "masuk_user", "10.0.0.1|uji", jam, jam.Add(window)); err != nil {
				t.Errorf("Catat: %v", err)
			}
		}()
	}
	wg.Wait()
	n, sampai, ada, err := b.Baca(ctx, "masuk_user", "10.0.0.1|uji")
	if err != nil || !ada || n != 20 || !sampai.Equal(jam.Add(window)) {
		t.Fatalf("Baca dari instance lain = %d %v %v %v, want 20 dan jendela %v", n, sampai, ada, err, jam.Add(window))
	}
	if _, _, ada, _ := b.Baca(ctx, "masuk_ip", "10.0.0.1|uji"); ada {
		t.Error("jenis lain tidak boleh berbagi hitungan")
	}
	// Jendela lewat: hitungan mulai lagi dari 1.
	if n, err := a.Catat(ctx, "masuk_user", "10.0.0.1|uji", jam.Add(window+time.Minute), jam.Add(2*window+time.Minute)); err != nil || n != 1 {
		t.Fatalf("setelah jendela lewat = %d %v, want 1", n, err)
	}
	if err := a.Reset(ctx, "masuk_user", "10.0.0.1|uji", jam.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, _, _, _ := b.Baca(ctx, "masuk_user", "10.0.0.1|uji"); n != 0 {
		t.Errorf("setelah Reset = %d, want 0", n)
	}
	// Pembersihan lewat fungsi database: hanya baris yang jendelanya lewat lebih dari sehari. Jam database sungguhan dipakai
	// oleh fungsi (batas satu jam), jadi baris uji memakai waktu nyata.
	nyata := time.Now()
	if _, err := a.Catat(ctx, "totp", "lama", nyata.Add(-5*24*time.Hour), nyata.Add(-5*24*time.Hour+window)); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Catat(ctx, "totp", "baru", nyata, nyata.Add(window)); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Catat(ctx, "totp", "aktif-lama", nyata.Add(-3*time.Hour), nyata.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := a.Bersihkan(ctx, nyata); err != nil {
		t.Fatal(err)
	}
	var sisa int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM percobaan_gagal WHERE jenis = 'totp'`).Scan(&sisa); err != nil || sisa != 2 {
		t.Errorf("baris totp setelah pembersihan = %d (%v), want 2 (lama dihapus; baru dan yang masih berjalan tetap)", sisa, err)
	}
	// Fungsi tidak boleh menghapus baris yang jendelanya lewat kurang dari satu jam walau batas yang diminta lebih baru.
	var dihapus int64
	if err := pool.QueryRow(ctx, `SELECT percobaan_gagal_bersihkan(now() + interval '10 days')`).Scan(&dihapus); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM percobaan_gagal WHERE jenis = 'totp' AND sampai > now() - interval '1 hour'`).Scan(&sisa); err != nil || sisa != 2 {
		t.Errorf("blokir yang masih berjalan terhapus: sisa %d (%v)", sisa, err)
	}
	// Limiter di atas PgPercobaan: blokir tampak dari instance kedua.
	l1, l2 := NewLimiter(5, window), NewLimiter(5, window)
	l1.now, l2.now = func() time.Time { return jam }, func() time.Time { return jam }
	l1.PakaiPenyimpan("pin", a)
	l2.PakaiPenyimpan("pin", b)
	for i := 0; i < 5; i++ {
		l1.Gagal("akun-1")
	}
	if !l2.Terblokir("akun-1") || l2.Terblokir("akun-2") {
		t.Error("blokir harus terlihat dari instance kedua dan hanya untuk kunci yang sama")
	}
}
