package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

func TestPeriksaSimpanJenisKunjungan(t *testing.T) {
	c := katalog(t)
	for _, bagian := range []string{"hiv", "ghpr", "indera"} {
		for _, jenis := range []string{"Sehat", "CKG"} {
			g := c.PeriksaSimpan(loket.Kunjungan{Jenis: jenis}, bagian, map[string]string{}, nil)
			if g == nil || !strings.Contains(g.Pesan, "hanya untuk kunjungan sakit") {
				t.Errorf("%s pada kunjungan %s harus ditolak, dapat %+v", bagian, jenis, g)
			}
		}
		if g := c.PeriksaSimpan(loket.Kunjungan{Jenis: "Sakit"}, bagian, map[string]string{}, nil); g != nil {
			t.Errorf("%s kosong pada kunjungan sakit harus diterima, dapat %+v", bagian, g)
		}
	}
	// Bagian lain tidak terpengaruh jenis kunjungan.
	if g := c.PeriksaSimpan(loket.Kunjungan{Jenis: "Sehat"}, "sehat", map[string]string{}, nil); g != nil {
		t.Errorf("bagian sehat pada Kunjungan Sehat harus diterima, dapat %+v", g)
	}
}

func TestPeriksaSimpanGalatPerIsian(t *testing.T) {
	c := katalog(t)
	sakit := loket.Kunjungan{Jenis: "Sakit"}
	g := c.PeriksaSimpan(sakit, "ghpr", map[string]string{"ghpr_hewan": "Naga", "ghpr_tgl_gigitan": "bukan tanggal"}, nil)
	if g == nil || g.Err["ghpr_hewan"] == "" || g.Err["ghpr_tgl_gigitan"] == "" {
		t.Fatalf("GHPR dengan isian salah harus ditolak per isian, dapat %+v", g)
	}
	if !strings.Contains(g.Pesan, "belum disimpan") || strings.Contains(g.Pesan, "..") {
		t.Errorf("pesan tidak rapi: %q", g.Pesan)
	}
	g = c.PeriksaSimpan(sakit, "ghpr", map[string]string{"ghpr_hewan": "Monyet", "ghpr_tgl_gigitan": "2023-08-31T01:35"}, map[string][]string{"ghpr_lokasi_luka": {"Wajah"}})
	if g != nil {
		t.Errorf("GHPR benar harus diterima, dapat %+v", g)
	}
	// Peringatan lunak (isian wajib belum lengkap) tidak memblokir simpan.
	if g := c.PeriksaSimpan(sakit, "ghpr", map[string]string{"ghpr_hewan": "Monyet"}, nil); g != nil {
		t.Errorf("isian belum lengkap hanya peringatan lunak, dapat %+v", g)
	}
	g = c.PeriksaSimpan(sakit, "indera", map[string]string{"indera_tipe_ka": "Tuli semu", "indera_koreksi_axis_ka": "181"}, nil)
	if g == nil || g.Err["indera_tipe_ka"] == "" || g.Err["indera_koreksi_axis_ka"] == "" {
		t.Errorf("Indera dengan isian salah harus ditolak per isian, dapat %+v", g)
	}
}
