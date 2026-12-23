package rajal

import (
	"fmt"
	"io/fs"
	"strings"
	"time"
	"unicode/utf8"
)

// Gigitan Hewan Penular Rabies (GHPR) pada layar pemeriksaan, menurut Postman SATUSEHAT 46 (Use Case Zoonosis GHPR/Rabies)
// dan playbook GHPR/Rabies. Isian dimuat dari data/klinis/ghpr-isian.csv, pilihan berkode dari data/klinis/ghpr-kode.csv.
//
// Aplikasi hanya mencatat. Aplikasi tidak menetapkan kategori luka, indikasi VAR atau SAR, maupun jadwal lanjutan:
// sumber tidak memuat kriteria itu. Pilihan tanpa kode resmi di sumber dibiarkan kosong kodenya dan ditandai
// "perlu konfirmasi" pada kolom sumber.

// prefiksGHPR adalah awalan nama isian GHPR pada formulir (ghpr_<kode>).
const prefiksGHPR = "ghpr_"

const (
	tataTanggal     = "2006-01-02"
	tataTanggalJam  = "2006-01-02T15:04"
	batasTeksGHPR   = 200
	batasLotGHPR    = 40
	ketPerluKonfirm = "perlu konfirmasi"
)

// KodeGHPR adalah satu pilihan berkode GHPR. Sistem dan Kode kosong bila sumber tidak memuat kode.
type KodeGHPR struct {
	Kelompok, Sistem, Kode, Padanan, Label, Sumber string
}

// IsianGHPR adalah satu isian GHPR. Jenis: pilihan, multi, tanggal, tanggaljam, teks.
type IsianGHPR struct {
	Bagian, BagianLabel, Kode, Label, Jenis, Kelompok, KodeObs string
	Pilihan                                                    []string
}

// Isian mengembalikan nama isian formulir.
func (x IsianGHPR) Isian() string { return prefiksGHPR + x.Kode }

// KatalogGHPR memuat isian dan pilihan berkode GHPR.
type KatalogGHPR struct {
	Isian []IsianGHPR
	Kode  []KodeGHPR
}

func loadGHPR(fsys fs.FS) (KatalogGHPR, error) {
	var k KatalogGHPR
	rows, err := readCSV(fsys, "data/klinis/ghpr-kode.csv")
	if err != nil {
		return k, err
	}
	kelompok := map[string][]string{}
	ada := map[string]bool{}
	for _, r := range rows {
		x := KodeGHPR{Kelompok: r["kelompok"], Sistem: r["sistem_satusehat"], Kode: r["kode_satusehat"], Padanan: r["padanan_satusehat"], Label: r["label"], Sumber: r["sumber"]}
		kunci := x.Kelompok + "|" + x.Label
		tanpaKode := x.Sistem == "" && x.Kode == ""
		sah := x.Kelompok != "" && x.Label != "" && x.Sumber != "" && !ada[kunci] && (x.Sistem == "") == (x.Kode == "")
		// Pilihan tanpa kode harus dinyatakan: padanan di sumber (mis. nilai boolean) atau penanda "perlu konfirmasi".
		if tanpaKode && x.Padanan == "" && !strings.Contains(x.Sumber, ketPerluKonfirm) {
			sah = false
		}
		if !sah {
			return k, fmt.Errorf("ghpr-kode.csv: baris %q tidak valid", kunci)
		}
		ada[kunci] = true
		kelompok[x.Kelompok] = append(kelompok[x.Kelompok], x.Label)
		k.Kode = append(k.Kode, x)
	}
	if rows, err = readCSV(fsys, "data/klinis/ghpr-isian.csv"); err != nil {
		return k, err
	}
	adaIsian := map[string]bool{}
	for _, r := range rows {
		x := IsianGHPR{Bagian: r["bagian"], BagianLabel: r["bagian_label"], Kode: r["kode"], Label: r["label"], Jenis: r["jenis"], Kelompok: r["pilihan"], KodeObs: r["kode_observasi"]}
		x.Pilihan = kelompok[x.Kelompok]
		sah := x.Bagian != "" && x.Kode != "" && x.Label != "" && !adaIsian[x.Kode]
		switch x.Jenis {
		case "pilihan", "multi":
			sah = sah && len(x.Pilihan) > 0
		case "tanggal", "tanggaljam", "teks":
			sah = sah && x.Kelompok == ""
		default:
			sah = false
		}
		if !sah {
			return k, fmt.Errorf("ghpr-isian.csv: baris %q tidak valid", x.Kode)
		}
		adaIsian[x.Kode] = true
		k.Isian = append(k.Isian, x)
	}
	for _, kode := range []string{"hewan", "tgl_gigitan", "kategori_luka", "lokasi_luka", "cuci_faskes", "sar", "var", "var_ke", "cuci_mandiri", "cuci_mandiri_tgl"} {
		if !adaIsian[kode] {
			return k, fmt.Errorf("ghpr-isian.csv: isian %q wajib ada untuk validasi dan peringatan", kode)
		}
	}
	return k, nil
}

// KodeGHPRTunggal mengembalikan nama isian GHPR bernilai tunggal (daftar putih penyimpanan bagian "ghpr").
func (c *Catalog) KodeGHPRTunggal() []string {
	var out []string
	for _, x := range c.GHPR.Isian {
		if x.Jenis != "multi" {
			out = append(out, x.Isian())
		}
	}
	return out
}

// KodeGHPRGanda mengembalikan nama isian GHPR yang boleh berisi beberapa pilihan.
func (c *Catalog) KodeGHPRGanda() []string {
	var out []string
	for _, x := range c.GHPR.Isian {
		if x.Jenis == "multi" {
			out = append(out, x.Isian())
		}
	}
	return out
}

// KodeGHPRDari mengembalikan pilihan berkode GHPR menurut kelompok dan label.
func (c *Catalog) KodeGHPRDari(kelompok, label string) (KodeGHPR, bool) {
	for _, x := range c.GHPR.Kode {
		if x.Kelompok == kelompok && x.Label == label {
			return x, true
		}
	}
	return KodeGHPR{}, false
}

// GHPRTerisi menyatakan ada isian GHPR pada pemeriksaan.
func GHPRTerisi(e Encounter) bool {
	for k, v := range e.Fields {
		if strings.HasPrefix(k, prefiksGHPR) && strings.TrimSpace(v) != "" {
			return true
		}
	}
	for k, v := range e.Multi {
		if strings.HasPrefix(k, prefiksGHPR) && len(v) > 0 {
			return true
		}
	}
	return false
}

// ValidasiGHPR memeriksa isian GHPR (galat per isian).
func (c *Catalog) ValidasiGHPR(f map[string]string, multi map[string][]string) map[string]string {
	out := map[string]string{}
	for _, x := range c.GHPR.Isian {
		k := x.Isian()
		v := strings.TrimSpace(f[k])
		switch x.Jenis {
		case "pilihan":
			if v != "" && !contains(x.Pilihan, v) {
				out[k] = x.Label + ": pilih salah satu dari daftar."
			}
		case "multi":
			for _, p := range multi[k] {
				if !contains(x.Pilihan, p) {
					out[k] = x.Label + ": ada pilihan yang tidak ada di daftar."
					break
				}
			}
		case "tanggal":
			if _, err := time.Parse(tataTanggal, v); v != "" && err != nil {
				out[k] = x.Label + ": tanggal tidak valid."
			}
		case "tanggaljam":
			if _, err := time.Parse(tataTanggalJam, v); v != "" && err != nil {
				out[k] = x.Label + ": tanggal dan jam tidak valid."
			}
		case "teks":
			batas := batasTeksGHPR
			if x.Kode == "var_lot" {
				batas = batasLotGHPR
			}
			if utf8.RuneCountInString(v) > batas {
				out[k] = fmt.Sprintf("%s: paling banyak %d karakter.", x.Label, batas)
			}
		}
	}
	sebelum := func(a, b, pesan string) {
		ta, ea := time.Parse(tataTanggalJam, strings.TrimSpace(f[a]))
		tb, eb := time.Parse(tataTanggalJam, strings.TrimSpace(f[b]))
		if ea == nil && eb == nil && tb.Before(ta) && out[b] == "" {
			out[b] = pesan
		}
	}
	sebelum("ghpr_tgl_gigitan", "ghpr_cuci_mandiri_tgl", "Cuci luka mandiri tidak dapat lebih awal dari waktu kejadian gigitan.")
	sebelum("ghpr_tgl_gigitan", "ghpr_waktu_kematian", "Waktu kematian tidak dapat lebih awal dari waktu kejadian gigitan.")
	if f["ghpr_var"] != "Ya" {
		for _, k := range []string{"ghpr_var_ke", "ghpr_var_vaksin", "ghpr_var_lot", "ghpr_var_kadaluarsa"} {
			if strings.TrimSpace(f[k]) != "" && out[k] == "" {
				out[k] = "Diisi bila VAR diberikan (pilih Ya pada VAR diberikan)."
			}
		}
		if len(multi["ghpr_var_lokasi"]) > 0 && out["ghpr_var_lokasi"] == "" {
			out["ghpr_var_lokasi"] = "Diisi bila VAR diberikan (pilih Ya pada VAR diberikan)."
		}
	}
	if f["ghpr_cuci_mandiri"] == "Tidak" && out["ghpr_cuci_mandiri_tgl"] == "" && strings.TrimSpace(f["ghpr_cuci_mandiri_tgl"]) != "" {
		out["ghpr_cuci_mandiri_tgl"] = "Waktu cuci diisi bila pasien mencuci luka sendiri."
	}
	return out
}

// PeringatanGHPR memberi peringatan lunak bagian GHPR sebelum pemeriksaan diselesaikan (hanya bila bagian GHPR diisi).
func (c *Catalog) PeringatanGHPR(e Encounter) []Peringatan {
	if !GHPRTerisi(e) {
		return nil
	}
	f := e.Fields
	var w []Peringatan
	add := func(k, pesan string) { w = append(w, Peringatan{k, pesan, "ghpr"}) }
	if len(c.GalatIsian("ghpr", e.Fields, e.Multi)) > 0 {
		add("ghpr-galat", "GHPR: ada isian yang belum benar (lihat tanda galat di bawah kolom).")
	}
	if f["ghpr_hewan"] == "" {
		add("ghpr-hewan", "GHPR: hewan penggigit belum dipilih.")
	}
	if f["ghpr_tgl_gigitan"] == "" {
		add("ghpr-tgl", "GHPR: waktu kejadian gigitan belum diisi.")
	}
	if len(e.Multi["ghpr_lokasi_luka"]) == 0 {
		add("ghpr-lokasi", "GHPR: lokasi luka belum dipilih.")
	}
	if f["ghpr_kategori_luka"] == "" {
		add("ghpr-kategori", "GHPR: kategori luka belum dipilih. Kategori ditetapkan petugas; aplikasi tidak menyarankan kategori.")
	}
	if f["ghpr_cuci_faskes"] == "" {
		add("ghpr-cuci", "GHPR: pencucian luka di fasyankes belum dicatat (Ya atau Tidak).")
	}
	if f["ghpr_var"] == "Ya" && f["ghpr_var_ke"] == "" {
		add("ghpr-var-ke", "GHPR: VAR diberikan, tetapi pemberian ke berapa belum dipilih.")
	}
	if f["ghpr_var"] == "" && f["ghpr_sar"] == "" {
		add("ghpr-var-sar", "GHPR: pemberian VAR dan SAR belum dicatat (Ya atau Tidak). Indikasi ditetapkan petugas.")
	}
	adaDx := false
	for _, d := range e.Dx {
		if d.Kode == "Z20.3" {
			adaDx = true
		}
	}
	if !adaDx {
		add("ghpr-dx", "GHPR: diagnosis Z20.3 (kontak dan pajanan rabies) belum ada; Postman SATUSEHAT 46 memakai kode ini.")
	}
	return w
}

// halamanGHPR adalah data bagian GHPR pada layar pemeriksaan.
type halamanGHPR struct {
	Isian []IsianGHPR
	F     map[string]string
	Multi map[string][]string
	Err   map[string]string
	Aktif bool
}

// Terpilih menyatakan pilihan p tercentang pada isian ganda k. Dipakai templat.
func (h halamanGHPR) Terpilih(k, p string) bool { return contains(h.Multi[k], p) }

// halamanGHPRDari menyusun bagian GHPR untuk layar pemeriksaan.
func (c *Catalog) halamanGHPRDari(e Encounter) *halamanGHPR {
	return &halamanGHPR{Isian: c.GHPR.Isian, F: e.Fields, Multi: e.Multi, Err: c.ValidasiGHPR(e.Fields, e.Multi), Aktif: GHPRTerisi(e)}
}
