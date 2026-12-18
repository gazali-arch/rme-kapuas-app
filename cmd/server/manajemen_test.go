package main

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// TestP1PerencanaanHTTP: Admin menyusun masalah dan RUK, Kepala Puskesmas menetapkan dengan PIN, lalu dokumen
// terkunci. Peran klinis tidak membuka P1; Admin tidak dapat menetapkan.
func TestP1PerencanaanHTTP(t *testing.T) {
	srv := testServer(t)
	tahun := strconv.Itoa(time.Now().In(loket.WIB).Year() + 1)
	dasar := "/rme/manajemen/p1/" + tahun + "/"
	ad := masuk(t, srv, "admin1")
	if code, page, _ := ad.get(t, "/rme/manajemen/p1", nil); code != http.StatusOK || !strings.Contains(page, "P1 Perencanaan Puskesmas") {
		t.Fatalf("halaman P1 = %d", code)
	}
	langkah := []struct {
		aksi string
		form url.Values
	}{
		{"masalah", url.Values{"klaster": {"2"}, "indikator": {"Cakupan K6"}, "target": {"100"}, "capaian": {"76,5"}, "uraian": {"Belum tercapainya cakupan K6"}}},
		{"prioritas", url.Values{"id": {"M-1"}, "metode": {"USG"}, "skor_U": {"4"}, "skor_S": {"4"}, "skor_G": {"4"}}},
		{"why", url.Values{"id": {"M-1"}, "why": {"Ibu hamil tidak datang", "Belum tahu pentingnya ANC", "", "", ""}}},
		{"solusi", url.Values{"id": {"M-1"}, "penyebab": {"Kurang penyuluhan"}, "terpilih": {"Kelas ibu hamil"}, "kegiatan": {"Kelas ibu hamil per desa"}}},
		{"ruk", url.Values{"klaster": {"2"}, "upaya": {"UKM-Promotif"}, "kegiatan": {"Kelas ibu hamil"}, "sasaran": {"120"}, "target": {"100"}, "sumber": {"BOK"}, "masalah": {"M-1"}}},
		{"rincian", url.Values{"id": {"K-1"}, "uraian": {"Transport petugas"}, "volume": {"12"}, "satuan": {"OK"}, "harga": {"150.000"}}},
	}
	for _, l := range langkah {
		code, _, h := ad.do(t, ad.tahan, http.MethodPost, dasar+l.aksi, l.form, nil)
		if code != http.StatusSeeOther || strings.Contains(h.Get("Location"), "galat=") {
			t.Fatalf("%s = %d %q", l.aksi, code, h.Get("Location"))
		}
	}
	_, page, _ := ad.get(t, "/rme/manajemen/p1?tahun="+tahun, nil)
	for _, want := range []string{"Cakupan K6", "76,5%", "23,5%", "Belum tahu pentingnya ANC", "Kelas ibu hamil per desa", "1.800.000"} {
		if !strings.Contains(page, want) {
			t.Errorf("halaman P1 tanpa %q", want)
		}
	}
	if _, h := postLokasi(t, ad, dasar+"prioritas", url.Values{"id": {"M-1"}, "metode": {"USG"}, "skor_U": {"9"}, "skor_S": {"4"}, "skor_G": {"4"}}); !strings.Contains(h, "galat=") {
		t.Error("skor di luar rentang harus ditolak")
	}
	if _, h := postLokasi(t, ad, dasar+"tetapkan", url.Values{"pin": {auth.DemoPIN}}); !strings.Contains(h, "galat=") {
		t.Error("Admin tidak boleh menetapkan dokumen")
	}
	if code, page, _ := ad.get(t, dasar+"ruk", nil); code != http.StatusOK || !strings.Contains(page, "Rencana Usulan Kegiatan (RUK)") || !strings.Contains(page, "DRAF") {
		t.Errorf("lembar RUK = %d", code)
	}

	kp := masuk(t, srv, "kapus1")
	if _, h := postLokasi(t, kp, dasar+"tetapkan", url.Values{"pin": {"000000"}}); !strings.Contains(h, "galat=") {
		t.Error("PIN salah harus ditolak")
	}
	if _, h := postLokasi(t, kp, dasar+"tetapkan", url.Values{"pin": {auth.DemoPIN}}); strings.Contains(h, "galat=") {
		t.Fatalf("Kapus menetapkan: %q", h)
	}
	if _, h := postLokasi(t, ad, dasar+"masalah", langkah[0].form); !strings.Contains(h, "galat=") {
		t.Error("dokumen yang ditetapkan tidak boleh diubah")
	}
	for _, user := range []string{"dokter1", "loket1", "perawat1", "pustu1"} {
		if code, _, _ := masuk(t, srv, user).get(t, "/rme/manajemen/p1", nil); code != http.StatusForbidden {
			t.Errorf("%s membuka P1 = %d, want 403", user, code)
		}
	}
}

func postLokasi(t *testing.T, k *klien, path string, form url.Values) (int, string) {
	t.Helper()
	code, _, h := k.do(t, k.tahan, http.MethodPost, path, form, nil)
	return code, h.Get("Location")
}

// TestP2LokminHTTP: Admin membuat dan melengkapi notulen, Kapus menetapkan dengan PIN, RTL dipantau di lokakarya
// berikutnya. Peran klinis tidak membuka P2.
func TestP2LokminHTTP(t *testing.T) {
	srv := testServer(t)
	ad := masuk(t, srv, "admin1")
	jan := time.Now().In(loket.WIB).Add(-48 * time.Hour).Format("2006-01-02T15:04")
	code, _, h := ad.do(t, ad.tahan, http.MethodPost, "/rme/manajemen/p2", url.Values{"jenis": {"BULANAN_PERTAMA"}, "waktu": {jan}}, nil)
	if code != http.StatusSeeOther || !strings.HasPrefix(h.Get("Location"), "/rme/manajemen/p2/LM-") {
		t.Fatalf("buat notulen = %d %q", code, h.Get("Location"))
	}
	dasar := h.Get("Location")
	langkah := []struct {
		aksi string
		form url.Values
	}{
		{"umum", url.Values{"tempat": {"Aula Puskesmas"}, "pemimpin": {"dr. Kepala Contoh"}, "peserta": {"PJ Klaster 1\nPJ Klaster 2\nBidan desa"},
			"agenda": {"Pengenalan kebijakan baru", "Penyusunan RPK tahunan"}, "kesimpulan": {"RPK tahunan disepakati"}}},
		{"pembahasan", url.Values{"klaster": {"2"}, "masalah": {"Cakupan K6 rendah"}, "usulan": {"Kelas ibu hamil per desa"}}},
		{"rtl", url.Values{"kegiatan": {"Sweeping ibu hamil K6"}, "pj": {"Bidan koordinator"}, "tenggat": {"2027-02-28"}}},
	}
	for _, l := range langkah {
		if _, loc := postLokasi(t, ad, dasar+"/"+l.aksi, l.form); strings.Contains(loc, "galat=") {
			t.Fatalf("%s: %q", l.aksi, loc)
		}
	}
	_, page, _ := ad.get(t, dasar+"/notulen", nil)
	for _, want := range []string{"Notulen Lokakarya Mini Bulanan Pertama", "Aula Puskesmas", "Cakupan K6 rendah", "Sweeping ibu hamil K6", "3</span> orang"} {
		if !strings.Contains(page, want) {
			t.Errorf("lembar notulen tanpa %q", want)
		}
	}
	if _, loc := postLokasi(t, ad, dasar+"/tetapkan", url.Values{"pin": {auth.DemoPIN}}); !strings.Contains(loc, "galat=") {
		t.Error("Admin tidak boleh menetapkan notulen")
	}
	kp := masuk(t, srv, "kapus1")
	if _, loc := postLokasi(t, kp, dasar+"/tetapkan", url.Values{"pin": {auth.DemoPIN}}); strings.Contains(loc, "galat=") {
		t.Fatalf("Kapus menetapkan: %q", loc)
	}
	if _, loc := postLokasi(t, ad, dasar+"/rtl", langkah[2].form); !strings.Contains(loc, "galat=") {
		t.Error("notulen yang ditetapkan tidak boleh diubah")
	}
	code, _, h = ad.do(t, ad.tahan, http.MethodPost, "/rme/manajemen/p2", url.Values{"jenis": {"BULANAN_RUTIN"}, "waktu": {time.Now().In(loket.WIB).Format("2006-01-02T15:04")}}, nil)
	if code != http.StatusSeeOther {
		t.Fatalf("buat notulen kedua = %d", code)
	}
	if _, page, _ := ad.get(t, h.Get("Location"), nil); !strings.Contains(page, "Pemantauan RTL lokakarya sebelumnya") || !strings.Contains(page, "Sweeping ibu hamil K6") {
		t.Error("RTL lokakarya sebelumnya harus dipantau di notulen berikutnya")
	}
	for _, user := range []string{"dokter1", "loket1", "pustu1"} {
		if code, _, _ := masuk(t, srv, user).get(t, "/rme/manajemen/p2", nil); code != http.StatusForbidden {
			t.Errorf("%s membuka P2 = %d, want 403", user, code)
		}
	}
}

// P1 menawarkan target resmi (INM Puskesmas dan SPM) dari Konfigurasi Berversi; "Pakai" mengisi indikator dan target, kecuali
// target berskor (kepuasan pasien) yang bukan persen.
func TestP1TargetResmi(t *testing.T) {
	srv := testServer(t)
	ad := masuk(t, srv, "admin1")
	code, page, _ := ad.get(t, "/rme/manajemen/p1", nil)
	if code != http.StatusOK || !strings.Contains(page, "Target resmi sebagai acuan (18 indikator)") || !strings.Contains(page, "Kepatuhan kebersihan tangan") ||
		!strings.Contains(page, "Pelayanan kesehatan ibu hamil") || !strings.Contains(page, "Permenkes 6/2024") {
		t.Fatalf("daftar target resmi tidak tampil: %d", code)
	}
	_, page, _ = ad.get(t, "/rme/manajemen/p1?pakai=inm_tb_so", nil)
	if !strings.Contains(page, `value="Keberhasilan pengobatan pasien TB semua kasus sensitif obat (SO)"`) || !strings.Contains(page, `name="target" required inputmode="decimal" placeholder="100" value="90"`) {
		t.Error("Pakai harus mengisi indikator dan target 90")
	}
	_, page, _ = ad.get(t, "/rme/manajemen/p1?pakai=inm_kepuasan_pasien", nil)
	if strings.Contains(page, `value="Kepuasan pasien"`) {
		t.Error("target berskor tidak boleh mengisi kolom Target (%)")
	}
	_, page, _ = ad.get(t, "/rme/manajemen/p1?pakai=tidak_ada", nil)
	if strings.Contains(page, `placeholder="100" value=`) {
		t.Error("kunci tidak dikenal tidak boleh mengisi formulir")
	}
}
