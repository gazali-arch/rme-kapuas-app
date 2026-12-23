package main

import (
	"net/http"
	"strings"
	"testing"
)

// TestLoginIlustrasiKapuas: layar login memuat ilustrasi Kapuas dengan dimensi tetap (tanpa geser tata letak),
// berkasnya dilayani sebagai WebP dari /static, dan ukurannya tetap ringan untuk sinyal lemah.
func TestLoginIlustrasiKapuas(t *testing.T) {
	srv := testServer(t)
	k := tamu(t, srv)
	code, page, _ := k.get(t, "/login/rme", nil)
	if code != http.StatusOK {
		t.Fatalf("login = %d", code)
	}
	if !strings.Contains(page, `class="hero-img" src="/static/img/login-kapuas.webp" width="960" height="540"`) {
		t.Error("layar login tanpa ilustrasi berdimensi tetap")
	}
	code, isi, h := k.get(t, "/static/img/login-kapuas.webp", nil)
	if code != http.StatusOK || h.Get("Content-Type") != "image/webp" {
		t.Fatalf("ilustrasi = %d %q, mau 200 image/webp", code, h.Get("Content-Type"))
	}
	if n := len(isi); n == 0 || n > 120*1024 {
		t.Errorf("ukuran ilustrasi %d byte, mau di bawah 120 KB", n)
	}
}
