package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestOpsiRujukan(t *testing.T) {
	c := katalog(t)
	for isian, n := range map[string]int{rajal.FRujukJenis: 6, rajal.FRujukPrioritas: 4, rajal.FRujukKelompok: 24, rajal.FRujukTransport: 6} {
		if got := len(c.OpsiRujukan(isian)); got != n {
			t.Errorf("pilihan %s = %d, want %d", isian, got, n)
		}
	}
	// Kode TK000562 adalah judul daftar kelompok layanan, bukan pilihan.
	for _, o := range c.OpsiRujukan(rajal.FRujukKelompok) {
		if o == "" || o == "Kelompok Layanan" || strings.HasPrefix(o, "Kelompok Layanan ") {
			t.Errorf("pilihan kelompok layanan %q belum dirapikan", o)
		}
	}
	cek := []struct{ isian, pilihan, kode string }{
		{rajal.FRujukJenis, "Rujukan Rawat Jalan", "737492002"}, {rajal.FRujukJenis, "Rujukan Rawat Inap", "737481003"},
		{rajal.FRujukJenis, "Rujukan Rawat Darurat", "385868005"}, {rajal.FRujukJenis, "Rujukan Maternal", "409014006"},
		{rajal.FRujukJenis, "Rujukan Neonatal", "408989004"}, {rajal.FRujukJenis, "Rujukan Non Medis", "rujukan-non-medis"},
		{rajal.FRujukPrioritas, "Rutin", "routine"}, {rajal.FRujukPrioritas, "Darurat", "stat"},
		{rajal.FRujukKelompok, "Jantung dan Pembuluh Darah", "TK000563"}, {rajal.FRujukKelompok, "Rehabilitasi", "TK000586"},
		{rajal.FRujukTransport, "Ambulans", "49122002"}, {rajal.FRujukTransport, "Lain-lain", "74964007"},
	}
	for _, x := range cek {
		if k, ok := c.KodeRujukanDariPilihan(x.isian, x.pilihan); !ok || k.Kode != x.kode {
			t.Errorf("%s %q = %+v (ok=%v), want %s", x.isian, x.pilihan, k, ok, x.kode)
		}
	}
	if _, ok := c.KodeRujukanDariPilihan(rajal.FRujukKelompok, "Kelompok Layanan"); ok {
		t.Error("judul daftar kelompok layanan tidak boleh menjadi pilihan")
	}
	// Rencana rawat diturunkan dari jenis rujukan; rujukan non medis tidak punya rencana rawat.
	rencana := map[string]string{"Rujukan Rawat Jalan": "736271009", "Rujukan Rawat Inap": "736353004", "Rujukan Rawat Darurat": "TK000068",
		"Rujukan Maternal": "773430001", "Rujukan Neonatal": "736282001"}
	for _, j := range c.OpsiRujukan(rajal.FRujukJenis) {
		k, ok := c.RencanaRujukan(j)
		if want, ada := rencana[j]; ada && (!ok || k.Kode != want) {
			t.Errorf("rencana rawat %q = %+v (ok=%v), want %s", j, k, ok, want)
		}
		if _, ada := rencana[j]; !ada && ok {
			t.Errorf("%q tidak boleh punya rencana rawat", j)
		}
	}
}

func TestValidasiDanPeringatanRujukan(t *testing.T) {
	c := katalog(t)
	if g := c.ValidasiRujukan(map[string]string{rajal.FRujukJenis: "Rujukan Rawat Jalan", rajal.FRujukAlasan: strings.Repeat("a", 300)}); len(g) != 0 {
		t.Errorf("isian valid bergalat: %v", g)
	}
	g := c.ValidasiRujukan(map[string]string{rajal.FRujukJenis: "Rujukan Gaib", rajal.FRujukPrioritas: "Biasa", rajal.FRujukAlasan: strings.Repeat("a", 301)})
	for _, k := range []string{rajal.FRujukJenis, rajal.FRujukPrioritas, rajal.FRujukAlasan} {
		if g[k] == "" {
			t.Errorf("galat %s tidak muncul: %v", k, g)
		}
	}
	kode := func(f map[string]string) string {
		var s []string
		for _, w := range c.PeringatanRujukan(rajal.Encounter{Fields: f}) {
			s = append(s, w.Kode)
		}
		return strings.Join(s, ",")
	}
	if got := kode(map[string]string{"rtl": "Pulang dengan obat"}); got != "" {
		t.Errorf("tanpa rujukan = %q", got)
	}
	if got := kode(map[string]string{"rtl": "Rujuk ke FKRTL"}); got != "rujuk-jenis,rujuk-alasan" {
		t.Errorf("rujukan kosong = %q", got)
	}
	if got := kode(map[string]string{"cara_keluar": "Rujuk"}); got != "rujuk-jenis,rujuk-alasan" {
		t.Errorf("cara keluar rujuk = %q", got)
	}
	lengkap := map[string]string{"rtl": "Rujuk ke FKRTL", rajal.FRujukJenis: "Rujukan Rawat Jalan", rajal.FRujukAlasan: "Perlu pemeriksaan lanjutan"}
	if got := kode(lengkap); got != "" {
		t.Errorf("rujukan lengkap = %q", got)
	}
	tak := map[string]string{"rtl": "Rujuk ke rawat inap", rajal.FRujukJenis: "Rujukan Rawat Jalan", rajal.FRujukAlasan: "x"}
	if got := kode(tak); got != "rujuk-jenis-rtl" {
		t.Errorf("rawat inap dengan jenis rawat jalan = %q", got)
	}
}

func TestSimpanAkhirIsianRujukan(t *testing.T) {
	lk, s := stores(t)
	const vid = "V-0002"
	if err := lk.UbahStatus(vid, "DIPERIKSA", audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	in := map[string]string{"rtl": "Rujuk ke FKRTL", "tujuan_rujuk": "RSUD Contoh", rajal.FRujukJenis: "Rujukan Rawat Jalan", rajal.FRujukTransport: "Ambulans",
		rajal.FRujukAlasan: "Perlu pemeriksaan lanjutan", "bukan_isian": "x"}
	if err := s.Simpan(vid, "akhir", in, nil, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	f := s.Get(vid).Fields
	if f[rajal.FRujukJenis] != "Rujukan Rawat Jalan" || f[rajal.FRujukTransport] != "Ambulans" || f["tujuan_rujuk"] != "RSUD Contoh" {
		t.Errorf("isian rujukan tidak tersimpan: %v", f)
	}
	if _, ada := f["bukan_isian"]; ada {
		t.Error("isian di luar daftar putih tersimpan")
	}
}
