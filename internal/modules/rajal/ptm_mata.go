package rajal

import (
	"fmt"
	"io/fs"
	"strings"
)

// Pemeriksaan mata dan telinga pada skrining PTM (Playbook SATUSEHAT Skrining PTM, deteksi dini gangguan penglihatan dan
// pendengaran): tajam penglihatan Snellen dan pinhole per mata, shadow test, tes berbisik, serumen impaksi, dan OMSK per
// telinga. Dimuat dari data/klinis/ptm-mata-telinga.csv; pilihan tajam penglihatan dari data/klinis/ptm-visus.csv. Aplikasi
// hanya mencatat; satu-satunya tafsiran adalah interpretasi pinhole yang ditulis apa adanya dari lampiran terminologi PTM.

// prefiksMata adalah awalan nama isian mata dan telinga pada formulir (mt_<kode>).
const prefiksMata = "mt_"

// jenisVisus adalah jenis isian yang pilihannya diambil dari daftar tajam penglihatan.
const jenisVisus = "visus"

// Visus adalah satu pilihan tajam penglihatan. Pembilang dan penyebut kosong untuk pemeriksaan lanjutan bila buta.
type Visus struct {
	Label, Pembilang, Penyebut, KodeLanjutan, PadananLanjutan, InterpPinhole, KodeInterpPinhole string
}

func loadVisus(fsys fs.FS) ([]Visus, error) {
	const nama = "ptm-visus.csv"
	rows, err := readCSV(fsys, "data/klinis/"+nama)
	if err != nil {
		return nil, err
	}
	out := make([]Visus, 0, len(rows))
	ada := map[string]bool{}
	for _, r := range rows {
		x := Visus{Label: r["label"], Pembilang: r["pembilang"], Penyebut: r["penyebut"], KodeLanjutan: r["kode_lanjutan"],
			PadananLanjutan: r["padanan_lanjutan"], InterpPinhole: r["interp_pinhole"], KodeInterpPinhole: r["kode_interp_pinhole"]}
		rasio := x.Pembilang != "" && x.Penyebut != ""
		if x.Label == "" || ada[x.Label] || rasio == (x.KodeLanjutan != "") || (x.InterpPinhole == "") != (x.KodeInterpPinhole == "") {
			return nil, fmt.Errorf("%s: baris %q tidak valid", nama, x.Label)
		}
		ada[x.Label] = true
		out = append(out, x)
	}
	return out, nil
}

func loadMataTelinga(fsys fs.FS, visus []Visus) ([]FaktorRisikoPTM, error) {
	const nama = "ptm-mata-telinga.csv"
	rows, err := readCSV(fsys, "data/klinis/"+nama)
	if err != nil {
		return nil, err
	}
	var label []string
	for _, v := range visus {
		label = append(label, v.Label)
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
		sah := x.Kode != "" && x.Label != "" && !ada[x.Kode] && (x.LinkID == "mata" || x.LinkID == "telinga")
		switch x.Jenis {
		case jenisVisus:
			sah = sah && len(x.Pilihan) == 0
			x.Pilihan = label
		case "pilihan":
			sah = sah && len(x.Pilihan) > 0 && (len(x.KodePilihan) == 0 || len(x.KodePilihan) == len(x.Pilihan))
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

// IsianMata mengembalikan nama isian formulir pemeriksaan mata dan telinga.
func IsianMata(kode string) string { return prefiksMata + kode }

// KodeMataTelinga mengembalikan seluruh isian mata dan telinga (ditambahkan pada daftar putih bagian PTM).
func (c *Catalog) KodeMataTelinga() []string {
	out := make([]string, 0, len(c.PTMMata))
	for _, x := range c.PTMMata {
		out = append(out, IsianMata(x.Kode))
	}
	return out
}

// VisusDari mencari pilihan tajam penglihatan menurut label.
func (c *Catalog) VisusDari(label string) (Visus, bool) {
	for _, v := range c.PTMVisus {
		if v.Label == label {
			return v, true
		}
	}
	return Visus{}, false
}

// ValidasiMataTelinga memeriksa jawaban pemeriksaan mata dan telinga yang terisi (galat per isian).
func (c *Catalog) ValidasiMataTelinga(f map[string]string) map[string]string {
	out := map[string]string{}
	for _, x := range c.PTMMata {
		k := IsianMata(x.Kode)
		if v := strings.TrimSpace(f[k]); v != "" && !contains(x.Pilihan, v) {
			out[k] = x.Label + ": pilih salah satu dari daftar."
		}
	}
	return out
}

// HasilPinhole adalah interpretasi pinhole satu mata menurut lampiran terminologi PTM.
type HasilPinhole struct {
	Mata, Nilai, Interpretasi, Kode string
}

// InterpretasiPinhole mengembalikan interpretasi pinhole yang terisi (kanan lalu kiri). Pilihan tanpa interpretasi di
// lampiran (di bawah 3/60) tidak ditafsirkan.
func (c *Catalog) InterpretasiPinhole(f map[string]string) []HasilPinhole {
	var out []HasilPinhole
	for _, m := range []struct{ kode, nama string }{{"pinhole_ka", "Mata kanan"}, {"pinhole_ki", "Mata kiri"}} {
		v, ok := c.VisusDari(f[IsianMata(m.kode)])
		if ok && v.InterpPinhole != "" {
			out = append(out, HasilPinhole{Mata: m.nama, Nilai: v.Label, Interpretasi: v.InterpPinhole, Kode: v.KodeInterpPinhole})
		}
	}
	return out
}
