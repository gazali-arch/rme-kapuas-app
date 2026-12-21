package rajal_test

import (
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func TestKatalogMTBS(t *testing.T) {
	c := katalog(t)
	muda, balita := c.DomainKelompok(rajal.KelompokMTBM), c.DomainKelompok(rajal.KelompokMTBS)
	if len(muda) != 6 || len(balita) != 11 {
		t.Fatalf("domain MTBM = %d, MTBS = %d, want 6 dan 11 (Postman 12 MTBS Prioritas)", len(muda), len(balita))
	}
	if n := len(c.KodeMTBS()); n != 2+3*17+8 { // 8 pertanyaan kuesioner (mtbs-pertanyaan.csv)
		t.Errorf("isian MTBS = %d", n)
	}
	if len(c.DomainKelompok("")) != 11 {
		t.Error("umur tidak diketahui memakai kelompok MTBS")
	}
	if len(c.ButirNeonatal) != 13 {
		t.Errorf("butir neonatal = %d", len(c.ButirNeonatal))
	}
	for bulan, want := range map[int]string{-1: "", 0: "mtbm", 1: "mtbm", 2: "mtbs", 59: "mtbs", 60: ""} {
		if got := rajal.KelompokMTBSUmur(bulan); got != want {
			t.Errorf("kelompok MTBS umur %d bulan = %q, want %q", bulan, got, want)
		}
	}
	for hari, want := range map[int]string{-1: "", 0: "KN1", 2: "KN1", 3: "KN2", 7: "KN2", 8: "KN3", 28: "KN3", 29: ""} {
		if got := rajal.SaranKN(hari); got != want {
			t.Errorf("saran KN umur %d hari = %q, want %q", hari, got, want)
		}
	}
}

func TestPeringatanMTBS(t *testing.T) {
	c := katalog(t)
	kode := func(w []rajal.Peringatan) string {
		var s []string
		for _, x := range w {
			s = append(s, x.Kode)
		}
		return strings.Join(s, ",")
	}
	e := rajal.Encounter{Fields: map[string]string{}}
	if got := kode(c.PeringatanMTBS(e, "mtbs", true)); got != "mtbs-kosong" {
		t.Errorf("belum diisi = %q", got)
	}
	e.Fields = map[string]string{"mtbs_GAWAT_ada": "ya", "mtbs_GAWAT_klas": "Penyakit sangat berat", "mtbs_GAWAT_warna": "Merah", "mtbs_BATUK_ada": "ya"}
	got := kode(c.PeringatanMTBS(e, "mtbs", true))
	if !strings.Contains(got, "mtbs-merah") || !strings.Contains(got, "mtbs-lengkap-BATUK") || strings.Contains(got, "mtbs-kosong") || strings.Contains(got, "mtbs-lengkap-GAWAT") {
		t.Errorf("merah dan batuk belum lengkap = %q", got)
	}
	e.Fields["rtl"] = rajal.RTLRujukPuskesmas
	if got := kode(c.PeringatanMTBS(e, "mtbs", true)); strings.Contains(got, "mtbs-merah") {
		t.Errorf("sudah rujuk ke Puskesmas tetapi masih memperingatkan merah: %q", got)
	}
	// Domain kelompok lain tidak dihitung: ikterus (MTBM) tidak berlaku untuk balita 2–59 bulan.
	e.Fields = map[string]string{"mtbs_IKTERUS_ada": "ya", "mtbs_IKTERUS_klas": "Ikterus berat", "mtbs_IKTERUS_warna": "Merah"}
	if got := kode(c.PeringatanMTBS(e, "mtbs", true)); got != "mtbs-kosong" {
		t.Errorf("domain MTBM pada balita = %q", got)
	}
}

func TestKlasifikasiMTBS(t *testing.T) {
	c := katalog(t)
	total := 0
	for _, kel := range []string{rajal.KelompokMTBM, rajal.KelompokMTBS} {
		for _, d := range c.DomainKelompok(kel) {
			if len(d.Klasifikasi) < 2 {
				t.Errorf("domain %s hanya punya %d klasifikasi", d.Kode, len(d.Klasifikasi))
			}
			total += len(d.Klasifikasi)
		}
	}
	if total != 66 {
		t.Errorf("klasifikasi MTBS = %d, want 66 (Bagan MTBS 2022)", total)
	}
	// Klasifikasi dari daftar (huruf besar kecil bebas) tidak diperingatkan; yang di luar daftar diperingatkan.
	e := rajal.Encounter{Fields: map[string]string{"mtbs_BATUK_ada": "ya", "mtbs_BATUK_klas": "pneumonia berat", "mtbs_BATUK_warna": "Merah", "rtl": rajal.RTLRujukPuskesmas}}
	for _, w := range c.PeringatanMTBS(e, "mtbs", true) {
		if strings.HasPrefix(w.Kode, "mtbs-klas-") {
			t.Errorf("klasifikasi sah diperingatkan: %s", w.Kode)
		}
	}
	e.Fields["mtbs_BATUK_klas"] = "pneumonia ringan"
	ada := false
	for _, w := range c.PeringatanMTBS(e, "mtbs", true) {
		ada = ada || w.Kode == "mtbs-klas-BATUK"
	}
	if !ada {
		t.Error("klasifikasi di luar daftar harus diperingatkan")
	}
}

func TestValidasiNeonatalDanUmurHari(t *testing.T) {
	c := katalog(t)
	hari := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	if c.ValidasiSehat(map[string]string{}, []string{"neonatal"}, hari)["neo_kn"] == "" {
		t.Error("neonatal tanpa KN harus ditolak")
	}
	if len(c.ValidasiSehat(map[string]string{"neo_kn": "KN2"}, []string{"neonatal"}, hari)) != 0 {
		t.Error("neonatal dengan KN2 harus sah")
	}
	if c.ValidasiSehat(map[string]string{"neo_kn": "KN4"}, []string{"neonatal"}, hari)["neo_kn"] == "" {
		t.Error("KN4 tidak dikenal")
	}
}

func TestPeringatanMTBSPuskesmasDanPakaiMTBS(t *testing.T) {
	c := katalog(t)
	e := rajal.Encounter{Fields: map[string]string{"mtbs_GAWAT_ada": "ya", "mtbs_GAWAT_klas": "Penyakit Sangat Berat", "mtbs_GAWAT_warna": "Merah"}}
	ada := func(rtl string) bool {
		e.Fields["rtl"] = rtl
		for _, w := range c.PeringatanMTBS(e, "mtbs", false) {
			if w.Kode == "mtbs-merah" {
				return true
			}
		}
		return false
	}
	if !ada("Pulang dengan obat") || !ada(rajal.RTLRujukPuskesmas) {
		t.Error("merah di Puskesmas tanpa rujuk ke FKRTL atau rawat inap harus diperingatkan")
	}
	if ada("Rujuk ke FKRTL") || ada("Rujuk ke rawat inap") {
		t.Error("merah dengan rujukan FKRTL atau rawat inap tidak perlu diperingatkan")
	}
	gedung := func(poli string) loket.Kunjungan { return loket.Kunjungan{PoliKode: poli} }
	for _, tc := range []struct {
		k     loket.Kunjungan
		bulan int
		kel   string
		ok    bool
	}{
		{gedung("ANAK"), 30, "mtbs", true},
		{gedung("ANAK"), 1, "mtbm", true},
		{gedung("ANAK"), 60, "", false},
		{gedung("ANAK"), -1, "", false},
		{gedung("UMUM"), 30, "mtbs", false},
		{loket.Kunjungan{PoliKode: "PUSTU", TitikLayanan: "t1", Layanan: loket.LayananMTBS}, 30, "mtbs", true},
		{loket.Kunjungan{PoliKode: "PUSTU", TitikLayanan: "t1", Layanan: loket.LayananPengobatan}, 30, "mtbs", false},
	} {
		if kel, ok := rajal.PakaiMTBS(tc.k, tc.bulan); kel != tc.kel || ok != tc.ok {
			t.Errorf("PakaiMTBS(%+v, %d) = %q %v, want %q %v", tc.k, tc.bulan, kel, ok, tc.kel, tc.ok)
		}
	}
}

func TestPadananSatusehatMTBS(t *testing.T) {
	c := katalog(t)
	cek := map[string]string{"DIARE_S_2": "OV000215", "DIARE_M_3": "OV000186", "DIARE_S_6": "46799006", "HIV_M_4": "OV000189",
		"DENGUE_2": "722863008", "TELINGA_3": "OV000289", "GIZI_4": "248324001", "TUMBUH_5": "1145403003"}
	for k, want := range cek {
		p := c.PadananSatusehatMTBS(k)
		if len(p) != 1 || p[0].Kode != want {
			t.Errorf("padanan %s = %+v, want kode %s", k, p, want)
		}
	}
	if p := c.PadananSatusehatMTBS("DEMAM_1"); len(p) != 2 || p[0].Kondisi != "endemis_malaria" || p[1].Kondisi != "non_endemis_malaria" {
		t.Errorf("DEMAM_1 harus punya dua kode menurut endemisitas malaria: %+v", p)
	}
	if p := c.PadananSatusehatMTBS("CAMPAK_2"); len(p) != 3 {
		t.Errorf("CAMPAK_2 harus punya tiga kode (mata, mulut, keduanya): %+v", p)
	}
	for _, k := range []string{"GAWAT_1", "BATUK_2", "ANEMIA_1", "IKTERUS_2", "BB_ASI_1", "HIV_S_3"} {
		if p := c.PadananSatusehatMTBS(k); len(p) != 0 {
			t.Errorf("%s tidak ada di lampiran, kode tidak boleh diisi: %+v", k, p)
		}
	}
	if len(c.MTBSPadanan) != 51 {
		t.Errorf("klasifikasi dengan padanan = %d, want 51 (44 lampiran, 7 contoh Postman)", len(c.MTBSPadanan))
	}
}
