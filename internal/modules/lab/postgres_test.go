package lab_test

import (
	"context"
	"os"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/lab"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgresHasilLabTerkunci: hasil boleh diperbarui sebelum validasi; setelah divalidasi database menolak perubahan
// dan penghapusan, dan hasil terbaca kembali utuh.
func TestPostgresHasilLabTerkunci(t *testing.T) {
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
	pg := &lab.Postgres{Pool: pool}
	now := time.Now().UTC().Truncate(time.Microsecond)
	h := lab.Hasil{VID: "V-LAB-UJI", Unit: "pkm-mantangai", Item: []lab.Item{{Kode: "GDS", Nilai: "45", Tanda: "LL"}}, DiisiOleh: "ATLM", DiisiAt: now}
	if err := pg.Simpan(ctx, h, now); err != nil {
		t.Fatal(err)
	}
	h.Item = append(h.Item, lab.Item{Kode: "HB", Nilai: "14", Tanda: "N"})
	if err := pg.Simpan(ctx, h, now); err != nil {
		t.Fatalf("perbarui sebelum validasi: %v", err)
	}
	h.Valid, h.ValidOleh, h.ValidAt = true, "ATLM", now
	if err := pg.Simpan(ctx, h, now); err != nil {
		t.Fatalf("validasi: %v", err)
	}
	h.Item[0].Nilai = "100"
	if err := pg.Simpan(ctx, h, now); err == nil {
		t.Error("database harus menolak perubahan hasil tervalidasi")
	}
	if _, err := pool.Exec(ctx, "DELETE FROM hasil_lab WHERE encounter_id = 'V-LAB-UJI'"); err == nil {
		t.Error("database harus menolak penghapusan hasil lab")
	}
	got, err := pg.Muat(ctx, now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got[0].Valid || len(got[0].Item) != 2 || got[0].Item[0].Nilai != "45" {
		t.Errorf("hasil terbaca = %+v", got)
	}
}
