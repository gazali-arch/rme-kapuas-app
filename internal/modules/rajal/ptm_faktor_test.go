package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestKatalogFaktorPTM(t *testing.T) {
	c := katalog(t)
	if len(c.PTMFaktor) != 10 {
		t.Fatalf("pertanyaan faktor risiko = %d, want 10 (Q0013 butir 1.1-1.3 dan 1.5-1.11)", len(c.PTMFaktor))
	}
	kode := "," + strings.Join(c.KodePTM(), ",") + ","
	for _, want := range []string{"fr_merokok", "fr_batang", "fr_gula", "fr_alkohol"} {
		if !strings.Contains(kode, ","+want+",") {
			t.Errorf("daftar putih PTM tidak memuat %s", want)
		}
	}
	cek := map[string]string{"Tidak": "QRI000014", "Ya, tidak setiap hari": "QRI000015", "Ya, setiap hari": "QRI000016"}
	for jawab, want := range cek {
		if got := c.KodeJawabanFaktor("garam", jawab); got != want {
			t.Errorf("kode garam %q = %q, want %s", jawab, got, want)
		}
	}
	if got := c.KodeJawabanFaktor("merokok", "Ya"); got != "" {
		t.Errorf("merokok bertipe boolean, tidak punya kode jawaban: %q", got)
	}
}

func TestValidasiDanPeringatanFaktorPTM(t *testing.T) {
	c := katalog(t)
	cek := []struct {
		nama  string
		f     map[string]string
		galat string
	}{
		{"batang 1", map[string]string{"fr_merokok": "Ya", "fr_batang": "1"}, ""},
		{"batang 0", map[string]string{"fr_batang": "0"}, "fr_batang"},
		{"batang 200", map[string]string{"fr_batang": "200"}, ""},
		{"batang 201", map[string]string{"fr_batang": "201"}, "fr_batang"},
		{"lama 0", map[string]string{"fr_lama_merokok": "0"}, ""},
		{"lama 90", map[string]string{"fr_lama_merokok": "90"}, ""},
		{"lama 91", map[string]string{"fr_lama_merokok": "91"}, "fr_lama_merokok"},
		{"pilihan asing", map[string]string{"fr_gula": "Kadang"}, "fr_gula"},
		{"tidak merokok tetapi batang diisi", map[string]string{"fr_merokok": "Tidak", "fr_batang": "5"}, "fr_batang"},
	}
	for _, x := range cek {
		g := c.ValidasiFaktorPTM(x.f)
		switch {
		case x.galat == "" && len(g) != 0:
			t.Errorf("%s: galat tak terduga %v", x.nama, g)
		case x.galat != "" && g[x.galat] == "":
			t.Errorf("%s: galat %s tidak muncul (%v)", x.nama, x.galat, g)
		}
	}
	kode := func(f map[string]string) string {
		var s []string
		for _, w := range c.PeringatanFaktorPTM(f) {
			s = append(s, w.Kode)
		}
		return strings.Join(s, ",")
	}
	if got := kode(map[string]string{}); got != "ptm-faktor" {
		t.Errorf("belum ditanyakan = %q", got)
	}
	if got := kode(map[string]string{"fr_merokok": "Ya"}); got != "ptm-merokok" {
		t.Errorf("merokok tanpa jumlah = %q", got)
	}
	if got := kode(map[string]string{"fr_merokok": "Ya", "fr_batang": "10", "fr_lama_merokok": "5"}); got != "" {
		t.Errorf("merokok lengkap = %q", got)
	}
	if got := kode(map[string]string{"fr_merokok": "Tidak", "fr_gula": "Tidak"}); got != "" {
		t.Errorf("tidak merokok = %q", got)
	}
}

func TestSimpanFaktorPTM(t *testing.T) {
	lk, s := stores(t)
	const vid = "V-0002"
	if err := lk.UbahStatus(vid, "DIPERIKSA", audit.Sebagai("perawat")); err != nil {
		t.Fatal(err)
	}
	if err := s.Simpan(vid, "ptm", map[string]string{"fr_merokok": "Ya", "fr_batang": "12", "fr_garam": "Ya, setiap hari"}, nil, audit.Sebagai("perawat")); err != nil {
		t.Fatal(err)
	}
	f := s.Get(vid).Fields
	if f["fr_merokok"] != "Ya" || f["fr_batang"] != "12" || f["fr_garam"] != "Ya, setiap hari" {
		t.Errorf("faktor risiko tidak tersimpan: %v", f)
	}
}
