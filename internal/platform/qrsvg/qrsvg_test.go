package qrsvg

import (
	"strconv"
	"strings"
	"testing"
)

func TestSVG(t *testing.T) {
	teks := "https://rme.contoh.id/public/verify-qr/AAAAAAAAAAAAAAAAAAAAAA"
	n, err := Modul(teks)
	if err != nil || n < 21 || (n-17)%4 != 0 {
		t.Fatalf("ukuran QR = %d (%v); harus versi QR sah (21, 25, 29, ...)", n, err)
	}
	s, err := SVG(teks)
	if err != nil {
		t.Fatal(err)
	}
	sisi := strconv.Itoa(n + 8)
	if !strings.HasPrefix(s, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 `+sisi+" "+sisi+`"`) || strings.Count(s, "h1v1h-1z") < n*n/4 {
		t.Errorf("SVG QR tidak sesuai: %.200s", s)
	}
}
