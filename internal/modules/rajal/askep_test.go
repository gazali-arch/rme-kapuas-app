package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func TestKatalogAskep(t *testing.T) {
	c := katalog(t)
	if len(c.Askep) != 6 {
		t.Fatalf("diagnosis contoh = %d, want 6", len(c.Askep))
	}
	for _, d := range c.Askep {
		if len(d.Tanda) == 0 || len(d.Luaran) == 0 || len(d.Intervensi) == 0 {
			t.Errorf("%s: tanda, luaran, atau intervensi kosong", d.Kode)
		}
		if d.KodeResmi != "" || !strings.Contains(d.Sumber, "bukan SDKI") {
			t.Errorf("%s: berkas contoh tidak boleh mengaku kode resmi: %+v", d.Kode, d.Sumber)
		}
	}
	tunggal, ganda := c.KodeAskep()
	if len(tunggal) != 1+6*7 || len(ganda) != 12 {
		t.Errorf("isian = %d tunggal, %d ganda", len(tunggal), len(ganda))
	}
	if !rajal.PilihAskep([]string{"L1", "I2"}, "I2") || rajal.PilihAskep(nil, "L1") {
		t.Error("PilihAskep salah")
	}
}

func TestPeringatanAskep(t *testing.T) {
	c := katalog(t)
	kode := func(e rajal.Encounter) string {
		var s []string
		for _, w := range c.PeringatanAskep(e) {
			s = append(s, w.Kode)
		}
		return strings.Join(s, ",")
	}
	e := rajal.Encounter{Fields: map[string]string{"ak_pengkajian": "x"}, Multi: map[string][]string{}}
	if got := kode(e); got != "" {
		t.Errorf("tanpa diagnosis dipilih = %q", got)
	}
	if rajal.AskepTerisi(rajal.Encounter{Fields: map[string]string{}}) || !rajal.AskepTerisi(e) {
		t.Error("AskepTerisi salah")
	}
	e.Fields["ak_NYERI_pilih"] = "ya"
	if got := kode(e); got != "askep-luaran-NYERI,askep-implementasi-NYERI,askep-evaluasi-NYERI" {
		t.Errorf("diagnosis kosong = %q", got)
	}
	e.Multi["ak_NYERI_luaran"] = []string{"L1"}
	if got := kode(e); !strings.HasPrefix(got, "askep-intervensi-NYERI") {
		t.Errorf("luaran ada, intervensi kosong = %q", got)
	}
	e.Multi["ak_NYERI_intervensi"] = []string{"I1", "I9"}
	e.Fields["ak_NYERI_implementasi"], e.Fields["ak_NYERI_evaluasi"] = "teknik napas dalam diajarkan", "Teratasi sebagian"
	if got := kode(e); got != "askep-intervensi-tidak-dikenal-NYERI" {
		t.Errorf("butir di luar katalog = %q", got)
	}
	e.Multi["ak_NYERI_intervensi"] = []string{"I1"}
	if got := kode(e); got != "" {
		t.Errorf("lengkap = %q", got)
	}
	e.Fields["ak_NYERI_evaluasi"] = "mungkin"
	if got := kode(e); got != "askep-evaluasi-pilihan-NYERI" {
		t.Errorf("evaluasi tidak dikenal = %q", got)
	}
}
