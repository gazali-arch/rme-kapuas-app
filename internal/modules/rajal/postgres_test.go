package rajal_test

import (
	"context"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"os"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgresPemeriksaan: isi tersimpan, dimuat ulang, dan database menolak perubahan setelah selesai.
func TestPostgresPemeriksaan(t *testing.T) {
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
	lk, s := stores(t)
	if err := lk.PakaiPenyimpan(ctx, &loket.Postgres{Pool: pool}, true); err != nil {
		t.Fatal(err)
	}
	pg := &rajal.Postgres{Pool: pool}
	if err := s.PakaiPenyimpan(ctx, pg); err != nil {
		t.Fatal(err)
	}
	const vid = "V-0001"
	if err := s.Simpan(vid, "fisik", map[string]string{"td_sis": "120", "td_dia": "80", "f_dada": "Vesikuler"}, nil, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	if err := s.TambahDx(vid, "J06.9", "ISPA", audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	if err := lk.UbahStatus(vid, "DIPERIKSA", audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	ttd := &rajal.TandaTangan{UserID: "u-uji", Nama: "dr. Contoh A", Peran: "dokter", PasienID: "P-0001", Metode: "PIN"}
	if err := s.SelesaiTTD(vid, []string{"akhir"}, audit.Sebagai("dokter"), ttd); err != nil {
		t.Fatal(err)
	}
	var waktuSama bool
	if err := pool.QueryRow(ctx, `SELECT p.visited_at = e.visited_at FROM pemeriksaan p JOIN encounters e ON e.id = p.encounter_id
		WHERE p.encounter_id = $1 AND e.visited_at >= now() - interval '1 day'`, vid).Scan(&waktuSama); err != nil || !waktuSama {
		t.Errorf("visited_at pemeriksaan harus sama dengan kunjungan (err %v)", err)
	}

	s2 := rajal.NewStore(lk, s.Cat)
	if err := s2.PakaiPenyimpan(ctx, pg); err != nil {
		t.Fatal(err)
	}
	got := s2.Get(vid)
	if !got.Selesai || got.Fields["f_dada"] != "Vesikuler" || len(got.Dx) != 1 || len(got.Diabaikan) != 1 || got.SelesaiAt.IsZero() {
		t.Fatalf("termuat ulang = %+v", got)
	}
	if got.TTD == nil || got.TTD.Nama != "dr. Contoh A" || !rajal.TTDSah(got) {
		t.Errorf("tanda tangan harus tetap sah setelah dimuat ulang dari database: %+v", got.TTD)
	}
	// Lapis kedua: walau aplikasi keliru, database tetap menolak perubahan pemeriksaan yang terkunci.
	err = pg.SimpanPemeriksaan(ctx, rajal.Encounter{VID: vid, Fields: map[string]string{}}, time.Now())
	if err == nil || !strings.Contains(err.Error(), "terkunci") {
		t.Errorf("database harus menolak perubahan pemeriksaan selesai, galat = %v", err)
	}
}
