package rajal_test

import (
	"strings"
	"testing"
)

func TestKatalogPTM(t *testing.T) {
	c := katalog(t)
	if len(c.PTM) != 16 {
		t.Fatalf("butir skrining PTM = %d, want 16 (Pedoman Kerja Pustu 2024 hlm. 218 dan 223)", len(c.PTM))
	}
	kode := strings.Join(c.KodePTM(), ",")
	for _, want := range []string{"lp", "gds", "gdp", "td_sis2", "ptm_jiwa", "ptm_serviks", "ptm_catatan"} {
		if !strings.Contains(","+kode+",", ","+want+",") {
			t.Errorf("daftar putih PTM tidak memuat %s", want)
		}
	}
	for _, tak := range []string{"ptm_obesitas", "ptm_hipertensi", "ptm_diabetes"} {
		if strings.Contains(kode, tak) {
			t.Errorf("%s dihitung dari pengukuran, bukan diisi", tak)
		}
	}
}

func TestSyaratSelesaiPTM(t *testing.T) {
	c := katalog(t)
	semua := func(w []string) string { return strings.Join(w, "|") }
	if got := semua(c.SyaratSelesaiPTM(map[string]string{}, "P", 30)); !strings.Contains(got, "Tinggi badan") || !strings.Contains(got, "Lingkar perut") || !strings.Contains(got, "Tekanan darah belum diisi") {
		t.Errorf("syarat dasar = %q", got)
	}
	f := map[string]string{"tb": "160", "bb": "55", "lp": "70", "td_sis": "115", "td_dia": "75"}
	if w := c.SyaratSelesaiPTM(f, "P", 30); len(w) != 0 {
		t.Errorf("umur 30 normal tanpa GDS tidak wajib GDS: %v", w)
	}
	if got := semua(c.SyaratSelesaiPTM(f, "P", 41)); !strings.Contains(got, "Gula darah wajib") {
		t.Errorf("umur 41 wajib GDS: %q", got)
	}
	// 18–40 tahun dengan hipertensi: wajib GDS; lingkar perut tidak mengubah.
	g := map[string]string{"tb": "170", "bb": "70", "lp": "80", "td_sis": "150", "td_dia": "95", "td_sis2": "150", "td_dia2": "95"}
	if got := semua(c.SyaratSelesaiPTM(g, "L", 35)); !strings.Contains(got, "Gula darah wajib") {
		t.Errorf("hipertensi umur 35 wajib GDS: %q", got)
	}
	g["gds"] = "100"
	if w := c.SyaratSelesaiPTM(g, "L", 35); len(w) != 0 {
		t.Errorf("GDS terisi: %v", w)
	}
	// GDS pertama tinggi wajib diulang.
	g["gds"] = "150"
	if got := semua(c.SyaratSelesaiPTM(g, "L", 35)); !strings.Contains(got, "GDS pertama") {
		t.Errorf("GDS 150 wajib diulang: %q", got)
	}
	// Lansia wajib SKILAS dan AKS.
	if got := semua(c.SyaratSelesaiPTM(f, "P", 65)); !strings.Contains(got, "SKILAS") || !strings.Contains(got, "AKS") {
		t.Errorf("lansia wajib geriatri: %q", got)
	}
}
