package web

import (
	"compress/gzip"
	"fmt"
	"io"
	"log"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// Recover menangkap panic pada handler dan mengembalikan 500 tanpa menjatuhkan server.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic pada %s %q: %v\n%s", r.Method, r.URL.Path, rec, debug.Stack()) // #nosec G706 -- jalur dikutip (%q) sehingga baris baru tidak dapat disisipkan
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
		if !bolehDiCache(r.URL.Path) {
			// Halaman petugas memuat data pasien: jangan disimpan di cache atau riwayat peramban PC bersama.
			// Handler tertentu boleh menimpa (mis. unduhan) karena Set dipanggil lebih dulu.
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// bolehDiCache menyatakan jalur yang tidak memuat data pasien dan boleh di-cache peramban: aset statis dan
// halaman publik. Semua jalur lain (RME, Dinkes, Pustu, Posyandu, GFK, Labkesda, login) diberi no-store.
func bolehDiCache(path string) bool {
	return strings.HasPrefix(path, "/static/") || strings.HasPrefix(path, "/public/") || path == "/robots.txt" || path == "/favicon.ico"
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

type gzipWriter struct {
	http.ResponseWriter
	gz      *gzip.Writer
	decided bool
}

func (g *gzipWriter) decide() {
	if g.decided {
		return
	}
	g.decided = true
	h := g.Header()
	ct := h.Get("Content-Type")
	textual := strings.HasPrefix(ct, "text/") || strings.Contains(ct, "json") || strings.Contains(ct, "javascript") || strings.Contains(ct, "svg")
	if textual && h.Get("Content-Encoding") == "" {
		h.Set("Content-Encoding", "gzip")
		h.Del("Content-Length")
		g.gz = gzip.NewWriter(g.ResponseWriter)
	}
}

func (g *gzipWriter) WriteHeader(code int) {
	g.decide()
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipWriter) Write(p []byte) (int, error) {
	g.decide()
	if g.gz != nil {
		n, err := g.gz.Write(p)
		if err != nil {
			return n, fmt.Errorf("gzip: %w", err)
		}
		return n, nil
	}
	n, err := g.ResponseWriter.Write(p)
	if err != nil {
		return n, fmt.Errorf("tulis respons: %w", err)
	}
	return n, nil
}

func (g *gzipWriter) close() {
	if g.gz != nil {
		if err := g.gz.Close(); err != nil {
			log.Printf("tutup gzip: %v", err)
		}
	}
}

// Gzip memampatkan respons teks untuk menghemat kuota pada sinyal lemah.
func Gzip(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept-Encoding")
		// Aliran SSE tidak dikompres agar setiap peristiwa langsung terkirim.
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || r.Header.Get("Range") != "" ||
			strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
			next.ServeHTTP(w, r)
			return
		}
		g := &gzipWriter{ResponseWriter: w}
		defer g.close()
		next.ServeHTTP(g, r)
	})
}

var _ io.Writer = (*gzipWriter)(nil)

// BukaGambarLuar melonggarkan CSP gambar dan Referrer-Policy hanya untuk satu respons yang memuat gambar dari host
// tepercaya (peta dasar OpenStreetMap di A-Dinkes). Host harus berskema https. Dipanggil sebelum menulis isi respons.
// Kebijakan origin (bukan jalur) dikirim agar server ubin melihat asal permintaan sesuai ketentuan pemakaian ubin.
func BukaGambarLuar(w http.ResponseWriter, host string) {
	h := w.Header()
	csp := h.Get("Content-Security-Policy")
	h.Set("Content-Security-Policy", strings.Replace(csp, "img-src 'self' data:", "img-src 'self' data: "+host, 1))
	h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
}
