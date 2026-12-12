package auth

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"math/big"
	mrand "math/rand/v2"
	"strings"
	"sync"
	"time"
)

// Captcha membuat dan memeriksa Captcha SVG lokal (AGENTS 3.7: tanpa layanan eksternal, muncul setelah 3x gagal).
// Jawaban disimpan di memori, sekali pakai, berlaku 5 menit.
type Captcha struct {
	mu  sync.Mutex
	m   map[string]soal
	now func() time.Time
}

type soal struct {
	jawab  string
	sampai time.Time
}

const hurufCaptcha = "ABCDEFGHJKLMNPRSTUVWXYZ23456789"

// NewCaptcha membuat penyimpan Captcha.
func NewCaptcha() *Captcha { return &Captcha{m: map[string]soal{}, now: time.Now} }

func acakHuruf(n int) (string, error) {
	b := make([]byte, n)
	for i := range b {
		k, err := rand.Int(rand.Reader, big.NewInt(int64(len(hurufCaptcha))))
		if err != nil {
			return "", fmt.Errorf("captcha acak: %w", err)
		}
		b[i] = hurufCaptcha[k.Int64()]
	}
	return string(b), nil
}

// Buat membuat soal baru dan mengembalikan ID serta gambar SVG sebagai data URI (aman untuk CSP img-src data:).
func (c *Captcha) Buat() (id, gambar string, err error) {
	jawab, err := acakHuruf(5)
	if err != nil {
		return "", "", err
	}
	id, err = acak(16)
	if err != nil {
		return "", "", err
	}
	c.mu.Lock()
	now := c.now()
	for k, v := range c.m {
		if now.After(v.sampai) {
			delete(c.m, k)
		}
	}
	c.m[id] = soal{jawab: jawab, sampai: now.Add(5 * time.Minute)}
	c.mu.Unlock()
	return id, "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(gambarSVG(jawab))), nil
}

// Cocok memeriksa jawaban (tidak peka huruf besar). Soal langsung dibuang, benar atau salah.
func (c *Captcha) Cocok(id, jawab string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.m[id]
	delete(c.m, id)
	return ok && c.now().Before(s.sampai) && strings.EqualFold(strings.TrimSpace(jawab), s.jawab)
}

// gambarSVG menggambar huruf berputar acak dengan garis pengganggu. Hanya huruf dari hurufCaptcha, jadi aman disisipkan.
func gambarSVG(teks string) string {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="180" height="56" viewBox="0 0 180 56">`)
	b.WriteString(`<rect width="180" height="56" rx="8" fill="#F1F5F9"/>`)
	for i := 0; i < 6; i++ {
		fmt.Fprintf(&b, `<path d="M%d %d Q%d %d %d %d" stroke="#94A3B8" stroke-width="1.4" fill="none"/>`,
			mrand.IntN(40), mrand.IntN(56), 60+mrand.IntN(60), mrand.IntN(56), 140+mrand.IntN(40), mrand.IntN(56)) // #nosec G404 -- hanya posisi garis hias; jawaban captcha memakai crypto/rand
	}
	for i, r := range teks {
		x, y := 20+i*30+mrand.IntN(6), 38+mrand.IntN(8) // #nosec G404 -- hanya posisi huruf; jawaban captcha memakai crypto/rand
		fmt.Fprintf(&b, `<text x="%d" y="%d" transform="rotate(%d %d %d)" font-family="monospace" font-size="30" font-weight="700" fill="#0F766E">%c</text>`,
			x, y, mrand.IntN(40)-20, x, y, r) // #nosec G404 -- hanya sudut huruf; jawaban captcha memakai crypto/rand
	}
	b.WriteString(`</svg>`)
	return b.String()
}
