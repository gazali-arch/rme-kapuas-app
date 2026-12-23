package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestLoketTiketLintasUnit: tiket antrean hanya terbuka di unit tempat kunjungan didaftarkan; unit lain 404
// tanpa nomor antrean atau nama poli, dan cetak ulang di unit sendiri tetap 200.
func TestLoketTiketLintasUnit(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0009", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	vid := m[1]

	for i := 0; i < 2; i++ { // cetak ulang
		code, body, _ := lk.get(t, "/rme/loket/tiket/"+vid, nil)
		if code != http.StatusOK || !strings.Contains(body, "Tiket") {
			t.Fatalf("tiket sendiri (ke-%d) = %d", i+1, code)
		}
	}

	lain := masuk(t, srv, "loket1")
	lain.get(t, "/rme/unit?u=pkm-barimba", nil)
	code, body, _ := lain.get(t, "/rme/loket/tiket/"+vid, nil)
	if code != http.StatusNotFound {
		t.Fatalf("tiket unit lain = %d, want 404", code)
	}
	if !strings.Contains(body, "Kunjungan tidak ditemukan pada unit ini.") {
		t.Error("pesan 404 netral tidak tampil")
	}
	if strings.Contains(body, "Contoh A") || strings.Contains(body, "Poli Umum") {
		t.Error("isi tiket unit lain bocor pada halaman 404")
	}
	// Kunjungan yang tidak ada dijawab sama persis: tidak ada celah menebak ID.
	if code, _, _ := lain.get(t, "/rme/loket/tiket/V-9999", nil); code != http.StatusNotFound {
		t.Errorf("tiket tidak ada = %d, want 404", code)
	}
}

// TestLoketTiketLintasPeran: peran selain loket tetap tidak dapat membuka tiket.
func TestLoketTiketLintasPeran(t *testing.T) {
	srv := testServer(t)
	for _, user := range []string{"dokter1", "apoteker1"} {
		k := masuk(t, srv, user)
		if code, _, _ := k.do(t, k.tahan, http.MethodGet, "/rme/loket/tiket/V-0001", nil, nil); code == http.StatusOK {
			t.Errorf("%s dapat membuka tiket loket", user)
		}
	}
	tm := tamu(t, srv)
	if code, _, _ := tm.do(t, tm.tahan, http.MethodGet, "/rme/loket/tiket/V-0001", nil, nil); code == http.StatusOK {
		t.Error("tamu dapat membuka tiket loket")
	}
}

// TestAuditBukaPasienLuarWilayah: pasien yang tidak berdomisili di wilayah kerja dan belum pernah berkunjung
// ke unit ini tetap dapat dibuka (kebijakan belum berubah), tetapi tercatat VIEW dengan target ID pasien saja.
func TestAuditBukaPasienLuarWilayah(t *testing.T) {
	srv := testServer(t)
	jejak := func(unit string) string {
		a := masuk(t, srv, "admin1")
		a.get(t, "/rme/unit?u="+unit, nil)
		_, body, _ := a.get(t, "/rme/admin/jejak", nil)
		return body
	}
	const aksi = "VIEW detail pasien luar wilayah"

	// Pasien seed berdomisili di Mantangai: dibuka di Mantangai tidak dicatat.
	asal := masuk(t, srv, "loket1")
	asal.get(t, "/rme/unit?u=pkm-mantangai", nil)
	if code, _, _ := asal.get(t, "/rme/loket/pasien/P-0001", nil); code != http.StatusOK {
		t.Fatalf("buka pasien di unit asal = %d", code)
	}
	if strings.Contains(jejak("pkm-mantangai"), aksi) {
		t.Error("pembukaan di wilayah sendiri tercatat sebagai luar wilayah")
	}

	// Dibuka di Barimba: tetap 200, tercatat di jejak Barimba dengan ID pasien.
	lain := masuk(t, srv, "loket1")
	lain.get(t, "/rme/unit?u=pkm-barimba", nil)
	code, body, _ := lain.get(t, "/rme/loket/pasien/P-0001", nil)
	if code != http.StatusOK {
		t.Fatalf("buka pasien lintas unit = %d, perilaku pembukaan tidak boleh berubah", code)
	}
	if strings.Contains(body, "Pasien tidak ditemukan") {
		t.Error("detail pasien tidak tampil")
	}
	j := jejak("pkm-barimba")
	if !strings.Contains(j, aksi) || !strings.Contains(j, "P-0001") {
		t.Errorf("jejak Barimba tanpa entri %q untuk P-0001", aksi)
	}
}
