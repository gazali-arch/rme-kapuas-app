package kop

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // mendaftarkan decoder JPEG untuk image.Decode
	"image/png"
)

// Galat unggah logo. Pesannya aman ditampilkan kepada pengguna.
var (
	ErrLogoFormat  = errors.New("logo harus berkas PNG atau JPEG. SVG, GIF, dan format lain tidak diterima")
	ErrLogoUkuran  = errors.New("berkas logo terlalu besar; batasnya 1 MB")
	ErrLogoDimensi = errors.New("dimensi logo harus antara 32 dan 1024 piksel pada lebar dan tinggi")
	ErrLogoRusak   = errors.New("berkas logo rusak atau tidak dapat dibaca sebagai gambar")
)

var (
	magicPNG  = []byte("\x89PNG\r\n\x1a\n")
	magicJPEG = []byte("\xff\xd8\xff")
)

// ProsesLogo memeriksa berkas logo unggahan lalu mengembalikan PNG baru. Berkas diterima hanya bila awal byte-nya PNG
// atau JPEG (nama dan tipe kiriman pengguna tidak dipercaya), ukurannya paling banyak 1 MB, dan dimensinya masuk batas.
// Piksel didekode dengan pustaka standar lalu dikodekan ulang sebagai PNG, sehingga metadata (EXIF, GPS, teks, profil)
// dan data tambahan di belakang gambar tidak ikut tersimpan (AGENTS 7.4). Gambar di atas batas ditolak, tidak
// dikecilkan: pengecilan tanpa pustaka tambahan berarti hitung pecahan yang dilarang di proyek ini.
func ProsesLogo(b []byte) ([]byte, error) {
	if len(b) > MaksLogoByte {
		return nil, ErrLogoUkuran
	}
	var nama string
	switch {
	case bytes.HasPrefix(b, magicPNG):
		nama = "png"
	case bytes.HasPrefix(b, magicJPEG):
		nama = "jpeg"
	default:
		return nil, ErrLogoFormat
	}
	// DecodeConfig membaca ukuran dari header sehingga bom dekompresi ditolak sebelum piksel dialokasikan.
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || format != nama {
		return nil, ErrLogoRusak
	}
	if cfg.Width < MinLogoSisi || cfg.Height < MinLogoSisi || cfg.Width > MaksLogoSisi || cfg.Height > MaksLogoSisi {
		return nil, ErrLogoDimensi
	}
	img, format, err := image.Decode(bytes.NewReader(b))
	if err != nil || format != nama {
		return nil, ErrLogoRusak
	}
	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&out, img); err != nil {
		return nil, fmt.Errorf("kodekan ulang logo: %w", err)
	}
	if out.Len() > MaksLogoByte {
		return nil, ErrLogoUkuran
	}
	return out.Bytes(), nil
}
