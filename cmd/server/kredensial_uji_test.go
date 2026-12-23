package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
)

// TestUjiKoneksiSatuSehat: tombol uji koneksi meminta token ke server tiruan (tanpa jaringan luar), memerlukan konfirmasi
// ulang, hanya menampilkan berhasil atau gagal tanpa isi galat, dan tercatat di jejak.
func TestUjiKoneksiSatuSehat(t *testing.T) {
	tiruan := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostFormValue("client_id") != "klien-ok" {
			http.Error(w, `{"rahasia-galat":"jangan-tampil"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"token-uji","expires_in":"3000"}`))
	}))
	defer tiruan.Close()
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env, cfg.Version, cfg.DemoPassword = "staging", "uji", "demo"
	cfg.TampilSandiDemo = true
	cfg.SatuSehatAuthURL, cfg.SatuSehatFHIRURL = tiruan.URL, tiruan.URL
	h, err := newHandler(cfg, hasherUji{}, nil)
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	adm := masuk(t, srv, "admin1")

	simpan := func(klienID string) {
		t.Helper()
		f := url.Values{"konfirmasi": {"demo"}, "organization_id": {"ORG-UJI-001"}, "client_id": {klienID}, "client_secret": {"rahasia-uji"}, "lingkungan": {"Sandbox"}}
		if code, body := adm.post(t, "/rme/admin/kredensial/satusehat", f, nil); code != http.StatusOK {
			t.Fatalf("simpan = %d: %.300s", code, body)
		}
	}
	// Belum diisi: tombol uji belum ada, dan uji ditolak.
	_, page, _ := adm.get(t, "/rme/admin/kredensial", nil)
	if strings.Contains(page, "Uji koneksi") {
		t.Error("tombol uji koneksi tidak boleh tampil sebelum kredensial diisi")
	}
	if code, body := adm.post(t, "/rme/admin/kredensial/satusehat/uji", url.Values{"konfirmasi": {"demo"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Isi dan simpan SATUSEHAT") {
		t.Errorf("uji sebelum diisi = %d", code)
	}

	simpan("klien-ok")
	if _, page, _ = adm.get(t, "/rme/admin/kredensial", nil); !strings.Contains(page, "Uji koneksi") {
		t.Error("tombol uji koneksi harus tampil setelah kredensial diisi")
	}
	if code, body := adm.post(t, "/rme/admin/kredensial/satusehat/uji", url.Values{"konfirmasi": {"salah"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Kode konfirmasi tidak sesuai") {
		t.Errorf("konfirmasi salah = %d", code)
	}
	code, body := adm.post(t, "/rme/admin/kredensial/satusehat/uji", url.Values{"konfirmasi": {"demo"}}, nil)
	if code != http.StatusOK || !strings.Contains(body, "Koneksi SATUSEHAT berhasil") || !strings.Contains(body, "Berhasil") {
		t.Fatalf("uji berhasil = %d: %.300s", code, body)
	}

	simpan("klien-salah") // mengganti isi: hasil uji lama tidak berlaku lagi
	if _, page, _ = adm.get(t, "/rme/admin/kredensial", nil); strings.Contains(page, "uji terakhir") {
		t.Error("hasil uji lama harus hilang setelah kredensial diubah")
	}
	code, body = adm.post(t, "/rme/admin/kredensial/satusehat/uji", url.Values{"konfirmasi": {"demo"}}, nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "Koneksi SATUSEHAT gagal") || strings.Contains(body, "jangan-tampil") || strings.Contains(body, "klien-salah") {
		t.Fatalf("uji gagal = %d: %.300s", code, body)
	}
	// Jenis tanpa fungsi uji (belum ada klien) ditolak dengan pesan jelas.
	if code, body := adm.post(t, "/rme/admin/kredensial/sisrute/uji", url.Values{"konfirmasi": {"demo"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "belum tersedia") {
		t.Errorf("uji SISRUTE = %d", code)
	}
	if code, _ := adm.post(t, "/rme/admin/kredensial/dukcapil/uji", url.Values{"konfirmasi": {"demo"}}, nil); code != http.StatusNotFound {
		t.Errorf("uji jenis kabupaten = %d, want 404", code)
	}
	_, jejak, _ := adm.get(t, "/rme/admin/jejak", nil)
	if !strings.Contains(jejak, "TEST kredensial_bridging") || strings.Contains(jejak, "rahasia-uji") {
		t.Error("jejak harus mencatat uji koneksi tanpa isi kredensial")
	}
}
