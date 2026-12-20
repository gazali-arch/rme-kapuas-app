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
	if n := len(c.KodeGizi()); n != 78 {
		t.Errorf("isian asuhan gizi = %d, want 78", n)
	}
	for _, k := range c.KodeGizi() {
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
