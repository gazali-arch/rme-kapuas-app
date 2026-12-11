package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
)

// Kunci mengenkripsi rahasia di database dengan AES-256-GCM (AGENTS 7.3). Kunci TOTP terpisah dari kunci lain.
type Kunci struct{ aead cipher.AEAD }

// KunciDariBase64 membaca kunci 32 byte (base64 standar), mis. dari APP_TOTP_KEY.
func KunciDariBase64(s string) (*Kunci, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != 32 {
		return nil, errors.New("kunci harus 32 byte dalam base64 (buat dengan: openssl rand -base64 32)")
	}
	blok, err := aes.NewCipher(b)
	if err != nil {
		return nil, fmt.Errorf("kunci: %w", err)
	}
	aead, err := cipher.NewGCM(blok)
	if err != nil {
		return nil, fmt.Errorf("kunci: %w", err)
	}
	return &Kunci{aead: aead}, nil
}

// Enkripsi menghasilkan nonce||ciphertext. ikatan (mis. ID akun) ikut diautentikasi sehingga ciphertext tidak bisa
// dipindahkan ke akun lain.
func (k *Kunci) Enkripsi(teks []byte, ikatan string) ([]byte, error) {
	nonce := make([]byte, k.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("nonce: %w", err)
	}
	return k.aead.Seal(nonce, nonce, teks, []byte(ikatan)), nil
}

// Dekripsi membuka hasil Enkripsi.
func (k *Kunci) Dekripsi(data []byte, ikatan string) ([]byte, error) {
	n := k.aead.NonceSize()
	if len(data) < n {
		return nil, errors.New("rahasia rusak")
	}
	out, err := k.aead.Open(nil, data[:n], data[n:], []byte(ikatan))
	if err != nil {
		return nil, fmt.Errorf("rahasia tidak dapat dibuka: %w", err)
	}
	return out, nil
}
