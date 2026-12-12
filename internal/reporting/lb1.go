// Package reporting adalah mesin agregasi pelaporan bersama (AGENTS Bagian 2). Fungsi di sini murni dan deterministik:
// masukan berupa baris kasus tanpa identitas, keluaran berupa angka agregat.
package reporting

import (
	"encoding/csv"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"
)

// KelompokUmur LB-1 (Formulir 11, Permenkes 31/2019): 10 interval baku.
var KelompokUmur = []string{"0–7 hr", "8–28 hr", "1–11 bl", "1–4 th", "5–9 th", "10–14 th", "15–19 th", "20–44 th", "45–59 th", "≥60 th"}

// IndeksUmur mengembalikan indeks kelompok umur LB-1 untuk tanggal lahir dan tanggal kunjungan (kalender WIB).
// -1 bila tanggal lahir tidak diketahui atau setelah tanggal kunjungan.
func IndeksUmur(lahir, kunjungan time.Time) int {
	if lahir.IsZero() {
		return -1
	}
	l := time.Date(lahir.Year(), lahir.Month(), lahir.Day(), 0, 0, 0, 0, time.UTC)
	k := time.Date(kunjungan.Year(), kunjungan.Month(), kunjungan.Day(), 0, 0, 0, 0, time.UTC)
	if k.Before(l) {
		return -1
	}
	hari := int(k.Sub(l).Hours() / 24)
	tahun := k.Year() - l.Year()
	if k.Month() < l.Month() || (k.Month() == l.Month() && k.Day() < l.Day()) {
		tahun--
	}
	switch {
	case hari <= 7:
		return 0
	case hari <= 28:
		return 1
	case tahun < 1:
		return 2
	case tahun <= 4:
		return 3
	case tahun <= 9:
		return 4
	case tahun <= 14:
		return 5
	case tahun <= 19:
		return 6
	case tahun <= 44:
		return 7
	case tahun <= 59:
		return 8
	}
	return 9
}

// Kasus adalah satu diagnosis pada kunjungan yang sudah selesai, tanpa identitas pasien.
type Kasus struct {
	Pasien    string // ID internal pasien; hanya dipakai menentukan kasus baru/lama, tidak ikut keluaran
	Kode      string // ICD-10, mis. "J06.9"
	Lahir     time.Time
	JK        string // "L" atau "P"
	Kunjungan time.Time
	Lama      bool
}

// BarisLB1 adalah satu baris LB-1 (Formulir 11): kelompok, penyakit, subpenyakit, atau penyakit lain di luar daftar.
type BarisLB1 struct {
	Jenis, No  string // Jenis: "kelompok", "induk" (judul tanpa kode), "penyakit", "sub", "lainnya"
	Kode, Nama string // Kode: kode ICD-10 sebagaimana tercantum (dapat lebih dari satu, dipisah "; ")
	Catatan    string
	Baru       [10][2]int // [kelompok umur][0=L, 1=P]
	Lama       [2]int
	Total      int
	Rujukan    bool // baris dari daftar Formulir 11 (tetap tercetak walau nol)
}

// Berkode menyatakan apakah baris menghitung kasus (bukan judul kelompok atau induk tanpa kode).
func (b BarisLB1) Berkode() bool { return b.Jenis != "kelompok" && b.Jenis != "induk" }

// BaruUmur mengembalikan kasus baru semua jenis kelamin pada satu kelompok umur (kolom Formulir 11).
func (b BarisLB1) BaruUmur(i int) int { return b.Baru[i][0] + b.Baru[i][1] }

// JumlahBaru menjumlahkan kasus baru semua kelompok umur menurut jenis kelamin.
func (b BarisLB1) JumlahBaru() [2]int {
	var t [2]int
	for _, k := range b.Baru {
		t[0] += k[0]
		t[1] += k[1]
	}
	return t
}

// LB1 adalah hasil agregasi.
type LB1 struct {
	Baris []BarisLB1
	// Dilewati menghitung diagnosis yang tidak masuk: blok Z (kontak sehat/administratif), umur atau jenis kelamin
	// tidak diketahui.
	BlokZ, TanpaUmur, TanpaJK int
}

// DefF11 adalah satu baris daftar Formulir 11 dari data/laporan/formulir-11.csv.
type DefF11 struct {
	Versi, Jenis, No, Nama, Catatan string
	Pola                            []string // pola ICD-10: "B37.9" (kode dan turunannya), "A18" (kategori), "F40#" (awalan), "F80-90#" (rentang kategori)
}

// MuatFormulir11 membaca daftar Formulir 11 berversi.
func MuatFormulir11(fsys fs.FS) ([]DefF11, error) {
	f, err := fsys.Open("data/laporan/formulir-11.csv")
	if err != nil {
		return nil, fmt.Errorf("buka formulir-11.csv: %w", err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca formulir-11.csv: %w", err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("formulir-11.csv kosong")
	}
	var out []DefF11
	for i, r := range rows[1:] {
		if len(r) < 6 {
			return nil, fmt.Errorf("formulir-11.csv baris %d: kolom kurang", i+2)
		}
		d := DefF11{Versi: r[0], Jenis: r[1], No: r[2], Nama: r[3], Catatan: r[5]}
		for _, p := range strings.Split(r[4], ";") {
			if p = strings.ToUpper(strings.TrimSpace(p)); p != "" {
				d.Pola = append(d.Pola, p)
			}
		}
		switch {
		case d.Jenis == "kelompok" && len(d.Pola) == 0:
		case d.Jenis == "penyakit" && len(d.Pola) == 0:
			d.Jenis = "induk"
		case (d.Jenis == "penyakit" || d.Jenis == "sub") && len(d.Pola) > 0:
		default:
			return nil, fmt.Errorf("formulir-11.csv baris %d tidak valid", i+2)
		}
		out = append(out, d)
	}
	return out, nil
}

// cocok mengembalikan panjang kecocokan pola dengan kode (0 bila tidak cocok); makin panjang makin spesifik.
func cocok(pola, kode string) int {
	if strings.HasSuffix(pola, "#") {
		p := strings.TrimSuffix(pola, "#")
		if a, b, ok := strings.Cut(p, "-"); ok && len(a) == 3 && len(b) == 2 {
			kat := Kategori(kode)
			akhir := a[:1] + b
			if len(kat) == 3 && kat[0] == a[0] && kat >= a && kat <= akhir {
				return 3
			}
			return 0
		}
		if strings.HasPrefix(kode, p) {
			return len(p)
		}
		return 0
	}
	if kode == pola || strings.HasPrefix(kode, pola) && (len(pola) > 3 || len(kode) > 3 && kode[3] == '.') {
		return len(pola)
	}
	return 0
}

// CariBaris mengembalikan indeks baris Formulir 11 yang paling spesifik untuk kode, atau -1. Bila dua baris sama
// spesifiknya (kode ganda di lampiran), baris pertama yang dipakai.
func CariBaris(form []DefF11, kode string) int {
	kode = strings.ToUpper(strings.TrimSpace(kode))
	best, panjang := -1, 0
	for i, d := range form {
		for _, p := range d.Pola {
			if n := cocok(p, kode); n > panjang {
				best, panjang = i, n
			}
		}
	}
	return best
}

// Kategori mengembalikan kategori 3 karakter ICD-10.
func Kategori(kode string) string {
	kode = strings.ToUpper(strings.TrimSpace(kode))
	if i := strings.IndexByte(kode, '.'); i >= 0 {
		return kode[:i]
	}
	if len(kode) > 3 {
		return kode[:3]
	}
	return kode
}

// BlokZ menyatakan apakah kode termasuk Z00–Z99 (dikecualikan dari LB-1 dan 10 besar penyakit, AGENTS 8B.C.1).
func BlokZ(kode string) bool {
	k := Kategori(kode)
	return len(k) == 3 && k[0] == 'Z' && k[1] >= '0' && k[1] <= '9' && k[2] >= '0' && k[2] <= '9'
}

// TandaiKasusLama menentukan kasus baru dan lama dalam satu bulan laporan: kunjungan pertama pasien dengan suatu
// penyakit pada bulan itu adalah kasus baru; kunjungan berikutnya dengan penyakit yang sama pada bulan yang sama
// adalah kasus lama. "Penyakit yang sama" berarti baris Formulir 11 yang sama, atau kategori ICD-10 yang sama bila
// tidak tercantum. Kasus tanpa ID pasien tetap dihitung baru. Urutan masukan tidak berpengaruh.
func TandaiKasusLama(kasus []Kasus, form []DefF11) {
	idx := make([]int, len(kasus))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return kasus[idx[a]].Kunjungan.Before(kasus[idx[b]].Kunjungan) })
	sudah := map[string]bool{}
	for _, i := range idx {
		x := &kasus[i]
		x.Lama = false
		if x.Pasien == "" {
			continue
		}
		p := "k:" + Kategori(x.Kode)
		if r := CariBaris(form, x.Kode); r >= 0 {
			p = "f:" + strconv.Itoa(r)
		}
		kunci := x.Pasien + "|" + x.Kunjungan.Format("2006-01") + "|" + p
		x.Lama = sudah[kunci]
		sudah[kunci] = true
	}
}

// HitungLB1 mengagregasi kasus menurut daftar Formulir 11 (Permenkes 31/2019). Semua baris daftar tetap tercetak
// walau nol (Zero Reporting). Diagnosis yang tidak tercantum masuk kelompok "LAINNYA" per kategori ICD-10 agar tidak
// hilang. Blok Z dikecualikan (AGENTS 8B.C.1), kecuali kode blok Z yang tercantum sendiri di Formulir 11 (Z21).
func HitungLB1(kasus []Kasus, form []DefF11, nama func(kategori string) string) LB1 {
	var out LB1
	for _, d := range form {
		out.Baris = append(out.Baris, BarisLB1{Jenis: d.Jenis, No: d.No, Nama: d.Nama, Kode: strings.Join(d.Pola, "; "), Catatan: d.Catatan, Rujukan: true})
	}
	lain := map[string]*BarisLB1{}
	for _, x := range kasus {
		i := CariBaris(form, x.Kode)
		if i < 0 && BlokZ(x.Kode) {
			out.BlokZ++
			continue
		}
		jk := -1
		switch x.JK {
		case "L":
			jk = 0
		case "P":
			jk = 1
		}
		if jk < 0 {
			out.TanpaJK++
			continue
		}
		u := -1
		if !x.Lama {
			if u = IndeksUmur(x.Lahir, x.Kunjungan); u < 0 {
				out.TanpaUmur++
				continue
			}
		}
		var b *BarisLB1
		if i >= 0 {
			b = &out.Baris[i]
		} else {
			k := Kategori(x.Kode)
			if b = lain[k]; b == nil {
				b = &BarisLB1{Jenis: "lainnya", Kode: k, Nama: nama(k)}
				lain[k] = b
			}
		}
		if x.Lama {
			b.Lama[jk]++
		} else {
			b.Baru[u][jk]++
		}
		b.Total++
	}
	if len(lain) > 0 {
		out.Baris = append(out.Baris, BarisLB1{Jenis: "kelompok", No: "P", Nama: "LAINNYA (tidak tercantum di Formulir 11)"})
		var ks []string
		for k := range lain {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		for n, k := range ks {
			b := *lain[k]
			b.No = strconv.Itoa(n + 1)
			out.Baris = append(out.Baris, b)
		}
	}
	return out
}

// SepuluhBesar mengembalikan n kategori dengan kasus terbanyak (kasus baru + lama) untuk Formulir 14. Hanya kategori
// yang punya kasus (pengecualian Zero Reporting, AGENTS Bagian 2); blok Z sudah dikecualikan oleh HitungLB1. Seri
// diurutkan menurut kasus baru terbanyak, lalu kode.
func SepuluhBesar(l LB1, n int) []BarisLB1 {
	var out []BarisLB1
	for _, b := range l.Baris {
		if b.Berkode() && b.Total > 0 {
			out = append(out, b)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Total != out[j].Total {
			return out[i].Total > out[j].Total
		}
		bi, bj := out[i].JumlahBaru(), out[j].JumlahBaru()
		if bi[0]+bi[1] != bj[0]+bj[1] {
			return bi[0]+bi[1] > bj[0]+bj[1]
		}
		return out[i].Kode < out[j].Kode
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// TotalKasus menjumlahkan seluruh kasus (baru + lama) pada LB-1.
func TotalKasus(l LB1) int {
	t := 0
	for _, b := range l.Baris {
		t += b.Total
	}
	return t
}

// Persepuluhan menghitung persen dengan satu desimal sebagai bilangan bulat persepuluhan, dibulatkan ke terdekat
// (mis. 1 dari 3 = 333 berarti 33,3%). 0 bila penyebut 0.
func Persepuluhan(bagian, total int) int {
	if total <= 0 {
		return 0
	}
	return (bagian*1000 + total/2) / total
}
