package rajal

import (
	"reflect"
	"testing"
)

func TestKunjunganHIV(t *testing.T) {
	cases := []struct {
		nama string
		e    Encounter
		want bool
	}{
		{"kosong", Encounter{}, false},
		{"dx non-HIV", Encounter{Dx: []Dx{{Kode: "J06.9"}}}, false},
		{"dx HIV", Encounter{Dx: []Dx{{Kode: "J06.9"}, {Kode: "B20.0"}}}, true},
		{"dx Z21", Encounter{Dx: []Dx{{Kode: "Z21"}}}, true},
		{"isian hiv_", Encounter{Fields: map[string]string{"hiv_r1": "Reaktif"}}, true},
		{"isian hiv_ kosong", Encounter{Fields: map[string]string{"hiv_r1": "  "}}, false},
		{"tb_hiv", Encounter{Fields: map[string]string{"tb_hiv": "positif"}}, true},
		{"tb_hiv_edukasi_tgl", Encounter{Fields: map[string]string{"tb_hiv_edukasi_tgl": "2026-03-04"}}, true},
		{"isian TB lain", Encounter{Fields: map[string]string{"tb_bta": "positif"}}, false},
	}
	for _, c := range cases {
		if got := KunjunganHIV(c.e); got != c.want {
			t.Errorf("%s: KunjunganHIV = %v, want %v", c.nama, got, c.want)
		}
	}
}

func TestSamarkanDxHIV(t *testing.T) {
	asli := []Dx{{Kode: "J06.9", Display: "ISPA", Kasus: "B"}, {Kode: "B20.0", Display: "HIV", Alias: "Penyakit X", Kasus: "L"}, {Kode: "Z21", Display: "Asimtomatik"}}
	salin := append([]Dx(nil), asli...)
	got := SamarkanDxHIV(asli)
	if len(got) != 3 || got[0] != asli[0] {
		t.Fatalf("diagnosis non-HIV berubah atau jumlah bergeser: %+v", got)
	}
	for _, i := range []int{1, 2} {
		if got[i].Kode != "" || got[i].Alias != "" || got[i].Display != TeksDxSensitif {
			t.Errorf("dx[%d] tidak disamarkan: %+v", i, got[i])
		}
	}
	if got[1].Kasus != "L" {
		t.Errorf("kasus tidak dipertahankan: %+v", got[1])
	}
	if !reflect.DeepEqual(asli, salin) {
		t.Error("SamarkanDxHIV mengubah data asli")
	}
	if len(SamarkanDxHIV(nil)) != 0 {
		t.Error("nil harus menghasilkan daftar kosong")
	}
}

func TestSamarkanLabSensitif(t *testing.T) {
	asli := []HasilLabRingkas{
		{Nama: "Glukosa", Nilai: "110", Satuan: "mg/dL", Tanda: "N"},
		{Nama: "Anti-HIV", Nilai: "Reaktif", Rujukan: "Non-reaktif", Tanda: "H", Kritis: true, Sensitif: true},
	}
	salin := append([]HasilLabRingkas(nil), asli...)
	got := SamarkanLabSensitif(asli)
	if got[0] != asli[0] {
		t.Errorf("hasil non-sensitif berubah: %+v", got[0])
	}
	want := HasilLabRingkas{Nama: TeksLabSensitif, Sensitif: true, Terbatas: true}
	if got[1] != want {
		t.Errorf("hasil sensitif = %+v, want %+v", got[1], want)
	}
	if !reflect.DeepEqual(asli, salin) {
		t.Error("SamarkanLabSensitif mengubah data asli")
	}
	if SamarkanLabSensitif(nil) != nil {
		t.Error("nil harus tetap nil")
	}
}

func TestAdaSensitifTampil(t *testing.T) {
	if AdaSensitifTampil(nil) || AdaSensitifTampil([]HasilLabRingkas{{Nama: "Hb"}}) {
		t.Error("tanpa hasil sensitif harus false")
	}
	if !AdaSensitifTampil([]HasilLabRingkas{{Sensitif: true}}) {
		t.Error("hasil sensitif apa adanya harus true")
	}
	if AdaSensitifTampil(SamarkanLabSensitif([]HasilLabRingkas{{Sensitif: true}})) {
		t.Error("hasil yang sudah disamarkan tidak dihitung tampil")
	}
}

func TestSamarkanEntri(t *testing.T) {
	resep := []Resep{{Kfa: "1", Nama: "Dolutegravir"}}
	// Kunjungan HIV: resep disembunyikan.
	e := EntriRM{Dx: []Dx{{Kode: "B20.0"}}, Resep: resep, Lab: []HasilLabRingkas{{Nama: "Anti-HIV", Sensitif: true}}}
	samarkanEntri(&e, Encounter{Dx: e.Dx})
	if e.Resep != nil || !e.ResepSamar || e.Dx[0].Kode != "" || !e.Lab[0].Terbatas {
		t.Errorf("entri HIV tidak disamarkan: %+v", e)
	}
	// Kunjungan tanpa penanda HIV: resep tetap tampil (keterbatasan yang didokumentasikan), lab sensitif tetap disamarkan.
	e = EntriRM{Dx: []Dx{{Kode: "J06.9"}}, Resep: resep, Lab: []HasilLabRingkas{{Nama: "HBsAg", Sensitif: true}}}
	samarkanEntri(&e, Encounter{Dx: e.Dx})
	if len(e.Resep) != 1 || e.ResepSamar || e.Dx[0].Kode != "J06.9" || !e.Lab[0].Terbatas {
		t.Errorf("entri non-HIV salah: %+v", e)
	}
	// Penanda dari isian hiv_ tanpa diagnosis HIV.
	e = EntriRM{Resep: resep}
	samarkanEntri(&e, Encounter{Fields: map[string]string{"hiv_r1": "Reaktif"}})
	if e.Resep != nil || !e.ResepSamar {
		t.Error("isian hiv_ harus menyembunyikan resep")
	}
}
