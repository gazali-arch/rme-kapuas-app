package publicportal

import (
	"html/template"
	"io/fs"
	"regexp"
	"strings"
)

var svgInner = regexp.MustCompile(`(?s)<svg[^>]*>(.*)</svg>`)

// Funcs mengembalikan fungsi bantu template, termasuk `icon` yang menyisipkan SVG Lucide
// (lisensi ISC/MIT, lihat static/icons/lucide/LICENSE.txt) secara inline agar mewarisi warna teks.
func Funcs(fsys fs.FS) template.FuncMap {
	cache := map[string]template.HTML{}
	for _, e := range mustGlob(fsys, "static/icons/*/*.svg") {
		raw, err := fs.ReadFile(fsys, e)
		if err != nil {
			continue
		}
		m := svgInner.FindSubmatch(raw)
		if m == nil {
			continue
		}
		name := strings.TrimSuffix(e[strings.LastIndex(e, "/")+1:], ".svg")
		// Isi berasal dari berkas yang disematkan di biner (tepercaya), bukan masukan pengguna.
		cache[name] = template.HTML(`<svg class="icon" aria-hidden="true" focusable="false" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + strings.TrimSpace(string(m[1])) + `</svg>`) //nolint:gosec // #nosec G203 -- SVG dari berkas tersemat di biner, bukan masukan pengguna
	}
	return template.FuncMap{
		"add": func(a, b int) int { return a + b },
		"icon": func(name string) template.HTML {
			return cache[name] // nama tidak dikenal menghasilkan string kosong
		},
	}
}

func mustGlob(fsys fs.FS, pattern string) []string {
	m, err := fs.Glob(fsys, pattern)
	if err != nil {
		return nil
	}
	return m
}
