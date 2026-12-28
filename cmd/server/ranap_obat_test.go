package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestPermintaanObatRawatInapHTTP: dokter menulis resep rawat inap (kode KFA), muncul "Menunggu Apotek"; perawat tidak
// dapat menulis permintaan; isian salah ditolak 422 dengan pesan per baris; dokter dapat membatalkan dengan alasan.
func TestPermintaanObatRawatInapHTTP(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0005", url.Values{"poli": {"UGD|dr. Jaga Contoh"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar UGD gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {"A09"}}, nil)
	dok.post(t, "/rme/poli/"+vid+"/simpan/akhir", url.Values{"rtl": {"Rujuk ke rawat inap"}, "prognosis": {"Baik"}}, nil)
	pr := masuk(t, srv, "perawat1")
	_, _, h = pr.do(t, pr.tahan, http.MethodPost, "/rme/ranap/masuk", url.Values{"vid": {vid}, "bed": {"B-1"}, "dpjp": {"dr. Jaga Contoh"}, "indikasi": {"Diare"}}, nil)
	rm := regexp.MustCompile(`^/rme/ranap/(R-\d+)\?`).FindStringSubmatch(h.Get("Location"))
	if rm == nil {
		t.Fatalf("terima pasien gagal: %q", h.Get("Location"))
	}
	rid := rm[1]
	form := url.Values{"o1_obat": {"92000888"}, "o1_dosis": {"300 mg"}, "o1_aturan": {"2x sehari"}, "o1_jumlah": {"14"}, "catatan_obat": {"Cek alergi"}}

	if code, page := pr.post(t, "/rme/ranap/"+rid+"/minta_obat", form, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "hanya oleh dokter") {
		t.Fatalf("perawat menulis permintaan obat = %d, want 422 'hanya oleh dokter'", code)
	}
	bad := url.Values{"o1_obat": {"ZZZ-tidak-ada"}, "o1_dosis": {"1"}, "o1_aturan": {"1x"}, "o1_jumlah": {"3"}}
	if code, page := dok.post(t, "/rme/ranap/"+rid+"/minta_obat", bad, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "baris 1") {
		t.Fatalf("obat tidak dikenal = %d, want 422 dengan nomor baris", code)
	}
	if code, _ := dok.post(t, "/rme/ranap/"+rid+"/minta_obat", form, nil); code != http.StatusSeeOther {
		t.Fatalf("dokter menulis permintaan obat = %d, want 303", code)
	}
	_, page, _ := dok.get(t, "/rme/ranap/"+rid+"?tab=cppt", nil)
	for _, want := range []string{"Permintaan obat ke Apotek", "Menunggu Apotek", "300 mg", "2x sehari", "jumlah 14", "Cek alergi"} {
		if !strings.Contains(page, want) {
			t.Errorf("halaman rawat inap tanpa %q", want)
		}
	}
	if code, _ := dok.post(t, "/rme/ranap/"+rid+"/batal_obat", url.Values{"pid": {"O1"}, "alasan": {""}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("batal tanpa alasan = %d, want 422", code)
	}
	if code, _ := dok.post(t, "/rme/ranap/"+rid+"/batal_obat", url.Values{"pid": {"O1"}, "alasan": {"Dosis salah"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("batal = %d, want 303", code)
	}
	_, page, _ = dok.get(t, "/rme/ranap/"+rid+"?tab=cppt", nil)
	if !strings.Contains(page, "Dibatalkan") || !strings.Contains(page, "Dosis salah") || strings.Contains(page, "Menunggu Apotek") {
		t.Error("permintaan yang dibatalkan harus tampil Dibatalkan beserta alasan")
	}
}
