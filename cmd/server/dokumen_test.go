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
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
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
	t.Setenv("APP_ENV", "staging")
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

// ujiPDFdanVerifikasiLab: hasil laboratorium tervalidasi dapat diunduh sebagai PDF ber-QR, dan verifikasi QR publik
// lapis pertama tidak memuat nama asli maupun nilai hasil; lapis kedua (PIN) memuat hasil.
func ujiPDFdanVerifikasiLab(t *testing.T, srv *httptest.Server, l *klien, vid string) {
	t.Helper()
	_, page, _ := l.get(t, "/rme/lab/"+vid, nil)
	no := regexp.MustCompile(`LAB/[A-Za-z0-9.\-]+/V-\d+/\d{4}`).FindString(page)
	if no == "" || !strings.Contains(page, "/rme/lab/"+vid+"/pdf") {
		t.Fatal("halaman hasil lab tervalidasi tanpa nomor dokumen atau tombol PDF")
	}
	code, pdf, h := l.do(t, l.tahan, http.MethodGet, "/rme/lab/"+vid+"/pdf", nil, nil)
	if _, err := exec.LookPath("typst"); err == nil {
		if code != http.StatusOK || h.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(pdf, "%PDF") {
			t.Errorf("PDF hasil lab = %d %q (%d byte)", code, h.Get("Content-Type"), len(pdf))
		}
	} else if code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "pdf=tidak") {
		t.Errorf("PDF hasil lab tanpa Typst = %d %q", code, h.Get("Location"))
	}
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env = "staging"
	pen := dokumen.NewPenanda(dokumen.Kunci(cfg, nil))
	kode, pin := pen.Kode(dokumen.JenisLab, no), pen.PIN(dokumen.JenisLab, no)
	tm := tamu(t, srv)
	code, page, _ = tm.get(t, "/public/verify-qr/"+kode, nil)
	if code != http.StatusOK || !strings.Contains(page, "Hasil Laboratorium") || !strings.Contains(page, no) || !strings.Contains(page, "P***** D****") {
		t.Fatalf("verifikasi hasil lab lapis pertama = %d", code)
	}
	for _, larang := range []string{"Paulus", "Glukosa sewaktu", "Kritis"} {
		if strings.Contains(page, larang) {
			t.Errorf("lapis pertama verifikasi hasil lab memuat %q", larang)
		}
	}
	if _, page := tm.post(t, "/public/verify-qr/"+kode, url.Values{"pin": {pin}}, nil); !strings.Contains(page, "Paulus Dummy") || !strings.Contains(page, "Glukosa sewaktu") || !strings.Contains(page, "Kritis rendah") {
		t.Error("PIN benar harus membuka hasil laboratorium")
	}
	if code, _, _ := masuk(t, srv, "loket1").get(t, "/rme/lab/"+vid+"/pdf", nil); code != http.StatusForbidden {
		t.Errorf("loket mengunduh PDF hasil lab = %d, want 403", code)
	}
}

// TestSuratKeteranganSehat: CKG dewasa normal yang diselesaikan dan ditandatangani dokter dapat diunduh sebagai Surat
// Keterangan Sehat ber-QR (KMK 84/2026), dan QR membuka verifikasi dua lapis.
func TestSuratKeteranganSehat(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0005", url.Values{
		"poli": {"SEHAT|Ns. Contoh E"}, "penjamin": {"UMUM"}, "jenis": {"CKG"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar CKG gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	isian := url.Values{"tb": {"158"}, "bb": {"52"}, "lp": {"72"}, "td_sis": {"115"}, "td_dia": {"75"}, "gds": {"100"}, "hb": {"13,1"},
		"mata": {"Normal"}, "telinga": {"Normal"}, "gigi": {"Normal"}, "kulit": {"Normal"}}
	if code, body := dok.post(t, "/rme/poli/"+vid+"/simpan/ckg", isian, map[string]string{"X-Autosave": "1"}); code != http.StatusOK {
		t.Fatalf("simpan CKG = %d: %s", code, body)
	}
	if code, _, h := dok.do(t, dok.tahan, http.MethodGet, "/rme/poli/periksa/"+vid+"/surat-sehat", nil, nil); code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "pdf=syarat") {
		t.Errorf("surat sehat sebelum CKG selesai = %d %q", code, h.Get("Location"))
	}
	if code, page := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai CKG = %d: %.300s", code, page)
	}
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "/rme/poli/periksa/"+vid+"/surat-sehat") {
		t.Fatal("CKG normal yang ditandatangani dokter harus menawarkan Surat Keterangan Sehat")
	}
	code, pdf, hh := dok.do(t, dok.tahan, http.MethodGet, "/rme/poli/periksa/"+vid+"/surat-sehat", nil, nil)
	if _, err := exec.LookPath("typst"); err == nil {
		if code != http.StatusOK || hh.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(pdf, "%PDF") {
			t.Errorf("PDF surat sehat = %d %q", code, hh.Get("Content-Type"))
		}
	} else if code != http.StatusSeeOther || !strings.Contains(hh.Get("Location"), "pdf=tidak") {
		t.Errorf("surat sehat tanpa Typst = %d %q", code, hh.Get("Location"))
	}
	no := regexp.MustCompile(`SKS/[A-Za-z0-9.\-]+/V-\d+/\d{4}`).FindString(page)
	if no == "" {
		t.Fatal("layar CKG tanpa nomor Surat Keterangan Sehat")
	}
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env = "staging"
	pen := dokumen.NewPenanda(dokumen.Kunci(cfg, nil))
	kode, pin := pen.Kode(dokumen.JenisSKS, no), pen.PIN(dokumen.JenisSKS, no)
	tm := tamu(t, srv)
	_, page, _ = tm.get(t, "/public/verify-qr/"+kode, nil)
	if !strings.Contains(page, "Surat Keterangan Sehat") || !strings.Contains(page, "Dokumen sah") || strings.Contains(page, "Dewi") {
		t.Error("lapis pertama surat sehat harus sah dan tanpa nama asli")
	}
	if _, page := tm.post(t, "/public/verify-qr/"+kode, url.Values{"pin": {pin}}, nil); !strings.Contains(page, "Dewi Lestari Dummy") || !strings.Contains(page, "Sehat") {
		t.Error("PIN benar harus membuka isi surat sehat")
	}
	if code, _, _ := masuk(t, srv, "loket1").get(t, "/rme/poli/periksa/"+vid+"/surat-sehat", nil); code != http.StatusForbidden {
		t.Errorf("loket mengunduh surat sehat = %d, want 403", code)
	}
}

// TestSuratRujukan: pemeriksaan Poli Umum dengan tindak lanjut Rujuk ke FKRTL yang ditandatangani dokter dapat diunduh
// sebagai Surat Rujukan ber-QR (susunan lembar PCare); verifikasi publik tidak memuat diagnosis.
func TestSuratRujukan(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0009", url.Values{
		"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"BPJS"}, "setuju": {"PASIEN_TERTULIS"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	dok := masuk(t, srv, "dokter1")
	auto := map[string]string{"X-Autosave": "1"}
	for _, l := range []struct {
		path string
		form url.Values
		hdr  map[string]string
	}{
		{"/rme/poli/" + vid + "/mulai", nil, nil},
		{"/rme/poli/" + vid + "/simpan/anamnesis", url.Values{"keluhan_utama": {"Nyeri dada kiri sejak pagi"}}, auto},
		{"/rme/poli/" + vid + "/dx", url.Values{"kode": {"E11.8"}}, nil},
		{"/rme/poli/" + vid + "/simpan/akhir", url.Values{"rtl": {"Rujuk ke FKRTL"}, "tujuan_rujuk": {"Poli Penyakit Dalam RSUD dr. H. Soemarno Sosroatmodjo"}, "prognosis": {"Baik"}}, auto},
	} {
		if code, body := dok.post(t, l.path, l.form, l.hdr); code >= 400 {
			t.Fatalf("POST %s = %d: %.300s", l.path, code, body)
		}
	}
	if code, _, h := dok.do(t, dok.tahan, http.MethodGet, "/rme/poli/periksa/"+vid+"/surat-rujukan", nil, nil); code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "pdf=syarat") {
		t.Errorf("surat rujukan sebelum selesai = %d %q", code, h.Get("Location"))
	}
	if code, body := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d: %.300s", code, body)
	}
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	no := regexp.MustCompile(`RJK/[A-Za-z0-9.\-]+/V-\d+/\d{4}`).FindString(page)
	if no == "" || !strings.Contains(page, "/rme/poli/periksa/"+vid+"/surat-rujukan") {
		t.Fatal("pemeriksaan rujuk ke FKRTL yang ditandatangani dokter harus menawarkan Surat Rujukan")
	}
	code, pdf, hh := dok.do(t, dok.tahan, http.MethodGet, "/rme/poli/periksa/"+vid+"/surat-rujukan", nil, nil)
	if _, err := exec.LookPath("typst"); err == nil {
		if code != http.StatusOK || hh.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(pdf, "%PDF") {
			t.Errorf("PDF surat rujukan = %d %q", code, hh.Get("Content-Type"))
		}
	} else if code != http.StatusSeeOther || !strings.Contains(hh.Get("Location"), "pdf=tidak") {
		t.Errorf("surat rujukan tanpa Typst = %d %q", code, hh.Get("Location"))
	}
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env = "staging"
	pen := dokumen.NewPenanda(dokumen.Kunci(cfg, nil))
	kode, pin := pen.Kode(dokumen.JenisRujukan, no), pen.PIN(dokumen.JenisRujukan, no)
	tm := tamu(t, srv)
	_, page, _ = tm.get(t, "/public/verify-qr/"+kode, nil)
	if !strings.Contains(page, "Surat Rujukan") || !strings.Contains(page, "Dokumen sah") || strings.Contains(page, "Marlina Dummy") {
		t.Error("lapis pertama surat rujukan harus sah dan tanpa nama asli")
	}
	_, page = tm.post(t, "/public/verify-qr/"+kode, url.Values{"pin": {pin}}, nil)
	if !strings.Contains(page, "Marlina Dummy") || !strings.Contains(page, "Poli Penyakit Dalam") {
		t.Error("PIN benar harus membuka isi surat rujukan")
	}
	for _, larang := range []string{"E11", "diabetes", "Diabetes"} {
		if strings.Contains(page, larang) {
			t.Errorf("verifikasi publik surat rujukan memuat diagnosis %q", larang)
		}
	}
}
