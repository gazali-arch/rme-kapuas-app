package kinerja

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// BuatXLSX harus menghasilkan tepat dua lembar bernama berbeda, dan isi Ringkasan terbaca kembali. Teks berawalan rumus
// pada kolom jenis layanan dinetralkan.
func TestBuatXLSXDuaLembarDanRumusDinetralkan(t *testing.T) {
	rekap := Rekap{Ringkas: []BarisRingkas{{Jenis: "Sakit", Jumlah: 3}, {Jenis: "=cmd|'/C calc'!A0", Jumlah: 2}}}
	data, err := BuatXLSX("Unit", "Budi", "dokter", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), rekap)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if got := strings.Join(f.GetSheetList(), "|"); got != "Ringkasan|Per hari" {
		t.Fatalf("lembar = %q, want Ringkasan|Per hari", got)
	}
	if v, _ := f.GetCellValue("Ringkasan", "A5"); v != "Sakit" {
		t.Errorf("Ringkasan!A5 = %q, want Sakit", v)
	}
	if v, _ := f.GetCellValue("Ringkasan", "A6"); !strings.HasPrefix(v, "'=") {
		t.Errorf("Ringkasan!A6 = %q, want diawali apostrof", v)
	}
	if v, _ := f.GetCellValue("Per hari", "A4"); v != "Tanggal" {
		t.Errorf("Per hari!A4 = %q, want Tanggal", v)
	}
}
