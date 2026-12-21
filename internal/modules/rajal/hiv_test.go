package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestKatalogHIV(t *testing.T) {
	c := katalog(t)
	if n := len(c.HIV.Kode); n != 80 {
		t.Errorf("kode HIV = %d, mau 80", n)
	}
	if n, m := len(c.KodeHIVTunggal()), len(c.KodeHIVGanda()); n != 20 || m != 5 {
		t.Errorf("isian HIV tunggal %d ganda %d, mau 20 dan 5", n, m)
	}
	if x, ok := c.KodeHIVDari("populasi", "LSL"); !ok || x.Kode != "472986005" || x.JKTidakBoleh != "P" {
		t.Errorf("populasi LSL = %+v %v", x, ok)
	}
	if x, ok := c.KodeHIVDari("jenis_tes", "Rapid combo HIV dan sifilis"); !ok || x.Kode != "X099420" {
		t.Errorf("rapid combo = %+v %v", x, ok)
	}
	for _, k := range []string{rajal.HIVPositif, rajal.HIVInkonklusif, rajal.HIVNegatif} {
		if _, ok := c.KodeHIVDari("kesimpulan", k); !ok {
			t.Errorf("kesimpulan %q tidak berkode", k)
		}
	}
}

// Tabel kesimpulan R1, R2, R3 Playbook Modul HIV dan skenario Postman 36.
func TestKesimpulanHIV(t *testing.T) {
	R, N, I := rajal.HIVReaktif, rajal.HIVNonReaktif, rajal.HIVInvalid
	cek := []struct {
		r1, ulang, r2, konf, r3, mau string
	}{
		{R, "", R, "", R, rajal.HIVPositif},
		{R, "", R, "", N, rajal.HIVInkonklusif},
		{R, "", N, R, "", rajal.HIVInkonklusif},
		{R, "", N, N, "", rajal.HIVNegatif},
		{N, "", "", "", "", rajal.HIVNegatif},
		{I, N, "", "", "", rajal.HIVNegatif},
		{I, R, R, "", R, rajal.HIVPositif},
		{I, "", "", "", "", ""},
		{R, "", "", "", "", ""},
		{R, "", R, "", "", ""},
		{R, "", N, "", "", ""},
		{R, "", I, "", "", ""},
		{R, "", R, "", I, ""},
		{"", "", "", "", "", ""},
	}
	for _, x := range cek {
		f := map[string]string{"hiv_r1": x.r1, "hiv_r1_ulang": x.ulang, "hiv_r2": x.r2, "hiv_r1_konfirmasi": x.konf, "hiv_r3": x.r3}
		if got := rajal.KesimpulanHIV(f); got != x.mau {
			t.Errorf("R1=%q ulang=%q R2=%q konf=%q R3=%q: %q, mau %q", x.r1, x.ulang, x.r2, x.konf, x.r3, got, x.mau)
		}
	}
}

func TestValidasiHIV(t *testing.T) {
	c := katalog(t)
	cek := []struct {
		nama  string
		f     map[string]string
		multi map[string][]string
		jk    string
		galat string
	}{
		{"kosong", map[string]string{}, nil, "P", ""},
		{"lengkap positif", map[string]string{"hiv_r1": "Reaktif", "hiv_r2": "Reaktif", "hiv_r3": "Reaktif", "hiv_rpr_titer": "1:8"}, map[string][]string{"hiv_populasi": {"Ibu hamil"}}, "P", ""},
		{"laki-laki ibu hamil", map[string]string{}, map[string][]string{"hiv_populasi": {"Ibu hamil"}}, "L", "hiv_populasi"},
		{"perempuan LSL", map[string]string{}, map[string][]string{"hiv_populasi": {"LSL"}}, "P", "hiv_populasi"},
		{"populasi asing", map[string]string{}, map[string][]string{"hiv_populasi": {"Nelayan"}}, "", "hiv_populasi"},
		{"laki-laki hamil", map[string]string{"hiv_hamil": "Ya"}, nil, "L", "hiv_hamil"},
		{"trimester tanpa hamil", map[string]string{"hiv_trimester": "Trimester 2"}, nil, "P", "hiv_trimester"},
		{"hasil asing", map[string]string{"hiv_r1": "Positif"}, nil, "", "hiv_r1"},
		{"R2 sesudah R1 non reaktif", map[string]string{"hiv_r1": "Non reaktif", "hiv_r2": "Reaktif"}, nil, "", "hiv_r2"},
		{"R3 tanpa R2 reaktif", map[string]string{"hiv_r1": "Reaktif", "hiv_r2": "Non reaktif", "hiv_r3": "Reaktif"}, nil, "", "hiv_r3"},
		{"konfirmasi tanpa R2 non reaktif", map[string]string{"hiv_r1": "Reaktif", "hiv_r2": "Reaktif", "hiv_r1_konfirmasi": "Reaktif"}, nil, "", "hiv_r1_konfirmasi"},
		{"R1 ulang tanpa invalid", map[string]string{"hiv_r1": "Reaktif", "hiv_r1_ulang": "Reaktif"}, nil, "", "hiv_r1_ulang"},
		{"R2 sesudah R1 invalid dan ulang reaktif", map[string]string{"hiv_r1": "Invalid", "hiv_r1_ulang": "Reaktif", "hiv_r2": "Reaktif"}, nil, "", ""},
		{"titer salah", map[string]string{"hiv_rpr_titer": "8"}, nil, "", "hiv_rpr_titer"},
		{"titer bukan kelipatan dua", map[string]string{"hiv_rpr_titer": "1:6"}, nil, "", "hiv_rpr_titer"},
	}
	for _, x := range cek {
		g := c.ValidasiHIV(x.f, x.multi, x.jk)
		switch {
		case x.galat == "" && len(g) != 0:
			t.Errorf("%s: galat tak terduga %v", x.nama, g)
		case x.galat != "" && g[x.galat] == "":
			t.Errorf("%s: galat %s tidak muncul (%v)", x.nama, x.galat, g)
		}
	}
}

func TestPeringatanHIV(t *testing.T) {
	c := katalog(t)
	p := loket.Pasien{JK: "P"}
	kode := func(f map[string]string, multi map[string][]string) string {
		var s []string
		for _, w := range c.PeringatanHIV(rajal.Encounter{Fields: f, Multi: multi}, p) {
			s = append(s, w.Kode)
		}
		return strings.Join(s, ",")
	}
	if got := kode(map[string]string{}, nil); got != "" {
		t.Errorf("tanpa isian HIV = %q", got)
	}
	pop := map[string][]string{"hiv_populasi": {"Populasi umum"}}
	if got := kode(map[string]string{"hiv_alasan": "Skrining IMS/HIV"}, nil); got != "hiv-populasi,hiv-hamil" {
		t.Errorf("baru mulai = %q", got)
	}
	f := map[string]string{"hiv_hamil": "Tidak", "hiv_jenis_tes": "Rapid HIV diagnostik (R1, R2, R3)", "hiv_r1": "Reaktif"}
	if got := kode(f, pop); got != "hiv-lanjut" {
		t.Errorf("R1 reaktif saja = %q", got)
	}
	f["hiv_r2"], f["hiv_r3"] = "Reaktif", "Reaktif"
	if got := kode(f, pop); got != "hiv-positif" {
		t.Errorf("positif = %q", got)
	}
	f["hiv_r3"] = "Non reaktif"
	if got := kode(f, pop); got != "hiv-inkonklusif" {
		t.Errorf("inkonklusif = %q", got)
	}
	if got := kode(map[string]string{"hiv_hamil": "Ya", "hiv_r1": "Non reaktif"}, pop); got != "hiv-trimester,hiv-jenis" {
		t.Errorf("hamil tanpa trimester dan jenis tes = %q", got)
	}
}

func TestSimpanHIV(t *testing.T) {
	_, s := stores(t)
	const vid = "V-0001"
	in := map[string]string{"hiv_r1": "Reaktif", "hiv_rpr_titer": "1:8", "keluhan_utama": "tidak boleh masuk"}
	multi := map[string][]string{"hiv_populasi": {"Pasangan ODHIV"}, "hiv_tanda": {"Bubo", "Jengger"}}
	if err := s.Simpan(vid, "hiv", in, multi, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	e := s.Get(vid)
	if e.Fields["hiv_r1"] != "Reaktif" || len(e.Multi["hiv_tanda"]) != 2 || e.Fields["keluhan_utama"] != "" {
		t.Errorf("simpan HIV: %v %v", e.Fields, e.Multi)
	}
	if !rajal.HIVTerisi(e) {
		t.Error("HIVTerisi harus true")
	}
}
