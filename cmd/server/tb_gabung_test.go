package main

import (
	"net/http"
	"strings"
	"testing"
)

// Daftar pasien TB menjadi bagian tab Poli TB dan Paru: tidak ada lagi chip "Pasien TB" di deretan poli, dan tab Poli TB
// menautkan ke daftar itu (serta sebaliknya). Alamat /rme/poli/tb tetap sama.
func TestPasienTBMenyatuDenganPoliTB(t *testing.T) {
	srv := testServer(t)
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)

	_, umum, _ := dok.get(t, "/rme/poli?poli=UMUM", nil)
	if strings.Contains(umum, ">Pasien TB<") || strings.Contains(umum, "Daftar pasien TB") {
		t.Error("poli lain tidak boleh memuat chip Pasien TB atau tautan daftar pasien TB")
	}
	code, tb, _ := dok.get(t, "/rme/poli?poli=TB", nil)
	if code != http.StatusOK || !strings.Contains(tb, `href="/rme/poli/tb"`) || !strings.Contains(tb, "Daftar pasien TB") || !strings.Contains(tb, "Antrean hari ini") {
		t.Errorf("tab Poli TB (kode %d) harus memuat Antrean hari ini dan tautan Daftar pasien TB", code)
	}
	code, daftar, _ := dok.get(t, "/rme/poli/tb", nil)
	if code != http.StatusOK || !strings.Contains(daftar, `href="/rme/poli?poli=TB"`) || !strings.Contains(daftar, "Antrean hari ini") {
		t.Errorf("daftar pasien TB (kode %d) harus menaut balik ke antrean Poli TB", code)
	}
}
