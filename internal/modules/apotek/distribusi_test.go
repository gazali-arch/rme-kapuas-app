package apotek_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Distribusi ke Pustu: stok Apotek berkurang saat dikirim, masuk sub-stok desa saat diterima, lalu nakes Pustu
// menyerahkan resep dari sub-stok desa (FEFO, tanpa telaah apoteker). LPLPO gabungan Puskesmas tidak berubah oleh
// perpindahan; pemakaian di Pustu ikut terhitung.
func TestDistribusiDanPenyerahanPustu(t *testing.T) {
	s := store(t)
	ctx, oleh := context.Background(), audit.Sebagai("apoteker_unit")
	jam := time.Date(2026, 12, 10, 9, 0, 0, 0, loket.WIB)
	s.Now = func() time.Time { return jam }
	const unit, desa, kfa = "pkm-mantangai", "62.03.09.2005", "92004604"
	b, err := s.Terima(ctx, apotek.PenerimaanStok{Unit: unit, KFA: kfa, Nama: "Obat Uji", Batch: "P1", ED: jam.AddDate(1, 0, 0), Jumlah: 100, Sumber: "GFK Kabupaten", OlehNama: "Apt"}, oleh)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Kirim(ctx, unit, desa, map[int64]int{b.ID: 101}, "Apt", oleh); !errors.Is(err, apotek.ErrDistribusiJumlah) {
		t.Errorf("kirim melebihi stok = %v", err)
	}
	if _, err := s.Kirim(ctx, unit, desa, map[int64]int{}, "Apt", oleh); !errors.Is(err, apotek.ErrDistribusiKosong) {
		t.Errorf("kirim kosong = %v", err)
	}
	d, err := s.Kirim(ctx, unit, desa, map[int64]int{b.ID: 40}, "Apt", oleh)
	if err != nil {
		t.Fatal(err)
	}
	jumlah := func(lokasi string) int {
		n := 0
		for _, x := range s.StokLokasi(unit, lokasi) {
			if x.KFA == kfa {
				n += x.Jumlah
			}
		}
		return n
	}
	if jumlah(apotek.LokasiApotek) != 60 || jumlah(apotek.LokasiDesa(desa)) != 0 {
		t.Errorf("setelah kirim: apotek %d, desa %d; want 60 dan 0 (masih dalam perjalanan)", jumlah(apotek.LokasiApotek), jumlah(apotek.LokasiDesa(desa)))
	}
	if err := s.TerimaKiriman(ctx, unit, "62.03.09.2001", d.ID, "Bd. Pustu", oleh); !errors.Is(err, apotek.ErrDistribusiTidak) {
		t.Errorf("diterima desa lain = %v", err)
	}
	if err := s.TerimaKiriman(ctx, unit, desa, d.ID, "Bd. Pustu", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.TerimaKiriman(ctx, unit, desa, d.ID, "Bd. Pustu", oleh); !errors.Is(err, apotek.ErrDistribusiTidak) {
		t.Errorf("diterima dua kali = %v", err)
	}
	if jumlah(apotek.LokasiDesa(desa)) != 40 {
		t.Errorf("sub-stok desa = %d, want 40", jumlah(apotek.LokasiDesa(desa)))
	}
	if r := s.DistribusiUnit(unit, desa); len(r) != 1 || r[0].Status != apotek.StatusDiterima || r[0].DiterimaOleh != "Bd. Pustu" {
		t.Errorf("riwayat distribusi = %+v", r)
	}
	q := apotek.Permintaan{Lokasi: apotek.LokasiDesa(desa), Jejaring: true, Unit: unit, VID: "V-P1", Resep: []rajal.Resep{{Kfa: kfa, Nama: "Obat Uji", Jumlah: 15}},
		Penerima: "Pasien sendiri", Nama: "Bd. Pustu"}
	p, err := s.Serahkan(ctx, q, oleh)
	if err != nil {
		t.Fatal(err)
	}
	if p.Baris[0].Diberi != 15 || p.Lokasi != apotek.LokasiDesa(desa) {
		t.Errorf("penyerahan Pustu = %+v", p)
	}
	if jumlah(apotek.LokasiDesa(desa)) != 25 || jumlah(apotek.LokasiApotek) != 60 {
		t.Errorf("setelah penyerahan Pustu: desa %d (want 25), apotek %d (want 60)", jumlah(apotek.LokasiDesa(desa)), jumlah(apotek.LokasiApotek))
	}
	lap, err := s.LPLPO(ctx, unit, jam)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range lap.Baris {
		if x.KFA == kfa && (x.Terima != 100 || x.Pakai != 15 || x.Koreksi != 0 || x.Sisa != 85) {
			t.Errorf("LPLPO gabungan = %+v; want terima 100, pakai 15, koreksi 0, sisa 85", x)
		}
	}
}
