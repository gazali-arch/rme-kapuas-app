package rajal_test

import (
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

var hariKIA = time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)

func TestKatalogIsianKIA(t *testing.T) {
	c := katalog(t)
	if n := len(c.IsianKIABagian(rajal.KIANifas)); n != 16 {
		t.Errorf("isian nifas = %d, want 16 (Playbook PNC)", n)
	}
	if n := len(c.IsianKIABagian(rajal.KIANeonatus)); n != 28 {
		t.Errorf("isian neonatus = %d, want 28 (Postman Neonatus)", n)
	}
	kode := strings.Join(c.KodeIsianKIA(), ",")
	for _, want := range []string{"pnc_gravida", "pnc_infeksi_sc", "pnc_asi", "neo_bbl", "neo_f_genital", "neo_shk_tgl"} {
		if !strings.Contains(","+kode+",", ","+want+",") {
			t.Errorf("daftar putih tidak memuat %s", want)
		}
	}
	// Isian lama tidak boleh bentrok dengan kode baru.
	for _, lama := range []string{"nifas_kf", "nifas_lokhia", "nifas_ket", "neo_kn", "neo_ikterus", "neo_tali_pusat", "neo_asi", "neo_ket"} {
		if strings.Contains(","+kode+",", ","+lama+",") {
			t.Errorf("%s sudah ada sebagai isian lama", lama)
		}
	}
}

func TestValidasiIsianKIA(t *testing.T) {
	c := katalog(t)
	cek := []struct {
		nama string
		f    map[string]string
		kunc string // kode isian yang harus bergalat; kosong berarti tidak ada galat
	}{
		{"valid nifas", map[string]string{"pnc_gravida": "2", "pnc_partus": "2", "pnc_abortus": "0", "pnc_tgl_persalinan": "2026-03-01",
			"pnc_perdarahan": "Tidak ada", "pnc_asi": "Ada", "pnc_perdarahan_ml": "0"}, ""},
		{"gravida nol", map[string]string{"pnc_gravida": "0"}, "pnc_gravida"},
		{"partus lebih dari 20", map[string]string{"pnc_partus": "21"}, "pnc_partus"},
		{"partus ditambah abortus lebih besar dari gravida", map[string]string{"pnc_gravida": "2", "pnc_partus": "2", "pnc_abortus": "1"}, "pnc_partus"},
		{"pilihan di luar daftar", map[string]string{"pnc_payudara": "Merah"}, "pnc_payudara"},
		{"tanggal masa depan", map[string]string{"pnc_tgl_persalinan": "2026-03-11"}, "pnc_tgl_persalinan"},
		{"tanggal hari ini", map[string]string{"pnc_tgl_persalinan": "2026-03-10"}, ""},
		{"tanggal 60 hari lalu", map[string]string{"pnc_tgl_persalinan": "2026-01-09"}, ""},
		{"tanggal 61 hari lalu", map[string]string{"pnc_tgl_persalinan": "2026-01-08"}, "pnc_tgl_persalinan"},
		{"tanggal bukan tanggal", map[string]string{"pnc_tgl_persalinan": "kemarin"}, "pnc_tgl_persalinan"},
		{"perdarahan 5000 mL", map[string]string{"pnc_perdarahan_ml": "5000"}, ""},
		{"perdarahan 5001 mL", map[string]string{"pnc_perdarahan_ml": "5001"}, "pnc_perdarahan_ml"},
		{"perdarahan diisi padahal tidak ada", map[string]string{"pnc_perdarahan": "Tidak ada", "pnc_perdarahan_ml": "100"}, "pnc_perdarahan_ml"},
		{"teks perineum terlalu panjang", map[string]string{"pnc_perineum": strings.Repeat("a", 201)}, "pnc_perineum"},
		{"teks perineum 200 karakter", map[string]string{"neo_anak_ke": "1", "pnc_perineum": strings.Repeat("a", 200)}, ""},
		{"berat lahir 299", map[string]string{"neo_bbl": "299"}, "neo_bbl"},
		{"berat lahir 300", map[string]string{"neo_bbl": "300"}, ""},
		{"berat lahir 7000", map[string]string{"neo_bbl": "7000"}, ""},
		{"berat lahir 7001", map[string]string{"neo_bbl": "7001"}, "neo_bbl"},
		{"panjang lahir 48,5", map[string]string{"neo_pbl": "48,5"}, ""},
		{"panjang lahir 19,9", map[string]string{"neo_pbl": "19,9"}, "neo_pbl"},
		{"panjang lahir 65", map[string]string{"neo_pbl": "65"}, ""},
		{"panjang lahir 65,1", map[string]string{"neo_pbl": "65,1"}, "neo_pbl"},
		{"panjang lahir dua desimal", map[string]string{"neo_pbl": "48,55"}, "neo_pbl"},
		{"jam lahir benar", map[string]string{"neo_jam_lahir": "14:35"}, ""},
		{"jam lahir salah", map[string]string{"neo_jam_lahir": "25:00"}, "neo_jam_lahir"},
		{"usia gestasi 19", map[string]string{"neo_gestasi": "19"}, "neo_gestasi"},
		{"usia gestasi 45", map[string]string{"neo_gestasi": "45"}, ""},
		{"IMD tidak tetapi waktu diisi", map[string]string{"neo_imd": "Tidak", "neo_imd_waktu": "Kurang dari 1 jam"}, "neo_imd_waktu"},
		{"IMD ya dengan waktu", map[string]string{"neo_imd": "Ya", "neo_imd_waktu": "Kurang dari 1 jam"}, ""},
		{"fisik di luar daftar", map[string]string{"neo_f_kulit": "Pucat"}, "neo_f_kulit"},
	}
	for _, x := range cek {
		errs := c.ValidasiIsianKIA(x.f, hariKIA)
		switch {
		case x.kunc == "" && len(errs) != 0:
			t.Errorf("%s: galat tak terduga %v", x.nama, errs)
		case x.kunc != "" && errs[x.kunc] == "":
			t.Errorf("%s: galat %s tidak muncul (%v)", x.nama, x.kunc, errs)
		}
	}
	// Isian kosong tidak pernah menjadi galat.
	if errs := c.ValidasiIsianKIA(map[string]string{"pnc_gravida": "", "neo_bbl": "  "}, hariKIA); len(errs) != 0 {
		t.Errorf("isian kosong bergalat: %v", errs)
	}
	// ValidasiSehat memuat galat isian terstruktur.
	if errs := c.ValidasiSehat(map[string]string{"neo_bbl": "20"}, []string{"neonatal"}, hariKIA); errs["neo_bbl"] == "" {
		t.Error("ValidasiSehat tidak memuat galat isian neonatus")
	}
}

func TestPeringatanKIA(t *testing.T) {
	c := katalog(t)
	kode := func(e rajal.Encounter) string {
		var s []string
		for _, w := range c.PeringatanKIA(e) {
			s = append(s, w.Kode)
		}
		return strings.Join(s, ",")
	}
	enc := func(layanan string, f map[string]string) rajal.Encounter {
		return rajal.Encounter{Fields: f, Multi: map[string][]string{"layanan": {layanan}}}
	}
	if got := kode(enc("nifas", map[string]string{})); got != "pnc-persalinan" {
		t.Errorf("nifas kosong = %q, want hanya kelengkapan persalinan", got)
	}
	lengkap := map[string]string{"pnc_tgl_persalinan": "2026-03-01", "pnc_gravida": "1", "pnc_partus": "1", "pnc_abortus": "0",
		"pnc_infeksi_perineum": "Ya", "pnc_infeksi_sc": "Ya", "pnc_lokhia_bau": "Ya", "pnc_payudara": "Bengkak", "pnc_bak": "Tidak"}
	if got := kode(enc("nifas", lengkap)); got != "pnc-infeksi-perineum,pnc-infeksi-sc,pnc-lokhia-bau,pnc-payudara,pnc-bak" {
		t.Errorf("nifas bertanda = %q", got)
	}
	normal := map[string]string{"pnc_tgl_persalinan": "2026-03-01", "pnc_gravida": "1", "pnc_partus": "1", "pnc_abortus": "0",
		"pnc_infeksi_perineum": "Tidak", "pnc_payudara": "Normal", "pnc_bak": "Ya"}
	if got := kode(enc("nifas", normal)); got != "" {
		t.Errorf("nifas normal tidak boleh bertanda: %q", got)
	}
	if got := kode(enc("neonatal", map[string]string{})); got != "neo-bbl" {
		t.Errorf("neonatal kosong = %q", got)
	}
	w := c.PeringatanKIA(enc("neonatal", map[string]string{"neo_bbl": "3000", "neo_f_kulit": "Tidak normal", "neo_f_anus": "Tidak normal", "neo_f_mata": "Normal"}))
	if len(w) != 1 || !strings.Contains(w[0].Pesan, "kulit, lubang anus") {
		t.Errorf("fisik tidak normal = %+v", w)
	}
	// Tanpa layanan nifas atau neonatal, tidak ada peringatan.
	if got := kode(enc("imunisasi", lengkap)); got != "" {
		t.Errorf("layanan lain mendapat peringatan nifas: %q", got)
	}
}

func TestSimpanSehatIsianKIA(t *testing.T) {
	lk, s := stores(t)
	const vid = "V-0002"
	if err := lk.UbahStatus(vid, "DIPERIKSA", audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	in := map[string]string{"pnc_gravida": "2", "pnc_asi": "Ada tapi sedikit", "neo_bbl": "3470", "neo_f_kulit": "Normal", "bukan_isian": "x"}
	if err := s.Simpan(vid, "sehat", in, map[string][]string{"layanan": {"nifas", "neonatal"}}, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	f := s.Get(vid).Fields
	if f["pnc_gravida"] != "2" || f["pnc_asi"] != "Ada tapi sedikit" || f["neo_bbl"] != "3470" || f["neo_f_kulit"] != "Normal" {
		t.Errorf("isian terstruktur tidak tersimpan: %v", f)
	}
	if _, ada := f["bukan_isian"]; ada {
		t.Error("isian di luar daftar putih tersimpan")
	}
}
