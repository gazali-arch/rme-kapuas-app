package laporan

import (
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// Formulir 15 (data per orang) menulis nama, alamat, dan diagnosis dari data pengguna: semua harus lewat ekspor.Aman.
func TestXLSXF15MenetralkanRumus(t *testing.T) {
	data, err := BuatXLSXF15("Lingkup", "Desember 2026", []BarisF15{{NIK: "=1+1", Nama: "=cmd|'/C calc'!A0", Alamat: "+62 jalan", Umur: "5 th", JK: "L", Diagnosa: "@SUM(A1)", ICD: "-1"}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	ditemukan := 0
	for _, sh := range f.GetSheetList() {
		rows, err := f.GetRows(sh)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			for _, c := range r {
				if strings.ContainsAny(c[:min(1, len(c))], "=+-@") {
					t.Fatalf("sel berawalan rumus tanpa netralisasi: %q", c)
				}
				if strings.HasPrefix(c, "'=") || strings.HasPrefix(c, "'+") || strings.HasPrefix(c, "'@") || strings.HasPrefix(c, "'-") {
					ditemukan++
				}
			}
		}
	}
	if ditemukan < 4 {
		t.Errorf("sel ternetralkan = %d, want minimal 4 (NIK, nama, alamat, diagnosis/ICD)", ditemukan)
	}
}
