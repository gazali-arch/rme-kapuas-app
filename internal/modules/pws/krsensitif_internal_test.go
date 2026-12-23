package pws

import (
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// TestKRSensitifPerPenanda menguji tiap penanda sendiri-sendiri, ditambah kontrol negatif.
func TestKRSensitifPerPenanda(t *testing.T) {
	biasa := rajal.Encounter{Fields: map[string]string{"kr_alasan": "PENDAMPINGAN"}, Multi: map[string][]string{"kr_kegiatan": {"EDUKASI"}, "kr_kelompok": {"LANSIA"}}}
	kasus := []struct {
		nama string
		b    loket.Baris
		e    rajal.Encounter
		want bool
	}{
		{"alasan pantau obat", loket.Baris{}, rajal.Encounter{Fields: map[string]string{"kr_alasan": KRAlasanPantauObat}}, true},
		{"kegiatan pantau obat", loket.Baris{}, rajal.Encounter{Multi: map[string][]string{"kr_kegiatan": {"EDUKASI", KRKegiatanPantauObat}}}, true},
		{"kelompok TBC", loket.Baris{}, rajal.Encounter{Multi: map[string][]string{"kr_kelompok": {KRKelompokTBC}}}, true},
		{"diagnosis TB", loket.Baris{}, rajal.Encounter{Dx: []rajal.Dx{{Kode: "A15.0"}}}, true},
		{"poli sensitif", loket.Baris{Poli: loket.Poli{Sensitif: true}}, rajal.Encounter{}, true},
		{"biasa", loket.Baris{}, biasa, false},
		{"diagnosis biasa", loket.Baris{}, rajal.Encounter{Dx: []rajal.Dx{{Kode: "J06.9"}}}, false},
		{"kosong", loket.Baris{}, rajal.Encounter{}, false},
	}
	for _, k := range kasus {
		if got := krSensitif(k.b, k.e); got != k.want {
			t.Errorf("%s: krSensitif = %v, want %v", k.nama, got, k.want)
		}
	}
}
