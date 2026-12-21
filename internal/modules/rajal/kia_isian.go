package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"
)

// Isian terstruktur kunjungan nifas (PNC) dan neonatal (KN) pada Kunjungan Sehat, dimuat dari
// data/klinis/nifas-neonatus-isian.csv. Daftar variabel mengikuti Playbook SATUSEHAT PNC (Tabel 2 dan 5) dan Neonatus
// beserta contoh payload Postman-nya. Daftar tilik layanan (data/poned/nifas.csv, data/kia/neonatal.csv) tetap dipakai untuk
// mencatat layanan yang diberikan dan untuk klaim; bagian ini mencatat hasil pemeriksaannya. Aplikasi hanya mencatat dan
// memberi peringatan lunak: tidak menetapkan diagnosis atau tindakan. Tanda vital (tekanan darah, nadi, suhu, napas) dan
// berat badan memakai bagian tanda vital yang sama dengan layanan lain.

// Bagian isian terstruktur.
const (
	KIANifas    = "nifas"
	KIANeonatus = "neonatus"
)

// IsianKIA adalah satu isian terstruktur. Jenis: angka (bilangan bulat), desimal (satu angka di belakang koma, Min dan Maks
// dalam persepuluhan), pilihan, tanggal (Min 0 berarti tidak boleh di masa depan, Maks batas hari ke belakang), jam (HH:MM),
// teks (Maks adalah panjang maksimum karakter).
type IsianKIA struct {
	Bagian, Kode, Label, Jenis, Satuan, Sumber string
	Pilihan                                    []string
	Min, Maks                                  int
	DiPONED                                    bool // dipakai juga pada kunjungan nifas di modul PONED (kolom ranap bukan "tidak")
}

var jenisKIA = map[string]bool{"angka": true, "desimal": true, "pilihan": true, "tanggal": true, "jam": true, "teks": true}

// MuatIsianKIA membaca isian terstruktur nifas dan neonatus dari data/klinis. Dipakai modul PONED agar kunjungan nifas
// memakai definisi isian yang sama dengan Kunjungan Sehat.
func MuatIsianKIA(fsys fs.FS) ([]IsianKIA, error) { return loadIsianKIA(fsys) }

func loadIsianKIA(fsys fs.FS) ([]IsianKIA, error) {
	const nama = "nifas-neonatus-isian.csv"
	rows, err := readCSV(fsys, "data/klinis/"+nama)
	if err != nil {
		return nil, err
	}
	out := make([]IsianKIA, 0, len(rows))
	ada := map[string]bool{}
	for _, r := range rows {
		x := IsianKIA{Bagian: r["bagian"], Kode: r["kode"], Label: r["label"], Jenis: r["jenis"], Satuan: r["satuan"], Sumber: r["sumber"],
			DiPONED: r["ranap"] != "tidak"}
		if r["pilihan"] != "" {
			x.Pilihan = strings.Split(r["pilihan"], ";")
		}
		var e1, e2 error
		if r["min"] != "" {
			x.Min, e1 = strconv.Atoi(r["min"])
		}
		if r["maks"] != "" {
			x.Maks, e2 = strconv.Atoi(r["maks"])
		}
		seragam := (x.Jenis == "pilihan") == (len(x.Pilihan) > 0)
		perluRentang := (x.Jenis == "angka" || x.Jenis == "desimal" || x.Jenis == "tanggal") && (r["min"] == "" || r["maks"] == "" || x.Min > x.Maks)
		if (x.Bagian != KIANifas && x.Bagian != KIANeonatus) || x.Kode == "" || x.Label == "" || !jenisKIA[x.Jenis] || ada[x.Kode] ||
			!seragam || e1 != nil || e2 != nil || perluRentang || (x.Jenis == "teks" && x.Maks <= 0) {
			return nil, fmt.Errorf("%s: baris %q tidak valid", nama, x.Kode)
		}
		ada[x.Kode] = true
		out = append(out, x)
	}
	return out, nil
}

// IsianKIABagian mengembalikan isian satu bagian (KIANifas atau KIANeonatus) menurut urutan berkas.
func (c *Catalog) IsianKIABagian(bagian string) []IsianKIA {
	var out []IsianKIA
	for _, x := range c.IsianKIA {
		if x.Bagian == bagian {
			out = append(out, x)
		}
	}
	return out
}

// KodeIsianKIA mengembalikan seluruh kode isian terstruktur (daftar putih penyimpanan bagian Kunjungan Sehat).
func (c *Catalog) KodeIsianKIA() []string {
	out := make([]string, 0, len(c.IsianKIA))
	for _, x := range c.IsianKIA {
		out = append(out, x.Kode)
	}
	return out
}

// ValidasiIsianKIA memeriksa penulisan isian terstruktur yang terisi (galat per isian). hari adalah hari layanan.
func (c *Catalog) ValidasiIsianKIA(f map[string]string, hari time.Time) map[string]string {
	out := map[string]string{}
	h0 := time.Date(hari.Year(), hari.Month(), hari.Day(), 0, 0, 0, 0, time.UTC)
	for _, x := range c.IsianKIA {
		v := strings.TrimSpace(f[x.Kode])
		if v == "" {
			continue
		}
		switch x.Jenis {
		case "angka":
			if !angkaAntara(v, x.Min, x.Maks) {
				out[x.Kode] = fmt.Sprintf("%s: isi angka %d sampai %d%s.", x.Label, x.Min, x.Maks, spasiSatuan(x.Satuan))
			}
		case "desimal":
			if n, ok := Persepuluhan(v); !ok || n < x.Min || n > x.Maks {
				out[x.Kode] = fmt.Sprintf("%s: isi %s sampai %s%s (satu angka di belakang koma).", x.Label, teksPersepuluhan(x.Min), teksPersepuluhan(x.Maks), spasiSatuan(x.Satuan))
			}
		case "pilihan":
			if !contains(x.Pilihan, v) {
				out[x.Kode] = x.Label + ": pilih salah satu dari daftar."
			}
		case "tanggal":
			t, err := time.Parse("2006-01-02", v)
			switch {
			case err != nil:
				out[x.Kode] = x.Label + ": tanggal tidak valid."
			case t.After(h0):
				out[x.Kode] = x.Label + ": tidak boleh di masa depan."
			case h0.Sub(t) > time.Duration(x.Maks)*24*time.Hour:
				out[x.Kode] = fmt.Sprintf("%s: lebih dari %d hari yang lalu; periksa tanggalnya.", x.Label, x.Maks)
			}
		case "jam":
			if _, err := time.Parse("15:04", v); err != nil {
				out[x.Kode] = x.Label + ": isi jam dengan format JJ:MM."
			}
		case "teks":
			if len([]rune(v)) > x.Maks {
				out[x.Kode] = fmt.Sprintf("%s: paling banyak %d karakter.", x.Label, x.Maks)
			}
		}
	}
	// Keterkaitan antarisian: salah satu galat terlebih dahulu menang, agar pesan tidak berganda.
	g, e1 := strconv.Atoi(strings.TrimSpace(f["pnc_gravida"]))
	p, e2 := strconv.Atoi(strings.TrimSpace(f["pnc_partus"]))
	a, e3 := strconv.Atoi(strings.TrimSpace(f["pnc_abortus"]))
	if e1 == nil && e2 == nil && e3 == nil && p+a > g && out["pnc_partus"] == "" {
		out["pnc_partus"] = "Partus ditambah abortus tidak boleh lebih besar dari gravida."
	}
	if f["pnc_perdarahan"] == "Tidak ada" && out["pnc_perdarahan_ml"] == "" {
		if ml, err := strconv.Atoi(strings.TrimSpace(f["pnc_perdarahan_ml"])); err == nil && ml > 0 {
			out["pnc_perdarahan_ml"] = "Jumlah perdarahan diisi, tetapi perdarahan pervaginam dipilih \"Tidak ada\"."
		}
	}
	if f["neo_imd"] == "Tidak" && strings.TrimSpace(f["neo_imd_waktu"]) != "" && out["neo_imd_waktu"] == "" {
		out["neo_imd_waktu"] = "Waktu IMD diisi, tetapi IMD dipilih \"Tidak\"."
	}
	return out
}

func spasiSatuan(s string) string {
	if s == "" {
		return ""
	}
	return " " + s
}

// PeringatanKIA memberi peringatan lunak untuk kunjungan nifas dan neonatal: kelengkapan data untuk SATUSEHAT dan tanda
// yang perlu ditinjau. Tidak ada ambang klinis di sini; petugas yang menilai tindak lanjut.
func (c *Catalog) PeringatanKIA(e Encounter) []Peringatan {
	var w []Peringatan
	f := e.Fields
	add := func(k, pesan string) { w = append(w, Peringatan{k, pesan, "sehat"}) }
	if contains(e.Multi["layanan"], "nifas") {
		if f["pnc_tgl_persalinan"] == "" || f["pnc_gravida"] == "" || f["pnc_partus"] == "" || f["pnc_abortus"] == "" {
			add("pnc-persalinan", "Nifas: tanggal persalinan, gravida, partus, dan abortus belum lengkap (diperlukan untuk SATUSEHAT PNC).")
		}
		w = append(w, TandaNifas(f)...)
	}
	if contains(e.Multi["layanan"], "anc") {
		if f["anc_letak_janin"] == "Ekstrauteri" {
			add("anc-ekstrauteri", "ANC: letak janin ekstrauteri tercatat pada USG. Tinjau tindak lanjut atau rujukan segera.")
		}
		if f["anc_usg"] == "Ya" && f["anc_letak_janin"] == "" {
			add("anc-letak-usg", "ANC: tindakan USG kehamilan dicatat, tetapi letak janin (intrauteri atau ekstrauteri) belum diisi.")
		}
	}
	if contains(e.Multi["layanan"], "neonatal") {
		if f["neo_bbl"] == "" {
			add("neo-bbl", "Neonatal: berat badan lahir belum diisi (diperlukan untuk SATUSEHAT Neonatus dan untuk mengenali BBLR).")
		}
		var abnormal []string
		for _, x := range c.IsianKIABagian(KIANeonatus) {
			if strings.HasPrefix(x.Kode, "neo_f_") && f[x.Kode] == "Tidak normal" {
				abnormal = append(abnormal, strings.ToLower(strings.TrimPrefix(x.Label, "Pemeriksaan fisik: ")))
			}
		}
		if len(abnormal) > 0 {
			add("neo-fisik", "Neonatal: pemeriksaan fisik tidak normal pada "+strings.Join(abnormal, ", ")+". Tinjau tindak lanjut atau rujukan.")
		}
	}
	return w
}

// blokKIA adalah data satu blok isian terstruktur untuk templat.
type blokKIA struct {
	Isian  []IsianKIA
	F, Err map[string]string
	Terisi bool // ada isian yang sudah terisi: blok dibuka
}

func (c *Catalog) susunBlokKIA(bagian string, f, err map[string]string) blokKIA {
	b := blokKIA{Isian: c.IsianKIABagian(bagian), F: f, Err: err}
	for _, x := range b.Isian {
		if strings.TrimSpace(f[x.Kode]) != "" {
			b.Terisi = true
			break
		}
	}
	return b
}

// TandaNifas memberi peringatan lunak dari isian pemeriksaan nifas (tanda infeksi, lokhia berbau, payudara, buang air kecil).
// Dipakai Kunjungan Sehat dan kunjungan nifas di modul PONED. Tidak ada ambang klinis: hanya isian yang dipilih petugas.
func TandaNifas(f map[string]string) []Peringatan {
	var w []Peringatan
	add := func(k, pesan string) { w = append(w, Peringatan{k, pesan, "sehat"}) }
	if f["pnc_infeksi_perineum"] == "Ya" {
		add("pnc-infeksi-perineum", "Nifas: tanda infeksi perineum tercatat. Tinjau tindak lanjut atau rujukan.")
	}
	if f["pnc_infeksi_sc"] == "Ya" {
		add("pnc-infeksi-sc", "Nifas: tanda infeksi luka jahitan sectio caesaria tercatat. Tinjau tindak lanjut atau rujukan.")
	}
	if f["pnc_lokhia_bau"] == "Ya" {
		add("pnc-lokhia-bau", "Nifas: lokhia berbau tercatat. Tinjau tindak lanjut atau rujukan.")
	}
	if v := f["pnc_payudara"]; v != "" && v != "Normal" {
		add("pnc-payudara", "Nifas: kondisi payudara \""+strings.ToLower(v)+"\" tercatat. Tinjau tindak lanjut.")
	}
	if f["pnc_bak"] == "Tidak" {
		add("pnc-bak", "Nifas: buang air kecil belum normal. Tinjau tindak lanjut.")
	}
	return w
}
