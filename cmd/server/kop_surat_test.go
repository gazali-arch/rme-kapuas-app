package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// kirimKop mengirim formulir kop surat multipart (isian teks dan, bila ada, berkas logo).
func kirimKop(t *testing.T, k *klien, path string, isian url.Values, logo []byte) (int, string, http.Header) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for nama, vs := range isian {
		for _, v := range vs {
			if err := mw.WriteField(nama, v); err != nil {
				t.Fatalf("tulis kolom: %v", err)
			}
		}
	}
	if logo != nil {
		fw, err := mw.CreateFormFile("logo", "logo.png")
		if err != nil {
			t.Fatalf("buat berkas: %v", err)
		}
		if _, err := fw.Write(logo); err != nil {
			t.Fatalf("tulis berkas: %v", err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("tutup multipart: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, k.srv.URL+path, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := k.tahan.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header
}

func logoUji(t *testing.T, jpg bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 120, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 120; x++ {
			img.Set(x, y, color.NRGBA{R: 20, G: uint8(x * 2), B: 80, A: 255}) // #nosec G115 -- uji
		}
	}
	var b bytes.Buffer
	var err error
	if jpg {
		err = jpeg.Encode(&b, img, nil)
	} else {
		err = png.Encode(&b, img)
	}
	if err != nil {
		t.Fatalf("buat logo uji: %v", err)
	}
	return b.Bytes()
}

func isianKop(model string) url.Values {
	return url.Values{"model": {model}, "pemerintah": {"PEMERINTAH KABUPATEN KAPUAS"}, "dinas": {"DINAS KESEHATAN"},
		"nama": {"UPT Puskesmas Mantangai"}, "alamat": {"Jl. Uji No. 1"}, "telepon": {"(0513) 555-0100"}, "email": {"pkm@kapuaskab.go.id"},
		"situs": {""}, "tampil_kode": {"1"}, "logo_kiri": {"kabupaten"}, "logo_kanan": {"unggah"}}
}

// TestKopSuratPengaturan: izin (admin sendiri boleh, Kapus hanya melihat, peran lain 403, unit lain 404), validasi per kolom
// dengan isian dipertahankan, unggah logo, jejak tanpa isi, dan kop terpilih masuk data tiga surat (resume, sakit, kuitansi).
func TestKopSuratPengaturan(t *testing.T) {
	data := typstPalsu(t)
	srv := testServer(t)
	adm := masuk(t, srv, "admin1")

	code, page, _ := adm.get(t, "/rme/admin/kop", nil)
	if code != http.StatusOK || !strings.Contains(page, "Belum diatur") || !strings.Contains(page, `value="sederhana" checked`) ||
		!strings.Contains(page, "Simpan kop surat") || strings.Count(page, `name="model"`) != 4 {
		t.Fatalf("halaman kop bawaan = %d", code)
	}

	// Izin.
	kapus := masuk(t, srv, "kapus1")
	if code, p, _ := kapus.get(t, "/rme/admin/kop", nil); code != http.StatusOK || strings.Contains(p, "Simpan kop surat") || !strings.Contains(p, "hanya dapat diubah Admin Puskesmas") {
		t.Errorf("Kapus harus hanya melihat: %d", code)
	}
	if code, _, _ := kirimKop(t, kapus, "/rme/admin/kop/pkm-mantangai", isianKop("pemerintah"), nil); code != http.StatusForbidden {
		t.Errorf("Kapus menyimpan = %d, want 403", code)
	}
	for _, u := range []string{"dokter1", "loket1", "perawat1"} {
		k := masuk(t, srv, u)
		if code, _, _ := k.getTahan(t, "/rme/admin/kop"); code != http.StatusForbidden {
			t.Errorf("%s membuka = %d, want 403", u, code)
		}
		if code, _, _ := kirimKop(t, k, "/rme/admin/kop/pkm-mantangai", isianKop("pemerintah"), nil); code != http.StatusForbidden {
			t.Errorf("%s menyimpan = %d, want 403", u, code)
		}
	}
	if code, _, _ := kirimKop(t, adm, "/rme/admin/kop/pkm-palingkau", isianKop("pemerintah"), nil); code != http.StatusNotFound {
		t.Errorf("simpan untuk unit lain = %d, want 404", code)
	}
	if code, _, _ := adm.getTahan(t, "/rme/admin/kop-logo/pkm-palingkau"); code != http.StatusNotFound {
		t.Errorf("logo unit lain = %d, want 404", code)
	}

	// Validasi: 422, pesan per kolom, isian tidak hilang, tidak tersimpan.
	salah := isianKop("pemerintah")
	salah.Set("nama", "")
	salah.Set("email", "bukan-email")
	salah.Set("telepon", "0513-ABC")
	salah.Set("alamat", "Jl. Tertahan Di Formulir")
	code, body, _ := kirimKop(t, adm, "/rme/admin/kop/pkm-mantangai", salah, nil)
	for _, w := range []string{"Nama tampil wajib diisi", "Format email tidak sah", "Telepon hanya boleh berisi angka", "Jl. Tertahan Di Formulir", "bukan-email"} {
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, w) {
			t.Errorf("validasi: kode %d, tanpa %q", code, w)
		}
	}
	if _, p, _ := adm.get(t, "/rme/admin/kop", nil); !strings.Contains(p, "Belum diatur") {
		t.Error("isian salah tidak boleh tersimpan")
	}

	// Logo yang ditolak: SVG, berkas palsu, GIF-like.
	for nama, isi := range map[string][]byte{"svg": []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), "palsu": []byte("bukan gambar")} {
		code, body, _ := kirimKop(t, adm, "/rme/admin/kop/pkm-mantangai", isianKop("pemerintah"), isi)
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, "harus berkas PNG atau JPEG") {
			t.Errorf("logo %s = %d", nama, code)
		}
	}
	// Pilih "unggah" tanpa pernah mengunggah.
	if code, body, _ := kirimKop(t, adm, "/rme/admin/kop/pkm-mantangai", isianKop("pemerintah"), nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Unggah berkas logo lebih dulu") {
		t.Errorf("unggah tanpa berkas = %d", code)
	}

	// Simpan sah dengan logo JPEG (dikodekan ulang jadi PNG).
	code, _, h := kirimKop(t, adm, "/rme/admin/kop/pkm-mantangai", isianKop("pemerintah"), logoUji(t, true))
	if code != http.StatusSeeOther || h.Get("Location") != "/rme/admin/kop?tersimpan=1" {
		t.Fatalf("simpan = %d %q", code, h.Get("Location"))
	}
	_, page, _ = adm.get(t, "/rme/admin/kop?tersimpan=1", nil)
	for _, w := range []string{"Kop surat tersimpan", "Versi 1", "UPT Puskesmas Mantangai", "/rme/admin/kop-logo/pkm-mantangai", `value="pemerintah" checked`} {
		if !strings.Contains(page, w) {
			t.Errorf("halaman setelah simpan tanpa %q", w)
		}
	}
	code, img, hh := adm.getTahan(t, "/rme/admin/kop-logo/pkm-mantangai")
	if code != http.StatusOK || hh.Get("Content-Type") != "image/png" || !strings.HasPrefix(img, "\x89PNG") {
		t.Errorf("logo tersimpan = %d %q", code, hh.Get("Content-Type"))
	}
	if code, _, _ := masuk(t, srv, "dokter1").getTahan(t, "/rme/admin/kop-logo/pkm-mantangai"); code != http.StatusForbidden {
		t.Errorf("dokter mengambil logo = %d, want 403", code)
	}

	// Jejak: aksi dan Puskesmas saja, tanpa isi kop.
	_, jejak, _ := adm.get(t, "/rme/admin/jejak", nil)
	ada := false
	for _, b := range uraiJejak(t, jejak) {
		if b.aksi == "UPDATE kop surat" {
			ada = true
			if b.target != "pkm-mantangai" || strings.Contains(b.aksi+b.target, "UPT") {
				t.Errorf("jejak kop = %+v", b)
			}
		}
	}
	if !ada || strings.Contains(jejak, "pkm@kapuaskab.go.id") || strings.Contains(jejak, "555-0100") {
		t.Error("jejak harus memuat UPDATE kop surat tanpa isi")
	}

	// Kop terpilih masuk data surat Puskesmas (resume, sakit, kuitansi).
	vid, dok := selesaikanUji(t, srv, "P-0009", "J06.9")
	cek := func(nama string) {
		t.Helper()
		d := data()
		for _, w := range []string{`"kop":{"model":"pemerintah"`, `"nama":"UPT Puskesmas Mantangai"`, `"telepon":"(0513) 555-0100"`, `"logo_kiri":"kop-kiri.png"`, `"logo_kanan":"kop-kanan.png"`} {
			if !strings.Contains(d, w) {
				t.Errorf("%s: data tanpa %s: %.500s", nama, w, d)
			}
		}
	}
	if code, _, _ := unduhPDF(t, dok, "/rme/poli/periksa/"+vid+"/resume"); code != http.StatusOK {
		t.Fatalf("resume = %d", code)
	}
	cek("resume")
	if code, _, _ := unduhPDFPost(t, dok, "/rme/poli/"+vid+"/surat-sakit", formSakit("2", hariKunjunganUji(t, dok, vid), false)); code != http.StatusOK {
		t.Fatalf("sakit = %d", code)
	}
	cek("surat sakit")
	lk := masuk(t, srv, "loket1")
	lk.post(t, "/rme/loket/kasir/"+vid+"/item", url.Values{"kode": {"A.3"}, "qty": {"1"}}, nil)
	lk.post(t, "/rme/loket/kasir/"+vid+"/bayar", url.Values{"metode": {"Tunai"}}, nil)
	if code, _, _ := unduhPDF(t, lk, "/rme/loket/kuitansi/"+vid+"/pdf"); code != http.StatusOK {
		t.Fatalf("kuitansi = %d", code)
	}
	cek("kuitansi")

	// Versi baru: logo tersimpan dipertahankan tanpa unggah ulang; model Sederhana tanpa logo.
	if code, _, _ := kirimKop(t, adm, "/rme/admin/kop/pkm-mantangai", isianKop("puskesmas"), nil); code != http.StatusSeeOther {
		t.Fatalf("simpan versi 2 = %d", code)
	}
	if _, p, _ := adm.get(t, "/rme/admin/kop", nil); !strings.Contains(p, "Versi 2") {
		t.Error("versi 2 tidak tampil")
	}
}
