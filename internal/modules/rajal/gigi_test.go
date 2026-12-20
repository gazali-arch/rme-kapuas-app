package rajal_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func TestKatalogGigi(t *testing.T) {
	c := katalog(t)
	if len(c.Gigi) != 22 {
		t.Fatalf("singkatan odontogram = %d, want 22", len(c.Gigi))
	}
	if n := len(rajal.SemuaGigi()); n != 52 {
		t.Errorf("jumlah gigi FDI = %d, want 52 (32 tetap + 20 susu)", n)
	}
	if n := len(c.KodeGigi()); n != 52+6+23+7 {
		t.Errorf("isian gigi = %d", n)
	}
	ada := map[string]bool{}
	for _, g := range rajal.SemuaGigi() {
		if ada[g] {
			t.Errorf("nomor gigi ganda %s", g)
		}
		ada[g] = true
	}
}

func TestUraiGigi(t *testing.T) {
	c := katalog(t)
	cases := []struct {
		in    string
		kode  []string
		salah []string
	}{
		{"O car", []string{"car"}, nil},
		{"O cof-rct", []string{"cof", "rct"}, nil},
		{"mis-pon-pob", []string{"mis", "pon", "pob"}, nil},
		{"MO amf", []string{"amf"}, nil},
		{"cfr \"1/2 insisal\"", []string{"cfr"}, nil},
		{"xyz", nil, []string{"xyz"}},
		{"", nil, nil},
	}
	for _, tc := range cases {
		kode, salah := c.UraiGigi(tc.in)
		if !reflect.DeepEqual(kode, tc.kode) || !reflect.DeepEqual(salah, tc.salah) {
			t.Errorf("UraiGigi(%q) = %v, %v; want %v, %v", tc.in, kode, salah, tc.kode, tc.salah)
		}
	}
}

func TestHitungDMF(t *testing.T) {
	c := katalog(t)
	f := map[string]string{"gigi_16": "O car", "gigi_17": "O amf-rct", "gigi_26": "mis", "gigi_36": "MO car-rct", "gigi_46": "fis", "gigi_55": "O car"}
	got := c.HitungDMF(f)
	if got != (rajal.DMF{D: 2, M: 1, F: 1}) {
		t.Errorf("DMF = %+v, want D2 M1 F1 (fissure sealant dan gigi susu tidak dihitung)", got)
	}
}

func TestPeringatanGigi(t *testing.T) {
	c := katalog(t)
	kode := func(w []rajal.Peringatan) string {
		var s []string
		for _, x := range w {
			s = append(s, x.Kode)
		}
		return strings.Join(s, ",")
	}
	e := rajal.Encounter{Fields: map[string]string{}}
	if got := kode(c.PeringatanGigi(e)); got != "gigi-kosong,gigi-alergi" {
		t.Errorf("kosong = %q", got)
	}
	e.Fields = map[string]string{"gigi_alergi_obat": "Tidak Ada", "gigi_11": "sou", "gigi_16": "car", "gigi_17": "ngawur"}
	got := kode(c.PeringatanGigi(e))
	if !strings.Contains(got, "gigi-permukaan-16") || !strings.Contains(got, "gigi-kode-17") || strings.Contains(got, "gigi-kosong") || strings.Contains(got, "gigi-alergi") {
		t.Errorf("peringatan = %q", got)
	}
	e.Fields["gigi_16"] = "O car"
	if got := kode(c.PeringatanGigi(e)); strings.Contains(got, "gigi-permukaan-16") {
		t.Errorf("permukaan sudah ada tetapi masih diperingatkan: %q", got)
	}
}

func TestPakaiGigi(t *testing.T) {
	if !rajal.PakaiGigi(loket.Kunjungan{PoliKode: "GIGI"}) {
		t.Error("Poli Gigi di Puskesmas memakai rekam medis gigi")
	}
	if rajal.PakaiGigi(loket.Kunjungan{PoliKode: "GIGI", TitikLayanan: "pustu"}) || rajal.PakaiGigi(loket.Kunjungan{PoliKode: "UMUM"}) {
		t.Error("Pustu dan poli lain tidak memakai rekam medis gigi")
	}
}

func TestOHISGigi(t *testing.T) {
	c := katalog(t)
	if got := rajal.TotalOHIS(map[string]string{"gigi_di": "1,2", "gigi_ci": "0,8"}); got != "2" {
		t.Errorf("total OHIS 1,2 + 0,8 = %q, want 2", got)
	}
	if got := rajal.TotalOHIS(map[string]string{"gigi_di": "1,5", "gigi_ci": "0,3"}); got != "1,8" {
		t.Errorf("total OHIS 1,5 + 0,3 = %q, want 1,8", got)
	}
	if got := rajal.TotalOHIS(map[string]string{"gigi_di": "1,5"}); got != "" {
		t.Errorf("CI kosong, total harus kosong: %q", got)
	}
	e := rajal.Encounter{Fields: map[string]string{"gigi_alergi_obat": "Tidak Ada", "gigi_11": "sou", "gigi_di": "3,5", "gigi_ci": "abc"}}
	var kode []string
	for _, w := range c.PeringatanGigi(e) {
		kode = append(kode, w.Kode)
	}
	if got := strings.Join(kode, ","); got != "gigi-ohis-gigi_di,gigi-ohis-gigi_ci" {
		t.Errorf("peringatan OHIS = %q", got)
	}
}

func TestPadananSatusehatGigi(t *testing.T) {
	c := katalog(t)
	k, ok := c.KondisiGigi("amf")
	if !ok || k.KodeSatusehat != "256447001" || k.SistemSatusehat != "http://snomed.info/sct" {
		t.Errorf("padanan amf = %+v", k)
	}
	if k, _ := c.KondisiGigi("meb"); k.KodeSatusehat != "OV000094" || !strings.Contains(k.SistemSatusehat, "terminology.kemkes.go.id") {
		t.Errorf("padanan meb = %+v", k)
	}
	ada := 0
	for _, x := range c.Gigi {
		if x.KodeSatusehat != "" {
			ada++
		}
	}
	if ada != 15 {
		t.Errorf("singkatan dengan padanan = %d, want 15 (11 dari lampiran, 4 dari contoh Postman Gigi)", ada)
	}
}
