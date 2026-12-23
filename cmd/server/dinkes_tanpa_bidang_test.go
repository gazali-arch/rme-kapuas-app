package main

import (
	"net/http"
	"strings"
	"testing"
)

// TestDinkesTanpaBidangDitolak: akun dinkes_bidang tanpa bidang (dinkes0) ditolak di semua rute /dinkes dan laporan
// Puskesmas, tetapi masih boleh mengganti sandi/pengaturan dan keluar. Akun berbidang tetap 200.
func TestDinkesTanpaBidangDitolak(t *testing.T) {
	srv := testServer(t)
	rute := []string{"/dinkes", "/dinkes/tutup-buku", "/dinkes/sinkron", "/dinkes/sistem", "/dinkes/konfigurasi",
		"/dinkes/peringatan", "/dinkes/brankas", "/rme/laporan", "/rme/laporan/wilayah?lingkup=kab", "/rme/dasbor"}
	k0 := masuk(t, srv, "dinkes0")
	for _, p := range rute {
		code, body, _ := k0.get(t, p, nil)
		if code != http.StatusForbidden {
			t.Errorf("dinkes0 GET %s = %d, want 403", p, code)
		}
		if !strings.Contains(body, "belum memiliki ruang lingkup bidang") {
			t.Errorf("dinkes0 GET %s tanpa pesan bidang", p)
		}
		if code == http.StatusForbidden && !strings.Contains(body, `href="/rme/keluar"`) {
			t.Errorf("dinkes0 GET %s: halaman 403 tanpa tautan keluar", p)
		}
	}
	if code, _, _ := k0.get(t, "/dinkes/sistem", map[string]string{"X-Fragment": "1"}); code != http.StatusForbidden {
		t.Errorf("fragmen = %d, want 403", code)
	}
	for _, p := range []string{"/rme/sandi", "/rme/pengaturan", "/rme/pengaturan/preferensi"} {
		if code, _, _ := k0.get(t, p, nil); code != http.StatusOK {
			t.Errorf("dinkes0 GET %s = %d, want 200", p, code)
		}
	}
	if code, _ := k0.post(t, "/rme/keluar", nil, nil); code == http.StatusForbidden {
		t.Error("dinkes0 harus bisa keluar")
	}

	for _, user := range []string{"dinkes1", "dinkes2", "admindinkes1"} {
		k := masuk(t, srv, user)
		for _, p := range []string{"/dinkes", "/dinkes/tutup-buku", "/dinkes/sinkron", "/dinkes/sistem", "/dinkes/konfigurasi", "/dinkes/peringatan", "/rme/laporan"} {
			if code, _, _ := k.get(t, p, nil); code != http.StatusOK {
				t.Errorf("%s GET %s = %d, want 200", user, p, code)
			}
		}
	}
}
