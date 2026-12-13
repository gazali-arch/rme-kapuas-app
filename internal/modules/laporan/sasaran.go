package laporan

import (
	"encoding/csv"
	"fmt"
	"io/fs"
	"strconv"
)

// Sasaran adalah tabel sasaran program per desa/kelurahan per tahun dari data berversi
// (data/wilayah/sasaran-desa.csv dan sasaran-kelompok.csv; KMK HK.01.07/MENKES/920/2025, proyeksi Pusdatin 2027–2030).
// Aplikasi tidak menghitung sasaran sendiri: angka dibaca apa adanya dari tabel Dinkes.
type Sasaran struct {
	nilai    map[sasaranKunci][3]int // L, P, Jml
	kelompok map[string]KelompokSasaran
	penduduk map[sasaranKunci][2]int // L, P; kunci memakai kelompok kosong
}

type sasaranKunci struct {
	tahun          int
	desa, kelompok string
}

// KelompokSasaran adalah satu kelompok sasaran (mis. bayi 0 tahun).
type KelompokSasaran struct {
	Kode, Nama string
	LP         bool // true: tersedia L, P, dan Jml; false: hanya Jml
}

// MuatSasaran membaca tabel sasaran berversi. Berkas boleh tidak ada (mengembalikan tabel kosong).
func MuatSasaran(fsys fs.FS) (*Sasaran, error) {
	s := &Sasaran{nilai: map[sasaranKunci][3]int{}, kelompok: map[string]KelompokSasaran{}, penduduk: map[sasaranKunci][2]int{}}
	if err := s.muatPenduduk(fsys); err != nil {
		return nil, err
	}
	rows, err := bacaCSVSasaran(fsys, "data/wilayah/sasaran-kelompok.csv")
	if err != nil || rows == nil {
		return s, err
	}
	for i, r := range rows[1:] {
		if len(r) < 3 || r[0] == "" || (r[2] != "lpj" && r[2] != "jml") {
			return nil, fmt.Errorf("sasaran-kelompok.csv baris %d tidak valid", i+2)
		}
		if _, ada := s.kelompok[r[0]]; ada {
			return nil, fmt.Errorf("sasaran-kelompok.csv baris %d: kelompok %s ganda", i+2, r[0])
		}
		s.kelompok[r[0]] = KelompokSasaran{Kode: r[0], Nama: r[1], LP: r[2] == "lpj"}
	}
	rows, err = bacaCSVSasaran(fsys, "data/wilayah/sasaran-desa.csv")
	if err != nil || rows == nil {
		return s, err
	}
	for i, r := range rows[1:] {
		if len(r) < 6 {
			return nil, fmt.Errorf("sasaran-desa.csv baris %d: kolom kurang", i+2)
		}
		kel, ok := s.kelompok[r[2]]
		th, e1 := strconv.Atoi(r[1])
		jml, e3 := strconv.Atoi(r[5])
		l, p := 0, 0
		var e2, e4 error
		if kel.LP {
			l, e2 = strconv.Atoi(r[3])
			p, e4 = strconv.Atoi(r[4])
		}
		if !ok || r[0] == "" || e1 != nil || e2 != nil || e3 != nil || e4 != nil || l < 0 || p < 0 || jml < 0 || (kel.LP && l+p != jml) {
			return nil, fmt.Errorf("sasaran-desa.csv baris %d tidak valid", i+2)
		}
		k := sasaranKunci{th, r[0], r[2]}
		if _, ada := s.nilai[k]; ada {
			return nil, fmt.Errorf("sasaran-desa.csv baris %d: data ganda %s %d %s", i+2, r[0], th, r[2])
		}
		s.nilai[k] = [3]int{l, p, jml}
	}
	return s, nil
}

func bacaCSVSasaran(fsys fs.FS, nama string) ([][]string, error) {
	f, err := fsys.Open(nama)
	if err != nil {
		return nil, nil // berkas boleh tidak ada
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", nama, err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%s kosong", nama)
	}
	return rows, nil
}

// Kelompok mengembalikan keterangan kelompok sasaran.
func (s *Sasaran) Kelompok(kode string) (KelompokSasaran, bool) {
	if s == nil {
		return KelompokSasaran{}, false
	}
	k, ok := s.kelompok[kode]
	return k, ok
}

// Nilai mengembalikan sasaran L, P, dan Jml satu kelompok di satu desa pada tahun tertentu. ok=false bila tabel
// belum memuat desa, tahun, atau kelompok itu. Untuk kelompok tanpa L/P, L dan P bernilai 0.
func (s *Sasaran) Nilai(tahun int, kodeDesa, kelompok string) (l, p, jml int, ok bool) {
	if s == nil {
		return 0, 0, 0, false
	}
	v, ok := s.nilai[sasaranKunci{tahun, kodeDesa, kelompok}]
	return v[0], v[1], v[2], ok
}

// Jumlah menjumlahkan sasaran satu kelompok untuk beberapa desa. ok=false bila ada desa yang belum punya data.
func (s *Sasaran) Jumlah(tahun int, kodeDesa []string, kelompok string) (l, p, jml int, ok bool) {
	if len(kodeDesa) == 0 {
		return 0, 0, 0, false
	}
	for _, d := range kodeDesa {
		a, b, c, ada := s.Nilai(tahun, d, kelompok)
		if !ada {
			return 0, 0, 0, false
		}
		l, p, jml = l+a, p+b, jml+c
	}
	return l, p, jml, true
}

// muatPenduduk membaca data/wilayah/penduduk-desa.csv (penduduk laki-laki dan perempuan per desa per tahun).
func (s *Sasaran) muatPenduduk(fsys fs.FS) error {
	rows, err := bacaCSVSasaran(fsys, "data/wilayah/penduduk-desa.csv")
	if err != nil || rows == nil {
		return err
	}
	for i, r := range rows[1:] {
		if len(r) < 4 {
			return fmt.Errorf("penduduk-desa.csv baris %d: kolom kurang", i+2)
		}
		th, e1 := strconv.Atoi(r[1])
		l, e2 := strconv.Atoi(r[2])
		p, e3 := strconv.Atoi(r[3])
		if r[0] == "" || e1 != nil || e2 != nil || e3 != nil || l < 0 || p < 0 {
			return fmt.Errorf("penduduk-desa.csv baris %d tidak valid", i+2)
		}
		s.penduduk[sasaranKunci{tahun: th, desa: r[0]}] = [2]int{l, p}
	}
	return nil
}

// JumlahPenduduk menjumlahkan penduduk (laki-laki dan perempuan) beberapa desa pada tahun tertentu. ok=false bila ada
// desa yang belum punya data tahun itu.
func (s *Sasaran) JumlahPenduduk(tahun int, kodeDesa []string) (jiwa int, ok bool) {
	if s == nil || len(kodeDesa) == 0 {
		return 0, false
	}
	for _, d := range kodeDesa {
		v, ada := s.penduduk[sasaranKunci{tahun: tahun, desa: d}]
		if !ada {
			return 0, false
		}
		jiwa += v[0] + v[1]
	}
	return jiwa, true
}
