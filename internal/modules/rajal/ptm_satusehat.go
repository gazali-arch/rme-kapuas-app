package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
)

// Padanan interpretasi pengukuran PTM ke terminologi SATUSEHAT (Lampiran Terminologi Skrining PTM, disunting
// 19 November 2024, Tabel 1–12, 22 dan 25). Berkas data/klinis/ptm-interpretasi-satusehat.csv memuat rentang menurut
// lampiran itu, BUKAN ambang klinis aplikasi. Ambang yang dipakai layar tetap data/klinis/ambang-ckg.csv. Berkas ini
// hanya dipakai saat menyusun Observation.interpretation pada bridging SATUSEHAT (belum aktif).
// Nilai min/max memakai persepuluhan satuan (IMT 18,5 = 185; GDS 140 mg/dL = 1400; HbA1c 5,7% = 57).

// InterpretasiSatusehat adalah satu rentang interpretasi beserta kode SATUSEHAT-nya.
type InterpretasiSatusehat struct {
	Parameter, JK, Sistem, Kode, Padanan, Label, Satuan string
	Urut, Min, Max, Tabel                               int
}

func loadInterpretasiPTM(fsys fs.FS) ([]InterpretasiSatusehat, error) {
	return loadInterpretasi(fsys, "ptm-interpretasi-satusehat.csv")
}

// loadInterpretasi memuat berkas rentang interpretasi SATUSEHAT berkolom sama (PTM dan Gizi) dari data/klinis.
func loadInterpretasi(fsys fs.FS, nama string) ([]InterpretasiSatusehat, error) {
	rows, err := readCSV(fsys, "data/klinis/"+nama)
	if err != nil {
		return nil, err
	}
	out := make([]InterpretasiSatusehat, 0, len(rows))
	akhir := map[string]int{} // batas atas rentang sebelumnya per parameter dan jenis kelamin
	for _, r := range rows {
		var n [4]int
		for i, k := range []string{"urut", "min", "max", "tabel_lampiran"} {
			v, err := strconv.Atoi(r[k])
			if err != nil {
				return nil, fmt.Errorf("%s: kolom %s tidak valid pada %q", nama, k, r["parameter"])
			}
			n[i] = v
		}
		x := InterpretasiSatusehat{Parameter: r["parameter"], JK: r["jk"], Sistem: r["sistem_satusehat"],
			Kode: r["kode_satusehat"], Padanan: r["padanan_satusehat"], Label: r["label"], Satuan: r["satuan"],
			Urut: n[0], Min: n[1], Max: n[2], Tabel: n[3]}
		if x.Parameter == "" || x.Sistem == "" || x.Kode == "" || x.Label == "" || x.Min > x.Max {
			return nil, fmt.Errorf("%s: baris %q tidak valid", nama, x.Parameter)
		}
		kunci := x.Parameter + "|" + x.JK
		if prev, ada := akhir[kunci]; ada && x.Min != prev+1 {
			return nil, fmt.Errorf("%s: rentang %q tidak menyambung (min %d, sebelumnya berakhir %d)", nama, x.Parameter, x.Min, prev)
		}
		akhir[kunci] = x.Max
		out = append(out, x)
	}
	return out, nil
}

// InterpretasiPTMSatusehat mencari rentang SATUSEHAT untuk satu hasil pengukuran (persepuluhan satuan). Parameter
// yang bergantung jenis kelamin (lingkar_pinggang) memakai jk "L" atau "P"; parameter lain mengabaikan jk. Hasil
// di luar rentang lampiran (misalnya GDP di bawah 70 mg/dL) tidak punya padanan: ok=false.
func (c *Catalog) InterpretasiPTMSatusehat(parameter, jk string, nilai int) (InterpretasiSatusehat, bool) {
	return cariInterpretasi(c.PTMInterpretasi, parameter, jk, nilai)
}

func cariInterpretasi(daftar []InterpretasiSatusehat, parameter, jk string, nilai int) (InterpretasiSatusehat, bool) {
	for _, x := range daftar {
		if x.Parameter != parameter || (x.JK != "" && x.JK != jk) {
			continue
		}
		if nilai >= x.Min && nilai <= x.Max {
			return x, true
		}
	}
	return InterpretasiSatusehat{}, false
}
