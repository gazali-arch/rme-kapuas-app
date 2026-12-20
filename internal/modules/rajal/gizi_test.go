package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func TestKatalogGizi(t *testing.T) {
	c := katalog(t)
	if len(c.Gizi) != 9 {
		t.Fatalf("bagian asuhan gizi = %d, want 9", len(c.Gizi))
	}
	if n := len(c.KodePilihanGizi()); n != 78 {
		t.Errorf("isian asuhan gizi = %d, want 78", n)
	}
	for _, k := range c.KodePilihanGizi() {
		if !strings.HasPrefix(k, "gz_") {
			t.Errorf("isian %q tanpa awalan gz_", k)
		}
	}
	if rajal.GiziTerisi(map[string]string{"tb_x": "1", "gz_sk1_hasil": " "}) || !rajal.GiziTerisi(map[string]string{"gz_sk1_hasil": "Berisiko malnutrisi"}) {
		t.Error("GiziTerisi salah menilai")
	}
}

func TestPeringatanGizi(t *testing.T) {
	c := katalog(t)
	kode := func(f map[string]string) string {
		var s []string
		for _, w := range c.PeringatanGizi(rajal.Encounter{Fields: f}) {
			s = append(s, w.Kode)
		}
		return strings.Join(s, ",")
	}
	if got := kode(map[string]string{}); got != "" {
		t.Errorf("kosong = %q", got)
	}
	if got := kode(map[string]string{"gz_sk1_hasil": "Berisiko malnutrisi", "gz_iv_energi": "1.850,5", "gz_an_lk": "47,5", "gz_iv_protein": "55"}); got != "gizi-iv_energi" {
		t.Errorf("angka salah tulis = %q", got)
	}
	if got := kode(map[string]string{"gz_sk1_hasil": "mungkin"}); got != "gizi-sk1_hasil" {
		t.Errorf("pilihan tidak dikenal = %q", got)
	}
}

func TestPadananSatusehatGizi(t *testing.T) {
	c := katalog(t)
	cek := []struct {
		param, jk string
		nilai     int
		kode      string
		ok        bool
	}{
		{"skrining_anak_bumil", "", 0, "OV000298", true}, {"skrining_anak_bumil", "", 1, "OV000299", true},
		{"skrining_anak_bumil", "", 3, "OV000299", true}, {"skrining_anak_bumil", "", 4, "OV000300", true},
		{"skrining_dewasa", "", 1, "OV000298", true}, {"skrining_dewasa", "", 2, "OV000299", true},
		{"skrining_dewasa", "", 3, "OV000299", true}, {"skrining_dewasa", "", 4, "OV000300", true},
		{"lila_balita_6_59_bulan", "", 114, "OI000001", true}, {"lila_balita_6_59_bulan", "", 115, "248325000", true},
		{"lila_balita_6_59_bulan", "", 124, "248325000", true}, {"lila_balita_6_59_bulan", "", 125, "N", true},
		{"lila_ibu_hamil", "", 229, "OI000018", true}, {"lila_ibu_hamil", "", 230, "OI000035", true},
		{"lila_ibu_hamil", "", 234, "OI000035", true}, {"lila_ibu_hamil", "", 235, "N", true},
		{"imt_dewasa", "", 169, "717933005", true}, {"imt_dewasa", "", 271, "414915002", true},
		{"lingkar_pinggang", "P", 799, "N", true}, {"lingkar_pinggang", "P", 800, "248311001", true},
		{"bb_per_umur_0_5_tahun", "", -301, "OI000007", true}, {"bb_per_umur_0_5_tahun", "", -300, "248342006", true},
		{"bb_per_umur_0_5_tahun", "", -201, "248342006", true}, {"bb_per_umur_0_5_tahun", "", -200, "43664005", true},
		{"bb_per_umur_0_5_tahun", "", 100, "43664005", true}, {"bb_per_umur_0_5_tahun", "", 101, "OI000010", true},
		{"imt_sebelum_hamil", "", 184, "248342006", true}, {"imt_sebelum_hamil", "", 185, "43664005", true},
		{"imt_sebelum_hamil", "", 249, "43664005", true}, {"imt_sebelum_hamil", "", 250, "238131007", true},
		{"imt_sebelum_hamil", "", 299, "238131007", true}, {"imt_sebelum_hamil", "", 300, "414915002", true},
		{"parameter_tak_ada", "", 1, "", false},
	}
	for _, x := range cek {
		got, ok := c.InterpretasiGiziSatusehat(x.param, x.jk, x.nilai)
		if ok != x.ok || got.Kode != x.kode {
			t.Errorf("%s/%s %d = %q (ok=%v), want %q (ok=%v)", x.param, x.jk, x.nilai, got.Kode, ok, x.kode, x.ok)
		}
	}
	// Kategori kenaikan berat badan hamil di aplikasi harus punya kode, dan rentang IMT-nya sama dengan Tabel 14.
	for _, k := range c.KenaikanBB {
		if _, ok := c.KodeKenaikanBBHamil(k.Kategori); !ok {
			t.Errorf("kategori %s belum punya kode SATUSEHAT", k.Kategori)
			continue
		}
		awal, ok1 := c.InterpretasiGiziSatusehat("imt_sebelum_hamil", "", k.IMTMin)
		akhir, ok2 := c.InterpretasiGiziSatusehat("imt_sebelum_hamil", "", k.IMTMax)
		if !ok1 || !ok2 || awal.Kode != akhir.Kode {
			t.Errorf("rentang IMT %s (%d-%d) tidak sama dengan satu kategori Tabel 14", k.Kategori, k.IMTMin, k.IMTMax)
		}
	}
	if got, _ := c.KodeKenaikanBBHamil("Kurus"); got.Kode != "OV000011" {
		t.Errorf("kenaikan BB hamil kurus = %+v, want OV000011", got)
	}
	diag := c.KodePilihanGizi("masalah_gizi")
	if len(diag) != 37 {
		t.Errorf("diagnosis gizi = %d, want 37", len(diag))
	}
	for _, d := range diag {
		if d.KodeIDNT == "" {
			t.Errorf("diagnosis %s tanpa kode IDNT", d.Kode)
		}
	}
	for kel, n := range map[string]int{"pitting_edema": 4, "asupan_saat_sakit": 4, "formula_gizi_buruk": 4, "kesadaran": 6, "jenis_mpasi": 8} {
		if got := len(c.KodePilihanGizi(kel)); got != n {
			t.Errorf("kelompok %s = %d kode, want %d", kel, got, n)
		}
	}
}
