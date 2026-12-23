package web_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

func TestSecurityHeadersNoStore(t *testing.T) {
	h := web.SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rme/unduh" {
			w.Header().Set("Cache-Control", "private, max-age=60")
		}
		w.WriteHeader(http.StatusOK)
	}))
	cek := map[string]string{
		"/rme/poli/periksa/V-0001": "no-store",
		"/dinkes/laporan":          "no-store",
		"/login/rme":               "no-store",
		"/rme/unduh":               "private, max-age=60", // handler boleh menimpa
		"/static/js/app.js":        "",
		"/public/peta":             "",
		"/robots.txt":              "",
	}
	for path, want := range cek {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if got := rec.Header().Get("Cache-Control"); got != want {
			t.Errorf("%s: Cache-Control = %q, want %q", path, got, want)
		}
	}
}
