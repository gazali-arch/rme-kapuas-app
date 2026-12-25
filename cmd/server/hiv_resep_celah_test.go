package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const pesanResepHIVUji = "Resep kunjungan ini hanya dapat diubah oleh dokter pemeriksa atau petugas Poli TB."

// TestHIVResepTertutupBagiYangTakBerhak: pada kunjungan HIV, tambah, ubah, dan hapus resep oleh yang tak berhak dijawab
// 403 identik (tanpa petunjuk "obat sudah ada" atau "baris tidak ditemukan"), data tak berubah, audit DENIED tanpa KFA.
func TestHIVResepTertutupBagiYangTakBerhak(t *testing.T) {
	srv := testServer(t)
	vid, dok := siapkanKunjunganHIV(t, srv, "UMUM|dr. Contoh A") // resep: 0 = ARV, 1 = paracetamol
	admin := masuk(t, srv, "admin1")
	_, per, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	sebelum := bagian(t, per, `id="resep"`, "</details>")
	if !strings.Contains(sebelum, namaARVUji) {
		t.Fatal("bagian resep dokter pemeriksa tanpa ARV")
	}

	for nama, k := range bukanBerhak(t, func(u string) *klien { return masuk(t, srv, u) }) {
		ubah := url.Values{"dosis": {"1 x 1"}, "aturan": {"pagi"}, "jumlah": {"30"}}
		kasus := []struct {
			ket, path string
			form      url.Values
		}{
			{"tambah ARV yang sudah ada", "/rme/poli/" + vid + "/resep", url.Values{"kfa": {kfaARVUji}}},
			{"tambah obat yang sudah ada", "/rme/poli/" + vid + "/resep", url.Values{"kfa": {"92001267"}}},
			{"tambah obat baru", "/rme/poli/" + vid + "/resep", url.Values{"kfa": {"92001058"}}},
			{"tambah KFA tak dikenal", "/rme/poli/" + vid + "/resep", url.Values{"kfa": {"0000"}}},
			{"ubah indeks ada", "/rme/poli/" + vid + "/resep/0/ubah", ubah},
			{"ubah indeks 1", "/rme/poli/" + vid + "/resep/1/ubah", ubah},
			{"ubah indeks di luar jumlah", "/rme/poli/" + vid + "/resep/99/ubah", ubah},
			{"ubah indeks negatif", "/rme/poli/" + vid + "/resep/-1/ubah", ubah},
			{"ubah jumlah bukan angka", "/rme/poli/" + vid + "/resep/0/ubah", url.Values{"jumlah": {"x"}}},
			{"hapus indeks ada", "/rme/poli/" + vid + "/resep/0/hapus", nil},
			{"hapus indeks di luar jumlah", "/rme/poli/" + vid + "/resep/99/hapus", nil},
		}
		var pertama string
		for i, c := range kasus {
			code, body := k.post(t, c.path, c.form, nil)
			if code != http.StatusForbidden {
				t.Errorf("%s: %s = %d, want 403", nama, c.ket, code)
			}
			if !strings.Contains(body, pesanResepHIVUji) {
				t.Errorf("%s: %s tanpa pesan netral: %.200s", nama, c.ket, body)
			}
			for _, bocor := range []string{"sudah ada", "tidak ditemukan", "tidak dikenal", "jumlah obat", namaARVUji} {
				if strings.Contains(body, bocor) {
					t.Errorf("%s: %s membocorkan %q", nama, c.ket, bocor)
				}
			}
			if i == 0 {
				pertama = body
			} else if body != pertama {
				t.Errorf("%s: jawaban %s berbeda dari jawaban pertama", nama, c.ket)
			}
		}
		// Simpan otomatis: JSON 403 netral.
		code, js := k.post(t, "/rme/poli/"+vid+"/resep/99/hapus", nil, map[string]string{"X-Autosave": "1"})
		if code != http.StatusForbidden || !strings.Contains(js, "dokter pemeriksa") || strings.Contains(js, "tidak ditemukan") {
			t.Errorf("%s: hapus otomatis = %d %s", nama, code, js)
		}
		_, per, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
		if sesudah := bagian(t, per, `id="resep"`, "</details>"); sesudah != sebelum {
			t.Errorf("%s: bagian resep berubah", nama)
		}
	}

	_, jejak, _ := admin.get(t, "/rme/admin/jejak", nil)
	if !strings.Contains(jejak, "DENIED ubah resep HIV") {
		t.Error("jejak tanpa DENIED ubah resep HIV")
	}
	// Target jejak tidak lagi memuat KFA, jadi "tidak ada CREATE resep 92001058" tak bermakna. Ikat pada jumlah baris:
	// hanya dua CREATE resep milik kunjungan ini (ARV dan paracetamol dari dokter pemeriksa saat persiapan).
	nResep := 0
	for _, b := range uraiJejak(t, jejak) {
		if b.aksi == "CREATE resep" && b.target == vid {
			nResep++
		}
	}
	if nResep != 2 {
		t.Errorf("baris CREATE resep untuk %s = %d, want 2 (tambah resep oleh yang tak berhak tetap tertulis)", vid, nResep)
	}
	for _, b := range strings.Split(jejak, "<tr>") {
		if strings.Contains(b, "DENIED ubah resep HIV") && (strings.Contains(b, kfaARVUji) || strings.Contains(b, "9200")) {
			t.Errorf("entri DENIED memuat KFA: %q", b)
		}
	}
	if n := strings.Count(jejak, "DENIED ubah resep HIV"); n != 2 { // satu per pelaku (perawat, dokter lain), diredam
		t.Errorf("entri DENIED resep = %d, want 2 (teredam per pelaku)", n)
	}

	// Dokter pemeriksa tetap normal, termasuk jawaban "sudah ada" dan "tidak ditemukan".
	if code, body := dok.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {kfaARVUji}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "sudah ada") {
		t.Errorf("dokter tambah ganda = %d", code)
	}
	if code, body := dok.post(t, "/rme/poli/"+vid+"/resep/99/hapus", nil, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "tidak ditemukan") {
		t.Errorf("dokter hapus indeks luar = %d", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {"92001058"}}, nil); code != http.StatusSeeOther {
		t.Errorf("dokter tambah baru = %d", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep/0/ubah", url.Values{"dosis": {"1 x 1"}, "aturan": {"malam"}, "jumlah": {"30"}}, nil); code != http.StatusSeeOther {
		t.Errorf("dokter ubah = %d", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep/2/hapus", nil, nil); code != http.StatusSeeOther {
		t.Errorf("dokter hapus = %d", code)
	}
}

// TestHIVResepKunjunganNonHIVNormal: pada kunjungan tanpa data HIV, perawat tetap menambah, mengubah, dan menghapus
// resep, dan galat biasa (duplikat, indeks) tetap muncul.
func TestHIVResepKunjunganNonHIVNormal(t *testing.T) {
	srv := testServer(t)
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {"J06.9"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("tambah dx = %d", code)
	}
	per := masuk(t, srv, "perawat1")
	per.get(t, "/rme/unit?u=pkm-mantangai", nil)
	if code, _ := per.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {"92001267"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("perawat tambah resep = %d", code)
	}
	if code, body := per.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {"92001267"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "sudah ada") {
		t.Errorf("perawat tambah ganda = %d, want 422 sudah ada", code)
	}
	if code, _ := per.post(t, "/rme/poli/"+vid+"/resep/0/ubah", url.Values{"dosis": {"1 x 1"}, "aturan": {"pagi"}, "jumlah": {"10"}}, nil); code != http.StatusSeeOther {
		t.Errorf("perawat ubah = %d", code)
	}
	if code, body := per.post(t, "/rme/poli/"+vid+"/resep/9/hapus", nil, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "tidak ditemukan") {
		t.Errorf("perawat hapus indeks luar = %d", code)
	}
	if code, _ := per.post(t, "/rme/poli/"+vid+"/resep/0/hapus", nil, nil); code != http.StatusSeeOther {
		t.Errorf("perawat hapus = %d", code)
	}
}
