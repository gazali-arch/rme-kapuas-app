package rajal_test

import (
	"testing"
)

// Daftar obat pelimpahan wewenang Pustu: sediaan yang dilimpahkan cocok, sediaan lain obat yang sama (injeksi, infus,
// kombinasi) dan obat di luar daftar tidak cocok; antibiotik dan obat darurat bertanda ketat.
func TestPelimpahanPustu(t *testing.T) {
	c := katalog(t)
	if len(c.ObatPustu) != 24 || len(c.KelompokObatPustu()) != 7 {
		t.Fatalf("daftar pelimpahan = %d butir, %d kelompok", len(c.ObatPustu), len(c.KelompokObatPustu()))
	}
	cases := []struct {
		kfa         string
		dilimpahkan bool
		ketat       bool
	}{
		{"92001267", true, false},  // Paracetamol 500 mg Tablet
		{"92000855", false, false}, // Paracetamol 10 mg/mL Infus
		{"92001105", true, true},   // Amoxicillin Trihydrate 500 mg Kapsul
		{"92003287", false, false}, // Amoxicillin / Clavulanic Acid
		{"92000634", true, true},   // Epinephrine 1 mg/mL Injeksi
		{"92001058", false, false}, // Amlodipine 5 mg (lanjutan resep dokter saja)
	}
	for _, x := range cases {
		o, ok := c.Obat(x.kfa)
		if !ok {
			t.Fatalf("KFA %s tidak ada di katalog", x.kfa)
		}
		p, ok := c.PelimpahanPustu(o.Nama, o.Bentuk)
		if ok != x.dilimpahkan || (ok && p.Ketat != x.ketat) {
			t.Errorf("%s (%s) dilimpahkan=%v ketat=%v, want %v %v", x.kfa, o.Nama, ok, p.Ketat, x.dilimpahkan, x.ketat)
		}
	}
}
