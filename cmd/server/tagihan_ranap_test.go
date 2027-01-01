package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

var reVersiTagihan = regexp.MustCompile(`name="versi" value="(\d+)"`)

func versiTagihan(t *testing.T, halaman string) string {
	t.Helper()
	m := reVersiTagihan.FindStringSubmatch(halaman)
	if m == nil {
		t.Fatal("halaman tagihan tanpa isian versi")
	}
	return m[1]
}

// rawatInapPulangUji menyiapkan rawat inap yang sudah dipulangkan: CPPT dokter, satu resep yang diserahkan Apotek, lalu
// resume pulang. Mengembalikan ID rawat inap dan nama obat yang diresepkan (tidak boleh tampil di layar Kasir).
func rawatInapPulangUji(t *testing.T, srv *httptest.Server) (string, string) {
	t.Helper()
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	kfa := cat.KFAPaket()[0]
	obat, ok := cat.Obat(kfa)
	if !ok {
		t.Fatalf("obat %s tidak ada di katalog", kfa)
	}
	rid, dok := rawatInapUji(t, srv)
	if code, _ := dok.post(t, "/rme/ranap/"+rid+"/cppt", url.Values{"profesi": {"DOKTER"}, "s": {"Keluhan berkurang"}, "a": {"Diare akut"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("CPPT dokter = %d", code)
	}
	if code, _ := dok.post(t, "/rme/ranap/"+rid+"/minta_obat", url.Values{"o1_obat": {kfa}, "o1_dosis": {"500 mg"}, "o1_aturan": {"3x sehari"}, "o1_jumlah": {"3"}, "catatan_obat": {"Cek alergi"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("permintaan obat = %d", code)
	}
	ap := masuk(t, srv, "apoteker1")
	ap.get(t, "/rme/unit?u=pkm-mantangai", nil)
	serah := url.Values{"penerima": {"Ns. Uji"}}
	for _, tl := range apotek.TelaahResep {
		serah.Add("telaah", tl.Kode)
	}
	if code, body := ap.post(t, "/rme/apotek/ranap/"+rid+"/O1/serahkan", serah, nil); code != http.StatusSeeOther {
		t.Fatalf("serah obat = %d: %.200s", code, body)
	}
	return rid, obat.Nama
}

func pulangkanUji(t *testing.T, srv *httptest.Server, rid string) {
	t.Helper()
	dok := masuk(t, srv, "dokter1")
	if code, body := dok.post(t, "/rme/ranap/"+rid+"/pulang", url.Values{"cara": {"SEMBUH"}, "kondisi": {"Baik"}, "dx": {"A09"}, "resume": {"Rehidrasi oral, membaik"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("pulang = %d: %.200s", code, body)
	}
}

// TestKasirRawatInapHTTP: tagihan dibuka otomatis saat pulang, Kasir melihat rincian Perda tanpa isi klinis, menambah tarif
// manual, menolak masukan tidak sah, dan menerima pembayaran dengan nomor kuitansi KWR; rincian terkunci setelah lunas.
func TestKasirRawatInapHTTP(t *testing.T) {
	srv := testServer(t)
	rid, namaObat := rawatInapPulangUji(t, srv)
	ks := masuk(t, srv, "loket1")
	ks.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dasar := "/rme/loket/kasir/ranap/" + rid
	terlarang := []string{"A09", "Diare", "Rehidrasi", "Keluhan berkurang", "Cek alergi", "500 mg", namaObat}
	bersihKlinis := func(nama, halaman string) {
		t.Helper()
		for _, dilarang := range terlarang {
			if strings.Contains(halaman, dilarang) {
				t.Errorf("%s memuat isi klinis %q", nama, dilarang)
			}
		}
	}

	// Belum dipulangkan: tagihan tidak dapat dibuka maupun dilihat.
	if code, _, _ := ks.get(t, dasar, nil); code != http.StatusNotFound {
		t.Errorf("detail sebelum pulang = %d, want 404", code)
	}
	if code, _ := ks.post(t, dasar+"/buka", nil, nil); code != http.StatusNotFound {
		t.Errorf("buka sebelum pulang = %d, want 404", code)
	}
	if _, body, _ := ks.get(t, "/rme/loket/kasir/ranap", nil); strings.Contains(body, dasar) {
		t.Error("rawatan yang belum pulang muncul di daftar Kasir")
	}

	pulangkanUji(t, srv, rid)

	code, body, _ := ks.get(t, "/rme/loket/kasir/ranap", nil)
	if code != http.StatusOK || !strings.Contains(body, "Menunggu penagihan") || !strings.Contains(body, dasar) || !strings.Contains(body, "Dewi Lestari Dummy") {
		t.Fatalf("daftar Kasir rawat inap = %d; harus memuat pasien pulang dengan tautan %s", code, dasar)
	}
	code, body, _ = ks.get(t, dasar, nil)
	if code != http.StatusOK {
		t.Fatalf("detail = %d", code)
	}
	for _, want := range []string{"E.1", "E.2", "E.3", "Otomatis", "permintaan O1", "Terima Rp"} {
		if !strings.Contains(body, want) {
			t.Errorf("rincian tanpa %q", want)
		}
	}
	// Kasir dilarang melihat isi klinis (AGENTS 3.2): diagnosis, indikasi, resume, CPPT, catatan dan nama obat.
	bersihKlinis("detail BELUM", body)
	versi := versiTagihan(t, body)

	// Masukan tidak sah ditolak 422 dan tidak mengubah rincian.
	for nama, f := range map[string]url.Values{
		"paket obat manual":     {"versi": {versi}, "kode": {"P.1"}, "qty": {"1"}},
		"tarif rawat jalan":     {"versi": {versi}, "kode": {"A.1"}, "qty": {"1"}},
		"jumlah nol":            {"versi": {versi}, "kode": {"E.7"}, "qty": {"0"}},
		"jumlah huruf":          {"versi": {versi}, "kode": {"E.7"}, "qty": {"satu"}},
		"komponen otomatis ada": {"versi": {versi}, "kode": {"E.3"}, "qty": {"1"}},
	} {
		if code, _ := ks.post(t, dasar+"/item", f, nil); code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d, want 422", nama, code)
		}
	}
	if code, _ := ks.post(t, dasar+"/item", url.Values{"kode": {"E.7"}, "qty": {"1"}}, nil); code != http.StatusConflict {
		t.Errorf("tanpa versi = %d, want 409", code)
	}
	if code, _ := ks.post(t, dasar+"/bayar", url.Values{"versi": {versi}, "metode": {"Kartu"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("metode asing = %d, want 422", code)
	}
	if code, _ := ks.post(t, dasar+"/item/99/hapus", url.Values{"versi": {versi}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("hapus baris di luar rentang = %d, want 422", code)
	}
	if code, _ := ks.post(t, dasar+"/item/x/hapus", url.Values{"versi": {versi}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("hapus indeks bukan angka = %d, want 422", code)
	}

	// Tambah manual E.7 (persalinan normal, Rp800.000).
	if code, b := ks.post(t, dasar+"/item", url.Values{"versi": {versi}, "kode": {"E.7"}, "qty": {"1"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("tambah E.7 = %d: %.200s", code, b)
	}
	_, body, _ = ks.get(t, dasar, nil)
	if !strings.Contains(body, "E.7") || !strings.Contains(body, "Manual") {
		t.Error("baris manual E.7 tidak tampil")
	}
	// Formulir lama (versi usang) ditolak 409 dan rincian tetap.
	if code, _ := ks.post(t, dasar+"/item", url.Values{"versi": {versi}, "kode": {"E.7"}, "qty": {"1"}}, nil); code != http.StatusConflict {
		t.Errorf("versi usang = %d, want 409", code)
	}
	if code, _ := ks.post(t, dasar+"/bayar", url.Values{"versi": {versi}, "metode": {"Tunai"}}, nil); code != http.StatusConflict {
		t.Errorf("bayar dengan versi usang = %d, want 409", code)
	}

	versi = versiTagihan(t, body)
	if code, b := ks.post(t, dasar+"/bayar", url.Values{"versi": {versi}, "metode": {"Tunai"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("bayar = %d: %.200s", code, b)
	}
	_, body, _ = ks.get(t, dasar+"?ok=bayar", nil)
	if !strings.Contains(body, "Pembayaran diterima") || !regexp.MustCompile(`KWR/MANTANGAI/\d{4}/\d{2}/0001`).MatchString(body) || !strings.Contains(body, "Lunas") {
		t.Error("setelah bayar harus tampil Lunas dan nomor kuitansi KWR/MANTANGAI/<tahun>/<bulan>/0001")
	}
	bersihKlinis("detail LUNAS", body)
	if strings.Contains(body, `action="`+dasar+`/bayar"`) || strings.Contains(body, `action="`+dasar+`/item"`) {
		t.Error("formulir ubah atau bayar masih tampil setelah lunas")
	}
	// Terkunci setelah lunas dan tidak dapat dibayar dua kali.
	for nama, aksi := range map[string]struct {
		path string
		f    url.Values
	}{
		"bayar lagi": {dasar + "/bayar", url.Values{"versi": {versi}, "metode": {"Tunai"}}},
		"tambah":     {dasar + "/item", url.Values{"versi": {versi}, "kode": {"E.7"}, "qty": {"1"}}},
		"hapus":      {dasar + "/item/0/hapus", url.Values{"versi": {versi}}},
	} {
		if code, _ := ks.post(t, aksi.path, aksi.f, nil); code != http.StatusUnprocessableEntity && code != http.StatusConflict {
			t.Errorf("%s setelah lunas = %d, want 422 atau 409", nama, code)
		}
	}
	_, body, _ = ks.get(t, "/rme/loket/kasir/ranap", nil)
	bersihKlinis("daftar", body)
	if !strings.Contains(body, "Sudah diproses") || !strings.Contains(body, "KWR/MANTANGAI/") {
		t.Error("daftar Kasir harus menampilkan tagihan lunas pada Sudah diproses")
	}
	if code, body, _ := ks.get(t, "/rme/loket/kasir", nil); code != http.StatusOK || !strings.Contains(body, "/rme/loket/kasir/ranap") {
		t.Errorf("Kasir rawat jalan harus menautkan Kasir rawat inap (kode %d)", code)
	}
}

// TestKasirRawatInapPeranUnitDanAsalUsul: peran selain Kasir ditolak 403 pada semua rute; unit lain 404 tanpa bocoran isi;
// masukan lintas origin ditolak; tamu tidak dapat membuka.
func TestKasirRawatInapPeranUnitDanAsalUsul(t *testing.T) {
	srv := testServer(t)
	rid, _ := rawatInapPulangUji(t, srv)
	pulangkanUji(t, srv, rid)
	dasar := "/rme/loket/kasir/ranap/" + rid
	ks := masuk(t, srv, "loket1")
	ks.get(t, "/rme/unit?u=pkm-mantangai", nil)
	_, body, _ := ks.get(t, dasar, nil)
	versi := versiTagihan(t, body)

	for _, u := range []string{"dokter1", "perawat1", "apoteker1", "kapus1", "admin1", "gfk1"} {
		k := masuk(t, srv, u)
		for _, jalur := range []string{"/rme/loket/kasir/ranap", dasar} {
			if c, _, _ := k.get(t, jalur, nil); c != http.StatusForbidden {
				t.Errorf("%s GET %s = %d, want 403", u, jalur, c)
			}
		}
		for _, p := range []struct {
			path string
			f    url.Values
		}{
			{dasar + "/buka", nil},
			{dasar + "/sinkron", nil},
			{dasar + "/item", url.Values{"versi": {versi}, "kode": {"E.7"}, "qty": {"1"}}},
			{dasar + "/item/0/hapus", url.Values{"versi": {versi}}},
			{dasar + "/bayar", url.Values{"versi": {versi}, "metode": {"Tunai"}}},
		} {
			if c, _ := k.post(t, p.path, p.f, nil); c != http.StatusForbidden {
				t.Errorf("%s POST %s = %d, want 403", u, p.path, c)
			}
		}
	}
	tm := tamu(t, srv)
	if c, _, _ := tm.do(t, tm.tahan, http.MethodGet, dasar, nil, nil); c == http.StatusOK {
		t.Error("tamu membuka tagihan rawat inap")
	}

	// Kasir Puskesmas lain: 404 yang sama dengan rawatan yang tidak ada, tanpa nama pasien.
	lain := masuk(t, srv, "loket1")
	lain.get(t, "/rme/unit?u=pkm-palingkau", nil)
	for _, jalur := range []string{dasar, "/rme/loket/kasir/ranap/R-9999"} {
		c, b, _ := lain.get(t, jalur, nil)
		if c != http.StatusNotFound || strings.Contains(b, "Dewi Lestari") || strings.Contains(b, "E.2") {
			t.Errorf("GET %s dari unit lain = %d (bocor: %v), want 404 tanpa isi", jalur, c, strings.Contains(b, "Dewi"))
		}
	}
	for _, p := range []struct {
		path string
		f    url.Values
	}{
		{dasar + "/buka", nil},
		{dasar + "/item", url.Values{"versi": {versi}, "kode": {"E.7"}, "qty": {"1"}}},
		{dasar + "/bayar", url.Values{"versi": {versi}, "metode": {"Tunai"}}},
	} {
		if c, _ := lain.post(t, p.path, p.f, nil); c != http.StatusNotFound {
			t.Errorf("unit lain POST %s = %d, want 404", p.path, c)
		}
	}
	if _, b, _ := lain.get(t, "/rme/loket/kasir/ranap", nil); strings.Contains(b, "Dewi Lestari") || strings.Contains(b, dasar) {
		t.Error("daftar Kasir unit lain memuat pasien Puskesmas Mantangai")
	}
	// Tagihan unit asal tetap utuh setelah upaya unit lain.
	if _, b, _ := ks.get(t, dasar, nil); !strings.Contains(b, "Belum dibayar") {
		t.Error("tagihan berubah akibat upaya unit lain")
	}

	// Lintas origin ditolak oleh middleware sebelum handler.
	if c, _ := ks.post(t, dasar+"/bayar", url.Values{"versi": {versi}, "metode": {"Tunai"}}, map[string]string{"Origin": "https://jahat.example", "Sec-Fetch-Site": "cross-site"}); c != http.StatusForbidden {
		t.Errorf("bayar lintas origin = %d, want 403", c)
	}
	if _, b, _ := ks.get(t, dasar, nil); !strings.Contains(b, "Belum dibayar") {
		t.Error("tagihan terbayar lewat permintaan lintas origin")
	}
}

// Puskesmas non-rawat inap: halaman daftar tenang, tanpa data.
func TestKasirRawatInapUnitNonRanap(t *testing.T) {
	srv := testServer(t)
	ks := masuk(t, srv, "loket1")
	ks.get(t, "/rme/unit?u=pkm-barimba", nil)
	code, body, _ := ks.get(t, "/rme/loket/kasir/ranap", nil)
	if code != http.StatusOK {
		t.Fatalf("daftar unit non-ranap = %d", code)
	}
	if !strings.Contains(body, "bukan Puskesmas Rawat Inap") || strings.Contains(body, "Menunggu penagihan") {
		t.Error("unit non-rawat inap harus menampilkan pesan bukan Puskesmas Rawat Inap, tanpa daftar tagihan")
	}
}
