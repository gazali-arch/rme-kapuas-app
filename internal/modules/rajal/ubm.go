package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"
)

// Layanan Upaya Berhenti Merokok (UBM) sebagai sub-layanan Kunjungan Sehat, menurut Buku Panduan SATUSEHAT (Playbook) UBM
// (repo referensi satusehat/interoperabilitas/buku-panduan-playbook-ubm-v1-1.pdf) dan Juknis Layanan Konseling UBM 2021.
// Isian dimuat dari data/klinis/ubm-isian.csv; pilihan berkode dari data/klinis/ubm-kode.csv (Lampiran 1–23 playbook);
// interpretasi skor Fagerstrom, Penn-State, dan kadar CO dari data/klinis/ubm-interpretasi-satusehat.csv (Lampiran 6–8).
// Aplikasi hanya mencatat dan menampilkan interpretasi lampiran; keputusan konseling dan farmakoterapi oleh petugas.

// SubLayananUBM adalah nilai sub-layanan Kunjungan Sehat untuk UBM.
const SubLayananUBM = "ubm"

// prefiksUBM adalah awalan nama isian UBM pada formulir (ubm_<kode>).
const prefiksUBM = "ubm_"

// KodeUBM adalah satu pilihan berkode pada lampiran playbook UBM.
type KodeUBM struct {
	Kelompok, Sistem, Kode, Padanan, Label string
	Lampiran                               int
}

// IsianUBM adalah satu isian UBM. Jenis: angka, pilihan, multi (beberapa pilihan), tanggal. Untuk tanggal, Min dan Maks
// adalah selisih hari terhadap hari layanan (negatif berarti ke belakang). Kelompok terisi bila pilihan berasal dari
// ubm-kode.csv; bila tidak, Pilihan berisi pilihan tetap dari kolom pilihan.
type IsianUBM struct {
	Bagian, BagianLabel, Kode, Label, Jenis, Kelompok string
	Pilihan                                           []string
	Min, Maks                                         int
}

// Isian mengembalikan nama isian formulir.
func (x IsianUBM) Isian() string { return prefiksUBM + x.Kode }

// BagianUBM mengelompokkan isian UBM.
type BagianUBM struct {
	Kode, Label string
	Isian       []IsianUBM
}

// KatalogUBM memuat isian, pilihan berkode, dan interpretasi skor UBM.
type KatalogUBM struct {
	Bagian       []BagianUBM
	Kode         []KodeUBM
	Interpretasi []InterpretasiSatusehat
}

func loadUBM(fsys fs.FS) (KatalogUBM, error) {
	var k KatalogUBM
	rows, err := readCSV(fsys, "data/klinis/ubm-kode.csv")
	if err != nil {
		return k, err
	}
	kelompok := map[string][]string{}
	adaKode := map[string]bool{}
	for _, r := range rows {
		lamp, errLamp := strconv.Atoi(r["lampiran"])
		x := KodeUBM{Kelompok: r["kelompok"], Sistem: r["sistem_satusehat"], Kode: r["kode_satusehat"], Padanan: r["padanan_satusehat"], Label: r["label"], Lampiran: lamp}
		kunci := x.Kelompok + "|" + x.Label
		if x.Kelompok == "" || x.Sistem == "" || x.Kode == "" || x.Label == "" || errLamp != nil || adaKode[kunci] {
			return k, fmt.Errorf("ubm-kode.csv: baris %q tidak valid", kunci)
		}
		adaKode[kunci] = true
		kelompok[x.Kelompok] = append(kelompok[x.Kelompok], x.Label)
		k.Kode = append(k.Kode, x)
	}
	rows, err = readCSV(fsys, "data/klinis/ubm-isian.csv")
	if err != nil {
		return k, err
	}
	ada := map[string]bool{}
	for _, r := range rows {
		x := IsianUBM{Bagian: r["bagian"], BagianLabel: r["bagian_label"], Kode: r["kode"], Label: r["label"], Jenis: r["jenis"]}
		var e1, e2 error
		if r["min"] != "" || r["maks"] != "" {
			x.Min, e1 = strconv.Atoi(r["min"])
			x.Maks, e2 = strconv.Atoi(r["maks"])
		}
		switch {
		case r["pilihan"] == "":
		case kelompok[r["pilihan"]] != nil:
			x.Kelompok, x.Pilihan = r["pilihan"], kelompok[r["pilihan"]]
		default:
			x.Pilihan = strings.Split(r["pilihan"], ";")
		}
		sah := x.Bagian != "" && x.Kode != "" && x.Label != "" && !ada[x.Kode] && e1 == nil && e2 == nil
		switch x.Jenis {
		case "angka", "tanggal":
			sah = sah && len(x.Pilihan) == 0 && r["min"] != "" && x.Min <= x.Maks
		case "pilihan", "multi":
			sah = sah && len(x.Pilihan) > 0
		default:
			sah = false
		}
		if !sah {
			return k, fmt.Errorf("ubm-isian.csv: baris %q tidak valid", x.Kode)
		}
		ada[x.Kode] = true
		if len(k.Bagian) == 0 || k.Bagian[len(k.Bagian)-1].Kode != x.Bagian {
			k.Bagian = append(k.Bagian, BagianUBM{Kode: x.Bagian, Label: x.BagianLabel})
		}
		b := &k.Bagian[len(k.Bagian)-1]
		b.Isian = append(b.Isian, x)
	}
	if k.Interpretasi, err = loadInterpretasi(fsys, "ubm-interpretasi-satusehat.csv"); err != nil {
		return k, err
	}
	return k, nil
}

// semua mengembalikan seluruh isian UBM.
func (k KatalogUBM) semua() []IsianUBM {
	var out []IsianUBM
	for _, b := range k.Bagian {
		out = append(out, b.Isian...)
	}
	return out
}

// KodeUBMTunggal dan KodeUBMGanda mengembalikan nama isian UBM untuk daftar putih penyimpanan (isian tunggal dan ganda).
func (c *Catalog) KodeUBMTunggal() []string {
	var out []string
	for _, x := range c.UBM.semua() {
		if x.Jenis != "multi" {
			out = append(out, x.Isian())
		}
	}
	return out
}

// KodeUBMGanda mengembalikan nama isian UBM yang boleh berisi beberapa pilihan.
func (c *Catalog) KodeUBMGanda() []string {
	var out []string
	for _, x := range c.UBM.semua() {
		if x.Jenis == "multi" {
			out = append(out, x.Isian())
		}
	}
	return out
}

// KodeUBMDari mengembalikan kode SATUSEHAT satu pilihan berkode (kelompok lampiran dan label pilihan).
func (c *Catalog) KodeUBMDari(kelompok, label string) (KodeUBM, bool) {
	for _, x := range c.UBM.Kode {
		if x.Kelompok == kelompok && x.Label == label {
			return x, true
		}
	}
	return KodeUBM{}, false
}

// ValidasiUBM memeriksa isian tunggal UBM yang terisi (galat per isian). hari adalah hari layanan.
func (c *Catalog) ValidasiUBM(f map[string]string, hari time.Time) map[string]string {
	out := map[string]string{}
	h0 := time.Date(hari.Year(), hari.Month(), hari.Day(), 0, 0, 0, 0, time.UTC)
	for _, x := range c.UBM.semua() {
		v := strings.TrimSpace(f[x.Isian()])
		if v == "" {
			continue
		}
		switch x.Jenis {
		case "angka":
			if !angkaAntara(v, x.Min, x.Maks) {
				out[x.Isian()] = fmt.Sprintf("%s: isi angka %d sampai %d.", x.Label, x.Min, x.Maks)
			}
		case "pilihan":
			if !contains(x.Pilihan, v) {
				out[x.Isian()] = x.Label + ": pilih salah satu dari daftar."
			}
		case "tanggal":
			t, err := time.Parse("2006-01-02", v)
			if err != nil {
				out[x.Isian()] = x.Label + ": tanggal tidak valid."
				continue
			}
			if d := int(t.Sub(h0).Hours() / 24); d < x.Min || d > x.Maks {
				out[x.Isian()] = x.Label + ": tanggal di luar rentang yang wajar; periksa tanggalnya."
			}
		}
	}
	if f["ubm_jenis_rokok"] == "Rokok elektronik" && strings.TrimSpace(f["ubm_fagerstrom"]) != "" && out["ubm_fagerstrom"] == "" {
		out["ubm_fagerstrom"] = "Skor Fagerstrom untuk rokok konvensional; untuk rokok elektronik gunakan skor Penn-State."
	}
	if f["ubm_jenis_rokok"] == "Rokok konvensional" && strings.TrimSpace(f["ubm_pennstate"]) != "" && out["ubm_pennstate"] == "" {
		out["ubm_pennstate"] = "Skor Penn-State untuk rokok elektronik; untuk rokok konvensional gunakan skor Fagerstrom."
	}
	return out
}

// HasilUBM adalah interpretasi satu skor atau pengukuran UBM menurut lampiran playbook.
type HasilUBM struct {
	Nama, Nilai, Interpretasi, Kode string
}

// InterpretasiUBM menafsirkan skor Fagerstrom, Penn-State, dan kadar CO yang terisi menurut lampiran playbook UBM.
func (c *Catalog) InterpretasiUBM(f map[string]string) []HasilUBM {
	var out []HasilUBM
	for _, p := range []struct{ param, nama string }{{"fagerstrom", "Skor Fagerstrom"}, {"pennstate", "Skor Penn-State"}, {"co", "Kadar CO pernapasan"}} {
		n, err := strconv.Atoi(strings.TrimSpace(f[prefiksUBM+p.param]))
		if err != nil {
			continue
		}
		if x, ok := cariInterpretasi(c.UBM.Interpretasi, p.param, "", n); ok {
			out = append(out, HasilUBM{Nama: p.nama, Nilai: strconv.Itoa(n), Interpretasi: x.Label, Kode: x.Kode})
		}
	}
	return out
}

// PeringatanUBM memberi peringatan lunak untuk layanan UBM: pilihan ganda di luar daftar, kelengkapan konseling awal,
// gejala yang mengarah TB, dan farmakoterapi tanpa jenis obat.
func (c *Catalog) PeringatanUBM(e Encounter) []Peringatan {
	if !contains(e.Multi["layanan"], SubLayananUBM) {
		return nil
	}
	var w []Peringatan
	add := func(k, pesan string) { w = append(w, Peringatan{k, pesan, "sehat"}) }
	f := e.Fields
	for _, x := range c.UBM.semua() {
		if x.Jenis != "multi" {
			continue
		}
		for _, v := range e.Multi[x.Isian()] {
			if !contains(x.Pilihan, v) {
				add("ubm-asing-"+x.Kode, "UBM: "+x.Label+" memuat pilihan yang tidak ada di daftar.")
				break
			}
		}
	}
	if f["ubm_jenis_rokok"] == "" || f["ubm_kesiapan"] == "" || f["ubm_motivasi"] == "" {
		add("ubm-awal", "UBM: jenis rokok, tingkat kesiapan, dan tingkat motivasi belum lengkap (konseling awal).")
	}
	if len(e.Multi["ubm_gejala_tb"]) > 0 {
		add("ubm-tb", "UBM: ada gejala yang mengarah pada risiko TB. Lakukan skrining TB sesuai alur TB.")
	}
	if f["ubm_terapi"] == "Konseling dan farmakoterapi" && len(e.Multi["ubm_obat_anjuran"]) == 0 {
		add("ubm-obat", "UBM: terapi dengan farmakoterapi dipilih, tetapi anjuran obat belum diisi.")
	}
	return w
}

// halamanUBM adalah data bagian UBM pada layar Kunjungan Sehat.
type halamanUBM struct {
	Bagian []BagianUBM
	F      map[string]string
	Multi  map[string][]string
	Err    map[string]string
	Hasil  []HasilUBM
}

// Terpilih menyatakan pilihan p tercentang pada isian ganda k. Dipakai templat.
func (h halamanUBM) Terpilih(k, p string) bool { return contains(h.Multi[k], p) }
