package apotek_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgresSBBK: SBBK di database memotong stok GFK dan menambah stok Puskesmas dalam satu transaksi, nomor berurut
// tanpa ganda walau dibuat bersamaan, kegagalan tidak meninggalkan perubahan setengah jadi, dan surat tidak dapat
// diubah atau dihapus.
func TestPostgresSBBK(t *testing.T) {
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
	now := time.Now()
	ed := now.AddDate(1, 0, 0)
	const kfa, tujuan = "92001267", "pkm-mantangai"
	idGFK, err := pg.TambahStok(ctx, apotek.Batch{Unit: apotek.UnitGFK, KFA: kfa, Nama: "Paracetamol", Batch: "S1", ED: ed, Jumlah: 100})
	if err != nil {
		t.Fatalf("stok GFK: %v", err)
	}
	surat := func(n int, tj string, e time.Time) apotek.SBBK {
		return apotek.SBBK{Asal: apotek.UnitGFK, Tujuan: tj, Waktu: now, Oleh: "Petugas GFK",
			Item: []apotek.ItemSBBK{{KFA: kfa, Nama: "Paracetamol", Batch: "S1", ED: e, Jumlah: n, SumberID: idGFK}}}
	}
	stok := func(unit string) int {
		semua, err := pg.MuatStok(ctx)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, b := range semua {
			if b.Unit == unit && b.KFA == kfa && b.Lokasi == apotek.LokasiApotek {
				n += b.Jumlah
			}
		}
		return n
	}
	tahun := now.In(loket.WIB).Year()
	n1, ids, err := pg.KirimSBBK(ctx, surat(30, tujuan, ed))
	if err != nil || n1 != fmt.Sprintf("SBBK/GFK/%d/0001", tahun) || len(ids) != 1 || ids[0] == 0 {
		t.Fatalf("SBBK pertama = %q %v %v", n1, ids, err)
	}
	n2, _, err := pg.KirimSBBK(ctx, surat(20, tujuan, ed))
	if err != nil || n2 != fmt.Sprintf("SBBK/GFK/%d/0002", tahun) {
		t.Fatalf("SBBK kedua = %q %v", n2, err)
	}
	if stok(apotek.UnitGFK) != 50 || stok(tujuan) != 50 {
		t.Errorf("stok GFK %d dan Puskesmas %d, want 50 dan 50", stok(apotek.UnitGFK), stok(tujuan))
	}

	// Stok tidak cukup: ditolak utuh. ED berbeda dengan batch tujuan: ditolak utuh.
	if _, _, err := pg.KirimSBBK(ctx, surat(51, tujuan, ed)); !errors.Is(err, apotek.ErrStokBerubah) {
		t.Errorf("melebihi stok = %v, want ErrStokBerubah", err)
	}
	if _, _, err := pg.KirimSBBK(ctx, surat(1, tujuan, ed.AddDate(0, 3, 0))); !errors.Is(err, apotek.ErrEDBeda) {
		t.Errorf("ED beda = %v, want ErrEDBeda", err)
	}
	if stok(apotek.UnitGFK) != 50 || stok(tujuan) != 50 {
		t.Errorf("penolakan mengubah stok: GFK %d, Puskesmas %d", stok(apotek.UnitGFK), stok(tujuan))
	}

	daftar, err := pg.MuatSBBK(ctx, now.Add(-time.Hour))
	if err != nil || len(daftar) != 2 || daftar[0].Nomor != n1 || daftar[1].Nomor != n2 || daftar[0].Item[0].Jumlah != 30 || daftar[0].Item[0].Batch != "S1" {
		t.Errorf("MuatSBBK = %+v %v", daftar, err)
	}
	if _, err := pool.Exec(ctx, "UPDATE sbbk SET oleh = 'x'"); err == nil {
		t.Error("SBBK tidak boleh diubah")
	}
	if _, err := pool.Exec(ctx, "DELETE FROM sbbk"); err == nil {
		t.Error("SBBK tidak boleh dihapus")
	}

	// Bersamaan: 8 SBBK masing-masing 10 dari sisa stok 50. Paling banyak 5 berhasil, nomor tidak ganda, stok tidak negatif.
	var wg sync.WaitGroup
	var mu sync.Mutex
	nomor := map[string]bool{}
	ok := 0
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			no, _, err := pg.KirimSBBK(context.Background(), surat(10, tujuan, ed))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
				if nomor[no] {
					t.Errorf("nomor ganda %s", no)
				}
				nomor[no] = true
			case errors.Is(err, apotek.ErrStokBerubah):
			default:
				t.Errorf("galat tak terduga: %v", err)
			}
		}()
	}
	wg.Wait()
	if ok != 5 || stok(apotek.UnitGFK) != 0 || stok(tujuan) != 100 {
		t.Errorf("bersamaan: %d berhasil, GFK %d, Puskesmas %d; want 5, 0, 100", ok, stok(apotek.UnitGFK), stok(tujuan))
	}
}
