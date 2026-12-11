package rajal_test

import (
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func TestPersepuluhan(t *testing.T) {
	for in, want := range map[string]int{"18,5": 185, "120": 1200, "0.5": 5, " 90 ": 900} {
		if got, ok := rajal.Persepuluhan(in); !ok || got != want {
			t.Errorf("Persepuluhan(%q) = %d %v, want %d", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "12,34", "abc", "-1", "12,"} {
		if _, ok := rajal.Persepuluhan(bad); ok {
			t.Errorf("Persepuluhan(%q) harus gagal", bad)
		}
	}
}

func hasil(t *testing.T, f map[string]string, jk, nama string) rajal.HasilCKG {
	t.Helper()
	for _, h := range katalog(t).KlasifikasiCKG(f, jk) {
		if h.Pemeriksaan == nama {
			return h
		}
	}
	t.Fatalf("%s tidak terklasifikasi dari %v", nama, f)
	return rajal.HasilCKG{}
}

// Batas tiap kelas menurut KMK HK.01.07/MENKES/84/2026 Tabel 5.3: di bawah, tepat di, dan di atas ambang.
func TestKlasifikasiCKGBatas(t *testing.T) {
	td := func(s, d string) map[string]string {
		return map[string]string{"td_sis": s, "td_dia": d, "td_sis2": s, "td_dia2": d}
	}
	for _, c := range []struct {
		f    map[string]string
		jk   string
		nama string
		want string
	}{
		{map[string]string{"tb": "160", "bb": "47,2"}, "P", "Indeks massa tubuh", "Berat badan kurang"}, // 18,44 -> 18,4
		// IMT dibulatkan ke satu angka desimal seperti yang ditampilkan: 18,48 menjadi 18,5 (Normal).
		{map[string]string{"tb": "160", "bb": "47,3"}, "P", "Indeks massa tubuh", "Normal"},
		{map[string]string{"tb": "160", "bb": "47,4"}, "P", "Indeks massa tubuh", "Normal"},
		{map[string]string{"tb": "160", "bb": "58,9"}, "P", "Indeks massa tubuh", "Berat badan lebih"},
		{map[string]string{"tb": "160", "bb": "64"}, "P", "Indeks massa tubuh", "Obesitas I"},
		{map[string]string{"tb": "160", "bb": "76,8"}, "P", "Indeks massa tubuh", "Obesitas II"},
		{map[string]string{"lp": "89,9"}, "L", "Lingkar perut", "Normal"},
		{map[string]string{"lp": "90"}, "L", "Lingkar perut", "Obesitas sentral"},
		{map[string]string{"lp": "80"}, "P", "Lingkar perut", "Obesitas sentral"},
		{td("129", "84"), "L", "Tekanan darah", "Normal"},
		{td("130", "70"), "L", "Tekanan darah", "Prehipertensi"},
		{td("120", "85"), "L", "Tekanan darah", "Prehipertensi"},
		{td("139", "90"), "L", "Tekanan darah", "Hipertensi derajat 1"},
		{td("160", "80"), "L", "Tekanan darah", "Hipertensi derajat 2"},
		{td("150", "110"), "L", "Tekanan darah", "Hipertensi derajat 3"},
		{map[string]string{"gds": "69"}, "L", "Gula darah sewaktu", "Hipoglikemia"},
		{map[string]string{"gds": "139"}, "L", "Gula darah sewaktu", "Normal"},
		{map[string]string{"gds": "150", "gds2": "140"}, "L", "Gula darah sewaktu", "Prediabetes"},
		{map[string]string{"gds": "300", "gds2": "200"}, "L", "Gula darah sewaktu", "Diabetes melitus"},
		{map[string]string{"gds": "300", "gds2": "120"}, "L", "Gula darah sewaktu", "Normal"},
		{map[string]string{"hb": "12"}, "P", "Hemoglobin", "Normal"},
		{map[string]string{"hb": "11,9"}, "P", "Hemoglobin", "Anemia ringan"},
		{map[string]string{"hb": "10,9"}, "P", "Hemoglobin", "Anemia sedang"},
		{map[string]string{"hb": "8"}, "P", "Hemoglobin", "Anemia sedang"},
		{map[string]string{"hb": "7,9"}, "P", "Hemoglobin", "Anemia berat"},
		{map[string]string{"gdp": "99"}, "L", "Gula darah puasa", "Normal"},
		{map[string]string{"gdp": "100"}, "L", "Gula darah puasa", "Prediabetes"},
		{map[string]string{"gdp": "125"}, "L", "Gula darah puasa", "Prediabetes"},
		{map[string]string{"gdp": "126"}, "L", "Gula darah puasa", "Diabetes melitus"},
		{map[string]string{"gdp": "69"}, "L", "Gula darah puasa", "Hipoglikemia"},
	} {
		if got := hasil(t, c.f, c.jk, c.nama); got.Hasil != c.want {
			t.Errorf("%v (%s): %s = %q, want %q", c.f, c.jk, c.nama, got.Hasil, c.want)
		}
	}
	// Rerata dua pengukuran bila yang pertama ≥140/90.
	if got := hasil(t, map[string]string{"td_sis": "150", "td_dia": "92", "td_sis2": "130", "td_dia2": "80"}, "L", "Tekanan darah"); got.Hasil != "Hipertensi derajat 1" {
		t.Errorf("rerata 140/86 = %q, want Hipertensi derajat 1", got.Hasil)
	}
}

func TestSyaratSelesaiCKG(t *testing.T) {
	f := map[string]string{"tb": "160", "bb": "60", "lp": "80", "td_sis": "150", "td_dia": "90", "gds": "180"}
	if got := rajal.SyaratSelesaiCKG(f); len(got) != 2 {
		t.Errorf("perlu TD ulang dan GDS ulang: %v", got)
	}
	f["td_sis2"], f["td_dia2"], f["gds2"] = "140", "88", "150"
	if got := rajal.SyaratSelesaiCKG(f); len(got) != 0 {
		t.Errorf("isian lengkap: %v", got)
	}
}
