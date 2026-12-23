package main

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// TestDinkesBidangUbahData: konfigurasi untuk perencanaan dan admin; uji restore hanya admin; kepegawaian ditolak; GET tetap 200.
func TestDinkesBidangUbahData(t *testing.T) {
	srv := testServer(t)
	now := time.Now().In(loket.WIB)
	hari := now.Format("2006-01-02")
	konf := func(kunci string) url.Values {
		return url.Values{"jenis": {"sasaran"}, "kunci": {kunci}, "mulai": {hari}, "n_nilai": {"15"}, "n_satuan": {"per 1.000"}, "alasan": {"SK Bupati contoh nomor 2"}, "aksi": {"simpan"}}
	}
	uji := url.Values{"diuji_pada": {hari}, "hasil": {"BERHASIL"}, "catatan": {"backup dipulihkan di server uji"}}
	tests := []struct {
		user                string
		konfigOK, restoreOK bool
	}{{"dinkes1", true, false}, {"dinkes2", false, false}, {"admindinkes1", true, true}}
	for i, tc := range tests {
		k := masuk(t, srv, tc.user)
		want := map[bool]int{true: http.StatusSeeOther, false: http.StatusForbidden}
		if code, _ := k.post(t, "/dinkes/konfigurasi", konf("bdg_"+string(rune('a'+i))), nil); code != want[tc.konfigOK] {
			t.Errorf("%s konfigurasi = %d, want %d", tc.user, code, want[tc.konfigOK])
		}
		if code, _ := k.post(t, "/dinkes/sistem/uji-restore", uji, nil); code != want[tc.restoreOK] {
			t.Errorf("%s uji restore = %d, want %d", tc.user, code, want[tc.restoreOK])
		}
		for _, p := range []string{"/dinkes/konfigurasi", "/dinkes/sistem"} {
			if code, _, _ := k.get(t, p, nil); code != http.StatusOK {
				t.Errorf("%s GET %s = %d, want 200", tc.user, p, code)
			}
		}
	}
	f := konf("bdg_jauh")
	f["mulai"] = []string{now.AddDate(0, 0, 401).Format("2006-01-02")}
	if code, _ := masuk(t, srv, "dinkes1").post(t, "/dinkes/konfigurasi", f, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("401 hari = %d, want 422", code)
	}
}
