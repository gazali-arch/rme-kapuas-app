// Package qrsvg membuat kode QR sebagai SVG (kotak hitam di latar putih) untuk dokumen PDF resmi.
package qrsvg

import (
	"fmt"
	"strings"

	"github.com/boombuler/barcode/qr"
)

// tepi adalah zona sepi standar QR (4 modul).
const tepi = 4

// SVG mengodekan teks menjadi QR tingkat koreksi M dan mengembalikan dokumen SVG. Setiap modul satu satuan; ukuran
// tampil diatur oleh pemakai (mis. lebar 28 mm di Typst).
func SVG(teks string) (string, error) {
	kode, err := qr.Encode(teks, qr.M, qr.Auto)
	if err != nil {
		return "", fmt.Errorf("kodekan QR: %w", err)
	}
	n := kode.Bounds().Dx()
	sisi := n + 2*tepi
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, sisi, sisi)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, sisi, sisi)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if r, _, _, _ := kode.At(x, y).RGBA(); r == 0 {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+tepi, y+tepi)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}

// Modul mengembalikan jumlah modul per sisi QR untuk teks (tanpa zona sepi); untuk uji.
func Modul(teks string) (int, error) {
	kode, err := qr.Encode(teks, qr.M, qr.Auto)
	if err != nil {
		return 0, fmt.Errorf("kodekan QR: %w", err)
	}
	return kode.Bounds().Dx(), nil
}
