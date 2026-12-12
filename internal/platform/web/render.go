// Package web berisi perkakas HTTP bersama: render template dan middleware.
package web

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// Renderer menyimpan template yang sudah di-parse satu kali saat startup.
type Renderer struct {
	pages map[string]*template.Template
}

// NewRenderer mem-parse setiap halaman (templates/pages dan templates/thermal) bersama layout dan partial-nya.
// Nama halaman adalah nama berkas tanpa ekstensi (mis. "home"); nama di kedua folder tidak boleh sama.
func NewRenderer(fsys fs.FS, funcs template.FuncMap) (*Renderer, error) {
	partials, err := fs.Glob(fsys, "templates/partials/*.html")
	if err != nil {
		return nil, fmt.Errorf("cari partial: %w", err)
	}
	layouts, err := fs.Glob(fsys, "templates/layouts/*.html")
	if err != nil {
		return nil, fmt.Errorf("cari layout: %w", err)
	}
	pages, err := fs.Glob(fsys, "templates/pages/*.html")
	if err != nil {
		return nil, fmt.Errorf("cari halaman: %w", err)
	}
	// Template cetak thermal baku (AGENTS 5): satu jenis dokumen satu template, berversi, seragam 26 Puskesmas.
	thermal, err := fs.Glob(fsys, "templates/thermal/*.html")
	if err != nil {
		return nil, fmt.Errorf("cari template thermal: %w", err)
	}
	pages = append(pages, thermal...)
	r := &Renderer{pages: make(map[string]*template.Template, len(pages))}
	for _, p := range pages {
		files := append(append(append([]string{}, layouts...), partials...), p)
		t, err := template.New(path.Base(p)).Funcs(funcs).ParseFS(fsys, files...)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", p, err)
		}
		name := strings.TrimSuffix(path.Base(p), ".html")
		r.pages[name] = t
	}
	return r, nil
}

// Render menjalankan template bernama tmpl pada halaman page dan menulis hasilnya.
// Hasil dirender ke buffer lebih dulu agar galat tidak menghasilkan respons separuh jadi.
func (r *Renderer) Render(w http.ResponseWriter, status int, page, tmpl string, data any) error {
	t, ok := r.pages[page]
	if !ok {
		return fmt.Errorf("halaman %q tidak ditemukan", page)
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, tmpl, data); err != nil {
		return fmt.Errorf("render %s/%s: %w", page, tmpl, err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err := buf.WriteTo(w)
	if err != nil {
		return fmt.Errorf("tulis respons: %w", err)
	}
	return nil
}
