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
	if !strings.Contains(page, `<section class="login-hero" aria-hidden="true"></section>`) {
		t.Error("layar login tanpa panel ilustrasi")
	}
	if strings.Contains(page, "login-kapuas.webp") {
		t.Error("ilustrasi harus lewat CSS (hanya layar lebar), bukan <img> yang ikut terunduh di HP")
	}
	// Gambar dipasang hanya di dalam @media layar lebar, supaya HP tidak mengunduhnya.
	_, css, _ := k.get(t, "/static/css/app.css", nil)
	media := strings.Index(css, "@media not all and (max-width: 768px) {\n  .login-hero { background: url(\"/static/img/login-kapuas.webp\")")
	if media < 0 {
		t.Error("gambar login tidak berada di dalam @media not all and (max-width: 768px)")
	}
	if strings.Count(css, "login-kapuas.webp") != 1 {
		t.Error("gambar login dirujuk lebih dari satu kali di CSS")
	}
	// Sapaan pindah ke panel kanan, di atas kartu masuk.
	kepala, kartu := strings.Index(page, `class="login-kepala"`), strings.Index(page, `id="login-frame"`)
	if kepala < 0 || kartu < 0 || kepala > kartu || !strings.Contains(page[kepala:kartu], "Selamat Datang") {
		t.Error("sapaan tidak berada di atas kartu masuk")
	}
	if strings.Contains(page, "login-left") {
		t.Error("panel kiri lama masih dipakai")
	}
	code, isi, h := k.get(t, "/static/img/login-kapuas.webp", nil)
	if code != http.StatusOK || h.Get("Content-Type") != "image/webp" {
		t.Fatalf("ilustrasi = %d %q, mau 200 image/webp", code, h.Get("Content-Type"))
	}
	if n := len(isi); n == 0 || n > 200*1024 {
		t.Errorf("ukuran ilustrasi %d byte, mau di bawah 200 KB", n)
	}
	// Layar Lupa kata sandi memakai tata letak yang sama.
	code, lupa, _ := k.get(t, "/login/rme/lupa-sandi", nil)
	if code != http.StatusOK || !strings.Contains(lupa, `<section class="login-hero" aria-hidden="true"></section>`) || !strings.Contains(lupa, `class="login-kepala"`) {
		t.Errorf("layar lupa sandi = %d, tanpa tata letak login baru", code)
	}
}
