package rajal_test

import "testing"

func TestKodeRujukanSatusehat(t *testing.T) {
	c := katalog(t)
	for kel, n := range map[string]int{"jenis_permintaan_rujukan": 6, "transportasi_rujukan": 6, "kategori_rencana_rujukan": 5, "kelompok_layanan": 25} {
		if got := len(c.KodeRujukanKelompok(kel)); got != n {
			t.Errorf("kelompok %s = %d kode, want %d (Lampiran Rujukan)", kel, got, n)
		}
	}
	cek := map[string]string{"Ambulans Puskesmas": "49122002", "Ambulans desa": "49122002", "Perahu/klotok": "74964007"}
	for pilihan, kode := range cek {
		if x, ok := c.KodeTransportRujukan(pilihan); !ok || x.Kode != kode {
			t.Errorf("transport %q = %+v (ok=%v), want %s", pilihan, x, ok, kode)
		}
	}
	// Kendaraan keluarga bisa mobil atau motor, dan "Tidak dirujuk" bukan transportasi: tidak boleh ditebak.
	for _, p := range []string{"Kendaraan keluarga", "Tidak dirujuk"} {
		if _, ok := c.KodeTransportRujukan(p); ok {
			t.Errorf("%q tidak boleh dipetakan", p)
		}
	}
	for _, kode := range []string{"737492002", "737481003", "385868005", "409014006", "408989004", "rujukan-non-medis"} {
		var ada bool
		for _, x := range c.KodeRujukanKelompok("jenis_permintaan_rujukan") {
			ada = ada || x.Kode == kode
		}
		if !ada {
			t.Errorf("jenis rujukan %s tidak ada", kode)
		}
	}
}

func TestPemetaanKodeANC(t *testing.T) {
	c := katalog(t)
	if len(c.ANCKode) != 11 {
		t.Fatalf("baris pemetaan ANC = %d, want 11 (Lampiran ANC Tabel 3)", len(c.ANCKode))
	}
	cek := []struct{ variabel, nilai, v10, v11 string }{
		{"Kepala Terhadap PAP", "Kepala Terhadap PAP", "OC000002", "249111004"},
		{"Kepala Terhadap PAP", "Masuk Panggul", "0V000001", "249112006"},
		{"Kepala Terhadap PAP", "Belum Masuk Panggul", "OV000002", "62098001"},
		{"Presentasi", "Presentasi Kepala", "OV000003", "1209182005"},
		{"Presentasi", "Presentasi Bokong", "OV000004", "6096002"},
		{"Presentasi", "Letak Lintang", "OV000005", "288203005"},
		{"Jumlah Janin", "Jumlah Janin", "OC000003", "246435002"},
		{"Letak Janin", "Letak Janin", "OC000004", "271692001"},
		{"Letak Janin", "Intrauteri", "OV000006", "398236008"},
		{"Letak Janin", "Ekstrauteri", "OV000007", "298109001"},
		{"Indeks Massa Tubuh Sebelum Hamil", "Normal", "BMI-Normal", "43664005"},
	}
	for _, x := range cek {
		got, ok := c.PadananANC(x.variabel, x.nilai)
		if !ok || got.Kode10 != x.v10 || got.Kode11 != x.v11 {
			t.Errorf("%s/%s = %+v (ok=%v), want v1.0 %s, v1.1 %s", x.variabel, x.nilai, got, ok, x.v10, x.v11)
		}
		if got.Sistem11 != "http://snomed.info/sct" {
			t.Errorf("%s/%s: sistem v1.1 = %q, want SNOMED CT", x.variabel, x.nilai, got.Sistem11)
		}
	}
	// IMT sebelum hamil kategori Normal sama dengan tabel interpretasi Gizi (Tabel 14).
	if g, ok := c.InterpretasiGiziSatusehat("imt_sebelum_hamil", "", 200); !ok || g.Kode != "43664005" {
		t.Errorf("IMT normal pada tabel Gizi = %+v", g)
	}
	// Setiap pilihan presentasi janin di aplikasi yang ada di lampiran punya kode; "Belum teraba" tidak.
	for pilihan, kode := range map[string]string{"Kepala": "1209182005", "Bokong": "6096002", "Lintang": "288203005"} {
		if x, ok := c.KodePresentasiANC(pilihan); !ok || x.Kode11 != kode {
			t.Errorf("presentasi %q = %+v (ok=%v), want %s", pilihan, x, ok, kode)
		}
	}
	if _, ok := c.KodePresentasiANC("Belum teraba"); ok {
		t.Error("\"Belum teraba\" tidak ada di lampiran; tidak boleh dipetakan")
	}
}
