package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestAnthraxLayarPeriksa: bagian antraks tampil tertutup bila kosong, tersimpan lewat HTTP, terbuka bila terisi,
// menampilkan galat per isian, dan memunculkan peringatan lunak saat pemeriksaan diselesaikan.
func TestAnthraxLayarPeriksa(t *testing.T) {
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
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, `id="anthrax"`) {
		t.Fatal("layar pemeriksaan tanpa bagian antraks")
	}
	if strings.Contains(page, `id="anthrax" open`) {
		t.Error("bagian antraks kosong harus tertutup")
	}
	isian := url.Values{"anthrax_onset_eskar": {"2023-08-28T07:15"}, "anthrax_waktu_kematian": {"2023-08-27T07:15"}, "anthrax_fr_hewan": {"Ya"}, "anthrax_fisik_eskar": {"Ya"}, "anthrax_gejala": {"Demam"}}
	// Tombol Simpan menolak isian salah dan menampilkan ulang yang diketik; simpan otomatis tetap menyimpan setengah jadi.
	code, tolak := dok.post(t, "/rme/poli/"+vid+"/simpan/anthrax", isian, nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(tolak, `value="2023-08-28T07:15"`) || !strings.Contains(tolak, "Waktu kematian tidak dapat lebih awal dari waktu mulai eskar.") {
		t.Fatalf("simpan anthrax dengan isian salah = %d, harus 422 dengan isian dan galat tampil", code)
	}
	if code, auto := dok.post(t, "/rme/poli/"+vid+"/simpan/anthrax", isian, map[string]string{"X-Autosave": "1"}); code != http.StatusOK || !strings.Contains(auto, `"ok":true`) {
		t.Fatalf("simpan otomatis anthrax = %d %s", code, auto)
	}
	_, page, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, `id="anthrax" open`) {
		t.Error("bagian antraks terisi harus terbuka")
	}
	for _, mau := range []string{`value="2023-08-28T07:15"`, "Waktu kematian tidak dapat lebih awal dari waktu mulai eskar."} {
		if !strings.Contains(page, mau) {
			t.Errorf("layar tanpa %q", mau)
		}
	}
	_, page = dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{}, nil)
	for _, mau := range []string{"Antraks: ada pertanyaan faktor risiko yang belum dijawab", "Antraks: kontak dengan hewan atau produk hewan dijawab Ya", "Antraks: eskar ditemukan, tetapi lokasi eskar belum dipilih", "Antraks: diagnosis A22.0"} {
		if !strings.Contains(page, mau) {
			t.Errorf("peringatan selesai tanpa %q", mau)
		}
	}
}
