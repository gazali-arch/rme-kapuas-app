package rajal_test

import (
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func TestKatalogMPDN(t *testing.T) {
	c := katalog(t)
	if n := len(c.SMPK.ICDMM); n != 9 {
		t.Errorf("kelompok ICD-MM = %d, mau 9", n)
	}
	if !c.SMPK.ICDMM["GROUP-9"]["V01"] {
		t.Error("contoh Postman GROUP-9 V01 harus ada di ICD-MM")
	}
	if !c.SMPK.ICDPM["A1"]["Q00"] || !c.SMPK.ICDPM["M4"]["P04.0"] {
		t.Error("contoh Postman ICD-PM A1 Q00 dan M4 P04.0 harus ada")
	}
	if x, ok := c.KodeSMPKDari("icdpm_sebab", "N1 Congenital malformations, deformations and chromosomal abnormalities"); !ok || x.Kode != "N1" {
		t.Errorf("subkelompok N1 = %+v %v", x, ok)
	}
	if _, ok := c.KodeSMPKDari("icdpm_sebab", "M4 Maternal medical and surgical conditions"); ok {
		t.Error("kondisi ibu (M) bukan sebab kematian bayi")
	}
	if x, ok := c.KodeSMPKDari("jenis_tempat", "Puskesmas"); !ok || x.Kode != "102" {
		t.Errorf("jenis tempat Puskesmas = %+v %v", x, ok)
	}
	if x, ok := c.KodeSMPKDari("kondisi_hamil", "Nifas"); !ok || !x.Maternal {
		t.Errorf("nifas harus menandai kematian ibu: %+v", x)
	}
}

func TestDesimalDanMenitMPDN(t *testing.T) {
	c := katalog(t)
	hari := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	for v, sah := range map[string]bool{"46.5": true, "46,5": true, "46": true, "20": true, "70": true, "70.1": false, "19.9": false, "46.55": false, "-5": false, "4a": false, ".5": false} {
		g := c.ValidasiSMPK(map[string]string{"smpk_panjang_meninggal": v}, hari)
		if (g["smpk_panjang_meninggal"] == "") != sah {
			t.Errorf("panjang %q: galat %q, sah mau %v", v, g["smpk_panjang_meninggal"], sah)
		}
	}
	if m, ok := rajal.UsiaMenitMPDN(map[string]string{"smpk_waktu_lahir": "2026-03-10T06:00", "smpk_waktu_meninggal": "2026-03-10T08:00"}); !ok || m != 120 {
		t.Errorf("umur menit = %d %v, mau 120", m, ok)
	}
	if _, ok := rajal.UsiaMenitMPDN(map[string]string{"smpk_waktu_meninggal": "2026-03-10T08:00"}); ok {
		t.Error("tanpa waktu lahir harus ok=false")
	}
}

func TestValidasiKodeMPDN(t *testing.T) {
	c := katalog(t)
	hari := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	g9 := "GROUP-9 Coincidental causes"
	a1 := "A1 Congenital malformations, deformations and chromosomal abnormalities"
	cek := []struct {
		nama  string
		f     map[string]string
		galat string
	}{
		{"ICD-MM sesuai kelompok", map[string]string{"smpk_sebab_ibu_grup": g9, "smpk_sebab_ibu_detail": "V01"}, ""},
		{"ICD-MM huruf kecil", map[string]string{"smpk_sebab_ibu_grup": g9, "smpk_sebab_ibu_detail": "v01"}, ""},
		{"ICD-MM beda kelompok", map[string]string{"smpk_sebab_ibu_grup": "GROUP-3 Obstetric haemorrhage", "smpk_sebab_ibu_detail": "V01"}, "smpk_sebab_ibu_detail"},
		{"ICD-MM tanpa kelompok", map[string]string{"smpk_sebab_ibu_detail": "V01"}, "smpk_sebab_ibu_detail"},
		{"ICD-MM asing", map[string]string{"smpk_sebab_ibu_detail": "ZZ9"}, "smpk_sebab_ibu_detail"},
		{"ICD-PM sesuai subkelompok", map[string]string{"smpk_sebab_bayi_subgrup": a1, "smpk_sebab_bayi_detail": "Q00"}, ""},
		{"ICD-PM beda subkelompok", map[string]string{"smpk_sebab_bayi_subgrup": "N3 Birth trauma", "smpk_sebab_bayi_detail": "Q00"}, "smpk_sebab_bayi_detail"},
		{"kelainan bawaan Q", map[string]string{"smpk_kelainan_bawaan": "Q01"}, ""},
		{"kelainan bawaan bukan Q", map[string]string{"smpk_kelainan_bawaan": "P04.0"}, "smpk_kelainan_bawaan"},
		{"APGAR 11", map[string]string{"smpk_apgar1": "11"}, "smpk_apgar1"},
		{"tempat asing", map[string]string{"smpk_tempat_meninggal_bayi": "Hutan"}, "smpk_tempat_meninggal_bayi"},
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

func TestPeringatanMPDN(t *testing.T) {
	c := katalog(t)
	hari := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	dasar := map[string]string{"cara_keluar": rajal.CaraKeluarMeninggal, "smpk_waktu_meninggal": "2026-03-10T08:00", "smpk_cara_mati": "Sakit biasa/tua",
		"smpk_a_teks": "Perdarahan pascapersalinan", "smpk_a_icd": "O72.1"}
	salin := func(tambah map[string]string) map[string]string {
		f := map[string]string{}
		for k, v := range dasar {
			f[k] = v
		}
		for k, v := range tambah {
			f[k] = v
		}
		return f
	}
	kode := func(p loket.Pasien, f map[string]string) []string {
		var s []string
		for _, w := range c.PeringatanSMPK(rajal.Encounter{Fields: f, Multi: map[string][]string{"smpk_dasar_diagnosis": {"Rekam medis"}}}, p, hari) {
			if strings.HasPrefix(w.Kode, "mpdn-") {
				s = append(s, w.Kode)
			}
		}
		return s
	}
	ibu := loket.Pasien{JK: "P", TglLahir: time.Date(1994, 2, 1, 0, 0, 0, 0, time.UTC)}
	if got := kode(ibu, salin(map[string]string{"smpk_hamil_1th": "Ya", "smpk_kondisi_hamil": "Tidak sedang hamil, bersalin, atau nifas"})); len(got) != 0 {
		t.Errorf("perempuan tidak hamil mendapat peringatan MPDN: %v", got)
	}
	nifas := salin(map[string]string{"smpk_hamil_1th": "Ya", "smpk_kondisi_hamil": "Nifas"})
	if got := strings.Join(kode(ibu, nifas), ","); got != "mpdn-ibu" {
		t.Errorf("kematian ibu nifas tanpa isian MPDN = %q", got)
	}
	nifas["smpk_masa_kematian"], nifas["smpk_sebab_ibu_grup"], nifas["smpk_tempat_meninggal_ibu"] = "Nifas/pasca keguguran", "GROUP-3 Obstetric haemorrhage", "Rumah"
	nifas["smpk_gravida"], nifas["smpk_partus"], nifas["smpk_abortus"] = "2", "2", "1"
	if got := strings.Join(kode(ibu, nifas), ","); got != "mpdn-gpa" {
		t.Errorf("kematian ibu lengkap dengan P+A > G = %q", got)
	}
	if d := c.ValidasiSMPK(nifas, hari); len(d) != 0 {
		t.Errorf("isian MPDN ibu sah mendapat galat: %v", d)
	}
	bayi := loket.Pasien{JK: "L", TglLahir: time.Date(2026, 2, 20, 0, 0, 0, 0, time.UTC)} // 18 hari: bukan perinatal SMPK, tetapi neonatal MPDN
	if got := strings.Join(kode(bayi, salin(nil)), ","); got != "mpdn-bayi" {
		t.Errorf("bayi 18 hari tanpa isian MPDN = %q", got)
	}
	hidup := salin(map[string]string{"smpk_jenis_kematian": "Lahir hidup, meninggal sebelum umur 28 hari", "smpk_sebab_bayi_subgrup": "N3 Birth trauma",
		"smpk_tempat_meninggal_bayi": "Puskesmas", "smpk_lahir_mati": "Ya"})
	if got := strings.Join(kode(bayi, hidup), ","); got != "mpdn-lahir-hidup,mpdn-jenis" {
		t.Errorf("lahir hidup tanpa APGAR dan bertentangan dengan lahir mati = %q", got)
	}
	hidup["smpk_apgar1"], hidup["smpk_berat_meninggal"], hidup["smpk_lahir_mati"] = "6", "2900", "Tidak"
	if got := kode(bayi, hidup); len(got) != 0 {
		t.Errorf("lahir hidup lengkap = %v", got)
	}
	mati := salin(map[string]string{"smpk_jenis_kematian": "Lahir mati (sebelum persalinan)", "smpk_sebab_bayi_subgrup": "A6 Fetal death of unspecified cause / Antepartum death of unspecified cause",
		"smpk_tempat_meninggal_bayi": "Rumah", "smpk_lahir_mati": "Ya"})
	if got := strings.Join(kode(loket.Pasien{JK: "L"}, mati), ","); got != "mpdn-maserasi" {
		t.Errorf("lahir mati tanpa maserasi = %q", got)
	}
	dewasa := loket.Pasien{JK: "L", TglLahir: time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)}
	if got := kode(dewasa, salin(nil)); len(got) != 0 {
		t.Errorf("laki-laki dewasa mendapat peringatan MPDN: %v", got)
	}
}
