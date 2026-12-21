package rajal_test

import (
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestKatalogSMPK(t *testing.T) {
	c := katalog(t)
	if n := len(c.SMPK.Kode); n != 107 {
		t.Errorf("kode SMPK = %d, mau 107 (74 CSV + 9 kelompok ICD-MM + 24 subkelompok ICD-PM)", n)
	}
	if n := len(c.SMPK.Bagian); n != 9 {
		t.Errorf("bagian SMPK = %d, mau 9", n)
	}
	if n, m := len(c.KodeSMPKTunggal()), len(c.KodeSMPKGanda()); n != 72 || m != 1 {
		t.Errorf("isian SMPK tunggal %d ganda %d, mau 72 dan 1", n, m)
	}
	x, ok := c.KodeSMPKDari("cara_mati", "Sakit biasa/tua")
	if !ok || x.Kode != "39104002" || x.PenyebabLuar {
		t.Errorf("cara mati sakit = %+v %v", x, ok)
	}
	if x, ok := c.KodeSMPKDari("cara_mati", "Bunuh diri"); !ok || x.Kode != "" || !x.PenyebabLuar {
		t.Errorf("bunuh diri harus tanpa kode (perlu konfirmasi) dan penyebab luar: %+v", x)
	}
	if x, ok := c.KodeSMPKDari("kondisi_ibu", "M5 Tidak ada kondisi ibu yang teridentifikasi"); !ok || x.Kode != "M5" {
		t.Errorf("ICD-PM M5 = %+v %v", x, ok)
	}
	for _, k := range c.KodeSMPKTunggal() {
		if !strings.HasPrefix(k, "smpk_") {
			t.Errorf("isian %q tanpa awalan smpk_", k)
		}
	}
}

func TestUsiaMeninggal(t *testing.T) {
	lahir := time.Date(2025, 3, 15, 10, 0, 0, 0, time.UTC)
	cek := []struct {
		mati   time.Time
		n      int
		satuan string
	}{
		{time.Date(2025, 3, 15, 15, 59, 0, 0, time.UTC), 5, "h"},
		{time.Date(2025, 3, 16, 9, 59, 0, 0, time.UTC), 23, "h"},
		{time.Date(2025, 3, 16, 10, 0, 0, 0, time.UTC), 1, "d"},
		{time.Date(2025, 3, 22, 16, 0, 0, 0, time.UTC), 7, "d"},
		{time.Date(2025, 4, 15, 9, 0, 0, 0, time.UTC), 30, "d"},
		{time.Date(2025, 4, 15, 10, 0, 0, 0, time.UTC), 1, "mo"},
		{time.Date(2025, 5, 29, 0, 0, 0, 0, time.UTC), 2, "mo"},
		{time.Date(2026, 3, 14, 0, 0, 0, 0, time.UTC), 11, "mo"},
		{time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC), 1, "a"},
		{time.Date(2070, 3, 15, 10, 0, 0, 0, time.UTC), 45, "a"},
	}
	for _, x := range cek {
		n, s, ok := rajal.UsiaMeninggal(lahir, x.mati)
		if !ok || n != x.n || s != x.satuan {
			t.Errorf("UsiaMeninggal(%v) = %d %s %v, mau %d %s", x.mati, n, s, ok, x.n, x.satuan)
		}
	}
	if _, _, ok := rajal.UsiaMeninggal(time.Time{}, lahir); ok {
		t.Error("tanggal lahir kosong harus ok=false")
	}
	if _, _, ok := rajal.UsiaMeninggal(lahir, lahir.Add(-time.Hour)); ok {
		t.Error("meninggal sebelum lahir harus ok=false")
	}
}

func TestValidasiSMPK(t *testing.T) {
	c := katalog(t)
	hari := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	cek := []struct {
		nama  string
		f     map[string]string
		galat string
	}{
		{"kosong", map[string]string{}, ""},
		{"lengkap", map[string]string{"smpk_waktu_meninggal": "2026-03-10T08:00", "smpk_a_teks": "Peritonitis akut", "smpk_a_icd": "K65.0", "smpk_a_interval": "2", "smpk_a_satuan": "Hari"}, ""},
		{"meninggal besok", map[string]string{"smpk_waktu_meninggal": "2026-03-11T00:10"}, "smpk_waktu_meninggal"},
		{"waktu salah", map[string]string{"smpk_waktu_meninggal": "10/03/2026"}, "smpk_waktu_meninggal"},
		{"icd asing", map[string]string{"smpk_a_icd": "ZZZ.9"}, "smpk_a_icd"},
		{"interval tanpa satuan", map[string]string{"smpk_b_interval": "3"}, "smpk_b_satuan"},
		{"satuan tanpa interval", map[string]string{"smpk_lain1_satuan": "Bulan"}, "smpk_lain1_interval"},
		{"interval bukan angka", map[string]string{"smpk_a_interval": "dua", "smpk_a_satuan": "Hari"}, "smpk_a_interval"},
		{"cara mati asing", map[string]string{"smpk_cara_mati": "Tenggelam"}, "smpk_cara_mati"},
		{"teks terlalu panjang", map[string]string{"smpk_a_teks": strings.Repeat("a", 201)}, "smpk_a_teks"},
		{"kejadian sesudah meninggal", map[string]string{"smpk_waktu_meninggal": "2026-03-05T08:00", "smpk_tgl_kejadian": "2026-03-06"}, "smpk_tgl_kejadian"},
		{"lahir sesudah meninggal", map[string]string{"smpk_waktu_meninggal": "2026-03-05T08:00", "smpk_waktu_lahir": "2026-03-05T09:00"}, "smpk_waktu_lahir"},
		{"tanggal operasi tanpa operasi", map[string]string{"smpk_tgl_operasi": "2026-03-01", "smpk_operasi": "Tidak"}, "smpk_tgl_operasi"},
		{"berat lahir 50", map[string]string{"smpk_berat_lahir": "50"}, "smpk_berat_lahir"},
	}
	for _, x := range cek {
		g := c.ValidasiSMPK(x.f, hari)
		switch {
		case x.galat == "" && len(g) != 0:
			t.Errorf("%s: galat tak terduga %v", x.nama, g)
		case x.galat != "" && g[x.galat] == "":
			t.Errorf("%s: galat %s tidak muncul (%v)", x.nama, x.galat, g)
		}
	}
}

func TestPeringatanSMPK(t *testing.T) {
	c := katalog(t)
	hari := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	dewasaL := loket.Pasien{JK: "L", TglLahir: time.Date(1960, 1, 1, 0, 0, 0, 0, time.UTC)}
	kode := func(p loket.Pasien, f map[string]string, multi map[string][]string) string {
		f["cara_keluar"] = rajal.CaraKeluarMeninggal
		var s []string
		for _, w := range c.PeringatanSMPK(rajal.Encounter{Fields: f, Multi: multi}, p, hari) {
			s = append(s, w.Kode)
		}
		return strings.Join(s, ",")
	}
	dasar := map[string][]string{"smpk_dasar_diagnosis": {"Rekam medis"}}
	lengkap := func() map[string]string {
		return map[string]string{"smpk_waktu_meninggal": "2026-03-10T08:00", "smpk_cara_mati": "Sakit biasa/tua", "smpk_a_teks": "Peritonitis akut", "smpk_a_icd": "K65.0"}
	}
	if got := kode(dewasaL, lengkap(), dasar); got != "" {
		t.Errorf("lengkap = %q", got)
	}
	if got := kode(dewasaL, map[string]string{}, nil); got != "smpk-waktu,smpk-cara,smpk-a,smpk-dasar" {
		t.Errorf("kosong = %q", got)
	}
	f := lengkap()
	f["smpk_b_teks"], f["smpk_d_teks"] = "Perforasi usus", "Demam tifoid"
	if got := kode(dewasaL, f, dasar); got != "smpk-icd-b,smpk-icd-d,smpk-urutan" {
		t.Errorf("tanpa ICD dan berlubang = %q", got)
	}
	f = lengkap()
	f["smpk_cara_mati"] = "Kecelakaan (lalu lintas, jatuh, kerja, keracunan)"
	if got := kode(dewasaL, f, dasar); got != "smpk-eksternal" {
		t.Errorf("kecelakaan tanpa uraian = %q", got)
	}
	f["smpk_uraian_kejadian"], f["smpk_tempat_kejadian"] = "Tertabrak sepeda motor", "Tempat umum"
	if got := kode(dewasaL, f, dasar); got != "smpk-kode-tempat_kejadian" {
		t.Errorf("tempat tanpa kode SATUSEHAT = %q", got)
	}
	perempuan := loket.Pasien{JK: "P", TglLahir: time.Date(1996, 5, 1, 0, 0, 0, 0, time.UTC)}
	if got := kode(perempuan, lengkap(), dasar); got != "smpk-perempuan" {
		t.Errorf("perempuan 29 tahun = %q", got)
	}
	lansiaP := loket.Pasien{JK: "P", TglLahir: time.Date(1950, 5, 1, 0, 0, 0, 0, time.UTC)}
	if got := kode(lansiaP, lengkap(), dasar); got != "" {
		t.Errorf("perempuan 75 tahun = %q", got)
	}
	bayi := loket.Pasien{JK: "L", TglLahir: time.Date(2026, 3, 8, 0, 0, 0, 0, time.UTC)}
	if got := kode(bayi, lengkap(), dasar); got != "smpk-perinatal,mpdn-bayi" {
		t.Errorf("bayi 2 hari = %q", got)
	}
	if w := c.PeringatanSMPK(rajal.Encounter{Fields: map[string]string{"cara_keluar": "Pulang"}}, dewasaL, hari); len(w) != 0 {
		t.Errorf("cara keluar Pulang mendapat peringatan SMPK: %v", w)
	}
}

func TestSimpanSMPK(t *testing.T) {
	_, s := stores(t)
	const vid = "V-0001"
	in := map[string]string{"smpk_a_teks": "Peritonitis akut", "smpk_a_icd": "K65.0", "smpk_cara_mati": "Sakit biasa/tua", "keluhan_utama": "tidak boleh masuk"}
	multi := map[string][]string{"smpk_dasar_diagnosis": {"Rekam medis", "Autopsi klinis"}}
	if err := s.Simpan(vid, "smpk", in, multi, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	e := s.Get(vid)
	if e.Fields["smpk_a_icd"] != "K65.0" || len(e.Multi["smpk_dasar_diagnosis"]) != 2 {
		t.Errorf("SMPK tidak tersimpan: %v %v", e.Fields, e.Multi)
	}
	if e.Fields["keluhan_utama"] != "" {
		t.Error("bagian smpk tidak boleh mengubah isian di luar SMPK")
	}
}
