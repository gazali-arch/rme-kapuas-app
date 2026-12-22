package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestAuditLayarPeriksaSensitif: membuka layar periksa yang memuat isian HIV tercatat sebagai VIEW di jejak
// (tanpa isi), sedangkan kunjungan tanpa data sensitif tidak menambah entri itu.
func TestAuditLayarPeriksaSensitif(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)
	daftar := func(pid string) string {
		_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/"+pid, url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
		m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
		if m == nil {
			t.Fatalf("daftar gagal: %q", h.Get("Location"))
		}
		return m[1]
	}
	biasa, sensitif := daftar("P-0007"), daftar("P-0008")
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	for _, v := range []string{biasa, sensitif} {
		dok.post(t, "/rme/poli/"+v+"/mulai", nil, nil)
	}
	jumlah := func(vid string) int {
		_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
		return strings.Count(jejak, vid+" bagian sensitif")
	}

	dok.get(t, "/rme/poli/periksa/"+biasa, nil)
	if n := jumlah(biasa); n != 0 {
		t.Errorf("kunjungan tanpa data sensitif tercatat %d kali", n)
	}
	dok.get(t, "/rme/poli/periksa/"+sensitif, nil)
	if n := jumlah(sensitif); n != 0 {
		t.Errorf("sebelum ada isian HIV tercatat %d kali", n)
	}

	isian := url.Values{"hiv_populasi": {"Populasi umum"}, "hiv_jenis_tes": {"Rapid HIV diagnostik (R1, R2, R3)"}, "hiv_r1": {"Reaktif"}, "hiv_r2": {"Reaktif"}, "hiv_r3": {"Non reaktif"}}
	if code, _ := dok.post(t, "/rme/poli/"+sensitif+"/simpan/hiv", isian, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan hiv = %d", code)
	}
	if n := jumlah(sensitif); n != 0 {
		t.Errorf("simpan (POST) mencatat VIEW: %d", n)
	}
	dok.get(t, "/rme/poli/periksa/"+sensitif, nil)
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	if n := strings.Count(jejak, sensitif+" bagian sensitif: HIV"); n != 1 {
		t.Errorf("entri VIEW sensitif = %d, want 1", n)
	}
	if !strings.Contains(jejak, "VIEW layar periksa") || !strings.Contains(jejak, "dokter1") {
		t.Error("entri VIEW tanpa aksi atau pelaku")
	}
	for _, bocor := range []string{"Inkonklusif", "Reaktif"} {
		if strings.Contains(jejak, bocor) {
			t.Errorf("jejak memuat isi HIV %q", bocor)
		}
	}
	if n := jumlah(biasa); n != 0 {
		t.Errorf("kunjungan biasa tercatat %d kali", n)
	}
}
