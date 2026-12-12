package rajal_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func hasilSekolah(t *testing.T, f map[string]string, jk string, bulan int) map[string]rajal.HasilCKG {
	t.Helper()
	out := map[string]rajal.HasilCKG{}
	for _, h := range katalog(t).KlasifikasiSekolah(f, jk, bulan) {
		out[h.Pemeriksaan] = h
	}
	return out
}

func TestModeDanJenjangSekolah(t *testing.T) {
	for _, c := range []struct {
		umur    int
		sekolah bool
		jenjang string
	}{
		{6, false, ""},
		{7, true, "SD/MI (7–12 tahun)"},
		{12, true, "SD/MI (7–12 tahun)"},
		{13, true, "SMP/MTs (13–15 tahun)"},
		{15, true, "SMP/MTs (13–15 tahun)"},
		{16, true, "SMA/SMK/MA (16–17 tahun)"},
		{17, true, "SMA/SMK/MA (16–17 tahun)"},
		{18, false, ""},
	} {
		if got := rajal.ModeSekolah(c.umur); got != c.sekolah {
			t.Errorf("ModeSekolah(%d) = %v, want %v", c.umur, got, c.sekolah)
		}
		if got := rajal.JenjangSekolah(c.umur); got != c.jenjang {
			t.Errorf("JenjangSekolah(%d) = %q, want %q", c.umur, got, c.jenjang)
		}
	}
}

// Batas IMT/U 5–18 tahun (Permenkes 2/2020) pada laki-laki 156 bulan (13 tahun), TB 150 cm:
// -3 SD = 13,8; -2 SD = 14,9; +1 SD = 20,8; +2 SD = 24,8.
func TestKlasifikasiSekolahStatusGiziIMTU(t *testing.T) {
	for bb, want := range map[string]string{
		"30,8": "Gizi buruk",
		"31,1": "Gizi kurang",
		"33,3": "Gizi kurang",
		"33,5": "Gizi baik (normal)",
		"46,8": "Gizi baik (normal)",
		"47":   "Gizi lebih",
		"55,8": "Gizi lebih",
		"56":   "Obesitas",
	} {
		h := hasilSekolah(t, map[string]string{"bb": bb, "tb": "150"}, "L", 156)
		got := h["Status gizi (IMT/U)"]
		if got.Hasil != want {
			t.Errorf("156 bln BB %s TB 150 = %q, want %q", bb, got.Hasil, want)
		}
		if want == "Obesitas" {
			if _, ok := h["Gula darah sewaktu (indikasi obesitas)"]; !ok {
				t.Error("obesitas tanpa GDS harus menampilkan anjuran pemeriksaan GDS")
			}
		}
	}
	// Bila GDS sudah diisi, anjuran pemeriksaan GDS tambahan tidak muncul lagi.
	h := hasilSekolah(t, map[string]string{"bb": "56", "tb": "150", "gds": "95"}, "L", 156)
	if _, ok := h["Gula darah sewaktu (indikasi obesitas)"]; ok {
		t.Error("bila GDS sudah diisi, anjuran pemeriksaan GDS tambahan tidak perlu muncul")
	}
}

// Uji nilai di bawah, tepat di, dan di atas ambang TD, GDS, dan Hb KMK 770/2025.
func TestKlasifikasiSekolahAmbangBatas(t *testing.T) {
	for _, c := range []struct {
		bulan    int
		jk       string
		f        map[string]string
		nama     string
		want     string
		abnormal bool
	}{
		// Tekanan darah usia 7–15 dan 16–17.
		{156, "L", map[string]string{"td_sis": "119", "td_dia": "79"}, "Tekanan darah", "Normal", false},
		{156, "L", map[string]string{"td_sis": "120", "td_dia": "79"}, "Tekanan darah", "Prehipertensi", true},
		{156, "L", map[string]string{"td_sis": "129", "td_dia": "79"}, "Tekanan darah", "Prehipertensi", true},
		{156, "L", map[string]string{"td_sis": "130", "td_dia": "79"}, "Tekanan darah", "Hipertensi tingkat 1", true},
		{156, "L", map[string]string{"td_sis": "115", "td_dia": "80"}, "Tekanan darah", "Hipertensi tingkat 1", true},
		{156, "L", map[string]string{"td_sis": "139", "td_dia": "89"}, "Tekanan darah", "Hipertensi tingkat 1", true},
		{156, "L", map[string]string{"td_sis": "140", "td_dia": "80"}, "Tekanan darah", "Hipertensi tingkat 2", true},
		{156, "L", map[string]string{"td_sis": "125", "td_dia": "90"}, "Tekanan darah", "Hipertensi tingkat 2", true},
		{192, "P", map[string]string{"td_sis": "120", "td_dia": "78"}, "Tekanan darah", "Prehipertensi", true},

		// GDS: <70 Hipoglikemia, 70-139 Normal, 140-199 Pre-Diabetes, >=200 Hiperglikemia.
		{156, "L", map[string]string{"gds": "69"}, "Gula darah sewaktu", "Hipoglikemia", true},
		{156, "L", map[string]string{"gds": "70"}, "Gula darah sewaktu", "Normal", false},
		{156, "L", map[string]string{"gds": "139"}, "Gula darah sewaktu", "Normal", false},
		{156, "L", map[string]string{"gds": "140"}, "Gula darah sewaktu", "Pre-Diabetes", true},
		{156, "L", map[string]string{"gds": "199"}, "Gula darah sewaktu", "Pre-Diabetes", true},
		{156, "L", map[string]string{"gds": "200"}, "Gula darah sewaktu", "Hiperglikemia", true},

		// Hb: <8 berat, 8.0-10.9 sedang, 11.0-11.9 ringan, >=12 tidak anemia.
		{156, "P", map[string]string{"hb": "7,9"}, "Hemoglobin", "Anemia berat", true},
		{156, "P", map[string]string{"hb": "8"}, "Hemoglobin", "Anemia sedang", true},
		{156, "P", map[string]string{"hb": "10,9"}, "Hemoglobin", "Anemia sedang", true},
		{156, "P", map[string]string{"hb": "11"}, "Hemoglobin", "Anemia ringan", true},
		{156, "P", map[string]string{"hb": "11,9"}, "Hemoglobin", "Anemia ringan", true},
		{156, "P", map[string]string{"hb": "12"}, "Hemoglobin", "Tidak anemia", false},
	} {
		h := hasilSekolah(t, c.f, c.jk, c.bulan)[c.nama]
		if h.Hasil != c.want || h.Abnormal != c.abnormal {
			t.Errorf("%v (bln %d %s) %s = %+v, want %q abnormal=%v", c.f, c.bulan, c.jk, c.nama, h, c.want, c.abnormal)
		}
	}

	// Tindak lanjut Prehipertensi SMA (16–17 tahun) berbeda dari SMP (pemantauan 1x/bulan vs rujuk).
	tlSMP := hasilSekolah(t, map[string]string{"td_sis": "122", "td_dia": "75"}, "L", 156)["Tekanan darah"].TindakLanjut
	tlSMA := hasilSekolah(t, map[string]string{"td_sis": "122", "td_dia": "75"}, "L", 192)["Tekanan darah"].TindakLanjut
	if !strings.Contains(tlSMP, "Dirujuk") || !strings.Contains(tlSMA, "1x/bulan") {
		t.Errorf("tindak lanjut prehipertensi SMP=%q SMA=%q", tlSMP, tlSMA)
	}

	// Anemia pada kelas 7 (13 thn) atau siswi kelas 10 (16 thn P) memicu rujukan pemeriksaan darah lengkap talasemia.
	for _, tc := range []struct {
		bulan int
		jk    string
		want  bool
	}{
		{156, "L", true},
		{192, "P", true},
		{192, "L", false},
	} {
		h := hasilSekolah(t, map[string]string{"hb": "11,5"}, tc.jk, tc.bulan)
		_, ada := h["Talasemia (anemia usia sekolah)"]
		if ada != tc.want {
			t.Errorf("anemia bln %d jk %s: talasemia=%v, want %v", tc.bulan, tc.jk, ada, tc.want)
		}
	}
}

func TestItemSekolahPerUmurDanJK(t *testing.T) {
	c := katalog(t)
	kodeSet := func(umur int, jk string) map[string]bool {
		m := map[string]bool{}
		for _, it := range c.ItemSekolahUntuk(umur, jk) {
			m[it.Kode] = true
		}
		return m
	}

	sd1 := kodeSet(7, "L")
	if !sd1["imunisasi_sekolah"] || !sd1["dm_gejala"] || sd1["merokok"] || sd1["kespro"] || sd1["imunisasi_hpv"] || sd1["hep_c_risiko"] {
		t.Errorf("paket SD kelas 1 tidak sesuai KMK 770/2025: %v", sd1)
	}
	sd4 := kodeSet(10, "P")
	if sd4["imunisasi_sekolah"] || !sd4["merokok"] || !sd4["parq_child"] || !sd4["kespro"] || !sd4["dm_gejala"] {
		t.Errorf("paket SD kelas 4-6 tidak sesuai: %v", sd4)
	}
	smp7 := kodeSet(13, "L")
	if smp7["dm_gejala"] || !smp7["hep_c_risiko"] || !smp7["talasemia_risiko"] || smp7["imunisasi_hpv"] {
		t.Errorf("paket SMP kelas 7 tidak sesuai: %v", smp7)
	}
	smp9P := kodeSet(15, "P")
	smp9L := kodeSet(15, "L")
	if !smp9P["imunisasi_hpv"] || smp9L["imunisasi_hpv"] || !smp9P["dm_gejala"] {
		t.Errorf("paket SMP kelas 9 putri/putra tidak sesuai: P=%v L=%v", smp9P["imunisasi_hpv"], smp9L["imunisasi_hpv"])
	}
	sma := kodeSet(16, "P")
	if sma["dm_gejala"] || !sma["talasemia_dl"] {
		t.Errorf("paket SMA tidak sesuai: %v", sma)
	}
}

func TestSyaratSelesaiDanValidasiSekolah(t *testing.T) {
	c := katalog(t)
	lengkapUntuk := func(umur int, jk string) map[string]string {
		f := map[string]string{"bb": "42", "tb": "148", "td_sis": "110", "td_dia": "70"}
		for _, it := range c.ItemSekolahUntuk(umur, jk) {
			if it.Wajib {
				f[it.Kode] = it.Opsi[0].Pilihan
			}
		}
		return f
	}

	// Usia 8 tahun (SD): tanpa keluhan DM, Hb dan GDS tidak wajib; bila dm_gejala = Ada, GDS wajib.
	f8 := lengkapUntuk(8, "L")
	if s := c.SyaratSelesaiSekolah(f8, "L", 96); len(s) != 0 {
		t.Fatalf("usia 8 tahun lengkap masih kurang: %v", s)
	}
	f8["dm_gejala"] = "Ada"
	if s := c.SyaratSelesaiSekolah(f8, "L", 96); len(s) != 1 || !strings.Contains(s[0], "Gula darah sewaktu wajib") {
		t.Errorf("dm_gejala=Ada harus mewajibkan GDS, got %v", s)
	}
	f8["gds"] = "110"
	if s := c.SyaratSelesaiSekolah(f8, "L", 96); len(s) != 0 {
		t.Errorf("dm_gejala=Ada dengan GDS terisi seharusnya lengkap: %v", s)
	}

	// Usia 13 tahun (kelas 7 L): Hb dan GDS wajib.
	f13 := lengkapUntuk(13, "L")
	if s := c.SyaratSelesaiSekolah(f13, "L", 156); len(s) != 2 {
		t.Errorf("usia 13 tahun tanpa Hb & GDS: %v, want 2 syarat", s)
	}
	f13["hb"], f13["gds"] = "13", "95"
	if s := c.SyaratSelesaiSekolah(f13, "L", 156); len(s) != 0 {
		t.Errorf("usia 13 tahun lengkap: %v", s)
	}

	// Usia 16 tahun (kelas 10): GDS wajib untuk L dan P, Hb wajib hanya untuk P.
	f16L := lengkapUntuk(16, "L")
	f16L["gds"] = "98"
	if s := c.SyaratSelesaiSekolah(f16L, "L", 192); len(s) != 0 {
		t.Errorf("usia 16 tahun L dengan GDS: %v", s)
	}
	f16P := lengkapUntuk(16, "P")
	f16P["gds"] = "98"
	if s := c.SyaratSelesaiSekolah(f16P, "P", 192); len(s) != 1 || !strings.Contains(s[0], "Hemoglobin wajib") {
		t.Errorf("usia 16 tahun P tanpa Hb: %v", s)
	}

	// Tanpa tanggal lahir.
	if s := c.SyaratSelesaiSekolah(f8, "L", -1); len(s) == 0 || !strings.Contains(s[0], "Tanggal lahir") {
		t.Errorf("tanpa tanggal lahir harus ditolak: %v", s)
	}

	// Validasi rentang wajar dan diastolik >= sistolik.
	errs := rajal.ValidasiSekolah(map[string]string{"td_sis": "100", "td_dia": "100", "bb": "0,5", "hb": "abc"})
	for _, k := range []string{"td_dia", "bb", "hb"} {
		if errs[k] == "" {
			t.Errorf("ValidasiSekolah harus menolak %s", k)
		}
	}

	// Daftar putih penyimpanan mencakup isian tetap dan seluruh kode CSV.
	kode := c.KodeSekolah()
	for _, k := range []string{"bb", "tb", "td_sis", "td_dia", "hb", "gds", "telinga_dengar", "mata_visus", "imunisasi_hpv", "malaria_sekolah"} {
		if !slices.Contains(kode, k) {
			t.Errorf("KodeSekolah tidak memuat %s", k)
		}
	}
}
