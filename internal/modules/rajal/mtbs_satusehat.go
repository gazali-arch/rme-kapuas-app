package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
)

// Padanan klasifikasi MTBS ke terminologi SATUSEHAT (Lampiran Terminologi Manajemen Terpadu Balita Sakit,
// Tabel 1–9). Klasifikasi yang tidak ada di lampiran (gawat, batuk, anemia, infeksi, ikterus, berat badan dan ASI)
// sengaja tidak punya baris: kode tidak boleh diisi dari dugaan. Dipakai nanti pada bridging, belum aktif di layar.

// PadananMTBS adalah satu kode SATUSEHAT untuk satu klasifikasi MTBS. Kondisi terisi bila satu klasifikasi punya
// beberapa kode menurut keadaan (endemisitas malaria, lokasi komplikasi campak); kosong bila kodenya tunggal.
type PadananMTBS struct {
	Klasifikasi, Kondisi, Sistem, Kode, Padanan string
	Tabel                                       int
}

func loadPadananMTBS(fsys fs.FS, domain []DomainMTBS) (map[string][]PadananMTBS, error) {
	const nama = "mtbs-padanan-satusehat.csv"
	rows, err := readCSV(fsys, "data/klinis/"+nama)
	if err != nil {
		return nil, err
	}
	dikenal := map[string]bool{}
	for _, d := range domain {
		for _, k := range d.Klasifikasi {
			dikenal[k.Kode] = true
		}
	}
	out := map[string][]PadananMTBS{}
	sudah := map[string]bool{}
	for _, r := range rows {
		tabel, errTabel := strconv.Atoi(r["tabel_lampiran"])
		kunci := r["klasifikasi"] + "|" + r["kondisi"]
		if !dikenal[r["klasifikasi"]] || r["sistem_satusehat"] == "" || r["kode_satusehat"] == "" || errTabel != nil || sudah[kunci] {
			return nil, fmt.Errorf("%s: baris %q tidak valid", nama, r["klasifikasi"])
		}
		sudah[kunci] = true
		out[r["klasifikasi"]] = append(out[r["klasifikasi"]], PadananMTBS{Klasifikasi: r["klasifikasi"], Kondisi: r["kondisi"],
			Sistem: r["sistem_satusehat"], Kode: r["kode_satusehat"], Padanan: r["padanan_satusehat"], Tabel: tabel})
	}
	return out, nil
}

// PadananSatusehatMTBS mengembalikan kode SATUSEHAT untuk satu klasifikasi MTBS (misalnya "DIARE_S_2"). Hasil kosong
// berarti klasifikasi itu belum punya padanan di lampiran.
func (c *Catalog) PadananSatusehatMTBS(kodeKlasifikasi string) []PadananMTBS {
	return c.MTBSPadanan[kodeKlasifikasi]
}
