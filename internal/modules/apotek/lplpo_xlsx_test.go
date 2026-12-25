package apotek

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func TestBuatLPLPOXLSXMeloloskanNamaDariFormula(t *testing.T) {
	l := LPLPO{
		Bulan:     time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC),
		Berjalan:  true,
		Parameter: ParameterLPLPO{Versi: "v1", WaktuTunggu: 1, PengamanPersen: 20},
		Baris: []BarisLPLPO{
			{KFA: "92001267", Nama: "=SUM(1,1)"},
			{KFA: "92001268", Nama: " =1+1"},
			{KFA: "92001269", Nama: "\n=CMD"},
			{KFA: "92001270", Nama: "\r+SUM(A1)"},
		},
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
	for i, b := range l.Baris {
		sel, err := excelize.CoordinatesToCellName(3, i+4)
		if err != nil {
			t.Fatalf("alamat sel: %v", err)
		}
		nama, err := wb.GetCellValue(sheet, sel)
		if err != nil {
			t.Fatalf("baca nama obat %s: %v", sel, err)
		}
		if want := "'" + b.Nama; nama != want {
			t.Errorf("sel %s nama obat = %q, want %q", sel, nama, want)
		}
		formula, err := wb.GetCellFormula(sheet, sel)
		if err != nil {
			t.Fatalf("baca formula %s: %v", sel, err)
		}
		if formula != "" {
			t.Errorf("sel %s nama obat dibaca sebagai formula: %q", sel, formula)
		}
	}
	judul, err := wb.GetCellValue(sheet, "A1")
	if err != nil {
		t.Fatalf("baca judul: %v", err)
	}
	if judul != "LPLPO - Puskesmas Uji - Desember 2026 (sementara, bulan berjalan)" {
		t.Errorf("judul = %q", judul)
	}
}

func TestBuatPeringatanXLSXMemakaiTeksAmanAngkaDanTigaSheet(t *testing.T) {
	data, err := buatPeringatanXLSX(Peringatan{
		Kedaluwarsa: []PeringatanED{{Batch: Batch{KFA: "=KFA", Nama: "+Nama", Batch: "@Batch", ED: time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC), Jumlah: 8}, SisaHari: -1, HariSejakED: 1, Kelompok: "Sudah kedaluwarsa"}},
		Kritis:      []PeringatanED{{Batch: Batch{KFA: "KFA2", Nama: "Nama 2", Batch: "B2", ED: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC), Jumlah: 3}, SisaHari: 0, Kelompok: "Kritis"}},
		StokMenipis: []PeringatanStok{{KFA: "KFA3", Nama: "Nama 3", Stok: 1, Ambang: 2, RataRataBulanan: 5}},
	})
	if err != nil {
		t.Fatalf("buat workbook: %v", err)
	}
	wb, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("buka workbook: %v", err)
	}
	defer func() { _ = wb.Close() }()
	wantSheets := []string{"Kedaluwarsa", "Mendekati ED", "Stok menipis"}
	if got := wb.GetSheetList(); len(got) != len(wantSheets) || strings.Join(got, "\x00") != strings.Join(wantSheets, "\x00") {
		t.Fatalf("lembar = %v, want %v", got, wantSheets)
	}
	for _, sheet := range wantSheets {
		panes, err := wb.GetPanes(sheet)
		if err != nil || !panes.Freeze || panes.YSplit != 1 {
			t.Errorf("%s header tidak beku: %+v, %v", sheet, panes, err)
		}
	}
	for cell, want := range map[string]string{"A2": "'=KFA", "B2": "'+Nama", "C2": "'@Batch"} {
		got, err := wb.GetCellValue("Kedaluwarsa", cell)
		if err != nil || got != want {
			t.Errorf("%s = %q, err=%v, want %q", cell, got, err, want)
		}
		formula, err := wb.GetCellFormula("Kedaluwarsa", cell)
		if err != nil || formula != "" {
			t.Errorf("%s formula = %q, err=%v", cell, formula, err)
		}
	}
	for sheet, cell := range map[string]string{"Kedaluwarsa": "E2", "Mendekati ED": "E2", "Stok menipis": "E2"} {
		cellType, err := wb.GetCellType(sheet, cell)
		if err != nil || (cellType != excelize.CellTypeNumber && cellType != excelize.CellTypeUnset) {
			t.Errorf("%s!%s type = %v, err=%v, want number", sheet, cell, cellType, err)
		}
	}
}
