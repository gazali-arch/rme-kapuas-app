package main

import (
	"bytes"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/dokumen"
)

var reNomorKWR = regexp.MustCompile(`KWR/MANTANGAI/\d{4}/\d{2}/\d{4}`)

// bayarRanapUji membuka detail tagihan, membayar Tunai, dan mengembalikan nomor kuitansi dan halaman detail.
func bayarRanapUji(t *testing.T, ks *klien, rid string) (string, string) {
	t.Helper()
	dasar := "/rme/loket/kasir/ranap/" + rid
	_, body, _ := ks.get(t, dasar, nil)
	if code, b := ks.post(t, dasar+"/bayar", url.Values{"versi": {versiTagihan(t, body)}, "metode": {"Tunai"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("bayar = %d: %.200s", code, b)
	}
	_, body, _ = ks.get(t, dasar, nil)
	no := reNomorKWR.FindString(body)
	if no == "" {
		t.Fatalf("nomor KWR tidak tampil setelah bayar: %.300s", body)
	}
	return no, body
}

// TestKWRAlurHTTP: bayar -> KWR terdaftar atomik (nama tersamar) dan PDF terbit; verifikasi publik sah dengan rincian setelah PIN;
// batal -> DIBATALKAN (alasan baku), PDF 404, PIN tidak membuka rincian; bayar ulang -> nomor lama tetap DIBATALKAN tanpa rincian
// tagihan baru, nomor baru sah.
func TestKWRAlurHTTP(t *testing.T) {
	data := typstPalsu(t)
	reg := pasangRegistri(t)
	srv := testServer(t)
	rid, namaObat := rawatInapPulangUji(t, srv)
	pulangkanUji(t, srv, rid)
	ks := masuk(t, srv, "loket1")
	ks.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dasar, pdf := "/rme/loket/kasir/ranap/"+rid, "/rme/loket/kuitansi/ranap/"+rid+"/pdf"
	pen := kodePen(t)

	if code, _, _ := unduhPDF(t, ks, pdf); code != http.StatusNotFound {
		t.Errorf("PDF sebelum lunas = %d, want 404", code)
	}
	no1, body := bayarRanapUji(t, ks, rid)
	if !strings.Contains(body, pdf) || !strings.Contains(body, "Batalkan kuitansi") {
		t.Error("detail LUNAS harus menautkan PDF dan menawarkan pembatalan pada hari yang sama")
	}
	if n := reg.jumlah(); n != 1 {
		t.Fatalf("registri memuat %d baris sesudah bayar (harus satu, tanpa cetak PDF)", n)
	}
	kode1, pin1 := pen.Kode(dokumen.JenisKuitansiRanap, no1), pen.PIN(dokumen.JenisKuitansiRanap, no1)
	if row := reg.ambil(t, kode1); row.Jenis != dokumen.JenisKuitansiRanap || row.Unit != "pkm-mantangai" || row.Status != dokumen.StatusSah || !strings.Contains(row.Info.NamaSamar, "*") ||
		strings.Contains(row.Info.NamaSamar, "Lestari") || row.Info.Nomor != no1 {
		t.Errorf("baris registri = %+v", row)
	}

	code, pdfBody, h := unduhPDF(t, ks, pdf)
	if code != http.StatusOK || !strings.HasPrefix(pdfBody, "%PDF") || h.Get("Content-Type") != "application/pdf" {
		t.Fatalf("PDF = %d", code)
	}
	d := data()
	for _, ada := range []string{`"no":"` + no1 + `"`, "Dewi Lestari Dummy", `"no_rm"`, `"layanan":"Rawat Inap"`, `"dirawat"`, `"baris":[{`} {
		if !strings.Contains(d, ada) {
			t.Errorf("data PDF tanpa %s: %.400s", ada, d)
		}
	}
	for _, larang := range []string{"A09", "Diare", "Rehidrasi", "Keluhan berkurang", "Diare akut", "Cek alergi", "500 mg", namaObat, "diagnosis"} {
		if strings.Contains(d, larang) {
			t.Errorf("data PDF memuat isi klinis %q", larang)
		}
	}
	if reg.jumlah() != 1 {
		t.Errorf("cetak PDF menggandakan baris registri: %d", reg.jumlah())
	}

	tm := tamu(t, srv)
	_, page, _ := tm.get(t, "/public/verify-qr/"+kode1, nil)
	if !strings.Contains(page, "Dokumen sah") || strings.Contains(page, "Dewi Lestari") {
		t.Error("lapis pertama: sah, nama tersamar")
	}
	if _, page = tm.post(t, "/public/verify-qr/"+kode1, url.Values{"pin": {pin1}}, nil); !strings.Contains(page, "Dewi Lestari Dummy") || !strings.Contains(page, "Total") {
		t.Errorf("rincian setelah PIN tidak tampil: %.300s", page)
	}

	// Pembatalan: validasi, lalu berhasil.
	_, body, _ = ks.get(t, dasar, nil)
	versi := versiTagihan(t, body)
	alasan := "Kasir salah memilih rincian tarif Budi Santoso"
	for nama, f := range map[string]url.Values{
		"alasan pendek":    {"versi": {versi}, "alasan": {"salah"}, "konfirmasi": {"ya"}},
		"tanpa konfirmasi": {"versi": {versi}, "alasan": {alasan}},
		"versi usang":      {"versi": {"1"}, "alasan": {alasan}, "konfirmasi": {"ya"}},
	} {
		want := http.StatusUnprocessableEntity
		if nama == "versi usang" {
			want = http.StatusConflict
		}
		if code, _ := ks.post(t, dasar+"/batal", f, nil); code != want {
			t.Errorf("batal (%s) = %d, want %d", nama, code, want)
		}
	}
	if code, b := ks.post(t, dasar+"/batal", url.Values{"versi": {versi}, "alasan": {alasan}, "konfirmasi": {"ya"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("batal = %d: %.200s", code, b)
	}
	if row := reg.ambil(t, kode1); row.Status != dokumen.StatusDibatalkan || row.Alasan != dokumen.AlasanKuitansiBatal || strings.Contains(row.Alasan, "Budi") {
		t.Errorf("registri setelah batal = %+v", row)
	}
	if code, _, _ := unduhPDF(t, ks, pdf); code != http.StatusNotFound {
		t.Errorf("PDF setelah batal = %d, want 404", code)
	}
	_, page, _ = ks.get(t, dasar+"?ok=batal", nil)
	if !strings.Contains(page, "Riwayat kuitansi dibatalkan") || !strings.Contains(page, no1) || !strings.Contains(page, "Belum dibayar") {
		t.Error("detail setelah batal: riwayat batal, nomor lama, dan status belum dibayar harus tampil")
	}
	code, page, _ = tm.get(t, "/public/verify-qr/"+kode1, nil)
	if code != http.StatusOK || !strings.Contains(page, "Dokumen dibatalkan") || strings.Contains(page, "Dokumen sah") {
		t.Errorf("verifikasi KWR batal = %d: %.300s", code, page)
	}
	if _, page = tm.post(t, "/public/verify-qr/"+kode1, url.Values{"pin": {pin1}}, nil); strings.Contains(page, "Dewi Lestari Dummy") || strings.Contains(page, "Total") {
		t.Errorf("PIN membuka rincian KWR yang dibatalkan: %.300s", page)
	}

	// Revisi dan bayar ulang.
	_, body, _ = ks.get(t, dasar, nil)
	if code, b := ks.post(t, dasar+"/item", url.Values{"versi": {versiTagihan(t, body)}, "kode": {"E.7"}, "qty": {"1"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("revisi = %d: %.200s", code, b)
	}
	no2, _ := bayarRanapUji(t, ks, rid)
	if no2 == no1 || !strings.HasSuffix(no2, "0002") {
		t.Fatalf("nomor bayar ulang = %s (lama %s), want berakhiran 0002", no2, no1)
	}
	kode2, pin2 := pen.Kode(dokumen.JenisKuitansiRanap, no2), pen.PIN(dokumen.JenisKuitansiRanap, no2)
	_, page, _ = tm.get(t, "/public/verify-qr/"+kode1, nil)
	if !strings.Contains(page, "Dokumen dibatalkan") {
		t.Error("nomor lama harus tetap DIBATALKAN setelah bayar ulang (bukan 404 atau 500)")
	}
	if _, page = tm.post(t, "/public/verify-qr/"+kode1, url.Values{"pin": {pin1}}, nil); strings.Contains(page, "Dewi Lestari Dummy") || strings.Contains(page, "Total") {
		t.Errorf("nomor lama membuka rincian tagihan baru: %.300s", page)
	}
	if _, page, _ = tm.get(t, "/public/verify-qr/"+kode2, nil); !strings.Contains(page, "Dokumen sah") {
		t.Error("nomor baru harus sah")
	}
	if _, page = tm.post(t, "/public/verify-qr/"+kode2, url.Values{"pin": {pin2}}, nil); !strings.Contains(page, "Total") || !strings.Contains(page, "Dewi Lestari Dummy") {
		t.Errorf("rincian nomor baru tidak tampil: %.300s", page)
	}
	if code, _, _ := unduhPDF(t, ks, pdf); code != http.StatusOK || !strings.Contains(data(), `"no":"`+no2+`"`) {
		t.Error("PDF setelah bayar ulang harus memakai nomor baru")
	}

	adm := masuk(t, srv, "admin1")
	adm.get(t, "/rme/unit?u=pkm-mantangai", nil)
	_, jejak, _ := adm.get(t, "/rme/admin/jejak", nil)
	cancel, cetak := false, false
	for _, b := range uraiJejak(t, jejak) {
		cancel = cancel || strings.HasPrefix(b.aksi, "CANCEL kuitansi tagihan rawat inap")
		cetak = cetak || strings.HasPrefix(b.aksi, "PRINT_CERT PDF Kuitansi Rawat Inap")
		if strings.Contains(b.aksi+b.target, "Budi") {
			t.Errorf("jejak memuat alasan bebas: %+v", b)
		}
	}
	if !cancel || !cetak {
		t.Errorf("jejak: CANCEL %v PRINT_CERT %v", cancel, cetak)
	}
}

// TestKWRRegistriGagalTertutupHTTP: registri yang tidak dapat ditulis atau diubah menggagalkan pembayaran atau pembatalan
// seluruhnya (503), tanpa KWR yatim dan tanpa nomor hangus.
func TestKWRRegistriGagalTertutupHTTP(t *testing.T) {
	typstPalsu(t)
	reg := pasangRegistri(t)
	srv := testServer(t)
	rid, _ := rawatInapPulangUji(t, srv)
	pulangkanUji(t, srv, rid)
	ks := masuk(t, srv, "loket1")
	ks.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dasar, pdf := "/rme/loket/kasir/ranap/"+rid, "/rme/loket/kuitansi/ranap/"+rid+"/pdf"
	_, body, _ := ks.get(t, dasar, nil)
	versi := versiTagihan(t, body)

	reg.atur(true, false, false) // gagal tulis
	code, b := ks.post(t, dasar+"/bayar", url.Values{"versi": {versi}, "metode": {"Tunai"}}, nil)
	if code != http.StatusServiceUnavailable || !strings.Contains(b, "registri verifikasi QR") {
		t.Fatalf("bayar saat registri gagal tulis = %d: %.300s", code, b)
	}
	if _, page, _ := ks.get(t, dasar, nil); !strings.Contains(page, "Belum dibayar") || reNomorKWR.MatchString(page) || versiTagihan(t, page) != versi {
		t.Error("tagihan berubah walau registri gagal")
	}
	if c, _, _ := unduhPDF(t, ks, pdf); c != http.StatusNotFound || reg.jumlah() != 0 {
		t.Errorf("PDF %d, baris registri %d; want 404 dan 0", c, reg.jumlah())
	}
	reg.atur(false, false, false)
	no1, body := bayarRanapUji(t, ks, rid)
	if !strings.HasSuffix(no1, "0001") {
		t.Errorf("nomor setelah kegagalan = %s, want berakhiran 0001 (tidak hangus)", no1)
	}

	reg.atur(false, false, true) // gagal ubah status
	code, b = ks.post(t, dasar+"/batal", url.Values{"versi": {versiTagihan(t, body)}, "alasan": {"Salah hitung hari rawat"}, "konfirmasi": {"ya"}}, nil)
	if code != http.StatusServiceUnavailable || !strings.Contains(b, "registri verifikasi QR") {
		t.Fatalf("batal saat registri gagal ubah = %d: %.300s", code, b)
	}
	_, page, _ := ks.get(t, dasar, nil)
	kode := kodePen(t).Kode(dokumen.JenisKuitansiRanap, no1)
	if !strings.Contains(page, no1) || strings.Contains(page, "Riwayat kuitansi dibatalkan") || reg.ambil(t, kode).Status != dokumen.StatusSah {
		t.Error("kuitansi berubah walau registri gagal diubah")
	}
	if c, _, _ := unduhPDF(t, ks, pdf); c != http.StatusOK {
		t.Errorf("PDF kuitansi yang pembatalannya ditolak = %d, want 200", c)
	}
}

// TestKWRPeranDanUnitHTTP: peran selain Kasir 403 pada PDF dan batal; Puskesmas lain 404 tanpa bocoran; lintas origin ditolak.
func TestKWRPeranDanUnitHTTP(t *testing.T) {
	typstPalsu(t)
	pasangRegistri(t)
	srv := testServer(t)
	rid, _ := rawatInapPulangUji(t, srv)
	pulangkanUji(t, srv, rid)
	ks := masuk(t, srv, "loket1")
	ks.get(t, "/rme/unit?u=pkm-mantangai", nil)
	no1, body := bayarRanapUji(t, ks, rid)
	versi := versiTagihan(t, body)
	dasar, pdf := "/rme/loket/kasir/ranap/"+rid, "/rme/loket/kuitansi/ranap/"+rid+"/pdf"
	formBatal := url.Values{"versi": {versi}, "alasan": {"Salah hitung hari rawat"}, "konfirmasi": {"ya"}}

	for _, u := range []string{"dokter1", "perawat1", "apoteker1", "kapus1", "admin1", "gfk1"} {
		k := masuk(t, srv, u)
		if c, _, _ := unduhPDF(t, k, pdf); c != http.StatusForbidden {
			t.Errorf("%s GET PDF = %d, want 403", u, c)
		}
		if c, _ := k.post(t, dasar+"/batal", formBatal, nil); c != http.StatusForbidden {
			t.Errorf("%s POST batal = %d, want 403", u, c)
		}
	}
	tm := tamu(t, srv)
	if c, _, _ := unduhPDF(t, tm, pdf); c == http.StatusOK {
		t.Error("tamu mengunduh kuitansi rawat inap")
	}
	lain := masuk(t, srv, "loket1")
	lain.get(t, "/rme/unit?u=pkm-palingkau", nil)
	if c, b, _ := unduhPDF(t, lain, pdf); c != http.StatusNotFound || strings.Contains(b, "%PDF") {
		t.Errorf("PDF lintas Puskesmas = %d, want 404", c)
	}
	if c, _ := lain.post(t, dasar+"/batal", formBatal, nil); c != http.StatusNotFound {
		t.Errorf("batal lintas Puskesmas = %d, want 404", c)
	}
	if c, _ := ks.post(t, dasar+"/batal", formBatal, map[string]string{"Origin": "https://jahat.example", "Sec-Fetch-Site": "cross-site"}); c != http.StatusForbidden {
		t.Errorf("batal lintas origin = %d, want 403", c)
	}
	_, page, _ := ks.get(t, dasar, nil)
	if !strings.Contains(page, no1) || strings.Contains(page, "Riwayat kuitansi dibatalkan") {
		t.Error("kuitansi berubah akibat upaya yang ditolak")
	}
}

// TestRekapKasGabunganHTTP: rekap harian memisahkan Rawat jalan dan Rawat inap, total gabungan, kuitansi KWR batal tidak masuk
// total tetapi tampil di daftar batal; XLSX memuat kolom Sumber.
func TestRekapKasGabunganHTTP(t *testing.T) {
	typstPalsu(t)
	pasangRegistri(t)
	srv := testServer(t)
	vid, _ := selesaikanUji(t, srv, "P-0009", "J06.9")
	ks := masuk(t, srv, "loket1")
	ks.get(t, "/rme/unit?u=pkm-mantangai", nil)
	noJalan := bayarUji(t, ks, vid)
	rid, _ := rawatInapPulangUji(t, srv)
	pulangkanUji(t, srv, rid)
	noInap, body := bayarRanapUji(t, ks, rid)

	_, page, _ := ks.get(t, "/rme/loket/kasir/rekap", nil)
	for _, ada := range []string{"Penerimaan per sumber", "Rawat jalan", "Rawat inap", noJalan, noInap, "Total kas"} {
		if !strings.Contains(page, ada) {
			t.Errorf("rekap tanpa %q", ada)
		}
	}
	totalKas := regexp.MustCompile(`Total kas</th><th></th><th class="r mono">(Rp [0-9.]+)</th>`).FindStringSubmatch(page)
	if totalKas == nil {
		t.Fatalf("total kas tidak ditemukan di rekap")
	}
	kapus := masuk(t, srv, "kapus1")
	kapus.get(t, "/rme/unit?u=pkm-mantangai", nil)
	if _, dasbor, _ := kapus.get(t, "/rme/dasbor", nil); !strings.Contains(dasbor, totalKas[1]) {
		t.Errorf("dasbor tidak memuat total kas gabungan %s (harus sama dengan rekap, termasuk rawat inap)", totalKas[1])
	}
	data, xl := unduhXLSX(t, ks)
	_ = data
	kuitansi, _ := xl.GetRows("Kuitansi")
	sumber := map[string]string{}
	for _, r := range kuitansi[1:] {
		sumber[r[0]] = r[3]
	}
	if sumber[noJalan] != "Rawat jalan" || sumber[noInap] != "Rawat inap" {
		t.Errorf("kolom Sumber XLSX = %v", sumber)
	}

	if code, b := ks.post(t, "/rme/loket/kasir/ranap/"+rid+"/batal", url.Values{"versi": {versiTagihan(t, body)}, "alasan": {"Salah hitung hari rawat"}, "konfirmasi": {"ya"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("batal = %d: %.200s", code, b)
	}
	_, page, _ = ks.get(t, "/rme/loket/kasir/rekap", nil)
	i := strings.Index(page, "Kuitansi dibatalkan")
	j := strings.Index(page, `id="h-kuitansi"`)
	if i < 0 || j < 0 || !strings.Contains(page[i:], noInap) || (j < i && strings.Contains(page[j:i], noInap)) {
		t.Errorf("KWR batal harus hanya di daftar batal, bukan di daftar kuitansi")
	}
	_, xl = unduhXLSX(t, ks)
	batal, _ := xl.GetRows("Batal")
	if len(batal) != 2 || batal[1][0] != noInap || batal[1][4] != "Rawat inap" {
		t.Errorf("lembar Batal = %v", batal)
	}
	for _, r := range mustRows(t, xl, "Ringkasan") {
		if len(r) >= 2 && r[0] == "Penerimaan per sumber" && r[1] == "Rawat inap" && r[2] != "0" {
			t.Errorf("Rawat inap masih menghitung kuitansi yang dibatalkan: %v", r)
		}
	}
}

func unduhXLSX(t *testing.T, k *klien) (string, *excelize.File) {
	t.Helper()
	code, body, h := k.get(t, "/rme/loket/kasir/rekap.xlsx", nil)
	if code != http.StatusOK || !strings.Contains(h.Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("rekap XLSX = %d", code)
	}
	f, err := excelize.OpenReader(bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return body, f
}

func mustRows(t *testing.T, f *excelize.File, sheet string) [][]string {
	t.Helper()
	r, err := f.GetRows(sheet)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
