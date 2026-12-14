// Package manajemen memuat P1 Perencanaan Puskesmas (Juknis ILP Klaster 1 Manajemen, KMK HK.01.07/MENKES/2015/2023):
// identifikasi masalah per klaster, penetapan prioritas (USG atau 3H1P), akar penyebab (5 Why), matriks pemecahan
// masalah, dan Rencana Usulan Kegiatan (RUK) 14 kolom. Dokumen disimpan per Puskesmas per tahun rencana sebagai
// revisi berurutan (append-only, AGENTS 11.9); revisi lama tidak ditimpa. Hanya agregat, tanpa identitas pasien
// (AGENTS 8.3).
package manajemen

import (
	"encoding/csv"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Status dokumen perencanaan.
const (
	StatusDraf       = "DRAF"
	StatusDitetapkan = "DITETAPKAN"
)

// Metode penetapan prioritas.
const (
	MetodeUSG  = "USG"
	Metode3H1P = "3H1P"
)

// Kriteria adalah satu kriteria skor prioritas (data/manajemen/prioritas.csv).
type Kriteria struct {
	Metode, Kode, Nama string
	Min, Maks          int
}

// Pilihan adalah satu butir daftar pilihan formulir (data/manajemen/pilihan.csv).
type Pilihan struct{ Kode, Label string }

// Master memuat kriteria prioritas dan daftar pilihan berversi.
type Master struct {
	Versi    string
	Kriteria []Kriteria
	Klaster  []Pilihan
	Upaya    []Pilihan
	Sumber   []Pilihan
	Lokmin   []JenisLokmin
}

// KriteriaMetode mengembalikan kriteria satu metode menurut urutan berkas.
func (m *Master) KriteriaMetode(metode string) []Kriteria {
	var out []Kriteria
	for _, k := range m.Kriteria {
		if k.Metode == metode {
			out = append(out, k)
		}
	}
	return out
}

// LabelKlaster mengembalikan nama klaster.
func (m *Master) LabelKlaster(kode string) string { return label(m.Klaster, kode) }

func label(ps []Pilihan, kode string) string {
	for _, p := range ps {
		if p.Kode == kode {
			return p.Label
		}
	}
	return kode
}

func ada(ps []Pilihan, kode string) bool {
	for _, p := range ps {
		if p.Kode == kode {
			return true
		}
	}
	return false
}

// MuatMaster membaca data/manajemen/prioritas.csv dan pilihan.csv.
func MuatMaster(fsys fs.FS) (*Master, error) {
	m := &Master{}
	rows, err := bacaCSV(fsys, "data/manajemen/prioritas.csv")
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		lo, e1 := strconv.Atoi(r["min"])
		hi, e2 := strconv.Atoi(r["maks"])
		if e1 != nil || e2 != nil || lo < 0 || hi <= lo || (r["metode"] != MetodeUSG && r["metode"] != Metode3H1P) || r["kode"] == "" {
			return nil, fmt.Errorf("prioritas.csv baris %d tidak valid", i+2)
		}
		m.Versi = r["versi"]
		m.Kriteria = append(m.Kriteria, Kriteria{Metode: r["metode"], Kode: r["kode"], Nama: r["nama"], Min: lo, Maks: hi})
	}
	rows, err = bacaCSV(fsys, "data/manajemen/pilihan.csv")
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		p := Pilihan{Kode: r["kode"], Label: r["label"]}
		switch r["daftar"] {
		case "klaster":
			m.Klaster = append(m.Klaster, p)
		case "upaya":
			m.Upaya = append(m.Upaya, p)
		case "sumber":
			m.Sumber = append(m.Sumber, p)
		default:
			return nil, fmt.Errorf("pilihan.csv baris %d: daftar %q tidak dikenal", i+2, r["daftar"])
		}
	}
	if m.Lokmin, err = muatLokmin(fsys); err != nil {
		return nil, err
	}
	if len(m.KriteriaMetode(MetodeUSG)) == 0 || len(m.KriteriaMetode(Metode3H1P)) == 0 || len(m.Klaster) == 0 {
		return nil, errors.New("data manajemen tidak lengkap")
	}
	return m, nil
}

func bacaCSV(fsys fs.FS, name string) ([]map[string]string, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, fmt.Errorf("buka %s: %w", name, err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", name, err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("berkas kosong: %s", name)
	}
	out := make([]map[string]string, 0, len(rows)-1)
	for _, r := range rows[1:] {
		m := map[string]string{}
		for i, h := range rows[0] {
			if i < len(r) {
				m[h] = strings.TrimSpace(r[i])
			}
		}
		out = append(out, m)
	}
	return out, nil
}

// Masalah adalah satu baris identifikasi masalah (Tabel C1.1/C1.7) beserta prioritas, akar penyebab, dan matriks
// pemecahannya. Target dan capaian dalam persepuluhan persen (955 = 95,5%) agar tidak memakai float.
type Masalah struct {
	ID        string         `json:"id"`
	Klaster   string         `json:"klaster"`
	Indikator string         `json:"indikator"`
	Target    int            `json:"target_persepuluhan"`
	Capaian   int            `json:"capaian_persepuluhan"`
	Uraian    string         `json:"uraian"`
	Metode    string         `json:"metode,omitempty"`
	Skor      map[string]int `json:"skor,omitempty"`
	Why       []string       `json:"why,omitempty"`
	Solusi    []Solusi       `json:"solusi,omitempty"`
	Batal     bool           `json:"batal,omitempty"` // salah input: tidak ditampilkan, tetap tersimpan di revisi
}

// Kesenjangan adalah target dikurangi capaian (persepuluhan persen); negatif berarti melampaui target.
func (m Masalah) Kesenjangan() int { return m.Target - m.Capaian }

// Total adalah jumlah nilai kriteria prioritas (contoh Tabel C1.2/C1.3 juknis); 0 bila belum dinilai.
func (m Masalah) Total() int {
	t := 0
	for _, v := range m.Skor {
		t += v
	}
	return t
}

// Dinilai menyatakan masalah sudah diberi skor prioritas.
func (m Masalah) Dinilai() bool { return m.Metode != "" && len(m.Skor) > 0 }

// Solusi adalah satu baris matriks pemecahan masalah (Tabel C1.5 dan contoh matriks klaster).
type Solusi struct {
	Penyebab   string `json:"penyebab"`
	Alternatif string `json:"alternatif"`
	Terpilih   string `json:"terpilih"`
	Inovasi    string `json:"inovasi,omitempty"`
	Kegiatan   string `json:"kegiatan"`
	Output     string `json:"indikator_output"`
	Outcome    string `json:"indikator_outcome"`
}

// Rincian adalah satu butir kebutuhan anggaran RUK (kolom 10): volume dikali harga satuan, dalam rupiah bulat.
type Rincian struct {
	Uraian string `json:"uraian"`
	Volume int    `json:"volume"`
	Satuan string `json:"satuan"`
	Harga  int    `json:"harga_satuan"`
}

// Jumlah adalah volume dikali harga satuan.
func (r Rincian) Jumlah() int { return r.Volume * r.Harga }

// BarisRUK adalah satu kegiatan Rencana Usulan Kegiatan (14 kolom sesuai petunjuk pengisian juknis).
type BarisRUK struct {
	ID         string    `json:"id"`
	Klaster    string    `json:"klaster"`           // kolom 2
	Upaya      string    `json:"upaya"`             // kolom 3
	Kegiatan   string    `json:"kegiatan"`          // kolom 4
	Tujuan     string    `json:"tujuan"`            // kolom 5
	Sasaran    int       `json:"sasaran"`           // kolom 6: jumlah populasi sasaran
	Target     int       `json:"target"`            // kolom 7: bagian dari populasi sasaran
	PJ         string    `json:"penanggung_jawab"`  // kolom 8
	Kebutuhan  string    `json:"kebutuhan_sd"`      // kolom 9: SDM, sarpras, obat dan alkes
	Rincian    []Rincian `json:"rincian,omitempty"` // kolom 10
	Sumber     string    `json:"sumber"`            // kolom 11
	Mitra      string    `json:"mitra"`             // kolom 12: pemangku kepentingan
	Indikator  string    `json:"indikator_kinerja"` // kolom 13
	IndKlaster string    `json:"indikator_klaster"` // kolom 14
	MasalahID  string    `json:"masalah_id,omitempty"`
	Batal      bool      `json:"batal,omitempty"`
}

// Anggaran adalah jumlah seluruh rincian kebutuhan anggaran.
func (b BarisRUK) Anggaran() int {
	t := 0
	for _, r := range b.Rincian {
		t += r.Jumlah()
	}
	return t
}

// Rencana adalah dokumen perencanaan tahunan satu Puskesmas untuk satu tahun rencana (satu revisi).
type Rencana struct {
	Unit       string     `json:"facility_id"`
	Tahun      int        `json:"tahun"`
	Versi      int        `json:"versi"`
	Status     string     `json:"status"`
	MasterVer  string     `json:"versi_master"`
	Masalah    []Masalah  `json:"masalah,omitempty"`
	RUK        []BarisRUK `json:"ruk,omitempty"`
	Oleh       string     `json:"oleh"`
	Waktu      time.Time  `json:"waktu"`
	Ditetapkan *Penetapan `json:"ditetapkan,omitempty"`
}

// Penetapan adalah tanda tangan Kepala Puskesmas (PIN) saat dokumen ditetapkan.
type Penetapan struct {
	UserID string    `json:"user_id"`
	Nama   string    `json:"nama"`
	Waktu  time.Time `json:"waktu"`
}

// Terkunci menyatakan dokumen sudah ditetapkan.
func (r Rencana) Terkunci() bool { return r.Status == StatusDitetapkan }

// TotalAnggaran adalah jumlah anggaran seluruh RUK.
func (r Rencana) TotalAnggaran() int {
	t := 0
	for _, b := range r.RUK {
		if !b.Batal {
			t += b.Anggaran()
		}
	}
	return t
}

// MasalahAktif mengembalikan masalah yang tidak dibatalkan.
func (r Rencana) MasalahAktif() []Masalah {
	var out []Masalah
	for _, m := range r.Masalah {
		if !m.Batal {
			out = append(out, m)
		}
	}
	return out
}

// RUKAktif mengembalikan baris RUK yang tidak dibatalkan.
func (r Rencana) RUKAktif() []BarisRUK {
	var out []BarisRUK
	for _, b := range r.RUK {
		if !b.Batal {
			out = append(out, b)
		}
	}
	return out
}

// Prioritas mengembalikan masalah yang sudah dinilai dalam satu klaster, total tertinggi lebih dulu; seri diurutkan
// menurut urutan masukan.
func (r Rencana) Prioritas(klaster string) []Masalah {
	var out []Masalah
	for _, m := range r.Masalah {
		if m.Klaster == klaster && m.Dinilai() && !m.Batal {
			out = append(out, m)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Total() > out[j].Total() })
	return out
}

// MasalahByID mengembalikan indeks masalah atau -1.
func (r Rencana) MasalahByID(id string) int {
	for i, m := range r.Masalah {
		if m.ID == id {
			return i
		}
	}
	return -1
}

// RUKByID mengembalikan indeks baris RUK atau -1.
func (r Rencana) RUKByID(id string) int {
	for i, b := range r.RUK {
		if b.ID == id {
			return i
		}
	}
	return -1
}

// salin membuat salinan dalam agar revisi baru tidak mengubah revisi lama.
func salin(r Rencana) Rencana {
	cp := r
	cp.Masalah = make([]Masalah, len(r.Masalah))
	for i, m := range r.Masalah {
		x := m
		if m.Skor != nil {
			x.Skor = map[string]int{}
			for k, v := range m.Skor {
				x.Skor[k] = v
			}
		}
		x.Why = append([]string(nil), m.Why...)
		x.Solusi = append([]Solusi(nil), m.Solusi...)
		cp.Masalah[i] = x
	}
	cp.RUK = make([]BarisRUK, len(r.RUK))
	for i, b := range r.RUK {
		x := b
		x.Rincian = append([]Rincian(nil), b.Rincian...)
		cp.RUK[i] = x
	}
	if r.Ditetapkan != nil {
		d := *r.Ditetapkan
		cp.Ditetapkan = &d
	}
	return cp
}

// ParsePersen membaca persen dengan paling banyak satu angka desimal ("95", "95,5", "95.5") menjadi persepuluhan.
func ParsePersen(s string) (int, error) {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%"))
	s = strings.ReplaceAll(s, ",", ".")
	if s == "" {
		return 0, errors.New("kosong")
	}
	bulat, pecahan, ada := strings.Cut(s, ".")
	if ada && len(pecahan) > 1 {
		return 0, errors.New("paling banyak satu angka desimal")
	}
	b, err := strconv.Atoi(bulat)
	if err != nil || b < 0 {
		return 0, errors.New("bukan angka")
	}
	p := 0
	if ada && pecahan != "" {
		if p, err = strconv.Atoi(pecahan); err != nil {
			return 0, errors.New("bukan angka")
		}
	}
	v := b*10 + p
	if v > 1000 {
		return 0, errors.New("lebih dari 100%")
	}
	return v, nil
}

// TeksPersen menampilkan persepuluhan persen sebagai teks berkoma ("95,5%").
func TeksPersen(v int) string {
	tanda := ""
	if v < 0 {
		tanda, v = "-", -v
	}
	if v%10 == 0 {
		return fmt.Sprintf("%s%d%%", tanda, v/10)
	}
	return fmt.Sprintf("%s%d,%d%%", tanda, v/10, v%10)
}

// Funcs mengembalikan fungsi template khusus manajemen.
func Funcs() template.FuncMap {
	return template.FuncMap{
		"persenP1": TeksPersen,
		"list":     func(xs ...string) []string { return xs },
	}
}
