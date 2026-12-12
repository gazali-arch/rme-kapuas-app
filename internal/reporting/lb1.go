// Package reporting adalah mesin agregasi pelaporan bersama (AGENTS Bagian 2). Fungsi di sini murni dan deterministik:
// masukan berupa baris kasus tanpa identitas, keluaran berupa angka agregat.
package reporting

import (
	"sort"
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
	Kode      string // ICD-10, mis. "J06.9"
	Lahir     time.Time
	JK        string // "L" atau "P"
	Kunjungan time.Time
	Lama      bool
}

// BarisLB1 adalah satu kategori ICD-10 (3 karakter) pada LB-1.
type BarisLB1 struct {
	Kode, Nama string
	Baru       [10][2]int // [kelompok umur][0=L, 1=P]
	Lama       [2]int
	Total      int
	Rujukan    bool // baris dari daftar acuan (tetap tercetak walau nol)
}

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

// HitungLB1 mengagregasi kasus. acuan adalah daftar kategori yang selalu tercetak walau nol (Zero Reporting);
// nama memberi judul kategori. Kategori di luar acuan yang punya kasus ditambahkan. Urutan menurut kode.
func HitungLB1(kasus []Kasus, acuan []string, nama func(kategori string) string) LB1 {
	var out LB1
	baris := map[string]*BarisLB1{}
	ambil := func(k string) *BarisLB1 {
		if b, ok := baris[k]; ok {
			return b
		}
		b := &BarisLB1{Kode: k, Nama: nama(k)}
		baris[k] = b
		return b
	}
	for _, k := range acuan {
		if !BlokZ(k) {
			ambil(Kategori(k)).Rujukan = true
		}
	}
	for _, x := range kasus {
		if BlokZ(x.Kode) {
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
		if x.Lama {
			b := ambil(Kategori(x.Kode))
			b.Lama[jk]++
			b.Total++
			continue
		}
		u := IndeksUmur(x.Lahir, x.Kunjungan)
		if u < 0 {
			out.TanpaUmur++
			continue
		}
		b := ambil(Kategori(x.Kode))
		b.Baru[u][jk]++
		b.Total++
	}
	for _, b := range baris {
		out.Baris = append(out.Baris, *b)
	}
	sort.Slice(out.Baris, func(i, j int) bool { return out.Baris[i].Kode < out.Baris[j].Kode })
	return out
}

// SepuluhBesar mengembalikan n kategori dengan kasus terbanyak (kasus baru + lama) untuk Formulir 14. Hanya kategori
// yang punya kasus (pengecualian Zero Reporting, AGENTS Bagian 2); blok Z sudah dikecualikan oleh HitungLB1. Seri
// diurutkan menurut kasus baru terbanyak, lalu kode.
func SepuluhBesar(l LB1, n int) []BarisLB1 {
	var out []BarisLB1
	for _, b := range l.Baris {
		if b.Total > 0 {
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
