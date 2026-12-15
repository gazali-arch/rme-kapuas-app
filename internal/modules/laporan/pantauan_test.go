package laporan

import (
	"context"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// TestKasusW2DanCapaianSPM: jumlah kasus W2 per penyakit dan capaian SPM Usia Produktif satu Puskesmas dihitung dari
// isian per desa; Puskesmas lain tidak ikut; penyakit yang tidak diisi bertanda Ada=false.
func TestKasusW2DanCapaianSPM(t *testing.T) {
	h, lk, _ := siapkanHandler(t)
	var err error
	if h.FormIsian, err = FormIsianBaku(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	if h.Sasaran, err = MuatSasaran(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	h.Isian = NewStoreIsian()
	u, lain := lk.UnitByID("pkm-mantangai"), lk.UnitByID("pkm-palingkau")
	desa := h.DesaWilayah(u)
	if len(desa) < 2 {
		t.Fatal("desa wilayah kerja kurang")
	}
	oleh := audit.Sebagai("kapus")
	simpan := func(kode, f, per, kunciBaris string, kol int, d string, v int) {
		fi, ok := h.cariFormIsian(kode)
		if !ok {
			t.Fatalf("formulir %s tidak ada", kode)
		}
		var b BarisIsian
		for _, x := range fi.Baris {
			if x.Kunci == kunciBaris {
				b = x
			}
		}
		if err := h.Isian.Simpan(context.Background(), u.ID, fi.Kode, per, kunciSel(b, kol, d), Nilai{Baru: &v}, oleh); err != nil {
			t.Fatal(err)
		}
	}
	minggu := time.Date(2027, 3, 7, 0, 0, 0, 0, lk.Now().Location()) // Minggu
	per := KunciMinggu(minggu)
	simpan("formulir-17", "F17", per, "A.1", 0, desa[0], 4) // diare: kasus
	simpan("formulir-17", "F17", per, "A.1", 1, desa[0], 1) // diare: meninggal
	simpan("formulir-17", "F17", per, "A.1", 0, desa[1], 3)

	k := h.KasusW2(u, minggu)
	if len(k) < 20 {
		t.Fatalf("daftar penyakit W2 = %d, want 24 penyakit SKDR", len(k))
	}
	var a, b KasusPenyakit
	for _, x := range k {
		switch x.Kode {
		case "A":
			a = x
		case "B":
			b = x
		}
	}
	if !a.Ada || a.Kasus != 7 || a.Meninggal != 1 || a.Nama != "Diare Akut" {
		t.Errorf("penyakit A = %+v, want 7 kasus 1 meninggal Diare Akut", a)
	}
	if b.Ada || b.Kasus != 0 || b.Nama == "" {
		t.Errorf("penyakit B tanpa isian = %+v", b)
	}
	// Minggu lain dan Puskesmas lain tidak terpengaruh.
	for _, x := range h.KasusW2(u, minggu.AddDate(0, 0, 7)) {
		if x.Ada {
			t.Errorf("minggu berikutnya memuat isian: %+v", x)
		}
	}
	for _, x := range h.KasusW2(lain, minggu) {
		if x.Ada {
			t.Errorf("Puskesmas lain memuat isian: %+v", x)
		}
	}

	// SPM Usia Produktif: capaian laki-laki + perempuan terhadap sasaran KMK 920/2025 (2027).
	bulan := time.Date(2027, 3, 1, 0, 0, 0, 0, lk.Now().Location())
	simpan("klaster/spm-usia-produktif", "SPM-UP", "2027-03", "A.1", 1, desa[0], 40)
	simpan("klaster/spm-usia-produktif", "SPM-UP", "2027-03", "A.1", 2, desa[0], 60)
	c := h.CapaianSPMUsiaProduktif(u, bulan)
	if !c.Ada || c.Sasaran <= 0 || c.Capaian != 100 || c.Persepuluhan != 100*1000/c.Sasaran {
		t.Errorf("SPM = %+v", c)
	}
	if c := h.CapaianSPMUsiaProduktif(lain, bulan); c.Capaian != 0 || c.Persepuluhan != 0 {
		t.Errorf("SPM Puskesmas lain = %+v", c)
	}
	if c := h.CapaianSPMUsiaProduktif(u, time.Date(2026, 3, 1, 0, 0, 0, 0, lk.Now().Location())); c.Ada {
		t.Errorf("sasaran 2026 tidak tersedia, Ada = true: %+v", c)
	}
}
