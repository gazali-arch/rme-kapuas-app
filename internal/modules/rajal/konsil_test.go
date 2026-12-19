package rajal_test

import (
	"strings"
	"testing"
)

func TestKatalogKonsil(t *testing.T) {
	c := katalog(t)
	if n := c.JumlahKonsil(); n != 516 {
		t.Fatalf("penyakit Konsil = %d, want 516", n)
	}
	if len(c.Konsil) != 16 {
		t.Errorf("sistem tubuh = %d, want 16", len(c.Konsil))
	}
	p, ok := c.PenyakitKonsilNomor("1")
	if !ok || p.ICD != "G44.2" || p.Rujuk() {
		t.Errorf("penyakit 1 = %+v", p)
	}
	if p, ok := c.PenyakitKonsilNomor("11"); !ok || !p.Rujuk() {
		t.Errorf("penyakit 11 (koma) harus kategori rujuk: %+v", p)
	}
	if _, ok := c.PenyakitKonsilNomor("9999"); ok {
		t.Error("nomor tidak ada tidak boleh ditemukan")
	}
}

func TestCariICDKonsil(t *testing.T) {
	c := katalog(t)
	var g44 bool
	for _, h := range c.CariICD("tension headache", 15) {
		if h.Kode == "G44.2" && h.Alias == "Tension headache" && h.Konsil {
			g44 = true
		}
	}
	if !g44 {
		t.Error("pencarian nama penyakit Konsil harus menemukan kode ICD-10 pilihan dokter")
	}
	// Dua penyakit Konsil dengan satu kode ICD-10 (kejang demam sederhana dan komplikata) sama-sama muncul.
	var sederhana, komplikata bool
	for _, h := range c.CariICD("kejang demam", 15) {
		switch {
		case h.Alias == "Kejang demam sederhana":
			sederhana = true
		case h.Alias == "Kejang demam komplikata":
			komplikata = h.Rujuk
		}
	}
	if !sederhana || !komplikata {
		t.Errorf("kejang demam sederhana=%v komplikata(rujuk)=%v", sederhana, komplikata)
	}
	for _, h := range c.CariICD("hipertensi", 5) {
		if strings.TrimSpace(h.Kode) == "" {
			t.Error("hasil tanpa kode")
		}
	}
}
