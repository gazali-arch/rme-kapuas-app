package rajal

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Tindakan medis terstruktur dari data/klinis/tindakan.csv (berversi). Kode ICD-9-CM dan KPTL tidak ditulis di kode
// (AGENTS 10.3). Tiap tindakan menunjuk satu kode tarif retribusi untuk usulan Kasir.

// TindakanDef adalah satu tindakan yang dapat dicatat.
type TindakanDef struct {
	Versi, Kode, Nama, ICD9, KPTL, Tarif, Keterangan string
}

// Tindakan adalah tindakan yang dicatat pada kunjungan. Nama dan kode disalin saat dicatat agar rekam medis tidak
// berubah bila katalog diperbarui.
type Tindakan struct {
	Kode  string `json:"kode"`
	Nama  string `json:"nama"`
	ICD9  string `json:"icd9cm,omitempty"`
	KPTL  string `json:"kptl,omitempty"`
	Versi string `json:"versi"`
	Qty   int    `json:"qty"`
}

// MaksQtyTindakan adalah batas jumlah satu tindakan per kunjungan.
const MaksQtyTindakan = 32

func loadTindakan(fsys fs.FS) ([]TindakanDef, error) {
	rows, err := readCSV(fsys, "data/klinis/tindakan.csv")
	if err != nil {
		return nil, err
	}
	var out []TindakanDef
	ada := map[string]bool{}
	for i, r := range rows {
		d := TindakanDef{Versi: r["versi"], Kode: r["kode"], Nama: r["nama"], ICD9: r["icd9cm"], KPTL: r["kptl"], Tarif: r["tarif"], Keterangan: r["keterangan"]}
		if d.Versi == "" || d.Kode == "" || d.Nama == "" || ada[d.Kode] {
			return nil, fmt.Errorf("tindakan.csv baris %d tidak valid", i+2)
		}
		ada[d.Kode] = true
		out = append(out, d)
	}
	return out, nil
}

// TindakanByKode mengembalikan definisi tindakan.
func (c *Catalog) TindakanByKode(kode string) (TindakanDef, bool) {
	for _, d := range c.Tindakan {
		if d.Kode == kode {
			return d, true
		}
	}
	return TindakanDef{}, false
}

// TambahTindakan mencatat tindakan; bila sudah ada, jumlahnya ditambah.
func (s *Store) TambahTindakan(vid, kode string, qty int, oleh audit.Pelaku) error {
	d, ok := s.Cat.TindakanByKode(kode)
	if !ok {
		return errors.New("tindakan tidak dikenal")
	}
	if qty < 1 || qty > MaksQtyTindakan {
		return fmt.Errorf("jumlah tindakan harus antara 1 dan %d", MaksQtyTindakan)
	}
	return s.edit(vid, oleh, "CREATE tindakan "+kode, func(e *Encounter) error {
		for i := range e.Tindakan {
			if e.Tindakan[i].Kode == kode {
				if e.Tindakan[i].Qty+qty > MaksQtyTindakan {
					return fmt.Errorf("jumlah tindakan harus antara 1 dan %d", MaksQtyTindakan)
				}
				e.Tindakan[i].Qty += qty
				return nil
			}
		}
		e.Tindakan = append(e.Tindakan, Tindakan{Kode: d.Kode, Nama: d.Nama, ICD9: d.ICD9, KPTL: d.KPTL, Versi: d.Versi, Qty: qty})
		return nil
	})
}

// HapusTindakan membuang tindakan dari draf pemeriksaan.
func (s *Store) HapusTindakan(vid string, idx int, oleh audit.Pelaku) error {
	return s.edit(vid, oleh, "UPDATE tindakan", func(e *Encounter) error {
		if idx < 0 || idx >= len(e.Tindakan) {
			return errors.New("baris tindakan tidak ditemukan")
		}
		e.Tindakan = append(e.Tindakan[:idx], e.Tindakan[idx+1:]...)
		return nil
	})
}

// TindakanTanpaKode mengembalikan nama tindakan yang belum punya kode ICD-9-CM (peringatan kesiapan SATUSEHAT).
func TindakanTanpaKode(e Encounter) []string {
	var out []string
	for _, t := range e.Tindakan {
		if strings.TrimSpace(t.ICD9) == "" {
			out = append(out, t.Nama)
		}
	}
	return out
}
