package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

// Asuhan keperawatan (prototipe). Alur proses keperawatan: pengkajian, diagnosis keperawatan, luaran, intervensi,
// implementasi, evaluasi. Isi katalog (data/klinis/askep-contoh.csv) hanyalah CONTOH awal yang disusun agen AI dari
// pengetahuan umum keperawatan: BUKAN SDKI, SLKI, atau SIKI, dan belum ditinjau perawat. Kolom kode_resmi pada berkas disiapkan
// untuk kode SDKI, SLKI, dan SIKI bila bukunya sudah dapat dipakai; mengganti isi berkas tidak mengubah kode program.

// Jenis baris katalog asuhan keperawatan.
const (
	AskepDx         = "dx"
	AskepTanda      = "tanda"
	AskepLuaran     = "luaran"
	AskepIntervensi = "intervensi"
)

// ButirAskep adalah satu butir katalog (tanda, luaran, atau intervensi).
type ButirAskep struct {
	ID, Teks, KodeResmi string // ID: awalan T, L, atau I diikuti nomor urut
}

// DiagnosisAskep adalah satu diagnosis keperawatan contoh beserta tanda, luaran, dan intervensinya.
type DiagnosisAskep struct {
	Kode, Nama, KodeResmi, Sumber string
	Tanda, Luaran, Intervensi     []ButirAskep
}

// OpsiEvaluasiAskep adalah pilihan hasil evaluasi.
var OpsiEvaluasiAskep = []string{"Teratasi", "Teratasi sebagian", "Belum teratasi", "Muncul masalah baru"}

func loadAskep(fsys fs.FS) ([]DiagnosisAskep, error) {
	rows, err := readCSV(fsys, "data/klinis/askep-contoh.csv")
	if err != nil {
		return nil, err
	}
	idx := map[string]int{}
	var out []DiagnosisAskep
	for _, r := range rows {
		k, jenis, teks := r["dx_kode"], r["jenis"], strings.TrimSpace(r["teks"])
		urut, err := strconv.Atoi(r["urut"])
		if k == "" || teks == "" || err != nil {
			return nil, fmt.Errorf("askep-contoh.csv: baris %q tidak valid", k)
		}
		i, ok := idx[k]
		if jenis == AskepDx {
			if ok {
				return nil, fmt.Errorf("askep-contoh.csv: diagnosis %q ganda", k)
			}
			idx[k] = len(out)
			out = append(out, DiagnosisAskep{Kode: k, Nama: teks, KodeResmi: r["kode_resmi"], Sumber: r["sumber"]})
			continue
		}
		if !ok {
			return nil, fmt.Errorf("askep-contoh.csv: butir %q mendahului baris diagnosis %q", teks, k)
		}
		b := ButirAskep{Teks: teks, KodeResmi: r["kode_resmi"]}
		switch jenis {
		case AskepTanda:
			b.ID = "T" + strconv.Itoa(urut)
			out[i].Tanda = append(out[i].Tanda, b)
		case AskepLuaran:
			b.ID = "L" + strconv.Itoa(urut)
			out[i].Luaran = append(out[i].Luaran, b)
		case AskepIntervensi:
			b.ID = "I" + strconv.Itoa(urut)
			out[i].Intervensi = append(out[i].Intervensi, b)
		default:
			return nil, fmt.Errorf("askep-contoh.csv: jenis %q tidak dikenal", jenis)
		}
	}
	for _, d := range out {
		if len(d.Luaran) == 0 || len(d.Intervensi) == 0 {
			return nil, fmt.Errorf("askep-contoh.csv: diagnosis %q tanpa luaran atau intervensi", d.Kode)
		}
	}
	return out, nil
}

// KodeAskep mengembalikan isian tunggal dan isian pilihan ganda asuhan keperawatan (daftar putih penyimpanan).
func (c *Catalog) KodeAskep() (tunggal, ganda []string) {
	tunggal = []string{"ak_pengkajian"}
	for _, d := range c.Askep {
		for _, s := range []string{"pilih", "penyebab", "bukti", "target", "implementasi", "evaluasi", "evaluasi_ket"} {
			tunggal = append(tunggal, "ak_"+d.Kode+"_"+s)
		}
		ganda = append(ganda, "ak_"+d.Kode+"_luaran", "ak_"+d.Kode+"_intervensi")
	}
	return tunggal, ganda
}

// AskepTerisi menyatakan ada isian asuhan keperawatan yang diisi.
func AskepTerisi(e Encounter) bool {
	if strings.TrimSpace(e.Fields["ak_pengkajian"]) != "" {
		return true
	}
	for k, v := range e.Fields {
		if strings.HasPrefix(k, "ak_") && v != "" {
			return true
		}
	}
	return false
}

// DiagnosisDipilih mengembalikan diagnosis keperawatan yang ditandai pada kunjungan.
func (c *Catalog) DiagnosisDipilih(e Encounter) []DiagnosisAskep {
	var out []DiagnosisAskep
	for _, d := range c.Askep {
		if e.Fields["ak_"+d.Kode+"_pilih"] == "ya" {
			out = append(out, d)
		}
	}
	return out
}

// PeringatanAskep memeriksa asuhan keperawatan (lunak): diagnosis yang ditandai tanpa penyebab, luaran, intervensi, atau
// evaluasi, dan pilihan di luar katalog.
func (c *Catalog) PeringatanAskep(e Encounter) []Peringatan {
	var w []Peringatan
	for _, d := range c.DiagnosisDipilih(e) {
		p := "ak_" + d.Kode + "_"
		switch {
		case len(e.Multi[p+"luaran"]) == 0:
			w = append(w, Peringatan{"askep-luaran-" + d.Kode, "Asuhan keperawatan \"" + d.Nama + "\": luaran belum dipilih.", "askep"})
		case len(e.Multi[p+"intervensi"]) == 0:
			w = append(w, Peringatan{"askep-intervensi-" + d.Kode, "Asuhan keperawatan \"" + d.Nama + "\": intervensi belum dipilih.", "askep"})
		}
		if strings.TrimSpace(e.Fields[p+"implementasi"]) == "" {
			w = append(w, Peringatan{"askep-implementasi-" + d.Kode, "Asuhan keperawatan \"" + d.Nama + "\": implementasi belum dicatat.", "askep"})
		}
		ev := e.Fields[p+"evaluasi"]
		if ev == "" {
			w = append(w, Peringatan{"askep-evaluasi-" + d.Kode, "Asuhan keperawatan \"" + d.Nama + "\": evaluasi belum dipilih.", "askep"})
		} else if !contains(OpsiEvaluasiAskep, ev) {
			w = append(w, Peringatan{"askep-evaluasi-pilihan-" + d.Kode, "Asuhan keperawatan \"" + d.Nama + "\": pilihan evaluasi tidak dikenal.", "askep"})
		}
		for _, x := range []struct {
			kunci string
			butir []ButirAskep
		}{{"luaran", d.Luaran}, {"intervensi", d.Intervensi}} {
			for _, v := range e.Multi[p+x.kunci] {
				ada := false
				for _, b := range x.butir {
					ada = ada || b.ID == v
				}
				if !ada {
					w = append(w, Peringatan{"askep-" + x.kunci + "-tidak-dikenal-" + d.Kode, "Asuhan keperawatan \"" + d.Nama + "\": ada pilihan " + x.kunci + " di luar katalog.", "askep"})
					break
				}
			}
		}
	}
	return w
}

// halamanAskep adalah data bagian asuhan keperawatan pada layar pemeriksaan.
type halamanAskep struct {
	Katalog  []DiagnosisAskep
	Evaluasi []string
	Aktif    bool
	Dipilih  int
}

func (c *Catalog) halamanAskep(e Encounter) *halamanAskep {
	return &halamanAskep{Katalog: c.Askep, Evaluasi: OpsiEvaluasiAskep, Aktif: AskepTerisi(e), Dipilih: len(c.DiagnosisDipilih(e))}
}

// PilihAskep menyatakan butir katalog ikut terpilih pada isian pilihan ganda (dipakai templat).
func PilihAskep(terpilih []string, id string) bool { return contains(terpilih, id) }
