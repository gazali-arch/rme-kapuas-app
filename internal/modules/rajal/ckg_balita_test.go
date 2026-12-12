package rajal_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func hasilBalita(t *testing.T, f map[string]string, jk string, bulan int) map[string]rajal.HasilCKG {
	t.Helper()
	out := map[string]rajal.HasilCKG{}
	for _, h := range katalog(t).KlasifikasiBalita(f, jk, bulan) {
		out[h.Pemeriksaan] = h
	}
	return out
}

// Contoh dihitung dari tabel Permenkes 2/2020 (laki-laki).
func TestKlasifikasiBalitaStatusGizi(t *testing.T) {
	// 18 bulan, BB 8,7 kg (BB/U -2 SD 8,8), PB 81,5 cm telentang (PB/U normal), BB/PB 81,5 cm: -3 SD 8,5, -2 SD 9,1.
	h := hasilBalita(t, map[string]string{"bb": "8,7", "tb": "81,5", "cara_ukur": "Telentang"}, "L", 18)
	for nama, want := range map[string]string{
		"Berat badan menurut umur (BB/U)":           "Berat badan kurang",
		"Panjang badan menurut umur (PB/U)":         "Normal",
		"Berat badan menurut panjang badan (BB/PB)": "Gizi kurang",
		"Tuberkulosis (status malnutrisi)":          "Perlu pemeriksaan TB",
	} {
		if h[nama].Hasil != want {
			t.Errorf("%s = %q, want %q", nama, h[nama].Hasil, want)
		}
	}
	if _, ada := h["Indeks massa tubuh menurut umur (IMT/U)"]; ada {
		t.Error("IMT/U hanya dinilai bila ada risiko berat badan lebih")
	}

	// 30 bulan diukur telentang 88,7 cm: dikoreksi -0,7 menjadi 88,0 cm. BB/TB 88,0: +2 SD 14,7, +3 SD 16,0.
	h = hasilBalita(t, map[string]string{"bb": "15", "tb": "88,7", "cara_ukur": "Telentang"}, "L", 30)
	bbtb := h["Berat badan menurut tinggi badan (BB/TB)"]
	if bbtb.Hasil != "Gizi lebih" || !strings.Contains(bbtb.Nilai, "88 cm (terkoreksi)") {
		t.Errorf("BB/TB = %+v, want Gizi lebih pada 88 cm terkoreksi", bbtb)
	}
	if h["Berat badan menurut umur (BB/U)"].Hasil != "Berat badan normal" {
		t.Errorf("BB/U 15 kg (≤ +1 SD 15,0) = %q", h["Berat badan menurut umur (BB/U)"].Hasil)
	}
	if _, ada := h["Indeks massa tubuh menurut umur (IMT/U)"]; !ada {
		t.Error("gizi lebih harus dilanjutkan dengan IMT/U")
	}
	if _, ada := h["Tuberkulosis (status malnutrisi)"]; ada {
		t.Error("tanpa malnutrisi tidak ada catatan TB")
	}

	// 72 bulan memakai IMT/U 5–18 tahun: +1 SD 16,8; +2 SD 18,5.
	for bb, want := range map[string]string{"20": "Gizi baik (normal)", "21": "Gizi lebih", "25": "Obesitas"} {
		h = hasilBalita(t, map[string]string{"bb": bb, "tb": "110", "cara_ukur": "Berdiri"}, "L", 72)
		if got := h["Status gizi (IMT/U)"].Hasil; got != want {
			t.Errorf("72 bln BB %s TB 110 = %q, want %q", bb, got, want)
		}
		if _, ada := h["Berat badan menurut umur (BB/U)"]; ada {
			t.Error("di atas 60 bulan hanya IMT/U")
		}
	}
}

func TestKlasifikasiBalitaKPSPHbGDS(t *testing.T) {
	for ya, want := range map[string]string{"10": "Sesuai umur", "9": "Sesuai umur", "8": "Meragukan", "7": "Meragukan", "6": "Ada kemungkinan penyimpangan", "0": "Ada kemungkinan penyimpangan"} {
		if got := hasilBalita(t, map[string]string{"kpsp_ya": ya}, "P", 30)["Perkembangan (KPSP)"].Hasil; got != want {
			t.Errorf("KPSP %s Ya = %q, want %q", ya, got, want)
		}
	}
	for hb, want := range map[string]string{"10,9": "Anemia", "11": "Normal"} {
		if got := hasilBalita(t, map[string]string{"hb": hb}, "P", 30)["Hemoglobin"].Hasil; got != want {
			t.Errorf("Hb %s = %q, want %q", hb, got, want)
		}
	}
	for g, want := range map[string]string{"69": "Hipoglikemia", "70": "Normal", "139": "Normal", "140": "Prediabetes", "199": "Prediabetes", "200": "Hiperglikemia"} {
		if got := hasilBalita(t, map[string]string{"gds": g}, "P", 30)["Gula darah sewaktu"].Hasil; got != want {
			t.Errorf("GDS %s = %q, want %q", g, got, want)
		}
	}
}

func TestSyaratSelesaiBalita(t *testing.T) {
	c := katalog(t)
	lengkap := map[string]string{"bb": "12", "tb": "88", "cara_ukur": "Berdiri", "lk": "48", "kpsp_ya": "9", "hb": "11,5", "gds": "100"}
	for _, it := range c.ItemBalitaUmur(2) {
		if it.Wajib {
			lengkap[it.Kode] = it.Opsi[0].Pilihan
		}
	}
	if s := c.SyaratSelesaiBalita(lengkap, 30); len(s) != 0 {
		t.Fatalf("isian lengkap usia 2 tahun masih kurang: %v", s)
	}
	tanpa := func(k string) map[string]string {
		m := map[string]string{}
		for a, b := range lengkap {
			if a != k {
				m[a] = b
			}
		}
		return m
	}
	for _, k := range []string{"hb", "gds", "lk", "kpsp_ya", "cara_ukur", "tdd", "mata_pupil"} {
		if s := c.SyaratSelesaiBalita(tanpa(k), 30); len(s) == 0 {
			t.Errorf("tanpa %s seharusnya belum boleh selesai", k)
		}
	}
	// Usia 4 tahun: Hb dan GDS tidak wajib, mata memakai tes E.
	f := tanpa("hb")
	delete(f, "gds")
	delete(f, "mata_pupil")
	if s := c.SyaratSelesaiBalita(f, 48); len(s) != 1 || !strings.Contains(s[0], "tes E") {
		t.Errorf("usia 4 tahun: syarat = %v, want hanya tes E", s)
	}
	if s := c.SyaratSelesaiBalita(lengkap, -1); len(s) == 0 || !strings.Contains(s[0], "Tanggal lahir") {
		t.Errorf("tanpa tanggal lahir: %v", s)
	}
	if !slices.Contains(c.KodeBalita(), "tdd") || !slices.Contains(c.KodeBalita(), "kpsp_ya") {
		t.Error("daftar putih balita tidak lengkap")
	}
}

func TestUmurBulanDanKoreksiPanjang(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	for lahir, want := range map[string]int{"2024-06-09": 30, "2024-06-10": 29, "2025-12-09": 12, "2021-12-31": 59} {
		tl, _ := time.Parse("2006-01-02", lahir)
		if got := rajal.UmurBulan(loket.Pasien{TglLahir: tl}, now); got != want {
			t.Errorf("UmurBulan(%s) = %d, want %d", lahir, got, want)
		}
	}
	if rajal.UmurBulan(loket.Pasien{UmurPerkiraan: 3}, now) != -1 {
		t.Error("tanpa tanggal lahir harus -1")
	}
	for _, c := range []struct {
		tb, bulan int
		cara      string
		want      int
	}{{800, 18, "Berdiri", 807}, {800, 18, "Telentang", 800}, {900, 30, "Telentang", 893}, {900, 30, "Berdiri", 900}} {
		if got := rajal.PanjangDinilai(c.tb, c.bulan, c.cara); got != c.want {
			t.Errorf("PanjangDinilai(%d, %d, %s) = %d, want %d", c.tb, c.bulan, c.cara, got, c.want)
		}
	}
	errs := rajal.ValidasiBalita(map[string]string{"kpsp_ya": "11", "lk": "90", "cara_ukur": "Duduk"})
	for _, k := range []string{"kpsp_ya", "lk", "cara_ukur"} {
		if errs[k] == "" {
			t.Errorf("validasi %s harus menolak", k)
		}
	}
}

func TestPitaRekamMedis(t *testing.T) {
	for _, c := range []struct {
		poli string
		umur int
		want string
	}{{"UMUM", 30, "Dewasa"}, {"UMUM", 17, "Anak"}, {"UMUM", 60, "Lansia"}, {"PTM", 59, "Dewasa"}, {"KIA", 25, "KIA dan KB"},
		{"GIGI", 70, "Gigi"}, {"UGD", 5, "IGD"}, {"TB", 40, "P2M"}, {"ANAK", 3, "Anak"}, {"SEHAT", 65, "Lansia"}} {
		if got := rajal.PitaKunjungan(c.poli, c.umur).Label; got != c.want {
			t.Errorf("PitaKunjungan(%s, %d) = %s, want %s", c.poli, c.umur, got, c.want)
		}
	}
}
