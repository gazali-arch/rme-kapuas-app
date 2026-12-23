package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// mulaiKunjunganSakit mendaftarkan pasien P-0008 di Poli Umum, memulai pemeriksaan sebagai dokter1, dan mengembalikan
// klien dokter serta ID kunjungan.
func mulaiKunjunganSakit(t *testing.T) (*klien, string) {
	t.Helper()
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+m[1]+"/mulai", nil, nil)
	return dok, m[1]
}

// TestSimpanBagianTidakMembuangIsianDiamDiam: isian lebih dari 4000 karakter ditolak dengan pesan, dan nilai lama tetap.
func TestSimpanBagianTidakMembuangIsianDiamDiam(t *testing.T) {
	dok, vid := mulaiKunjunganSakit(t)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {"Batuk sejak tiga hari"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan anamnesis = %d", code)
	}
	panjang := url.Values{"keluhan_utama": {"x" + strings.Repeat("y", 4001)}}
	code, body := dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", panjang, nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "terlalu panjang") {
		t.Fatalf("isian 4002 karakter = %d, harus 422 dengan pesan terlalu panjang", code)
	}
	code, auto := dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", panjang, map[string]string{"X-Autosave": "1"})
	if code != http.StatusUnprocessableEntity || !strings.Contains(auto, "terlalu panjang") {
		t.Errorf("simpan otomatis isian panjang = %d %s, harus 422", code, auto)
	}
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "Batuk sejak tiga hari") {
		t.Error("nilai lama hilang setelah kiriman panjang ditolak")
	}
}

// TestSimpanBagianTolakJenisIsiAsing: JSON atau jenis isi lain tidak boleh mengosongkan bagian.
func TestSimpanBagianTolakJenisIsiAsing(t *testing.T) {
	dok, vid := mulaiKunjunganSakit(t)
	dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {"Demam"}}, nil)
	for _, jenis := range []string{"application/json", "text/plain", "garbage", "multipart/form-data; boundary=x", ""} {
		if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {"x"}}, map[string]string{"Content-Type": jenis}); code != http.StatusUnsupportedMediaType {
			t.Errorf("Content-Type %q = %d, harus 415", jenis, code)
		}
	}
	// Simpan otomatis dijawab JSON (klien JS membaca JSON), bukan halaman.
	code, auto := dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {"x"}}, map[string]string{"Content-Type": "application/json", "X-Autosave": "1"})
	if code != http.StatusUnsupportedMediaType || !strings.HasPrefix(auto, "{") || !strings.Contains(auto, `"pesan"`) {
		t.Errorf("simpan otomatis berjenis asing = %d %q, harus 415 berisi JSON", code, auto)
	}
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "Demam") {
		t.Error("bagian anamnesis dikosongkan oleh kiriman berjenis asing")
	}
}

// TestSimpanBagianHitungKarakterBukanByte: teks 3000 karakter bermultibyte (6000 byte) masih di bawah batas 4000 karakter.
func TestSimpanBagianHitungKarakterBukanByte(t *testing.T) {
	dok, vid := mulaiKunjunganSakit(t)
	teks := strings.Repeat("é", 3000)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {teks}}, nil); code != http.StatusSeeOther {
		t.Fatalf("3000 karakter bermultibyte = %d, harus diterima", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {strings.Repeat("é", 4001)}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("4001 karakter = %d, harus 422", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/ghpr", url.Values{"ghpr_lokasi_luka": {"Wajah", strings.Repeat("q", 4001)}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("nilai ganda 4001 karakter = %d, harus 422", code)
	}
}

// TestSimpanBagianBadanBesar: badan lebih dari 1 MiB ditolak tanpa panic dan tanpa mengubah data.
func TestSimpanBagianBadanBesar(t *testing.T) {
	dok, vid := mulaiKunjunganSakit(t)
	dok.post(t, "/rme/poli/"+vid+"/simpan/ghpr", url.Values{"ghpr_hewan": {"Monyet"}}, nil)
	besar := url.Values{}
	for _, k := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p"} {
		besar.Set("kol_"+k, strings.Repeat("z", 3999))
	}
	for i := 0; i < 20; i++ {
		besar.Add("ghpr_lokasi_luka", strings.Repeat("q", 3999))
	}
	for i := 0; i < 260; i++ {
		besar.Add("ghpr_var_lokasi", strings.Repeat("q", 3999))
	}
	code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/ghpr", besar, nil)
	if code != http.StatusRequestEntityTooLarge {
		t.Errorf("badan besar = %d, harus 413", code)
	}
	if code, auto := dok.post(t, "/rme/poli/"+vid+"/simpan/ghpr", besar, map[string]string{"X-Autosave": "1"}); code != http.StatusRequestEntityTooLarge || !strings.Contains(auto, `"pesan"`) {
		t.Errorf("badan besar (simpan otomatis) = %d %q, harus 413 berisi JSON", code, auto)
	}
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "<option selected>Monyet</option>") {
		t.Error("nilai lama hilang setelah kiriman besar ditolak")
	}
}

// TestPeringatanSelesaiIsianGalat: nilai salah yang tersimpan lewat simpan otomatis tidak menghalangi selesai,
// tetapi muncul sebagai peringatan lunak.
func TestPeringatanSelesaiIsianGalat(t *testing.T) {
	dok, vid := mulaiKunjunganSakit(t)
	salah := url.Values{"indera_koreksi_axis_ka": {"181"}}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/indera", salah, map[string]string{"X-Autosave": "1"}); code != http.StatusOK {
		t.Fatalf("simpan otomatis indera = %d", code)
	}
	_, page := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{}, nil)
	if !strings.Contains(page, "Indera: ada isian yang belum benar") {
		t.Error("peringatan selesai tanpa catatan isian Indera yang belum benar")
	}
}

// TestSimpanBagianSakitDitolakDiKunjunganSehatDanCKG: GHPR dan Indera tidak diterima pada Kunjungan Sehat.
func TestSimpanBagianSakitDitolakDiKunjunganSehat(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0001", url.Values{"poli": {"SEHAT|Ns. Contoh E"}, "penjamin": {"UMUM"}, "jenis": {"Sehat"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	p := masuk(t, srv, "perawat1")
	p.get(t, "/rme/unit?u=pkm-mantangai", nil)
	p.post(t, "/rme/poli/"+m[1]+"/mulai", nil, nil)
	// Bagian HIV hanya terbuka bagi dokter pemeriksa (perawat 403 lebih dulu), jadi dokter yang memulai yang mencoba.
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+m[1]+"/mulai", nil, nil)
	for _, bagian := range []string{"ghpr", "indera", "hiv"} {
		pelaku := p
		if bagian == "hiv" {
			pelaku = dok
		}
		for _, hdr := range []map[string]string{nil, {"X-Autosave": "1"}} {
			code, body := pelaku.post(t, "/rme/poli/"+m[1]+"/simpan/"+bagian, url.Values{bagian + "_x": {"1"}}, hdr)
			if code != http.StatusUnprocessableEntity || !strings.Contains(body, "hanya untuk kunjungan sakit") {
				t.Errorf("%s hdr=%v = %d, harus 422 hanya untuk kunjungan sakit", bagian, hdr, code)
			}
		}
	}
}

// TestPeringatanSelesaiIsianGalatGHPR: peringatan lunak yang sama untuk GHPR.
func TestPeringatanSelesaiIsianGalatGHPR(t *testing.T) {
	dok, vid := mulaiKunjunganSakit(t)
	salah := url.Values{"ghpr_hewan": {"Monyet"}, "ghpr_tgl_gigitan": {"2023-08-31T08:00"}, "ghpr_cuci_mandiri_tgl": {"2023-08-31T07:00"}}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/ghpr", salah, map[string]string{"X-Autosave": "1"}); code != http.StatusOK {
		t.Fatalf("simpan otomatis ghpr = %d", code)
	}
	_, page := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{}, nil)
	if !strings.Contains(page, "GHPR: ada isian yang belum benar") {
		t.Error("peringatan selesai tanpa catatan isian GHPR yang belum benar")
	}
}

// TestSimpanBagianTerkunciMenang409: kiriman panjang ke pemeriksaan yang sudah selesai dijawab 409, bukan 422.
func TestSimpanBagianTerkunciMenang409(t *testing.T) {
	dok, vid := mulaiKunjunganSakit(t)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {strings.Repeat("y", 4001)}}, nil); code != http.StatusConflict {
		t.Errorf("kiriman panjang ke pemeriksaan terkunci = %d, harus 409", code)
	}
}
