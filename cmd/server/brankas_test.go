package main

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func unggahBerkas(t *testing.T, k *klien, kategori, nama, periode string, isi []byte) (int, string, http.Header) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("kategori", kategori)
	_ = mw.WriteField("periode", periode)
	fw, err := mw.CreateFormFile("berkas", nama)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(isi)
	_ = mw.Close()
	req, err := http.NewRequest(http.MethodPost, k.srv.URL+"/dinkes/brankas", &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := k.tahan.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header
}

func pdfUji(n int) []byte {
	return append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("a"), n)...)
}

var reIDDok = regexp.MustCompile(`/dinkes/brankas/([0-9a-f-]{36})/unduh`)

// TestDinkesBrankasBatasPandang (AGENTS 8B.A): petugas perencanaan/BOK tidak menerima berkas absensi, petugas
// kepegawaian tidak menerima berkas perencanaan; unduhan tercatat di jejak; unggahan memeriksa isi berkas.
func TestDinkesBrankasBatasPandang(t *testing.T) {
	srv := testServer(t)
	renc := masuk(t, srv, "dinkes1")  // bidang perencanaan
	kepeg := masuk(t, srv, "dinkes2") // bidang kepegawaian

	isiRenc, isiAbsen := pdfUji(300), pdfUji(500)
	if code, _, h := unggahBerkas(t, renc, "kak_tor_rab_bok", "KAK BOK 2027.pdf", "2027", isiRenc); code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "ok=unggah") {
		t.Fatalf("unggah KAK = %d %q", code, h.Get("Location"))
	}
	if code, _, _ := unggahBerkas(t, kepeg, "absensi", "absen Maret.pdf", "2027-03", isiAbsen); code != http.StatusSeeOther {
		t.Fatalf("unggah absensi = %d", code)
	}
	// Di luar ruang lingkup: ditolak.
	if code, page, _ := unggahBerkas(t, renc, "absensi", "absen.pdf", "", isiAbsen); code != http.StatusUnprocessableEntity || !strings.Contains(page, "di luar ruang lingkup") {
		t.Errorf("perencanaan mengunggah absensi = %d", code)
	}
	if code, _, _ := unggahBerkas(t, kepeg, "kak_tor_rab_bok", "kak.pdf", "", isiRenc); code != http.StatusUnprocessableEntity {
		t.Errorf("kepegawaian mengunggah KAK = %d", code)
	}
	// Isi berkas diperiksa: bukan PDF, ekstensi tak sesuai, terlalu besar, kosong.
	for nama, c := range map[string]struct {
		berkas string
		isi    []byte
		want   string
	}{
		"teks berkedok pdf": {"a.pdf", []byte("bukan pdf"), "PDF, XLSX, atau DOCX"},
		"ekstensi salah":    {"a.xlsx", pdfUji(10), "PDF, XLSX, atau DOCX"},
		"kosong":            {"a.pdf", nil, "Berkas kosong"},
		"lebih 5 MB":        {"a.pdf", pdfUji(5<<20 + 10), "lebih dari 5 MB"},
	} {
		if code, page, _ := unggahBerkas(t, renc, "kak_tor_rab_bok", c.berkas, "", c.isi); code != http.StatusUnprocessableEntity || !strings.Contains(page, c.want) {
			t.Errorf("%s = %d, harus 422 memuat %q", nama, code, c.want)
		}
	}

	// Daftar: masing-masing hanya melihat kategorinya.
	_, halRenc, _ := renc.get(t, "/dinkes/brankas", nil)
	_, halKepeg, _ := kepeg.get(t, "/dinkes/brankas", nil)
	if !strings.Contains(halRenc, "KAK BOK 2027.pdf") || strings.Contains(halRenc, "absen Maret.pdf") {
		t.Error("perencanaan harus melihat KAK dan tidak melihat absensi")
	}
	if !strings.Contains(halKepeg, "absen Maret.pdf") || strings.Contains(halKepeg, "KAK BOK 2027.pdf") {
		t.Error("kepegawaian harus melihat absensi dan tidak melihat KAK")
	}
	idRenc := reIDDok.FindStringSubmatch(halRenc)
	idKepeg := reIDDok.FindStringSubmatch(halKepeg)
	if idRenc == nil || idKepeg == nil {
		t.Fatal("tautan unduh tidak ditemukan")
	}
	// Unduh milik sendiri: isi sama, lampiran, tanpa sniffing.
	code, body, h := renc.get(t, "/dinkes/brankas/"+idRenc[1]+"/unduh", nil)
	if code != http.StatusOK || body != string(isiRenc) || h.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment;") || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("unduh sendiri = %d %q %q", code, h.Get("Content-Type"), h.Get("Content-Disposition"))
	}
	// Unduh lintas bidang: 403 (juga bila menebak id).
	if code, _, _ := renc.get(t, "/dinkes/brankas/"+idKepeg[1]+"/unduh", nil); code != http.StatusForbidden {
		t.Errorf("perencanaan mengunduh absensi = %d, want 403", code)
	}
	if code, _, _ := kepeg.get(t, "/dinkes/brankas/"+idRenc[1]+"/unduh", nil); code != http.StatusForbidden {
		t.Errorf("kepegawaian mengunduh KAK = %d, want 403", code)
	}
	if code, _, _ := renc.get(t, "/dinkes/brankas/00000000-0000-4000-8000-000000000000/unduh", nil); code != http.StatusNotFound {
		t.Errorf("id tak ada = %d, want 404", code)
	}
	if code, _ := kepeg.post(t, "/dinkes/brankas/"+idRenc[1]+"/batal", url.Values{"alasan": {"coba batalkan"}}, nil); code != http.StatusForbidden {
		t.Errorf("kepegawaian membatalkan KAK = %d, want 403", code)
	}
	// Peran lain tidak membuka brankas sama sekali.
	for _, user := range []string{"kapus1", "admin1", "gfk1", "labkesda1", "dokter1"} {
		k := masuk(t, srv, user)
		if code, _, _ := k.get(t, "/dinkes/brankas/"+idRenc[1]+"/unduh", nil); code != http.StatusForbidden {
			t.Errorf("%s mengunduh = %d, want 403", user, code)
		}
		if code, _, _ := unggahBerkas(t, k, "kak_tor_rab_bok", "a.pdf", "", isiRenc); code != http.StatusForbidden {
			t.Errorf("%s mengunggah = %d, want 403", user, code)
		}
	}
	// Pembatalan: alasan wajib; setelah batal tidak dapat diunduh tetapi tetap tercatat.
	if code, _ := renc.post(t, "/dinkes/brankas/"+idRenc[1]+"/batal", url.Values{"alasan": {"x"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("alasan pendek = %d", code)
	}
	if code, _ := renc.post(t, "/dinkes/brankas/"+idRenc[1]+"/batal", url.Values{"alasan": {"salah unggah versi"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("batal = %d", code)
	}
	if code, _, _ := renc.get(t, "/dinkes/brankas/"+idRenc[1]+"/unduh", nil); code != http.StatusUnprocessableEntity {
		t.Errorf("unduh berkas dibatalkan = %d, want 422", code)
	}
	if _, p, _ := renc.get(t, "/dinkes/brankas?kategori=kak_tor_rab_bok", nil); !strings.Contains(p, "Dibatalkan") || !strings.Contains(p, "salah unggah versi") {
		t.Error("berkas dibatalkan harus tetap tampil dengan alasannya")
	}
	// Jejak: unduhan, penolakan, dan pembatalan tercatat dengan peran aktif.
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	for _, want := range []string{"DOWNLOAD_VAULT_DOC", "DENIED DOWNLOAD_VAULT_DOC", "UPLOAD_VAULT_DOC", "CANCEL_VAULT_DOC"} {
		if !strings.Contains(jejak, want) {
			t.Errorf("jejak aktivitas tidak memuat %q", want)
		}
	}
}
