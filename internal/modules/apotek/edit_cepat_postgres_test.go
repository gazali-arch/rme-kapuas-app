package apotek_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgresEditCepat memverifikasi EditCepat (penguncian optimis, bentrok unik 23505, tolak edit lokasi != ”)
// serta validasi nama berbeda tanpa kode KFA pada Postgres.Terima (skenario multi-instance).
func TestPostgresEditCepat(t *testing.T) {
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
	pg := &apotek.Postgres{Pool: pool}
	ed := time.Now().AddDate(1, 0, 0)
	const unit, kfa = "pkm-mantangai", "92001267"

	// Terima tanpa KFA lalu coba terima ulang batch sama dengan nama berbeda -> ErrBatchNamaBeda.
	bLokal := apotek.Batch{Unit: unit, KFA: "", Nama: "Obat Lokal A", Batch: "ED1", ED: ed, Jumlah: 10}
	id1, err := pg.Terima(ctx, bLokal, "Lainnya", "Apt")
	if err != nil {
		t.Fatalf("Terima tanpa KFA 1: %v", err)
	}
	bBeda := apotek.Batch{Unit: unit, KFA: "", Nama: "Obat Lokal B", Batch: "ED1", ED: ed, Jumlah: 5}
	if _, err := pg.Terima(ctx, bBeda, "Lainnya", "Apt"); !errors.Is(err, apotek.ErrBatchNamaBeda) {
		t.Errorf("Terima tanpa KFA beda nama = %v, want ErrBatchNamaBeda", err)
	}
	// Nama sama (case-insensitive) tetap boleh ditambahkan.
	bSama := apotek.Batch{Unit: unit, KFA: "", Nama: "obat lokal a", Batch: "ED1", ED: ed, Jumlah: 5}
	if idSama, err := pg.Terima(ctx, bSama, "Lainnya", "Apt"); err != nil || idSama != id1 {
		t.Fatalf("Terima tanpa KFA nama sama = %d %v, want %d", idSama, err, id1)
	}

	// Buat batch kedua dengan KFA resmi dan batch sama "ED1" untuk uji bentrok 23505.
	if _, err := pg.Terima(ctx, apotek.Batch{Unit: unit, KFA: kfa, Nama: "Paracetamol", Batch: "ED1", ED: ed, Jumlah: 20}, "GFK Kabupaten", "Apt"); err != nil {
		t.Fatalf("Terima KFA resmi: %v", err)
	}
	if err := pg.EditCepat(ctx, unit, id1, "Paracetamol", kfa, 15, 15, "uji bentrok", "Apt"); !errors.Is(err, apotek.ErrBatchBentrok) {
		t.Errorf("EditCepat bentrok 23505 = %v, want ErrBatchBentrok", err)
	}

	// Jumlah lama basi -> ErrStokBerubah.
	if err := pg.EditCepat(ctx, unit, id1, "Obat Revisi", "", 99, 99, "uji basi", "Apt"); !errors.Is(err, apotek.ErrStokBerubah) {
		t.Errorf("EditCepat jumlah lama basi = %v, want ErrStokBerubah", err)
	}

	// Baris non-apotek (lokasi Pustu) tidak boleh diedit lewat EditCepat.
	idPustu, err := pg.TambahStok(ctx, apotek.Batch{Unit: unit, KFA: "", Nama: "Obat Pustu", Batch: "PST1", ED: ed, Jumlah: 7, Lokasi: apotek.LokasiDesa("62.03.09.2005")})
	if err != nil {
		t.Fatalf("TambahStok Pustu: %v", err)
	}
	if err := pg.EditCepat(ctx, unit, idPustu, "Ubah Pustu", "", 7, 7, "uji lokasi", "Apt"); !errors.Is(err, apotek.ErrStokBerubah) {
		t.Errorf("EditCepat lokasi != '' = %v, want ErrStokBerubah", err)
	}

	// Edit cepat sah mengubah nama dan jumlah + mencatat mutasi KOREKSI.
	if err := pg.EditCepat(ctx, unit, id1, "Obat Lokal Revisi", "", 15, 18, "hitung ulang rak", "Apt"); err != nil {
		t.Fatalf("EditCepat sah: %v", err)
	}
	mutasi, err := pg.MutasiTerbaru(ctx, unit, time.Now().Add(-time.Hour), 10)
	if err != nil {
		t.Fatalf("MutasiTerbaru: %v", err)
	}
	if len(mutasi) == 0 || mutasi[0].Jenis != apotek.JenisKoreksi || mutasi[0].Jumlah != 3 {
		t.Errorf("mutasi terbaru = %+v, want KOREKSI +3", mutasi)
	}
}
