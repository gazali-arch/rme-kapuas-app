package rajal

import (
	"fmt"
	"io/fs"
	"strings"
)

// Asuhan gizi: pencatatan skrining risiko malnutrisi, antropometri tambahan, pemeriksaan fisik klinis terkait gizi,
// riwayat gizi, masalah gizi, intervensi, dan data balita bermasalah gizi. Daftar variabel mengikuti Playbook SATUSEHAT
// Gizi (repo referensi satusehat/interoperabilitas/playbook-gizi.pdf, Tabel 2) dan dimuat dari data/klinis/gizi-asuhan.csv.
// Aplikasi hanya mencatat. Diagnosis gizi, kebutuhan zat gizi, dan diet ditetapkan ahli gizi atau dokter. Berat badan dan
// tinggi badan memakai bagian Fisik. Pemberian makan enteral dan data rawat inap gizi buruk belum dimuat.

// IsianGizi adalah satu isian asuhan gizi.
type IsianGizi struct {
	Kode, Label, Jenis, Satuan string
	Pilihan                    []string
}

// BagianGizi mengelompokkan isian asuhan gizi.
type BagianGizi struct {
	Kode, Judul string
	Isian       []IsianGizi
}

// prefiksGizi adalah awalan nama isian formulir (gz_<kode>).
const prefiksGizi = "gz_"

func loadGizi(fsys fs.FS) ([]BagianGizi, error) {
	rows, err := readCSV(fsys, "data/klinis/gizi-asuhan.csv")
	if err != nil {
		return nil, err
	}
	idx := map[string]int{}
	ada := map[string]bool{}
	var out []BagianGizi
	for _, r := range rows {
		x := IsianGizi{Kode: r["kode"], Label: r["label"], Jenis: r["jenis"], Satuan: r["satuan"]}
		switch x.Jenis {
		case "pilihan":
			x.Pilihan = strings.Split(r["pilihan"], "|")
			if len(x.Pilihan) < 2 {
				return nil, fmt.Errorf("gizi-asuhan.csv: isian %q tanpa pilihan", x.Kode)
			}
		case "angka", "teks":
		default:
			return nil, fmt.Errorf("gizi-asuhan.csv: isian %q berjenis %q tidak dikenal", x.Kode, x.Jenis)
		}
		if x.Kode == "" || x.Label == "" || r["bagian"] == "" || ada[x.Kode] {
			return nil, fmt.Errorf("gizi-asuhan.csv: baris %q tidak valid", x.Kode)
		}
		ada[x.Kode] = true
		i, ok := idx[r["bagian"]]
		if !ok {
			i = len(out)
			idx[r["bagian"]] = i
			out = append(out, BagianGizi{Kode: r["bagian"], Judul: r["judul"]})
		}
		out[i].Isian = append(out[i].Isian, x)
	}
	return out, nil
}

// KodeGizi mengembalikan seluruh isian asuhan gizi (daftar putih penyimpanan).
func (c *Catalog) KodeGizi() []string {
	var out []string
	for _, b := range c.Gizi {
		for _, x := range b.Isian {
			out = append(out, prefiksGizi+x.Kode)
		}
	}
	return out
}

// GiziTerisi menyatakan ada isian asuhan gizi yang diisi.
func GiziTerisi(f map[string]string) bool {
	for k, v := range f {
		if strings.HasPrefix(k, prefiksGizi) && strings.TrimSpace(v) != "" {
			return true
		}
	}
	return false
}

// PeringatanGizi memeriksa penulisan isian asuhan gizi (lunak): pilihan di luar daftar dan angka yang tidak terbaca.
// Angka ditulis dengan titik atau koma desimal.
func (c *Catalog) PeringatanGizi(e Encounter) []Peringatan {
	var w []Peringatan
	for _, b := range c.Gizi {
		for _, x := range b.Isian {
			v := strings.TrimSpace(e.Fields[prefiksGizi+x.Kode])
			if v == "" {
				continue
			}
			switch x.Jenis {
			case "pilihan":
				if !contains(x.Pilihan, v) {
					w = append(w, Peringatan{"gizi-" + x.Kode, "Asuhan gizi: pilihan \"" + x.Label + "\" tidak ada pada daftar.", "gizi"})
				}
			case "angka":
				if !angkaGizi(v) {
					w = append(w, Peringatan{"gizi-" + x.Kode, "Asuhan gizi: \"" + x.Label + "\" harus berupa angka.", "gizi"})
				}
			}
		}
	}
	return w
}

// angkaGizi memeriksa bilangan bulat atau desimal tidak negatif (koma atau titik).
func angkaGizi(s string) bool {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", ".")
	bulat, pecah, ada := strings.Cut(s, ".")
	if bulat == "" || (ada && pecah == "") || len(bulat) > 7 || len(pecah) > 2 {
		return false
	}
	for _, r := range bulat + pecah {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// halamanGizi adalah data bagian asuhan gizi pada layar pemeriksaan.
type halamanGizi struct {
	Bagian []BagianGizi
	Aktif  bool // ada isian: bagian dibuka
}
