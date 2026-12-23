package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// TestGFKRekapPengajuanHakAkses memverifikasi rute baca-saja /gfk/rekap-pengajuan hanya dapat dibuka oleh
// peran gfk dan dinkes_bidang yang berbidang, sedangkan dinkes_bidang tetap ditolak di seluruh rute GFK lainnya.
func TestGFKRekapPengajuanHakAkses(t *testing.T) {
	srv := testServer(t)

	// Peran yang diizinkan membuka /gfk/rekap-pengajuan dan ekspor Excel.
	for _, tc := range []struct {
		user      string
		wantBrand string
	}{
		{"gfk1", "GFK Kabupaten"},
		{"dinkes1", "A-Dinkes"},
		{"admindinkes1", "A-Dinkes"},
		{"dinkes2", "A-Dinkes"},
	} {
		k := masuk(t, srv, tc.user)
		code, body, _ := k.get(t, "/gfk/rekap-pengajuan", nil)
		if code != http.StatusOK {
			t.Errorf("%s GET /gfk/rekap-pengajuan = %d, want 200", tc.user, code)
			continue
		}
		if !strings.Contains(body, tc.wantBrand) {
			t.Errorf("%s tidak memakai layout %q", tc.user, tc.wantBrand)
		}
		if strings.Contains(body, "data-lipat-rekap open") {
			t.Errorf("%s: panel rincian harus tertutup secara default", tc.user)
		}
		for _, terlarang := range []string{"NIK", "No. RM", "Diagnosis", "SOAP"} {
			if strings.Contains(body, terlarang) {
				t.Errorf("%s rekap-pengajuan memuat %q", tc.user, terlarang)
			}
		}
		codeX, _, hdr := k.get(t, "/gfk/rekap-pengajuan/ekspor.xlsx", nil)
		if codeX != http.StatusOK || !strings.Contains(hdr.Get("Content-Type"), "spreadsheetml.sheet") {
			t.Errorf("%s GET ekspor.xlsx = %d %q", tc.user, codeX, hdr.Get("Content-Type"))
		}
	}

	// dinkes0 (tanpa bidang) wajib tetap ditolak 403.
	d0 := masuk(t, srv, "dinkes0")
	for _, path := range []string{"/gfk/rekap-pengajuan", "/gfk/rekap-pengajuan/ekspor.xlsx"} {
		if code, _, _ := d0.getTahan(t, path); code != http.StatusForbidden {
			t.Errorf("dinkes0 GET %s = %d, want 403", path, code)
		}
	}

	// Dinkes berbidang tetap dilarang mengakses rute operasional GFK lain, prefix collision, path traversal, maupun POST.
	dk := masuk(t, srv, "dinkes1")
	for _, path := range []string{"/gfk", "/gfk/stok", "/gfk/lplpo", "/gfk/sbbk", "/gfk/radar", "/gfk/rekap-pengajuan-lain", "/gfk/rekap-pengajuan/../stok"} {
		if code, _, _ := dk.getTahan(t, path); code != http.StatusForbidden {
			t.Errorf("dinkes1 GET %s = %d, want 403", path, code)
		}
	}
	if code, _ := dk.post(t, "/gfk/rekap-pengajuan", url.Values{}, nil); code != http.StatusForbidden {
		t.Errorf("dinkes1 POST /gfk/rekap-pengajuan = %d, want 403", code)
	}
	if code, _ := dk.post(t, "/gfk/lplpo/pkm-mantangai/setujui", url.Values{"bulan": {"2026-12"}}, nil); code != http.StatusForbidden {
		t.Errorf("dinkes1 POST setujui LPLPO = %d, want 403", code)
	}

	// Peran Puskesmas / lainnya tetap ditolak 403.
	for _, user := range []string{"apoteker1", "admin1", "kapus1", "dokter1", "pustu1", "loket1", "lab1", "kader1"} {
		k := masuk(t, srv, user)
		for _, path := range []string{"/gfk/rekap-pengajuan", "/gfk/rekap-pengajuan/ekspor.xlsx"} {
			if code, _, _ := k.getTahan(t, path); code != http.StatusForbidden {
				t.Errorf("%s GET %s = %d, want 403", user, path, code)
			}
		}
	}
}
