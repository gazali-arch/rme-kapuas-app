package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTolakLintasOrigin(t *testing.T) {
	var lolos int
	h := TolakLintasOrigin(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		lolos++
		w.WriteHeader(http.StatusNoContent)
	}))
	kasus := []struct {
		nama, metode string
		hdr          map[string]string
		want         int
	}{
		{"POST cross-site", "POST", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"POST cross-site dengan Origin sama host", "POST", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "http://app.test"}, 403},
		{"POST Origin asing", "POST", map[string]string{"Origin": "https://evil.example"}, 403},
		{"POST Origin sama host", "POST", map[string]string{"Origin": "http://app.test"}, 204},
		{"POST same-origin", "POST", map[string]string{"Sec-Fetch-Site": "same-origin"}, 204},
		{"POST none", "POST", map[string]string{"Sec-Fetch-Site": "none"}, 204},
		{"POST tanpa header", "POST", nil, 204},
		{"POST same-site ditolak (perilaku stdlib)", "POST", map[string]string{"Sec-Fetch-Site": "same-site"}, 403},
		{"GET Origin asing", "GET", map[string]string{"Origin": "https://evil.example"}, 204},
		{"GET cross-site", "GET", map[string]string{"Sec-Fetch-Site": "cross-site"}, 204},
		{"PUT Origin asing", "PUT", map[string]string{"Origin": "https://evil.example"}, 403},
		{"DELETE cross-site", "DELETE", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
	}
	for _, k := range kasus {
		t.Run(k.nama, func(t *testing.T) {
			before := lolos
			r := httptest.NewRequest(k.metode, "http://app.test/x", nil)
			for a, b := range k.hdr {
				r.Header.Set(a, b)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != k.want {
				t.Fatalf("status = %d, want %d", w.Code, k.want)
			}
			if k.want == 403 {
				if lolos != before {
					t.Error("handler tujuan tidak boleh dipanggil saat ditolak")
				}
				if !strings.Contains(w.Body.String(), "Permintaan ditolak") {
					t.Errorf("pesan bukan Indonesia: %q", w.Body.String())
				}
			}
		})
	}
}
