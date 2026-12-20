package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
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

func TestKatalogDanSyaratKunjunganRumah(t *testing.T) {
	c := katalog(t)
	k := c.KR
	if len(k.Alasan) != 5 || len(k.Kelompok) != 9 || len(k.Kegiatan) != 5 || len(k.Hasil) != 4 || len(k.Tindak) != 3 {
		t.Fatalf("katalog kunjungan rumah = %d/%d/%d/%d/%d", len(k.Alasan), len(k.Kelompok), len(k.Kegiatan), len(k.Hasil), len(k.Tindak))
	}
	e := rajal.Encounter{Fields: map[string]string{}, Multi: map[string][]string{}}
	if got := len(c.SyaratSelesaiKR(e)); got != 5 {
		t.Errorf("syarat kosong = %d, want 5", got)
	}
	e.Fields = map[string]string{"kr_alasan": "TINDAK_KADER", "kr_hasil": "LENGKAP", "kr_tindak": "SELESAI"}
	e.Multi = map[string][]string{"kr_kelompok": {"LANSIA"}, "kr_kegiatan": {"EDUKASI"}}
	if w := c.SyaratSelesaiKR(e); len(w) != 0 {
		t.Errorf("isian lengkap tetap ditolak: %v", w)
	}
	e.Fields["kr_hasil"] = "TIDAK_ADA"
	if w := c.SyaratSelesaiKR(e); len(w) != 1 {
		t.Errorf("hasil tidak dikenal harus ditolak: %v", w)
	}
	if k.TeksHasil("TANDA_BAHAYA") != "Menunjukkan tanda bahaya" {
		t.Error("teks hasil")
	}
}

func TestInterpretasiPTMSatusehat(t *testing.T) {
	c := katalog(t)
	cek := []struct {
		param, jk string
		nilai     int
		kode      string
		ok        bool
	}{
		{"imt", "", 169, "717933005", true}, {"imt", "", 170, "248342006", true},
		{"imt", "", 184, "248342006", true}, {"imt", "", 185, "43664005", true},
		{"imt", "", 250, "43664005", true}, {"imt", "", 251, "238131007", true},
		{"imt", "", 271, "414915002", true},
		{"lingkar_pinggang", "L", 899, "N", true}, {"lingkar_pinggang", "L", 900, "248311001", true},
		{"lingkar_pinggang", "P", 799, "N", true}, {"lingkar_pinggang", "P", 800, "248311001", true},
		{"gds", "", 1399, "N", true}, {"gds", "", 1400, "714628002", true}, {"gds", "", 2000, "73211009", true},
		{"gdp", "", 699, "", false}, {"gdp", "", 700, "N", true}, {"gdp", "", 1260, "73211009", true},
		{"hba1c", "", 56, "N", true}, {"hba1c", "", 57, "714628002", true}, {"hba1c", "", 65, "73211009", true},
		{"hdl", "", 399, "L", true}, {"hdl", "", 400, "N", true},
		{"ldl", "", 999, "N", true}, {"ldl", "", 1000, "OI000043", true}, {"ldl", "", 1900, "HH", true},
		{"trigliserida", "", 4999, "H", true}, {"trigliserida", "", 5000, "HH", true},
		{"tekanan_intraokular", "", 219, "N", true}, {"tekanan_intraokular", "", 220, "23986001", true},
		{"risiko_ptm", "", 49, "723505004", true}, {"risiko_ptm", "", 50, "25594002", true}, {"risiko_ptm", "", 200, "723509005", true},
		{"parameter_tak_ada", "", 1, "", false},
	}
	for _, x := range cek {
		got, ok := c.InterpretasiPTMSatusehat(x.param, x.jk, x.nilai)
		if ok != x.ok || got.Kode != x.kode {
			t.Errorf("%s/%s %d = %q (ok=%v), want %q (ok=%v)", x.param, x.jk, x.nilai, got.Kode, ok, x.kode, x.ok)
		}
	}
}
