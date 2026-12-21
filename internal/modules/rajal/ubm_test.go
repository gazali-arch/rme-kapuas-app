package rajal_test

import (
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestKatalogUBM(t *testing.T) {
	c := katalog(t)
	if n := len(c.UBM.Kode); n != 126 {
		t.Errorf("kode UBM = %d, mau 126", n)
	}
	if n := len(c.UBM.Bagian); n != 5 {
		t.Errorf("bagian UBM = %d, mau 5", n)
	}
	if n, m := len(c.KodeUBMTunggal()), len(c.KodeUBMGanda()); n+m != 36 || m != 12 {
		t.Errorf("isian UBM tunggal %d + ganda %d, mau 24 + 12", n, m)
	}
	for _, k := range append(c.KodeUBMTunggal(), c.KodeUBMGanda()...) {
		if !strings.HasPrefix(k, "ubm_") {
			t.Errorf("isian %q tanpa awalan ubm_", k)
		}
	}
	x, ok := c.KodeUBMDari("obat", "Varenicline")
	if !ok || x.Sistem == "" || x.Kode == "" || x.Lampiran == 0 {
		t.Errorf("kode Varenicline = %+v %v", x, ok)
	}
	if _, ok := c.KodeUBMDari("obat", "Parasetamol"); ok {
		t.Error("obat asing tidak boleh berkode")
	}
	ada := false
	for _, l := range rajal.LayananSehat {
		ada = ada || l.Nilai == rajal.SubLayananUBM
	}
	if !ada {
		t.Error("UBM tidak ada di daftar layanan sehat")
	}
}

func TestInterpretasiUBM(t *testing.T) {
	c := katalog(t)
	cek := []struct {
		param, nilai, kode string
	}{
		{"fagerstrom", "3", "L"}, {"fagerstrom", "4", "1255665007"}, {"fagerstrom", "6", "1255665007"}, {"fagerstrom", "7", "H"},
		{"co", "6", "8392000"}, {"co", "7", "230060001"}, {"co", "10", "230060001"}, {"co", "11", "77176002"},
		{"co", "20", "77176002"}, {"co", "21", "230063004"},
		{"pennstate", "3", "TK000062"}, {"pennstate", "4", "L"}, {"pennstate", "8", "L"}, {"pennstate", "9", "1255665007"},
		{"pennstate", "12", "1255665007"}, {"pennstate", "13", "H"},
	}
	for _, x := range cek {
		h := c.InterpretasiUBM(map[string]string{"ubm_" + x.param: x.nilai})
		if len(h) != 1 || h[0].Kode != x.kode {
			t.Errorf("%s %s = %+v, mau %s", x.param, x.nilai, h, x.kode)
		}
	}
	if h := c.InterpretasiUBM(map[string]string{"ubm_co": "abc"}); len(h) != 0 {
		t.Errorf("nilai bukan angka diberi interpretasi: %v", h)
	}
}

func TestValidasiUBM(t *testing.T) {
	c := katalog(t)
	hari := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	cek := []struct {
		nama  string
		f     map[string]string
		galat string
	}{
		{"kosong", map[string]string{}, ""},
		{"fagerstrom sah", map[string]string{"ubm_jenis_rokok": "Rokok konvensional", "ubm_fagerstrom": "10"}, ""},
		{"fagerstrom 11", map[string]string{"ubm_fagerstrom": "11"}, "ubm_fagerstrom"},
		{"batang bukan angka", map[string]string{"ubm_batang": "sebungkus"}, "ubm_batang"},
		{"pilihan asing", map[string]string{"ubm_kesiapan": "Ragu"}, "ubm_kesiapan"},
		{"pilihan tetap", map[string]string{"ubm_terapi": "Konseling saja"}, ""},
		{"rencana hari ini", map[string]string{"ubm_tgl_rencana": "2026-03-10"}, ""},
		{"rencana 2 tahun lagi", map[string]string{"ubm_tgl_rencana": "2028-03-10"}, "ubm_tgl_rencana"},
		{"mulai berhenti besok", map[string]string{"ubm_tgl_mulai_berhenti": "2026-03-11"}, "ubm_tgl_mulai_berhenti"},
		{"tanggal salah", map[string]string{"ubm_tgl_rencana": "10/03/2026"}, "ubm_tgl_rencana"},
		{"fagerstrom rokok elektronik", map[string]string{"ubm_jenis_rokok": "Rokok elektronik", "ubm_fagerstrom": "5"}, "ubm_fagerstrom"},
		{"penn-state rokok konvensional", map[string]string{"ubm_jenis_rokok": "Rokok konvensional", "ubm_pennstate": "5"}, "ubm_pennstate"},
	}
	for _, x := range cek {
		g := c.ValidasiUBM(x.f, hari)
		switch {
		case x.galat == "" && len(g) != 0:
			t.Errorf("%s: galat tak terduga %v", x.nama, g)
		case x.galat != "" && g[x.galat] == "":
			t.Errorf("%s: galat %s tidak muncul (%v)", x.nama, x.galat, g)
		}
	}
	if g := c.ValidasiSehat(map[string]string{"ubm_fagerstrom": "11"}, []string{rajal.SubLayananUBM}, hari); g["ubm_fagerstrom"] == "" {
		t.Error("ValidasiSehat tidak memuat galat UBM")
	}
	if g := c.ValidasiSehat(map[string]string{"ubm_fagerstrom": "11"}, []string{"kb"}, hari); g["ubm_fagerstrom"] != "" {
		t.Error("galat UBM muncul padahal layanan UBM tidak dipilih")
	}
}

func TestPeringatanUBM(t *testing.T) {
	c := katalog(t)
	kode := func(f map[string]string, multi map[string][]string) string {
		m := map[string][]string{"layanan": {rajal.SubLayananUBM}}
		for k, v := range multi {
			m[k] = v
		}
		var s []string
		for _, w := range c.PeringatanUBM(rajal.Encounter{Fields: f, Multi: m}) {
			s = append(s, w.Kode)
		}
		return strings.Join(s, ",")
	}
	lengkap := map[string]string{"ubm_jenis_rokok": "Rokok konvensional", "ubm_kesiapan": "Persiapan", "ubm_motivasi": "Berencana berhenti dalam 30 hari ke depan"}
	if got := kode(lengkap, nil); got != "" {
		t.Errorf("lengkap = %q", got)
	}
	if got := kode(map[string]string{}, nil); got != "ubm-awal" {
		t.Errorf("kosong = %q", got)
	}
	if got := kode(lengkap, map[string][]string{"ubm_gejala_tb": {"Batuk lebih dari 2 minggu"}}); got != "ubm-tb" {
		t.Errorf("gejala TB = %q", got)
	}
	f := map[string]string{"ubm_terapi": "Konseling dan farmakoterapi"}
	for k, v := range lengkap {
		f[k] = v
	}
	if got := kode(f, nil); got != "ubm-obat" {
		t.Errorf("farmakoterapi tanpa obat = %q", got)
	}
	if got := kode(f, map[string][]string{"ubm_obat_anjuran": {"Varenicline"}}); got != "" {
		t.Errorf("farmakoterapi dengan obat = %q", got)
	}
	if got := kode(lengkap, map[string][]string{"ubm_obat_anjuran": {"Parasetamol"}}); got != "ubm-asing-obat_anjuran" {
		t.Errorf("obat asing = %q", got)
	}
	if w := c.PeringatanUBM(rajal.Encounter{Fields: map[string]string{}, Multi: map[string][]string{"layanan": {"kb"}}}); len(w) != 0 {
		t.Errorf("layanan lain mendapat peringatan UBM: %v", w)
	}
}

func TestSimpanUBM(t *testing.T) {
	lk, s := stores(t)
	const vid = "V-0002"
	if err := lk.UbahStatus(vid, "DIPERIKSA", audit.Sebagai("perawat")); err != nil {
		t.Fatal(err)
	}
	in := map[string]string{"ubm_jenis_rokok": "Rokok konvensional", "ubm_fagerstrom": "5", "ubm_co": "12"}
	multi := map[string][]string{"layanan": {rajal.SubLayananUBM}, "ubm_alasan_mulai": {"x", "y"}, "ubm_obat_anjuran": {"NRT patch"}}
	if err := s.Simpan(vid, "sehat", in, multi, audit.Sebagai("perawat")); err != nil {
		t.Fatal(err)
	}
	e := s.Get(vid)
	if e.Fields["ubm_fagerstrom"] != "5" || e.Fields["ubm_co"] != "12" || len(e.Multi["ubm_alasan_mulai"]) != 2 || len(e.Multi["ubm_obat_anjuran"]) != 1 {
		t.Errorf("UBM tidak tersimpan: %v %v", e.Fields, e.Multi)
	}
}
