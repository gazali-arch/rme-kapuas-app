package rajal

import (
	"fmt"
	"io/fs"
)

// Daftar komplikasi atau penyulit kehamilan menurut Lampiran Terminologi ANC SATUSEHAT (disunting 1 November 2024),
// Tabel 2, dari data/klinis/anc-komplikasi-icd10.csv. Tiap baris adalah kode ICD-10 yang dipakai SATUSEHAT untuk
// komplikasi kehamilan, dengan nama singkat dari lampiran dan trimester pemakaian ("1" atau "2-3"). Aplikasi tidak
// menetapkan diagnosis; daftar ini dipakai nanti pada bridging dan untuk menandai diagnosis kehamilan.

// KomplikasiANC adalah satu kode komplikasi kehamilan pada lampiran ANC.
type KomplikasiANC struct {
	Kode, DisplayLampiran, Deskripsi, Trimester string
}

func loadKomplikasiANC(fsys fs.FS, icd map[string]*ICD) ([]KomplikasiANC, error) {
	const nama = "anc-komplikasi-icd10.csv"
	rows, err := readCSV(fsys, "data/klinis/"+nama)
	if err != nil {
		return nil, err
	}
	out := make([]KomplikasiANC, 0, len(rows))
	ada := map[string]bool{}
	for _, r := range rows {
		x := KomplikasiANC{Kode: r["kode_icd10"], DisplayLampiran: r["display_lampiran"], Deskripsi: r["deskripsi"], Trimester: r["trimester"]}
		if icd[x.Kode] == nil {
			return nil, fmt.Errorf("%s: kode %q tidak ada di data/terminologi/icd10.csv", nama, x.Kode)
		}
		if x.Deskripsi == "" || (x.Trimester != "1" && x.Trimester != "2-3") || ada[x.Kode] {
			return nil, fmt.Errorf("%s: baris %q tidak valid", nama, x.Kode)
		}
		ada[x.Kode] = true
		out = append(out, x)
	}
	return out, nil
}

// KomplikasiKehamilan mencari kode ICD-10 pada daftar komplikasi kehamilan lampiran ANC.
func (c *Catalog) KomplikasiKehamilan(kode string) (KomplikasiANC, bool) {
	for _, x := range c.ANCKomplikasi {
		if x.Kode == kode {
			return x, true
		}
	}
	return KomplikasiANC{}, false
}
