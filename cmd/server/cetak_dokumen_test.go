package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/dokumen"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// typstPalsu memasang program "typst" tiruan yang menulis PDF kosong dan menyalin data.json ke berkas yang dikembalikan,
// sehingga uji dapat memeriksa data yang dikirim ke template tanpa Typst sungguhan. Harus dipanggil sebelum testServer.
func typstPalsu(t *testing.T) (dataTerakhir func() string) {
	t.Helper()
	dir := t.TempDir()
	data := filepath.Join(dir, "terakhir.json")
	bin := filepath.Join(dir, "typst")
	skrip := "#!/bin/sh\nfor a in \"$@\"; do o=\"$a\"; done\ncp data.json \"$FAKE_TYPST_DATA\"\nprintf '%%PDF-1.7 palsu' > \"$o\"\n"
	if err := os.WriteFile(bin, []byte(skrip), 0o700); err != nil { // #nosec G306 -- skrip uji sementara
		t.Fatal(err)
	}
	t.Setenv("APP_TYPST_BIN", bin)
	t.Setenv("FAKE_TYPST_DATA", data)
	return func() string {
		b, err := os.ReadFile(data) // #nosec G304 -- berkas uji sendiri
		if err != nil {
			t.Fatalf("data Typst tidak tertulis: %v", err)
		}
		return string(b)
	}
}

// selesaikanUji mendaftarkan pasien, lalu dokter1 memeriksa dan menandatangani. Mengembalikan ID kunjungan dan klien dokter.
func selesaikanUji(t *testing.T, srv *httptest.Server, pid string, dx ...string) (string, *klien) {
	t.Helper()
	vid := daftarCelah(t, srv, "pkm-mantangai", pid, url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	auto := map[string]string{"X-Autosave": "1"}
	if code, b := dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code >= 400 {
		t.Fatalf("mulai = %d %.200s", code, b)
	}
	if code, b := dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {"Demam tiga hari"}}, auto); code >= 400 {
		t.Fatalf("anamnesis = %d %.200s", code, b)
	}
	for _, k := range dx {
		if code, b := dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {k}}, nil); code != http.StatusSeeOther {
			t.Fatalf("dx %s = %d %.200s", k, code, b)
		}
	}
	if code, b := dok.post(t, "/rme/poli/"+vid+"/simpan/akhir", url.Values{"rtl": {"Pulang"}}, auto); code >= 400 {
		t.Fatalf("akhir = %d %.200s", code, b)
	}
	if code, b := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d %.300s", code, b)
	}
	return vid, dok
}

func unduhPDF(t *testing.T, k *klien, path string) (int, string, http.Header) {
	t.Helper()
	return k.do(t, k.tahan, http.MethodGet, path, nil, nil)
}

func formSakit(lama, mulai string, cantum bool) url.Values {
	f := url.Values{"lama": {lama}, "mulai": {mulai}}
	if cantum {
		f.Set("cantum", "1")
	}
	return f
}

func kodePen(t *testing.T) dokumen.Penanda {
	t.Helper()
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env = "staging"
	return dokumen.NewPenanda(dokumen.Kunci(cfg, nil))
}

// TestResumeMedisRawatJalan: resume diunduh dari pemeriksaan selesai; data lengkap bagi dokter pemeriksa dan tersamar
// bagi perawat pada kunjungan HIV; belum selesai ditolak; lintas Puskesmas 404; QR publik dua lapis tanpa isi klinis.
func TestResumeMedisRawatJalan(t *testing.T) {
	data := typstPalsu(t)
	srv := testServer(t)
	vid, dok := siapkanKunjunganHIV(t, srv, "UMUM|dr. Contoh A")

	// Belum selesai: kembali ke layar periksa dengan pesan syarat.
	if code, _, h := unduhPDF(t, dok, "/rme/poli/periksa/"+vid+"/resume"); code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "pdf=syarat") {
		t.Fatalf("resume sebelum selesai = %d %q", code, h.Get("Location"))
	}
	for i := 0; i < 2; i++ { // resep wajib berdosis dan berjumlah sebelum diselesaikan
		f := url.Values{"dosis": {"3 x 1 tablet"}, "aturan": {"Sesudah makan"}, "jumlah": {"10"}}
		if code, b := dok.post(t, "/rme/poli/"+vid+"/resep/"+strconv.Itoa(i)+"/ubah", f, nil); code != http.StatusSeeOther {
			t.Fatalf("ubah resep %d = %d %.200s", i, code, b)
		}
	}
	if code, b := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d %.300s", code, b)
	}
	_, layar, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(layar, "/rme/poli/periksa/"+vid+"/resume") {
		t.Error("layar periksa selesai tanpa tombol resume")
	}

	code, pdf, h := unduhPDF(t, dok, "/rme/poli/periksa/"+vid+"/resume")
	if code != http.StatusOK || h.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(pdf, "%PDF") || h.Get("Cache-Control") != "no-store" {
		t.Fatalf("resume dokter = %d %q", code, h.Get("Content-Type"))
	}
	lengkap := data()
	for _, want := range []string{"B20", "J06.9", "RMR/1000105214/" + vid + "/"} {
		if !strings.Contains(lengkap, want) {
			t.Errorf("resume dokter pemeriksa tanpa %q: %.400s", want, lengkap)
		}
	}

	// Perawat: penyamaran HIV.
	pr := masuk(t, srv, "perawat1")
	pr.get(t, "/rme/unit?u=pkm-mantangai", nil)
	code, _, _ = unduhPDF(t, pr, "/rme/poli/periksa/"+vid+"/resume")
	if code != http.StatusOK {
		t.Fatalf("resume perawat = %d", code)
	}
	samar := data()
	for _, larang := range []string{"B20", "HIV", kfaARVUji, "ARV", "Dolutegravir"} {
		if strings.Contains(samar, larang) {
			t.Errorf("resume perawat memuat %q: %.600s", larang, samar)
		}
	}
	if !strings.Contains(samar, "J06.9") {
		t.Error("diagnosis non-HIV harus tetap tercetak")
	}

	// Isolasi unit.
	dok.get(t, "/rme/unit?u=pkm-palingkau", nil)
	if code, _, _ := unduhPDF(t, dok, "/rme/poli/periksa/"+vid+"/resume"); code != http.StatusNotFound {
		t.Errorf("resume lintas Puskesmas = %d, want 404", code)
	}
	// Loket tidak boleh membuka pemeriksaan.
	lk := masuk(t, srv, "loket1")
	if code, _, _ := unduhPDF(t, lk, "/rme/poli/periksa/"+vid+"/resume"); code != http.StatusForbidden {
		t.Errorf("loket mengunduh resume = %d, want 403", code)
	}

	// QR publik dua lapis.
	no := regexp.MustCompile(`"no":"(RMR/[^"]+)"`).FindStringSubmatch(lengkap)
	if no == nil {
		t.Fatal("nomor resume tidak terbaca")
	}
	pen := kodePen(t)
	kode, pin := pen.Kode(dokumen.JenisResume, no[1]), pen.PIN(dokumen.JenisResume, no[1])
	tm := tamu(t, srv)
	_, page, _ := tm.get(t, "/public/verify-qr/"+kode, nil)
	if !strings.Contains(page, "Resume Medis") || !strings.Contains(page, "Dokumen sah") || strings.Contains(page, "B20") {
		t.Error("lapis pertama resume harus sah dan tanpa isi")
	}
	if _, page := tm.post(t, "/public/verify-qr/"+kode, url.Values{"pin": {pin}}, nil); strings.Contains(page, "B20") || strings.Contains(page, "J06") || strings.Contains(page, "Dolutegravir") {
		t.Error("rincian publik resume memuat data klinis")
	}
}

// TestSuratKeteranganSakit: terbit hanya oleh dokter/dokter gigi, isian divalidasi, tanpa diagnosis bawaan, diagnosis
// sensitif ditolak, terbit ulang memberi nomor sama, isolasi unit, dan QR publik dua lapis tanpa diagnosis.
func TestSuratKeteranganSakit(t *testing.T) {
	data := typstPalsu(t)
	srv := testServer(t)
	vid, dok := selesaikanUji(t, srv, "P-0009", "J06.9")
	sakit := "/rme/poli/" + vid + "/surat-sakit"
	mulai := "2000-01-01"
	_, layar, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(layar, sakit) || !strings.Contains(layar, `name="lama"`) {
		t.Fatal("dokter tanpa formulir surat sakit di layar periksa")
	}

	pr := masuk(t, srv, "perawat1")
	pr.get(t, "/rme/unit?u=pkm-mantangai", nil)
	_, layarPr, _ := pr.get(t, "/rme/poli/periksa/"+vid, nil)
	if strings.Contains(layarPr, sakit) {
		t.Error("perawat melihat formulir surat sakit")
	}
	if code, _ := pr.post(t, sakit, formSakit("2", mulai, false), nil); code != http.StatusForbidden {
		t.Errorf("perawat menerbitkan surat sakit = %d, want 403", code)
	}
	bd := masuk(t, srv, "bidan1")
	bd.get(t, "/rme/unit?u=pkm-mantangai", nil)
	if code, _ := bd.post(t, sakit, formSakit("2", mulai, false), nil); code != http.StatusForbidden {
		t.Errorf("bidan menerbitkan surat sakit = %d, want 403", code)
	}
	lk := masuk(t, srv, "loket1")
	if code, _ := lk.post(t, sakit, formSakit("2", mulai, false), nil); code != http.StatusForbidden {
		t.Errorf("loket menerbitkan surat sakit = %d, want 403", code)
	}

	hariIni := hariKunjunganUji(t, dok, vid)
	for nama, f := range map[string]url.Values{
		"lama 0": formSakit("0", hariIni, false), "lama 15": formSakit("15", hariIni, false), "lama pecahan": formSakit("1.5", hariIni, false),
		"lama negatif": formSakit("-2", hariIni, false), "mulai lampau": formSakit("2", "2000-01-01", false), "mulai kosong": formSakit("2", "", false),
	} {
		if code, b := dok.post(t, sakit, f, nil); code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d, want 422: %.200s", nama, code, b)
		}
	}

	code, pdf, h := unduhPDFPost(t, dok, sakit, formSakit("3", hariIni, false))
	if code != http.StatusOK || !strings.HasPrefix(pdf, "%PDF") || h.Get("Content-Type") != "application/pdf" {
		t.Fatalf("terbit surat sakit = %d %q", code, h.Get("Content-Type"))
	}
	d1 := data()
	no := regexp.MustCompile(`"no":"(SKI/1000105214/0001/\d{4})"`).FindStringSubmatch(d1)
	if no == nil {
		t.Fatalf("nomor surat sakit pertama tidak sesuai: %.300s", d1)
	}
	for _, larang := range []string{"J06", "ISPA", "Demam"} {
		if strings.Contains(d1, larang) {
			t.Errorf("surat sakit tanpa centang memuat %q", larang)
		}
	}
	if !strings.Contains(d1, `"lama":"3"`) {
		t.Errorf("lama istirahat tidak tercetak: %.300s", d1)
	}

	// Terbit ulang (isian lain, dokter yang sama): nomor dan lama sama.
	if code, _, _ := unduhPDFPost(t, dok, sakit, formSakit("10", hariIni, true)); code != http.StatusOK {
		t.Fatalf("terbit ulang = %d", code)
	}
	if d2 := data(); !strings.Contains(d2, no[1]) || !strings.Contains(d2, `"lama":"3"`) || strings.Contains(d2, "J06") {
		t.Errorf("terbit ulang berubah: %.300s", d2)
	}

	// Isolasi unit.
	dok.get(t, "/rme/unit?u=pkm-palingkau", nil)
	if code, _ := dok.post(t, sakit, formSakit("3", hariIni, false), nil); code != http.StatusNotFound {
		t.Errorf("surat sakit lintas Puskesmas = %d, want 404", code)
	}
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)

	// QR publik.
	pen := kodePen(t)
	kode, pin := pen.Kode(dokumen.JenisSuratSakit, no[1]), pen.PIN(dokumen.JenisSuratSakit, no[1])
	tm := tamu(t, srv)
	_, page, _ := tm.get(t, "/public/verify-qr/"+kode, nil)
	if !strings.Contains(page, "Surat Keterangan Sakit") || !strings.Contains(page, "Dokumen sah") || !strings.Contains(page, no[1]) {
		t.Error("lapis pertama surat sakit harus sah dan bernomor")
	}
	for _, larang := range []string{"Marlina", "J06", "ISPA", "istirahat"} {
		if strings.Contains(page, larang) {
			t.Errorf("lapis pertama memuat %q", larang)
		}
	}
	_, page = tm.post(t, "/public/verify-qr/"+kode, url.Values{"pin": {pin}}, nil)
	if !strings.Contains(page, "Lama istirahat") || strings.Contains(page, "J06") || strings.Contains(page, "ISPA") {
		t.Error("rincian publik surat sakit: harus memuat lama istirahat dan tanpa diagnosis")
	}

	// Jejak audit: PRINT_CERT dengan nomor dokumen dan ID kunjungan, tanpa isi klinis.
	adm := masuk(t, srv, "admin1")
	adm.get(t, "/rme/unit?u=pkm-mantangai", nil)
	_, jejak, _ := adm.get(t, "/rme/admin/jejak", nil)
	ada := false
	for _, b := range uraiJejak(t, jejak) {
		if strings.HasPrefix(b.aksi, "PRINT_CERT PDF Surat Keterangan Sakit") {
			ada = true
			if b.target != vid || !strings.Contains(b.aksi, no[1]) {
				t.Errorf("jejak PRINT_CERT = %+v", b)
			}
			for _, larang := range []string{"J06", "ISPA", "Demam", "lama"} {
				if strings.Contains(b.aksi+b.target, larang) {
					t.Errorf("jejak memuat isi %q: %+v", larang, b)
				}
			}
		}
	}
	if !ada {
		t.Error("PRINT_CERT surat sakit tidak tercatat")
	}
}

// TestSuratSakitDiagnosisSensitifDitolak: centang diagnosis pada kunjungan HIV, TB, atau jiwa berat ditolak tanpa
// memakai nomor; tanpa centang tetap terbit dan tanpa diagnosis. Dengan centang pada kunjungan biasa, diagnosis tercetak.
func TestSuratSakitDiagnosisSensitifDitolak(t *testing.T) {
	data := typstPalsu(t)
	srv := testServer(t)
	vidHIV, dok := selesaikanUji(t, srv, "P-0008", "J06.9", dxHIVUji)
	hari := hariKunjunganUji(t, dok, vidHIV)
	sakit := "/rme/poli/" + vidHIV + "/surat-sakit"
	if code, b := dok.post(t, sakit, formSakit("2", hari, true), nil); code != http.StatusUnprocessableEntity || !strings.Contains(b, "tidak boleh dicantumkan") {
		t.Fatalf("centang diagnosis pada kunjungan HIV = %d %.200s", code, b)
	}
	if code, _, _ := unduhPDFPost(t, dok, sakit, formSakit("2", hari, false)); code != http.StatusOK {
		t.Fatalf("surat tanpa diagnosis pada kunjungan HIV = %d", code)
	}
	d := data()
	if !strings.Contains(d, "SKI/1000105214/0001/") {
		t.Errorf("penolakan memakai nomor? %.300s", d)
	}
	for _, larang := range []string{"B20", "HIV", "J06"} {
		if strings.Contains(d, larang) {
			t.Errorf("surat sakit kunjungan HIV memuat %q", larang)
		}
	}

	vidTB, dok2 := selesaikanUji(t, srv, "P-0009", "A15.0")
	if code, _ := dok2.post(t, "/rme/poli/"+vidTB+"/surat-sakit", formSakit("2", hariKunjunganUji(t, dok2, vidTB), true), nil); code != http.StatusUnprocessableEntity {
		t.Errorf("centang diagnosis TB = %d, want 422", code)
	}

	vidOk, dok3 := selesaikanUji(t, srv, "P-0007", "J06.9")
	if code, _, _ := unduhPDFPost(t, dok3, "/rme/poli/"+vidOk+"/surat-sakit", formSakit("2", hariKunjunganUji(t, dok3, vidOk), true)); code != http.StatusOK {
		t.Fatalf("surat dengan diagnosis tidak sensitif = %d", code)
	}
	d = data()
	if !strings.Contains(d, "J06.9") || !strings.Contains(d, "SKI/1000105214/0002/") {
		t.Errorf("diagnosis permintaan pasien tidak tercetak atau nomor tidak berurutan: %.400s", d)
	}
}

// TestSuratSakitTanpaTypstTidakMemakaiNomor: tanpa Typst jawabannya pdf=tidak dan nomor belum terpakai.
func TestSuratSakitTanpaTypstTidakMemakaiNomor(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("APP_TYPST_BIN", "")
	srv := testServer(t)
	vid, dok := selesaikanUji(t, srv, "P-0009", "J06.9")
	hari := hariKunjunganUji(t, dok, vid)
	code, _, h := dok.do(t, dok.tahan, http.MethodPost, "/rme/poli/"+vid+"/surat-sakit", formSakit("2", hari, false), nil)
	if code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "pdf=tidak") {
		t.Fatalf("tanpa Typst = %d %q", code, h.Get("Location"))
	}
	if code, _, h := unduhPDF(t, dok, "/rme/poli/periksa/"+vid+"/resume"); code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "pdf=tidak") {
		t.Errorf("resume tanpa Typst = %d %q", code, h.Get("Location"))
	}
}

// TestKuitansiPDF: kuitansi dari pembayaran LUNAS bernomor sama dengan kuitansi HTML, memuat rincian dan total rupiah,
// tanpa diagnosis; loket lain 404; peran klinis 403; belum bayar 404; QR publik tanpa rincian tarif.
func TestKuitansiPDF(t *testing.T) {
	data := typstPalsu(t)
	srv := testServer(t)
	vid, dok := selesaikanUji(t, srv, "P-0009", "J06.9")
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)
	pdfPath := "/rme/loket/kuitansi/" + vid + "/pdf"
	if code, _, _ := unduhPDF(t, lk, pdfPath); code != http.StatusNotFound {
		t.Errorf("kuitansi sebelum bayar = %d, want 404", code)
	}
	if code, b := lk.post(t, "/rme/loket/kasir/"+vid+"/item", url.Values{"kode": {"A.3"}, "qty": {"1"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("tambah rincian = %d %.200s", code, b)
	}
	if code, b := lk.post(t, "/rme/loket/kasir/"+vid+"/bayar", url.Values{"metode": {"Tunai"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("bayar = %d %.200s", code, b)
	}
	_, html, _ := lk.get(t, "/rme/loket/kuitansi/"+vid, nil)
	noHTML := regexp.MustCompile(`KW/MANTANGAI/\d{4}/\d{2}/\d{4}`).FindString(html)
	if noHTML == "" || !strings.Contains(html, pdfPath) {
		t.Fatalf("kuitansi HTML tanpa nomor atau tombol PDF")
	}
	code, pdf, h := unduhPDF(t, lk, pdfPath)
	if code != http.StatusOK || !strings.HasPrefix(pdf, "%PDF") || h.Get("Content-Type") != "application/pdf" {
		t.Fatalf("PDF kuitansi = %d", code)
	}
	d := data()
	if !strings.Contains(d, `"no":"`+noHTML+`"`) || !regexp.MustCompile(`"total":"Rp [0-9.]+"`).MatchString(d) || !strings.Contains(d, `"baris":[{`) {
		t.Errorf("data kuitansi: %.500s", d)
	}
	for _, larang := range []string{"J06", "ISPA", "Demam", "keluhan"} {
		if strings.Contains(d, larang) {
			t.Errorf("kuitansi memuat %q", larang)
		}
	}
	if strings.Contains(d, "e+") || regexp.MustCompile(`\d\.\d+e`).MatchString(d) {
		t.Error("angka kuitansi tidak boleh pecahan")
	}
	if code, _, _ := unduhPDF(t, dok, pdfPath); code != http.StatusForbidden {
		t.Errorf("dokter mengunduh kuitansi = %d, want 403", code)
	}
	lk.get(t, "/rme/unit?u=pkm-palingkau", nil)
	if code, _, _ := unduhPDF(t, lk, pdfPath); code != http.StatusNotFound {
		t.Errorf("kuitansi lintas Puskesmas = %d, want 404", code)
	}

	pen := kodePen(t)
	kode, pin := pen.Kode(dokumen.JenisKuitansi, noHTML), pen.PIN(dokumen.JenisKuitansi, noHTML)
	tm := tamu(t, srv)
	_, page, _ := tm.get(t, "/public/verify-qr/"+kode, nil)
	if !strings.Contains(page, "Kuitansi") || !strings.Contains(page, "Dokumen sah") || strings.Contains(page, "Rp ") {
		t.Error("lapis pertama kuitansi harus sah dan tanpa rincian uang")
	}
	_, page = tm.post(t, "/public/verify-qr/"+kode, url.Values{"pin": {pin}}, nil)
	if !strings.Contains(page, "Total") || strings.Contains(page, "J06") {
		t.Error("rincian publik kuitansi: total ada, diagnosis tidak")
	}

	// Audit tanpa isi.
	adm := masuk(t, srv, "admin1")
	adm.get(t, "/rme/unit?u=pkm-mantangai", nil)
	_, jejak, _ := adm.get(t, "/rme/admin/jejak", nil)
	ada := false
	for _, b := range uraiJejak(t, jejak) {
		if strings.HasPrefix(b.aksi, "PRINT_CERT PDF Kuitansi") {
			ada = true
			if b.target != vid || strings.Contains(b.aksi, "Rp") {
				t.Errorf("jejak kuitansi = %+v", b)
			}
		}
	}
	if !ada {
		t.Error("PRINT_CERT kuitansi tidak tercatat")
	}
}

// hariKunjunganUji membaca tanggal mulai bawaan formulir surat sakit (tanggal kunjungan WIB), supaya uji stabil di
// sekitar tengah malam.
func hariKunjunganUji(t *testing.T, dok *klien, vid string) string {
	t.Helper()
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	m := regexp.MustCompile(`name="mulai"[^>]*value="(\d{4}-\d{2}-\d{2})"`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("formulir surat sakit tanpa tanggal mulai bawaan")
	}
	return m[1]
}

func unduhPDFPost(t *testing.T, k *klien, path string, f url.Values) (int, string, http.Header) {
	t.Helper()
	return k.do(t, k.tahan, http.MethodPost, path, f, nil)
}
