// Package dokumen menyusun PDF resmi ber-QR dan melayani verifikasi QR publik dua lapis (AGENTS 5 dan 8B.E).
// Tahap 1: Keterangan Lahir (PONED). Kode verifikasi dan PIN diturunkan HMAC-SHA256 dari nomor dokumen dengan kunci
// server, sehingga tidak perlu tabel baru dan tidak dapat ditebak tanpa kunci.
package dokumen

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"log"
	"strings"
	"unicode"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
)

// kunciUji dipakai hanya di lingkungan uji tanpa kunci (QR data dummy tetap sah walau server mulai ulang).
const kunciUji = "kunci-uji-dokumen-rme-kapuas-bukan-produksi"

// Kunci menyusun kunci HMAC dokumen: APP_DOKUMEN_KEY; bila kosong diturunkan dari APP_TOTP_KEY dengan label
// terpisah; bila keduanya kosong di lingkungan uji memakai kunci uji. Produksi tanpa kunci: kunci acak per proses
// (QR tidak dapat diverifikasi setelah server mulai ulang) dan peringatan di log.
func Kunci(cfg config.Config, acak func() []byte) []byte {
	switch {
	case cfg.DokumenKey != "":
		return []byte(cfg.DokumenKey)
	case cfg.TOTPKey != "":
		m := hmac.New(sha256.New, []byte(cfg.TOTPKey))
		_, _ = m.Write([]byte("rme-kapuas/dokumen/v1"))
		return m.Sum(nil)
	case cfg.Staging():
		return []byte(kunciUji)
	}
	log.Printf("PERINGATAN: APP_DOKUMEN_KEY kosong; kode QR dokumen hanya berlaku sampai server mulai ulang")
	return acak()
}

// Penanda menghitung kode verifikasi dan PIN dokumen.
type Penanda struct{ kunci []byte }

// NewPenanda membuat Penanda.
func NewPenanda(kunci []byte) Penanda { return Penanda{kunci: kunci} }

func (p Penanda) mac(label, no string) []byte {
	m := hmac.New(sha256.New, p.kunci)
	_, _ = m.Write([]byte(label + "|" + no))
	return m.Sum(nil)
}

// Kode adalah kode verifikasi pada URL QR: 22 karakter base64url (128 bit).
func (p Penanda) Kode(jenis, no string) string {
	return base64.RawURLEncoding.EncodeToString(p.mac("kode|"+jenis, no)[:16])
}

// PIN adalah 4 digit verifikasi fisik yang tercetak pada surat (AGENTS 8B.E.3).
func (p Penanda) PIN(jenis, no string) string {
	return fmt.Sprintf("%04d", binary.BigEndian.Uint32(p.mac("pin|"+jenis, no)[:4])%10000)
}

// Cocok membandingkan kode dengan waktu konstan.
func (p Penanda) Cocok(jenis, no, kode string) bool {
	return hmac.Equal([]byte(p.Kode(jenis, no)), []byte(kode))
}

// SidikPendek memendekkan sidik SHA-256 untuk dicetak.
func SidikPendek(s string) string {
	if _, err := hex.DecodeString(s); err != nil || len(s) < 16 {
		return s
	}
	return s[:16] + "…"
}

// Samarkan menyamarkan nama: huruf pertama tiap kata, sisanya bintang ("Budi Santoso" -> "B*** S******").
func Samarkan(nama string) string {
	kata := strings.Fields(nama)
	for i, k := range kata {
		r := []rune(k)
		if len(r) == 0 {
			continue
		}
		out := []rune{r[0]}
		for _, c := range r[1:] {
			if unicode.IsLetter(c) || unicode.IsDigit(c) {
				out = append(out, '*')
			} else {
				out = append(out, c)
			}
		}
		kata[i] = string(out)
	}
	return strings.Join(kata, " ")
}
