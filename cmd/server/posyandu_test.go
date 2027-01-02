package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/xuri/excelize/v2"
)

func masukKader(t *testing.T, k *klien) {
	t.Helper()
	if code, page, _ := k.get(t, "/login/posyandu", nil); code != http.StatusOK || !strings.Contains(page, "kader1") {
		t.Fatalf("halaman masuk e-Posyandu = %d, harus menyebut akun contoh kader1", code)
	}
	code, body, _ := k.do(t, k.tahan, http.MethodPost, "/login/posyandu", url.Values{"username": {"kader1"}, "password": {"demo"}, "unit": {"Puskesmas Mantangai"}}, nil)
	if code != http.StatusOK || !strings.Contains(body, `"/rme/posyandu"`) {
		t.Fatalf("masuk lewat portal e-Posyandu = %d %s", code, body)
	}
}

var reMutasiForm = regexp.MustCompile(`name="client_mutation_id" value="([0-9a-f]{32})"`)

// TestPosyanduAlurKader: kader masuk lewat portal e-Posyandu, mencari sasaran, mencatat penimbangan balita satu kali
// walau formulir terkirim ulang, melihat hasil sederhana tanpa nama program sensitif, dan mengunduh cadangan.
func TestPosyanduAlurKader(t *testing.T) {
	srv := testServer(t)
	k := tamu(t, srv)
	masukKader(t, k)
	code, page, _ := k.get(t, "/rme/posyandu", nil)
	if code != http.StatusOK || !strings.Contains(page, "Posyandu Anggrek") || !strings.Contains(page, "Desa Pulau Kaladan") {
		t.Fatalf("beranda e-Posyandu = %d", code)
	}
	for _, want := range []string{`class="app m-app"`, `aria-label="Menu e-Posyandu"`, `href="/login/posyandu"`, "Ibu hamil", "Remaja", "Pra-lansia dan lansia"} {
		if !strings.Contains(page, want) {
			t.Errorf("beranda e-Posyandu tanpa %q", want)
		}
	}
	if strings.Contains(page, `href="/rme/pustu"`) || strings.Contains(page, `id="menubar"`) {
		t.Error("beranda e-Posyandu tidak memakai menu Pustu atau bilah menu RME")
	}
	_, page, _ = k.get(t, "/rme/posyandu?kelompok=BALITA&q=9999000000000011", nil)
	if !strings.Contains(page, "Aisyah Balita Dummy") || !strings.Contains(page, "/rme/posyandu/catat/BALITA/P-0011") {
		t.Fatal("balita contoh harus ditemukan dengan tombol Catat Balita")
	}
	if strings.Contains(page, "/rme/posyandu/catat/BUMIL/P-0011") {
		t.Error("balita tidak boleh ditawarkan kelompok ibu hamil")
	}
	_, page, _ = k.get(t, "/rme/posyandu/catat/BALITA/P-0011", nil)
	m := reMutasiForm.FindStringSubmatch(page)
	if m == nil {
		t.Fatal("formulir catat tanpa client_mutation_id")
	}
	form := url.Values{"client_mutation_id": {m[1]}, "bb": {"8,0"}, "tb": {"78"}, "cara_ukur": {"Berdiri"}}
	code, _, h := k.do(t, k.tahan, http.MethodPost, "/rme/posyandu/catat/BALITA/P-0011", form, nil)
	lok := h.Get("Location")
	if code != http.StatusSeeOther || !strings.HasPrefix(lok, "/rme/posyandu/hasil/PSY-") {
		t.Fatalf("simpan catatan = %d %q", code, lok)
	}
	// Kiriman ulang (tombol Simpan ditekan dua kali, atau sinyal putus lalu dikirim lagi).
	code, _, h = k.do(t, k.tahan, http.MethodPost, "/rme/posyandu/catat/BALITA/P-0011", form, nil)
	if code != http.StatusSeeOther || h.Get("Location") != lok+"?ulang=1" {
		t.Errorf("kiriman ulang = %d %q, want catatan yang sama", code, h.Get("Location"))
	}
	_, page, _ = k.get(t, lok, nil)
	if !strings.Contains(page, "Catatan tersimpan") || !strings.Contains(page, "Perlu dirujuk ke nakes") || !strings.Contains(page, "Rujuk ke nakes (Pustu/Puskesmas)") {
		t.Error("hasil balita berat badan kurang harus menyarankan rujuk ke nakes")
	}
	for _, larang := range []string{"Tuberkulosis", "mantoux", "PMT lokal", "9999000000000011"} {
		if strings.Contains(page, larang) {
			t.Errorf("halaman hasil kader memuat %q", larang)
		}
	}
	_, page, _ = k.get(t, "/rme/posyandu", nil)
	if n := strings.Count(page, "/rme/posyandu/hasil/PSY-"); n != 1 {
		t.Errorf("daftar hari ini memuat %d catatan, want 1 (tanpa catatan ganda)", n)
	}
	// Daftar kunjungan rumah: nama, alamat, dan tindakan generik saja; hasil "ditemui" menutup tindak lanjut.
	if !strings.Contains(page, "/rme/posyandu/kunjungan") {
		t.Error("beranda harus menautkan daftar kunjungan rumah")
	}
	_, page, _ = k.get(t, "/rme/posyandu/kunjungan", nil)
	if !strings.Contains(page, "Aisyah Balita Dummy") || !strings.Contains(page, "Ingatkan datang ke Pustu atau Puskesmas") {
		t.Fatal("balita yang perlu dirujuk harus ada di daftar kunjungan rumah")
	}
	for _, larang := range []string{"Berat badan kurang", "Pendek", "Gizi", "9999000000000011", "0009990000011"} {
		if strings.Contains(page, larang) {
			t.Errorf("daftar kunjungan rumah memuat %q", larang)
		}
	}
	mk := reMutasiForm.FindStringSubmatch(page)
	if mk == nil {
		t.Fatal("formulir kunjungan rumah tanpa client_mutation_id")
	}
	code, _, h = k.do(t, k.tahan, http.MethodPost, "/rme/posyandu/kunjungan/P-0011", url.Values{"client_mutation_id": {mk[1]}, "kode": {"KR-RUJUK"}, "hasil": {"DITEMUI"}}, nil)
	if code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "ok=1") {
		t.Errorf("simpan kunjungan rumah = %d %q", code, h.Get("Location"))
	}
	if _, page, _ = k.get(t, "/rme/posyandu/kunjungan", nil); strings.Contains(page, "Aisyah Balita Dummy") {
		t.Error("sasaran yang sudah ditemui seharusnya keluar dari daftar kunjungan rumah")
	}
	// Kelompok tidak cocok umur ditolak.
	code, _, h = k.do(t, k.tahan, http.MethodGet, "/rme/posyandu/catat/LANSIA/P-0011", nil, nil)
	if code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "galat=") {
		t.Errorf("balita di kelompok lansia = %d %q", code, h.Get("Location"))
	}
	code, body, hh := k.get(t, "/rme/posyandu/cadangan.json", nil)
	if code != http.StatusOK || !strings.Contains(hh.Get("Content-Disposition"), "attachment") {
		t.Fatalf("cadangan = %d", code)
	}
	var cad struct {
		Posyandu string
		Catatan  []struct{ Nama, Kelompok string }
	}
	if err := json.Unmarshal([]byte(body), &cad); err != nil || cad.Posyandu != "Posyandu Anggrek" || len(cad.Catatan) != 1 || cad.Catatan[0].Nama != "Aisyah Balita Dummy" {
		t.Errorf("isi cadangan = %+v (%v)", cad, err)
	}
	if strings.Contains(body, "9999000000000011") {
		t.Error("cadangan kader tidak boleh memuat NIK")
	}
	// Sasaran baru tanpa NIK wajib mengisi data ibu kandung atau wali (ASIK 3.5.0), lalu langsung dapat dicari,
	// juga dengan NIK ibu kandung.
	bayi := url.Values{"nama": {"Bayi Posyandu Dummy"}, "jk": {"L"}, "tempat_lahir": {"Mantangai"},
		"tgl_lahir": {"2026-06-01"}, "alamat": {"RT 01"}, "desa": {"Pulau Kaladan"}}
	if code, page := k.post(t, "/rme/posyandu/baru", bayi, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "nama ibu kandung atau nama wali") {
		t.Errorf("sasaran tanpa NIK dan tanpa data ibu/wali = %d, want ditolak", code)
	}
	bayi.Set("nama_ibu", "Ibu Bayi Dummy")
	bayi.Set("nik_ibu", "9999000000001234")
	code, _, h = k.do(t, k.tahan, http.MethodPost, "/rme/posyandu/baru", bayi, nil)
	if code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "ok=baru") {
		t.Fatalf("sasaran baru = %d %q", code, h.Get("Location"))
	}
	if _, page, _ = k.get(t, h.Get("Location"), nil); !strings.Contains(page, "Bayi Posyandu Dummy") {
		t.Error("sasaran baru harus langsung ditemukan")
	}
	if _, page, _ = k.get(t, "/rme/posyandu?q=9999000000001234", nil); !strings.Contains(page, "Bayi Posyandu Dummy") {
		t.Error("sasaran tanpa NIK harus dapat dicari dengan NIK ibu kandung")
	}
}

// TestPosyanduBatasPeran: kader tidak membuka layar klinis, loket, Pustu, atau laporan; peran lain tidak membuka
// e-Posyandu; Puskesmas induk melihat rekap per Posyandu dengan baris nol.
func TestPosyanduBatasPeran(t *testing.T) {
	srv := testServer(t)
	k := tamu(t, srv)
	masukKader(t, k)
	for _, p := range []string{"/rme/poli", "/rme/poli/periksa/V-0001", "/rme/loket", "/rme/loket/pasien/P-0001", "/rme/pustu", "/rme/laporan/posyandu", "/rme/apotek", "/rme/lab", "/rme/igd"} {
		if code, _, _ := k.get(t, p, nil); code != http.StatusForbidden {
			t.Errorf("kader membuka %s = %d, want 403", p, code)
		}
	}
	for _, u := range []string{"bidan1", "pustu1", "loket1"} {
		if code, _, _ := masuk(t, srv, u).get(t, "/rme/posyandu", nil); code != http.StatusForbidden {
			t.Errorf("%s membuka e-Posyandu = %d, want 403", u, code)
		}
	}
	_, page, _ := k.get(t, "/rme/posyandu/catat/BALITA/P-0011", nil)
	m := reMutasiForm.FindStringSubmatch(page)
	if m == nil {
		t.Fatal("formulir catat tanpa client_mutation_id")
	}
	k.post(t, "/rme/posyandu/catat/BALITA/P-0011", url.Values{"client_mutation_id": {m[1]}, "bb": {"12,5"}, "tb": {"90"}, "cara_ukur": {"Berdiri"}}, nil)
	kp := masuk(t, srv, "kapus1")
	code, page, _ := kp.get(t, "/rme/laporan/posyandu", nil)
	if code != http.StatusOK || !strings.Contains(page, "Posyandu Anggrek") || !strings.Contains(page, "Rekap Posyandu") {
		t.Fatalf("rekap Posyandu untuk Kapus = %d", code)
	}
	if strings.Count(page, "<tr>") < 3 {
		t.Error("rekap harus mencantumkan Posyandu tanpa catatan (zero reporting)")
	}
	if strings.Contains(page, "Aisyah") {
		t.Error("rekap Posyandu hanya agregat, tanpa nama sasaran")
	}
}

func kirimLuring(t *testing.T, k *klien, isi string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, k.srv.URL+"/rme/posyandu/sinkron", strings.NewReader(isi))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Autosave", "1")
	resp, err := k.tahan.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

type jawabSinkron struct {
	Hasil []struct {
		ID, Status, Pesan, Hasil string
		Rujuk                    bool
	}
}

// TestPosyanduTanpaSinyal: halaman tanpa sinyal dan service worker tersedia untuk kader; antrean dari HP diterima
// sekali saja (client_mutation_id), catatan bertanggal mundur ditandai BACKDATE_ENTRY, dan isian tidak sah ditolak
// per catatan tanpa menggagalkan catatan lain. Daftar sasaran untuk HP berkolom minimum.
func TestPosyanduTanpaSinyal(t *testing.T) {
	srv := testServer(t)
	k := tamu(t, srv)
	masukKader(t, k)
	code, page, _ := k.get(t, "/rme/posyandu/luring", nil)
	if code != http.StatusOK || !strings.Contains(page, `id="luring"`) || !strings.Contains(page, `data-pengguna="demo-kader1"`) || !strings.Contains(page, `data-idle-ms="0"`) {
		t.Fatalf("halaman tanpa sinyal = %d", code)
	}
	code, sw, h := k.get(t, "/rme/posyandu/sw.js", nil)
	if code != http.StatusOK || !strings.Contains(h.Get("Content-Type"), "javascript") || !strings.Contains(sw, "e-posyandu-v1") {
		t.Errorf("service worker = %d %q", code, h.Get("Content-Type"))
	}
	kemarin := time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339)
	lama := time.Now().Add(-40 * 24 * time.Hour).UTC().Format(time.RFC3339)
	isi := `{"catatan":[
		{"id":"6f1c2a3b-4d5e-4f60-8a7b-9c0d1e2f3a4b","pasien":"P-0011","kelompok":"BALITA","waktu":"` + kemarin + `","isian":{"bb":"8,0","tb":"78","cara_ukur":"Berdiri"}},
		{"id":"7f1c2a3b-4d5e-4f60-8a7b-9c0d1e2f3a4b","pasien":"P-0011","kelompok":"BALITA","waktu":"` + kemarin + `","isian":{"tb":"78"}},
		{"id":"8f1c2a3b-4d5e-4f60-8a7b-9c0d1e2f3a4b","pasien":"P-0011","kelompok":"LANSIA","waktu":"` + kemarin + `","isian":{"bb":"50"}},
		{"id":"9f1c2a3b-4d5e-4f60-8a7b-9c0d1e2f3a4b","pasien":"P-0011","kelompok":"BALITA","waktu":"` + lama + `","isian":{"bb":"8,0"}}]}`
	code, body := kirimLuring(t, k, isi)
	var j jawabSinkron
	if err := json.Unmarshal([]byte(body), &j); err != nil || code != http.StatusOK || len(j.Hasil) != 4 {
		t.Fatalf("sinkron = %d %s", code, body)
	}
	if j.Hasil[0].Status != "tersimpan" || !j.Hasil[0].Rujuk || !strings.HasPrefix(j.Hasil[0].Hasil, "/rme/posyandu/hasil/PSY-") {
		t.Errorf("catatan sah = %+v", j.Hasil[0])
	}
	for i, alasan := range []string{"wajib", "kelompok", "31 hari"} {
		if x := j.Hasil[i+1]; x.Status != "ditolak" || !strings.Contains(x.Pesan, alasan) {
			t.Errorf("catatan %d = %+v, want ditolak (%s)", i+2, x, alasan)
		}
	}
	// Kiriman ulang (sinyal putus sebelum jawaban diterima HP).
	code, body = kirimLuring(t, k, isi)
	j = jawabSinkron{}
	if err := json.Unmarshal([]byte(body), &j); err != nil || code != http.StatusOK || j.Hasil[0].Status != "sudah" {
		t.Errorf("kiriman ulang = %d %s", code, body)
	}
	if _, page, _ = k.get(t, j.Hasil[0].Hasil, nil); !strings.Contains(page, "Aisyah Balita Dummy") {
		t.Error("hasil catatan luring harus dapat dibuka kader")
	}
	// Daftar sasaran untuk HP: termasuk sasaran yang pernah dicatat di Posyandu ini, tanpa NIK atau alamat.
	code, body, _ = k.get(t, "/rme/posyandu/luring/data.json", nil)
	if code != http.StatusOK || !strings.Contains(body, `"P-0011"`) || !strings.Contains(body, `"kedaluwarsa"`) {
		t.Fatalf("daftar sasaran = %d", code)
	}
	for _, larang := range []string{"9999000000000011", "0812", "0009990000011", "Perlu dirujuk", "kurang"} {
		if strings.Contains(body, larang) {
			t.Errorf("daftar sasaran HP memuat %q", larang)
		}
	}
	var dl struct {
		Sasaran   []map[string]any
		Kunjungan []struct{ Nama, Alamat, Tindakan string }
	}
	if err := json.Unmarshal([]byte(body), &dl); err != nil {
		t.Fatal(err)
	}
	for _, s := range dl.Sasaran {
		for kolom := range s {
			if kolom != "id" && kolom != "nama" && kolom != "jk" && kolom != "umur" && kolom != "kelompok" {
				t.Errorf("daftar sasaran HP memuat kolom %q", kolom)
			}
		}
	}
	// Sasaran yang perlu dirujuk ikut di daftar kunjungan rumah dengan tindakan generik.
	if len(dl.Kunjungan) != 1 || dl.Kunjungan[0].Nama != "Aisyah Balita Dummy" || dl.Kunjungan[0].Tindakan != "Ingatkan datang ke Pustu atau Puskesmas" {
		t.Errorf("kunjungan rumah di daftar HP = %+v", dl.Kunjungan)
	}
	if code, _ := kirimLuring(t, tamu(t, srv), isi); code != http.StatusUnauthorized {
		t.Errorf("sinkron tanpa sesi = %d, want 401", code)
	}
	if code, _, _ := k.do(t, k.tahan, http.MethodPost, "/rme/posyandu/sinkron", url.Values{"catatan": {"x"}}, nil); code != http.StatusUnsupportedMediaType {
		t.Errorf("sinkron berformat formulir = %d, want 415", code)
	}
	if code, _ := kirimLuring(t, masuk(t, srv, "bidan1"), isi); code != http.StatusForbidden {
		t.Errorf("bidan mengirim antrean Posyandu = %d, want 403", code)
	}
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	for _, want := range []string{"BACKDATE_ENTRY", "EXPORT_DATA"} {
		if !strings.Contains(jejak, want) {
			t.Errorf("jejak aktivitas tanpa %s", want)
		}
	}
}

func unggahImpor(t *testing.T, k *klien, kelompok, nama string, isi []byte) (int, string, http.Header) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := mw.WriteField("kelompok", kelompok); err != nil {
		t.Fatal(err)
	}
	fw, err := mw.CreateFormFile("berkas", nama)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(isi); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, k.srv.URL+"/rme/posyandu/impor", &buf)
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

var reToken = regexp.MustCompile(`name="token" value="([0-9a-f]{32})"`)

// TestPosyanduImporExcel: template resmi diunduh, diisi, diunggah; pratinjau Hijau/Kuning/Merah tanpa menyimpan;
// baris hijau dan kuning disimpan; unggah ulang berkas yang sama ditolak sebagai duplikat (AGENTS 3.10).
func TestPosyanduImporExcel(t *testing.T) {
	srv := testServer(t)
	k := tamu(t, srv)
	masukKader(t, k)
	code, tpl, h := k.get(t, "/rme/posyandu/impor/templat/BALITA.xlsx", nil)
	if code != http.StatusOK || !strings.Contains(h.Get("Content-Disposition"), "template-posyandu-balita.xlsx") {
		t.Fatalf("unduh template = %d", code)
	}
	f, err := excelize.OpenReader(strings.NewReader(tpl))
	if err != nil {
		t.Fatal(err)
	}
	judul, err := f.GetRows("Data")
	if err != nil || len(judul) != 1 {
		t.Fatalf("template: %v %v", judul, err)
	}
	kol := map[string]int{}
	for i, j := range judul[0] {
		kol[j] = i + 1
	}
	isi := func(baris int, nilai map[string]string) {
		for j, v := range nilai {
			sel, _ := excelize.CoordinatesToCellName(kol[j], baris)
			if err := f.SetCellStr("Data", sel, v); err != nil {
				t.Fatal(err)
			}
		}
	}
	tgl := func(hari int) string { return time.Now().In(loket.WIB).AddDate(0, 0, -hari).Format("02/01/2006") }
	isi(2, map[string]string{"NIK atau No. RM": "9999000000000011", "Tanggal kegiatan (DD/MM/YYYY)": tgl(3), "Berat badan (kg)": "11,5", "Panjang/tinggi badan (cm)": "88", "Cara ukur panjang/tinggi": "Berdiri"})
	isi(3, map[string]string{"NIK atau No. RM": "9999000000000099", "Tanggal kegiatan (DD/MM/YYYY)": tgl(3), "Berat badan (kg)": "10"})
	isi(4, map[string]string{"NIK atau No. RM": "9999000000000011", "Tanggal kegiatan (DD/MM/YYYY)": tgl(3), "Berat badan (kg)": "11,6"})
	isi(5, map[string]string{"NIK atau No. RM": "9999000000000011", "Nama (untuk pengecekan)": "Siti", "Tanggal kegiatan (DD/MM/YYYY)": tgl(1), "Berat badan (kg)": "11,7"})
	isi(6, map[string]string{"NIK atau No. RM": "9999000000000011", "Tanggal kegiatan (DD/MM/YYYY)": tgl(2), "Berat badan (kg)": "140"})
	// Bayi yang lahir 10 hari lalu: kegiatan 20 hari lalu mendahului tanggal lahir (uji validitas).
	_, _, hb := k.do(t, k.tahan, http.MethodPost, "/rme/posyandu/baru", url.Values{"nama": {"Bayi Impor Dummy"}, "jk": {"P"}, "tempat_lahir": {"Mantangai"},
		"tgl_lahir": {time.Now().In(loket.WIB).AddDate(0, 0, -10).Format("2006-01-02")}, "alamat": {"RT 02"}, "desa": {"Pulau Kaladan"}, "nama_ibu": {"Ibu Impor Dummy"}}, nil)
	rm := regexp.MustCompile(`RM-\d+`).FindString(hb.Get("Location"))
	if rm == "" {
		t.Fatalf("sasaran bayi untuk uji impor: %q", hb.Get("Location"))
	}
	isi(7, map[string]string{"NIK atau No. RM": rm, "Tanggal kegiatan (DD/MM/YYYY)": tgl(20), "Berat badan (kg)": "3,2"})
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	berkas := buf.Bytes()

	code, page, _ := unggahImpor(t, k, "BALITA", "penimbangan.xlsx", berkas)
	if code != http.StatusOK || !strings.Contains(page, "Pratinjau impor") {
		t.Fatalf("pratinjau = %d", code)
	}
	for _, want := range []string{"Merah 4", "tidak ditemukan", "sebelum tanggal lahir", "baris 2 berkas ini", "berbeda dengan data Puskesmas", "Berat badan harus angka"} {
		if !strings.Contains(page, want) {
			t.Errorf("pratinjau tanpa %q", want)
		}
	}
	if strings.Contains(page, "9999000000000011") {
		t.Error("pratinjau tidak boleh menampilkan NIK")
	}
	// Pratinjau belum menyimpan apa pun.
	if _, hari, _ := k.get(t, "/rme/posyandu/kunjungan", nil); strings.Contains(hari, "Aisyah") {
		t.Error("pratinjau tidak boleh menyimpan catatan")
	}
	m := reToken.FindStringSubmatch(page)
	if m == nil {
		t.Fatal("pratinjau tanpa token simpan")
	}
	code, _, h = k.do(t, k.tahan, http.MethodPost, "/rme/posyandu/impor/simpan", url.Values{"token": {m[1]}}, nil)
	if code != http.StatusSeeOther || h.Get("Location") != "/rme/posyandu/impor?ok=2&sudah=0" {
		t.Fatalf("simpan impor = %d %q", code, h.Get("Location"))
	}
	if code, _, h = k.do(t, k.tahan, http.MethodPost, "/rme/posyandu/impor/simpan", url.Values{"token": {m[1]}}, nil); !strings.Contains(h.Get("Location"), "galat=") {
		t.Errorf("token dipakai dua kali = %d %q", code, h.Get("Location"))
	}
	// Unggah ulang berkas yang sama: kedua baris yang tadi tersimpan kini duplikat.
	_, page, _ = unggahImpor(t, k, "BALITA", "penimbangan.xlsx", berkas)
	if !strings.Contains(page, "Merah 6") || !strings.Contains(page, "sudah ada") || reToken.MatchString(page) {
		t.Error("unggah ulang berkas yang sama harus ditolak sebagai duplikat")
	}
	if code, _, h = unggahImpor(t, k, "BALITA", "penimbangan.csv", berkas); code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "galat=") {
		t.Errorf("berkas bukan .xlsx = %d %q", code, h.Get("Location"))
	}
	if code, _, h = unggahImpor(t, k, "BALITA", "palsu.xlsx", []byte("bukan excel sama sekali")); code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "galat=") {
		t.Errorf("berkas palsu = %d %q", code, h.Get("Location"))
	}
	if code, _, _ := unggahImpor(t, masuk(t, srv, "bidan1"), "BALITA", "penimbangan.xlsx", berkas); code != http.StatusForbidden {
		t.Errorf("bidan mengimpor ke e-Posyandu = %d, want 403", code)
	}
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	for _, want := range []string{"IMPORT_EXCEL", "excel_import", "penimbangan.xlsx"} {
		if !strings.Contains(jejak, want) {
			t.Errorf("jejak aktivitas tanpa %q", want)
		}
	}
}

// TestKualitasDataIndividu: Kapus melihat nilai empat dimensi Juknis Pusdatin untuk individu yang dilayani bulan ini,
// tanpa nama atau NIK di daftar perbaikan; kader dan loket tidak membuka halaman ini.
func TestKualitasDataIndividu(t *testing.T) {
	srv := testServer(t)
	kp := masuk(t, srv, "kapus1")
	code, page, _ := kp.get(t, "/rme/laporan/kualitas-data", nil)
	if code != http.StatusOK {
		t.Fatalf("kualitas data = %d", code)
	}
	for _, want := range []string{"Keunikan", "Kelengkapan", "Akurasi", "Validitas", "Tabel 2.1"} {
		if !strings.Contains(page, want) {
			t.Errorf("halaman kualitas data tanpa %q", want)
		}
	}
	for _, larang := range []string{"Siti Aminah", "9999000000000001"} {
		if strings.Contains(page, larang) {
			t.Errorf("halaman kualitas data memuat %q", larang)
		}
	}
	k := tamu(t, srv)
	masukKader(t, k)
	if code, _, _ := k.get(t, "/rme/laporan/kualitas-data", nil); code != http.StatusForbidden {
		t.Errorf("kader membuka kualitas data = %d, want 403", code)
	}
}

// TestRekapMingguanKader: kader melapor angka mingguan; nakes Pustu melihat status laporan Posyandu di desanya; peran
// lain ditolak.
func TestRekapMingguanKader(t *testing.T) {
	srv := testServer(t)
	kader := masuk(t, srv, "kader1")
	code, page, _ := kader.get(t, "/rme/posyandu/rekap-mingguan", nil)
	if code != http.StatusOK || !strings.Contains(page, "Rekap mingguan kunjungan rumah") || !strings.Contains(page, "Bergejala TBC atau malaria") {
		t.Fatalf("form rekap mingguan = %d", code)
	}
	m := regexp.MustCompile(`name="client_mutation_id" value="([0-9a-f]{32})"`).FindStringSubmatch(page)
	mg := regexp.MustCompile(`name="minggu" value="(\d{4}-\d{2}-\d{2})"`).FindStringSubmatch(page)
	if m == nil || mg == nil {
		t.Fatal("form rekap harus memuat client_mutation_id dan minggu")
	}
	isi := url.Values{"client_mutation_id": {m[1]}, "minggu": {mg[1]}, "tidak_akses": {"2"}, "tidak_patuh": {"1"}, "tanda_bahaya": {"0"}, "gejala_tb_malaria": {"3"}}
	code, _, h := kader.do(t, kader.tahan, http.MethodPost, "/rme/posyandu/rekap-mingguan", isi, nil)
	if code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "ok=1") {
		t.Fatalf("simpan rekap = %d ke %q", code, h.Get("Location"))
	}
	_, page, _ = kader.get(t, "/rme/posyandu/rekap-mingguan?minggu="+mg[1], nil)
	if !strings.Contains(page, "Sudah dilapor") || !strings.Contains(page, `id="tidak_akses" name="tidak_akses" inputmode="numeric" required value="2"`) {
		t.Error("rekap tersimpan harus tampil kembali")
	}
	isi.Set("client_mutation_id", "0123456789abcdef0123456789abcdef")
	isi.Set("tanda_bahaya", "1000")
	if _, _, h := kader.do(t, kader.tahan, http.MethodPost, "/rme/posyandu/rekap-mingguan", isi, nil); !strings.Contains(h.Get("Location"), "galat=") {
		t.Errorf("jumlah di luar batas harus ditolak: %q", h.Get("Location"))
	}

	pu := tamu(t, srv)
	if code, j, _ := pu.masukCoba(t, "pustu1", "demo"); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk pustu1 = %d", code)
	}
	code, page, _ = pu.get(t, "/rme/pustu/rekap-kader", nil)
	if code != http.StatusOK || !strings.Contains(page, "Laporan mingguan kader") || !strings.Contains(page, "Posyandu di desa ini sudah melapor") {
		t.Errorf("rekap kader untuk Pustu = %d", code)
	}
	if code, _, _ := pu.get(t, "/rme/posyandu/rekap-mingguan", nil); code != http.StatusForbidden {
		t.Errorf("form rekap untuk nakes Pustu = %d, want 403", code)
	}
	if code, _, _ := kader.get(t, "/rme/pustu/rekap-kader", nil); code != http.StatusForbidden {
		t.Errorf("rekap kader untuk kader = %d, want 403", code)
	}
}

// TestPosyanduOtorisasiLengkap memeriksa penolakan tamu (303 / 401 untuk X-Autosave), seluruh peran non-kader (403,
// atau 303 ke /labkesda untuk GET labkesda1) pada seluruh rute /rme/posyandu*, serta otorisasi /rme/laporan/posyandu.
func TestPosyanduOtorisasiLengkap(t *testing.T) {
	srv := testServer(t)
	rutePosyandu := []struct {
		method, path string
		form         url.Values
	}{
		{http.MethodGet, "/rme/posyandu", nil},
		{http.MethodGet, "/rme/posyandu/catat/BALITA/P-0011", nil},
		{http.MethodPost, "/rme/posyandu/catat/BALITA/P-0011", url.Values{"bb": {"10"}}},
		{http.MethodGet, "/rme/posyandu/hasil/PSY-TIDAK-ADA", nil},
		{http.MethodGet, "/rme/posyandu/baru", nil},
		{http.MethodPost, "/rme/posyandu/baru", url.Values{"nama": {"Uji"}}},
		{http.MethodGet, "/rme/posyandu/cadangan.json", nil},
		{http.MethodGet, "/rme/posyandu/kunjungan", nil},
		{http.MethodPost, "/rme/posyandu/kunjungan/P-0011", url.Values{"kode": {"KR-RUJUK"}}},
		{http.MethodGet, "/rme/posyandu/rekap-mingguan", nil},
		{http.MethodPost, "/rme/posyandu/rekap-mingguan", url.Values{"minggu": {"2026-12-14"}}},
		{http.MethodGet, "/rme/posyandu/impor", nil},
		{http.MethodGet, "/rme/posyandu/impor/templat/BALITA.xlsx", nil},
		{http.MethodPost, "/rme/posyandu/impor", nil},
		{http.MethodPost, "/rme/posyandu/impor/simpan", url.Values{"token": {"abc"}}},
		{http.MethodGet, "/rme/posyandu/luring", nil},
		{http.MethodGet, "/rme/posyandu/luring/data.json", nil},
		{http.MethodPost, "/rme/posyandu/sinkron", url.Values{"catatan": {"[]"}}},
		{http.MethodGet, "/rme/posyandu/sw.js", nil},
	}

	// Tamu belum masuk -> 303 ke /login/rme?next=... (dan 401 bila X-Autosave: 1).
	anon := tamu(t, srv)
	for _, rt := range append(rutePosyandu, struct {
		method, path string
		form         url.Values
	}{http.MethodGet, "/rme/laporan/posyandu", nil}) {
		code, _, h := anon.do(t, anon.tahan, rt.method, rt.path, rt.form, nil)
		loc := h.Get("Location")
		if code != http.StatusSeeOther || !strings.HasPrefix(loc, "/login/rme?next=") {
			t.Errorf("tamu %s %s = %d loc=%q, want 303 ke /login/rme", rt.method, rt.path, code, loc)
		}
	}
	if code, _ := kirimLuring(t, anon, `{"catatan":[]}`); code != http.StatusUnauthorized {
		t.Errorf("tamu sinkron X-Autosave = %d, want 401", code)
	}

	// Seluruh peran non-kader -> 403 pada seluruh rute /rme/posyandu* (labkesda1 GET diarahkan 303 ke /labkesda).
	nonKader := []string{
		"loket1", "dokter1", "perawat1", "bidan1", "apoteker1", "lab1", "kapus1", "admin1",
		"dinkes1", "admindinkes1", "dinkes0", "gfk1", "labkesda1", "pustu1",
	}
	for _, user := range nonKader {
		k := masuk(t, srv, user)
		for _, rt := range rutePosyandu {
			code, _, h := k.do(t, k.tahan, rt.method, rt.path, rt.form, nil)
			if user == "labkesda1" && rt.method == http.MethodGet {
				if code != http.StatusSeeOther || h.Get("Location") != "/labkesda" {
					t.Errorf("%s %s %s = %d loc=%q, want 303 ke /labkesda", user, rt.method, rt.path, code, h.Get("Location"))
				}
				continue
			}
			if code != http.StatusForbidden {
				t.Errorf("%s %s %s = %d, want 403", user, rt.method, rt.path, code)
			}
		}
	}

	// /rme/laporan/posyandu: 200 untuk kapus1/admin1/dinkes1; 403 untuk peran lain (labkesda1 -> 303 ke /labkesda).
	for _, user := range []string{"kapus1", "admin1", "dinkes1"} {
		k := masuk(t, srv, user)
		if code, _, _ := k.getTahan(t, "/rme/laporan/posyandu"); code != http.StatusOK {
			t.Errorf("%s GET /rme/laporan/posyandu = %d, want 200", user, code)
		}
	}
	for _, user := range []string{"kader1", "pustu1", "loket1", "dokter1", "perawat1", "apoteker1", "lab1", "gfk1", "dinkes0"} {
		k := masuk(t, srv, user)
		if code, _, _ := k.getTahan(t, "/rme/laporan/posyandu"); code != http.StatusForbidden {
			t.Errorf("%s GET /rme/laporan/posyandu = %d, want 403", user, code)
		}
	}
	if code, _, h := masuk(t, srv, "labkesda1").getTahan(t, "/rme/laporan/posyandu"); code != http.StatusSeeOther || h.Get("Location") != "/labkesda" {
		t.Errorf("labkesda1 GET /rme/laporan/posyandu = %d loc=%q, want 303 ke /labkesda", code, h.Get("Location"))
	}
}

// TestPosyanduIsolasiCookieUnitDanSesi memastikan manipulasi cookie rme-unit diabaikan untuk kader1, pendaftaran
// sasaran baru ke desa unit lain ditolak, dan sinkronisasi pasien luar unit ditolak.
func TestPosyanduIsolasiCookieUnitDanSesi(t *testing.T) {
	srv := testServer(t)
	k := tamu(t, srv)
	masukKader(t, k)

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	k.ikuti.Jar.SetCookies(u, []*http.Cookie{{Name: auth.CookieUnit, Value: "pkm-palingkau", Path: "/"}})
	code, page, _ := k.get(t, "/rme/posyandu", nil)
	if code != http.StatusOK || !strings.Contains(page, "Posyandu Anggrek") || !strings.Contains(page, "Desa Pulau Kaladan") {
		t.Fatalf("beranda dengan cookie unit lain = %d, harus tetap Posyandu Anggrek / Pulau Kaladan", code)
	}

	// Sasaran baru dengan desa unit lain (Manusup) -> 422.
	luar := url.Values{
		"nama": {"Sasaran Luar Unit"}, "jk": {"L"}, "tempat_lahir": {"Kapuas"},
		"tgl_lahir": {"2025-06-01"}, "alamat": {"RT 01"}, "desa": {"Manusup"}, "nama_ibu": {"Ibu Luar"},
	}
	if code, _ := k.post(t, "/rme/posyandu/baru", luar, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("baru dengan desa unit lain = %d, want 422", code)
	}

	// Buat pasien milik desa unit lain lewat loket1 Palingkau/Lamunti lalu coba sinkron sebagai kader1.
	waktu := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	isi := `{"catatan":[{"id":"91000000-0000-4000-8000-000000000001","pasien":"P-TIDAK-DI-UNIT","kelompok":"BALITA","waktu":"` + waktu + `","isian":{"bb":"10,0"}}]}`
	code, body := kirimLuring(t, k, isi)
	var j jawabSinkron
	if err := json.Unmarshal([]byte(body), &j); err != nil || code != http.StatusOK || len(j.Hasil) != 1 || j.Hasil[0].Status != "ditolak" {
		t.Errorf("sinkron pasien luar unit = %d %s, want ditolak", code, body)
	}
}

// TestPosyanduKonkurensiHTTP memeriksa idempotensi sinkronisasi luring paralel serta akses baca paralel rute Posyandu.
func TestPosyanduKonkurensiHTTP(t *testing.T) {
	srv := testServer(t)
	k := tamu(t, srv)
	masukKader(t, k)
	kp := masuk(t, srv, "kapus1")

	raw, err := json.Marshal(map[string]any{"catatan": []map[string]any{{
		"id": "92000000-0000-4000-8000-000000000001", "pasien": "P-0011", "kelompok": "BALITA",
		"waktu": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339),
		"isian": map[string]string{"bb": "11,5", "tb": "88", "cara_ukur": "Berdiri"},
	}}})
	if err != nil {
		t.Fatal(err)
	}

	const n = 8
	status := make([]string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			req, reqErr := http.NewRequest(http.MethodPost, srv.URL+"/rme/posyandu/sinkron", bytes.NewReader(raw))
			if reqErr != nil {
				t.Errorf("req %d: %v", idx, reqErr)
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Autosave", "1")
			resp, doErr := k.tahan.Do(req)
			if doErr != nil {
				t.Errorf("do %d: %v", idx, doErr)
				return
			}
			b, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			var j jawabSinkron
			if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &j) != nil || len(j.Hasil) != 1 {
				t.Errorf("sinkron %d = %d %s", idx, resp.StatusCode, b)
				return
			}
			status[idx] = j.Hasil[0].Status
		}(i)
	}
	wg.Wait()

	simpan, sudah := 0, 0
	for _, st := range status {
		switch st {
		case "tersimpan":
			simpan++
		case "sudah":
			sudah++
		default:
			t.Errorf("status tak terduga: %q", st)
		}
	}
	if simpan != 1 || sudah != n-1 {
		t.Fatalf("hasil paralel = tersimpan:%d sudah:%d, want 1 dan %d", simpan, sudah, n-1)
	}

	var wgRead sync.WaitGroup
	baca := func(cl *klien, path string) {
		wgRead.Add(1)
		go func() {
			defer wgRead.Done()
			req, reqErr := http.NewRequest(http.MethodGet, srv.URL+path, nil)
			if reqErr != nil {
				t.Errorf("req %s: %v", path, reqErr)
				return
			}
			resp, doErr := cl.ikuti.Do(req)
			if doErr != nil {
				t.Errorf("do %s: %v", path, doErr)
				return
			}
			_, _ = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Errorf("GET %s paralel = %d", path, resp.StatusCode)
			}
		}()
	}
	for _, p := range []string{
		"/rme/posyandu", "/rme/posyandu/kunjungan", "/rme/posyandu/rekap-mingguan",
		"/rme/posyandu/impor", "/rme/posyandu/luring", "/rme/posyandu/luring/data.json",
		"/rme/posyandu/cadangan.json", "/rme/posyandu/sw.js",
	} {
		baca(k, p)
	}
	baca(kp, "/rme/laporan/posyandu")
	wgRead.Wait()
}
