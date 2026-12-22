package main

import (
	"log"
	"net/http"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// dataGalat adalah isi templates/pages/galat.html.
type dataGalat struct {
	Judul, Pesan, Tujuan, Tombol string
}

// galatRamah membungkus mux agar 404 dan 405 bawaan ServeMux (teks mentah berbahasa Inggris) tampil sebagai
// halaman tenang berbahasa Indonesia untuk permintaan HTML. Status kode dan header Allow tetap. Handler yang
// menulis 404 sendiri tidak disentuh karena hanya permintaan tanpa pola cocok yang diperiksa.
func galatRamah(mux *http.ServeMux, rend *web.Renderer) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !permintaanHalaman(r) {
			mux.ServeHTTP(w, r)
			return
		}
		h, pola := mux.Handler(r)
		if pola != "" {
			mux.ServeHTTP(w, r)
			return
		}
		// Tanpa pola cocok: jalankan pengendali bawaan ke perekam, lalu ganti hanya bila hasilnya 404/405.
		rek := &perekamGalat{header: http.Header{}}
		h.ServeHTTP(rek, r)
		if rek.status != http.StatusNotFound && rek.status != http.StatusMethodNotAllowed {
			mux.ServeHTTP(w, r)
			return
		}
		d := dataGalat{Judul: "Halaman tidak ditemukan", Pesan: "Alamat yang Anda buka tidak tersedia atau sudah dipindahkan.",
			Tujuan: "/", Tombol: "Kembali ke Beranda"}
		if rek.status == http.StatusMethodNotAllowed {
			d.Judul = "Halaman tidak dapat dibuka dengan cara ini"
			d.Pesan = "Alamat ini tidak dibuka lewat tautan. Mulai dari halaman kerja Anda."
			if allow := rek.header.Get("Allow"); allow != "" {
				w.Header().Set("Allow", allow)
			}
		}
		if sess, ok := auth.FromContext(r.Context()); ok {
			d.Tujuan, d.Tombol = auth.Landing(sess.Aktif.Peran), "Ke halaman awal"
		}
		w.Header().Set("Cache-Control", "no-store")
		if err := rend.Render(w, rek.status, "galat", "layout", d); err != nil {
			log.Printf("render halaman galat: %v", err)
			http.Error(w, "Terjadi gangguan pada server. Silakan coba lagi.", http.StatusInternalServerError)
		}
	})
}

// permintaanHalaman menyatakan apakah klien menunggu halaman HTML. JSON, autosave, fragmen HTMX/X-Fragment,
// dan aset statis dibiarkan.
func permintaanHalaman(r *http.Request) bool {
	if r.Header.Get("HX-Request") != "" || r.Header.Get("X-Fragment") != "" || r.Header.Get("X-Autosave") != "" {
		return false
	}
	if strings.HasPrefix(r.URL.Path, "/static/") || strings.HasPrefix(r.URL.Path, "/api/") {
		return false
	}
	acc := strings.ToLower(r.Header.Get("Accept"))
	if strings.Contains(acc, "json") {
		return false
	}
	return acc == "" || strings.Contains(acc, "text/html") || strings.Contains(acc, "*/*")
}

// perekamGalat menampung respons pengendali bawaan ServeMux tanpa menulis ke klien.
type perekamGalat struct {
	header http.Header
	status int
}

func (p *perekamGalat) Header() http.Header { return p.header }
func (p *perekamGalat) WriteHeader(s int) {
	if p.status == 0 {
		p.status = s
	}
}
func (p *perekamGalat) Write(b []byte) (int, error) {
	if p.status == 0 {
		p.status = http.StatusOK
	}
	return len(b), nil
}
