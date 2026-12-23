// Package antropometri menilai status gizi anak terhadap tabel Standar Antropometri Anak (Permenkes 2/2020). Tabel
// dibaca dari data/klinis; paket ini tidak menyimpan angka standar sendiri. Semua perbandingan memakai persepuluhan
// satuan (bilangan bulat), bukan float (AGENTS 12.3).
package antropometri

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
)

// Indeks antropometri pada tabel.
const (
	BBU  = "BB/U"
	PBU  = "PB/U"
	TBU  = "TB/U"
	BBPB = "BB/PB"
	BBTB = "BB/TB"
	IMTU = "IMT/U"
)

// Zona adalah letak nilai terhadap garis SD, sesuai rentang kategori Permenkes 2/2020 lampiran bagian B.
type Zona int

// Zona dari terendah ke tertinggi. Batas bawah memakai "<" dan batas atas memakai ">", sesuai bunyi kategori
// ("-3 SD sd <-2 SD", "-2 SD sd +1 SD", "> +1 SD sd +2 SD").
const (
	BawahMin3  Zona = -3 // < -3 SD
	Min3Min2   Zona = -2 // -3 SD s.d. < -2 SD
	Min2Plus1  Zona = 0  // -2 SD s.d. +1 SD
	Plus1Plus2 Zona = 1  // > +1 SD s.d. +2 SD
	Plus2Plus3 Zona = 2  // > +2 SD s.d. +3 SD
	AtasPlus3  Zona = 3  // > +3 SD
)

const jumlahKolom = 7

// SemuaZona adalah seluruh zona, untuk memeriksa kelengkapan tabel kategori.
var SemuaZona = []Zona{BawahMin3, Min3Min2, Min2Plus1, Plus1Plus2, Plus2Plus3, AtasPlus3}

type baris struct {
	kunci int
	sd    [jumlahKolom]int // -3, -2, -1, median, +1, +2, +3 SD dalam persepuluhan
}

// Standar memuat seluruh tabel standar antropometri.
type Standar struct {
	tabel map[string][]baris // kunci: indeks + "|" + jk
	jenis map[string]string  // jenis kunci per indeks: umur_bulan, panjang_cm, tinggi_cm
}

// ErrDiLuarTabel dikembalikan bila umur atau panjang/tinggi badan di luar rentang tabel.
var ErrDiLuarTabel = errors.New("di luar rentang tabel standar")

// MaksBulatPersepuluhan adalah bagian bulat terbesar yang diterima Persepuluhan. Batas ini menjamin hasil
// (paling banyak 10_000_009) dan perkalian lanjutan di pemanggil (mis. IMT: bb*1_000_000) tidak meluap int64.
const MaksBulatPersepuluhan = 1_000_000

// Persepuluhan membaca angka tak bertanda dengan paling banyak satu angka di belakang koma/titik menjadi
// persepuluhan bulat ("18,5" -> 185). Hanya digit 0-9: tanda '+'/'-', spasi di dalam, huruf, dan bagian pecah
// lebih dari satu digit ditolak. Bagian bulat di atas MaksBulatPersepuluhan ditolak (tanpa luapan). Spasi di
// tepi dibuang. Tanpa float.
func Persepuluhan(s string) (int, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	bulat, pecah, ada := strings.Cut(s, ".")
	if bulat == "" || len(pecah) > 1 || (ada && pecah == "") {
		return 0, false
	}
	b := 0
	for i := 0; i < len(bulat); i++ {
		c := bulat[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		b = b*10 + int(c-'0')
		if b > MaksBulatPersepuluhan {
			return 0, false
		}
	}
	p := 0
	if pecah != "" {
		if pecah[0] < '0' || pecah[0] > '9' {
			return 0, false
		}
		p = int(pecah[0] - '0')
	}
	return b*10 + p, true
}

// Muat membaca data/klinis/antropometri-anak-2020.csv dan memeriksa kelengkapannya.
func Muat(fsys fs.FS) (*Standar, error) {
	const nama = "data/klinis/antropometri-anak-2020.csv"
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
		return nil, fmt.Errorf("%s kosong", nama)
	}
	kol := map[string]int{}
	for i, h := range rows[0] {
		kol[h] = i
	}
	sdKol := []string{"min3sd", "min2sd", "min1sd", "median", "plus1sd", "plus2sd", "plus3sd"}
	for _, h := range append([]string{"tabel", "indeks", "jk", "jenis_kunci", "kunci"}, sdKol...) {
		if _, ok := kol[h]; !ok {
			return nil, fmt.Errorf("%s: kolom %s tidak ada", nama, h)
		}
	}
	s := &Standar{tabel: map[string][]baris{}, jenis: map[string]string{}}
	// Per indeks+jk, baris tabel bernomor lebih besar menimpa kunci yang sama (umur 24 bulan ada di tabel IMT/U
	// 0–24 dan 24–60 bulan; mulai 24 bulan dipakai tabel berbasis tinggi badan).
	type sumber struct {
		tabel int
		b     baris
	}
	tmp := map[string]map[int]sumber{}
	for i, r := range rows[1:] {
		if len(r) != len(rows[0]) {
			return nil, fmt.Errorf("%s baris %d: jumlah kolom salah", nama, i+2)
		}
		tbl, err := strconv.Atoi(r[kol["tabel"]])
		if err != nil {
			return nil, fmt.Errorf("%s baris %d: nomor tabel tidak valid", nama, i+2)
		}
		ind, jk, jenis := r[kol["indeks"]], r[kol["jk"]], r[kol["jenis_kunci"]]
		if jk != "L" && jk != "P" {
			return nil, fmt.Errorf("%s baris %d: jk %q tidak valid", nama, i+2, jk)
		}
		var b baris
		switch jenis {
		case "umur_bulan":
			b.kunci, err = strconv.Atoi(r[kol["kunci"]])
		case "panjang_cm", "tinggi_cm":
			var ok bool
			if b.kunci, ok = Persepuluhan(r[kol["kunci"]]); !ok {
				err = errors.New("kunci")
			}
		default:
			err = fmt.Errorf("jenis kunci %q", jenis)
		}
		if err != nil {
			return nil, fmt.Errorf("%s baris %d: kunci tidak valid: %w", nama, i+2, err)
		}
		if j, ada := s.jenis[ind]; ada && j != jenis {
			return nil, fmt.Errorf("%s baris %d: jenis kunci %s tidak konsisten", nama, i+2, ind)
		}
		s.jenis[ind] = jenis
		for k, h := range sdKol {
			v, ok := Persepuluhan(r[kol[h]])
			if !ok || (k > 0 && v < b.sd[k-1]) {
				return nil, fmt.Errorf("%s baris %d: nilai %s tidak valid", nama, i+2, h)
			}
			b.sd[k] = v
		}
		key := ind + "|" + jk
		if tmp[key] == nil {
			tmp[key] = map[int]sumber{}
		}
		if lama, ada := tmp[key][b.kunci]; !ada || tbl > lama.tabel {
			tmp[key][b.kunci] = sumber{tbl, b}
		}
	}
	for key, m := range tmp {
		v := make([]baris, 0, len(m))
		for _, x := range m {
			v = append(v, x.b)
		}
		sort.Slice(v, func(i, j int) bool { return v[i].kunci < v[j].kunci })
		langkah := 1
		if ind, _, _ := strings.Cut(key, "|"); s.jenis[ind] != "umur_bulan" {
			langkah = 5 // 0,5 cm
		}
		for i := 1; i < len(v); i++ {
			if v[i].kunci != v[i-1].kunci+langkah {
				return nil, fmt.Errorf("%s: tabel %s tidak bersambung setelah kunci %d", nama, key, v[i-1].kunci)
			}
		}
		s.tabel[key] = v
	}
	for _, ind := range []string{BBU, PBU, TBU, BBPB, BBTB, IMTU} {
		for _, jk := range []string{"L", "P"} {
			if len(s.tabel[ind+"|"+jk]) == 0 {
				return nil, fmt.Errorf("%s: tabel %s %s tidak ada", nama, ind, jk)
			}
		}
	}
	return s, nil
}

// Rentang mengembalikan kunci terendah dan tertinggi tabel (umur dalam bulan, atau panjang/tinggi dalam persepuluhan cm).
func (s *Standar) Rentang(indeks, jk string) (lo, hi int, ok bool) {
	v := s.tabel[indeks+"|"+jk]
	if len(v) == 0 {
		return 0, 0, false
	}
	return v[0].kunci, v[len(v)-1].kunci, true
}

// BulatkanSetengah membulatkan panjang/tinggi (persepuluhan cm) ke 0,5 cm terdekat, sesuai langkah tabel BB/PB dan BB/TB.
func BulatkanSetengah(n int) int { return (n + 2) / 5 * 5 }

// ZonaNilai menilai nilai (persepuluhan) terhadap baris tabel pada kunci tertentu. Untuk indeks BB/PB dan BB/TB kunci
// adalah panjang/tinggi badan dalam persepuluhan cm dan dibulatkan ke 0,5 cm terdekat.
func (s *Standar) ZonaNilai(indeks, jk string, kunci, nilai int) (Zona, error) {
	v := s.tabel[indeks+"|"+jk]
	if len(v) == 0 {
		return 0, fmt.Errorf("tabel %s %s tidak dikenal", indeks, jk)
	}
	if s.jenis[indeks] != "umur_bulan" {
		kunci = BulatkanSetengah(kunci)
	}
	i := sort.Search(len(v), func(i int) bool { return v[i].kunci >= kunci })
	if i == len(v) || v[i].kunci != kunci {
		return 0, ErrDiLuarTabel
	}
	sd := v[i].sd
	switch {
	case nilai < sd[0]:
		return BawahMin3, nil
	case nilai < sd[1]:
		return Min3Min2, nil
	case nilai <= sd[4]:
		return Min2Plus1, nil
	case nilai <= sd[5]:
		return Plus1Plus2, nil
	case nilai <= sd[6]:
		return Plus2Plus3, nil
	default:
		return AtasPlus3, nil
	}
}
