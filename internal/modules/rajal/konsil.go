package rajal

import (
	"fmt"
	"io/fs"
	"strings"
)

// Daftar penyakit Standar Kompetensi Dokter Indonesia (Konsil Kedokteran Indonesia) beserta kode ICD-10 pilihan dokter.
// Dipakai sebagai pilihan cepat diagnosis: nakes mencari nama penyakit (kode ICD-10 ikut terisi) atau memilih menurut
// sistem tubuh, sehingga tidak perlu mengetik kode. Pemetaan nama penyakit ke ICD-10 berasal dari lembar kerja yang diisi
// dokter (repo referensi master-data/konsil) dan belum ditetapkan resmi oleh Dinkes. Aplikasi tidak menentukan
// diagnosis: dokter tetap memilih dan meninjau.

// Kategori kompetensi pada daftar Konsil.
const (
	KonsilTuntas = "tuntas"                 // dokter layanan primer mampu menangani sampai tuntas
	KonsilRujuk  = "tatalaksana_awal_rujuk" // tata laksana awal lalu rujuk
)

// PenyakitKonsil adalah satu penyakit pada daftar Konsil.
type PenyakitKonsil struct {
	No         string
	Sistem     string
	Kategori   string
	Nama       string
	ICD        string
	Keterangan string
}

// Rujuk menyatakan penyakit termasuk kategori tata laksana awal lalu rujuk.
func (p PenyakitKonsil) Rujuk() bool { return p.Kategori == KonsilRujuk }

// SistemKonsil mengelompokkan penyakit Konsil menurut sistem tubuh (urutan sesuai berkas).
type SistemKonsil struct {
	Nama     string
	Penyakit []PenyakitKonsil
}

func loadKonsil(fsys fs.FS, c *Catalog) error {
	rows, err := readCSV(fsys, "data/klinis/konsil-penyakit.csv")
	if err != nil {
		return err
	}
	idx := map[string]int{}
	ada := map[string]bool{}
	for _, r := range rows {
		p := PenyakitKonsil{No: r["no"], Sistem: strings.TrimSpace(r["sistem"]), Kategori: r["kategori"], Nama: strings.TrimSpace(r["nama"]),
			ICD: strings.TrimSpace(r["icd10"]), Keterangan: r["keterangan"]}
		if p.No == "" || ada[p.No] || p.Sistem == "" || p.Nama == "" || (p.Kategori != KonsilTuntas && p.Kategori != KonsilRujuk) {
			return fmt.Errorf("konsil-penyakit.csv: baris %q tidak valid", p.No)
		}
		if _, ok := c.icdByCode[p.ICD]; !ok {
			return fmt.Errorf("konsil-penyakit.csv: baris %q memakai kode ICD-10 %q yang tidak ada di katalog", p.No, p.ICD)
		}
		ada[p.No] = true
		i, ok := idx[p.Sistem]
		if !ok {
			i = len(c.Konsil)
			idx[p.Sistem] = i
			c.Konsil = append(c.Konsil, SistemKonsil{Nama: p.Sistem})
		}
		c.Konsil[i].Penyakit = append(c.Konsil[i].Penyakit, p)
		c.aliases = append(c.aliases, alias{nama: p.Nama, kode: p.ICD, konsil: true, rujuk: p.Rujuk()})
	}
	return nil
}

// JumlahKonsil menghitung seluruh penyakit pada daftar Konsil.
func (c *Catalog) JumlahKonsil() int {
	n := 0
	for _, s := range c.Konsil {
		n += len(s.Penyakit)
	}
	return n
}

// PenyakitKonsilNomor mencari penyakit menurut nomor baris berkas.
func (c *Catalog) PenyakitKonsilNomor(no string) (PenyakitKonsil, bool) {
	for _, s := range c.Konsil {
		for _, p := range s.Penyakit {
			if p.No == no {
				return p, true
			}
		}
	}
	return PenyakitKonsil{}, false
}
