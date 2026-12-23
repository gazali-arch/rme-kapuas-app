package apotek_test

import (
	"context"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// TestRadarLengkapPustuDanStokMenipis memastikan radar mencakup sub-stok Pustu (terisolasi per Puskesmas)
// dan menghitung obat stok menipis berdasarkan pemakaian 3 bulan terakhir.
func TestRadarLengkapPustuDanStokMenipis(t *testing.T) {
	s := store(t)
	ctx, oleh := context.Background(), audit.Sebagai("apoteker_unit")
	jam := time.Date(2026, 12, 23, 9, 0, 0, 0, loket.WIB)
	s.Now = func() time.Time { return jam }
	const uA, uB, desaA, kfa = "pkm-mantangai", "pkm-palingkau", "62.03.09.2005", "92004604"

	sebelum, err := s.RadarED([]string{uA, uB}, jam)
	if err != nil {
		t.Fatalf("RadarED awal: %v", err)
	}
	cari := func(list []apotek.RadarUnit, id string) apotek.RadarUnit {
		for _, x := range list {
			if x.Unit == id {
				return x
			}
		}
		t.Fatalf("unit %s tidak ditemukan", id)
		return apotek.RadarUnit{}
	}
	awalA, awalB := cari(sebelum, uA), cari(sebelum, uB)

	// Tambah stok hampir ED di Apotek A, kirim ke Pustu desa A, dan terima oleh Pustu.
	b, err := s.Terima(ctx, apotek.PenerimaanStok{Unit: uA, KFA: kfa, Nama: "Obat Radar", Batch: "PR1", ED: jam.AddDate(0, 0, 10), Jumlah: 10, Sumber: "GFK Kabupaten", OlehNama: "Apt"}, oleh)
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.Kirim(ctx, uA, desaA, map[int64]int{b.ID: 6}, "Apt", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.TerimaKiriman(ctx, uA, desaA, d.ID, "Bd. Pustu", oleh); err != nil {
		t.Fatal(err)
	}

	// Buat pemakaian resep tinggi pada obat baru tanpa stok contoh di uA (stok sisa 0 < ambang pengaman -> stok menipis naik).
	const kfaTipis = "99990001"
	if _, err := s.Terima(ctx, apotek.PenerimaanStok{Unit: uA, KFA: kfaTipis, Nama: "Obat Tipis", Batch: "TP1", ED: jam.AddDate(1, 0, 0), Jumlah: 500, Sumber: "GFK Kabupaten", OlehNama: "Apt"}, oleh); err != nil {
		t.Fatal(err)
	}
	// Serahkan seluruh stok untuk memicu stok menipis (pemakaian 500, sisa 0).
	if _, err := s.Serahkan(ctx, apotek.Permintaan{
		Unit: uA, VID: "V-RADAR-1", VisitedAt: jam,
		Resep:  []rajal.Resep{{Kfa: kfaTipis, Nama: "Obat Tipis", Jumlah: 500}},
		Telaah: []string{"administratif", "farmasetik", "klinis"}, Penerima: "Penerima Uji", Nama: "Apt",
	}, oleh); err != nil {
		t.Fatal(err)
	}

	sesudah, err := s.RadarED([]string{uA, uB}, jam)
	if err != nil {
		t.Fatalf("RadarED sesudah: %v", err)
	}
	gotA, gotB := cari(sesudah, uA), cari(sesudah, uB)
	if gotA.PustuKritis != awalA.PustuKritis+1 {
		t.Errorf("PustuKritis uA = %d, want %d", gotA.PustuKritis, awalA.PustuKritis+1)
	}
	if gotA.StokMenipis < awalA.StokMenipis+1 {
		t.Errorf("StokMenipis uA = %d, want >= %d", gotA.StokMenipis, awalA.StokMenipis+1)
	}
	if gotB.PustuKritis != awalB.PustuKritis || gotB.StokMenipis != awalB.StokMenipis {
		t.Errorf("radar uB terpengaruh: %+v vs awal %+v", gotB, awalB)
	}
}
