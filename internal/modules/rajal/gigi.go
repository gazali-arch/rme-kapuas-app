package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Rekam medis kedokteran gigi dengan odontogram, mengikuti Panduan Rekam Medis Kedokteran Gigi (Kemenkes dan PDGI, 2015;
// repo referensi juknis/gigi). Penomoran gigi memakai sistem FDI. Isian tiap gigi memuat singkatan kondisi menurut daftar
// singkatan panduan (data/klinis/gigi-kondisi.csv). Aplikasi TIDAK menentukan diagnosis atau kondisi gigi. Dokter gigi
// atau perawat gigi mencatat, aplikasi memeriksa penulisan singkatan dan menghitung angka bantu D, M, dan F.

// PoliGigi adalah kode poli gigi di Puskesmas (gedung).
const PoliGigi = "GIGI"

// KondisiGigi adalah satu singkatan pada daftar singkatan odontogram.
type KondisiGigi struct {
	Kode, Nama, Kelompok string
	Halaman              int // nomor halaman cetak pada panduan
	// Padanan pada Lampiran Terminologi Gigi SATUSEHAT (26 Agustus 2024); kosong bila belum ada pada berkas yang tersimpan.
	SistemSatusehat, KodeSatusehat, PadananSatusehat string
	LampiranSatusehat                                string
}

// Kelompok kondisi gigi pada daftar singkatan.
const (
	GigiKondisi   = "kondisi"
	GigiRestorasi = "restorasi"
	GigiProtesa   = "protesa"
)

// Permukaan gigi yang wajib diisi untuk karies atau tambalan (panduan hlm. 13): M, O, D, V, L.
const permukaanGigi = "MODVL"

// Penomoran FDI. Tiap baris ditulis dari sisi kanan pasien ke kiri, sama dengan gambar odontogram.
var (
	GigiTetapAtas   = []string{"18", "17", "16", "15", "14", "13", "12", "11", "21", "22", "23", "24", "25", "26", "27", "28"}
	GigiTetapBawah  = []string{"48", "47", "46", "45", "44", "43", "42", "41", "31", "32", "33", "34", "35", "36", "37", "38"}
	GigiSusuAtas    = []string{"55", "54", "53", "52", "51", "61", "62", "63", "64", "65"}
	GigiSusuBawah   = []string{"85", "84", "83", "82", "81", "71", "72", "73", "74", "75"}
	OpsiOklusi      = []string{"Normal Bite", "Cross Bite", "Steep Bite"}
	OpsiTorusPalat  = []string{"Tidak Ada", "Kecil", "Sedang", "Besar", "Multiple"}
	OpsiTorusMandib = []string{"Tidak ada", "Sisi kiri", "Sisi kanan", "Kedua sisi"}
	OpsiPalatum     = []string{"Dalam", "Sedang", "Rendah"}
	OpsiAdaTidak    = []string{"Tidak Ada", "Ada"}
	OpsiTekananDrh  = []string{"Hipertensi", "Hipotensi", "Normal"}
	OpsiRhesus      = []string{"Positif", "Negatif"}
	OpsiHamilGigi   = []string{"Hamil", "Tidak hamil", "Tidak berlaku"}
	// Interpretasi OHIS memakai tiga pilihan pada Playbook SATUSEHAT Gigi (hlm. 15); batas skor ditetapkan dokter gigi.
	OpsiOHIS = []string{"Baik", "Sedang (cukup baik)", "Buruk"}
)

// KeluhanMedisGigi adalah butir "data medis yang perlu diperhatikan" pada lembar identitas (panduan hlm. 5).
var KeluhanMedisGigi = []struct{ Kode, Nama string }{
	{"jantung", "Penyakit jantung"}, {"diabetes", "Diabetes"}, {"hemofilia", "Hemofilia"},
	{"hepatitis", "Hepatitis"}, {"gastritis", "Gastritis"}, {"lain", "Penyakit lainnya"},
}

// SemuaGigi mengembalikan seluruh nomor FDI gigi tetap lalu gigi susu.
func SemuaGigi() []string {
	var out []string
	for _, l := range [][]string{GigiTetapAtas, GigiTetapBawah, GigiSusuAtas, GigiSusuBawah} {
		out = append(out, l...)
	}
	return out
}

func loadGigi(fsys fs.FS) ([]KondisiGigi, error) {
	rows, err := readCSV(fsys, "data/klinis/gigi-kondisi.csv")
	if err != nil {
		return nil, err
	}
	ada := map[string]bool{}
	out := make([]KondisiGigi, 0, len(rows))
	for _, r := range rows {
		hal, errHal := strconv.Atoi(r["halaman"])
		k := KondisiGigi{Kode: r["kode"], Nama: r["nama"], Kelompok: r["kelompok"], Halaman: hal, SistemSatusehat: r["sistem_satusehat"],
			KodeSatusehat: r["kode_satusehat"], PadananSatusehat: r["padanan_satusehat"], LampiranSatusehat: r["lampiran_satusehat"]}
		if (k.KodeSatusehat == "") != (k.SistemSatusehat == "") {
			return nil, fmt.Errorf("gigi-kondisi.csv: baris %q memuat kode SATUSEHAT tanpa sistem atau sebaliknya", r["kode"])
		}
		if k.Kode == "" || k.Nama == "" || errHal != nil || ada[k.Kode] ||
			(k.Kelompok != GigiKondisi && k.Kelompok != GigiRestorasi && k.Kelompok != GigiProtesa) {
			return nil, fmt.Errorf("gigi-kondisi.csv: baris %q tidak valid", r["kode"])
		}
		ada[k.Kode] = true
		out = append(out, k)
	}
	return out, nil
}

// PakaiGigi menyatakan kunjungan memakai rekam medis gigi: kunjungan Poli Gigi di Puskesmas (gedung).
func PakaiGigi(k loket.Kunjungan) bool {
	return k.TitikLayanan == "" && k.PoliKode == PoliGigi
}

// KodeGigi mengembalikan seluruh isian layar rekam medis gigi (daftar putih penyimpanan).
func (c *Catalog) KodeGigi() []string {
	out := []string{"gigi_gol_darah", "gigi_td_sis", "gigi_td_dia", "gigi_td_kat", "gigi_alergi_obat", "gigi_alergi_makanan",
		"gigi_oklusi", "gigi_torus_palatinus", "gigi_torus_mandibularis", "gigi_palatum", "gigi_diastema", "gigi_diastema_ket",
		"gigi_anomali", "gigi_anomali_ket", "gigi_lain", "gigi_d", "gigi_m", "gigi_f", "gigi_foto", "gigi_rontgen",
		"gigi_rawat_gigi", "gigi_rawat_perawatan", "gigi_rawat_ket",
		// Variabel Playbook SATUSEHAT Gigi: rhesus, status kehamilan, OHIS, bahan restorasi dan protesa.
		"gigi_rhesus", "gigi_hamil", "gigi_di", "gigi_ci", "gigi_ohis_interpretasi", "gigi_bahan_restorasi", "gigi_bahan_protesa"}
	for _, k := range KeluhanMedisGigi {
		out = append(out, "gigi_mdk_"+k.Kode)
	}
	for _, n := range SemuaGigi() {
		out = append(out, "gigi_"+n)
	}
	return out
}

// KondisiGigi mencari satu singkatan pada daftar.
func (c *Catalog) KondisiGigi(kode string) (KondisiGigi, bool) {
	for _, k := range c.Gigi {
		if k.Kode == kode {
			return k, true
		}
	}
	return KondisiGigi{}, false
}

// UraiGigi memecah isian satu gigi menjadi singkatan. Aturan panduan hlm. 14: beberapa singkatan pada satu gigi dipisah
// tanda "-" (contoh "O cof-rct"); permukaan ditulis huruf besar di depan singkatan ("MO amf"); keterangan tambahan ditulis
// di antara tanda kutip dan tidak diperiksa. Mengembalikan daftar singkatan dan butir yang tidak dikenal.
func (c *Catalog) UraiGigi(isian string) (kode []string, salah []string) {
	isian = hapusKutip(isian)
	for _, bagian := range strings.Split(isian, "-") {
		for _, tok := range strings.Fields(bagian) {
			if strings.Trim(tok, permukaanGigi) == "" {
				continue // hanya huruf permukaan (M, O, D, V, L)
			}
			t := strings.ToLower(tok)
			if _, ok := c.KondisiGigi(t); ok {
				kode = append(kode, t)
				continue
			}
			salah = append(salah, tok)
		}
	}
	return kode, salah
}

// hapusKutip membuang teks di antara tanda kutip lurus atau lengkung.
func hapusKutip(s string) string {
	s = strings.NewReplacer("“", "\"", "”", "\"").Replace(s)
	var b strings.Builder
	dalam := false
	for _, r := range s {
		if r == '"' {
			dalam = !dalam
			continue
		}
		if !dalam {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// DMF adalah angka bantu: D (karies), M (gigi hilang), F (tambalan atau mahkota) pada gigi tetap.
type DMF struct{ D, M, F int }

// HitungDMF menghitung angka bantu dari odontogram gigi tetap. Satu gigi dihitung satu kali: karies (D) lebih dulu,
// lalu hilang (M), lalu tambalan atau mahkota (F). Fissure sealant tidak dihitung F karena bersifat pencegahan. Gigi hilang
// karena sebab selain karies tidak dapat dibedakan oleh aplikasi, jadi angka akhir D, M, dan F tetap diisi dokter gigi.
func (c *Catalog) HitungDMF(f map[string]string) DMF {
	var d DMF
	for _, n := range append(append([]string{}, GigiTetapAtas...), GigiTetapBawah...) {
		kode, _ := c.UraiGigi(f["gigi_"+n])
		var car, mis, tambal bool
		for _, k := range kode {
			switch k {
			case "car":
				car = true
			case "mis":
				mis = true
			case "amf", "cof", "fmc", "poc":
				tambal = true
			}
		}
		switch {
		case car:
			d.D++
		case mis:
			d.M++
		case tambal:
			d.F++
		}
	}
	return d
}

// TotalOHIS menjumlahkan skor debris indeks dan kalkulus indeks menjadi skor total OHIS (Playbook SATUSEHAT Gigi,
// hlm. 14-15). Kosong bila salah satu skor belum diisi atau tidak sah. Interpretasi dipilih dokter gigi.
func TotalOHIS(f map[string]string) string {
	di, ok1 := Persepuluhan(f["gigi_di"])
	ci, ok2 := Persepuluhan(f["gigi_ci"])
	if !ok1 || !ok2 {
		return ""
	}
	return teksPersepuluhan(di + ci)
}

// GigiTerisi menghitung jumlah gigi yang odontogramnya sudah diisi.
func GigiTerisi(f map[string]string) int {
	n := 0
	for _, g := range SemuaGigi() {
		if strings.TrimSpace(f["gigi_"+g]) != "" {
			n++
		}
	}
	return n
}

// PeringatanGigi memeriksa isian rekam medis gigi (lunak): odontogram kosong, singkatan tidak dikenal, karies atau
// tambalan tanpa permukaan, dan data medis penting (alergi obat) yang belum diisi.
func (c *Catalog) PeringatanGigi(e Encounter) []Peringatan {
	var w []Peringatan
	f := e.Fields
	if GigiTerisi(f) == 0 {
		w = append(w, Peringatan{"gigi-kosong", "Odontogram belum diisi. Panduan Rekam Medis Kedokteran Gigi: isi pada kunjungan pertama atau kesempatan pertama.", "gigi"})
	}
	for _, n := range SemuaGigi() {
		isian := strings.TrimSpace(f["gigi_"+n])
		if isian == "" {
			continue
		}
		kode, salah := c.UraiGigi(isian)
		if len(salah) > 0 {
			w = append(w, Peringatan{"gigi-kode-" + n, "Gigi " + n + ": singkatan " + strings.Join(salah, ", ") + " tidak ada pada daftar singkatan odontogram.", "gigi"})
		}
		for _, k := range kode {
			if k == "car" || k == "amf" || k == "cof" {
				if !adaPermukaan(isian) {
					w = append(w, Peringatan{"gigi-permukaan-" + n, "Gigi " + n + ": karies atau tambalan perlu disertai permukaan (M, O, D, V, atau L).", "gigi"})
				}
				break
			}
		}
	}
	for _, x := range []struct{ kode, nama string }{{"gigi_di", "Debris indeks"}, {"gigi_ci", "Kalkulus indeks"}} {
		if v, ok := Persepuluhan(f[x.kode]); f[x.kode] != "" && (!ok || v > 30) {
			w = append(w, Peringatan{"gigi-ohis-" + x.kode, x.nama + " (OHIS) harus angka 0 sampai 3 dengan satu angka di belakang koma.", "gigi"})
		}
	}
	if f["gigi_alergi_obat"] == "" {
		w = append(w, Peringatan{"gigi-alergi", "Alergi obat belum diisi pada data medis yang perlu diperhatikan.", "gigi"})
	}
	return w
}

// adaPermukaan memeriksa adanya huruf permukaan (hanya M, O, D, V, L huruf besar) sebagai kata tersendiri.
func adaPermukaan(isian string) bool {
	for _, tok := range strings.Fields(hapusKutip(strings.ReplaceAll(isian, "-", " "))) {
		if tok != "" && strings.Trim(tok, permukaanGigi) == "" {
			return true
		}
	}
	return false
}

// halamanGigi adalah data bagian rekam medis gigi pada layar pemeriksaan.
type halamanGigi struct {
	Kondisi            []KondisiGigi
	TetapAtas, TetapBw []string
	SusuAtas, SusuBw   []string
	SusuTerbuka        bool // gigi susu dibuka untuk pasien sampai 12 tahun atau bila sudah ada isian
	DMF                DMF
	TotalOHIS          string
	Rhesus, Hamil      []string
	OHIS               []string
	Medis              []struct{ Kode, Nama string }
	Oklusi, TorusP     []string
	TorusM, Palatum    []string
	AdaTidak, TDKat    []string
}

func (c *Catalog) halamanGigi(e Encounter, umurBulan int) *halamanGigi {
	h := &halamanGigi{Kondisi: c.Gigi, TetapAtas: GigiTetapAtas, TetapBw: GigiTetapBawah, SusuAtas: GigiSusuAtas, SusuBw: GigiSusuBawah,
		DMF: c.HitungDMF(e.Fields), Medis: KeluhanMedisGigi, Oklusi: OpsiOklusi, TorusP: OpsiTorusPalat, TorusM: OpsiTorusMandib,
		Palatum: OpsiPalatum, AdaTidak: OpsiAdaTidak, TDKat: OpsiTekananDrh, TotalOHIS: TotalOHIS(e.Fields),
		Rhesus: OpsiRhesus, Hamil: OpsiHamilGigi, OHIS: OpsiOHIS}
	h.SusuTerbuka = umurBulan >= 0 && umurBulan < 13*12
	for _, g := range append(append([]string{}, GigiSusuAtas...), GigiSusuBawah...) {
		if strings.TrimSpace(e.Fields["gigi_"+g]) != "" {
			h.SusuTerbuka = true
		}
	}
	return h
}
