package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// TestKredensialBridgingAdminPuskesmas: akun bridging diisi Admin Puskesmas untuk Puskesmasnya sendiri dengan konfirmasi
// ulang, tidak pernah ditampilkan ulang, tercatat di jejak tanpa isi rahasia, dan A-Dinkes hanya melihat statusnya
// (AGENTS 14). Server uji tanpa TOTP: konfirmasi ulang memakai kata sandi akun.
func TestKredensialBridgingAdminPuskesmas(t *testing.T) {
	srv := testServer(t)
	adm := masuk(t, srv, "admin1")
	code, page, _ := adm.get(t, "/rme/admin/kredensial", nil)
	if code != http.StatusOK || !strings.Contains(page, "Akun bridging") || !strings.Contains(page, "Belum diisi") || !strings.Contains(page, "Jangan isi akun asli") {
		t.Fatalf("halaman akun bridging = %d", code)
	}
	const rahasia, klien = "rahasia-klien-uji-7f3a91", "klien-uji-mantangai-42"
	isi := url.Values{"organization_id": {"ORG-UJI-001"}, "client_id": {klien}, "client_secret": {rahasia}, "lingkungan": {"Sandbox"}}

	salah := url.Values{"konfirmasi": {"bukan-sandi"}}
	for k, v := range isi {
		salah[k] = v
	}
	code, body := adm.post(t, "/rme/admin/kredensial/satusehat", salah, nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "Kode konfirmasi tidak sesuai") || strings.Contains(body, rahasia) {
		t.Fatalf("konfirmasi salah = %d", code)
	}
	if strings.Contains(body, "Tersimpan") {
		t.Error("kredensial tidak boleh tersimpan bila konfirmasi salah")
	}

	benar := url.Values{"konfirmasi": {"demo"}}
	for k, v := range isi {
		benar[k] = v
	}
	code, body = adm.post(t, "/rme/admin/kredensial/satusehat", benar, nil)
	if code != http.StatusOK || !strings.Contains(body, "SATUSEHAT tersimpan") {
		t.Fatalf("simpan = %d: %.400s", code, body)
	}
	_, page, _ = adm.get(t, "/rme/admin/kredensial", nil)
	for _, p := range []string{body, page} {
		if strings.Contains(p, rahasia) || strings.Contains(p, klien) || strings.Contains(p, "ORG-UJI-001") {
			t.Fatal("isi kredensial tidak boleh ditampilkan ulang")
		}
	}
	if !strings.Contains(page, "Tersimpan") {
		t.Error("status SATUSEHAT harus Tersimpan")
	}

	// Kolom wajib kosong pada jenis yang belum pernah diisi ditolak dengan pesan kolom.
	if code, body := adm.post(t, "/rme/admin/kredensial/sisrute", url.Values{"konfirmasi": {"demo"}, "cons_id": {"x"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Kata sandi wajib diisi") {
		t.Errorf("kolom wajib kosong = %d", code)
	}
	if code, body := adm.post(t, "/rme/admin/kredensial/sisrute", url.Values{"konfirmasi": {"demo"}, "cons_id": {"1060295"}, "password": {"sandi-a"}, "password_konfirmasi": {"sandi-b"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Konfirmasi kata sandi tidak sama dengan kata sandi") {
		t.Errorf("konfirmasi kata sandi SISRUTE berbeda = %d", code)
	}
	if code, body := adm.post(t, "/rme/admin/kredensial/sisrute", url.Values{"konfirmasi": {"demo"}, "cons_id": {"1060295"}, "password": {"sandi-a"}, "password_konfirmasi": {"sandi-a"}}, nil); code != http.StatusOK || !strings.Contains(body, "SISRUTE tersimpan") {
		t.Errorf("simpan SISRUTE dengan konfirmasi sama = %d", code)
	}
	if _, halaman, _ := adm.get(t, "/rme/admin/kredensial", nil); !strings.Contains(halaman, "https://sisrute.kemkes.go.id/api") || !strings.Contains(halaman, "Kode Faskes") ||
		!strings.Contains(halaman, "https://dfo.kemkes.go.id/") || !strings.Contains(halaman, `name="password_konfirmasi"`) {
		t.Error("halaman akun bridging harus memuat URL API SISRUTE, Kode Faskes, konfirmasi kata sandi, dan tautan pendaftaran SATUSEHAT")
	}
	if code, _ := adm.post(t, "/rme/admin/kredensial/dukcapil", url.Values{"konfirmasi": {"demo"}}, nil); code != http.StatusNotFound {
		t.Errorf("jenis kabupaten (Dukcapil) di halaman Puskesmas = %d, want 404", code)
	}

	_, jejak, _ := adm.get(t, "/rme/admin/jejak", nil)
	if !strings.Contains(jejak, "UPDATE kredensial_bridging") || !strings.Contains(jejak, "satusehat pkm-mantangai") || !strings.Contains(jejak, "FAILED_CONFIRM") {
		t.Error("jejak harus mencatat simpan dan konfirmasi gagal")
	}
	if strings.Contains(jejak, rahasia) || strings.Contains(jejak, klien) {
		t.Error("jejak tidak boleh memuat isi kredensial")
	}

	// Kapus dan peran klinis tidak dapat membuka atau mengubah akun bridging.
	for _, user := range []string{"kapus1", "dokter1", "loket1"} {
		k := masuk(t, srv, user)
		if code, _, _ := k.getTahan(t, "/rme/admin/kredensial"); code != http.StatusForbidden {
			t.Errorf("%s membuka akun bridging = %d, want 403", user, code)
		}
		if code, _ := k.post(t, "/rme/admin/kredensial/satusehat", benar, nil); code != http.StatusForbidden {
			t.Errorf("%s menyimpan akun bridging = %d, want 403", user, code)
		}
	}

	// A-Dinkes hanya melihat status per Puskesmas, tanpa isi.
	dk := tamu(t, srv)
	if code, j := masukDinkes(t, dk, "admindinkes1", "demo", nil); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk A-Dinkes = %d %+v", code, j)
	}
	_, sk, _ := dk.get(t, "/dinkes/sinkron", nil)
	if !strings.Contains(sk, "Kredensial bridging per Puskesmas") || !strings.Contains(sk, "Terisi") || !strings.Contains(sk, "Belum diisi") {
		t.Error("Sync Monitoring harus menampilkan status kredensial per Puskesmas")
	}
	if strings.Contains(sk, rahasia) || strings.Contains(sk, klien) || strings.Contains(sk, "ORG-UJI-001") {
		t.Error("A-Dinkes tidak boleh melihat isi kredensial")
	}
}
