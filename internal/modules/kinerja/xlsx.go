package kinerja

import (
	"fmt"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/ekspor"
	"github.com/xuri/excelize/v2"
)

// BuatXLSX menyusun workbook e-Kinerja seluruhnya di memori.
func BuatXLSX(unit, nama, role string, awal time.Time, rekap Rekap) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	ringkas := "Ringkasan"
	harian := "Per hari"
	// Lembar bawaan "Sheet1" diganti nama menjadi Ringkasan. Membuat lembar Ringkasan lebih dulu menghasilkan dua lembar
	// bernama sama (berkas tidak valid di Excel dan isi Ringkasan tidak terbaca).
	if err := f.SetSheetName("Sheet1", ringkas); err != nil {
		return nil, fmt.Errorf("ganti lembar awal: %w", err)
	}
	if _, err := f.NewSheet(harian); err != nil {
		return nil, fmt.Errorf("buat lembar Per hari: %w", err)
	}

	titleStyle, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return nil, fmt.Errorf("buat gaya judul: %w", err)
	}
	headerStyle, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"#DDEFEA"}, Pattern: 1}})
	if err != nil {
		return nil, fmt.Errorf("buat gaya header: %w", err)
	}

	for _, sheet := range []string{ringkas, harian} {
		if err := f.SetCellStyle(sheet, "A1", "A1", titleStyle); err != nil {
			return nil, fmt.Errorf("atur judul %s: %w", sheet, err)
		}
		if err := f.SetCellStr(sheet, "A1", ekspor.Aman("Jejak Layanan Saya")); err != nil {
			return nil, fmt.Errorf("tulis judul %s: %w", sheet, err)
		}
		if err := f.SetCellStr(sheet, "A2", ekspor.Aman("Pegawai: "+nama)); err != nil {
			return nil, fmt.Errorf("tulis pegawai %s: %w", sheet, err)
		}
		if err := f.SetCellStr(sheet, "B2", ekspor.Aman("Peran aktif: "+role)); err != nil {
			return nil, fmt.Errorf("tulis peran %s: %w", sheet, err)
		}
		if err := f.SetCellStr(sheet, "C2", ekspor.Aman("Unit: "+unit)); err != nil {
			return nil, fmt.Errorf("tulis unit %s: %w", sheet, err)
		}
		if err := f.SetCellStr(sheet, "D2", ekspor.Aman("Periode: "+BulanLabel(awal))); err != nil {
			return nil, fmt.Errorf("tulis periode %s: %w", sheet, err)
		}
	}

	headersRingkas := []string{"Jenis layanan", "Jumlah"}
	for i, h := range headersRingkas {
		cell, _ := excelize.CoordinatesToCellName(i+1, 4)
		if err := f.SetCellStr(ringkas, cell, h); err != nil {
			return nil, fmt.Errorf("tulis header Ringkasan: %w", err)
		}
	}
	if err := f.SetCellStyle(ringkas, "A4", "B4", headerStyle); err != nil {
		return nil, fmt.Errorf("gaya header Ringkasan: %w", err)
	}
	for i, b := range rekap.Ringkas {
		row := i + 5
		if err := f.SetCellStr(ringkas, fmt.Sprintf("A%d", row), ekspor.Aman(b.Jenis)); err != nil {
			return nil, fmt.Errorf("tulis jenis Ringkasan: %w", err)
		}
		if err := f.SetCellInt(ringkas, fmt.Sprintf("B%d", row), int64(b.Jumlah)); err != nil {
			return nil, fmt.Errorf("tulis jumlah Ringkasan: %w", err)
		}
	}
	if len(rekap.Tempat) > 0 {
		row := len(rekap.Ringkas) + 6
		if err := f.SetCellStr(ringkas, fmt.Sprintf("A%d", row), "Tempat layanan"); err != nil {
			return nil, fmt.Errorf("tulis judul tempat: %w", err)
		}
		for i, b := range rekap.Tempat {
			r := row + 1 + i
			if err := f.SetCellStr(ringkas, fmt.Sprintf("A%d", r), ekspor.Aman(b.Jenis)); err != nil {
				return nil, fmt.Errorf("tulis tempat: %w", err)
			}
			if err := f.SetCellInt(ringkas, fmt.Sprintf("B%d", r), int64(b.Jumlah)); err != nil {
				return nil, fmt.Errorf("tulis jumlah tempat: %w", err)
			}
		}
	}
	if err := f.SetPanes(ringkas, &excelize.Panes{Freeze: true, YSplit: 4, TopLeftCell: "A5", ActivePane: "bottomLeft"}); err != nil {
		return nil, fmt.Errorf("bekukan header Ringkasan: %w", err)
	}
	if err := f.SetColWidth(ringkas, "A", "A", 38); err != nil {
		return nil, fmt.Errorf("lebar kolom Ringkasan: %w", err)
	}

	headersHarian := []string{"Tanggal", "Sakit", "Sehat", "CKG", "Tindakan", "Penyerahan obat", "Validasi lab", "UGD/Ranap/PONED"}
	for i, h := range headersHarian {
		cell, _ := excelize.CoordinatesToCellName(i+1, 4)
		if err := f.SetCellStr(harian, cell, h); err != nil {
			return nil, fmt.Errorf("tulis header Per hari: %w", err)
		}
	}
	if err := f.SetCellStyle(harian, "A4", "H4", headerStyle); err != nil {
		return nil, fmt.Errorf("gaya header Per hari: %w", err)
	}
	for i, b := range rekap.Harian {
		row := i + 5
		if err := f.SetCellStr(harian, fmt.Sprintf("A%d", row), b.Tanggal.Format("2006-01-02")); err != nil {
			return nil, fmt.Errorf("tulis tanggal: %w", err)
		}
		values := []int{b.Sakit, b.Sehat, b.CKG, b.Tindakan, b.Penyerahan, b.LabValidasi, b.Ranap}
		for j, value := range values {
			cell, _ := excelize.CoordinatesToCellName(j+2, row)
			if err := f.SetCellInt(harian, cell, int64(value)); err != nil {
				return nil, fmt.Errorf("tulis angka harian: %w", err)
			}
		}
	}
	if err := f.SetPanes(harian, &excelize.Panes{Freeze: true, YSplit: 4, TopLeftCell: "A5", ActivePane: "bottomLeft"}); err != nil {
		return nil, fmt.Errorf("bekukan header Per hari: %w", err)
	}
	if err := f.SetColWidth(harian, "A", "A", 14); err != nil {
		return nil, fmt.Errorf("lebar tanggal: %w", err)
	}
	data, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("tulis workbook: %w", err)
	}
	return data.Bytes(), nil
}
