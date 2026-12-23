package loket

import "testing"

func TestSamarkanAwal(t *testing.T) {
	tests := []struct {
		nama string
		s    string
		n    int
		want string
	}{
		{"kosong", "", 3, ""},
		{"kosong n nol", "", 0, ""},
		{"biasa", "Sarifah", 3, "Sar****"},
		{"nama enam", "Sarina", 3, "Sar***"},
		{"n nol", "Sari", 0, "****"},
		{"n negatif", "Sari", -2, "****"},
		{"lebih pendek dari n", "Al", 3, "A*"},
		{"sama dengan n", "Ali", 3, "Al*"},
		{"satu karakter", "A", 3, "*"},
		{"non-ASCII", "Éléonore", 3, "Élé*****"},
		{"CJK dan emoji", "李小龙🙂ab", 2, "李小****"},
		{"spasi ikut ditutup", "Ni Wayan", 3, "Ni *****"},
	}
	for _, tt := range tests {
		t.Run(tt.nama, func(t *testing.T) {
			got := SamarkanAwal(tt.s, tt.n)
			if got != tt.want {
				t.Fatalf("SamarkanAwal(%q, %d) = %q, want %q", tt.s, tt.n, got, tt.want)
			}
			if len([]rune(got)) != len([]rune(tt.s)) {
				t.Fatalf("panjang rune berubah: %q -> %q", tt.s, got)
			}
		})
	}
}

func TestPembungkusSamarAwal(t *testing.T) {
	if got := SamarkanNIKAwal("3103123456789012"); got != "31**************" {
		t.Fatalf("NIK = %q", got)
	}
	if got := SamarkanNIKAwal(""); got != "" {
		t.Fatalf("NIK kosong = %q", got)
	}
	if got := SamarkanNamaAwal("Sarifah"); got != "Sar****" {
		t.Fatalf("nama = %q", got)
	}
	if got := SamarkanAlamatAwal("Jl. Mawar 5"); got != "Jl.********" {
		t.Fatalf("alamat = %q", got)
	}
}

// Perilaku penyamaran TV dan antrean tidak berubah.
func TestSamarLamaTidakBerubah(t *testing.T) {
	p := Pasien{NIK: "3103123456789012", Nama: "Sari Aminah"}
	if got := p.NIKMask(); got != "310312********12" {
		t.Fatalf("NIKMask = %q", got)
	}
	if got := p.NamaSamar(); got != "S*** A***" {
		t.Fatalf("NamaSamar = %q", got)
	}
	if got := SamarkanNama("sari aminah"); got != "S***** A*****" {
		t.Fatalf("SamarkanNama = %q", got)
	}
}
