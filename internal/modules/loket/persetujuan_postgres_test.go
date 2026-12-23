package loket_test

import (
	"context"
	"os"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgresPersetujuanAdministrasi menyimpan persetujuan administrasi/asuransi ke kolom encounters yang baru dan
// memuatnya ulang; kunjungan contoh (tanpa persetujuan) tetap terbaca kosong.
func TestPostgresPersetujuanAdministrasi(t *testing.T) {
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
	pg := &loket.Postgres{Pool: pool}
	s := newStore(t)
	if err := s.PakaiPenyimpan(ctx, pg, true); err != nil {
		t.Fatal(err)
	}
	u := s.UnitByID("pkm-mantangai")
	k, err := s.DaftarKunjunganBerpersetujuan(u, "P-0001", "PTM", "dr. Contoh A", "BPJS", "Sakit",
		loket.Persetujuan{Dasar: loket.SetujuKeluargaTertulis, Hubungan: "ORANG_TUA"}, olehSetuju)
	if err != nil {
		t.Fatal(err)
	}
	s2 := newStore(t)
	if err := s2.PakaiPenyimpan(ctx, pg, true); err != nil {
		t.Fatal(err)
	}
	row, ok := s2.KunjunganByID(k.ID)
	if !ok || row.K.Persetujuan.Dasar != loket.SetujuKeluargaTertulis || row.K.Persetujuan.Hubungan != "ORANG_TUA" {
		t.Fatalf("persetujuan termuat = %+v (ada %v)", row.K.Persetujuan, ok)
	}
	for _, id := range []string{"V-0001", "V-0002"} {
		if r, ok := s2.KunjunganByID(id); ok && !r.K.Persetujuan.Kosong() {
			t.Errorf("kunjungan contoh %s punya persetujuan %+v", id, r.K.Persetujuan)
		}
	}
	// CHECK database menolak keluarga tanpa hubungan dan dasar di luar daftar baku.
	for _, c := range []struct{ dasar, hub string }{{"KELUARGA_TERTULIS", ""}, {"PASIEN_TERTULIS", "ORANG_TUA"}, {"LISAN", ""}} {
		k2 := k
		k2.ID = "V-UJI-" + c.dasar
		k2.Persetujuan = loket.Persetujuan{Dasar: c.dasar, Hubungan: c.hub}
		if err := pg.SimpanKunjungan(ctx, k2, "pkm-mantangai"); err == nil {
			t.Errorf("database menerima persetujuan tidak sah %+v", k2.Persetujuan)
		}
	}
}
