package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Sertifikat Medis Penyebab Kematian (SMPK) pada layar pemeriksaan, menurut Postman SATUSEHAT 48 (Use Case SMPK; isi
// playbook SMPK hanya pengantar) dan Pedoman Penulisan SMPK 2022 (Badan Litbangkes). Isian dimuat dari
// data/klinis/smpk-isian.csv, pilihan berkode dari data/klinis/smpk-kode.csv. Pilihan pedoman yang belum punya kode
// pada contoh Postman dibiarkan tanpa kode (perlu konfirmasi) dan diberi peringatan lunak, tidak ditebak.
// Bagian SMPK tampil bila cara keluar pemeriksaan = Meninggal.

// CaraKeluarMeninggal adalah pilihan cara keluar yang memunculkan isian SMPK.
const CaraKeluarMeninggal = "Meninggal"

// prefiksSMPK adalah awalan nama isian SMPK pada formulir (smpk_<kode>).
const prefiksSMPK = "smpk_"

// Batas kelompok isian menurut Pedoman SMPK 2022: butir 9 (perempuan umur 10–54 tahun) dan 5.2.2 (kematian perinatal
// umur 0–6 hari atau lahir mati). Ini batas formulir, bukan ambang klinis.
const (
	smpkPerempuanMin = 10
	smpkPerempuanMax = 54
	smpkPerinatalHr  = 7
)

// KodeSMPK adalah satu pilihan berkode SMPK. Kode kosong berarti padanan SATUSEHAT belum ada (perlu konfirmasi).
type KodeSMPK struct {
	Kelompok, Sistem, Kode, Padanan, Label, Sumber string
	PenyebabLuar                                   bool // cara mati yang mewajibkan uraian penyebab eksternal
}

// IsianSMPK adalah satu isian SMPK. Jenis: angka, pilihan, multi, tanggal, waktu (tanggal dan jam), teks, icd.
// Untuk tanggal dan waktu, Min dan Maks adalah selisih hari terhadap hari layanan; untuk teks, Maks adalah panjang
// maksimal.
type IsianSMPK struct {
	Bagian, Kode, Label, Jenis, Kelompok string
	SistemObs, KodeObs                   string // kode Observation SATUSEHAT untuk isian ini (kosong untuk icd/satuan)
	Pilihan                              []string
	Min, Maks                            int
}

// Isian mengembalikan nama isian formulir.
func (x IsianSMPK) Isian() string { return prefiksSMPK + x.Kode }

// BagianSMPK mengelompokkan isian SMPK.
type BagianSMPK struct {
	Kode, Label string
	Isian       []IsianSMPK
}

// KatalogSMPK memuat isian dan pilihan berkode SMPK.
type KatalogSMPK struct {
	Bagian []BagianSMPK
	Kode   []KodeSMPK
}

func loadSMPK(fsys fs.FS) (KatalogSMPK, error) {
	var k KatalogSMPK
	rows, err := readCSV(fsys, "data/klinis/smpk-kode.csv")
	if err != nil {
		return k, err
	}
	kelompok := map[string][]string{}
	ada := map[string]bool{}
	for _, r := range rows {
		x := KodeSMPK{Kelompok: r["kelompok"], Sistem: r["sistem_satusehat"], Kode: r["kode_satusehat"], Padanan: r["padanan_satusehat"],
			Label: r["label"], Sumber: r["sumber"], PenyebabLuar: r["penyebab_luar"] == "ya"}
		kunci := x.Kelompok + "|" + x.Label
		tanpaKode := x.Kode == "" && x.Sistem == "" && strings.Contains(x.Sumber, "perlu konfirmasi")
		if x.Kelompok == "" || x.Label == "" || ada[kunci] || (!tanpaKode && (x.Kode == "" || x.Sistem == "")) {
			return k, fmt.Errorf("smpk-kode.csv: baris %q tidak valid", kunci)
		}
		ada[kunci] = true
		kelompok[x.Kelompok] = append(kelompok[x.Kelompok], x.Label)
		k.Kode = append(k.Kode, x)
	}
	if rows, err = readCSV(fsys, "data/klinis/smpk-isian.csv"); err != nil {
		return k, err
	}
	adaIsian := map[string]bool{}
	for _, r := range rows {
		x := IsianSMPK{Bagian: r["bagian"], Kode: r["kode"], Label: r["label"], Jenis: r["jenis"], SistemObs: r["sistem_observasi"], KodeObs: r["kode_observasi"]}
		var e1, e2 error
		if r["min"] != "" || r["maks"] != "" {
			x.Min, e1 = strconv.Atoi(r["min"])
			x.Maks, e2 = strconv.Atoi(r["maks"])
		}
		if r["pilihan"] != "" {
			x.Kelompok, x.Pilihan = r["pilihan"], kelompok[r["pilihan"]]
		}
		sah := x.Bagian != "" && x.Kode != "" && x.Label != "" && !adaIsian[x.Kode] && e1 == nil && e2 == nil && x.Min <= x.Maks
		switch x.Jenis {
		case "angka", "tanggal", "waktu", "teks":
			sah = sah && r["pilihan"] == "" && r["maks"] != ""
		case "pilihan", "multi":
			sah = sah && len(x.Pilihan) > 0
		case "icd":
			sah = sah && r["pilihan"] == ""
		default:
			sah = false
		}
		if !sah {
			return k, fmt.Errorf("smpk-isian.csv: baris %q tidak valid", x.Kode)
		}
		adaIsian[x.Kode] = true
		if len(k.Bagian) == 0 || k.Bagian[len(k.Bagian)-1].Kode != x.Bagian {
			k.Bagian = append(k.Bagian, BagianSMPK{Kode: x.Bagian, Label: r["bagian_label"]})
		}
		b := &k.Bagian[len(k.Bagian)-1]
		b.Isian = append(b.Isian, x)
	}
	return k, nil
}

func (k KatalogSMPK) semua() []IsianSMPK {
	var out []IsianSMPK
	for _, b := range k.Bagian {
		out = append(out, b.Isian...)
	}
	return out
}

// KodeSMPKTunggal mengembalikan nama isian SMPK bernilai tunggal (daftar putih penyimpanan bagian "smpk").
func (c *Catalog) KodeSMPKTunggal() []string {
	var out []string
	for _, x := range c.SMPK.semua() {
		if x.Jenis != "multi" {
			out = append(out, x.Isian())
		}
	}
	return out
}

// KodeSMPKGanda mengembalikan nama isian SMPK yang boleh berisi beberapa pilihan.
func (c *Catalog) KodeSMPKGanda() []string {
	var out []string
	for _, x := range c.SMPK.semua() {
		if x.Jenis == "multi" {
			out = append(out, x.Isian())
		}
	}
	return out
}

// KodeSMPKDari mengembalikan pilihan berkode SMPK menurut kelompok dan label.
func (c *Catalog) KodeSMPKDari(kelompok, label string) (KodeSMPK, bool) {
	for _, x := range c.SMPK.Kode {
		if x.Kelompok == kelompok && x.Label == label {
			return x, true
		}
	}
	return KodeSMPK{}, false
}

// barisPenyebab adalah baris penyebab kematian Bagian I (a–d) dan Bagian II (kondisi lain) pada SMPK.
var barisPenyebab = []struct{ kode, label string }{
	{"a", "I.a"}, {"b", "I.b"}, {"c", "I.c"}, {"d", "I.d"}, {"lain1", "II (1)"}, {"lain2", "II (2)"},
}

const formatWaktuSMPK = "2006-01-02T15:04"

// waktuSMPK membaca isian tanggal dan jam (datetime-local).
func waktuSMPK(v string) (time.Time, bool) {
	t, err := time.Parse(formatWaktuSMPK, strings.TrimSpace(v))
	return t, err == nil
}

// UsiaMeninggal menghitung umur saat meninggal menurut Pedoman SMPK 2022 butir 8: di bawah 24 jam dalam jam, di bawah
// 1 bulan dalam hari, 1–11 bulan dalam bulan, 1 tahun ke atas dalam tahun; dibulatkan ke bawah. Satuan memakai kode
// UCUM SATUSEHAT (h, d, mo, a). ok=false bila tanggal lahir tidak diketahui atau sesudah waktu meninggal.
func UsiaMeninggal(lahir, mati time.Time) (n int, satuan string, ok bool) {
	if lahir.IsZero() || mati.Before(lahir) {
		return 0, "", false
	}
	if d := mati.Sub(lahir); d < 24*time.Hour {
		return int(d / time.Hour), "h", true
	}
	bulan := (mati.Year()-lahir.Year())*12 + int(mati.Month()) - int(lahir.Month())
	if mati.Day() < lahir.Day() || (mati.Day() == lahir.Day() && clock(mati) < clock(lahir)) {
		bulan--
	}
	switch {
	case bulan < 1:
		return int(mati.Sub(lahir) / (24 * time.Hour)), "d", true
	case bulan < 12:
		return bulan, "mo", true
	default:
		return bulan / 12, "a", true
	}
}

func clock(t time.Time) time.Duration {
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute + time.Duration(t.Second())*time.Second
}

// usiaSMPK menghitung umur saat meninggal dari isian: tanggal dan jam lahir SMPK bila terisi, bila tidak tanggal lahir
// pasien; waktu meninggal SMPK bila terisi, bila tidak hari layanan.
func usiaSMPK(f map[string]string, p loket.Pasien, hari time.Time) (int, string, bool) {
	lahir := time.Date(p.TglLahir.Year(), p.TglLahir.Month(), p.TglLahir.Day(), 0, 0, 0, 0, time.UTC)
	if p.TglLahir.IsZero() {
		lahir = time.Time{}
	}
	if t, ok := waktuSMPK(f["smpk_waktu_lahir"]); ok {
		lahir = t
	}
	mati := time.Date(hari.Year(), hari.Month(), hari.Day(), hari.Hour(), hari.Minute(), 0, 0, time.UTC)
	if t, ok := waktuSMPK(f["smpk_waktu_meninggal"]); ok {
		mati = t
	}
	return UsiaMeninggal(lahir, mati)
}

// labelSatuanUsia adalah label satuan umur saat meninggal.
var labelSatuanUsia = map[string]string{"h": "jam", "d": "hari", "mo": "bulan", "a": "tahun"}

// bagianSMPKBerlaku menyatakan bagian SMPK berlaku untuk pasien: perempuan hanya untuk perempuan umur 10–54 tahun,
// perinatal hanya untuk umur 0–6 hari (atau bila umur tidak diketahui). Bagian lain selalu berlaku.
func bagianSMPKBerlaku(bagian string, f map[string]string, p loket.Pasien, hari time.Time) bool {
	n, sat, ok := usiaSMPK(f, p, hari)
	switch bagian {
	case "perempuan":
		return p.JK == "P" && (!ok || (sat == "a" && n >= smpkPerempuanMin && n <= smpkPerempuanMax))
	case "perinatal":
		return !ok || sat == "h" || (sat == "d" && n < smpkPerinatalHr)
	}
	return true
}

// ValidasiSMPK memeriksa isian SMPK yang terisi (galat per isian). hari adalah hari layanan.
func (c *Catalog) ValidasiSMPK(f map[string]string, hari time.Time) map[string]string {
	out := map[string]string{}
	h0 := time.Date(hari.Year(), hari.Month(), hari.Day(), 0, 0, 0, 0, time.UTC)
	selisih := func(t time.Time) int {
		return int(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).Sub(h0).Hours() / 24)
	}
	for _, x := range c.SMPK.semua() {
		k := x.Isian()
		v := strings.TrimSpace(f[k])
		if v == "" {
			continue
		}
		switch x.Jenis {
		case "angka":
			if !angkaAntara(v, x.Min, x.Maks) {
				out[k] = fmt.Sprintf("%s: isi angka %d sampai %d.", x.Label, x.Min, x.Maks)
			}
		case "pilihan":
			if !contains(x.Pilihan, v) {
				out[k] = x.Label + ": pilih salah satu dari daftar."
			}
		case "teks":
			if len([]rune(v)) > x.Maks {
				out[k] = fmt.Sprintf("%s: paling banyak %d karakter.", x.Label, x.Maks)
			}
		case "icd":
			if _, ok := c.ICD(strings.ToUpper(v)); !ok {
				out[k] = x.Label + ": kode ICD-10 tidak dikenal."
			}
		case "tanggal", "waktu":
			var t time.Time
			var err error
			if x.Jenis == "tanggal" {
				t, err = time.Parse("2006-01-02", v)
			} else {
				t, err = time.Parse(formatWaktuSMPK, v)
			}
			switch {
			case err != nil:
				out[k] = x.Label + ": tanggal tidak valid."
			case selisih(t) < x.Min || selisih(t) > x.Maks:
				out[k] = x.Label + ": tanggal di luar rentang yang wajar; periksa tanggalnya."
			}
		}
	}
	// Selang waktu dan satuannya diisi berpasangan.
	for _, b := range barisPenyebab {
		ki, ks := prefiksSMPK+b.kode+"_interval", prefiksSMPK+b.kode+"_satuan"
		iv, sat := strings.TrimSpace(f[ki]), strings.TrimSpace(f[ks])
		if iv != "" && sat == "" && out[ks] == "" {
			out[ks] = "Pilih satuan selang waktu."
		}
		if iv == "" && sat != "" && out[ki] == "" {
			out[ki] = "Isi selang waktu, atau kosongkan satuannya."
		}
	}
	// Kejadian sebelum meninggal tidak boleh sesudah waktu meninggal.
	if mati, ok := waktuSMPK(f["smpk_waktu_meninggal"]); ok && out["smpk_waktu_meninggal"] == "" {
		tglMati := mati.Format("2006-01-02")
		for _, k := range []string{"smpk_tgl_kejadian", "smpk_tgl_operasi"} {
			if v := strings.TrimSpace(f[k]); v != "" && out[k] == "" && v > tglMati {
				out[k] = "Tanggal ini sesudah tanggal meninggal; periksa tanggalnya."
			}
		}
		if lahir, ok := waktuSMPK(f["smpk_waktu_lahir"]); ok && out["smpk_waktu_lahir"] == "" && lahir.After(mati) {
			out["smpk_waktu_lahir"] = "Waktu lahir sesudah waktu meninggal; periksa isiannya."
		}
	}
	if strings.TrimSpace(f["smpk_tgl_operasi"]) != "" && f["smpk_operasi"] != "Ya" && out["smpk_tgl_operasi"] == "" {
		out["smpk_tgl_operasi"] = "Tanggal operasi diisi bila ada operasi dalam 4 minggu sebelum meninggal (pilih Ya)."
	}
	return out
}

// PeringatanSMPK memberi peringatan lunak SMPK sebelum pemeriksaan diselesaikan, hanya bila cara keluar Meninggal.
func (c *Catalog) PeringatanSMPK(e Encounter, p loket.Pasien, hari time.Time) []Peringatan {
	f := e.Fields
	if f["cara_keluar"] != CaraKeluarMeninggal {
		return nil
	}
	var w []Peringatan
	add := func(k, pesan string) { w = append(w, Peringatan{k, pesan, "smpk"}) }
	kosong := func(k string) bool { return strings.TrimSpace(f[prefiksSMPK+k]) == "" }
	if kosong("waktu_meninggal") {
		add("smpk-waktu", "SMPK: tanggal dan jam meninggal belum diisi.")
	}
	if kosong("cara_mati") {
		add("smpk-cara", "SMPK: kelompok penyebab kematian (cara mati) belum dipilih.")
	}
	if kosong("a_teks") {
		add("smpk-a", "SMPK: penyebab langsung kematian (I.a) belum diisi.")
	}
	for _, b := range barisPenyebab {
		if !kosong(b.kode+"_teks") && kosong(b.kode+"_icd") {
			add("smpk-icd-"+b.kode, "SMPK: penyebab "+b.label+" belum berkode ICD-10; kode diverifikasi petugas pengkode.")
		}
	}
	if (!kosong("d_teks") && (kosong("b_teks") || kosong("c_teks"))) || (!kosong("c_teks") && kosong("b_teks")) {
		add("smpk-urutan", "SMPK: urutan penyebab I.a sampai I.d berlubang; isi berurutan dari a.")
	}
	if x, ok := c.KodeSMPKDari("cara_mati", f["smpk_cara_mati"]); ok && x.PenyebabLuar && (kosong("uraian_kejadian") || kosong("tempat_kejadian")) {
		add("smpk-eksternal", "SMPK: kematian karena penyebab luar; uraian kejadian atau tempat kejadian belum diisi.")
	}
	if f["smpk_operasi"] == "Ya" && (kosong("tgl_operasi") || kosong("alasan_operasi")) {
		add("smpk-operasi", "SMPK: ada operasi dalam 4 minggu terakhir; tanggal atau alasan operasi belum diisi.")
	}
	if len(e.Multi["smpk_dasar_diagnosis"]) == 0 {
		add("smpk-dasar", "SMPK: dasar diagnosis penyebab kematian belum dipilih.")
	}
	if bagianSMPKBerlaku("perempuan", f, p, hari) && kosong("hamil_1th") {
		add("smpk-perempuan", "SMPK: kematian perempuan umur 10–54 tahun; riwayat hamil 1 tahun terakhir belum diisi.")
	}
	if bagianSMPKBerlaku("perinatal", f, p, hari) && (kosong("lahir_mati") || kosong("berat_lahir")) {
		add("smpk-perinatal", "SMPK: kematian umur 0–6 hari; lahir mati atau berat lahir belum diisi.")
	}
	for _, x := range c.SMPK.semua() {
		if x.Kelompok == "" {
			continue
		}
		nilai := e.Multi[x.Isian()]
		if x.Jenis != "multi" {
			nilai = []string{f[x.Isian()]}
		}
		for _, v := range nilai {
			if k, ok := c.KodeSMPKDari(x.Kelompok, v); ok && k.Kode == "" {
				add("smpk-kode-"+x.Kode, "SMPK: pilihan \""+v+"\" belum punya kode SATUSEHAT (perlu konfirmasi Dinkes).")
			}
		}
	}
	return w
}

// halamanSMPK adalah data bagian SMPK pada layar pemeriksaan.
type halamanSMPK struct {
	Bagian []BagianSMPK
	F      map[string]string
	Multi  map[string][]string
	Err    map[string]string
	Usia   string // umur saat meninggal menurut Pedoman SMPK, kosong bila belum dapat dihitung
}

// Terpilih menyatakan pilihan p tercentang pada isian ganda k. Dipakai templat.
func (h halamanSMPK) Terpilih(k, p string) bool { return contains(h.Multi[k], p) }

// halamanSMPKDari menyusun bagian SMPK untuk layar pemeriksaan; nil bila cara keluar bukan Meninggal.
func (c *Catalog) halamanSMPKDari(e Encounter, p loket.Pasien, hari time.Time) *halamanSMPK {
	if e.Fields["cara_keluar"] != CaraKeluarMeninggal {
		return nil
	}
	h := &halamanSMPK{F: e.Fields, Multi: e.Multi, Err: c.ValidasiSMPK(e.Fields, hari)}
	for _, b := range c.SMPK.Bagian {
		if bagianSMPKBerlaku(b.Kode, e.Fields, p, hari) {
			h.Bagian = append(h.Bagian, b)
		}
	}
	if n, sat, ok := usiaSMPK(e.Fields, p, hari); ok {
		h.Usia = strconv.Itoa(n) + " " + labelSatuanUsia[sat]
	}
	return h
}
