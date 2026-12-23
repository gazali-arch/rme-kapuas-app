package rajal

import (
	"sort"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// GalatBagian adalah penolakan simpan satu bagian formulir. Err berisi galat per isian (nama isian -> pesan).
type GalatBagian struct {
	Pesan  string
	Err    map[string]string
	Bagian string
	Single map[string]string
	Multi  map[string][]string
}

func (g *GalatBagian) Error() string { return g.Pesan }

// bagianSakit adalah bagian formulir yang hanya berlaku pada kunjungan sakit. Kunjungan Sehat dan CKG memakai
// layar sendiri yang tidak memuat bagian ini, jadi simpan ke bagian ini ditolak.
var bagianSakit = map[string]string{
	"hiv":     "konseling dan tes HIV",
	"ghpr":    "gigitan hewan penular rabies (GHPR)",
	"indera":  "registrasi mata dan telinga",
	"anthrax": "antraks (anthrax)",
}

// bagianLintas adalah bagian bervalidasi isian yang berlaku pada semua jenis kunjungan (tidak ditolak pada Kunjungan Sehat
// atau CKG), berikut namanya pada pesan galat. Geriatri lanjutan berlaku pada lansia di layar sakit maupun Sehat.
var bagianLintas = map[string]string{
	BagianGeriLanjut: "skrining geriatri lanjutan",
}

// TolakJenisKunjungan menolak bagian khusus kunjungan sakit pada Kunjungan Sehat atau CKG. Hasil nil berarti boleh.
func TolakJenisKunjungan(k loket.Kunjungan, nama string) *GalatBagian {
	label, dijaga := bagianSakit[nama]
	if !dijaga || (!ModeSehat(k) && !ModeCKG(k)) {
		return nil
	}
	return &GalatBagian{Pesan: "Bagian " + label + " hanya untuk kunjungan sakit, tidak untuk Kunjungan Sehat atau CKG", Bagian: nama}
}

// GalatIsian memeriksa isian satu bagian (galat per isian). Hasil nil berarti tidak ada galat. Peringatan lunak
// tidak termasuk. Bagian tanpa validasi isian selalu nil.
func (c *Catalog) GalatIsian(nama string, single map[string]string, multi map[string][]string) map[string]string {
	switch nama {
	case "ghpr":
		return c.ValidasiGHPR(single, multi)
	case "indera":
		return c.ValidasiIndera(single, multi)
	case BagianGeriLanjut:
		return c.ValidasiGeriLanjut(single)
	case "anthrax":
		return c.ValidasiAnthrax(single, multi)
	}
	return nil
}

// PeriksaSimpan memeriksa kiriman eksplisit (tombol Simpan) satu bagian. Hasil nil berarti boleh disimpan.
// Penolakan karena jenis kunjungan atau galat per isian; peringatan lunak tidak memblokir. Simpan otomatis
// tidak memakai penolakan galat isian (isian setengah jadi tetap disimpan), hanya TolakJenisKunjungan.
func (c *Catalog) PeriksaSimpan(k loket.Kunjungan, nama string, single map[string]string, multi map[string][]string) *GalatBagian {
	if g := TolakJenisKunjungan(k, nama); g != nil {
		return g
	}
	errs := c.GalatIsian(nama, single, multi)
	if len(errs) == 0 {
		return nil
	}
	kunci := make([]string, 0, len(errs))
	for isian := range errs {
		kunci = append(kunci, isian)
	}
	sort.Strings(kunci)
	pesan := make([]string, 0, len(kunci))
	for _, isian := range kunci {
		pesan = append(pesan, strings.TrimRight(errs[isian], "."))
	}
	label := bagianSakit[nama]
	if l, ok := bagianLintas[nama]; ok {
		label = l
	}
	return &GalatBagian{Pesan: "Bagian " + label + " belum disimpan. Perbaiki dulu: " + strings.Join(pesan, "; "),
		Err: errs, Bagian: nama, Single: single, Multi: multi}
}
