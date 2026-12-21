package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestHIVLayarPeriksa: bagian HIV tersimpan dan kesimpulannya tampil di layar pemeriksaan, tetapi isian HIV tidak
// muncul di rekam medis ringkas pasien (data sensitif hanya di layar pemeriksaan).
func TestHIVLayarPeriksa(t *testing.T) {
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
	if _, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil); !strings.Contains(page, `id="hiv"`) || !strings.Contains(page, "Data sensitif") {
		t.Fatal("layar pemeriksaan tanpa bagian HIV")
	}
	isian := url.Values{"hiv_populasi": {"Populasi umum"}, "hiv_jenis_tes": {"Rapid HIV diagnostik (R1, R2, R3)"}, "hiv_r1": {"Reaktif"}, "hiv_r2": {"Reaktif"}, "hiv_r3": {"Non reaktif"}}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/hiv", isian, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan hiv = %d", code)
	}
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "Kesimpulan tes HIV (otomatis): <strong>Inkonklusif</strong>") {
		t.Error("kesimpulan inkonklusif tidak tampil")
	}
	_, page = dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{}, nil)
	if !strings.Contains(page, "HIV: kesimpulan inkonklusif") {
		t.Error("peringatan HIV inkonklusif tidak tampil saat selesai")
	}
	_, rm, _ := dok.get(t, "/rme/poli/rm/P-0008", nil)
	for _, bocor := range []string{"Inkonklusif", "hiv_", "Kesimpulan tes HIV"} {
		if strings.Contains(rm, bocor) {
			t.Errorf("rekam medis ringkas memuat data HIV %q", bocor)
		}
	}
}
