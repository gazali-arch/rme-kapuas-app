package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestRMPustuKeteranganDanAudit: entri di luar desa penugasan Pustu diberi keterangan sendiri, dan pengiriman dasar pembukaan
// lintas oleh Pustu tanpa rincian yang terbuka tidak dicatat sebagai VIEW_CROSS_FACILITY_RECORD (dokter tetap dicatat).
func TestRMPustuKeteranganDanAudit(t *testing.T) {
	srv := testServer(t)
	loket := masuk(t, srv, "loket1")
	_, _, h := loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{
		"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"},
	}, nil)
	if regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location")) == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	jejak := func() string {
		_, j, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
		return j
	}

	pu := masuk(t, srv, "pustu1")
	_, page, _ := pu.get(t, "/rme/poli/rm/P-0008", nil)
	if !strings.Contains(page, "Rincian tertutup (kunjungan di luar desa penugasan Anda)") {
		t.Error("entri di luar desa penugasan tanpa keterangan khusus")
	}
	if code, page := pu.post(t, "/rme/poli/rm-lintas", formLintas("P-0008", DasarPasien), nil); code != http.StatusOK ||
		!strings.Contains(page, "luar desa penugasan Anda") {
		t.Errorf("lintas oleh Pustu = %d, keterangan luar desa hilang", code)
	}
	if strings.Contains(jejak(), "VIEW_CROSS_FACILITY_RECORD") {
		t.Error("Pustu tanpa rincian terbuka tetap tercatat VIEW_CROSS_FACILITY_RECORD")
	}

	dok := masuk(t, srv, "dokter1")
	if code, _ := dok.post(t, "/rme/poli/rm-lintas", formLintas("P-0008", DasarPasien), nil); code != http.StatusOK {
		t.Fatalf("lintas oleh dokter = %d", code)
	}
	if j := jejak(); !strings.Contains(j, "dasar=PERSETUJUAN_PASIEN") || !strings.Contains(j, "VIEW_CROSS_FACILITY_RECORD") {
		t.Error("pembukaan lintas oleh dokter harus tetap tercatat")
	}
}
