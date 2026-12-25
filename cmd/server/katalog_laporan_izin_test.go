package main

import (
	"net/http"
	"strings"
	"testing"
)

// TestKatalogLaporanSesuaiIzin: daftar laporan tidak menautkan rute daftar per orang kepada peran tanpa
// IzinLaporanOrang (Dinkes), tetapi tautan agregat tetap ada; Kapus dan Admin melihat semuanya.
func TestKatalogLaporanSesuaiIzin(t *testing.T) {
	srv := testServer(t)
	perOrang := []string{`href="/rme/laporan/formulir-15"`, `href="/rme/laporan/formulir-19"`, `href="/rme/laporan/kunjungan-rumah"`}
	for _, hal := range []string{"/rme/laporan/pmk", "/rme/laporan/klaster"} {
		_, dk, _ := masuk(t, srv, "dinkes1").get(t, hal, nil)
		for _, h := range perOrang {
			if strings.Contains(dk, h) {
				t.Errorf("dinkes1 %s: tidak boleh memuat %s", hal, h)
			}
		}
		for _, user := range []string{"kapus1", "admin1"} {
			code, page, _ := masuk(t, srv, user).get(t, hal, nil)
			if code != http.StatusOK {
				t.Fatalf("%s %s = %d", user, hal, code)
			}
			if hal == "/rme/laporan/pmk" {
				for _, h := range perOrang[:2] {
					if !strings.Contains(page, h) {
						t.Errorf("%s %s: kurang %s", user, hal, h)
					}
				}
			}
		}
	}
	code, dk, _ := masuk(t, srv, "dinkes1").get(t, "/rme/laporan/pmk", nil)
	if code != http.StatusOK {
		t.Fatalf("dinkes1 pmk = %d", code)
	}
	for _, h := range []string{`href="/rme/laporan/formulir-11"`, `href="/rme/laporan/formulir-14"`, "Hanya untuk Puskesmas (daftar per orang)"} {
		if !strings.Contains(dk, h) {
			t.Errorf("dinkes1 pmk: kurang %s", h)
		}
	}
	_, kp, _ := masuk(t, srv, "kapus1").get(t, "/rme/laporan/pmk", nil)
	if strings.Contains(kp, "Hanya untuk Puskesmas") {
		t.Error("kapus tidak boleh melihat keterangan 'Hanya untuk Puskesmas'")
	}
}
