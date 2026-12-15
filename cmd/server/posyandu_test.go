package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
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
	form := url.Values{"client_mutation_id": {m[1]}, "bb": {"9,0"}, "tb": {"80"}, "cara_ukur": {"Berdiri"}}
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
	// Sasaran baru langsung dapat dicari.
	code, _, h = k.do(t, k.tahan, http.MethodPost, "/rme/posyandu/baru", url.Values{"nama": {"Bayi Posyandu Dummy"}, "jk": {"L"}, "tempat_lahir": {"Mantangai"},
		"tgl_lahir": {"2026-06-01"}, "alamat": {"RT 01"}, "desa": {"Pulau Kaladan"}}, nil)
	if code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "ok=baru") {
		t.Fatalf("sasaran baru = %d %q", code, h.Get("Location"))
	}
	if _, page, _ = k.get(t, h.Get("Location"), nil); !strings.Contains(page, "Bayi Posyandu Dummy") {
		t.Error("sasaran baru harus langsung ditemukan")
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
