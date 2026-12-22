package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestGHPRLayarPeriksa: bagian GHPR tampil tertutup bila kosong, tersimpan lewat HTTP, terbuka bila terisi,
// menampilkan galat per isian, dan memunculkan peringatan lunak saat pemeriksaan diselesaikan.
func TestGHPRLayarPeriksa(t *testing.T) {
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
	if !strings.Contains(page, `id="ghpr"`) {
		t.Fatal("layar pemeriksaan tanpa bagian GHPR")
	}
	if strings.Contains(page, `id="ghpr" open`) {
		t.Error("bagian GHPR kosong harus tertutup")
	}
	salah := url.Values{"ghpr_hewan": {"Monyet"}, "ghpr_tgl_gigitan": {"2023-08-31T08:00"}, "ghpr_cuci_mandiri_tgl": {"2023-08-31T07:00"}, "ghpr_lokasi_luka": {"Wajah"}, "ghpr_kategori_luka": {"Kategori 3"}}
	code, tolak := dok.post(t, "/rme/poli/"+vid+"/simpan/ghpr", salah, nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(tolak, "Cuci luka mandiri tidak dapat lebih awal dari waktu kejadian gigitan") {
		t.Fatalf("simpan ghpr dengan isian salah = %d, harus ditolak dengan galat per isian", code)
	}
	_, page, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if strings.Contains(page, `id="ghpr" open`) {
		t.Error("isian GHPR yang ditolak tidak boleh tersimpan")
	}
	isian := url.Values{"ghpr_hewan": {"Monyet"}, "ghpr_tgl_gigitan": {"2023-08-31T08:00"}, "ghpr_cuci_mandiri_tgl": {"2023-08-31T09:00"}, "ghpr_lokasi_luka": {"Wajah"}, "ghpr_kategori_luka": {"Kategori 3"}}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/ghpr", isian, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan ghpr = %d", code)
	}
	_, page, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, `id="ghpr" open`) {
		t.Error("bagian GHPR terisi harus terbuka")
	}
	for _, mau := range []string{`value="2023-08-31T08:00"`} {
		if !strings.Contains(page, mau) {
			t.Errorf("layar tanpa %q", mau)
		}
	}
	_, page = dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{}, nil)
	for _, mau := range []string{"GHPR: pencucian luka di fasyankes belum dicatat", "GHPR: diagnosis Z20.3"} {
		if !strings.Contains(page, mau) {
			t.Errorf("peringatan selesai tanpa %q", mau)
		}
	}
}
