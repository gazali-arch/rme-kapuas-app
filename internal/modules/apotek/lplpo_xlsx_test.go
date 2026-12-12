package apotek

import (
	"bytes"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func TestBuatLPLPOXLSXMeloloskanNamaDariFormula(t *testing.T) {
	l := LPLPO{
		Bulan:     time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC),
		Berjalan:  true,
		Parameter: ParameterLPLPO{Versi: "v1", WaktuTunggu: 1, PengamanPersen: 20},
		Baris:     []BarisLPLPO{{KFA: "92001267", Nama: "=SUM(1,1)"}},
	}
	data, err := buatLPLPOXLSX(l, "Puskesmas Uji")
	if err != nil {
		t.Fatalf("buat workbook: %v", err)
	}
	wb, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("buka workbook: %v", err)
	}
	defer func() { _ = wb.Close() }()

	sheet := wb.GetSheetName(0)
	nama, err := wb.GetCellValue(sheet, "C4")
	if err != nil {
		t.Fatalf("baca nama obat: %v", err)
	}
	if nama != "'=SUM(1,1)" {
		t.Errorf("nama obat = %q, want prefix apostrof", nama)
	}
	formula, err := wb.GetCellFormula(sheet, "C4")
	if err != nil {
		t.Fatalf("baca formula: %v", err)
	}
	if formula != "" {
		t.Errorf("nama obat dibaca sebagai formula: %q", formula)
	}
	judul, err := wb.GetCellValue(sheet, "A1")
	if err != nil {
		t.Fatalf("baca judul: %v", err)
	}
	if judul != "LPLPO - Puskesmas Uji - Desember 2026 (sementara, bulan berjalan)" {
		t.Errorf("judul = %q", judul)
	}
}
