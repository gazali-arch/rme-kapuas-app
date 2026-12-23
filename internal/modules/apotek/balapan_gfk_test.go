package apotek_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// TestBalapanKirimSBBK memastikan beberapa pengiriman SBBK serentak dari batch yang sama
// tidak membuat stok GFK minus, menjaga konservasi stok, dan menghasilkan nomor SBBK unik.
func TestBalapanKirimSBBK(t *testing.T) {
	s := store(t)
	ctx, oleh := context.Background(), audit.Sebagai("gfk")
	jam := time.Date(2026, 12, 23, 9, 0, 0, 0, loket.WIB)
	s.Now = func() time.Time { return jam }
	const kfa, tujuan = "92004604", "pkm-mantangai"
	if _, err := s.Terima(ctx, apotek.PenerimaanStok{Unit: apotek.UnitGFK, KFA: kfa, Nama: "Obat Balapan", Batch: "R1", ED: jam.AddDate(1, 0, 0), Jumlah: 100, Sumber: "Pengadaan BLUD", OlehNama: "G"}, oleh); err != nil {
		t.Fatal(err)
	}
	awalGFK, awalPkm := jumlahObat(s, apotek.UnitGFK, kfa), jumlahObat(s, tujuan, kfa)
	qty := (awalGFK * 4) / 10
	if qty < 1 {
		t.Fatalf("stok awal GFK terlalu kecil: %d", awalGFK)
	}

	const n = 6
	type hasil struct {
		nomor string
		err   error
	}
	res := make([]hasil, n)
	var wg sync.WaitGroup
	mulai := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-mulai
			sb, err := s.KirimSBBK(ctx, apotek.PermintaanSBBK{Asal: apotek.UnitGFK, Tujuan: tujuan, Jumlah: map[string]int{kfa: qty}, OlehNama: "G"}, oleh)
			if err != nil {
				res[idx] = hasil{err: fmt.Errorf("kirim SBBK: %w", err)}
				return
			}
			res[idx] = hasil{nomor: sb.Nomor}
		}(i)
	}
	close(mulai)
	wg.Wait()

	berhasil := 0
	nomorUnik := map[string]bool{}
	for _, r := range res {
		switch {
		case r.err == nil:
			berhasil++
			if nomorUnik[r.nomor] {
				t.Errorf("nomor SBBK ganda: %s", r.nomor)
			}
			nomorUnik[r.nomor] = true
		case errors.Is(r.err, apotek.ErrSBBKStok):
		default:
			t.Errorf("galat tak terduga: %v", r.err)
		}
	}
	akhirGFK, akhirPkm := jumlahObat(s, apotek.UnitGFK, kfa), jumlahObat(s, tujuan, kfa)
	if berhasil != 2 || akhirGFK != awalGFK-2*qty || akhirPkm != awalPkm+2*qty || akhirGFK < 0 {
		t.Errorf("balapan SBBK: berhasil=%d GFK=%d (want %d) PKM=%d (want %d)", berhasil, akhirGFK, awalGFK-2*qty, akhirPkm, awalPkm+2*qty)
	}
}

// TestBalapanDistribusiIDUnikDanTerimaGanda memastikan dua pengiriman pada jam yang dibekukan tetap menghasilkan
// ID distribusi unik, stok Apotek tidak negatif, dan penerimaan ganda oleh Pustu ditolak.
func TestBalapanDistribusiIDUnikDanTerimaGanda(t *testing.T) {
	s := store(t)
	ctx, oleh := context.Background(), audit.Sebagai("apoteker_unit")
	jam := time.Date(2026, 12, 23, 9, 0, 0, 0, loket.WIB)
	s.Now = func() time.Time { return jam }
	const unit, desa, kfa = "pkm-mantangai", "62.03.09.2005", "92004604"
	b, err := s.Terima(ctx, apotek.PenerimaanStok{Unit: unit, KFA: kfa, Nama: "Obat Pustu", Batch: "PD1", ED: jam.AddDate(1, 0, 0), Jumlah: 10, Sumber: "GFK Kabupaten", OlehNama: "Apt"}, oleh)
	if err != nil {
		t.Fatal(err)
	}

	const n = 5
	type hasilKirim struct {
		d   apotek.Distribusi
		err error
	}
	res := make([]hasilKirim, n)
	var wg sync.WaitGroup
	mulai := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-mulai
			d, err := s.Kirim(ctx, unit, desa, map[int64]int{b.ID: 4}, "Apt", oleh)
			if err != nil {
				res[idx] = hasilKirim{err: fmt.Errorf("kirim distribusi: %w", err)}
				return
			}
			res[idx] = hasilKirim{d: d}
		}(i)
	}
	close(mulai)
	wg.Wait()

	var sukses []apotek.Distribusi
	idUnik := map[string]bool{}
	for _, r := range res {
		switch {
		case r.err == nil:
			if idUnik[r.d.ID] {
				t.Errorf("ID distribusi ganda pada mikrodetik sama: %s", r.d.ID)
			}
			idUnik[r.d.ID] = true
			sukses = append(sukses, r.d)
		case errors.Is(r.err, apotek.ErrDistribusiJumlah):
		default:
			t.Errorf("galat distribusi tak terduga: %v", r.err)
		}
	}
	if len(sukses) != 2 {
		t.Fatalf("jumlah distribusi berhasil = %d, want 2", len(sukses))
	}
	sisaApotek := 0
	for _, x := range s.StokLokasi(unit, apotek.LokasiApotek) {
		if x.ID == b.ID {
			sisaApotek = x.Jumlah
		}
	}
	if sisaApotek != 2 {
		t.Errorf("sisa stok Apotek = %d, want 2", sisaApotek)
	}

	// Uji terima ganda serentak pada satu kiriman: tepat satu yang boleh berhasil.
	var wg2 sync.WaitGroup
	mulai2 := make(chan struct{})
	terimaErr := make([]error, 4)
	for i := range 4 {
		wg2.Add(1)
		go func(idx int) {
			defer wg2.Done()
			<-mulai2
			if err := s.TerimaKiriman(ctx, unit, desa, sukses[0].ID, "Bd. Pustu", oleh); err != nil {
				terimaErr[idx] = fmt.Errorf("terima kiriman: %w", err)
			}
		}(i)
	}
	close(mulai2)
	wg2.Wait()
	terimaOK := 0
	for _, err := range terimaErr {
		switch {
		case err == nil:
			terimaOK++
		case errors.Is(err, apotek.ErrDistribusiTidak):
		default:
			t.Errorf("galat terima tak terduga: %v", err)
		}
	}
	if terimaOK != 1 {
		t.Errorf("terima kiriman ganda berhasil %d kali, want 1", terimaOK)
	}
}

// TestSBBKDeepCopyItem memastikan mutasi slice Item hasil KirimSBBK, SBBKByNomor, dan SBBKTerbaru
// tidak mengubah data SBBK internal di dalam Store.
func TestSBBKDeepCopyItem(t *testing.T) {
	s := store(t)
	ctx, oleh := context.Background(), audit.Sebagai("gfk")
	const kfa, tujuan = "92004604", "pkm-mantangai"
	ed := s.Now().AddDate(1, 0, 0)
	if _, err := s.Terima(ctx, apotek.PenerimaanStok{Unit: apotek.UnitGFK, KFA: kfa, Nama: "Obat Uji", Batch: "DC1", ED: ed, Jumlah: 20, Sumber: "Pengadaan BLUD", OlehNama: "G"}, oleh); err != nil {
		t.Fatal(err)
	}
	sb, err := s.KirimSBBK(ctx, apotek.PermintaanSBBK{Asal: apotek.UnitGFK, Tujuan: tujuan, Jumlah: map[string]int{kfa: 5}, OlehNama: "G"}, oleh)
	if err != nil {
		t.Fatal(err)
	}
	asli := sb.Item[0].Jumlah
	sb.Item[0].Jumlah = 99999

	b1, ok := s.SBBKByNomor(sb.Nomor)
	if !ok || b1.Item[0].Jumlah != asli {
		t.Fatalf("mutasi hasil KirimSBBK mengubah state internal: %+v", b1)
	}
	b1.Item[0].Jumlah = 88888

	b2 := s.SBBKTerbaru("", 1)
	if len(b2) != 1 || b2[0].Item[0].Jumlah != asli {
		t.Fatalf("mutasi hasil SBBKByNomor mengubah state internal: %+v", b2)
	}
	b2[0].Item[0].Jumlah = 77777

	b3, _ := s.SBBKByNomor(sb.Nomor)
	if b3.Item[0].Jumlah != asli {
		t.Fatalf("mutasi hasil SBBKTerbaru mengubah state internal: %+v", b3)
	}
}
