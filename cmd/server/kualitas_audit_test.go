package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// daftarkanPasienUji membuat pasien lewat Loket lalu mendaftarkannya berkunjung (agar masuk penilaian bulan ini).
func daftarkanPasienUji(t *testing.T, srv *httptest.Server, nama, nik, bpjs string) {
	t.Helper()
	loket := masuk(t, srv, "loket1")
	f := url.Values{"nama": {nama}, "jk": {"P"}, "tempat_lahir": {"Mantangai"}, "tgl_lahir": {"1991-05-17"},
		"nik": {nik}, "alamat": {"Jl. Contoh Kualitas No. 1"}, "desa": {"Mantangai Hilir"}}
	if bpjs != "" {
		f.Set("no_bpjs", bpjs)
	}
	_, _, h := loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/pasien-baru", f, nil)
	m := regexp.MustCompile(`^/rme/loket/daftar/(P-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("pasien baru %s gagal: %q", nama, h.Get("Location"))
	}
	_, _, h = loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/daftar/"+m[1], url.Values{
		"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"},
	}, nil)
	if !strings.HasPrefix(h.Get("Location"), "/rme/loket/tiket/") {
		t.Fatalf("daftar kunjungan %s gagal: %q", nama, h.Get("Location"))
	}
}

var (
	reNoRMKualitas   = regexp.MustCompile(`<td class="mono">([^<]+)</td>`)
	reBarisKualitas  = regexp.MustCompile(`(?s)<tr>(.*?)</tr>`)
	reRelasiKualitas = regexp.MustCompile(`sama dengan ([^;<]+);`)
)

// TestKualitasDataAuditDanSamaran: pembukaan tercatat sekali tanpa No. RM; Dinkes hanya melihat agregat tanpa
// No. RM; admin dan kapus tetap melihat tampilan lama.
func TestKualitasDataAuditDanSamaran(t *testing.T) {
	srv := testServer(t)
	daftarkanPasienUji(t, srv, "Ganda Satu Dummy", "9999000000551111", "0009990055111")
	daftarkanPasienUji(t, srv, "Ganda Dua Dummy", "9999000000552222", "0009990055111")

	admin := masuk(t, srv, "admin1")
	code, page, _ := admin.get(t, "/rme/laporan/kualitas-data", nil)
	if code != http.StatusOK || strings.Contains(page, "Terjadi gangguan") {
		t.Fatalf("admin membuka kualitas-data = %d", code)
	}
	var noRM []string
	// Relasi per baris <tr>: setiap baris duplikat menyebut No. RM lain yang juga baris duplikat, dan sebaliknya.
	rel := map[string][]string{}
	for _, tr := range reBarisKualitas.FindAllStringSubmatch(page, -1) {
		rm := reNoRMKualitas.FindStringSubmatch(tr[1])
		u := reRelasiKualitas.FindStringSubmatch(tr[1])
		if rm != nil && u != nil {
			rel[rm[1]] = strings.Split(u[1], ", ")
		}
	}
	if len(rel) < 2 {
		t.Fatalf("data uji tidak menghasilkan dua baris duplikat (rel=%v): %.300s", rel, page)
	}
	for rm, lain := range rel {
		for _, o := range lain {
			if o == rm {
				t.Errorf("admin: baris %s menyebut dirinya sendiri", rm)
			}
			balik, ada := rel[o]
			if !ada || !slices.Contains(balik, rm) {
				t.Errorf("admin: baris %s menyebut %s, tetapi %s tidak menyebut balik (tampilan Puskesmas tidak boleh berubah)", rm, o, o)
			}
		}
	}
	for rm := range rel {
		noRM = append(noRM, rm)
	}
	_, kp, _ := masuk(t, srv, "kapus1").get(t, "/rme/laporan/kualitas-data", nil)
	for rm, lain := range rel {
		if !strings.Contains(kp, "sama dengan "+strings.Join(lain, ", ")) || !strings.Contains(kp, ">"+rm+"<") {
			t.Errorf("kapus: relasi %s -> %v harus tetap tampil", rm, lain)
		}
	}

	dk := masuk(t, srv, "dinkes1")
	code, dp, _ := dk.get(t, "/rme/laporan/kualitas-data", nil)
	if code != http.StatusOK || strings.Contains(dp, "Terjadi gangguan") {
		t.Fatalf("dinkes membuka kualitas-data = %d", code)
	}
	for _, rm := range noRM {
		if strings.Contains(dp, rm) {
			t.Errorf("dinkes melihat No. RM %s pada HTML", rm)
		}
	}
	if !strings.Contains(dp, "dipakai lebih dari satu catatan") || strings.Contains(dp, "sama dengan") {
		t.Error("dinkes harus melihat agregat jenis temuan tanpa relasi antar-catatan")
	}
	if strings.Contains(dp, "/rme/loket/pasien/") {
		t.Error("dinkes tidak boleh memuat tautan /rme/loket/pasien/")
	}
	if !strings.Contains(dp, "Ringkasan temuan untuk ") {
		t.Error("dinkes harus melihat nama unit yang dinilai pada teks ringkasan")
	}
	// Hanya isi laporan (dari kartu skor sampai penutup bagian perbaikan), bukan navigasi/palet.
	if i, j := strings.Index(dp, `id="h-skor"`), strings.Index(dp, `id="h-perbaikan"`); i < 0 || j < i {
		t.Error("struktur laporan tidak ditemukan")
	} else if k := strings.Index(dp[j:], "</section>"); k < 0 || strings.Contains(strings.ToLower(dp[i:j+k]), "kabupaten") {
		t.Error("teks UI dinkes tidak boleh menyebut kabupaten sebagai yang dinilai")
	}
	if reNoRMKualitas.MatchString(dp) {
		t.Error("dinkes tidak boleh melihat kolom No. RM")
	}

	// Jejak: satu entri per pembukaan, tanpa No. RM, nama, atau NIK.
	_, jejak, _ := admin.get(t, "/rme/admin/jejak", nil)
	if n := strings.Count(jejak, "VIEW laporan kualitas data"); n != 3 {
		t.Errorf("jejak admin: %d entri VIEW laporan kualitas data, want 3 (admin, kapus, dinkes; satu per pembukaan)", n)
	}
	if !strings.Contains(jejak, "pkm-mantangai tampilan=agregat ") || strings.Count(jejak, "pkm-mantangai tampilan=penuh ") != 2 {
		t.Error("target jejak harus memuat id unit, tampilan (agregat untuk dinkes, penuh untuk Puskesmas), dan bulan")
	}
	for _, rm := range noRM {
		for _, baris := range strings.Split(jejak, "<tr>") {
			if strings.Contains(baris, "VIEW laporan kualitas data") && strings.Contains(baris, rm) {
				t.Errorf("jejak memuat No. RM %s: %s", rm, baris)
			}
		}
	}
	if strings.Contains(jejak, "99990000005511") || strings.Contains(jejak, "0009990055111") || strings.Contains(jejak, "Ganda Satu") {
		t.Error("jejak memuat NIK atau nama")
	}
}
