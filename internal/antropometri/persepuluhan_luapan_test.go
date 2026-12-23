package antropometri_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/antropometri"
)

func TestPersepuluhanSah(t *testing.T) {
	for in, want := range map[string]int{
		"18,5": 185, "18.5": 185, "120": 1200, "0": 0, "0,0": 0, "0.5": 5, " 90 ": 900, "\t7,3\n": 73,
		"007": 70, "1000000": 10_000_000, "1000000,9": 10_000_009,
		strings.Repeat("0", 40) + "5": 50,
	} {
		if got, ok := antropometri.Persepuluhan(in); !ok || got != want {
			t.Errorf("Persepuluhan(%q) = %d,%v; mau %d,true", in, got, ok, want)
		}
	}
}

func TestPersepuluhanDitolak(t *testing.T) {
	for nama, in := range map[string]string{
		"kosong":                 "",
		"spasi saja":             "   ",
		"luapan int64 + 1 digit": "922337203685477581",
		"maks int64":             "9223372036854775807",
		"lewat int64":            "9223372036854775808",
		"sangat panjang":         strings.Repeat("9", 500),
		"sangat panjang pecah":   strings.Repeat("9", 500) + ",5",
		"tepat di atas batas":    "1000001",
		"plus":                   "+31,5",
		"plus bulat":             "+5",
		"minus":                  "-1",
		"minus nol":              "-0",
		"tanda di pecahan":       "1.-5",
		"plus di pecahan":        "1.+5",
		"dua desimal":            "12,34",
		"koma di ujung":          "12,",
		"tanpa bulat":            ",5",
		"dua pemisah":            "1.2.3",
		"koma titik":             "1,2.3",
		"huruf":                  "abc",
		"spasi di dalam":         "1 2",
		"garis bawah":            "1_000",
		"heksa":                  "0x10",
		"eksponen":               "1e3",
		"digit non-ASCII":        "١٢",
	} {
		if got, ok := antropometri.Persepuluhan(in); ok || got != 0 {
			t.Errorf("%s: Persepuluhan(%q) = %d,%v; harus ditolak", nama, in, got, ok)
		}
	}
}
