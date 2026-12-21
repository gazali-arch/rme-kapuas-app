package rajal

import (
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Konseling dan tes HIV serta skrining IMS pada layar pemeriksaan, menurut Playbook SATUSEHAT Modul HIV v1.0
// (Lampiran 3–10 dan tabel kesimpulan R1, R2, R3) dan Postman SATUSEHAT 36. Isian dimuat dari data/klinis/hiv-isian.csv,
// pilihan berkode dari data/klinis/hiv-kode.csv.
//
// Data HIV sensitif (AGENTS 3.2, 3.7, 13.4): isian hiv_* hanya ada di layar pemeriksaan (peran pemeriksa) dan tidak
// dibaca oleh rekam medis ringkas, layar kader, portal pasien, verifikasi QR publik, atau pengingat WhatsApp.
// Kesimpulan tes dihitung dari tabel playbook; aplikasi tidak menyampaikan hasil kepada pasien.

// prefiksHIV adalah awalan nama isian HIV pada formulir (hiv_<kode>).
const prefiksHIV = "hiv_"

// Label hasil rapid yang dipakai tabel kesimpulan (data/klinis/hiv-kode.csv, kelompok hasil_r1 dan hasil_r23).
const (
	HIVReaktif    = "Reaktif"
	HIVNonReaktif = "Non reaktif"
	HIVInvalid    = "Invalid"
)

// Kesimpulan tes HIV (data/klinis/hiv-kode.csv, kelompok kesimpulan).
const (
	HIVPositif     = "Positif"
	HIVInkonklusif = "Inkonklusif"
	HIVNegatif     = "Negatif"
)

// KodeHIV adalah satu pilihan berkode HIV. JKTidakBoleh: jenis kelamin yang tidak boleh memilih pilihan ini (catatan
// Lampiran 4: laki-laki bukan ibu hamil atau WPS; perempuan bukan LSL atau waria).
type KodeHIV struct {
	Kelompok, Sistem, Kode, Padanan, Label, JKTidakBoleh string
}

// IsianHIV adalah satu isian HIV. Jenis: pilihan, multi, titer (titer RPR 1:n).
type IsianHIV struct {
	Bagian, BagianLabel, Kode, Label, Jenis, Kelompok, KodeObs string
	Pilihan                                                    []string
}

// Isian mengembalikan nama isian formulir.
func (x IsianHIV) Isian() string { return prefiksHIV + x.Kode }

// KatalogHIV memuat isian dan pilihan berkode HIV.
type KatalogHIV struct {
	Isian []IsianHIV
	Kode  []KodeHIV
}

func loadHIV(fsys fs.FS) (KatalogHIV, error) {
	var k KatalogHIV
	rows, err := readCSV(fsys, "data/klinis/hiv-kode.csv")
	if err != nil {
		return k, err
	}
	kelompok := map[string][]string{}
	ada := map[string]bool{}
	for _, r := range rows {
		x := KodeHIV{Kelompok: r["kelompok"], Sistem: r["sistem_satusehat"], Kode: r["kode_satusehat"], Padanan: r["padanan_satusehat"], Label: r["label"], JKTidakBoleh: r["jk_tidak_boleh"]}
		kunci := x.Kelompok + "|" + x.Label
		if x.Kelompok == "" || x.Label == "" || x.Sistem == "" || x.Kode == "" || ada[kunci] || (x.JKTidakBoleh != "" && x.JKTidakBoleh != "L" && x.JKTidakBoleh != "P") {
			return k, fmt.Errorf("hiv-kode.csv: baris %q tidak valid", kunci)
		}
		ada[kunci] = true
		kelompok[x.Kelompok] = append(kelompok[x.Kelompok], x.Label)
		k.Kode = append(k.Kode, x)
	}
	if rows, err = readCSV(fsys, "data/klinis/hiv-isian.csv"); err != nil {
		return k, err
	}
	adaIsian := map[string]bool{}
	for _, r := range rows {
		x := IsianHIV{Bagian: r["bagian"], BagianLabel: r["bagian_label"], Kode: r["kode"], Label: r["label"], Jenis: r["jenis"], Kelompok: r["pilihan"], KodeObs: r["kode_observasi"]}
		x.Pilihan = kelompok[x.Kelompok]
		sah := x.Bagian != "" && x.Kode != "" && x.Label != "" && !adaIsian[x.Kode]
		switch x.Jenis {
		case "pilihan", "multi":
			sah = sah && len(x.Pilihan) > 0
		case "titer":
			sah = sah && x.Kelompok == ""
		default:
			sah = false
		}
		if !sah {
			return k, fmt.Errorf("hiv-isian.csv: baris %q tidak valid", x.Kode)
		}
		adaIsian[x.Kode] = true
		k.Isian = append(k.Isian, x)
	}
	for _, kode := range []string{"r1", "r1_ulang", "r2", "r1_konfirmasi", "r3", "hamil", "trimester", "populasi", "jenis_tes"} {
		if !adaIsian[kode] {
			return k, fmt.Errorf("hiv-isian.csv: isian %q wajib ada untuk tabel kesimpulan dan peringatan", kode)
		}
	}
	return k, nil
}

// KodeHIVTunggal mengembalikan nama isian HIV bernilai tunggal (daftar putih penyimpanan bagian "hiv").
func (c *Catalog) KodeHIVTunggal() []string {
	var out []string
	for _, x := range c.HIV.Isian {
		if x.Jenis != "multi" {
			out = append(out, x.Isian())
		}
	}
	return out
}

// KodeHIVGanda mengembalikan nama isian HIV yang boleh berisi beberapa pilihan.
func (c *Catalog) KodeHIVGanda() []string {
	var out []string
	for _, x := range c.HIV.Isian {
		if x.Jenis == "multi" {
			out = append(out, x.Isian())
		}
	}
	return out
}

// KodeHIVDari mengembalikan pilihan berkode HIV menurut kelompok dan label.
func (c *Catalog) KodeHIVDari(kelompok, label string) (KodeHIV, bool) {
	for _, x := range c.HIV.Kode {
		if x.Kelompok == kelompok && x.Label == label {
			return x, true
		}
	}
	return KodeHIV{}, false
}

// KesimpulanHIV menyimpulkan tes rapid HIV menurut tabel kesimpulan Playbook Modul HIV:
//
//	R1 reaktif, R2 reaktif, R3 reaktif            → Positif
//	R1 reaktif, R2 reaktif, R3 non reaktif        → Inkonklusif
//	R1 reaktif, R2 non reaktif, R1 ulang reaktif  → Inkonklusif
//	R1 reaktif, R2 non reaktif, R1 ulang non reaktif → Negatif
//	R1 non reaktif                                 → Negatif (tes berikutnya tidak perlu)
//
// R1 invalid diulang (Postman 36: "R1 Invalid + R1 Non Reaktif"); hasil R1 ulang menggantikan R1. Kesimpulan kosong
// bila hasil belum lengkap atau ada hasil invalid pada R2/R3 (tidak tercakup tabel; ditetapkan petugas).
func KesimpulanHIV(f map[string]string) string {
	r1 := f["hiv_r1"]
	if r1 == HIVInvalid {
		r1 = f["hiv_r1_ulang"]
	}
	switch r1 {
	case HIVNonReaktif:
		return HIVNegatif
	case HIVReaktif:
	default:
		return ""
	}
	switch f["hiv_r2"] {
	case HIVReaktif:
		switch f["hiv_r3"] {
		case HIVReaktif:
			return HIVPositif
		case HIVNonReaktif:
			return HIVInkonklusif
		}
	case HIVNonReaktif:
		switch f["hiv_r1_konfirmasi"] {
		case HIVReaktif:
			return HIVInkonklusif
		case HIVNonReaktif:
			return HIVNegatif
		}
	}
	return ""
}

// HIVTerisi menyatakan ada isian HIV pada pemeriksaan.
func HIVTerisi(e Encounter) bool {
	for k, v := range e.Fields {
		if strings.HasPrefix(k, prefiksHIV) && strings.TrimSpace(v) != "" {
			return true
		}
	}
	for k, v := range e.Multi {
		if strings.HasPrefix(k, prefiksHIV) && len(v) > 0 {
			return true
		}
	}
	return false
}

var polaTiterRPR = regexp.MustCompile(`^1:(1|2|4|8|16|32|64|128|256|512|1024|2048)$`)

// ValidasiHIV memeriksa isian HIV (galat per isian). jk adalah jenis kelamin pasien ("L", "P", atau kosong).
func (c *Catalog) ValidasiHIV(f map[string]string, multi map[string][]string, jk string) map[string]string {
	out := map[string]string{}
	for _, x := range c.HIV.Isian {
		k := x.Isian()
		switch x.Jenis {
		case "pilihan":
			if v := strings.TrimSpace(f[k]); v != "" && !contains(x.Pilihan, v) {
				out[k] = x.Label + ": pilih salah satu dari daftar."
			}
		case "titer":
			if v := strings.ReplaceAll(strings.TrimSpace(f[k]), " ", ""); v != "" && !polaTiterRPR.MatchString(v) {
				out[k] = x.Label + ": tulis sebagai 1:n, mis. 1:8."
			}
		case "multi":
			for _, v := range multi[k] {
				p, ok := c.KodeHIVDari(x.Kelompok, v)
				switch {
				case !ok:
					out[k] = x.Label + ": ada pilihan yang tidak ada di daftar."
				case jk != "" && p.JKTidakBoleh == jk:
					out[k] = x.Label + ": \"" + v + "\" tidak berlaku untuk jenis kelamin pasien (Lampiran 4 Playbook HIV)."
				}
			}
		}
	}
	if jk == "L" && f["hiv_hamil"] == "Ya" {
		out["hiv_hamil"] = "Pasien laki-laki tidak dapat berstatus hamil."
	}
	if f["hiv_trimester"] != "" && f["hiv_hamil"] != "Ya" && out["hiv_trimester"] == "" {
		out["hiv_trimester"] = "Trimester diisi bila status hamil Ya."
	}
	if f["hiv_r1_ulang"] != "" && f["hiv_r1"] != HIVInvalid && out["hiv_r1_ulang"] == "" {
		out["hiv_r1_ulang"] = "R1 ulang diisi bila R1 invalid."
	}
	r1 := f["hiv_r1"]
	if r1 == HIVInvalid {
		r1 = f["hiv_r1_ulang"]
	}
	if (f["hiv_r2"] != "" || f["hiv_r3"] != "" || f["hiv_r1_konfirmasi"] != "") && r1 != HIVReaktif {
		for _, k := range []string{"hiv_r2", "hiv_r3", "hiv_r1_konfirmasi"} {
			if f[k] != "" && out[k] == "" {
				out[k] = "Tes lanjutan hanya bila R1 reaktif; R1 non reaktif sudah berarti negatif."
			}
		}
	}
	if f["hiv_r3"] != "" && f["hiv_r2"] != HIVReaktif && out["hiv_r3"] == "" {
		out["hiv_r3"] = "R3 diperiksa bila R1 dan R2 reaktif."
	}
	if f["hiv_r1_konfirmasi"] != "" && f["hiv_r2"] != HIVNonReaktif && out["hiv_r1_konfirmasi"] == "" {
		out["hiv_r1_konfirmasi"] = "R1 ulang konfirmasi diisi bila R2 non reaktif."
	}
	return out
}

// PeringatanHIV memberi peringatan lunak bagian HIV sebelum pemeriksaan diselesaikan (hanya bila bagian HIV diisi).
func (c *Catalog) PeringatanHIV(e Encounter, p loket.Pasien) []Peringatan {
	if !HIVTerisi(e) {
		return nil
	}
	f := e.Fields
	var w []Peringatan
	add := func(k, pesan string) { w = append(w, Peringatan{k, pesan, "hiv"}) }
	if len(e.Multi["hiv_populasi"]) == 0 {
		add("hiv-populasi", "HIV: kelompok populasi belum dipilih (pilih Populasi umum bila tidak termasuk kelompok lain).")
	}
	if p.JK == "P" && f["hiv_hamil"] == "" {
		add("hiv-hamil", "HIV: status hamil pasien perempuan belum diisi.")
	}
	if f["hiv_hamil"] == "Ya" && f["hiv_trimester"] == "" {
		add("hiv-trimester", "HIV: trimester kehamilan belum diisi.")
	}
	tes := f["hiv_r1"] != ""
	if tes && f["hiv_jenis_tes"] == "" {
		add("hiv-jenis", "HIV: jenis pemeriksaan (rapid diagnostik atau combo HIV dan sifilis) belum dipilih.")
	}
	switch k := KesimpulanHIV(f); {
	case tes && k == "":
		add("hiv-lanjut", "HIV: hasil rapid belum dapat disimpulkan. Lengkapi tes lanjutan sesuai alur R1, R2, R3.")
	case k == HIVPositif:
		add("hiv-positif", "HIV: kesimpulan positif. Sampaikan hasil dengan konseling pasca tes secara langsung, lalu rujuk ke layanan PDP. Jangan menyampaikan hasil lewat pesan.")
	case k == HIVInkonklusif:
		add("hiv-inkonklusif", "HIV: kesimpulan inkonklusif. Jadwalkan tes ulang sesuai PNPK HIV dan sampaikan secara langsung.")
	}
	return w
}

// halamanHIV adalah data bagian HIV pada layar pemeriksaan.
type halamanHIV struct {
	Isian      []IsianHIV
	F          map[string]string
	Multi      map[string][]string
	Err        map[string]string
	Kesimpulan string
	Aktif      bool
	Perempuan  bool
}

// Terpilih menyatakan pilihan p tercentang pada isian ganda k. Dipakai templat.
func (h halamanHIV) Terpilih(k, p string) bool { return contains(h.Multi[k], p) }

// halamanHIVDari menyusun bagian HIV untuk layar pemeriksaan.
func (c *Catalog) halamanHIVDari(e Encounter, p loket.Pasien) *halamanHIV {
	return &halamanHIV{Isian: c.HIV.Isian, F: e.Fields, Multi: e.Multi, Err: c.ValidasiHIV(e.Fields, e.Multi, p.JK),
		Kesimpulan: KesimpulanHIV(e.Fields), Aktif: HIVTerisi(e), Perempuan: p.JK != "L"}
}
