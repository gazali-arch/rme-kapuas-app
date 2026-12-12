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
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgresPotongStokBersamaan: banyak penyerahan bersamaan pada batch yang sama di database tidak pernah
// memotong melebihi stok; transaksi yang kalah dibatalkan utuh (tanpa mutasi atau catatan penyerahan setengah jadi).
func TestPostgresPotongStokBersamaan(t *testing.T) {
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
	id, err := pg.TambahStok(ctx, apotek.Batch{Unit: "pkm-mantangai", KFA: "92001267", Nama: "Paracetamol", Batch: "UJI1", ED: time.Now().AddDate(1, 0, 0), Jumlah: 20})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, berubah := 0, 0
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := apotek.Penyerahan{VID: fmt.Sprintf("V-UJI-%d", i), Unit: "pkm-mantangai", Waktu: time.Now(), OlehNama: "Apt. Uji",
				Baris: []apotek.BarisSerah{{KFA: "92001267", Diminta: 6, Diberi: 6, Alokasi: []apotek.Alokasi{{BatchID: id, Jumlah: 6}}}}}
			err := pg.Serahkan(context.Background(), p, time.Now())
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, apotek.ErrStokBerubah):
				berubah++
			default:
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if ok != 3 || berubah != 5 {
		t.Errorf("berhasil %d, ditolak %d; want 3 dan 5 (stok 20, tiap penyerahan 6)", ok, berubah)
	}
	stok, err := pg.MuatStok(ctx)
	if err != nil || len(stok) != 1 || stok[0].Jumlah != 2 {
		t.Fatalf("sisa stok = %+v %v, want 2", stok, err)
	}
	var mutasi, serah int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM mutasi_stok), (SELECT count(*) FROM penyerahan_obat)`).Scan(&mutasi, &serah); err != nil || mutasi != 3 || serah != 3 {
		t.Errorf("mutasi %d, penyerahan %d (%v); want 3 dan 3", mutasi, serah, err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM mutasi_stok`); err == nil {
		t.Error("mutasi stok tidak boleh dihapus")
	}
}
