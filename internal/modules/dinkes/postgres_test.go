package dinkes

import (
	"context"
	"os"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgresKesehatanSistem: catatan uji restore tersimpan terbaru lebih dulu dan tidak dapat diubah atau dihapus;
// pembaca query lambat tidak pernah galat walau pg_stat_statements tidak diaktifkan.
func TestPostgresKesehatanSistem(t *testing.T) {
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
	pg := &SistemPostgres{Pool: pool}
	d := func(s string) time.Time { x, _ := time.Parse("2006-01-02", s); return x }
	for _, u := range []UjiRestore{
		{DiujiPada: d("2027-01-10"), Hasil: HasilRestoreBerhasil, Catatan: "uji Januari", Oleh: "Petugas A"},
		{DiujiPada: d("2027-02-10"), Hasil: HasilRestoreGagal, Catatan: "uji Februari", Oleh: "Petugas B"},
	} {
		if err := pg.CatatUjiRestore(ctx, u); err != nil {
			t.Fatalf("CatatUjiRestore: %v", err)
		}
	}
	daftar, err := pg.UjiRestoreTerbaru(ctx, 5)
	if err != nil || len(daftar) != 2 || daftar[0].Catatan != "uji Februari" || daftar[0].Hasil != HasilRestoreGagal || daftar[1].Oleh != "Petugas A" {
		t.Fatalf("UjiRestoreTerbaru = %+v %v", daftar, err)
	}
	if err := pg.CatatUjiRestore(ctx, UjiRestore{DiujiPada: d("2027-03-01"), Hasil: "MUNGKIN", Catatan: "x", Oleh: "y"}); err == nil {
		t.Error("hasil di luar BERHASIL/GAGAL harus ditolak database")
	}
	if _, err := pool.Exec(ctx, "UPDATE uji_restore_backup SET hasil = 'BERHASIL'"); err == nil {
		t.Error("catatan uji restore tidak boleh diubah")
	}
	if _, err := pool.Exec(ctx, "DELETE FROM uji_restore_backup"); err == nil {
		t.Error("catatan uji restore tidak boleh dihapus")
	}
	if _, err := pg.QueryLambat(ctx, 10); err != nil {
		t.Errorf("QueryLambat tidak boleh galat tanpa pg_stat_statements: %v", err)
	}
}
