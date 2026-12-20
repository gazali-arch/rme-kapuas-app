package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func kodeTB(w []rajal.Peringatan) string {
	var s []string
	for _, x := range w {
		s = append(s, x.Kode)
	}
	return strings.Join(s, ",")
}

func TestDxTB(t *testing.T) {
	if !rajal.DxTB([]rajal.Dx{{Kode: "A15.0"}}) || !rajal.DxTB([]rajal.Dx{{Kode: "J06.9"}, {Kode: "A16.2"}}) || !rajal.DxTB([]rajal.Dx{{Kode: "A19.9"}}) {
		t.Error("A15 sampai A19 adalah tuberkulosis")
	}
	if rajal.DxTB([]rajal.Dx{{Kode: "A09"}, {Kode: "J18.9"}, {Kode: "A20.0"}}) {
		t.Error("kode bukan TB tidak boleh dianggap TB")
	}
}

func TestPeringatanTB(t *testing.T) {
	kosong := rajal.Encounter{Fields: map[string]string{}}
	if got := rajal.PeringatanTB(kosong); len(got) != 0 {
		t.Errorf("tanpa Dx TB dan tanpa isian TB tidak ada peringatan: %q", kodeTB(got))
	}
	e := rajal.Encounter{Fields: map[string]string{}, Dx: []rajal.Dx{{Kode: "A15.0"}}}
	if got := kodeTB(rajal.PeringatanTB(e)); got != "tb-bakteri,tb-hiv,tb-klasifikasi,tb-registrasi,tb-sitb" {
		t.Errorf("Dx TB tanpa isian = %q", got)
	}
	e.Fields = map[string]string{"tb_periksa": "TCM TB", "tb_hasil_tcm": "MTB terdeteksi, rifampisin resistan", "tb_hiv": "Hasil negatif dalam 2 bulan terakhir",
		"tb_klasifikasi": "Terkonfirmasi bakteriologis", "tb_sitb": "ya", "tb_riwayat": "Kambuh", "tb_lokasi": "TB paru"}
	if got := kodeTB(rajal.PeringatanTB(e)); got != "tb-rr" {
		t.Errorf("RR lengkap = %q", got)
	}
	e.Fields["tb_hasil_tcm"] = "MTB terdeteksi, rifampisin indeterminate"
	if got := kodeTB(rajal.PeringatanTB(e)); got != "tb-indet" {
		t.Errorf("indeterminate = %q", got)
	}
	e.Fields["tb_hasil_tcm"] = "MTB terdeteksi, rifampisin sensitif"
	if got := rajal.PeringatanTB(e); len(got) != 0 {
		t.Errorf("sensitif dan lengkap = %q", kodeTB(got))
	}
	// Terduga TB tanpa diagnosis: hanya pemeriksaan bakteriologis yang diingatkan.
	t2 := rajal.Encounter{Fields: map[string]string{"tb_g_batuk2m": "ya"}}
	if got := kodeTB(rajal.PeringatanTB(t2)); got != "tb-bakteri" {
		t.Errorf("terduga TB = %q", got)
	}
}

func TestKodeTB(t *testing.T) {
	c := katalog(t)
	if n := len(c.KodeTB()); n != 22+11 {
		t.Errorf("isian TB = %d", n)
	}
	if n := rajal.GejalaUtamaTB(map[string]string{"tb_g_batuk2m": "ya", "tb_g_dahak": "ya", "tb_g_demam": "ya"}); n != 2 {
		t.Errorf("gejala utama = %d, want 2 (demam bukan gejala utama)", n)
	}
}
