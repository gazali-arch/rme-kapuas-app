package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestKatalogAnthrax(t *testing.T) {
	c := katalog(t)
	if n := len(c.Anthrax.Kode); n != 50 {
		t.Errorf("kode anthrax = %d, mau 50", n)
	}
	if n, m := len(c.KodeAnthraxTunggal()), len(c.KodeAnthraxGanda()); n != 23 || m != 3 {
		t.Errorf("isian anthrax tunggal %d ganda %d, mau 23 dan 3", n, m)
	}
	// Kode hanya dari Postman 47.
	cek := []struct{ kel, label, kode string }{
		{"pekerjaan", "Pekerja peternakan", "36625000"},
		{"gejala", "Eskar (keluhan utama)", "409590008"},
		{"gejala", "Sakit kepala", "25064002"},
		{"gejala", "Demam", "386661006"},
		{"lokasi_lesi", "Wajah", "89545001"},
		{"lokasi_lesi", "Tangan kanan", "78791008"},
		{"hewan", "Domba", "125099002"},
		{"jenis_kontak", "Membunuh hewan", "248011008"},
		{"obat_antibiotik", "Amoxicillin 100 mg/mL sirup kering (PHARMA LABORATORIES)", "93000256"},
		{"ref_dx", "Diagnosis antraks kulit", "A22.0"},
		{"ref_lab", "IgG anti Bacillus anthracis", "TK099144"},
		{"ref_lab", "PCR B. anthracis", "41623-0"},
		{"ref_radiologi", "Foto toraks AP lateral", "36687-2"},
	}
	for _, x := range cek {
		if p, ok := c.KodeAnthraxDari(x.kel, x.label); !ok || p.Kode != x.kode {
			t.Errorf("%s/%s = %+v %v, mau kode %s", x.kel, x.label, p, ok, x.kode)
		}
	}
	// Pilihan tanpa kode resmi tidak boleh ditebak: kode kosong dan ditandai perlu konfirmasi.
	for _, x := range [][2]string{{"hewan", "Sapi"}, {"hewan", "Kambing"}, {"hewan", "Kerbau"}, {"hewan", "Hewan lain"}, {"jenis_kontak", "Jenis kontak lain"},
		{"pekerjaan", "Pekerjaan lain"}, {"lokasi_lesi", "Lokasi lain"}, {"obat_antibiotik", "Antibiotik lain"}} {
		p, ok := c.KodeAnthraxDari(x[0], x[1])
		if !ok || p.Kode != "" || p.Sistem != "" || !strings.Contains(p.Sumber, "perlu konfirmasi") {
			t.Errorf("%v harus tanpa kode dan perlu konfirmasi: %+v %v", x, p, ok)
		}
	}
	// Semua pilihan bersumber Postman 47 atau ditandai perlu konfirmasi.
	for _, x := range c.Anthrax.Kode {
		if !strings.Contains(x.Sumber, "Postman 47") {
			t.Errorf("%s/%s: sumber bukan Postman 47: %q", x.Kelompok, x.Label, x.Sumber)
		}
	}
}

func TestValidasiAnthrax(t *testing.T) {
	c := katalog(t)
	cek := []struct {
		nama  string
		f     map[string]string
		multi map[string][]string
		galat string
	}{
		{"kosong", map[string]string{}, nil, ""},
		{"lengkap", map[string]string{"anthrax_pekerjaan": "Pekerja peternakan", "anthrax_onset_eskar": "2023-08-28T07:15", "anthrax_fr_hewan": "Ya", "anthrax_fr_hewan_jenis": "Domba", "anthrax_fr_hewan_kontak": "Membunuh hewan",
			"anthrax_fr_produk": "Tidak", "anthrax_fisik_eskar": "Ya", "anthrax_abx_obat": "Amoxicillin 100 mg/mL sirup kering (PHARMA LABORATORIES)", "anthrax_abx_tgl": "2023-01-23T18:00", "anthrax_abx_dosis": "5 mL, 3 kali sehari"},
			map[string][]string{"anthrax_gejala": {"Eskar (keluhan utama)", "Demam"}, "anthrax_fisik_eskar_lokasi": {"Tangan kanan"}}, ""},
		{"pekerjaan asing", map[string]string{"anthrax_pekerjaan": "Astronot"}, nil, "anthrax_pekerjaan"},
		{"gejala asing", nil, map[string][]string{"anthrax_gejala": {"Pilek"}}, "anthrax_gejala"},
		{"ya tidak asing", map[string]string{"anthrax_fr_pupuk": "Mungkin"}, nil, "anthrax_fr_pupuk"},
		{"jam salah", map[string]string{"anthrax_onset_eskar": "2023-08-28 07:15"}, nil, "anthrax_onset_eskar"},
		{"tanggal tidak ada", map[string]string{"anthrax_abx_tgl": "2023-02-30T10:00", "anthrax_abx_obat": "Antibiotik lain"}, nil, "anthrax_abx_tgl"},
		{"kematian sebelum eskar", map[string]string{"anthrax_onset_eskar": "2023-08-28T07:15", "anthrax_waktu_kematian": "2023-08-27T07:15"}, nil, "anthrax_waktu_kematian"},
		{"kematian sesudah eskar", map[string]string{"anthrax_onset_eskar": "2023-08-28T07:15", "anthrax_waktu_kematian": "2023-08-29T07:15"}, nil, ""},
		{"jenis hewan tanpa kontak hewan", map[string]string{"anthrax_fr_hewan_jenis": "Domba"}, nil, "anthrax_fr_hewan_jenis"},
		{"jenis kontak tanpa Ya", map[string]string{"anthrax_fr_hewan": "Tidak", "anthrax_fr_hewan_kontak": "Membunuh hewan"}, nil, "anthrax_fr_hewan_kontak"},
		{"produk rinci tanpa Ya", map[string]string{"anthrax_fr_produk_jenis": "Domba"}, nil, "anthrax_fr_produk_jenis"},
		{"lokasi eskar tanpa eskar", map[string]string{"anthrax_fisik_eskar": "Tidak"}, map[string][]string{"anthrax_fisik_eskar_lokasi": {"Wajah"}}, "anthrax_fisik_eskar_lokasi"},
		{"dosis tanpa obat", map[string]string{"anthrax_abx_dosis": "2 x 1"}, nil, "anthrax_abx_dosis"},
		{"dosis kepanjangan", map[string]string{"anthrax_abx_obat": "Antibiotik lain", "anthrax_abx_dosis": strings.Repeat("a", 201)}, nil, "anthrax_abx_dosis"},
		{"dosis 200 rune", map[string]string{"anthrax_abx_obat": "Antibiotik lain", "anthrax_abx_dosis": strings.Repeat("é", 200)}, nil, ""},
	}
	for _, x := range cek {
		g := c.ValidasiAnthrax(x.f, x.multi)
		switch {
		case x.galat == "" && len(g) != 0:
			t.Errorf("%s: galat tak terduga %v", x.nama, g)
		case x.galat != "" && g[x.galat] == "":
			t.Errorf("%s: galat %s tidak muncul (%v)", x.nama, x.galat, g)
		}
	}
	// Galat berbahasa Indonesia dan memuat nama isian.
	g := c.ValidasiAnthrax(map[string]string{"anthrax_pekerjaan": "Astronot"}, nil)
	if !strings.Contains(g["anthrax_pekerjaan"], "pilih salah satu dari daftar") {
		t.Errorf("galat = %q", g["anthrax_pekerjaan"])
	}
}

func TestPeringatanAnthrax(t *testing.T) {
	c := katalog(t)
	kode := func(e rajal.Encounter) string {
		var s []string
		for _, w := range c.PeringatanAnthrax(e) {
			s = append(s, w.Kode)
		}
		return strings.Join(s, ",")
	}
	if got := kode(rajal.Encounter{Fields: map[string]string{}}); got != "" {
		t.Errorf("tanpa isian anthrax = %q", got)
	}
	e := rajal.Encounter{Fields: map[string]string{"anthrax_pekerjaan": "Pekerja peternakan"}}
	if got := kode(e); got != "anthrax-fr,anthrax-fisik,anthrax-dx" {
		t.Errorf("baru mulai = %q", got)
	}
	e = rajal.Encounter{
		Fields: map[string]string{"anthrax_fr_hewan": "Ya", "anthrax_fr_produk": "Tidak", "anthrax_fr_pupuk": "Tidak", "anthrax_fr_tanah": "Tidak", "anthrax_fr_daerah": "Ya", "anthrax_fisik_eskar": "Ya"},
		Dx:     []rajal.Dx{{Kode: "A22.0"}},
	}
	if got := kode(e); got != "anthrax-fr-rinci,anthrax-eskar-lokasi" {
		t.Errorf("rinci dan lokasi kosong = %q", got)
	}
	e.Fields["anthrax_fr_hewan_jenis"], e.Fields["anthrax_fr_hewan_kontak"] = "Domba", "Membunuh hewan"
	e.Multi = map[string][]string{"anthrax_fisik_eskar_lokasi": {"Tangan kanan"}}
	if got := kode(e); got != "" {
		t.Errorf("lengkap = %q", got)
	}
}

func TestSimpanAnthrax(t *testing.T) {
	_, s := stores(t)
	const vid = "V-0001"
	in := map[string]string{"anthrax_pekerjaan": "Pekerja peternakan", "anthrax_fr_hewan": "Ya", "keluhan_utama": "tidak boleh masuk", "ghpr_hewan": "tidak boleh masuk"}
	multi := map[string][]string{"anthrax_gejala": {"Demam", "Sakit kepala"}, "hiv_populasi": {"tidak boleh masuk"}}
	if err := s.Simpan(vid, "anthrax", in, multi, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	e := s.Get(vid)
	if e.Fields["anthrax_pekerjaan"] != "Pekerja peternakan" || len(e.Multi["anthrax_gejala"]) != 2 || e.Fields["keluhan_utama"] != "" || e.Fields["ghpr_hewan"] != "" || len(e.Multi["hiv_populasi"]) != 0 {
		t.Errorf("simpan anthrax: %v %v", e.Fields, e.Multi)
	}
	if !rajal.AnthraxTerisi(e) {
		t.Error("AnthraxTerisi harus true")
	}
	if rajal.AnthraxTerisi(rajal.Encounter{Fields: map[string]string{"anthrax_pekerjaan": "  "}}) {
		t.Error("isian spasi saja tidak dihitung terisi")
	}
	if rajal.GHPRTerisi(e) {
		t.Error("bagian anthrax tidak boleh mengisi GHPR")
	}
}
