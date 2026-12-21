package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

// Riwayat dan faktor risiko PTM (Playbook SATUSEHAT Skrining PTM, kuesioner Q0013 "Faktor Risiko PTM"): merokok, paparan
// asap rokok, konsumsi gula, garam, dan minyak, sayur dan buah, aktivitas fisik, dan alkohol. Dimuat dari
// data/klinis/ptm-faktor-risiko.csv. Aplikasi hanya mencatat jawaban; tidak menghitung skor risiko.

// prefiksFaktor adalah awalan nama isian faktor risiko PTM pada formulir (fr_<kode>).
const prefiksFaktor = "fr_"

// FaktorRisikoPTM adalah satu pertanyaan faktor risiko PTM. KodePilihan sejajar dengan Pilihan (kode SATUSEHAT jawaban,
// boleh kosong bila jawaban bertipe boolean). LinkID adalah nomor butir pada kuesioner SATUSEHAT.
type FaktorRisikoPTM struct {
	Kode, LinkID, Label, Jenis, Sumber string
	Pilihan, KodePilihan               []string
	Min, Maks                          int
}

// Isian mengembalikan nama isian formulir pertanyaan ini.
func (x FaktorRisikoPTM) Isian() string { return prefiksFaktor + x.Kode }

func loadFaktorPTM(fsys fs.FS) ([]FaktorRisikoPTM, error) {
	const nama = "ptm-faktor-risiko.csv"
	rows, err := readCSV(fsys, "data/klinis/"+nama)
	if err != nil {
		return nil, err
	}
	out := make([]FaktorRisikoPTM, 0, len(rows))
	ada := map[string]bool{}
	for _, r := range rows {
		x := FaktorRisikoPTM{Kode: r["kode"], LinkID: r["link_id"], Label: r["label"], Jenis: r["jenis"], Sumber: r["sumber"]}
		if r["pilihan"] != "" {
			x.Pilihan = strings.Split(r["pilihan"], ";")
		}
		if r["kode_pilihan"] != "" {
			x.KodePilihan = strings.Split(r["kode_pilihan"], ";")
		}
		var e1, e2 error
		if x.Jenis == "angka" {
			x.Min, e1 = strconv.Atoi(r["min"])
			x.Maks, e2 = strconv.Atoi(r["maks"])
		}
		sah := x.Kode != "" && x.LinkID != "" && x.Label != "" && !ada[x.Kode] && e1 == nil && e2 == nil
		switch x.Jenis {
		case "pilihan":
			sah = sah && len(x.Pilihan) > 0 && (len(x.KodePilihan) == 0 || len(x.KodePilihan) == len(x.Pilihan))
		case "angka":
			sah = sah && x.Min <= x.Maks && len(x.Pilihan) == 0
		default:
			sah = false
		}
		if !sah {
			return nil, fmt.Errorf("%s: baris %q tidak valid", nama, x.Kode)
		}
		ada[x.Kode] = true
		out = append(out, x)
	}
	return out, nil
}

// KodeFaktorPTM mengembalikan seluruh isian faktor risiko PTM (ditambahkan pada daftar putih bagian PTM).
func (c *Catalog) KodeFaktorPTM() []string {
	out := make([]string, 0, len(c.PTMFaktor))
	for _, x := range c.PTMFaktor {
		out = append(out, x.Isian())
	}
	return out
}

// KodeJawabanFaktor mengembalikan kode SATUSEHAT jawaban satu pertanyaan faktor risiko (kosong bila tidak ada kodenya).
func (c *Catalog) KodeJawabanFaktor(kode, jawaban string) string {
	for _, x := range c.PTMFaktor {
		if x.Kode != kode {
			continue
		}
		for i, p := range x.Pilihan {
			if p == jawaban && i < len(x.KodePilihan) {
				return x.KodePilihan[i]
			}
		}
	}
	return ""
}

// ValidasiFaktorPTM memeriksa penulisan jawaban faktor risiko yang terisi (galat per isian).
func (c *Catalog) ValidasiFaktorPTM(f map[string]string) map[string]string {
	out := map[string]string{}
	for _, x := range c.PTMFaktor {
		v := strings.TrimSpace(f[x.Isian()])
		if v == "" {
			continue
		}
		switch x.Jenis {
		case "pilihan":
			if !contains(x.Pilihan, v) {
				out[x.Isian()] = x.Label + ": pilih salah satu dari daftar."
			}
		case "angka":
			if !angkaAntara(v, x.Min, x.Maks) {
				out[x.Isian()] = fmt.Sprintf("%s: isi angka %d sampai %d.", x.Label, x.Min, x.Maks)
			}
		}
	}
	if f["fr_merokok"] == "Tidak" {
		for _, k := range []string{"fr_batang", "fr_lama_merokok"} {
			if strings.TrimSpace(f[k]) != "" && out[k] == "" {
				out[k] = "Diisi, tetapi \"Pernah merokok\" dijawab Tidak."
			}
		}
	}
	return out
}

// PeringatanFaktorPTM memberi peringatan lunak bila faktor risiko PTM belum ditanyakan atau jawaban merokok belum lengkap.
func (c *Catalog) PeringatanFaktorPTM(f map[string]string) []Peringatan {
	var w []Peringatan
	terisi := 0
	for _, x := range c.PTMFaktor {
		if strings.TrimSpace(f[x.Isian()]) != "" {
			terisi++
		}
	}
	switch {
	case terisi == 0:
		w = append(w, Peringatan{"ptm-faktor", "Skrining PTM: riwayat dan faktor risiko (merokok, gula, garam, minyak, sayur dan buah, aktivitas fisik, alkohol) belum ditanyakan.", "ptm"})
	case f["fr_merokok"] == "Ya" && (strings.TrimSpace(f["fr_batang"]) == "" || strings.TrimSpace(f["fr_lama_merokok"]) == ""):
		w = append(w, Peringatan{"ptm-merokok", "Skrining PTM: peserta pernah merokok; isi jumlah batang per hari dan lama merokok.", "ptm"})
	}
	return w
}
