package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestGalatBawaanMuxTampilSebagaiHalamanIndonesia(t *testing.T) {
	k := masuk(t, testServer(t), "dokter1")

	kode, body, h := k.get(t, "/rme/poli/rm-lintas", map[string]string{"Accept": "text/html"})
	if kode != http.StatusMethodNotAllowed {
		t.Fatalf("405 diharapkan, dapat %d", kode)
	}
	if h.Get("Allow") == "" {
		t.Error("header Allow hilang")
	}
	if !strings.Contains(h.Get("Content-Type"), "text/html") || strings.Contains(body, "Method Not Allowed") || !strings.Contains(body, "card empty") {
		t.Errorf("405 bukan halaman ramah: %q", body)
	}

	kode, body, h = k.get(t, "/rme/halaman-tak-ada", map[string]string{"Accept": "text/html"})
	if kode != http.StatusNotFound || !strings.Contains(h.Get("Content-Type"), "text/html") ||
		strings.Contains(body, "404 page not found") || !strings.Contains(body, "Halaman tidak ditemukan") {
		t.Errorf("404 bukan halaman ramah: %d %q", kode, body)
	}
	// Tanpa header Accept eksplisit (mis. curl) juga ramah.
	if _, body, _ = k.get(t, "/rme/halaman-tak-ada", nil); strings.Contains(body, "404 page not found") {
		t.Errorf("404 tanpa Accept masih mentah: %q", body)
	}
}

func TestGalatTidakMenyentuhJSONFragmenDanHandlerSendiri(t *testing.T) {
	k := masuk(t, testServer(t), "dokter1")
	for _, hd := range []map[string]string{{"Accept": "application/json"}, {"HX-Request": "true"}, {"X-Fragment": "1"}} {
		if kode, body, _ := k.get(t, "/rme/halaman-tak-ada", hd); kode != http.StatusNotFound || !strings.Contains(body, "404 page not found") {
			t.Errorf("%v harus tetap mentah: %d %q", hd, kode, body)
		}
	}
	// 404 tulisan handler sendiri tidak diganti.
	if kode, body, _ := k.get(t, "/rme/poli/periksa/V-9999", nil); kode != http.StatusNotFound || strings.Contains(body, "Halaman tidak dapat") {
		t.Errorf("404 handler diganti: %d", kode)
	}
	// Aset statis: 404 tetap mentah, aset yang ada tetap terlayani.
	if kode, body, _ := k.get(t, "/static/tidak-ada.css", nil); kode != http.StatusNotFound || strings.Contains(body, "card empty") {
		t.Errorf("static 404 = %d %q", kode, body)
	}
	if kode, _, _ := k.get(t, "/static/css/app.css", nil); kode != http.StatusOK {
		t.Errorf("app.css = %d", kode)
	}
}
