package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func cookieDari(t *testing.T, w *httptest.ResponseRecorder, nama string) *http.Cookie {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == nama {
			return c
		}
	}
	t.Fatalf("cookie %s tidak ditulis", nama)
	return nil
}

func TestCookieSecureDipaksaDiLuarStaging(t *testing.T) {
	t.Cleanup(func() { PaksaSecure(false) })
	r := httptest.NewRequest(http.MethodGet, "http://example.test/", nil) // bukan HTTPS dan tanpa X-Forwarded-Proto
	for _, c := range []struct {
		paksa, want bool
	}{{false, false}, {true, true}} {
		PaksaSecure(c.paksa)
		w := httptest.NewRecorder()
		Pasang(w, r, Session{ID: "abc"})
		PasangUnit(w, r, "pkm-mantangai")
		for _, nama := range []string{CookieSesi, CookieUnit} {
			ck := cookieDari(t, w, nama)
			if ck.Secure != c.want {
				t.Errorf("paksa=%v %s Secure = %v, want %v", c.paksa, nama, ck.Secure, c.want)
			}
			if !ck.HttpOnly || ck.SameSite != http.SameSiteStrictMode {
				t.Errorf("%s: HttpOnly=%v SameSite=%v, want HttpOnly dan Strict", nama, ck.HttpOnly, ck.SameSite)
			}
		}
		w = httptest.NewRecorder()
		Hapus(w, r)
		if ck := cookieDari(t, w, CookieSesi); ck.Secure != c.want || ck.MaxAge >= 0 {
			t.Errorf("paksa=%v hapus: Secure=%v MaxAge=%d", c.paksa, ck.Secure, ck.MaxAge)
		}
	}
}

func TestSecureTanpaPaksaMengikutiHTTPS(t *testing.T) {
	PaksaSecure(false)
	r := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	r.Header.Set("X-Forwarded-Proto", "https")
	if !Aman(r) {
		t.Error("X-Forwarded-Proto https harus Secure")
	}
}
