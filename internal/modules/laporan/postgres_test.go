package laporan

import (
	"context"
	"os"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgresIsianLaporan: isian tersimpan, diperbarui, dikosongkan (NULL), dibaca kembali; DELETE ditolak.
func TestPostgresIsianLaporan(t *testing.T) {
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
	pg := &PostgresIsian{Pool: pool}
	n := func(v int) *int { return &v }
	if err := pg.SimpanIsian(ctx, "pkm-uji", "F10", "2026-12", "II.1", Nilai{Baru: n(4), Oleh: "Kapus"}); err != nil {
		t.Fatal(err)
	}
	if err := pg.SimpanIsian(ctx, "pkm-uji", "F10", "2026-12", "III.1", Nilai{Baru: n(3), Lama: n(2), Oleh: "Kapus"}); err != nil {
		t.Fatal(err)
	}
	if err := pg.SimpanIsian(ctx, "pkm-uji", "F10", "2026-12", "II.1", Nilai{Oleh: "Kapus"}); err != nil {
		t.Fatalf("kosongkan: %v", err)
	}
	if err := pg.SimpanIsian(ctx, "pkm-uji", "F10", "2026-12", "II.2", Nilai{Baru: n(-1), Oleh: "Kapus"}); err == nil {
		t.Error("database harus menolak nilai negatif")
	}
	m, err := pg.MuatIsian(ctx, "2026-01")
	if err != nil {
		t.Fatal(err)
	}
	if v := m[kunciIsian("pkm-uji", "F10", "2026-12", "II.1")]; v.Baru != nil {
		t.Errorf("II.1 harus kosong, dapat %v", *v.Baru)
	}
	if v := m[kunciIsian("pkm-uji", "F10", "2026-12", "III.1")]; v.Baru == nil || *v.Baru != 3 || *v.Lama != 2 {
		t.Errorf("III.1 = %+v", v)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM isian_laporan WHERE facility_id = 'pkm-uji'"); err == nil {
		t.Error("database harus menolak penghapusan isian")
	}
}
