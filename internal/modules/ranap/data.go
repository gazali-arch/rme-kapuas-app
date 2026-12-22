package ranap

import (
	"fmt"
	"io/fs"
	"strings"
)

// TempatTidur adalah satu tempat tidur rawat inap. Daftar awal adalah contoh (data/ranap/tempat-tidur.csv) sampai
// Admin Puskesmas dapat mengelolanya.
type TempatTidur struct {
	Unit, Ruang, Kode, Kelas, Jenis string
}

// Label mengembalikan nama tempat tidur untuk layar.
func (t TempatTidur) Label() string { return t.Ruang + " · " + t.Kode }

// Opsi adalah satu pilihan berkode dari data/ranap/pilihan.csv atau data/igd/triase.csv. SATUSEHAT berisi kode
// terminologi bila sudah diketahui (kosong bila belum).
type Opsi struct{ Kode, Label, Keterangan, SATUSEHAT string }

// Frasa adalah satu isian cepat (data/igd/frasa.csv, CONTOH).
type Frasa struct{ Label, Teks string }

// FieldAsesmen adalah satu isian asesmen awal. Sumber menunjuk data yang sudah ada untuk isian awal otomatis
// ("rj:<kolom pemeriksaan>", "triase:<kolom>", "dx:masuk"; beberapa sumber dipisah "|", yang pertama terisi dipakai).
type FieldAsesmen struct{ Kode, Label, Jenis, Sumber string }

// BagianAsesmen mengelompokkan isian asesmen.
type BagianAsesmen struct {
	Kode, Label string
	Field       []FieldAsesmen
}

// Master memuat data rujukan rawat inap.
type Master struct {
	Skala   *Skala
	TT      []TempatTidur
	Pilihan map[string][]Opsi
	Asesmen []BagianAsesmen
	// Triase adalah pilihan triase UGD per kelompok (kategori warna, transportasi, rujukan, kondisi tiba).
	Triase map[string][]Opsi
	// Frasa adalah isian cepat per kolom formulir UGD.
	Frasa map[string][]Frasa
	// Data PONED (data/poned): catatan persalinan, isian bayi baru lahir, pilihan, layanan nifas, batas rujukan.
	Catatan   []BagianIsian
	BayiIsian []BagianIsian
	PNCIsian  []BagianIsian // hasil pemeriksaan nifas (definisi bersama dengan Kunjungan Sehat)
	Poned     map[string][]Opsi
	Nifas     []Opsi
	Batas     map[string]Batas
	// Kelahiran adalah kode SATUSEHAT Data Kelahiran per variabel (data/poned/kelahiran-satusehat.csv).
	Kelahiran map[string]KodeKelahiran
}

// kelompok pilihan yang wajib ada.
var kelompokWajib = []string{"cara_pulang", "profesi", "instruksi", "mar", "orientasi", "hubungan", "pernyataan", "o2"}

// MuatMaster membaca seluruh data rujukan rawat inap.
func MuatMaster(fsys fs.FS) (*Master, error) {
	sk, err := MuatSkala(fsys)
	if err != nil {
		return nil, err
	}
	m := &Master{Skala: sk, Pilihan: map[string][]Opsi{}, Triase: map[string][]Opsi{}, Frasa: map[string][]Frasa{}}
	rows, err := bacaCSV(fsys, "data/ranap/tempat-tidur.csv", 6)
	if err != nil {
		return nil, err
	}
	ada := map[string]bool{}
	for i, r := range rows {
		k := r[1] + "|" + r[3]
		if r[1] == "" || r[3] == "" || ada[k] {
			return nil, fmt.Errorf("tempat-tidur.csv baris %d: kode kosong atau ganda", i+2)
		}
		ada[k] = true
		m.TT = append(m.TT, TempatTidur{Unit: r[1], Ruang: r[2], Kode: r[3], Kelas: r[4], Jenis: r[5]})
	}
	rows, err = bacaCSV(fsys, "data/ranap/pilihan.csv", 5)
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		if r[1] == "" || r[3] == "" {
			return nil, fmt.Errorf("pilihan.csv baris %d tidak valid", i+2)
		}
		m.Pilihan[r[1]] = append(m.Pilihan[r[1]], Opsi{Kode: r[2], Label: r[3], Keterangan: r[4]})
	}
	for _, k := range kelompokWajib {
		if len(m.Pilihan[k]) == 0 {
			return nil, fmt.Errorf("pilihan.csv: kelompok %s tidak ada", k)
		}
	}
	rows, err = bacaCSV(fsys, "data/ranap/asesmen.csv", 7)
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		if r[3] == "" || (r[5] != "teks" && r[5] != "baris") {
			return nil, fmt.Errorf("asesmen.csv baris %d tidak valid", i+2)
		}
		if len(m.Asesmen) == 0 || m.Asesmen[len(m.Asesmen)-1].Kode != r[1] {
			m.Asesmen = append(m.Asesmen, BagianAsesmen{Kode: r[1], Label: r[2]})
		}
		b := &m.Asesmen[len(m.Asesmen)-1]
		b.Field = append(b.Field, FieldAsesmen{Kode: r[3], Label: r[4], Jenis: r[5], Sumber: r[6]})
	}
	rows, err = bacaCSV(fsys, "data/igd/triase.csv", 6)
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		if r[1] == "" || r[2] == "" || r[3] == "" {
			return nil, fmt.Errorf("triase.csv baris %d tidak valid", i+2)
		}
		m.Triase[r[1]] = append(m.Triase[r[1]], Opsi{Kode: r[2], Label: r[3], Keterangan: r[4], SATUSEHAT: r[5]})
	}
	for _, k := range []string{"kategori", "transportasi", "rujukan", "kondisi_tiba"} {
		if len(m.Triase[k]) == 0 {
			return nil, fmt.Errorf("triase.csv: kelompok %s tidak ada", k)
		}
	}
	for _, nama := range []string{"data/igd/frasa.csv", "data/ranap/frasa.csv"} {
		rows, err = bacaCSV(fsys, nama, 4)
		if err != nil {
			return nil, err
		}
		for i, r := range rows {
			if r[1] == "" || r[3] == "" {
				return nil, fmt.Errorf("%s baris %d tidak valid", nama, i+2)
			}
			m.Frasa[r[1]] = append(m.Frasa[r[1]], Frasa{Label: r[2], Teks: r[3]})
		}
	}
	if err := m.muatPoned(fsys); err != nil {
		return nil, err
	}
	return m, nil
}

// OpsiTriase mencari pilihan triase berkode.
func (m *Master) OpsiTriase(kelompok, kode string) (Opsi, bool) {
	for _, o := range m.Triase[kelompok] {
		if o.Kode == kode {
			return o, true
		}
	}
	return Opsi{}, false
}

// LabelTriase mengembalikan label pilihan triase, atau kode bila tidak dikenal.
func (m *Master) LabelTriase(kelompok, kode string) string {
	if o, ok := m.OpsiTriase(kelompok, kode); ok {
		return o.Label
	}
	return kode
}

// Opsi mencari pilihan berkode dalam satu kelompok.
func (m *Master) Opsi(kelompok, kode string) (Opsi, bool) {
	for _, o := range m.Pilihan[kelompok] {
		if o.Kode == kode {
			return o, true
		}
	}
	return Opsi{}, false
}

// LabelOpsi mengembalikan label pilihan, atau kode bila tidak dikenal.
func (m *Master) LabelOpsi(kelompok, kode string) string {
	if o, ok := m.Opsi(kelompok, kode); ok {
		return o.Label
	}
	return kode
}

// TempatTidurUnit mengembalikan tempat tidur satu unit.
func (m *Master) TempatTidurUnit(unit string) []TempatTidur {
	var out []TempatTidur
	for _, t := range m.TT {
		if t.Unit == unit {
			out = append(out, t)
		}
	}
	return out
}

// CariTT mencari tempat tidur unit menurut kode.
func (m *Master) CariTT(unit, kode string) (TempatTidur, bool) {
	for _, t := range m.TT {
		if t.Unit == unit && t.Kode == kode {
			return t, true
		}
	}
	return TempatTidur{}, false
}

// fieldAsesmen menyatakan apakah kode isian asesmen dikenal.
func (m *Master) fieldAsesmen(kode string) bool {
	for _, b := range m.Asesmen {
		for _, f := range b.Field {
			if f.Kode == kode {
				return true
			}
		}
	}
	return false
}

// KelasTriase mengembalikan kelas CSS untuk pilihan kategori triase.
func (o Opsi) KelasTriase() string { return "triase-" + strings.ToLower(o.Kode) }
