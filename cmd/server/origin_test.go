package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// TestOriginAsingDitolak: POST lintas-origin ditolak 403 sebelum auth dan handler (T-03/F-14), kunci bulan tidak
// terbuka; POST dengan Origin sama host tetap diterima.
func TestOriginAsingDitolak(t *testing.T) {
	srv := testServer(t)
	now := time.Now().In(loket.WIB)
	lalu := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, loket.WIB).Format("2006-01")
	form := url.Values{"unit": {"pkm-mantangai"}, "bulan": {lalu}, "alasan": {"Koreksi angka kunjungan atas permintaan Kapus"}, "hari": {"3"}}
	ad := masuk(t, srv, "admindinkes1")

	for nama, hdr := range map[string]map[string]string{
		"Origin asing":     {"Origin": "https://evil.example"},
		"cross-site":       {"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"},
		"hanya cross-site": {"Sec-Fetch-Site": "cross-site"},
	} {
		code, body := ad.post(t, "/dinkes/tutup-buku/buka", form, hdr)
		if code != http.StatusForbidden || !strings.Contains(body, "Permintaan ditolak") {
			t.Errorf("%s: kode %d, badan %q; want 403 berpesan Indonesia", nama, code, body)
		}
	}
	if _, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil); strings.Contains(jejak, "UNLOCK_REPORT_PERIOD") {
		t.Error("kunci terbuka/tercatat padahal permintaan lintas-origin ditolak")
	}
	_, hal, _ := ad.get(t, "/dinkes/tutup-buku?bulan="+lalu, nil)
	if strings.Contains(hal, "Dibuka sementara") {
		t.Error("halaman menunjukkan kunci terbuka")
	}

	// GET dengan Origin asing tetap lolos; POST ber-Origin sama host lolos ke handler (bukan 403 dari middleware).
	if code, _, _ := ad.get(t, "/dinkes/tutup-buku", map[string]string{"Origin": "https://evil.example"}); code != http.StatusOK {
		t.Errorf("GET Origin asing = %d, want 200", code)
	}
	host := strings.TrimPrefix(srv.URL, "http://")
	if code, _ := ad.post(t, "/dinkes/tutup-buku/buka", url.Values{}, map[string]string{"Origin": srv.URL, "Sec-Fetch-Site": "same-origin"}); code == http.StatusForbidden {
		t.Errorf("POST Origin %s (host %s) sama-origin ditolak 403", srv.URL, host)
	}
}
