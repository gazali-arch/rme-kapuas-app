package rajal

import (
	"sort"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// GalatBagian adalah penolakan simpan satu bagian formulir. Err berisi galat per isian (nama isian -> pesan).
type GalatBagian struct {
	Pesan string
	Err   map[string]string
}

func (g *GalatBagian) Error() string { return g.Pesan }

// bagianSakit adalah bagian formulir yang hanya berlaku pada kunjungan sakit. Kunjungan Sehat dan CKG memakai
// layar sendiri yang tidak memuat bagian ini, jadi simpan ke bagian ini ditolak.
var bagianSakit = map[string]string{
	"hiv":    "konseling dan tes HIV",
	"ghpr":   "gigitan hewan penular rabies (GHPR)",
	"indera": "registrasi mata dan telinga",
}

// PeriksaSimpan memeriksa kiriman satu bagian sebelum disimpan. Hasil nil berarti boleh disimpan. Hanya galat
// per isian dan ketidaksesuaian jenis kunjungan yang menolak; peringatan lunak tetap tidak memblokir.
func (c *Catalog) PeriksaSimpan(k loket.Kunjungan, nama string, single map[string]string, multi map[string][]string) *GalatBagian {
	label, dijaga := bagianSakit[nama]
	if !dijaga {
		return nil
	}
	if ModeSehat(k) || ModeCKG(k) {
		return &GalatBagian{Pesan: "Bagian " + label + " hanya untuk kunjungan sakit, tidak untuk Kunjungan Sehat atau CKG"}
	}
	var errs map[string]string
	switch nama {
	case "ghpr":
		errs = c.ValidasiGHPR(single, multi)
	case "indera":
		errs = c.ValidasiIndera(single, multi)
	}
	if len(errs) == 0 {
		return nil
	}
	kunci := make([]string, 0, len(errs))
	for k := range errs {
		kunci = append(kunci, k)
	}
	sort.Strings(kunci)
	pesan := make([]string, 0, len(kunci))
	for _, k := range kunci {
		pesan = append(pesan, strings.TrimRight(errs[k], "."))
	}
	return &GalatBagian{Pesan: "Bagian " + label + " belum disimpan. Perbaiki dulu: " + strings.Join(pesan, "; "), Err: errs}
}
