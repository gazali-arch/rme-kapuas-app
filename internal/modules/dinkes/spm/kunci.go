package spm

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// EnvKunci adalah nama variabel lingkungan kunci pseudonim.
const EnvKunci = "SPM_PSEUDONYM_KEY"

// ErrKunciTakAda dikembalikan bila variabel kosong; pemanggil boleh memperlakukannya sebagai "fitur nonaktif".
var ErrKunciTakAda = errors.New("spm: SPM_PSEUDONYM_KEY tidak diatur")

// kunciSah menerapkan satu-satunya pemeriksaan kekuatan kunci (dipakai MuatKunci, Pseudonim, dan siapkan): panjang
// minimal dan bukan satu byte yang diulang. Tidak ada klaim entropi di luar itu.
func kunciSah(k []byte) error {
	if len(k) < PanjangKunciMin {
		return ErrKunciLemah
	}
	seragam := true
	for _, b := range k {
		if b != k[0] {
			seragam = false
			break
		}
	}
	if seragam {
		return ErrKunciLemah
	}
	return nil
}

// kandidatKunci mengembalikan semua tafsiran byte dari nilai kunci lain: teks apa adanya, hex, base64 std, dan base64
// URL (dengan/tanpa padding).
func kandidatKunci(o string) [][]byte {
	hasil := [][]byte{[]byte(o)}
	if d, err := hex.DecodeString(o); err == nil {
		hasil = append(hasil, d)
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if d, err := enc.DecodeString(o); err == nil {
			hasil = append(hasil, d)
		}
	}
	return hasil
}

// MuatKunci membaca kunci 32 byte (hex 64 karakter) dari getenv. Parameter lain WAJIB berisi semua kunci aplikasi lain
// (kunci sesi bila ada, TOTPKey, DokumenKey, BridgingKey dari internal/config); slice kosong atau yang semua isinya kosong ditolak agar
// pemanggil tidak lupa memberi. Kunci ditolak bila sama dengan salah satunya sebagai teks maupun byte hasil dekode hex/base64 (std dan
// URL, dengan/tanpa padding). Nilai kosong di lain diabaikan. Pesan galat tidak memuat nilai kunci.
func MuatKunci(getenv func(string) string, lain []string) ([]byte, error) {
	terisi := 0
	for _, o := range lain {
		if strings.TrimSpace(o) != "" {
			terisi++
		}
	}
	if terisi == 0 {
		return nil, errors.New("spm: MuatKunci wajib diberi minimal satu kunci aplikasi lain yang terisi (TOTP, Dokumen, Bridging) untuk pemeriksaan pemisahan kunci")
	}
	v := strings.TrimSpace(getenv(EnvKunci))
	if v == "" {
		return nil, ErrKunciTakAda
	}
	if len(v) != 2*PanjangKunciMin {
		return nil, fmt.Errorf("spm: %s harus hex %d karakter", EnvKunci, 2*PanjangKunciMin)
	}
	k, err := hex.DecodeString(v)
	if err != nil {
		return nil, fmt.Errorf("spm: %s bukan hex yang sah", EnvKunci)
	}
	if err := kunciSah(k); err != nil {
		return nil, fmt.Errorf("spm: %s terlalu lemah (satu byte berulang)", EnvKunci)
	}
	for _, o := range lain {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		sama := strings.EqualFold(o, v)
		for _, d := range kandidatKunci(o) {
			if len(d) == len(k) && subtle.ConstantTimeCompare(d, k) == 1 {
				sama = true
			}
		}
		if sama {
			return nil, fmt.Errorf("spm: %s harus berbeda dari kunci aplikasi lain", EnvKunci)
		}
	}
	return k, nil
}
