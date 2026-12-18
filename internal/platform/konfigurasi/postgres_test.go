package konfigurasi_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/konfigurasi"
)

// TestPostgresKonfigurasi: seed migrasi termuat, versi baru bernomor berurutan, versi lama tidak dapat diubah atau dihapus,
// dan penyimpanan bersamaan menghasilkan nomor versi unik (yang kalah dibatalkan, bukan ganda).
func TestPostgresKonfigurasi(t *testing.T) {
	url := os.Getenv("DATABASE_URL_UJI")
	if url == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := db.Buka(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})
	now := func() time.Time { return time.Date(2027, 3, 15, 10, 0, 0, 0, time.UTC) }
	s := konfigurasi.NewStore(now)
	if err := s.PakaiPenyimpan(ctx, &konfigurasi.Postgres{Pool: pool}); err != nil {
		t.Fatal(err)
	}
	v, ok := s.Aktif("sasaran", "persen_bumil_risti", now())
	if !ok || v.Nilai["nilai"] != "20" || v.Nomor != 1 || v.Oleh != "seed" {
		t.Fatalf("seed = %+v %v", v, ok)
	}
	if v, ok := s.Aktif("jadwal_p1", "siklus_p1", now()); !ok || v.Nilai["bulan_mulai"] != "7" || v.Nilai["bulan_selesai"] != "8" {
		t.Fatalf("seed jadwal = %+v %v", v, ok)
	}
	// Seed target mutu migrasi sama dengan isi bawaan mode tanpa database.
	for _, t0 := range konfigurasi.DaftarTargetAwal {
		v, ok := s.Aktif("target_mutu", t0.Kunci, now())
		if !ok || v.Nilai["target"] != t0.Target || v.Nilai["satuan"] != t0.Satuan || v.Nilai["nama"] != t0.Nama || v.Nilai["kelompok"] != t0.Kelompok || v.Nilai["sumber"] != t0.Sumber {
			t.Fatalf("seed target_mutu %s = %+v %v", t0.Kunci, v.Nilai, ok)
		}
	}
	m := konfigurasi.Masukan{Jenis: "sasaran", Kunci: "cbr", BerlakuMulai: "2027-04-01", Nilai: map[string]string{"nilai": "17.5", "satuan": "per 1.000"}, Alasan: "SK Bupati contoh nomor 1", Oleh: "Petugas"}
	if v, err := s.Tambah(ctx, m); err != nil || v.Nomor != 1 {
		t.Fatalf("versi 1 = %+v %v", v, err)
	}
	m.BerlakuMulai, m.Nilai = "2027-07-01", map[string]string{"nilai": "18", "satuan": "per 1.000"}
	if v, err := s.Tambah(ctx, m); err != nil || v.Nomor != 2 {
		t.Fatalf("versi 2 = %+v %v", v, err)
	}
	// Dimuat ulang dari database: sama.
	s2 := konfigurasi.NewStore(now)
	if err := s2.PakaiPenyimpan(ctx, &konfigurasi.Postgres{Pool: pool}); err != nil {
		t.Fatal(err)
	}
	if r := s2.Riwayat("sasaran", "cbr"); len(r) != 2 || r[0].Nilai["nilai"] != "17.5" || r[1].Nilai["nilai"] != "18" || r[1].BerlakuMulai.Format("2006-01-02") != "2027-07-01" {
		t.Errorf("riwayat dari database = %+v", r)
	}
	if _, err := pool.Exec(ctx, "UPDATE konfigurasi_berversi SET alasan = 'x'"); err == nil {
		t.Error("versi konfigurasi tidak boleh diubah")
	}
	if _, err := pool.Exec(ctx, "DELETE FROM konfigurasi_berversi"); err == nil {
		t.Error("versi konfigurasi tidak boleh dihapus")
	}
	// Bersamaan pada kunci baru: nomor versi unik; yang bentrok ditolak dengan ErrBentrok.
	pg := &konfigurasi.Postgres{Pool: pool}
	var wg sync.WaitGroup
	var mu sync.Mutex
	nomor := map[int]bool{}
	for i := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			no, err := pg.Simpan(context.Background(), konfigurasi.Versi{Jenis: "sasaran", Kunci: "pengali_uji", BerlakuMulai: time.Date(2027, 1, 1+i, 0, 0, 0, 0, time.UTC),
				Nilai: map[string]string{"nilai": "1", "satuan": "x"}, Alasan: "uji bersamaan", Oleh: "Uji"})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				if nomor[no] {
					t.Errorf("nomor versi ganda %d", no)
				}
				nomor[no] = true
			case errors.Is(err, konfigurasi.ErrBentrok):
			default:
				t.Errorf("galat tak terduga: %v", err)
			}
		}()
	}
	wg.Wait()
	if len(nomor) == 0 {
		t.Error("minimal satu penyimpanan bersamaan harus berhasil")
	}
}
