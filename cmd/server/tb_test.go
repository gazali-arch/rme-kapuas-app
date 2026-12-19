package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestDaftarPasienTB: kunjungan yang bagian TB-nya diisi muncul pada daftar pasien TB Puskesmas yang sama, dengan
// status SITB; Loket tidak dapat membuka daftar; rentang tanggal tidak sah ditolak.
func TestDaftarPasienTB(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)

	if code, page, _ := dok.get(t, "/rme/poli/tb", nil); code != http.StatusOK || strings.Contains(page, "Paulus Dummy") {
		t.Fatalf("sebelum bagian TB diisi: kode %d, pasien tidak boleh ada di daftar", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/tb", url.Values{"tb_g_batuk2m": {"ya"}, "tb_periksa": {"TCM TB"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan bagian TB = %d", code)
	}
	code, page, _ := dok.get(t, "/rme/poli/tb", nil)
	if code != http.StatusOK {
		t.Fatalf("daftar TB = %d", code)
	}
	for _, want := range []string{"Paulus Dummy", "belum ditandai tercatat di SITB", "Belum"} {
		if !strings.Contains(page, want) {
			t.Errorf("daftar TB tanpa %q", want)
		}
	}
	if code, _, _ := masuk(t, srv, "loket1").get(t, "/rme/poli/tb", nil); code != http.StatusForbidden {
		t.Errorf("loket membuka daftar TB = %d, want 403", code)
	}
	if code, _, _ := dok.get(t, "/rme/poli/tb?dari=2026-02-30&sampai=x", nil); code != http.StatusUnprocessableEntity {
		t.Errorf("tanggal tidak sah = %d, want 422", code)
	}
	// Puskesmas lain tidak melihat kunjungan ini.
	dok.get(t, "/rme/unit?u=pkm-palingkau", nil)
	if _, page, _ := dok.get(t, "/rme/poli/tb", nil); strings.Contains(page, "Paulus Dummy") {
		t.Error("daftar TB Puskesmas lain memuat pasien Puskesmas ini")
	}
}
