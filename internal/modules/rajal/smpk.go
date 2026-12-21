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
//
// Notifikasi kematian ibu dan bayi (MPDN, Playbook SATUSEHAT Kematian Maternal dan Perinatal dan Postman 11) memakai
// mesin isian yang sama (bagian mpdn_*): tampil untuk kematian perempuan yang sedang hamil, bersalin, atau nifas, dan
// untuk kematian janin atau bayi sampai umur 28 hari. Kode ICD-MM dan ICD-PM dimuat dari data/terminologi.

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
	// mpdnNeonatalHr: kematian neonatal adalah kematian bayi lahir hidup sebelum 28 hari (Playbook MPDN), jadi isian
	// kematian bayi berlaku sampai umur 28 hari.
	mpdnNeonatalHr = 29
)

// KodeSMPK adalah satu pilihan berkode SMPK. Kode kosong berarti padanan SATUSEHAT belum ada (perlu konfirmasi).
type KodeSMPK struct {
	Kelompok, Sistem, Kode, Padanan, Label, Sumber string
	PenyebabLuar                                   bool // cara mati yang mewajibkan uraian penyebab eksternal
	Maternal                                       bool // kondisi saat meninggal yang termasuk kematian ibu (MPDN)
	LahirHidup                                     bool // jenis kematian bayi lahir hidup (MPDN)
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

// Induk (untuk jenis icdmm dan icdpm) adalah kode isian kelompok yang membatasi kode detail.
func (x IsianSMPK) Induk() string {
	if x.Jenis == "icdmm" || x.Jenis == "icdpm" {
		return x.Kelompok
	}
	return ""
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
	ICDMM  map[string]map[string]bool // kode ICD-10 per kelompok ICD-MM (GROUP-n)
	ICDPM  map[string]map[string]bool // kode ICD-10 per subkelompok ICD-PM (A1, I3, N9, M4, ...)
}

// loadICDKematian memuat ICD-MM dan ICD-PM (data/terminologi) dan menambahkan kelompok pilihan icdmm_grup dan
// icdpm_sebab (subkelompok sebab kematian A, I, N) ke daftar kode SMPK.
func (k *KatalogSMPK) loadICDKematian(fsys fs.FS) error {
	const sisMM, sisPM = "http://terminology.kemkes.go.id/CodeSystem/icd-10-mm", "http://terminology.kemkes.go.id/CodeSystem/icd-10-pm"
	k.ICDMM, k.ICDPM = map[string]map[string]bool{}, map[string]map[string]bool{}
	rows, err := readCSV(fsys, "data/terminologi/icd-mm.csv")
	if err != nil {
		return err
	}
	for _, r := range rows {
		switch r["tingkat"] {
		case "grup":
			k.ICDMM[r["kode"]] = map[string]bool{}
			k.Kode = append(k.Kode, KodeSMPK{Kelompok: "icdmm_grup", Sistem: sisMM, Kode: r["kode"], Padanan: r["display"], Label: r["kode"] + " " + r["display"], Sumber: "ICD-MM"})
		case "kode":
			if k.ICDMM[r["grup"]] == nil {
				return fmt.Errorf("icd-mm.csv: kelompok %q belum didefinisikan untuk %s", r["grup"], r["kode"])
			}
			k.ICDMM[r["grup"]][r["kode"]] = true
		}
	}
	if rows, err = readCSV(fsys, "data/terminologi/icd-pm.csv"); err != nil {
		return err
	}
	for _, r := range rows {
		switch r["tingkat"] {
		case "subgrup":
			k.ICDPM[r["kode"]] = map[string]bool{}
			if r["grup"] != "M" {
				k.Kode = append(k.Kode, KodeSMPK{Kelompok: "icdpm_sebab", Sistem: sisPM, Kode: r["kode"], Padanan: r["display"], Label: r["kode"] + " " + r["display"], Sumber: "ICD-PM"})
			}
		case "kode":
			if k.ICDPM[r["subgrup"]] == nil {
				return fmt.Errorf("icd-pm.csv: subkelompok %q belum didefinisikan untuk %s", r["subgrup"], r["kode"])
			}
			k.ICDPM[r["subgrup"]][r["kode"]] = true
		}
	}
	return nil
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
			Label: r["label"], Sumber: r["sumber"], PenyebabLuar: r["tanda"] == "penyebab_luar", Maternal: r["tanda"] == "maternal", LahirHidup: r["tanda"] == "lahir_hidup"}
		kunci := x.Kelompok + "|" + x.Label
		tanpaKode := x.Kode == "" && x.Sistem == "" && strings.Contains(x.Sumber, "perlu konfirmasi")
		if x.Kelompok == "" || x.Label == "" || ada[kunci] || (!tanpaKode && (x.Kode == "" || x.Sistem == "")) {
			return k, fmt.Errorf("smpk-kode.csv: baris %q tidak valid", kunci)
		}
		ada[kunci] = true
		kelompok[x.Kelompok] = append(kelompok[x.Kelompok], x.Label)
		k.Kode = append(k.Kode, x)
	}
	nCSV := len(k.Kode)
	if err := k.loadICDKematian(fsys); err != nil {
		return k, err
	}
	for _, x := range k.Kode[nCSV:] {
		kelompok[x.Kelompok] = append(kelompok[x.Kelompok], x.Label)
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
			x.Kelompok = r["pilihan"]
			if x.Jenis == "pilihan" || x.Jenis == "multi" {
				x.Pilihan = kelompok[r["pilihan"]]
			}
		}
		sah := x.Bagian != "" && x.Kode != "" && x.Label != "" && !adaIsian[x.Kode] && e1 == nil && e2 == nil && x.Min <= x.Maks
		switch x.Jenis {
		case "angka", "desimal", "tanggal", "waktu", "teks":
			sah = sah && r["pilihan"] == "" && r["maks"] != ""
		case "pilihan", "multi":
			sah = sah && len(x.Pilihan) > 0
		case "icd", "kelainan":
			sah = sah && r["pilihan"] == ""
		case "icdmm", "icdpm":
			sah = sah && r["pilihan"] != "" // kode isian kelompok induk; diperiksa setelah semua isian dimuat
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
	for _, x := range k.semua() {
		if x.Induk() != "" && !adaIsian[x.Induk()] {
			return k, fmt.Errorf("smpk-isian.csv: isian induk %q untuk %q tidak ada", x.Induk(), x.Kode)
		}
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
func (c *Catalog) bagianSMPKBerlaku(bagian string, f map[string]string, p loket.Pasien, hari time.Time) bool {
	n, sat, ok := usiaSMPK(f, p, hari)
	perempuan := p.JK == "P" && (!ok || (sat == "a" && n >= smpkPerempuanMin && n <= smpkPerempuanMax))
	bayi := !ok || sat == "h" || (sat == "d" && n < mpdnNeonatalHr)
	maternal := false
	if x, ada := c.KodeSMPKDari("kondisi_hamil", f["smpk_kondisi_hamil"]); ada {
		maternal = perempuan && x.Maternal
	}
	switch bagian {
	case "perempuan":
		return perempuan
	case "perinatal", "mpdn_bayi":
		return bayi
	case "mpdn_ibu":
		return maternal
	case "mpdn_kehamilan":
		return maternal || bayi
	}
	return true
}

// perinatalSMPK menyatakan kematian perinatal menurut Pedoman SMPK 5.2.2 (umur 0–6 hari atau umur tidak diketahui).
func perinatalSMPK(f map[string]string, p loket.Pasien, hari time.Time) bool {
	n, sat, ok := usiaSMPK(f, p, hari)
	return !ok || sat == "h" || (sat == "d" && n < smpkPerinatalHr)
}

// UsiaMenitMPDN menghitung umur bayi saat meninggal dalam menit (Postman 11, lahir hidup) dari tanggal dan jam lahir dan
// meninggal pada isian SMPK. ok=false bila salah satu belum diisi atau waktu meninggal sebelum lahir.
func UsiaMenitMPDN(f map[string]string) (int, bool) {
	lahir, ok1 := waktuSMPK(f["smpk_waktu_lahir"])
	mati, ok2 := waktuSMPK(f["smpk_waktu_meninggal"])
	if !ok1 || !ok2 || mati.Before(lahir) {
		return 0, false
	}
	return int(mati.Sub(lahir) / time.Minute), true
}

// desimalPersepuluh membaca bilangan dengan paling banyak satu angka desimal (titik atau koma) sebagai persepuluhan,
// tanpa float.
func desimalPersepuluh(v string) (int, bool) {
	v = strings.ReplaceAll(strings.TrimSpace(v), ",", ".")
	bulat, pecahan, adaTitik := strings.Cut(v, ".")
	if bulat == "" || (adaTitik && len(pecahan) != 1) {
		return 0, false
	}
	n, err := strconv.Atoi(bulat)
	if err != nil || n < 0 || strings.ContainsAny(bulat, "+-") {
		return 0, false
	}
	d := 0
	if adaTitik {
		if d, err = strconv.Atoi(pecahan); err != nil || strings.ContainsAny(pecahan, "+-") {
			return 0, false
		}
	}
	return n*10 + d, true
}

// kodeICDKematian memeriksa kode detail ICD-MM/ICD-PM terhadap kelompok induk yang dipilih (bila ada).
func (c *Catalog) kodeICDKematian(x IsianSMPK, v string, f map[string]string) string {
	daftar := c.SMPK.ICDMM
	if x.Jenis == "icdpm" {
		daftar = c.SMPK.ICDPM
	}
	induk := f[prefiksSMPK+x.Induk()]
	if g, ok := c.KodeSMPKDari(c.isianSMPK(x.Induk()).Kelompok, induk); ok {
		if !daftar[g.Kode][v] {
			return x.Label + ": kode tidak termasuk kelompok " + g.Kode + "."
		}
		return ""
	}
	for _, kode := range daftar {
		if kode[v] {
			return x.Label + ": pilih kelompoknya lebih dulu."
		}
	}
	return x.Label + ": kode tidak dikenal."
}

// isianSMPK mengembalikan definisi isian SMPK menurut kode.
func (c *Catalog) isianSMPK(kode string) IsianSMPK {
	for _, x := range c.SMPK.semua() {
		if x.Kode == kode {
			return x
		}
	}
	return IsianSMPK{}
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
		case "icdmm", "icdpm":
			if m := c.kodeICDKematian(x, strings.ToUpper(v), f); m != "" {
				out[k] = m
			}
		case "kelainan":
			v = strings.ToUpper(v)
			ada := false
			for _, kode := range c.SMPK.ICDPM {
				ada = ada || kode[v]
			}
			if !ada || !strings.HasPrefix(v, "Q") {
				out[k] = x.Label + ": isi kode ICD-PM kelainan bawaan (Q00–Q99)."
			}
		case "desimal":
			if n, ok := desimalPersepuluh(v); !ok || n < x.Min*10 || n > x.Maks*10 {
				out[k] = fmt.Sprintf("%s: isi angka %d sampai %d, paling banyak satu angka di belakang koma.", x.Label, x.Min, x.Maks)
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
	if c.bagianSMPKBerlaku("perempuan", f, p, hari) && kosong("hamil_1th") {
		add("smpk-perempuan", "SMPK: kematian perempuan umur 10–54 tahun; riwayat hamil 1 tahun terakhir belum diisi.")
	}
	if perinatalSMPK(f, p, hari) && (kosong("lahir_mati") || kosong("berat_lahir")) {
		add("smpk-perinatal", "SMPK: kematian umur 0–6 hari; lahir mati atau berat lahir belum diisi.")
	}
	w = append(w, c.peringatanMPDN(e, p, hari)...)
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

// peringatanMPDN memberi peringatan lunak notifikasi kematian ibu dan bayi (MPDN).
func (c *Catalog) peringatanMPDN(e Encounter, p loket.Pasien, hari time.Time) []Peringatan {
	f := e.Fields
	var w []Peringatan
	add := func(k, pesan string) { w = append(w, Peringatan{k, pesan, "smpk"}) }
	kosong := func(k string) bool { return strings.TrimSpace(f[prefiksSMPK+k]) == "" }
	if c.bagianSMPKBerlaku("mpdn_ibu", f, p, hari) && (kosong("masa_kematian") || kosong("sebab_ibu_grup") || kosong("tempat_meninggal_ibu")) {
		add("mpdn-ibu", "MPDN: kematian ibu; masa terjadi kematian, kelompok dugaan sebab (ICD-MM), atau jenis tempat meninggal belum diisi.")
	}
	if c.bagianSMPKBerlaku("mpdn_bayi", f, p, hari) {
		if kosong("jenis_kematian") || kosong("sebab_bayi_subgrup") || kosong("tempat_meninggal_bayi") {
			add("mpdn-bayi", "MPDN: kematian bayi; jenis kematian, kelompok dugaan sebab (ICD-PM), atau jenis tempat meninggal belum diisi.")
		}
		jenis, _ := c.KodeSMPKDari("jenis_kematian_bayi", f["smpk_jenis_kematian"])
		switch {
		case !kosong("jenis_kematian") && jenis.LahirHidup && (kosong("apgar1") || kosong("berat_meninggal")):
			add("mpdn-lahir-hidup", "MPDN: bayi lahir hidup; skor APGAR menit ke-1 atau berat saat meninggal belum diisi.")
		case !kosong("jenis_kematian") && !jenis.LahirHidup && kosong("maserasi"):
			add("mpdn-maserasi", "MPDN: lahir mati; maserasi belum diisi.")
		}
		if !kosong("jenis_kematian") && !kosong("lahir_mati") && (f["smpk_lahir_mati"] == "Ya") == jenis.LahirHidup {
			add("mpdn-jenis", "MPDN: jenis kematian bayi tidak sesuai dengan isian lahir mati pada SMPK; periksa keduanya.")
		}
	}
	g, okG := strconv.Atoi(strings.TrimSpace(f["smpk_gravida"]))
	pa, okP := strconv.Atoi(strings.TrimSpace(f["smpk_partus"]))
	ab, okA := strconv.Atoi(strings.TrimSpace(f["smpk_abortus"]))
	if okG == nil && okP == nil && okA == nil && pa+ab > g {
		add("mpdn-gpa", "MPDN: jumlah partus dan abortus melebihi gravida; periksa riwayat kehamilan.")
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
	Menit  string // umur bayi saat meninggal dalam menit (MPDN), kosong bila waktu lahir atau meninggal belum diisi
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
		if c.bagianSMPKBerlaku(b.Kode, e.Fields, p, hari) {
			h.Bagian = append(h.Bagian, b)
		}
	}
	if n, sat, ok := usiaSMPK(e.Fields, p, hari); ok {
		h.Usia = strconv.Itoa(n) + " " + labelSatuanUsia[sat]
	}
	if m, ok := UsiaMenitMPDN(e.Fields); ok && c.bagianSMPKBerlaku("mpdn_bayi", e.Fields, p, hari) {
		h.Menit = strconv.Itoa(m)
	}
	return h
}
