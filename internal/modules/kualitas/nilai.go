// Package kualitas menilai kualitas data individu Puskesmas menurut Petunjuk Teknis Peningkatan Kualitas Data Bidang
// Kesehatan (Pusdatin): keunikan, kelengkapan, akurasi, dan validitas, dengan kategori dari Tabel 2.1 (data
// individu). Yang dinilai adalah identitas individu yang mendapat layanan pada periode (kunjungan Puskesmas dan
// jejaringnya, serta catatan e-Posyandu). Perhitungan memakai bilangan bulat (permil), bukan float.
package kualitas

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Ambang kategori dalam permil (900 = 90%).
type Ambang struct {
	Versi, Sumber      string
	BaikMin, SedangMin int
}

// MuatAmbang membaca data/laporan/kualitas-data.csv (baris jenis "individu").
func MuatAmbang(fsys fs.FS) (Ambang, error) {
	f, err := fsys.Open("data/laporan/kualitas-data.csv")
	if err != nil {
		return Ambang{}, fmt.Errorf("buka kualitas-data.csv: %w", err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return Ambang{}, fmt.Errorf("baca kualitas-data.csv: %w", err)
	}
	for _, r := range rows[1:] {
		if len(r) < 5 || r[1] != "individu" {
			continue
		}
		b, e1 := strconv.Atoi(r[2])
		s, e2 := strconv.Atoi(r[3])
		if e1 != nil || e2 != nil || s > b || b > 1000 || s < 0 {
			return Ambang{}, errors.New("kualitas-data.csv: ambang individu tidak valid")
		}
		return Ambang{Versi: r[0], BaikMin: b, SedangMin: s, Sumber: r[4]}, nil
	}
	return Ambang{}, errors.New("kualitas-data.csv: ambang individu tidak ada")
}

// Kategori mengembalikan "Baik", "Sedang", atau "Kurang" untuk nilai permil.
func (a Ambang) Kategori(permil int) string {
	switch {
	case permil >= a.BaikMin:
		return "Baik"
	case permil >= a.SedangMin:
		return "Sedang"
	}
	return "Kurang"
}

// Individu adalah satu individu yang mendapat layanan pada periode beserta tanggal layanannya.
type Individu struct {
	P          loket.Pasien
	Layanan    []time.Time // tanggal kunjungan atau catatan pada periode
	UkurBalita []time.Time // tanggal penimbangan/pengukuran kelompok balita (e-Posyandu)
}

// Dimensi kualitas data individu.
const (
	Keunikan    = "keunikan"
	Kelengkapan = "kelengkapan"
	Akurasi     = "akurasi"
	Validitas   = "validitas"
)

// Skor adalah nilai satu dimensi.
type Skor struct {
	Dimensi, Nama, Uraian, Kategori string
	Permil                          int // 0–1000
	Dinilai                         int // jumlah individu (atau catatan) yang dinilai
}

// Persen menulis permil sebagai persen dengan satu angka desimal ("94,2%").
func (s Skor) Persen() string {
	return strconv.Itoa(s.Permil/10) + "," + strconv.Itoa(s.Permil%10) + "%"
}

// Masalah adalah satu temuan per individu untuk diperbaiki di Loket (tanpa nama atau NIK).
type Masalah struct {
	PasienID, NoRM, Dimensi, Uraian string
	// Lain adalah jumlah catatan lain yang memakai NIK/No. BPJS yang sama (hanya untuk temuan keunikan).
	Lain int
}

// UraianTanpaRM mengembalikan uraian tanpa No. RM catatan lain: relasi antar-catatan hanya berupa jumlah.
func (m Masalah) UraianTanpaRM() string {
	if m.Lain > 0 {
		return "NIK atau No. BPJS sama dengan " + strconv.Itoa(m.Lain) + " catatan lain; periksa dan gabungkan bila orang yang sama"
	}
	return m.Uraian
}

// JenisTemuan mengembalikan uraian umum (tanpa No. RM maupun jumlah) untuk agregasi per jenis temuan.
func (m Masalah) JenisTemuan() string {
	if m.Lain > 0 {
		return "NIK atau No. BPJS dipakai lebih dari satu catatan"
	}
	return m.Uraian
}

// Hasil adalah penilaian satu periode.
type Hasil struct {
	Individu int
	Skor     []Skor
	Masalah  []Masalah
}

var (
	reNIK   = regexp.MustCompile(`^\d{16}$`)
	reBPJS  = regexp.MustCompile(`^\d{13}$`)
	reTelp  = regexp.MustCompile(`^\+?\d{9,15}$`)
	umurMax = 130
)

func rataRata(jumlah, n int) int {
	if n == 0 {
		return 1000
	}
	return (jumlah + n/2) / n
}

func permil(a, b int) int {
	if b == 0 {
		return 1000
	}
	return (a*1000 + b/2) / b
}

func hari(t time.Time) time.Time {
	t = t.In(loket.WIB)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loket.WIB)
}

// umurBulan dengan tanggal lahir yang disimpan sebagai tanggal kalender.
func umurBulan(lahir, t time.Time) int {
	t = t.In(loket.WIB)
	m := (t.Year()-lahir.Year())*12 + int(t.Month()) - int(lahir.Month())
	if t.Day() < lahir.Day() {
		m--
	}
	return m
}

// Nilai menghitung keempat dimensi. now dipakai untuk memeriksa tanggal lahir di masa depan.
func Nilai(xs []Individu, a Ambang, now time.Time) Hasil {
	h := Hasil{Individu: len(xs)}
	tambah := func(p loket.Pasien, dimensi, uraian string) {
		h.Masalah = append(h.Masalah, Masalah{PasienID: p.ID, NoRM: p.NoRM, Dimensi: dimensi, Uraian: uraian})
	}
	tambahGanda := func(p loket.Pasien, uraian string, lain int) {
		h.Masalah = append(h.Masalah, Masalah{PasienID: p.ID, NoRM: p.NoRM, Dimensi: Keunikan, Uraian: uraian, Lain: lain})
	}

	// Keunikan: variabel unik (NIK, No. BPJS) tidak dimiliki lebih dari satu catatan individu.
	nik, bpjs := map[string][]int{}, map[string][]int{}
	for i, x := range xs {
		if x.P.NIK != "" {
			nik[x.P.NIK] = append(nik[x.P.NIK], i)
		}
		if x.P.NoBPJS != "" {
			bpjs[x.P.NoBPJS] = append(bpjs[x.P.NoBPJS], i)
		}
	}
	ganda := map[int]bool{}
	for _, grup := range []map[string][]int{nik, bpjs} {
		for _, is := range grup {
			if len(is) < 2 {
				continue
			}
			for _, i := range is {
				if !ganda[i] {
					ganda[i] = true
					lain := make([]string, 0, len(is)-1)
					for _, j := range is {
						if j != i {
							lain = append(lain, xs[j].P.NoRM)
						}
					}
					tambahGanda(xs[i].P, "NIK atau No. BPJS sama dengan "+strings.Join(lain, ", ")+"; periksa dan gabungkan bila orang yang sama", len(lain))
				}
			}
		}
	}

	var sumLengkap, sumAkurat, sumValid, nValid int
	for _, x := range xs {
		p := x.P
		// Kelengkapan: variabel identitas wajib. Tanpa NIK, data ibu kandung/wali menggantikan (ASIK 3.5.0).
		wajib := []struct {
			terisi bool
			nama   string
		}{
			{strings.TrimSpace(p.Nama) != "", "nama"},
			{p.NIK != "" || p.NamaIbu != "" || p.NamaWali != "", "NIK (atau data ibu/wali bila belum punya NIK)"},
			{!p.TglLahir.IsZero(), "tanggal lahir"},
			{p.JK == "L" || p.JK == "P", "jenis kelamin"},
			{strings.TrimSpace(p.Alamat) != "", "alamat"},
			{strings.TrimSpace(p.Desa) != "", "desa/kelurahan"},
		}
		terisi := 0
		var kosong []string
		for _, w := range wajib {
			if w.terisi {
				terisi++
			} else {
				kosong = append(kosong, w.nama)
			}
		}
		sumLengkap += permil(terisi, len(wajib))
		if len(kosong) > 0 {
			tambah(p, Kelengkapan, "Belum diisi: "+strings.Join(kosong, ", "))
		}

		// Akurasi: variabel yang terisi sesuai formatnya.
		isi, benar := 0, 0
		var tidakSesuai []string
		cek := func(ada, ok bool, nama string) {
			if !ada {
				return
			}
			isi++
			if ok {
				benar++
			} else {
				tidakSesuai = append(tidakSesuai, nama)
			}
		}
		cek(p.NIK != "", reNIK.MatchString(p.NIK), "NIK bukan 16 angka")
		cek(p.NIKIbu != "", reNIK.MatchString(p.NIKIbu), "NIK ibu bukan 16 angka")
		cek(p.NoBPJS != "", reBPJS.MatchString(p.NoBPJS), "No. BPJS bukan 13 angka")
		cek(p.Telepon != "", reTelp.MatchString(strings.ReplaceAll(p.Telepon, "-", "")), "nomor telepon tidak sesuai format")
		cek(p.JK != "", p.JK == "L" || p.JK == "P", "jenis kelamin bukan L/P")
		cek(!p.TglLahir.IsZero(), !hari(p.TglLahir).After(hari(now)) && umurBulan(p.TglLahir, now) <= umurMax*12, "tanggal lahir di masa depan atau umur lebih dari 130 tahun")
		sumAkurat += permil(benar, isi)
		if len(tidakSesuai) > 0 {
			tambah(p, Akurasi, strings.Join(tidakSesuai, "; "))
		}

		// Validitas (logic): tanggal lahir tidak setelah tanggal layanan; pengukuran balita hanya untuk umur di bawah
		// 5 tahun (contoh logic program gizi pada juknis).
		if p.TglLahir.IsZero() {
			continue
		}
		logic, cocok := 0, 0
		lahir := time.Date(p.TglLahir.Year(), p.TglLahir.Month(), p.TglLahir.Day(), 0, 0, 0, 0, loket.WIB)
		mundur, tua := false, false
		for _, t := range x.Layanan {
			logic++
			if hari(t).Before(lahir) {
				mundur = true
			} else {
				cocok++
			}
		}
		for _, t := range x.UkurBalita {
			logic++
			if umurBulan(p.TglLahir, t) > 59 {
				tua = true
			} else {
				cocok++
			}
		}
		if logic == 0 {
			continue
		}
		nValid++
		sumValid += permil(cocok, logic)
		if mundur {
			tambah(p, Validitas, "Tanggal layanan mendahului tanggal lahir")
		}
		if tua {
			tambah(p, Validitas, "Diukur sebagai balita padahal umur 5 tahun atau lebih")
		}
	}
	n := len(xs)
	sk := []Skor{
		{Dimensi: Keunikan, Nama: "Keunikan", Uraian: "Individu tanpa NIK atau No. BPJS ganda", Permil: permil(n-len(ganda), n), Dinilai: n},
		{Dimensi: Kelengkapan, Nama: "Kelengkapan", Uraian: "Rerata variabel identitas wajib yang terisi", Permil: rataRata(sumLengkap, n), Dinilai: n},
		{Dimensi: Akurasi, Nama: "Akurasi", Uraian: "Rerata variabel terisi yang sesuai format", Permil: rataRata(sumAkurat, n), Dinilai: n},
		{Dimensi: Validitas, Nama: "Validitas", Uraian: "Rerata logic tanggal lahir dan umur yang sesuai", Permil: rataRata(sumValid, nValid), Dinilai: nValid},
	}
	for i := range sk {
		sk[i].Kategori = a.Kategori(sk[i].Permil)
	}
	h.Skor = sk
	sort.SliceStable(h.Masalah, func(i, j int) bool { return h.Masalah[i].NoRM < h.Masalah[j].NoRM })
	return h
}
