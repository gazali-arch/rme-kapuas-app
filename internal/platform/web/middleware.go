package web

import (
	"log"
	"net/http"
	"runtime/debug"
	"strconv"
	"time"
)

// Recover menangkap panic pada handler dan mengembalikan 500 tanpa menjatuhkan server.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic pada %s %s: %v\n%s", r.Method, r.URL.Path, rec, debug.Stack())
				http.Error(w, "Terjadi gangguan pada server. Silakan coba lagi.", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// SecurityHeaders memasang header keamanan standar. CSP ketat: tanpa skrip/gaya inline.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Permissions-Policy", "geolocation=(), camera=(), microphone=()")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// NoIndex menambahkan X-Robots-Tag untuk lingkungan uji (AGENTS Bagian 3 butir 10).
func NoIndex(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		next.ServeHTTP(w, r)
	})
}

// SimulateLatency menunda respons sesuai header X-Simulate-Delay-Ms (maks 15 detik).
// Hanya dipasang di lingkungan uji untuk memperagakan skeleton dan batas waktu pada sinyal lemah.
func SimulateLatency(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if v := r.Header.Get("X-Simulate-Delay-Ms"); v != "" {
			if ms, err := strconv.Atoi(v); err == nil && ms > 0 {
				if ms > 15000 {
					ms = 15000
				}
				select {
				case <-time.After(time.Duration(ms) * time.Millisecond):
				case <-r.Context().Done():
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}
