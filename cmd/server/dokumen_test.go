package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/dokumen"
)

// ujiPDFdanVerifikasiSKL: Keterangan Lahir yang sudah terbit dapat diunduh sebagai PDF ber-QR (bila Typst terpasang),
// dan QR membuka verifikasi publik dua lapis: lapis pertama tanpa nama asli, lapis kedua dengan PIN pada surat
// (AGENTS 5 dan 8B.E.3). PIN salah berulang diblokir sementara.
func ujiPDFdanVerifikasiSKL(t *testing.T, srv *httptest.Server, pr *klien, rid string) {
	t.Helper()
	_, page, _ := pr.get(t, "/rme/ranap/"+rid+"/skl/0", nil)
	no := regexp.MustCompile(`SKL/[A-Za-z0-9.\-]+/\d{4}-\d+/\d{4}`).FindString(page)
	if no == "" || !strings.Contains(page, "/rme/ranap/"+rid+"/skl/0/pdf") {
		t.Fatalf("halaman SKL tanpa nomor atau tombol PDF")
	}
	code, pdf, h := pr.do(t, pr.tahan, http.MethodGet, "/rme/ranap/"+rid+"/skl/0/pdf", nil, nil)
	if _, err := exec.LookPath("typst"); err == nil {
		if code != http.StatusOK || h.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(pdf, "%PDF") {
			t.Errorf("PDF Keterangan Lahir = %d %q (%d byte)", code, h.Get("Content-Type"), len(pdf))
		}
	} else if code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "pdf=tidak") {
		t.Errorf("tanpa Typst = %d %q, want kembali ke halaman cetak", code, h.Get("Location"))
	}
	cfg := config.Load()
	cfg.Env = "staging"
	pen := dokumen.NewPenanda(dokumen.Kunci(cfg, nil))
	kode, pin := pen.Kode(dokumen.JenisSKL, no), pen.PIN(dokumen.JenisSKL, no)
	tm := tamu(t, srv)
	code, page, _ = tm.get(t, "/public/verify-qr/"+kode, nil)
	if code != http.StatusOK || !strings.Contains(page, "Dokumen sah") || !strings.Contains(page, no) || !strings.Contains(page, "A*****") {
		t.Fatalf("verifikasi lapis pertama = %d", code)
	}
	for _, larang := range []string{"Aisyah", "Budi Contoh"} {
		if strings.Contains(page, larang) {
			t.Errorf("lapis pertama verifikasi memuat %q", larang)
		}
	}
	salah := "0000"
	if pin == salah {
		salah = "1111"
	}
	if _, page := tm.post(t, "/public/verify-qr/"+kode, url.Values{"pin": {salah}}, nil); !strings.Contains(page, "PIN tidak sesuai") || strings.Contains(page, "Budi Contoh") {
		t.Error("PIN salah tidak boleh membuka isi")
	}
	if _, page := tm.post(t, "/public/verify-qr/"+kode, url.Values{"pin": {pin}}, nil); !strings.Contains(page, "Aisyah") || !strings.Contains(page, "Budi Contoh") {
		t.Error("PIN benar harus membuka isi dokumen")
	}
	for i := 0; i < 5; i++ {
		tm.post(t, "/public/verify-qr/"+kode, url.Values{"pin": {salah}}, nil)
	}
	if _, page := tm.post(t, "/public/verify-qr/"+kode, url.Values{"pin": {pin}}, nil); !strings.Contains(page, "Terlalu banyak percobaan") {
		t.Error("setelah 5 PIN salah, percobaan berikutnya harus diblokir sementara")
	}
	if code, _, _ := tm.get(t, "/public/verify-qr/AAAAAAAAAAAAAAAAAAAAAA", nil); code != http.StatusNotFound {
		t.Errorf("kode tidak dikenal = %d, want 404", code)
	}
	if _, frag, _ := tm.get(t, "/public/cek-qr?kode="+kode, nil); !strings.Contains(frag, "Dokumen sah") || !strings.Contains(frag, "/public/verify-qr/"+kode) {
		t.Error("form Cek Keaslian Dokumen harus mengenali kode dokumen resmi")
	}
}
