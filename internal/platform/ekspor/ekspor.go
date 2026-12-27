// Package ekspor memuat pembantu bersama untuk berkas ekspor (xlsx, csv). Satu-satunya fungsi saat ini menetralkan
// awalan rumus spreadsheet, sehingga semua modul ekspor memakai aturan yang sama (keputusan butir 35).
package ekspor

import (
	"strings"
	"unicode"
)

// Aman mencegah injeksi rumus spreadsheet (CSV/formula injection). Sel yang awalnya (setelah spasi di depan, termasuk
// spasi Unicode seperti NBSP, tetapi bukan tab, CR, atau LF) berupa = + - @ tab CR atau LF diberi awalan apostrof;
// apostrof itu tampil literal di spreadsheet. Teks lain dikembalikan apa adanya. Spasi Unicode ikut dilewati karena
// lebih aman menambah apostrof pada sel yang tidak perlu daripada melewatkan sel yang bisa dibaca sebagai rumus.
func Aman(s string) string {
	t := strings.TrimLeftFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) && r != '\t' && r != '\r' && r != '\n'
	})
	if t != "" && strings.ContainsRune("=+-@\t\r\n", rune(t[0])) {
		return "'" + s
	}
	return s
}
