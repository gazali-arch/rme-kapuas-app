package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestKatalogGHPR(t *testing.T) {
	c := katalog(t)
	if n := len(c.GHPR.Kode); n != 40 {
		t.Errorf("kode GHPR = %d, mau 40", n)
	}
	if n, m := len(c.KodeGHPRTunggal()), len(c.KodeGHPRGanda()); n != 20 || m != 3 {
		t.Errorf("isian GHPR tunggal %d ganda %d, mau 20 dan 3", n, m)
	}
	// Kode hanya dari Postman 46.
	cek := []struct{ kel, label, kode string }{
		{"hewan", "Monyet", "54121002"},
		{"kategori_luka", "Kategori 3", "TK000120"},
		{"kategori_waktu_cuci", "Kurang dari 12 jam", "TK000124"},
		{"lokasi_luka", "Wajah", "89545001"},
		{"lokasi_luka", "Lengan bawah", "14975008"},
		{"var_lokasi", "Lengan atas kiri", "LUA"},
		{"var_lokasi", "Lengan atas kanan", "RUA"},
		{"var_vaksin", "VERORAB (Wistar Strain Pm-1503-3M 3,25 IU serbuk injeksi)", "93001589"},
	}
	for _, x := range cek {
		if p, ok := c.KodeGHPRDari(x.kel, x.label); !ok || p.Kode != x.kode {
			t.Errorf("%s/%s = %+v %v, mau kode %s", x.kel, x.label, p, ok, x.kode)
		}
	}
	// Pilihan tanpa kode resmi tidak boleh ditebak: kode kosong dan ditandai perlu konfirmasi.
	for _, x := range [][2]string{{"hewan", "Anjing"}, {"hewan", "Kucing"}, {"kategori_luka", "Kategori 1"}, {"kategori_luka", "Kategori 2"}, {"var_vaksin", "Vaksin lain"}} {
		p, ok := c.KodeGHPRDari(x[0], x[1])
		if !ok || p.Kode != "" || p.Sistem != "" || !strings.Contains(p.Sumber, "perlu konfirmasi") {
			t.Errorf("%v harus tanpa kode dan perlu konfirmasi: %+v %v", x, p, ok)
		}
	}
}

func TestValidasiGHPR(t *testing.T) {
	c := katalog(t)
	cek := []struct {
		nama  string
		f     map[string]string
		multi map[string][]string
		galat string
	}{
		{"kosong", map[string]string{}, nil, ""},
		{"lengkap", map[string]string{"ghpr_hewan": "Monyet", "ghpr_tgl_gigitan": "2023-08-31T01:35", "ghpr_cuci_mandiri_tgl": "2023-08-31T05:50", "ghpr_var": "Ya", "ghpr_var_ke": "VAR ke-1 (Hari 0)", "ghpr_var_lot": "202009007", "ghpr_var_kadaluarsa": "2025-07-01"},
			map[string][]string{"ghpr_lokasi_luka": {"Wajah"}, "ghpr_var_lokasi": {"Lengan atas kiri", "Lengan atas kanan"}}, ""},
		{"hewan asing", map[string]string{"ghpr_hewan": "Naga"}, nil, "ghpr_hewan"},
		{"lokasi asing", nil, map[string][]string{"ghpr_lokasi_luka": {"Kaki"}}, "ghpr_lokasi_luka"},
		{"tanggal salah", map[string]string{"ghpr_riwayat_gigitan_tgl": "31-08-2023"}, nil, "ghpr_riwayat_gigitan_tgl"},
		{"tanggal tidak ada", map[string]string{"ghpr_var_kadaluarsa": "2023-02-30", "ghpr_var": "Ya"}, nil, "ghpr_var_kadaluarsa"},
		{"jam salah", map[string]string{"ghpr_tgl_gigitan": "2023-08-31 01:35"}, nil, "ghpr_tgl_gigitan"},
		{"cuci sebelum gigitan", map[string]string{"ghpr_tgl_gigitan": "2023-08-31T08:00", "ghpr_cuci_mandiri_tgl": "2023-08-31T07:00"}, nil, "ghpr_cuci_mandiri_tgl"},
		{"kematian sebelum gigitan", map[string]string{"ghpr_tgl_gigitan": "2023-08-31T08:00", "ghpr_waktu_kematian": "2023-08-30T07:00"}, nil, "ghpr_waktu_kematian"},
		{"VAR ke tanpa VAR", map[string]string{"ghpr_var_ke": "VAR ke-2 (Hari 7)"}, nil, "ghpr_var_ke"},
		{"lot tanpa VAR", map[string]string{"ghpr_var_lot": "A1", "ghpr_var": "Tidak"}, nil, "ghpr_var_lot"},
		{"lokasi suntik tanpa VAR", nil, map[string][]string{"ghpr_var_lokasi": {"Lengan atas kiri"}}, "ghpr_var_lokasi"},
		{"lot kepanjangan", map[string]string{"ghpr_var": "Ya", "ghpr_var_lot": strings.Repeat("a", 41)}, nil, "ghpr_var_lot"},
		{"alamat kepanjangan", map[string]string{"ghpr_alamat_kejadian": strings.Repeat("é", 201)}, nil, "ghpr_alamat_kejadian"},
		{"alamat 200 rune", map[string]string{"ghpr_alamat_kejadian": strings.Repeat("é", 200)}, nil, ""},
	}
	for _, x := range cek {
		g := c.ValidasiGHPR(x.f, x.multi)
		switch {
		case x.galat == "" && len(g) != 0:
			t.Errorf("%s: galat tak terduga %v", x.nama, g)
		case x.galat != "" && g[x.galat] == "":
			t.Errorf("%s: galat %s tidak muncul (%v)", x.nama, x.galat, g)
		}
	}
}

func TestPeringatanGHPR(t *testing.T) {
	c := katalog(t)
	kode := func(e rajal.Encounter) string {
		var s []string
		for _, w := range c.PeringatanGHPR(e) {
			s = append(s, w.Kode)
		}
		return strings.Join(s, ",")
	}
	if got := kode(rajal.Encounter{Fields: map[string]string{}}); got != "" {
		t.Errorf("tanpa isian GHPR = %q", got)
	}
	e := rajal.Encounter{Fields: map[string]string{"ghpr_provokasi": "Tidak"}}
	if got := kode(e); got != "ghpr-hewan,ghpr-tgl,ghpr-lokasi,ghpr-kategori,ghpr-cuci,ghpr-var-sar,ghpr-dx" {
		t.Errorf("baru mulai = %q", got)
	}
	e = rajal.Encounter{
		Fields: map[string]string{"ghpr_hewan": "Monyet", "ghpr_tgl_gigitan": "2023-08-31T01:35", "ghpr_kategori_luka": "Kategori 3", "ghpr_cuci_faskes": "Ya", "ghpr_var": "Ya"},
		Multi:  map[string][]string{"ghpr_lokasi_luka": {"Wajah"}},
		Dx:     []rajal.Dx{{Kode: "Z20.3"}},
	}
	if got := kode(e); got != "ghpr-var-ke" {
		t.Errorf("VAR tanpa urutan = %q", got)
	}
	e.Fields["ghpr_var_ke"] = "VAR ke-1 (Hari 0)"
	if got := kode(e); got != "" {
		t.Errorf("lengkap = %q", got)
	}
	// Kategori 3 tidak memicu saran SAR: indikasi tidak tertulis di sumber.
	e.Fields["ghpr_kategori_luka"] = "Kategori 3"
	e.Fields["ghpr_sar"] = ""
	if got := kode(e); got != "" {
		t.Errorf("kategori 3 tanpa SAR = %q, tidak boleh ada saran indikasi", got)
	}
}

func TestSimpanGHPR(t *testing.T) {
	_, s := stores(t)
	const vid = "V-0001"
	in := map[string]string{"ghpr_hewan": "Monyet", "ghpr_tgl_gigitan": "2023-08-31T01:35", "keluhan_utama": "tidak boleh masuk"}
	multi := map[string][]string{"ghpr_lokasi_luka": {"Wajah", "Lengan bawah"}, "hiv_populasi": {"tidak boleh masuk"}}
	if err := s.Simpan(vid, "ghpr", in, multi, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	e := s.Get(vid)
	if e.Fields["ghpr_hewan"] != "Monyet" || len(e.Multi["ghpr_lokasi_luka"]) != 2 || e.Fields["keluhan_utama"] != "" || len(e.Multi["hiv_populasi"]) != 0 {
		t.Errorf("simpan GHPR: %v %v", e.Fields, e.Multi)
	}
	if !rajal.GHPRTerisi(e) {
		t.Error("GHPRTerisi harus true")
	}
	if rajal.GHPRTerisi(rajal.Encounter{Fields: map[string]string{"ghpr_hewan": "  "}}) {
		t.Error("isian spasi saja tidak dihitung terisi")
	}
}
