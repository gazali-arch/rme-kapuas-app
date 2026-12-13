package ranap_test

import (
	"context"
	"os"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgresRawatInapTerkunci: rawat inap boleh diperbarui selama dirawat; setelah pulang database menolak
// perubahan dan penghapusan; nomor terakhir dan isi terbaca kembali.
func TestPostgresRawatInapTerkunci(t *testing.T) {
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
	pg := &ranap.Postgres{Pool: pool}
	now := time.Now().UTC().Truncate(time.Microsecond)
	r := ranap.Rawat{ID: "R-0007", Nomor: 7, Unit: "pkm-mantangai", PasienID: "P-UJI", AsalVID: "V-RANAP-UJI", Masuk: now, Bed: "U-1", DPJP: "dr. Uji", Indikasi: "Uji"}
	if err := pg.Simpan(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.Observasi = append(r.Observasi, ranap.Observasi{Waktu: now, RR: 18, Nadi: 80, Sistolik: 120, Suhu: 370, Kesadaran: 1})
	if err := pg.Simpan(ctx, r); err != nil {
		t.Fatalf("perbarui selama dirawat: %v", err)
	}
	r.Pulang = &ranap.Pulang{Waktu: now, Cara: "SEMBUH", Kondisi: "Baik", Resume: "Uji"}
	if err := pg.Simpan(ctx, r); err != nil {
		t.Fatalf("pulang: %v", err)
	}
	r.Bed = "U-2"
	if err := pg.Simpan(ctx, r); err == nil {
		t.Error("database harus menolak perubahan setelah pulang")
	}
	if _, err := pool.Exec(ctx, "DELETE FROM rawat_inap WHERE id = 'R-0007'"); err == nil {
		t.Error("database harus menolak penghapusan rawat inap")
	}
	if n, err := pg.NomorTerakhir(ctx); err != nil || n != 7 {
		t.Errorf("nomor terakhir = %d %v", n, err)
	}
	got, err := pg.Muat(ctx, now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Pulang == nil || len(got[0].Observasi) != 1 || got[0].Bed != "U-1" {
		t.Errorf("rawat inap terbaca = %+v", got)
	}
}
