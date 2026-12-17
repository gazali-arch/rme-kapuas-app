// Package posyandu melayani e-Posyandu tahap 1 (PRD 3.3): kader mencatat penimbangan dan pengukuran sasaran
// Posyandu tempatnya bertugas (balita, ibu hamil, remaja, pra-lansia dan lansia). Kader melihat hasil sederhana
// ("Normal" atau "Perlu dirujuk ke nakes") tanpa diagnosis, nama program sensitif, atau riwayat obat (AGENTS 3.2,
// 11.7). Tahap 1 perlu sinyal internet; mode tanpa sinyal (IndexedDB) menyusul.
package posyandu

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// Kode kelompok sasaran (sama dengan CHECK pada tabel posyandu_catatan).
const (
	Balita = "BALITA"
	Bumil  = "BUMIL"
	Remaja = "REMAJA"
	Lansia = "LANSIA"
)

// Kelompok adalah satu kelompok sasaran (data/posyandu/kelompok.csv).
type Kelompok struct {
	Versi, Kode, Nama, Ikon, JK, Keterangan string
	UmurMin, UmurMaks                       int // bulan
}

// Isian adalah satu kolom formulir kelompok (data/posyandu/isian.csv).
type Isian struct {
	Kode, Label, Satuan, Jenis, JK string
	Min, Maks                      int // persepuluhan; 0/0 untuk pilihan
	Wajib                          bool
	Pilihan                        []string
}

// AmbangPos adalah ambang tambahan khusus Posyandu (data/posyandu/ambang.csv), dalam persepuluhan.
type AmbangPos struct {
	Versi, Pemeriksaan, Kelompok string
	UmurMin, UmurMaks, Min, Max  int
	Rujuk                        bool
}

// Pilihan adalah satu kode tindak lanjut atau hasil kunjungan rumah (data/posyandu/kunjungan.csv).
type Pilihan struct {
	Kode, Teks string
	Tutup      bool // hasil kunjungan yang menutup tindak lanjut
}

// KBM adalah kenaikan berat badan minimal (gram) untuk rentang umur bulan, menurut KMS Buku KIA.
type KBM struct {
	UmurMin, UmurMaks, Gram int
}

// Master memuat data berversi e-Posyandu dan katalog klinis bersama.
type Master struct {
	Kelompok []Kelompok
	Isian    map[string][]Isian
	Ambang   []AmbangPos
	KBM      []KBM     // kenaikan berat badan minimal balita (data/posyandu/kbm.csv)
	Tindakan []Pilihan // kode tindakan generik daftar kunjungan rumah (AGENTS 11.7)
	HasilKR  []Pilihan // hasil kunjungan rumah
	Klinis   *rajal.Catalog
}

func bacaCSV(fsys fs.FS, nama string) ([]map[string]string, error) {
	f, err := fsys.Open(nama)
	if err != nil {
		return nil, fmt.Errorf("buka %s: %w", nama, err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", nama, err)
	}
	if len(rows) < 2 {
		return nil, errors.New("berkas kosong: " + nama)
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

// MuatMaster membaca data/posyandu/*.csv. klinis dipakai untuk status gizi, tekanan darah, IMT, dan lingkar perut.
func MuatMaster(fsys fs.FS, klinis *rajal.Catalog) (*Master, error) {
	m := &Master{Isian: map[string][]Isian{}, Klinis: klinis}
	rows, err := bacaCSV(fsys, "data/posyandu/kelompok.csv")
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		a, e1 := strconv.Atoi(r["umur_min_bulan"])
		b, e2 := strconv.Atoi(r["umur_maks_bulan"])
		if e1 != nil || e2 != nil || a < 0 || b < a || r["kode"] == "" || r["nama"] == "" {
			return nil, fmt.Errorf("kelompok.csv baris %d tidak valid", i+2)
		}
		switch r["kode"] {
		case Balita, Bumil, Remaja, Lansia:
		default:
			return nil, fmt.Errorf("kelompok.csv baris %d: kode %q tidak dikenal", i+2, r["kode"])
		}
		m.Kelompok = append(m.Kelompok, Kelompok{Versi: r["versi"], Kode: r["kode"], Nama: r["nama"], Ikon: r["ikon"], JK: r["jk"],
			Keterangan: r["keterangan"], UmurMin: a, UmurMaks: b})
	}
	rows, err = bacaCSV(fsys, "data/posyandu/isian.csv")
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		if _, ok := m.KelompokByKode(r["kelompok"]); !ok || r["kode"] == "" || r["label"] == "" {
			return nil, fmt.Errorf("isian.csv baris %d tidak valid", i+2)
		}
		x := Isian{Kode: r["kode"], Label: r["label"], Satuan: r["satuan"], Jenis: r["jenis"], JK: r["jk"], Wajib: r["wajib"] == "ya"}
		switch x.Jenis {
		case "pilihan":
			x.Pilihan = strings.Split(r["pilihan"], "|")
		case "desimal", "bulat":
			a, ok1 := rajal.Persepuluhan(r["min"])
			b, ok2 := rajal.Persepuluhan(r["maks"])
			if !ok1 || !ok2 || b < a {
				return nil, fmt.Errorf("isian.csv baris %d: rentang tidak valid", i+2)
			}
			x.Min, x.Maks = a, b
		default:
			return nil, fmt.Errorf("isian.csv baris %d: jenis %q tidak dikenal", i+2, x.Jenis)
		}
		m.Isian[r["kelompok"]] = append(m.Isian[r["kelompok"]], x)
	}
	rows, err = bacaCSV(fsys, "data/posyandu/ambang.csv")
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		var n [4]int
		for j, k := range []string{"umur_min_bulan", "umur_maks_bulan", "min", "max"} {
			v, err := strconv.Atoi(r[k])
			if err != nil {
				return nil, fmt.Errorf("ambang.csv baris %d kolom %s: %w", i+2, k, err)
			}
			n[j] = v
		}
		m.Ambang = append(m.Ambang, AmbangPos{Versi: r["versi"], Pemeriksaan: r["pemeriksaan"], Kelompok: r["kelompok"],
			UmurMin: n[0], UmurMaks: n[1], Min: n[2], Max: n[3], Rujuk: r["rujuk"] == "ya"})
	}
	rows, err = bacaCSV(fsys, "data/posyandu/kbm.csv")
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		a, e1 := strconv.Atoi(r["umur_min_bulan"])
		b, e2 := strconv.Atoi(r["umur_maks_bulan"])
		g, e3 := strconv.Atoi(r["kbm_gram"])
		if e1 != nil || e2 != nil || e3 != nil || b < a || g <= 0 || (len(m.KBM) > 0 && a != m.KBM[len(m.KBM)-1].UmurMaks+1) {
			return nil, fmt.Errorf("kbm.csv baris %d tidak valid atau rentang tidak bersambung", i+2)
		}
		m.KBM = append(m.KBM, KBM{UmurMin: a, UmurMaks: b, Gram: g})
	}
	rows, err = bacaCSV(fsys, "data/posyandu/kunjungan.csv")
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		x := Pilihan{Kode: r["kode"], Teks: r["teks"], Tutup: r["tutup"] == "ya"}
		switch {
		case x.Kode == "" || x.Teks == "":
			return nil, fmt.Errorf("kunjungan.csv baris %d tidak lengkap", i+2)
		case r["jenis"] == "tindakan":
			m.Tindakan = append(m.Tindakan, x)
		case r["jenis"] == "hasil":
			m.HasilKR = append(m.HasilKR, x)
		default:
			return nil, fmt.Errorf("kunjungan.csv baris %d: jenis %q tidak dikenal", i+2, r["jenis"])
		}
	}
	for _, k := range []string{TindakRujukKR, TindakAjakKR, TindakPantauKR} {
		if _, ok := cariPilihan(m.Tindakan, k); !ok {
			return nil, fmt.Errorf("kunjungan.csv: tindakan %s belum ada", k)
		}
	}
	return m, nil
}

// KBMUntuk mengembalikan kenaikan berat badan minimal (gram) pada umur bulan; false bila tidak ada (mis. 0 bulan).
func (m *Master) KBMUntuk(bulan int) (int, bool) {
	for _, k := range m.KBM {
		if bulan >= k.UmurMin && bulan <= k.UmurMaks {
			return k.Gram, true
		}
	}
	return 0, false
}

func cariPilihan(ps []Pilihan, kode string) (Pilihan, bool) {
	for _, p := range ps {
		if p.Kode == kode {
			return p, true
		}
	}
	return Pilihan{}, false
}

// TeksTindakan mengembalikan teks kode tindakan kunjungan rumah (untuk template).
func (m *Master) TeksTindakan(kode string) string {
	if p, ok := cariPilihan(m.Tindakan, kode); ok {
		return p.Teks
	}
	return kode
}

// TeksHasilKR mengembalikan teks hasil kunjungan rumah (untuk template).
func (m *Master) TeksHasilKR(kode string) string {
	if p, ok := cariPilihan(m.HasilKR, kode); ok {
		return p.Teks
	}
	return kode
}

// KelompokByKode mengembalikan kelompok sasaran.
func (m *Master) KelompokByKode(kode string) (Kelompok, bool) {
	for _, k := range m.Kelompok {
		if k.Kode == kode {
			return k, true
		}
	}
	return Kelompok{}, false
}

// NamaKelompok mengembalikan nama kelompok (untuk template).
func (m *Master) NamaKelompok(kode string) string {
	if k, ok := m.KelompokByKode(kode); ok {
		return k.Nama
	}
	return kode
}

// Cocok menyatakan sasaran (umur bulan, jenis kelamin) boleh dicatat di kelompok ini. bulan -1: tanggal lahir
// tidak diketahui, tidak cocok untuk kelompok mana pun karena penilaian butuh umur.
func (k Kelompok) Cocok(bulan int, jk string) bool {
	if bulan < k.UmurMin || bulan > k.UmurMaks {
		return false
	}
	return k.JK == "semua" || k.JK == jk
}

// IsianUntuk mengembalikan isian kelompok untuk jenis kelamin sasaran.
func (m *Master) IsianUntuk(kelompok, jk string) []Isian {
	var out []Isian
	for _, x := range m.Isian[kelompok] {
		if x.JK == "semua" || x.JK == jk {
			out = append(out, x)
		}
	}
	return out
}

func (m *Master) ambang(pemeriksaan, kelompok string, bulan, n int) (AmbangPos, bool) {
	for _, a := range m.Ambang {
		if a.Pemeriksaan == pemeriksaan && a.Kelompok == kelompok && bulan >= a.UmurMin && bulan <= a.UmurMaks && n >= a.Min && n <= a.Max {
			return a, true
		}
	}
	return AmbangPos{}, false
}
