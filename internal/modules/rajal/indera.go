package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gazali-arch/rme-kapuas-app/internal/antropometri"
)

// Registrasi Mata dan Registrasi Telinga pada layar pemeriksaan, menurut Postman SATUSEHAT 31 (Use Case Registrasi Mata)
// dan 32 (Use Case Registrasi Telinga), dengan kategori kasus rekapitulasi dari Permenkes 82/2020.
//
// Bagian ini hanya memuat variabel registrasi yang belum ada. Tajam penglihatan tanpa koreksi, pinhole, pemeriksaan
// lanjutan bila buta (hitung jari dan seterusnya), shadow test, tes berbisik, serumen impaksi, dan OMSK sudah dicatat
// pada skrining PTM (ptm_mata.go, awalan mt_) dan tidak diulang di sini; daftar tajam penglihatan dipakai ulang.
// Isian dimuat dari data/klinis/indera-isian.csv, pilihan berkode dari data/klinis/indera-kode.csv.
//
// Aplikasi hanya mencatat. Aplikasi tidak menafsirkan tekanan intraokular, ambang dengar, atau tajam penglihatan, dan
// tidak menyarankan diagnosis. Pilihan tanpa kode resmi di sumber dibiarkan kosong kodenya dan ditandai
// "perlu konfirmasi" pada kolom sumber.

// prefiksIndera adalah awalan nama isian registrasi mata dan telinga pada formulir (indera_<kode>).
const prefiksIndera = "indera_"

const (
	batasTeksIndera  = 200
	batasAngkaIndera = 9999
	jenisBulat       = "bulat"
	jenisDesimal1    = "desimal1"
	jenisDiopter     = "diopter"
	jenisICD         = "icd"
	jenisMultiIndera = "multi"
	jenisTeksIndera  = "teks"
	jenisJamIndera   = "tanggaljam"
	jenisPilihIndera = "pilihan"
)

// KodeIndera adalah satu pilihan berkode registrasi mata atau telinga. Sistem dan Kode kosong bila sumber tidak memuat kode.
type KodeIndera struct {
	Kelompok, Sistem, Kode, Padanan, Label, Sumber string
}

// IsianIndera adalah satu isian registrasi mata atau telinga. Jenis: pilihan, multi, visus, teks, tanggaljam, bulat,
// desimal1 (satu angka desimal), diopter (dua angka desimal, boleh negatif), icd (kode ICD-10 dari katalog).
type IsianIndera struct {
	Bagian, BagianLabel, Kode, Label, Jenis, Kelompok, Satuan, KodeObs string
	Maks                                                               int
	Pilihan                                                            []string
}

// Isian mengembalikan nama isian formulir.
func (x IsianIndera) Isian() string { return prefiksIndera + x.Kode }

// Angka menyatakan isian berupa angka (bulat, desimal1, diopter).
func (x IsianIndera) Angka() bool {
	return x.Jenis == jenisBulat || x.Jenis == jenisDesimal1 || x.Jenis == jenisDiopter
}

// KatalogIndera memuat isian dan pilihan berkode registrasi mata dan telinga.
type KatalogIndera struct {
	Isian []IsianIndera
	Kode  []KodeIndera
}

func loadIndera(fsys fs.FS, visus []Visus) (KatalogIndera, error) {
	var k KatalogIndera
	const namaKode, namaIsian = "indera-kode.csv", "indera-isian.csv"
	rows, err := readCSV(fsys, "data/klinis/"+namaKode)
	if err != nil {
		return k, err
	}
	kelompok := map[string][]string{}
	ada := map[string]bool{}
	for _, r := range rows {
		x := KodeIndera{Kelompok: r["kelompok"], Sistem: r["sistem_satusehat"], Kode: r["kode_satusehat"], Padanan: r["padanan_satusehat"], Label: r["label"], Sumber: r["sumber"]}
		kunci := x.Kelompok + "|" + x.Label
		sah := x.Kelompok != "" && x.Label != "" && x.Sumber != "" && !ada[kunci] && (x.Sistem == "") == (x.Kode == "")
		// Pilihan tanpa kode harus dinyatakan: padanan di sumber atau penanda "perlu konfirmasi".
		if x.Sistem == "" && x.Padanan == "" && !strings.Contains(x.Sumber, ketPerluKonfirm) {
			sah = false
		}
		if !sah {
			return k, fmt.Errorf("%s: baris %q tidak valid", namaKode, kunci)
		}
		ada[kunci] = true
		kelompok[x.Kelompok] = append(kelompok[x.Kelompok], x.Label)
		k.Kode = append(k.Kode, x)
	}
	label := make([]string, 0, len(visus))
	for _, v := range visus {
		label = append(label, v.Label)
	}
	if rows, err = readCSV(fsys, "data/klinis/"+namaIsian); err != nil {
		return k, err
	}
	adaIsian := map[string]bool{}
	for _, r := range rows {
		x := IsianIndera{Bagian: r["bagian"], BagianLabel: r["bagian_label"], Kode: r["kode"], Label: r["label"], Jenis: r["jenis"],
			Kelompok: r["pilihan"], Satuan: r["satuan"], KodeObs: r["kode_observasi"]}
		sah := x.Bagian != "" && x.BagianLabel != "" && x.Kode != "" && x.Label != "" && !adaIsian[x.Kode]
		maks := 0
		if r["maks"] != "" {
			var e error
			if maks, e = strconv.Atoi(r["maks"]); e != nil || maks <= 0 {
				sah = false
			}
		}
		x.Maks = maks
		switch x.Jenis {
		case jenisPilihIndera, jenisMultiIndera:
			x.Pilihan = kelompok[x.Kelompok]
			sah = sah && len(x.Pilihan) > 0
		case jenisVisus:
			x.Pilihan = label
			sah = sah && x.Kelompok == "" && len(label) > 0
		case jenisTeksIndera:
			if x.Maks == 0 {
				x.Maks = batasTeksIndera
			}
			sah = sah && x.Kelompok == ""
		case jenisBulat, jenisDesimal1, jenisDiopter:
			if x.Maks == 0 {
				x.Maks = batasAngkaIndera
			}
			sah = sah && x.Kelompok == ""
		case jenisICD:
			sah = sah && x.Kelompok == "" && x.Maks > 0
		case jenisJamIndera:
			sah = sah && x.Kelompok == ""
		default:
			sah = false
		}
		if !sah {
			return k, fmt.Errorf("%s: baris %q tidak valid", namaIsian, x.Kode)
		}
		adaIsian[x.Kode] = true
		k.Isian = append(k.Isian, x)
	}
	wajib := []string{"dm", "dm_obat", "dm_terkontrol", "ht", "ht_stadium", "ht_obat", "ht_terkontrol", "kacamata",
		"dx_mata_ka", "dx_mata_ki", "dx_telinga_ka", "dx_telinga_ki",
		"resep_sferis_ka", "resep_silinder_ka", "resep_axis_ka", "resep_sferis_ki", "resep_silinder_ki", "resep_axis_ki",
		"koreksi_sferis_ka", "koreksi_sferis_ki", "dekat_jaeger_ka", "dekat_jaeger_ki"}
	for _, kode := range wajib {
		if !adaIsian[kode] {
			return k, fmt.Errorf("%s: isian %q wajib ada untuk validasi dan peringatan", namaIsian, kode)
		}
	}
	return k, nil
}

// KodeInderaTunggal mengembalikan nama isian bernilai tunggal (daftar putih penyimpanan bagian "indera").
func (c *Catalog) KodeInderaTunggal() []string {
	var out []string
	for _, x := range c.Indera.Isian {
		if x.Jenis != jenisMultiIndera {
			out = append(out, x.Isian())
		}
	}
	return out
}

// KodeInderaGanda mengembalikan nama isian yang boleh berisi beberapa pilihan.
func (c *Catalog) KodeInderaGanda() []string {
	var out []string
	for _, x := range c.Indera.Isian {
		if x.Jenis == jenisMultiIndera {
			out = append(out, x.Isian())
		}
	}
	return out
}

// KodeInderaDari mengembalikan pilihan berkode menurut kelompok dan label.
func (c *Catalog) KodeInderaDari(kelompok, label string) (KodeIndera, bool) {
	for _, x := range c.Indera.Kode {
		if x.Kelompok == kelompok && x.Label == label {
			return x, true
		}
	}
	return KodeIndera{}, false
}

// InderaTerisi menyatakan ada isian registrasi mata atau telinga pada pemeriksaan.
func InderaTerisi(e Encounter) bool {
	for k, v := range e.Fields {
		if strings.HasPrefix(k, prefiksIndera) && strings.TrimSpace(v) != "" {
			return true
		}
	}
	for k, v := range e.Multi {
		if strings.HasPrefix(k, prefiksIndera) && len(v) > 0 {
			return true
		}
	}
	return false
}

func hanyaAngka(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// perseratus membaca angka bertanda dengan paling banyak dua angka di belakang koma atau titik menjadi perseratus bulat
// (-4,50 menjadi -450). Tanpa bilangan pecahan: dioptri lensa ditulis dengan langkah seperempat, jadi dua angka desimal.
func perseratus(s string) (int, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	neg := false
	if s != "" && (s[0] == '-' || s[0] == '+') {
		neg = s[0] == '-'
		s = s[1:]
	}
	bulat, pecah, ada := strings.Cut(s, ".")
	if !hanyaAngka(bulat) || len(bulat) > 2 || (ada && (!hanyaAngka(pecah) || len(pecah) > 2)) {
		return 0, false
	}
	for len(pecah) < 2 {
		pecah += "0"
	}
	b, e1 := strconv.Atoi(bulat)
	p, e2 := strconv.Atoi(pecah)
	if e1 != nil || e2 != nil {
		return 0, false
	}
	v := b*100 + p
	if neg {
		v = -v
	}
	return v, true
}

func tulisPersepuluh(v int) string { return fmt.Sprintf("%d,%d", v/10, v%10) }

// galatIndera memeriksa satu nilai tunggal isian. Mengembalikan "" bila sah atau kosong.
func (c *Catalog) galatIndera(x IsianIndera, v string) string {
	if v == "" {
		return ""
	}
	switch x.Jenis {
	case jenisPilihIndera, jenisVisus:
		if !contains(x.Pilihan, v) {
			return x.Label + ": pilih salah satu dari daftar."
		}
	case jenisJamIndera:
		if _, err := time.Parse(tataTanggalJam, v); err != nil {
			return x.Label + ": tanggal dan jam tidak valid."
		}
	case jenisTeksIndera:
		if utf8.RuneCountInString(v) > x.Maks {
			return fmt.Sprintf("%s: paling banyak %d karakter.", x.Label, x.Maks)
		}
	case jenisBulat:
		n, err := strconv.Atoi(v)
		if !hanyaAngka(v) || len(v) > 5 || err != nil || n > x.Maks {
			return fmt.Sprintf("%s: isi bilangan bulat 0 sampai %d, tanpa desimal.", x.Label, x.Maks)
		}
	case jenisDesimal1:
		n, ok := antropometri.Persepuluhan(v)
		if !ok || n > x.Maks {
			return fmt.Sprintf("%s: isi angka 0 sampai %s dengan paling banyak satu angka desimal.", x.Label, tulisPersepuluh(x.Maks))
		}
	case jenisDiopter:
		if _, ok := perseratus(v); !ok {
			return x.Label + ": isi angka dioptri dengan paling banyak dua angka desimal, misalnya -4,50."
		}
	case jenisICD:
		kode := strings.ToUpper(v)
		if utf8.RuneCountInString(v) > x.Maks {
			return fmt.Sprintf("%s: paling banyak %d karakter.", x.Label, x.Maks)
		}
		if _, ok := c.ICD(kode); !ok {
			return x.Label + ": kode ICD-10 tidak dikenal. Tulis kode lengkap, misalnya H26.9."
		}
	}
	return ""
}

// ValidasiIndera memeriksa isian registrasi mata dan telinga (galat per isian).
func (c *Catalog) ValidasiIndera(f map[string]string, multi map[string][]string) map[string]string {
	out := map[string]string{}
	for _, x := range c.Indera.Isian {
		k := x.Isian()
		if x.Jenis == jenisMultiIndera {
			for _, p := range multi[k] {
				if !contains(x.Pilihan, p) {
					out[k] = x.Label + ": ada pilihan yang tidak ada di daftar."
					break
				}
			}
			continue
		}
		if g := c.galatIndera(x, strings.TrimSpace(f[k])); g != "" {
			out[k] = g
		}
	}
	// Rincian riwayat hanya berarti bila riwayatnya Ya.
	rincian := func(induk, pesan string, anak ...string) {
		if f[prefiksIndera+induk] == "Ya" {
			return
		}
		for _, a := range anak {
			k := prefiksIndera + a
			if strings.TrimSpace(f[k]) != "" && out[k] == "" {
				out[k] = pesan
			}
		}
	}
	rincian("dm", "Diisi bila riwayat diabetes melitus dijawab Ya.", "dm_obat", "dm_terkontrol")
	rincian("ht", "Diisi bila riwayat hipertensi dijawab Ya.", "ht_stadium", "ht_obat", "ht_terkontrol")
	return out
}

// dxIndera adalah isian diagnosis dengan nama sisinya, urut mata lalu telinga.
var dxIndera = []struct{ kode, nama string }{
	{"dx_mata_ka", "mata kanan"}, {"dx_mata_ki", "mata kiri"}, {"dx_telinga_ka", "telinga kanan"}, {"dx_telinga_ki", "telinga kiri"},
}

// PeringatanIndera memberi peringatan lunak bagian registrasi mata dan telinga sebelum pemeriksaan diselesaikan
// (hanya bila bagian ini diisi). Peringatan tidak memblokir.
func (c *Catalog) PeringatanIndera(e Encounter) []Peringatan {
	if !InderaTerisi(e) {
		return nil
	}
	f := e.Fields
	isi := func(k string) string { return strings.TrimSpace(f[prefiksIndera+k]) }
	var w []Peringatan
	add := func(k, pesan string) { w = append(w, Peringatan{k, pesan, "indera"}) }
	if len(c.GalatIsian("indera", e.Fields, e.Multi)) > 0 {
		add("indera-galat", "Indera: ada isian yang belum benar (lihat tanda galat di bawah kolom).")
	}

	var belum []string
	adaDx := false
	for _, d := range dxIndera {
		kode := strings.ToUpper(isi(d.kode))
		if kode == "" {
			continue
		}
		adaDx = true
		ditemukan := false
		for _, x := range e.Dx {
			if strings.EqualFold(x.Kode, kode) {
				ditemukan = true
			}
		}
		if !ditemukan {
			belum = append(belum, kode+" ("+d.nama+")")
		}
	}
	if !adaDx {
		add("indera-dx", "Registrasi mata dan telinga: diagnosis kanan atau kiri (kode ICD-10) belum dicatat.")
	}
	if len(belum) > 0 {
		add("indera-dx-daftar", "Registrasi mata dan telinga: diagnosis "+strings.Join(belum, ", ")+" belum ada di daftar diagnosis pemeriksaan.")
	}
	if isi("kacamata") == "Ya" {
		ada := false
		for _, k := range []string{"resep_sferis_ka", "resep_silinder_ka", "resep_axis_ka", "resep_sferis_ki", "resep_silinder_ki", "resep_axis_ki"} {
			ada = ada || isi(k) != ""
		}
		if !ada {
			add("indera-kacamata", "Registrasi mata: kacamata diresepkan, tetapi ukuran lensa (sferis, silinder, axis) belum diisi.")
		}
	}
	// Visus tanpa koreksi dicatat di skrining PTM (isian mt_visus_*); bagian ini hanya menambah hasil paska koreksi.
	koreksi := false
	for _, k := range []string{"visus_koreksi_ka", "visus_koreksi_ki", "koreksi_sferis_ka", "koreksi_sferis_ki"} {
		koreksi = koreksi || isi(k) != ""
	}
	if koreksi && strings.TrimSpace(f[IsianMata("visus_ka")]) == "" && strings.TrimSpace(f[IsianMata("visus_ki")]) == "" {
		add("indera-visus", "Registrasi mata: hasil paska koreksi diisi, tetapi tajam penglihatan tanpa koreksi (bagian skrining PTM) belum dicatat.")
	}
	return w
}

// halamanIndera adalah data bagian registrasi mata dan telinga pada layar pemeriksaan.
type halamanIndera struct {
	Isian []IsianIndera
	F     map[string]string
	Multi map[string][]string
	Err   map[string]string
	Aktif bool
}

// Terpilih menyatakan pilihan p tercentang pada isian ganda k. Dipakai templat.
func (h halamanIndera) Terpilih(k, p string) bool { return contains(h.Multi[k], p) }

// halamanInderaDari menyusun bagian registrasi mata dan telinga untuk layar pemeriksaan.
func (c *Catalog) halamanInderaDari(e Encounter) *halamanIndera {
	return &halamanIndera{Isian: c.Indera.Isian, F: e.Fields, Multi: e.Multi, Err: c.ValidasiIndera(e.Fields, e.Multi), Aktif: InderaTerisi(e)}
}
