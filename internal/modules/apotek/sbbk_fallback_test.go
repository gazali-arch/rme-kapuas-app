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

type penyimpanFallbackSBBK struct {
	apotek.Penyimpan
	data    map[string]apotek.SBBK
	err     error
	panggil int
}

func (p *penyimpanFallbackSBBK) AdaStok(context.Context) (bool, error) { return true, nil }
func (p *penyimpanFallbackSBBK) MuatStok(context.Context) ([]apotek.Batch, error) {
	return nil, nil
}
func (p *penyimpanFallbackSBBK) MuatPenyerahan(context.Context, time.Time) ([]apotek.Penyerahan, error) {
	return nil, nil
}
func (p *penyimpanFallbackSBBK) MuatDistribusi(context.Context, time.Time) ([]apotek.Distribusi, error) {
	return nil, nil
}
func (p *penyimpanFallbackSBBK) MuatSBBK(context.Context, time.Time) ([]apotek.SBBK, error) {
	// Sengaja kosong untuk mensimulasikan SBBK >90 hari setelah server restart.
	return nil, nil
}
func (p *penyimpanFallbackSBBK) MuatSBBKKoreksi(context.Context, time.Time) ([]apotek.SBBKKoreksi, error) {
	return nil, nil
}
func (p *penyimpanFallbackSBBK) MuatPengajuanLPLPO(context.Context, time.Time) ([]apotek.PengajuanLPLPO, error) {
	return nil, nil
}
func (p *penyimpanFallbackSBBK) SBBKByNomor(_ context.Context, nomor string) (apotek.SBBK, bool, error) {
	p.panggil++
	if p.err != nil {
		return apotek.SBBK{}, false, p.err
	}
	x, ok := p.data[nomor]
	return x, ok, nil
}

// TestSBBKByNomorFallbackMemoriKeDB memastikan SBBK di luar jendela 90 hari memori tetap ditemukan lewat fallback DB
// dengan salinan slice Item yang aman, dan galat/tidak ketemu ditangani tanpa panic.
func TestSBBKByNomorFallbackMemoriKeDB(t *testing.T) {
	s := store(t)
	lama := apotek.SBBK{
		Nomor:  "SBBK/GFK/2025/0042",
		Asal:   apotek.UnitGFK,
		Tujuan: "pkm-mantangai",
		Oleh:   "Petugas Lama",
		Waktu:  s.Now().AddDate(-1, 0, 0),
		Item:   []apotek.ItemSBBK{{KFA: "92001267", Nama: "Paracetamol", Batch: "LAMA1", Jumlah: 25}},
	}
	p := &penyimpanFallbackSBBK{data: map[string]apotek.SBBK{lama.Nomor: lama}}
	if err := s.PakaiPenyimpan(context.Background(), p, false); err != nil {
		t.Fatalf("PakaiPenyimpan: %v", err)
	}
	got, ok := s.SBBKByNomor(lama.Nomor)
	if !ok || got.Nomor != lama.Nomor || got.Item[0].Jumlah != 25 || p.panggil != 1 {
		t.Fatalf("fallback = %+v ok=%v panggil=%d", got, ok, p.panggil)
	}
	// Mutasi hasil fallback tidak mengubah data sumber di penyimpan.
	got.Item[0].Jumlah = 999
	got2, ok2 := s.SBBKByNomor(lama.Nomor)
	if !ok2 || got2.Item[0].Jumlah != 25 {
		t.Fatalf("mutasi fallback mengubah sumber: %+v", got2)
	}
	if _, ok := s.SBBKByNomor(""); ok {
		t.Error("nomor kosong tidak boleh memanggil/mengembalikan SBBK")
	}
	if _, ok := s.SBBKByNomor("SBBK/GFK/1999/9999"); ok {
		t.Error("nomor asing tidak boleh ditemukan")
	}
	p.err = errors.New("db terputus")
	if _, ok := s.SBBKByNomor(lama.Nomor); ok {
		t.Error("galat DB harus mengembalikan ok=false tanpa panic")
	}
}

// TestPostgresSBBKByNomorFallback menguji kueri SBBKByNomor langsung ke PostgreSQL (dijalankan di CI).
func TestPostgresSBBKByNomorFallback(t *testing.T) {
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
	now := time.Now().AddDate(-1, 0, 0)
	ed := time.Now().AddDate(1, 0, 0)
	const kfa, tujuan = "92001267", "pkm-mantangai"
	idGFK, err := pg.TambahStok(ctx, apotek.Batch{Unit: apotek.UnitGFK, KFA: kfa, Nama: "Paracetamol", Batch: "FB1", ED: ed, Jumlah: 20})
	if err != nil {
		t.Fatal(err)
	}
	nomor, _, err := pg.KirimSBBK(ctx, apotek.SBBK{
		Asal: apotek.UnitGFK, Tujuan: tujuan, Waktu: now, Oleh: "Petugas GFK",
		Item: []apotek.ItemSBBK{{KFA: kfa, Nama: "Paracetamol", Batch: "FB1", ED: ed, Jumlah: 5, SumberID: idGFK}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := pg.SBBKByNomor(ctx, nomor)
	if err != nil || !ok || got.Nomor != nomor || got.Item[0].Jumlah != 5 {
		t.Fatalf("Postgres.SBBKByNomor = %+v ok=%v err=%v", got, ok, err)
	}
	if _, ok, err := pg.SBBKByNomor(ctx, "SBBK/GFK/1999/9999"); err != nil || ok {
		t.Errorf("nomor asing = ok=%v err=%v, want false nil", ok, err)
	}
}
