package rajal

import (
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/antropometri"
)

// Skrining geriatri lanjutan pada lansia, menurut Postman SATUSEHAT 42 (Use Case Geriatri, Kesehatan Lansia). SKILAS dan
// AKS sudah ada (internal/lansia); bagian ini menambah hasil skrining lanjutan yang dikerjakan petugas: Mini-Cog dan CDT,
// AMT, AD8-INA, SPPB, MNA-SF, SARC-CalF, IADL Lawton, RAPUH, lingkar betis, dan suspek presbikusis (garputala).
// Isian dimuat dari data/klinis/geriatri-isian.csv, pilihan berkode dari geriatri-kode.csv, dan rentang skor menurut
// kategori dari geriatri-ambang.csv.
//
// Aplikasi hanya mencatat skor total dan interpretasi yang dimasukkan petugas. Aplikasi tidak menghitung skor dan tidak
// memilihkan interpretasi. Ambang dipakai hanya untuk peringatan lunak bila interpretasi yang dipilih tidak sesuai dengan
// skor yang dicatat. Bagian ini berlaku pada kunjungan sakit maupun Kunjungan Sehat, jadi tidak ada di bagianSakit.
// Pilihan tanpa kode resmi di sumber dibiarkan kosong kodenya dan ditandai "perlu konfirmasi" pada kolom sumber.

// prefiksGeri adalah awalan nama isian geriatri lanjutan pada formulir (gl_<kode>). Nama bagian simpan: geriatri_lanjut.
const prefiksGeri = "gl_"

// BagianGeriLanjut adalah nama bagian simpan skrining geriatri lanjutan.
const BagianGeriLanjut = "geriatri_lanjut"

// maksPanjangDesimalGeri membatasi panjang isian desimal agar tidak meluap saat dibaca menjadi int.
const maksPanjangDesimalGeri = 6

const (
	akhiranTotal  = "_total"
	akhiranInterp = "_interp"
)

// KodeGeri adalah satu pilihan berkode geriatri lanjutan. Sistem dan Kode kosong bila sumber tidak memuat kode.
type KodeGeri struct {
	Kelompok, Sistem, Kode, Padanan, Label, Sumber string
}

// IsianGeri adalah satu isian geriatri lanjutan. Jenis: pilihan, bulat, desimal1 (satu angka desimal).
type IsianGeri struct {
	Bagian, BagianLabel, Kode, Label, Jenis, Kelompok, Satuan, KodeObs, Sumber string
	Maks                                                                       int
	Pilihan                                                                    []string
}

// Isian mengembalikan nama isian formulir.
func (x IsianGeri) Isian() string { return prefiksGeri + x.Kode }

// Angka menyatakan isian berupa angka.
func (x IsianGeri) Angka() bool { return x.Jenis == jenisBulat || x.Jenis == jenisDesimal1 }

// AmbangGeri adalah satu rentang skor total (min sampai max, keduanya termasuk) dan interpretasinya.
type AmbangGeri struct {
	Instrumen, Interpretasi, Sumber string
	Min, Max                        int
}

// KatalogGeri memuat isian, pilihan berkode, dan rentang skor geriatri lanjutan.
type KatalogGeri struct {
	Isian  []IsianGeri
	Kode   []KodeGeri
	Ambang []AmbangGeri
}

func loadGeri(fsys fs.FS) (KatalogGeri, error) {
	var k KatalogGeri
	const namaKode, namaIsian, namaAmbang = "geriatri-kode.csv", "geriatri-isian.csv", "geriatri-ambang.csv"
	rows, err := readCSV(fsys, "data/klinis/"+namaKode)
	if err != nil {
		return k, err
	}
	kelompok := map[string][]string{}
	ada := map[string]bool{}
	for _, r := range rows {
		x := KodeGeri{Kelompok: r["kelompok"], Sistem: r["sistem_satusehat"], Kode: r["kode_satusehat"], Padanan: r["padanan_satusehat"], Label: r["label"], Sumber: r["sumber"]}
		kunci := x.Kelompok + "|" + x.Label
		sah := x.Kelompok != "" && x.Label != "" && x.Sumber != "" && !ada[kunci] && (x.Sistem == "") == (x.Kode == "")
		// Baris bertanda "perlu konfirmasi" tidak boleh berkode: kode yang belum pasti tidak boleh terkirim ke SATUSEHAT.
		if strings.Contains(x.Sumber, ketPerluKonfirm) && (x.Sistem != "" || x.Kode != "") {
			return k, fmt.Errorf("%s: baris %q bertanda perlu konfirmasi tetapi sistem atau kodenya terisi; kosongkan sampai padanan dikonfirmasi", namaKode, kunci)
		}
		// Pilihan tanpa kode harus dinyatakan: padanan di sumber (mis. nilai boolean) atau penanda "perlu konfirmasi".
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
	if rows, err = readCSV(fsys, "data/klinis/"+namaIsian); err != nil {
		return k, err
	}
	adaIsian := map[string]bool{}
	for _, r := range rows {
		x := IsianGeri{Bagian: r["bagian"], BagianLabel: r["bagian_label"], Kode: r["kode"], Label: r["label"], Jenis: r["jenis"],
			Kelompok: r["pilihan"], Satuan: r["satuan"], KodeObs: r["kode_observasi"], Sumber: r["sumber"]}
		sah := x.Bagian != "" && x.BagianLabel != "" && x.Kode != "" && x.Label != "" && !adaIsian[x.Kode]
		if r["maks"] != "" {
			var e error
			if x.Maks, e = strconv.Atoi(r["maks"]); e != nil || x.Maks <= 0 {
				sah = false
			}
		}
		switch x.Jenis {
		case jenisPilihIndera:
			x.Pilihan = kelompok[x.Kelompok]
			sah = sah && len(x.Pilihan) > 0 && x.Maks == 0
		case jenisBulat, jenisDesimal1:
			sah = sah && x.Kelompok == "" && x.Maks > 0
		default:
			sah = false
		}
		if !sah {
			return k, fmt.Errorf("%s: baris %q tidak valid", namaIsian, x.Kode)
		}
		adaIsian[x.Kode] = true
		k.Isian = append(k.Isian, x)
	}
	if rows, err = readCSV(fsys, "data/klinis/"+namaAmbang); err != nil {
		return k, err
	}
	for i, r := range rows {
		mn, e1 := strconv.Atoi(r["min"])
		mx, e2 := strconv.Atoi(r["max"])
		a := AmbangGeri{Instrumen: r["instrumen"], Interpretasi: r["interpretasi"], Sumber: r["sumber"], Min: mn, Max: mx}
		if e1 != nil || e2 != nil || mn < 0 || mn > mx || a.Instrumen == "" || a.Interpretasi == "" || a.Sumber == "" {
			return k, fmt.Errorf("%s: baris %d tidak valid", namaAmbang, i+2)
		}
		k.Ambang = append(k.Ambang, a)
	}
	// Setiap instrumen berambang harus punya isian total dan interpretasi; rentangnya menutup 0 sampai maks tanpa
	// celah dan tanpa tumpang tindih; setiap interpretasi harus ada di daftar pilihannya.
	per := map[string][]AmbangGeri{}
	for _, a := range k.Ambang {
		per[a.Instrumen] = append(per[a.Instrumen], a)
	}
	for ins, daftar := range per {
		total, okT := k.isian(ins + akhiranTotal)
		interp, okI := k.isian(ins + akhiranInterp)
		if !okT || !okI {
			return k, fmt.Errorf("%s: instrumen %q tidak punya isian total dan interpretasi", namaAmbang, ins)
		}
		sort.Slice(daftar, func(i, j int) bool { return daftar[i].Min < daftar[j].Min })
		next := 0
		for _, a := range daftar {
			if a.Min != next || !contains(interp.Pilihan, a.Interpretasi) {
				return k, fmt.Errorf("%s: instrumen %q rentang %d-%d tidak menyambung atau interpretasinya tidak ada di pilihan", namaAmbang, ins, a.Min, a.Max)
			}
			next = a.Max + 1
		}
		if next != total.Maks+1 {
			return k, fmt.Errorf("%s: instrumen %q tidak menutup skor 0 sampai %d", namaAmbang, ins, total.Maks)
		}
	}
	for _, kode := range []string{"minicog_total", "ad8_total", "sppb_total", "mnasf_total", "rapuh_total", "sarc_total", "iadl_total", "amt_total"} {
		if !adaIsian[kode] {
			return k, fmt.Errorf("%s: isian %q wajib ada untuk validasi dan peringatan", namaIsian, kode)
		}
	}
	return k, nil
}

func (k KatalogGeri) isian(kode string) (IsianGeri, bool) {
	for _, x := range k.Isian {
		if x.Kode == kode {
			return x, true
		}
	}
	return IsianGeri{}, false
}

// KodeGeriTunggal mengembalikan nama isian geriatri lanjutan (daftar putih penyimpanan bagian "geriatri_lanjut").
func (c *Catalog) KodeGeriTunggal() []string {
	out := make([]string, 0, len(c.GeriLanjut.Isian))
	for _, x := range c.GeriLanjut.Isian {
		out = append(out, x.Isian())
	}
	return out
}

// KodeGeriDari mengembalikan pilihan berkode geriatri lanjutan menurut kelompok dan label.
func (c *Catalog) KodeGeriDari(kelompok, label string) (KodeGeri, bool) {
	for _, x := range c.GeriLanjut.Kode {
		if x.Kelompok == kelompok && x.Label == label {
			return x, true
		}
	}
	return KodeGeri{}, false
}

// GeriLanjutTerisi menyatakan ada isian geriatri lanjutan pada pemeriksaan.
func GeriLanjutTerisi(e Encounter) bool {
	for k, v := range e.Fields {
		if strings.HasPrefix(k, prefiksGeri) && strings.TrimSpace(v) != "" {
			return true
		}
	}
	return false
}

// galatGeri memeriksa satu nilai isian. Mengembalikan "" bila sah atau kosong.
func galatGeri(x IsianGeri, v string) string {
	if v == "" {
		return ""
	}
	switch x.Jenis {
	case jenisPilihIndera:
		if !contains(x.Pilihan, v) {
			return x.Label + ": pilih salah satu dari daftar."
		}
	case jenisBulat:
		n, err := strconv.Atoi(v)
		if !hanyaAngka(v) || len(v) > 5 || err != nil || n > x.Maks {
			return fmt.Sprintf("%s: isi bilangan bulat 0 sampai %d, tanpa desimal.", x.Label, x.Maks)
		}
	case jenisDesimal1:
		// Persepuluhan tidak membatasi panjang dan menerima awalan tanda; luapan int menghasilkan nilai negatif.
		// Hanya angka dan satu pemisah desimal, paling banyak 6 karakter (mis. "100,0"), sebelum dibaca.
		n, ok := 0, false
		if len(v) <= maksPanjangDesimalGeri && hanyaAngka(strings.NewReplacer(",", "", ".", "").Replace(v)) {
			n, ok = antropometri.Persepuluhan(v)
		}
		if !ok || n < 0 || n > x.Maks {
			return fmt.Sprintf("%s: isi angka 0 sampai %s dengan paling banyak satu angka desimal.", x.Label, tulisPersepuluh(x.Maks))
		}
	}
	return ""
}

// ValidasiGeriLanjut memeriksa isian geriatri lanjutan (galat per isian). Pilihan ganda tidak dipakai.
func (c *Catalog) ValidasiGeriLanjut(f map[string]string) map[string]string {
	out := map[string]string{}
	for _, x := range c.GeriLanjut.Isian {
		k := x.Isian()
		if g := galatGeri(x, strings.TrimSpace(f[k])); g != "" {
			out[k] = g
		}
	}
	return out
}

// interpretasiGeri mengembalikan interpretasi menurut ambang sumber untuk skor total satu instrumen.
func (c *Catalog) interpretasiGeri(instrumen string, skor int) (string, bool) {
	for _, a := range c.GeriLanjut.Ambang {
		if a.Instrumen == instrumen && skor >= a.Min && skor <= a.Max {
			return a.Interpretasi, true
		}
	}
	return "", false
}

// instrumenGeri adalah instrumen berambang beserta namanya pada peringatan, urut seperti di formulir.
var instrumenGeri = []struct{ kode, nama string }{
	{"minicog", "Mini-Cog"}, {"ad8", "AD8-INA"}, {"sppb", "SPPB"}, {"mnasf", "MNA-SF"},
	{"sarc", "SARC-CalF"}, {"iadl", "IADL Lawton"}, {"rapuh", "RAPUH"},
}

// PeringatanGeriLanjut memberi peringatan lunak bagian geriatri lanjutan sebelum pemeriksaan diselesaikan (hanya bila
// bagian ini diisi). Peringatan tidak memblokir dan tidak mengubah isian; petugas yang menetapkan interpretasi.
func (c *Catalog) PeringatanGeriLanjut(e Encounter) []Peringatan {
	if !GeriLanjutTerisi(e) {
		return nil
	}
	isi := func(k string) string { return strings.TrimSpace(e.Fields[prefiksGeri+k]) }
	var w []Peringatan
	add := func(k, pesan string) { w = append(w, Peringatan{k, pesan, BagianGeriLanjut}) }
	// Simpan otomatis menyimpan isian setengah jadi; galatnya diingatkan saat selesai (sama seperti GHPR dan Indera).
	if len(c.ValidasiGeriLanjut(e.Fields)) > 0 {
		add("geri-galat", "Geriatri: ada isian yang belum benar (lihat tanda galat di bawah kolom).")
	}
	for _, ins := range instrumenGeri {
		skor, interp := isi(ins.kode+akhiranTotal), isi(ins.kode+akhiranInterp)
		switch {
		case skor != "" && interp == "":
			add("geri-"+ins.kode+"-interp", "Geriatri: skor "+ins.nama+" sudah dicatat, tetapi interpretasinya belum dipilih.")
		case skor == "" && interp != "":
			add("geri-"+ins.kode+"-skor", "Geriatri: interpretasi "+ins.nama+" sudah dipilih, tetapi skor totalnya belum dicatat.")
		case skor != "":
			n, err := strconv.Atoi(skor)
			if err != nil {
				continue // galat format sudah tampil per isian
			}
			if harap, ok := c.interpretasiGeri(ins.kode, n); ok && harap != interp {
				add("geri-"+ins.kode+"-beda", fmt.Sprintf("Geriatri: skor %s %d menurut ambang sumber masuk kategori %q, tetapi interpretasi yang dipilih %q. Periksa kembali.", ins.nama, n, harap, interp))
			}
		}
	}
	return w
}

// halamanGeriLanjut adalah data bagian geriatri lanjutan pada layar pemeriksaan (sakit) dan Kunjungan Sehat.
type halamanGeriLanjut struct {
	Isian []IsianGeri
	F     map[string]string
	Err   map[string]string
	Aksi  string // alamat tujuan formulir
	Kunci bool
	Aktif bool
}

// halamanGeriLanjutDari menyusun bagian geriatri lanjutan. aksi adalah alamat simpan; kunci menonaktifkan formulir.
func (c *Catalog) halamanGeriLanjutDari(e Encounter, aksi string, kunci bool) *halamanGeriLanjut {
	return &halamanGeriLanjut{Isian: c.GeriLanjut.Isian, F: e.Fields, Err: c.ValidasiGeriLanjut(e.Fields), Aksi: aksi, Kunci: kunci, Aktif: GeriLanjutTerisi(e)}
}
