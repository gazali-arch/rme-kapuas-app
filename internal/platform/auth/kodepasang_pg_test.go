package auth

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// Dengan PostgreSQL sungguhan (dilewati tanpa DATABASE_URL_UJI): migrasi 00050, penerbitan yang menggantikan kode
// lama, kedaluwarsa menurut jam suntikan, dan sekali pakai atomik di bawah permintaan serentak.
func TestPostgresKodePasang(t *testing.T) {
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
		_, _ = pool.Exec(context.Background(), `DELETE FROM totp_kode_pasang; DELETE FROM sesi; DELETE FROM user_roles; DELETE FROM users`)
		_ = db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets)
	})
	var ada bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('totp_kode_pasang') IS NOT NULL`).Scan(&ada); err != nil || !ada {
		t.Fatalf("tabel totp_kode_pasang tidak ada setelah migrasi (err %v)", err)
	}
	h := cepat{}
	k := kunciUji(t)
	if err := BuatAkun(ctx, pool, h, "kapus.kode", "Kapus Kode", "sandi-uji-12345", "kapus", "pkm-mantangai"); err != nil {
		t.Fatal(err)
	}
	pg := &PgUsers{Pool: pool}
	u, ok, err := pg.Cari("kapus.kode")
	if err != nil || !ok {
		t.Fatalf("cari: %v %v", ok, err)
	}
	t0 := time.Date(2026, 5, 4, 8, 0, 0, 0, time.UTC)

	kode1, sampai, err := TerbitkanKodePasang(ctx, pool, h, k, "kapus.kode", "tim-it", t0)
	if err != nil || !sampai.Equal(t0.Add(MasaBerlakuKodePasang)) {
		t.Fatalf("terbit: %v sampai %v", err, sampai)
	}
	var hash string
	if err := pool.QueryRow(ctx, `SELECT kode_hash FROM totp_kode_pasang WHERE user_id = $1 AND dipakai_at IS NULL`, u.ID).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if hash == kode1 || hash == "" {
		t.Error("hash harus tersimpan dan bukan kode mentah")
	}
	if _, _, err := TerbitkanKodePasang(ctx, pool, h, k, "tidak.ada", "tim-it", t0); err == nil {
		t.Error("akun tidak ada harus galat")
	}

	// Kode baru menggantikan: hanya satu aktif per akun; kode lama tidak lagi dikenali.
	kode2, _, err := TerbitkanKodePasang(ctx, pool, h, k, "kapus.kode", "tim-it", t0)
	if err != nil {
		t.Fatal(err)
	}
	var aktif int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM totp_kode_pasang WHERE user_id = $1 AND dipakai_at IS NULL`, u.ID).Scan(&aktif); err != nil || aktif != 1 {
		t.Fatalf("kode aktif = %d (err %v), want 1", aktif, err)
	}
	// Kode lama tidak lagi cocok dengan hash aktif; kode baru cocok.
	if aktifRow, ada, err := pg.KodePasangAktif(u.ID, t0.Add(time.Hour)); err != nil || !ada {
		t.Fatalf("aktif: %v %v", ada, err)
	} else if ok, _ := h.Verify(bahanKodePasang(k, u.ID, kode1), aktifRow.Hash); ok {
		t.Error("kode lama masih cocok setelah kode baru terbit")
	}

	// Penerbitan serentak: tidak pernah lebih dari satu kode aktif (indeks unik parsial); yang kalah boleh galat.
	var sukses atomic.Int32
	var wgT sync.WaitGroup
	for i := 0; i < 5; i++ {
		wgT.Add(1)
		go func() {
			defer wgT.Done()
			if _, _, err := TerbitkanKodePasang(ctx, pool, h, k, "kapus.kode", "tim-it", t0); err == nil {
				sukses.Add(1)
			}
		}()
	}
	wgT.Wait()
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM totp_kode_pasang WHERE user_id = $1 AND dipakai_at IS NULL`, u.ID).Scan(&aktif); err != nil || aktif != 1 || sukses.Load() < 1 {
		t.Fatalf("setelah penerbitan serentak: aktif=%d sukses=%d err=%v; mau tepat 1 aktif dan minimal 1 sukses", aktif, sukses.Load(), err)
	}
	// Kode untuk uji berikutnya diterbitkan ulang agar hash cocok dengan kode2.
	kode2, _, err = TerbitkanKodePasang(ctx, pool, h, k, "kapus.kode", "tim-it", t0)
	if err != nil {
		t.Fatal(err)
	}

	// PunyaTOTP dan reset: reset mencabut kode aktif lama dalam transaksi yang sama.
	if punya, err := PunyaTOTP(ctx, pool, "kapus.kode"); err != nil || punya {
		t.Errorf("PunyaTOTP akun baru = %v, %v; mau false", punya, err)
	}
	if _, err := PunyaTOTP(ctx, pool, "tidak.ada"); !errors.Is(err, ErrAkunTidakAda) {
		t.Errorf("PunyaTOTP akun tidak ada: %v", err)
	}
	if err := ResetTOTP(ctx, pool, "kapus.kode"); err != nil {
		t.Fatal(err)
	}
	if _, ada, err := pg.KodePasangAktif(u.ID, time.Now()); err != nil || ada {
		t.Errorf("setelah reset kode lama harus tercabut: ada=%v err=%v", ada, err)
	}
	kode2, _, err = TerbitkanKodePasang(ctx, pool, h, k, "kapus.kode", "tim-it", t0)
	if err != nil {
		t.Fatal(err)
	}

	// Kedaluwarsa: 24 jam kurang 1 detik ada, tepat 24 jam tidak.
	if _, ada, err := pg.KodePasangAktif(u.ID, t0.Add(MasaBerlakuKodePasang-time.Second)); err != nil || !ada {
		t.Errorf("24 jam kurang 1 detik: ada=%v err=%v", ada, err)
	}
	if _, ada, err := pg.KodePasangAktif(u.ID, t0.Add(MasaBerlakuKodePasang)); err != nil || ada {
		t.Errorf("tepat 24 jam: ada=%v err=%v", ada, err)
	}
	row, ada2, err := pg.KodePasangAktif(u.ID, t0.Add(time.Hour))
	if err != nil || !ada2 {
		t.Fatalf("aktif: %v %v", ada2, err)
	}
	if ok, err := h.Verify(bahanKodePasang(k, u.ID, kode2), row.Hash); err != nil || !ok {
		t.Errorf("hash tersimpan harus cocok dengan kode terbaru: %v %v", ok, err)
	}
	if err := pg.CatatGagalKodePasang(row.ID); err != nil {
		t.Fatal(err)
	}
	var gagal int
	if err := pool.QueryRow(ctx, `SELECT gagal_hitung FROM totp_kode_pasang WHERE id = $1`, row.ID).Scan(&gagal); err != nil || gagal != 1 {
		t.Errorf("gagal_hitung = %d (err %v), want 1", gagal, err)
	}
	// Pakai setelah kedaluwarsa ditolak oleh UPDATE bersyarat.
	if ok, err := pg.PakaiKodePasang(row.ID, t0.Add(MasaBerlakuKodePasang)); err != nil || ok {
		t.Errorf("pakai saat kedaluwarsa: ok=%v err=%v", ok, err)
	}

	// Sekali pakai atomik: 10 goroutine memakai kode yang sama, tepat satu menang.
	var menang atomic.Int32
	var wg sync.WaitGroup
	mulai := make(chan struct{})
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-mulai
			if ok, err := pg.PakaiKodePasang(row.ID, t0.Add(time.Hour)); err != nil {
				t.Errorf("pakai: %v", err)
			} else if ok {
				menang.Add(1)
			}
		}()
	}
	close(mulai)
	wg.Wait()
	if menang.Load() != 1 {
		t.Errorf("pemenang = %d, want tepat 1", menang.Load())
	}
	if _, ada, _ := pg.KodePasangAktif(u.ID, t0.Add(time.Hour)); ada {
		t.Error("kode terpakai tidak boleh aktif lagi")
	}

	// Alur layanan penuh di atas PgUsers: kode benar sekali pakai, kedua kali ditolak.
	kode3, _, err := TerbitkanKodePasang(ctx, pool, h, k, "kapus.kode", "tim-it", t0)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(pg, h, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	svc.TOTP = NewTOTP(k, "SIKDA-RME Kapuas")
	svc.TOTP.sekarang = func() time.Time { return t0.Add(time.Hour) }
	sess := Session{ID: "s-pg", UserID: u.ID, Username: "kapus.kode", Tahap: TahapDaftarTOTP}
	if !svc.KodePasangDiperlukan(sess) {
		t.Fatal("PgUsers harus mewajibkan kode pasang")
	}
	if err := svc.VerifikasiKodePasang(sess, audit.Sebagai("kapus"), kode3); err != nil {
		t.Fatalf("kode benar lewat PgUsers: %v", err)
	}
	if err := svc.VerifikasiKodePasang(sess, audit.Sebagai("kapus"), kode3); !errors.Is(err, ErrKodePasang) {
		t.Errorf("kode kedua kali: %v", err)
	}
}
