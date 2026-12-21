package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestSMPKLayarPeriksa: isian SMPK muncul pada layar pemeriksaan setelah cara keluar Meninggal disimpan, isiannya
// tersimpan lewat bagian smpk, dan peringatan lunak SMPK tampil saat pemeriksaan diselesaikan tanpa menghalangi.
func TestSMPKLayarPeriksa(t *testing.T) {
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
	if _, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil); strings.Contains(page, `id="smpk"`) {
		t.Fatal("isian SMPK tidak boleh tampil sebelum cara keluar Meninggal")
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/akhir", url.Values{"prognosis": {"Ad malam (buruk)"}, "cara_keluar": {"Meninggal"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan akhir = %d", code)
	}
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{`id="smpk"`, "I.a Penyebab langsung", "Dasar diagnosis penyebab kematian"} {
		if !strings.Contains(page, want) {
			t.Errorf("layar pemeriksaan tidak memuat %q", want)
		}
	}
	isian := url.Values{"smpk_waktu_meninggal": {"2026-01-10T08:30"}, "smpk_a_teks": {"Peritonitis akut"}, "smpk_a_icd": {"K65.0"},
		"smpk_a_interval": {"2"}, "smpk_a_satuan": {"Hari"}, "smpk_dasar_diagnosis": {"Rekam medis", "Pemeriksaan luar"}}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/smpk", isian, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan smpk = %d", code)
	}
	_, page, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, `value="Peritonitis akut"`) || !strings.Contains(page, `value="K65.0"`) {
		t.Error("isian SMPK tidak tersimpan")
	}
	_, page = dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{}, nil)
	if !strings.Contains(page, "SMPK: kelompok penyebab kematian (cara mati) belum dipilih.") {
		t.Error("peringatan SMPK cara mati tidak tampil saat selesai")
	}
}
