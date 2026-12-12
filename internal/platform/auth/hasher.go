// Package auth berisi autentikasi petugas, sesi di sisi server, pembatas percobaan masuk, dan izin menurut peran aktif.
// Kata sandi tidak pernah disimpan atau dicatat; hanya hash Argon2id (AGENTS Bagian 1 dan 3).
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Hasher membuat dan memeriksa hash kata sandi.
type Hasher interface {
	Hash(password string) (string, error)
	Verify(password, encoded string) (bool, error)
}

// Parameter bawaan Argon2id (kira-kira 64 MiB, 3 putaran, 2 jalur) mengikuti rekomendasi OWASP.
const (
	argonMemKiB  = 64 * 1024
	argonIter    = 3
	argonThreads = 2
	argonKeyLen  = 32
	argonSaltLen = 16
)

// Argon2id adalah Hasher produksi.
type Argon2id struct{}

var b64 = base64.RawStdEncoding

// Hash menghasilkan teks berformat PHC: $argon2id$v=19$m=65536,t=3,p=2$<garam>$<hash>.
func (Argon2id) Hash(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("buat garam: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonIter, argonMemKiB, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemKiB, argonIter, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// ErrFormatHash dikembalikan untuk hash yang rusak atau berparameter di luar batas wajar.
var ErrFormatHash = errors.New("format hash tidak valid")

// Verify memeriksa kata sandi terhadap hash dengan perbandingan waktu-tetap.
func (Argon2id) Verify(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, ErrFormatHash
	}
	var ver int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &ver); err != nil || ver != argon2.Version {
		return false, ErrFormatHash
	}
	var mem, iter uint32
	var thr uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &iter, &thr); err != nil {
		return false, ErrFormatHash
	}
	// Batas atas mencegah hash palsu memaksa server memakai memori atau waktu berlebihan.
	if mem < 8 || mem > 1<<20 || iter < 1 || iter > 10 || thr < 1 || thr > 16 {
		return false, ErrFormatHash
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return false, ErrFormatHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) < 16 || len(want) > 1024 {
		return false, ErrFormatHash
	}
	got := argon2.IDKey([]byte(password), salt, iter, mem, thr, uint32(len(want))) // #nosec G115 -- panjang dibatasi 16..1024 di atas
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
