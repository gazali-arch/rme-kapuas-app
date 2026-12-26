package dokumen

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgresSuratSakit memeriksa tabel surat_sakit (migrasi 00062): simpan dan muat ulang, keunikan nomor dan
// kunjungan, append-only, dan dua instansi Store yang menerbitkan bersamaan tanpa nomor ganda. Dilewati tanpa
// DATABASE_URL_UJI.
func TestPostgresSuratSakit(t *testing.T) {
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
	pg := &Postgres{Pool: pool}
	b, _, now := kunjunganSelesai()
	now = now.Truncate(time.Microsecond)
	f, _ := ParseFormSakit("3", "2026-12-15", "1", b.K.Daftar)
	dr := Dokter{ID: "u-1", Nama: "dr. Contoh A", Peran: "dokter_gigi"}

	s := NewSuratSakitStore(func() time.Time { return now })
	if err := s.PakaiPenyimpan(ctx, pg); err != nil {
		t.Fatal(err)
	}
	x, baru, err := s.Terbitkan(ctx, unitUji, b, f, dr)
	if err != nil || !baru {
		t.Fatalf("terbit: %v baru=%v", err, baru)
	}
	s2 := NewSuratSakitStore(func() time.Time { return now })
	if err := s2.PakaiPenyimpan(ctx, pg); err != nil {
		t.Fatal(err)
	}
	y, ada := s2.Get(b.K.ID)
	if !ada || y.Nomor != x.Nomor || !y.Sah() || y.LamaHari != 3 || !y.CantumDx || !y.Mulai.Equal(x.Mulai) || y.DokterPeran != "dokter_gigi" {
		t.Fatalf("muat ulang = %+v (ada=%v), want %+v", y, ada, x)
	}
	if again, baru, _ := s2.Terbitkan(ctx, unitUji, b, f, dr); baru || again.Nomor != x.Nomor {
		t.Error("terbit ulang setelah muat harus memberi nomor sama")
	}

	// Keunikan: nomor dan kunjungan tidak boleh ganda; peran di luar dokter ditolak CHECK.
	dup := x
	dup.VID = "V-lain"
	if err := pg.TambahSuratSakit(ctx, dup); err == nil {
		t.Error("nomor ganda harus ditolak database")
	}
	dup = x
	dup.Nomor, dup.Urut = "SKI/P6203/0099/2026", 99
	if err := pg.TambahSuratSakit(ctx, dup); err == nil {
		t.Error("dua surat untuk satu kunjungan harus ditolak database")
	}
	bad := x
	bad.VID, bad.Nomor, bad.Urut, bad.DokterPeran = "V-x", "SKI/P6203/0098/2026", 98, "perawat"
	if err := pg.TambahSuratSakit(ctx, bad); err == nil {
		t.Error("peran perawat harus ditolak CHECK")
	}

	// Append-only.
	if _, err := pool.Exec(ctx, "UPDATE surat_sakit SET lama_hari = 1"); err == nil {
		t.Error("UPDATE surat_sakit harus ditolak")
	}
	if _, err := pool.Exec(ctx, "DELETE FROM surat_sakit"); err == nil {
		t.Error("DELETE surat_sakit harus ditolak")
	}
	if _, err := pool.Exec(ctx, "TRUNCATE surat_sakit"); err == nil {
		t.Error("TRUNCATE surat_sakit harus ditolak")
	}

	// Dua instansi Store (dua proses) menerbitkan bersamaan: tidak ada nomor ganda di database, yang kalah balapan
	// mendapat galat dan nomornya tidak terpakai.
	a, c := NewSuratSakitStore(func() time.Time { return now }), NewSuratSakitStore(func() time.Time { return now })
	for _, st := range []*SuratSakitStore{a, c} {
		if err := st.PakaiPenyimpan(ctx, pg); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			bb := b
			bb.K.ID = fmt.Sprintf("V-b%d", i)
			st := a
			if i%2 == 1 {
				st = c
			}
			_, _, _ = st.Terbitkan(ctx, unitUji, bb, f, dr) // galat unik pada pemenang lain dibolehkan
		}()
	}
	wg.Wait()
	var total, unik int
	if err := pool.QueryRow(ctx, "SELECT count(*), count(DISTINCT (facility_id, tahun, urut)) FROM surat_sakit").Scan(&total, &unik); err != nil {
		t.Fatal(err)
	}
	if total != unik || total < 2 {
		t.Errorf("surat = %d, nomor unik = %d", total, unik)
	}
}
