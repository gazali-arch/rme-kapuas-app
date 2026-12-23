package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestAuditLayarPeriksaSensitif: setiap pembukaan layar periksa yang menampilkan bagian HIV bagi petugas berhak
// tercatat sebagai VIEW di jejak (tanpa isi), juga bila bagian HIV masih kosong (aturan akses HIV: akses dicatat,
// bukan hanya isi). Entri berulang diredam jendela audit. Menyimpan (POST) tidak mencatat VIEW.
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

	// Bagian HIV tampil bagi dokter pemeriksa walau kosong, jadi pembukaan pertama langsung tercatat (sekali per
	// jendela audit, per kunjungan).
	dok.get(t, "/rme/poli/periksa/"+biasa, nil)
	if n := jumlah(biasa); n != 1 {
		t.Errorf("pembukaan layar dengan bagian HIV kosong tercatat %d kali, want 1", n)
	}
	dok.get(t, "/rme/poli/periksa/"+sensitif, nil)
	if n := jumlah(sensitif); n != 1 {
		t.Errorf("sebelum ada isian HIV tercatat %d kali, want 1", n)
	}

	isian := url.Values{"hiv_populasi": {"Populasi umum"}, "hiv_jenis_tes": {"Rapid HIV diagnostik (R1, R2, R3)"}, "hiv_r1": {"Reaktif"}, "hiv_r2": {"Reaktif"}, "hiv_r3": {"Non reaktif"}}
	if code, _ := dok.post(t, "/rme/poli/"+sensitif+"/simpan/hiv", isian, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan hiv = %d", code)
	}
	if n := jumlah(sensitif); n != 1 {
		t.Errorf("simpan (POST) mengubah jumlah VIEW: %d, want 1", n)
	}
	dok.get(t, "/rme/poli/periksa/"+sensitif, nil)
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	if n := strings.Count(jejak, sensitif+" bagian sensitif: HIV"); n != 1 {
		t.Errorf("entri VIEW sensitif = %d, want 1 (muat ulang diredam)", n)
	}
	if !strings.Contains(jejak, "VIEW layar periksa") || !strings.Contains(jejak, "dokter1") {
		t.Error("entri VIEW tanpa aksi atau pelaku")
	}
	for _, bocor := range []string{"Inkonklusif", "Reaktif"} {
		if strings.Contains(jejak, bocor) {
			t.Errorf("jejak memuat isi HIV %q", bocor)
		}
	}
	if n := jumlah(biasa); n != 1 {
		t.Errorf("kunjungan lain tercatat %d kali, want 1", n)
	}

	// Kontrol negatif: peran atau kunjungan yang tidak berhak tidak menambah entri VIEW HIV. Perawat membuka kedua
	// kunjungan (layar tanpa bagian HIV), dan dokter lain (bukan pemeriksa) membukanya juga.
	perawat := masuk(t, srv, "perawat1")
	perawat.get(t, "/rme/unit?u=pkm-mantangai", nil)
	lain := masuk(t, srv, "kapus1")
	sebagaiDokterKedua(t, lain)
	for _, v := range []string{biasa, sensitif} {
		perawat.get(t, "/rme/poli/periksa/"+v, nil)
		lain.get(t, "/rme/poli/periksa/"+v, nil)
	}
	_, jejak, _ = masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	for _, v := range []string{biasa, sensitif} {
		if n := strings.Count(jejak, v+" bagian sensitif: HIV"); n != 1 {
			t.Errorf("kunjungan %s: entri VIEW HIV = %d setelah dibuka perawat dan dokter lain, want tetap 1", v, n)
		}
	}
	for _, baris := range strings.Split(jejak, "<tr>") {
		if strings.Contains(baris, "VIEW layar periksa") && (strings.Contains(baris, "perawat1") || strings.Contains(baris, "kapus1")) {
			t.Errorf("entri VIEW HIV bagi yang tidak berhak: %q", baris)
		}
	}
}
