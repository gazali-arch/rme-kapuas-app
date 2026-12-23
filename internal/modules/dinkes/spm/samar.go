package spm

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const bintang = "*"

// SamarkanNama mengembalikan inisial tiap kata diikuti tiga bintang tetap ("Budi Santoso" -> "B*** S***"). Panjang
// asli tidak bocor. Nama kosong atau hanya spasi menghasilkan string kosong.
func SamarkanNama(nama string) string {
	kata := strings.Fields(nama)
	hasil := make([]string, 0, len(kata))
	for _, k := range kata {
		hasil = append(hasil, string([]rune(k)[:1])+"***")
	}
	return strings.Join(hasil, " ")
}

// SamarkanNIK mengembalikan 6 digit awal, 8 bintang, 2 digit akhir ("620301********04"). NIK yang bukan tepat 16
// digit ASCII menjadi 16 bintang; NIK kosong menjadi string kosong.
func SamarkanNIK(nik string) string {
	if nik == "" {
		return ""
	}
	if len(nik) != 16 {
		return strings.Repeat(bintang, 16)
	}
	for i := 0; i < len(nik); i++ {
		if nik[i] < '0' || nik[i] > '9' {
			return strings.Repeat(bintang, 16)
		}
	}
	return nik[:6] + strings.Repeat(bintang, 8) + nik[14:]
}

// Alamat adalah satu-satunya bentuk alamat yang boleh keluar: desa dan kecamatan.
type Alamat struct{ Desa, Kecamatan string }

// MaksPanjangAlamat adalah batas panjang desa/kecamatan (rune).
const MaksPanjangAlamat = 100

const pesanAlamat = "spm: %s memuat pola alamat rinci (jalan/RT/RW/nomor/telepon), terlalu panjang, atau bukan UTF-8 sah"

var (
	polaJalan = regexp.MustCompile(`(?i)(^|[^\p{L}])(jl|jln|jalan|gg|gang|rt|rw|no|nomor|hp|telp|telepon|tlp)([^\p{L}]|$)`)
	polaDigit = regexp.MustCompile(`\p{Nd}(?:[ .\-]?\p{Nd}){5,}`)
)

// AlamatTerbatas mempertahankan hanya desa dan kecamatan. Karakter kontrol/format Unicode (Cc, Cf, Zl, Zp) dibuang.
// Nilai yang memuat pola jalan/RT/RW/nomor/telepon (kata jl, jalan, gg, rt, rw, no, hp, telp, atau 6 digit berurutan
// dengan pemisah spasi/titik/strip) atau lebih dari MaksPanjangAlamat rune ditolak dengan galat; nilai mentah tidak
// dimasukkan ke pesan galat.
func AlamatTerbatas(desa, kecamatan string) (Alamat, error) {
	d, err := bersih("desa", desa)
	if err != nil {
		return Alamat{}, err
	}
	k, err := bersih("kecamatan", kecamatan)
	if err != nil {
		return Alamat{}, err
	}
	return Alamat{Desa: d, Kecamatan: k}, nil
}

func bersih(nama, s string) (string, error) {
	if !utf8.ValidString(s) {
		return "", fmt.Errorf(pesanAlamat, nama)
	}
	s = strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > MaksPanjangAlamat || polaJalan.MatchString(s) || polaDigit.MatchString(s) {
		return "", fmt.Errorf(pesanAlamat, nama)
	}
	return s, nil
}
