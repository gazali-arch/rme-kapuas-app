package apotek_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func TestHTTPLPLPORetensiCatatan422DanSBBKMasuk(t *testing.T) {
	_, s, _, mux, kfa := siapkanApotekHTTP(t)
	ctx := context.Background()
	now := s.Now()
	bulan := now.Format("2006-01")
	const (
		unitA = "pkm-mantangai"
		unitB = "pkm-selat"
	)
	buatPemakaianLPLPO(t, s, unitA, kfa, 350)
	sessA := auth.Session{UserID: "u-apo-a", Nama: "Apt A", Aktif: auth.Penugasan{Peran: "apoteker_unit", FacilityID: unitA}}
	olehGFK := audit.Pelaku{UserID: "u-gfk", FacilityID: apotek.UnitGFK, Peran: "gfk"}

	// 1. Kirim LPLPO gagal 422 (bulan tidak sah) tetap mempertahankan catatan dengan auto-escaping HTML.
	catatanUji := `Kebutuhan <mendesak> & "segera"`
	form := url.Values{"bulan": {"2099-01"}, "catatan": {catatanUji}}
	req := httptest.NewRequest(http.MethodPost, "/rme/apotek/lplpo/kirim?bulan="+url.QueryEscape(bulan), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = req.WithContext(auth.WithSession(req.Context(), sessA))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST kirim bulan masa depan = %d, want 422", w.Code)
	}
	body422 := w.Body.String()
	wantEscaped := `value="Kebutuhan &lt;mendesak&gt; &amp; &#34;segera&#34;"`
	if !strings.Contains(body422, wantEscaped) {
		t.Errorf("respons 422 tidak mempertahankan catatan yang ter-escape aman: kurang %q", wantEscaped)
	}
	if !strings.Contains(body422, "Belum ada SBBK masuk dari GFK untuk Puskesmas ini.") {
		t.Errorf("empty state SBBK masuk belum tampil sebelum ada pengiriman")
	}

	// 2. Buat SBBK untuk unitA dan unitB; pastikan hanya SBBK unitA yang tampil di halaman LPLPO unitA (isolasi tenant).
	sbA, err := s.KirimSBBK(ctx, apotek.PermintaanSBBK{Asal: apotek.UnitGFK, Tujuan: unitA, Jumlah: map[string]int{kfa: 15}, OlehNama: "GFK"}, olehGFK)
	if err != nil {
		t.Fatalf("KirimSBBK unitA: %v", err)
	}
	sbB, err := s.KirimSBBK(ctx, apotek.PermintaanSBBK{Asal: apotek.UnitGFK, Tujuan: unitB, Jumlah: map[string]int{kfa: 20}, OlehNama: "GFK"}, olehGFK)
	if err != nil {
		t.Fatalf("KirimSBBK unitB: %v", err)
	}
	getLPLPO := func(sess auth.Session) string {
		r := httptest.NewRequest(http.MethodGet, "/rme/apotek/lplpo?bulan="+url.QueryEscape(bulan), nil)
		r = r.WithContext(auth.WithSession(r.Context(), sess))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /rme/apotek/lplpo = %d, want 200", rec.Code)
		}
		return rec.Body.String()
	}
	bodyA := getLPLPO(sessA)
	for _, want := range []string{"SBBK masuk dari GFK", sbA.Nomor, "Masuk ke stok", `href="/rme/apotek/stok"`} {
		if !strings.Contains(bodyA, want) {
			t.Errorf("halaman LPLPO unitA kurang %q", want)
		}
	}
	if strings.Contains(bodyA, sbB.Nomor) {
		t.Errorf("isolasi gagal: SBBK milik %s (%s) tampil di halaman LPLPO %s", unitB, sbB.Nomor, unitA)
	}
	if strings.Contains(bodyA, `href="/gfk/`) {
		t.Error("halaman LPLPO Apotek tidak boleh menautkan ke rute /gfk/*")
	}

	// 3. Setelah SBBK unitA dikoreksi, status berubah menjadi Dikoreksi.
	if _, err := s.KoreksiSBBK(ctx, sbA.Nomor, "salah pilih batch uji", "GFK", olehGFK); err != nil {
		t.Fatalf("KoreksiSBBK: %v", err)
	}
	bodyAKor := getLPLPO(sessA)
	if !strings.Contains(bodyAKor, sbA.Nomor) || !strings.Contains(bodyAKor, "Dikoreksi") {
		t.Error("status Dikoreksi tidak tampil pada daftar SBBK masuk setelah koreksi")
	}
}

func TestHTTPLPLPOEksporCSVDanXLSXAmanRumus(t *testing.T) {
	_, s, lk, mux, _ := siapkanApotekHTTP(t)
	ctx := context.Background()
	now := s.Now()
	bulan := now.Format("2006-01")

	if len(lk.Units) < 4 {
		t.Fatalf("jumlah unit contoh kurang: %d", len(lk.Units))
	}
	kasus := []struct {
		unit, nama string
	}{
		{lk.Units[0].ID, "=1+1"},
		{lk.Units[1].ID, "+SUM(A1)"},
		{lk.Units[2].ID, "-2"},
		{lk.Units[3].ID, "@cmd"},
	}
	for i, k := range kasus {
		oleh := audit.Pelaku{UserID: "u-apo", FacilityID: k.unit, Peran: "apoteker_unit"}
		if _, err := s.Terima(ctx, apotek.PenerimaanStok{
			Unit: k.unit, KFA: "", Nama: k.nama, Batch: "RMU" + string(rune('A'+i)),
			ED: now.AddDate(1, 0, 0), Jumlah: 5, Sumber: "Lainnya", OlehNama: "Apt", IzinkanTanpaKFA: true,
		}, oleh); err != nil {
			t.Fatalf("Terima %q: %v", k.nama, err)
		}
		sess := auth.Session{UserID: "u-apo", Nama: "Apt", Aktif: auth.Penugasan{Peran: "apoteker_unit", FacilityID: k.unit}}
		want := "'" + k.nama

		// Verifikasi ekspor CSV menetralkan nama berbahaya dengan apostrof di awal.
		reqCSV := httptest.NewRequest(http.MethodGet, "/rme/apotek/lplpo.csv?bulan="+url.QueryEscape(bulan), nil)
		reqCSV = reqCSV.WithContext(auth.WithSession(reqCSV.Context(), sess))
		recCSV := httptest.NewRecorder()
		mux.ServeHTTP(recCSV, reqCSV)
		if recCSV.Code != http.StatusOK {
			t.Fatalf("GET lplpo.csv (%s) = %d, want 200", k.unit, recCSV.Code)
		}
		rawCSV := strings.TrimPrefix(recCSV.Body.String(), "\ufeff")
		rc := csv.NewReader(strings.NewReader(rawCSV))
		rc.Comma = ';'
		rc.FieldsPerRecord = -1
		rowsCSV, err := rc.ReadAll()
		if err != nil {
			t.Fatalf("baca CSV LPLPO (%s): %v", k.unit, err)
		}
		ketemuCSV := false
		for _, row := range rowsCSV {
			if len(row) > 2 && row[2] == want {
				ketemuCSV = true
			}
		}
		if !ketemuCSV {
			t.Errorf("CSV LPLPO (%s) tidak menetralkan %q menjadi %q", k.unit, k.nama, want)
		}

		// Verifikasi ekspor XLSX menetralkan nama berbahaya dengan apostrof & bukan formula.
		reqXLSX := httptest.NewRequest(http.MethodGet, "/rme/apotek/lplpo.xlsx?bulan="+url.QueryEscape(bulan), nil)
		reqXLSX = reqXLSX.WithContext(auth.WithSession(reqXLSX.Context(), sess))
		recXLSX := httptest.NewRecorder()
		mux.ServeHTTP(recXLSX, reqXLSX)
		if recXLSX.Code != http.StatusOK {
			t.Fatalf("GET lplpo.xlsx (%s) = %d, want 200", k.unit, recXLSX.Code)
		}
		wb, err := excelize.OpenReader(bytes.NewReader(recXLSX.Body.Bytes()))
		if err != nil {
			t.Fatalf("buka XLSX LPLPO (%s): %v", k.unit, err)
		}
		sheet := wb.GetSheetName(0)
		rowsXLSX, err := wb.GetRows(sheet)
		if err != nil {
			_ = wb.Close()
			t.Fatalf("baca baris XLSX LPLPO (%s): %v", k.unit, err)
		}
		ketemuXLSX := false
		for rIdx, row := range rowsXLSX {
			if len(row) > 2 && row[2] == want {
				ketemuXLSX = true
			}
			if rIdx >= 3 {
				sel, _ := excelize.CoordinatesToCellName(3, rIdx+1)
				if formula, ferr := wb.GetCellFormula(sheet, sel); ferr != nil || formula != "" {
					t.Errorf("XLSX (%s) sel %s berisi formula %q (err=%v)", k.unit, sel, formula, ferr)
				}
			}
		}
		_ = wb.Close()
		if !ketemuXLSX {
			t.Errorf("XLSX LPLPO (%s) tidak menetralkan %q menjadi %q", k.unit, k.nama, want)
		}
	}
}
