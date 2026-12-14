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
