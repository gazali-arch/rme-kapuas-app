// Package config membaca konfigurasi dari variabel lingkungan.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

// Config berisi pengaturan aplikasi.
type Config struct {
	Addr                string
	Env                 string
	AllowPublicIndexing bool
	FragmentTimeoutMS   int
	Version             string
	// DemoPassword adalah kata sandi bersama akun contoh. Kosong di lingkungan non-uji berarti tidak ada akun contoh.
	DemoPassword string
	// TampilSandiDemo menampilkan akun contoh, kata sandi, dan PIN di halaman masuk. Hanya berlaku di staging
	// (APP_TAMPIL_SANDI_DEMO=ya persis). Bawaan mati. Staging dengan data nyata dilarang.
	TampilSandiDemo bool
	// DatabaseURL adalah alamat PostgreSQL (mis. postgres://user:sandi@host:5432/rme). Kosong berarti jejak aktivitas
	// hanya di memori. Jangan menulis sandi di kode; isi lewat variabel lingkungan.
	DatabaseURL string
	// TrustProxy: aplikasi berada di balik reverse proxy tepercaya (mis. Caddy) yang mengisi X-Forwarded-For.
	// Tanpa ini, pembatas percobaan masuk akan melihat semua pengguna sebagai satu alamat (alamat proxy).
	TrustProxy bool
	// TOTPMode "wajib" atau "mati". Bawaan: wajib di luar lingkungan uji. Hanya berlaku bila DATABASE_URL diisi.
	TOTPMode string
	// TOTPKey adalah kunci AES-256 (32 byte, base64) untuk mengenkripsi rahasia TOTP. Terpisah dari kunci lain.
	TOTPKey string
	// Alamat aplikasi ekosistem Dinkes untuk dock portal publik. Kosong berarti tombolnya tampil "belum tersambung".
	// Bawaan e-PKP dan e-BLUD dari Tim IT Dinkes (Desember 2026); SIMUTU dan SatuData menunggu alamat.
	URLEPKP, URLEBLUD, URLSIMUTU, URLSatuData string
	// BrankasDir adalah direktori penyimpanan Brankas Arsip A-Dinkes, di luar static/ dan di luar repositori. Kosong di
	// lingkungan non-uji berarti unggah ditolak sampai dikonfigurasi (APP_BRANKAS_DIR).
	BrankasDir string
	// DokumenKey adalah kunci HMAC untuk kode verifikasi QR dan PIN dokumen resmi (AGENTS 8B.E). Terpisah dari kunci
	// lain. Kosong: diturunkan dari APP_TOTP_KEY dengan label terpisah, atau kunci uji tetap di lingkungan uji.
	DokumenKey string
	// BridgingKey adalah kunci AES-256 (32 byte, base64) untuk mengenkripsi kredensial bridging Puskesmas (AGENTS 14).
	// Kosong: diturunkan dari APP_TOTP_KEY dengan label terpisah, atau kunci uji tetap di lingkungan uji.
	BridgingKey string
	// SatuSehat "mati" mematikan pengirim SATUSEHAT: antrean menunggu di MENUNGGU_KONFIGURASI. Bawaan: aktif.
	SatuSehat string
	// SatuSehatAuthURL dan SatuSehatFHIRURL (opsional) menggantikan alamat resmi SATUSEHAT, mis. untuk server tiruan.
	SatuSehatAuthURL, SatuSehatFHIRURL string
	// TypstBin adalah lokasi program Typst CLI untuk PDF resmi (AGENTS 1, 5). Kosong: dicari di PATH.
	TypstBin string
	// TypstMaks adalah jumlah proses Typst serentak paling banyak (AGENTS 1: 4–8).
	TypstMaks int
}

// Load membaca konfigurasi. APP_ENV bawaan "production" (aman bila lupa diisi); lingkungan uji harus dinyatakan
// eksplisit dengan APP_ENV=staging. Panggil Validasi sebelum server dijalankan.
func Load() Config {
	env := get("APP_ENV", "production")
	totpBawaan := "wajib"
	if env == "staging" {
		totpBawaan = "mati"
	}
	return Config{
		TOTPMode:            get("APP_TOTP", totpBawaan),
		TOTPKey:             os.Getenv("APP_TOTP_KEY"),
		Addr:                get("APP_ADDR", "127.0.0.1:8080"),
		Env:                 env,
		AllowPublicIndexing: get("ALLOW_PUBLIC_INDEXING", "false") == "true",
		FragmentTimeoutMS:   getInt("FRAGMENT_TIMEOUT_MS", 8000),
		DemoPassword:        os.Getenv("APP_DEMO_PASSWORD"),
		TampilSandiDemo:     os.Getenv("APP_TAMPIL_SANDI_DEMO") == "ya",
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		TrustProxy:          get("APP_TRUST_PROXY", "false") == "true",
		URLEPKP:             get("APP_URL_EPKP", "https://pkp-puskesmas.vercel.app/login"),
		URLEBLUD:            get("APP_URL_EBLUD", "https://blud-kapuas-uji.onrender.com/"),
		URLSIMUTU:           os.Getenv("APP_URL_SIMUTU"),
		URLSatuData:         os.Getenv("APP_URL_SATUDATA"),
		BrankasDir:          os.Getenv("APP_BRANKAS_DIR"),
		DokumenKey:          os.Getenv("APP_DOKUMEN_KEY"),
		BridgingKey:         os.Getenv("APP_BRIDGING_KEY"),
		SatuSehat:           get("APP_SATUSEHAT", "aktif"),
		SatuSehatAuthURL:    os.Getenv("APP_SATUSEHAT_AUTH_URL"),
		SatuSehatFHIRURL:    os.Getenv("APP_SATUSEHAT_FHIR_URL"),
		TypstBin:            os.Getenv("APP_TYPST_BIN"),
		TypstMaks:           batas(getInt("APP_TYPST_MAKS", 4), 1, 8),
	}
}

// Staging menyatakan apakah aplikasi berjalan di lingkungan uji.
func (c Config) Staging() bool { return c.Env == "staging" }

// TampilkanSandiDemo benar hanya di staging dengan APP_TAMPIL_SANDI_DEMO=ya; di produksi selalu salah.
func (c Config) TampilkanSandiDemo() bool { return c.Staging() && c.TampilSandiDemo }

// Validasi menolak konfigurasi di luar staging yang tidak aman: tanpa APP_TOTP_KEY (kunci turunan akan jatuh ke
// kunci uji atau acak), tanpa DATABASE_URL (data klinis hilang saat server mulai ulang), dan dengan APP_TOTP selain
// "wajib" (TOTP mati bagi semua akun), dan dengan APP_DEMO_PASSWORD terisi (akun contoh berPIN publik). Pesan tidak memuat nilai rahasia.
func (c Config) Validasi() error {
	if c.Staging() {
		return nil
	}
	var e []error
	if c.TOTPKey == "" {
		e = append(e, errors.New("APP_TOTP_KEY kosong: isi dengan kunci 32 byte base64 (mis. `openssl rand -base64 32`); untuk uji lokal jalankan dengan APP_ENV=staging"))
	}
	if c.DatabaseURL == "" {
		e = append(e, errors.New("DATABASE_URL kosong: isi alamat PostgreSQL; tanpa itu data klinis hilang saat server mulai ulang. Untuk uji lokal jalankan dengan APP_ENV=staging"))
	}
	if c.TOTPMode != "wajib" {
		e = append(e, errors.New("APP_TOTP harus bernilai persis \"wajib\" di luar staging (nilai lain mematikan TOTP bagi semua akun); kosongkan variabel ini atau isi dengan wajib. APP_TOTP=mati hanya untuk APP_ENV=staging"))
	}
	if c.DemoPassword != "" {
		e = append(e, errors.New("APP_DEMO_PASSWORD terisi: variabel ini membuat akun contoh (dokter1, admindinkes1, dan lain-lain, dengan PIN contoh yang tertulis di repositori) dan menyalinnya ke database; kosongkan variabel ini. Akun contoh hanya untuk APP_ENV=staging"))
	}
	if len(e) == 0 {
		return nil
	}
	return fmt.Errorf("konfigurasi %q tidak aman, server tidak dijalankan: %w", c.Env, errors.Join(e...))
}

func get(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func batas(n, lo, hi int) int {
	if n < lo {
		return lo
	}
	if n > hi {
		return hi
	}
	return n
}

func getInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}
