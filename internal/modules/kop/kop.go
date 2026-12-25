// Package kop menyimpan dan menyusun kop surat per Puskesmas (AGENTS 5). Kop adalah data konteks cetak: model baku,
// teks, dan logo diatur Admin Puskesmas, sedangkan template Typst tetap satu per jenis surat dan seragam. Surat Rujukan
// ke rumah sakit dan SBBK GFK tidak memakai paket ini.
package kop

import (
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Model kop baku.
const (
	ModelPemerintah = "pemerintah"
	ModelPuskesmas  = "puskesmas"
	ModelSederhana  = "sederhana"
	ModelDuaLogo    = "dua_logo"
)

// Pilihan logo untuk sisi kiri dan kanan.
const (
	LogoKabupaten = "kabupaten" // lambang Kabupaten Kapuas (bawaan, static/img)
	LogoPuskesmas = "puskesmas" // logo Puskesmas (bawaan, static/img)
	LogoUnggah    = "unggah"    // logo unggahan Puskesmas sendiri
	LogoTanpa     = "tanpa"
)

// Batas isian (jumlah rune) dan logo.
const (
	MaksPemerintah = 60
	MaksDinas      = 60
	MaksNama       = 80
	MaksAlamat     = 200
	MaksTelepon    = 30
	MaksEmail      = 80
	MaksSitus      = 80

	// MaksLogoByte membatasi berkas unggahan dan hasil encode ulang.
	MaksLogoByte = 1 << 20
	// MaksLogoSisi membatasi lebar dan tinggi logo (piksel). Di atas batas ditolak, tidak dikecilkan.
	MaksLogoSisi = 1024
	// MinLogoSisi menolak berkas yang terlalu kecil untuk tercetak jelas.
	MinLogoSisi = 32
)

// Bawaan teks pemerintah dan dinas.
const (
	BawaanPemerintah = "PEMERINTAH KABUPATEN KAPUAS"
	BawaanDinas      = "DINAS KESEHATAN"
)

// InfoModel menjelaskan satu model untuk layar pengaturan.
type InfoModel struct{ Kode, Nama, Ringkas string }

// Daftar adalah model baku, berurutan seperti di layar.
var Daftar = []InfoModel{
	{ModelPemerintah, "Pemerintah", "Lambang kabupaten di kiri, teks pemerintah, dinas, dan UPT Puskesmas di tengah, logo Puskesmas di kanan (opsional)."},
	{ModelPuskesmas, "Puskesmas", "Logo Puskesmas di kiri, nama Puskesmas besar di tengah, tanpa baris pemerintah dan dinas."},
	{ModelSederhana, "Sederhana", "Hanya teks: nama, alamat, dan kode Puskesmas di tengah. Model bawaan."},
	{ModelDuaLogo, "Dua logo di tengah", "Dua logo berdampingan di tengah atas, lalu teks pemerintah, dinas, dan nama Puskesmas."},
}

// ModelSah menyatakan kode model dikenal.
func ModelSah(m string) bool {
	for _, x := range Daftar {
		if x.Kode == m {
			return true
		}
	}
	return false
}

// LogoSah menyatakan pilihan logo dikenal.
func LogoSah(p string) bool {
	switch p {
	case LogoKabupaten, LogoPuskesmas, LogoUnggah, LogoTanpa:
		return true
	}
	return false
}

// PakaiKiri menyatakan model memakai logo kiri; PakaiKanan untuk logo kanan. Model Sederhana tanpa logo; model
// Puskesmas hanya logo kiri.
func PakaiKiri(model string) bool { return model != ModelSederhana }

// PakaiKanan: lihat PakaiKiri.
func PakaiKanan(model string) bool { return model == ModelPemerintah || model == ModelDuaLogo }

// Isian adalah isian formulir kop surat (teks apa adanya dari pengguna sebelum divalidasi).
type Isian struct {
	Model, Pemerintah, Dinas, Nama, Alamat, Telepon, Email, Situs string
	TampilKode                                                    bool
	LogoKiri, LogoKanan                                           string
}

// Konfigurasi adalah satu versi kop surat milik satu Puskesmas.
type Konfigurasi struct {
	Isian
	Unit   string
	Versi  int
	Logo   []byte // PNG hasil encode ulang; nil bila belum ada unggahan
	Diubah time.Time
	Oleh   string
}

// IsianBawaan adalah isian awal formulir untuk Puskesmas yang belum mengatur kop: model Sederhana dengan data profil.
func IsianBawaan(u loket.Unit) Isian {
	return Isian{Model: ModelSederhana, Pemerintah: BawaanPemerintah, Dinas: BawaanDinas, Nama: u.Nama, Alamat: u.Alamat,
		TampilKode: true, LogoKiri: LogoKabupaten, LogoKanan: LogoPuskesmas}
}

// Galat memetakan nama kolom formulir ke pesan galat berbahasa Indonesia.
type Galat map[string]string

// Periksa merapikan dan memvalidasi isian. adaLogo menyatakan logo unggahan tersedia (tersimpan atau baru diunggah).
// Galat kosong berarti sah. Teks satu baris: karakter kontrol (termasuk baris baru) ditolak.
func Periksa(in Isian, adaLogo bool) (Isian, Galat) {
	g := Galat{}
	in.Model = strings.TrimSpace(in.Model)
	in.Pemerintah, in.Dinas = rapi(in.Pemerintah), rapi(in.Dinas)
	in.Nama, in.Alamat = rapi(in.Nama), rapi(in.Alamat)
	in.Telepon, in.Email, in.Situs = rapi(in.Telepon), rapi(in.Email), rapi(in.Situs)
	in.LogoKiri, in.LogoKanan = strings.TrimSpace(in.LogoKiri), strings.TrimSpace(in.LogoKanan)

	if !ModelSah(in.Model) {
		g["model"] = "Pilih salah satu model kop."
	}
	teks := func(kol, label, v string, maks int, wajib bool) {
		switch {
		case v == "" && wajib:
			g[kol] = label + " wajib diisi."
		case !utf8.ValidString(v) || adaFormatTersembunyi(v):
			g[kol] = label + " memuat karakter yang tidak sah."
		case utf8.RuneCountInString(v) > maks:
			g[kol] = label + " paling banyak " + strconv.Itoa(maks) + " karakter."
		case adaKontrol(v):
			g[kol] = label + " tidak boleh memuat baris baru atau karakter kontrol."
		}
	}
	teks("pemerintah", "Baris pemerintah", in.Pemerintah, MaksPemerintah, false)
	teks("dinas", "Baris dinas", in.Dinas, MaksDinas, false)
	teks("nama", "Nama tampil", in.Nama, MaksNama, true)
	teks("alamat", "Alamat", in.Alamat, MaksAlamat, false)
	teks("telepon", "Telepon", in.Telepon, MaksTelepon, false)
	teks("email", "Email", in.Email, MaksEmail, false)
	teks("situs", "Situs web", in.Situs, MaksSitus, false)
	if _, ada := g["telepon"]; !ada && in.Telepon != "" && !teleponSah(in.Telepon) {
		g["telepon"] = "Telepon hanya boleh berisi angka, spasi, +, -, dan tanda kurung, dengan sedikitnya satu angka."
	}
	if _, ada := g["email"]; !ada && in.Email != "" && !emailSah(in.Email) {
		g["email"] = "Format email tidak sah. Contoh: puskesmas@kapuaskab.go.id."
	}
	if _, ada := g["situs"]; !ada && in.Situs != "" && !situsSah(in.Situs) {
		g["situs"] = "Situs web tidak sah. Tulis alamatnya tanpa spasi, mis. puskesmas.kapuaskab.go.id."
	}
	for kol, p := range map[string]string{"logo_kiri": in.LogoKiri, "logo_kanan": in.LogoKanan} {
		if !LogoSah(p) {
			g[kol] = "Pilih salah satu pilihan logo."
		}
	}
	if !adaLogo && ModelSah(in.Model) {
		if in.LogoKiri == LogoUnggah && PakaiKiri(in.Model) {
			g["logo_kiri"] = "Unggah berkas logo lebih dulu, atau pilih logo bawaan."
		}
		if in.LogoKanan == LogoUnggah && PakaiKanan(in.Model) {
			g["logo_kanan"] = "Unggah berkas logo lebih dulu, atau pilih logo bawaan."
		}
	}
	return in, g
}

// rapi memangkas spasi tepi dan memadatkan spasi ganda di dalam teks satu baris.
func rapi(s string) string {
	if adaKontrol(s) {
		return strings.TrimSpace(s)
	}
	return strings.Join(strings.Fields(s), " ")
}

func adaKontrol(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func teleponSah(s string) bool {
	angka := false
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			angka = true
		case r == ' ' || r == '+' || r == '-' || r == '(' || r == ')':
		default:
			return false
		}
	}
	return angka
}

// emailSah: pemeriksaan sederhana (satu @, bagian lokal dan domain tak kosong, domain bertitik, ASCII tanpa spasi).
func emailSah(s string) bool {
	if strings.ContainsAny(s, " \t,;<>()[]\\\"") || strings.Count(s, "@") != 1 {
		return false
	}
	for _, r := range s {
		if r > unicode.MaxASCII {
			return false
		}
	}
	lokal, domain, _ := strings.Cut(s, "@")
	if lokal == "" || domain == "" || !strings.Contains(domain, ".") {
		return false
	}
	return !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".") && !strings.Contains(domain, "..")
}

// situsSah: teks ASCII tanpa spasi yang memuat titik. Nilai hanya dicetak sebagai teks, bukan tautan.
func situsSah(s string) bool {
	if !strings.Contains(s, ".") {
		return false
	}
	for _, r := range s {
		if r <= ' ' || r > '~' || r == '<' || r == '>' || r == '"' || r == '\\' {
			return false
		}
	}
	return true
}

// adaFormatTersembunyi menyatakan v memuat karakter arah teks (bidi) atau lebar-nol yang dapat menyamarkan isi kop.
func adaFormatTersembunyi(v string) bool {
	for _, r := range v {
		if (r >= 0x200B && r <= 0x200F) || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0xFEFF {
			return true
		}
	}
	return false
}
