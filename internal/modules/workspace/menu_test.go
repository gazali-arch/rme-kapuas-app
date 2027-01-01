package workspace

import "testing"

func namaGrup(gs []Grup) map[string]bool {
	m := map[string]bool{}
	for _, g := range gs {
		m[g.Slug] = true
	}
	return m
}

func adaUbin(gs []Grup, href string) bool {
	for _, g := range gs {
		for _, u := range g.Ubin {
			if u.Href == href {
				return true
			}
		}
	}
	return false
}

// Loket tidak boleh melihat grup klinis, penunjang, laporan, atau admin.
func TestMenuAtasLoketHanyaLoket(t *testing.T) {
	g := namaGrup(MenuAtas("loket_kasir"))
	if !g["loket"] {
		t.Fatal("loket harus melihat grup Loket")
	}
	for _, dilarang := range []string{"pelayanan", "penunjang", "laporan", "admin"} {
		if g[dilarang] {
			t.Errorf("loket tidak boleh melihat grup %s", dilarang)
		}
	}
}

func TestMenuAtasPerPeran(t *testing.T) {
	cases := []struct {
		peran  string
		ada    []string
		tidak  []string
		ubinOk []string
	}{
		{"dokter", []string{"pelayanan"}, []string{"loket", "penunjang", "admin", "laporan"}, []string{"/rme/poli", "/rme/igd"}},
		{"apoteker_unit", []string{"penunjang"}, []string{"loket", "pelayanan", "admin"}, []string{"/rme/apotek"}},
		{"lab_analyst", []string{"penunjang"}, []string{"loket", "pelayanan"}, []string{"/rme/lab"}},
		{"kapus", []string{"laporan", "admin"}, []string{"loket", "pelayanan", "penunjang"}, []string{"/rme/dasbor"}},
		{"admin_puskesmas", []string{"laporan", "admin"}, []string{"loket", "pelayanan"}, []string{"/rme/admin/akun"}},
		{"nakes_pustu", []string{"pelayanan"}, []string{"loket", "penunjang", "admin", "laporan"}, []string{"/rme/pustu"}},
		{"kader_posyandu", []string{"pelayanan"}, []string{"loket", "penunjang", "admin", "laporan"}, []string{"/rme/posyandu"}},
		{"dinkes_bidang", []string{"laporan"}, []string{"loket", "pelayanan", "admin"}, []string{"/rme/laporan/pmk", "/rme/laporan/klaster"}},
	}
	for _, c := range cases {
		gs := MenuAtas(c.peran)
		g := namaGrup(gs)
		for _, s := range c.ada {
			if !g[s] {
				t.Errorf("%s: grup %s seharusnya tampil", c.peran, s)
			}
		}
		for _, s := range c.tidak {
			if g[s] {
				t.Errorf("%s: grup %s seharusnya tersembunyi", c.peran, s)
			}
		}
		for _, h := range c.ubinOk {
			if !adaUbin(gs, h) {
				t.Errorf("%s: ubin %s seharusnya tampil", c.peran, h)
			}
		}
	}
}

// Kasir hanya tampil bagi peran dengan izin kasir; semua peran loket_kasir memilikinya pada prototipe.
func TestMenuAtasPeranTakDikenalKosong(t *testing.T) {
	if gs := MenuAtas("peran_tak_dikenal"); len(gs) != 0 {
		t.Errorf("peran tak dikenal tidak boleh melihat menu, dapat %d grup", len(gs))
	}
}

func TestMenuAtasTanpaSesiPratinjauSemua(t *testing.T) {
	if len(MenuAtas("")) != len(urutanGrup) {
		t.Error("tanpa sesi harus menampilkan semua grup sebagai pratinjau")
	}
}

func TestBolehIzin(t *testing.T) {
	if !Boleh("dokter", "kinerja.mandiri") || Boleh("kapus", "kinerja.mandiri") || !Boleh("", "apa-saja") {
		t.Error("Boleh tidak sesuai matriks izin")
	}
}

// Seluruh submenu Administrasi (dahulu sidebar) harus ada pada panel grup Admin, dikelompokkan per bagian.
func TestMenuAdminMemuatSemuaSubmenu(t *testing.T) {
	gs := MenuAtas("admin_puskesmas")
	if adaUbin(MenuAtas("kapus"), "/rme/admin/kredensial") {
		t.Error("ubin Akun bridging hanya untuk Admin Puskesmas (AGENTS 14)")
	}
	for _, h := range []string{"jadwal", "fitur", "pegawai", "akun", "ruang", "diagnosa", "tindakan", "obat", "wilayah", "puskesmas", "lainnya", "bridging", "kredensial", "koneksi", "jejak"} {
		if !adaUbin(gs, "/rme/admin/"+h) {
			t.Errorf("ubin /rme/admin/%s hilang dari grup Admin", h)
		}
	}
	for _, g := range gs {
		if g.Slug != "admin" {
			continue
		}
		for _, u := range g.Ubin {
			if u.Bagian == "" {
				t.Errorf("ubin %s tanpa bagian", u.Nama)
			}
		}
	}
}

// Nakes Pustu tidak melihat UGD/Ranap/PONED maupun Rawat Jalan Puskesmas; dokter tidak melihat ubin Pustu.
func TestMenuAtasPustuTerpisah(t *testing.T) {
	if gs := MenuAtas("nakes_pustu"); adaUbin(gs, "/rme/igd") || adaUbin(gs, "/rme/poli") {
		t.Error("nakes_pustu tidak boleh melihat UGD atau Rawat Jalan Puskesmas")
	}
	if gs := MenuAtas("dokter"); adaUbin(gs, "/rme/pustu") {
		t.Error("dokter tidak boleh melihat ubin Pustu")
	}
}

// Kasir rawat inap hanya untuk peran dengan izin kasir; peran klinis, apotek, dan GFK tidak melihat ubinnya.
func TestMenuKasirRawatInapHanyaKasir(t *testing.T) {
	const href = "/rme/loket/kasir/ranap"
	if !adaUbin(MenuAtas("loket_kasir"), href) {
		t.Error("loket_kasir harus melihat ubin Kasir rawat inap")
	}
	for _, peran := range []string{"dokter", "perawat", "bidan", "apoteker_unit", "kapus", "gfk", "dinkes_bidang"} {
		if adaUbin(MenuAtas(peran), href) {
			t.Errorf("%s tidak boleh melihat ubin Kasir rawat inap", peran)
		}
	}
}
