package apotek_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

func TestStoreTerimaBatasAkumulasiMemori(t *testing.T) {
	_, s, lk, _, kfa := siapkanApotekHTTP(t)
	ctx := context.Background()
	now := s.Now()
	ed := now.AddDate(1, 0, 0)
	const unit = "pkm-mantangai"
	oleh := audit.Pelaku{UserID: "u-apo", FacilityID: unit, Peran: "apoteker_unit"}

	for i := 0; i < 10; i++ {
		if _, err := s.Terima(ctx, apotek.PenerimaanStok{
			Unit: unit, KFA: kfa, Nama: "Paracetamol", Batch: "BATAS1M", ED: ed, Jumlah: 100_000, Sumber: "GFK Kabupaten", OlehNama: "Apt",
		}, oleh); err != nil {
			t.Fatalf("Terima ke-%d gagal: %v", i+1, err)
		}
	}
	mutasiSebelum, err := s.Mutasi(ctx, unit, 100)
	if err != nil {
		t.Fatalf("Mutasi sebelum gagal: %v", err)
	}
	auditSebelum := len(lk.Jejak(unit, 200))

	if _, err := s.Terima(ctx, apotek.PenerimaanStok{
		Unit: unit, KFA: kfa, Nama: "Paracetamol", Batch: "BATAS1M", ED: ed, Jumlah: 1, Sumber: "GFK Kabupaten", OlehNama: "Apt",
	}, oleh); !errors.Is(err, apotek.ErrBatasJumlah) {
		t.Fatalf("Terima ke-11 (melebihi 1.000.000) = %v, want ErrBatasJumlah", err)
	}

	jmlAkhir := 0
	for _, b := range s.Stok(unit) {
		if b.Batch == "BATAS1M" {
			jmlAkhir = b.Jumlah
		}
	}
	if jmlAkhir != 1_000_000 {
		t.Errorf("jumlah batch setelah ditolak = %d, want 1000000", jmlAkhir)
	}
	mutasiSesudah, err := s.Mutasi(ctx, unit, 100)
	if err != nil {
		t.Fatalf("Mutasi sesudah gagal: %v", err)
	}
	if len(mutasiSesudah) != len(mutasiSebelum) {
		t.Errorf("mutasi bertambah saat Terima ditolak: %d -> %d", len(mutasiSebelum), len(mutasiSesudah))
	}
	if got := len(lk.Jejak(unit, 200)); got != auditSebelum {
		t.Errorf("audit bertambah saat Terima ditolak: %d -> %d", auditSebelum, got)
	}
}

func TestPostgresTerimaLokasiDanBatas(t *testing.T) {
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
		bg := context.Background()
		for _, sql := range []string{
			`ALTER TABLE mutasi_stok DISABLE TRIGGER mutasi_stok_tetap`,
			`DELETE FROM mutasi_stok WHERE keterangan IN ('uji lokasi desa', 'uji lokasi desa 2', 'uji batas')`,
			`ALTER TABLE mutasi_stok ENABLE TRIGGER mutasi_stok_tetap`,
			`ALTER TABLE stok_obat DISABLE TRIGGER stok_obat_tanpa_hapus`,
			`DELETE FROM stok_obat WHERE batch IN ('PGDESA1', 'PGLIM1')`,
			`ALTER TABLE stok_obat ENABLE TRIGGER stok_obat_tanpa_hapus`,
		} {
			if _, err := pool.Exec(bg, sql); err != nil {
				t.Errorf("bersihkan data uji (%s): %v", sql, err)
			}
		}
		if err := db.MigrasiTurun(bg, pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})

	pg := &apotek.Postgres{Pool: pool}
	ed := time.Now().UTC().Truncate(24*time.Hour).AddDate(1, 0, 0)
	const (
		unit = "pkm-mantangai"
		desa = "62.03.09.2005"
		kfa  = "92001267"
	)
	lokasiDesa := apotek.LokasiDesa(desa)

	// 1. Terima ke lokasi desa harus menyimpan kolom lokasi = lokasiDesa (bukan "") dan menumpuk saat diulang.
	if _, err := pg.Terima(ctx, apotek.Batch{
		Unit: unit, Lokasi: lokasiDesa, KFA: kfa, Nama: "Paracetamol", Batch: "PGDESA1", ED: ed, Jumlah: 15,
	}, "uji lokasi desa", "Apt"); err != nil {
		t.Fatalf("Terima desa 1: %v", err)
	}
	if _, err := pg.Terima(ctx, apotek.Batch{
		Unit: unit, Lokasi: lokasiDesa, KFA: kfa, Nama: "Paracetamol", Batch: "PGDESA1", ED: ed, Jumlah: 10,
	}, "uji lokasi desa 2", "Apt"); err != nil {
		t.Fatalf("Terima desa 2: %v", err)
	}
	muatan, err := pg.MuatStok(ctx)
	if err != nil {
		t.Fatalf("MuatStok: %v", err)
	}
	ketemuDesa, ketemuKosong := false, false
	for _, b := range muatan {
		if b.Unit != unit || b.Batch != "PGDESA1" {
			continue
		}
		switch b.Lokasi {
		case lokasiDesa:
			ketemuDesa = true
			if b.Jumlah != 25 {
				t.Errorf("jumlah batch PGDESA1 di %s = %d, want 25", lokasiDesa, b.Jumlah)
			}
		case apotek.LokasiApotek:
			ketemuKosong = true
		}
	}
	if !ketemuDesa || ketemuKosong {
		t.Errorf("PGDESA1 ketemuDesa=%v ketemuKosong=%v (want true, false)", ketemuDesa, ketemuKosong)
	}

	// 2. Akumulasi melebihi 1.000.000 ditolak ErrBatasJumlah.
	if _, err := pg.Terima(ctx, apotek.Batch{
		Unit: unit, Lokasi: apotek.LokasiApotek, KFA: kfa, Nama: "Paracetamol", Batch: "PGLIM1", ED: ed, Jumlah: 1_000_000,
	}, "uji batas", "Apt"); err != nil {
		t.Fatalf("Terima batas 1jt: %v", err)
	}
	if _, err := pg.Terima(ctx, apotek.Batch{
		Unit: unit, Lokasi: apotek.LokasiApotek, KFA: kfa, Nama: "Paracetamol", Batch: "PGLIM1", ED: ed, Jumlah: 1,
	}, "uji batas", "Apt"); !errors.Is(err, apotek.ErrBatasJumlah) {
		t.Errorf("Terima > 1jt = %v, want ErrBatasJumlah", err)
	}
}
