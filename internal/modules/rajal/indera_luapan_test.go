package rajal_test

import (
	"strings"
	"testing"
)

// Isian desimal1 (mis. ambang audiometri) tidak boleh meluap int64 atau menerima tanda; isian diopter tetap
// menerima tanda +/- karena lensa sah bernilai negatif atau memakai "+".
func TestValidasiInderaLuapan(t *testing.T) {
	c := katalog(t)
	p := func(k string) string { return "indera_" + k }
	cek := []struct {
		nama  string
		f     map[string]string
		galat string
	}{
		{"desimal1 sah", map[string]string{p("ambang_ka"): "57,5"}, ""},
		{"desimal1 sah titik", map[string]string{p("ambang_ka"): "57.5"}, ""},
		{"desimal1 nol", map[string]string{p("ambang_ka"): "0"}, ""},
		{"luapan negatif", map[string]string{p("ambang_ka"): "922337203685477581"}, p("ambang_ka")},
		{"batas int64", map[string]string{p("ambang_ka"): "9223372036854775807"}, p("ambang_ka")},
		{"sangat panjang", map[string]string{p("ambang_ka"): strings.Repeat("9", 400)}, p("ambang_ka")},
		{"tanda plus", map[string]string{p("ambang_ka"): "+31,5"}, p("ambang_ka")},
		{"tanda minus", map[string]string{p("ambang_ka"): "-5"}, p("ambang_ka")},
		{"dua desimal", map[string]string{p("ambang_ka"): "57,55"}, p("ambang_ka")},
		{"spasi saja dianggap kosong", map[string]string{p("ambang_ka"): "  "}, ""},
		{"diopter minus sah", map[string]string{p("koreksi_sferis_ka"): "-4,50"}, ""},
		{"diopter plus sah", map[string]string{p("dekat_add_ka"): "+2.00"}, ""},
		{"diopter luapan", map[string]string{p("koreksi_sferis_ka"): "922337203685477581"}, p("koreksi_sferis_ka")},
		{"diopter sangat panjang", map[string]string{p("koreksi_sferis_ka"): "-" + strings.Repeat("9", 400)}, p("koreksi_sferis_ka")},
	}
	for _, x := range cek {
		g := c.ValidasiIndera(x.f, nil)
		switch {
		case x.galat == "" && len(g) != 0:
			t.Errorf("%s: galat tak terduga %v", x.nama, g)
		case x.galat != "" && g[x.galat] == "":
			t.Errorf("%s: mau galat di %s, dapat %v", x.nama, x.galat, g)
		}
	}
}
