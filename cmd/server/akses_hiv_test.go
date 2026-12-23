package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

var isianHIVUji = url.Values{"hiv_populasi": {"Populasi umum"}, "hiv_jenis_tes": {"Rapid HIV diagnostik (R1, R2, R3)"},
	"hiv_r1": {"Reaktif"}, "hiv_r2": {"Reaktif"}, "hiv_r3": {"Non reaktif"}}

// sebagaiDokterKedua mengaktifkan peran dokter pada kapus1: akun dokter kedua (UserID berbeda dari dokter1).
func sebagaiDokterKedua(t *testing.T, k *klien) {
	t.Helper()
	if code, _ := k.post(t, "/rme/peran", url.Values{"peran": {"dokter"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("ganti peran kapus1 ke dokter = %d", code)
	}
	k.get(t, "/rme/unit?u=pkm-mantangai", nil)
}

func punyaBagianHIV(page string) bool { return strings.Contains(page, `id="hiv"`) }

// TestAksesHIVPemeriksa: data HIV hanya untuk dokter pemeriksa kunjungan itu atau petugas Poli TB (keputusan Zali).
func TestAksesHIVPemeriksa(t *testing.T) {
	srv := testServer(t)
	umum := url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", umum)

	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil) // dokter1 tercatat sebagai pemeriksa

	// Dokter pemeriksa: bagian tampil, simpan biasa dan otomatis berhasil.
	if _, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil); !punyaBagianHIV(page) {
		t.Fatal("dokter pemeriksa tidak melihat bagian HIV")
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/hiv", isianHIVUji, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan hiv dokter pemeriksa = %d", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/hiv", isianHIVUji, map[string]string{"X-Autosave": "1"}); code != http.StatusOK {
		t.Fatalf("simpan otomatis hiv dokter pemeriksa = %d", code)
	}
	if _, page := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{}, nil); !strings.Contains(page, "HIV: kesimpulan inkonklusif") {
		t.Error("dokter pemeriksa tidak mendapat peringatan HIV saat selesai")
	}

	// Dokter lain di kunjungan yang sama, perawat, dan bidan: bagian hilang, simpan 403, isi tidak bocor.
	lain := map[string]*klien{"dokter lain (kapus1)": masuk(t, srv, "kapus1"), "perawat1": masuk(t, srv, "perawat1"), "bidan1": masuk(t, srv, "bidan1")}
	sebagaiDokterKedua(t, lain["dokter lain (kapus1)"])
	lain["perawat1"].get(t, "/rme/unit?u=pkm-mantangai", nil)
	lain["bidan1"].get(t, "/rme/unit?u=pkm-mantangai", nil)
	for nama, k := range lain {
		code, page, _ := k.get(t, "/rme/poli/periksa/"+vid, nil)
		if code != http.StatusOK {
			t.Fatalf("%s membuka layar periksa = %d", nama, code)
		}
		for _, bocor := range []string{`id="hiv"`, "/simpan/hiv", "Inkonklusif", "Kesimpulan tes HIV"} {
			if strings.Contains(page, bocor) {
				t.Errorf("%s: layar memuat %q", nama, bocor)
			}
		}
		if code, _ := k.post(t, "/rme/poli/"+vid+"/simpan/hiv", url.Values{"hiv_r1": {"Non reaktif"}}, nil); code != http.StatusForbidden {
			t.Errorf("%s: simpan hiv = %d, want 403", nama, code)
		}
		code, auto := k.post(t, "/rme/poli/"+vid+"/simpan/hiv", url.Values{"hiv_r1": {"Non reaktif"}}, map[string]string{"X-Autosave": "1"})
		if code != http.StatusForbidden || !strings.Contains(auto, `"pesan"`) || strings.Contains(auto, `"ok":true`) {
			t.Errorf("%s: simpan otomatis hiv = %d %s, want 403 JSON", nama, code, auto)
		}
	}
	// Dokter lain tidak merebut status pemeriksa dengan menekan Mulai atau menyimpan bagian lain.
	kd := lain["dokter lain (kapus1)"]
	kd.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	if code, _ := kd.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {"x"}}, nil); code == http.StatusForbidden {
		t.Error("dokter lain tidak boleh kehilangan akses bagian non-HIV")
	}
	if _, page, _ := kd.get(t, "/rme/poli/periksa/"+vid, nil); punyaBagianHIV(page) {
		t.Error("dokter lain merebut akses HIV lewat Mulai atau simpan bagian lain")
	}
	// Peringatan selesai tidak membocorkan HIV kepada yang tak berhak.
	if _, page := kd.post(t, "/rme/poli/"+vid+"/selesai", url.Values{}, nil); strings.Contains(page, "HIV:") {
		t.Error("peringatan HIV tampil bagi dokter lain")
	}
	// Isi tetap utuh (penolakan tidak menimpa) dan bagian tetap terlihat oleh pemeriksa.
	if _, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil); !strings.Contains(page, "Kesimpulan tes HIV (otomatis): <strong>Inkonklusif</strong>") {
		t.Error("isi HIV pemeriksa berubah setelah percobaan simpan yang ditolak")
	}

	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	if !strings.Contains(jejak, vid+" bagian sensitif: HIV") {
		t.Error("jejak tanpa entri akses HIV dokter pemeriksa")
	}
	if n := strings.Count(jejak, "DENIED simpan bagian HIV"); n < 3 {
		t.Errorf("entri DENIED simpan bagian HIV = %d, want minimal 3 (kapus1, perawat1, bidan1)", n)
	}
	for _, bocor := range []string{"Inkonklusif", "Reaktif", "hiv_r1"} {
		if strings.Contains(jejak, bocor) {
			t.Errorf("jejak memuat isi HIV %q", bocor)
		}
	}
}

// TestAksesHIVBukanPemeriksaMemulai: perawat yang menekan Mulai tidak menjadi pemeriksa. Dokter yang kemudian
// memulai kunjungan itu menjadi pemeriksa.
func TestAksesHIVBukanPemeriksaMemulai(t *testing.T) {
	srv := testServer(t)
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	p := masuk(t, srv, "perawat1")
	p.get(t, "/rme/unit?u=pkm-mantangai", nil)
	p.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	p.post(t, "/rme/poli/"+vid+"/simpan/fisik", url.Values{"td_sis": {"120"}, "td_dia": {"80"}}, nil)
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	if _, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil); punyaBagianHIV(page) {
		t.Error("dokter yang hanya membuka layar (belum memulai) langsung berhak atas HIV")
	}
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	if _, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil); !punyaBagianHIV(page) {
		t.Error("dokter yang memulai tidak berhak atas HIV")
	}
	if _, page, _ := p.get(t, "/rme/poli/periksa/"+vid, nil); punyaBagianHIV(page) {
		t.Error("perawat melihat HIV setelah dokter menjadi pemeriksa")
	}
}

// TestAksesHIVKunjunganTanpaPemeriksa: kunjungan yang tidak pernah dimulai atau diisi dokter (setara data lama tanpa
// PemeriksaID) tertutup bagi dokter, kecuali di Poli TB.
func TestAksesHIVKunjunganTanpaPemeriksa(t *testing.T) {
	srv := testServer(t)
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/hiv", isianHIVUji, nil); code != http.StatusForbidden {
		t.Errorf("simpan hiv pada kunjungan tanpa pemeriksa = %d, want 403", code)
	}
}

// TestAksesHIVPoliTB: di Poli TB semua peran pemegang izin periksa boleh membuka dan mengisi bagian HIV.
func TestAksesHIVPoliTB(t *testing.T) {
	srv := testServer(t)
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", url.Values{"poli": {"TB|Ns. Contoh H"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	for _, user := range []string{"perawat1", "bidan1", "dokter1"} {
		k := masuk(t, srv, user)
		k.get(t, "/rme/unit?u=pkm-mantangai", nil)
		if _, page, _ := k.get(t, "/rme/poli/periksa/"+vid, nil); !punyaBagianHIV(page) {
			t.Errorf("%s tidak melihat bagian HIV di Poli TB", user)
		}
		if code, _ := k.post(t, "/rme/poli/"+vid+"/simpan/hiv", isianHIVUji, nil); code != http.StatusSeeOther {
			t.Errorf("%s: simpan hiv di Poli TB = %d", user, code)
		}
	}
	// Peran tanpa izin periksa tetap tidak dapat masuk sama sekali (matriks izin tidak diubah).
	for _, user := range []string{"admin1", "loket1", "dinkes1"} {
		k := masuk(t, srv, user)
		if code, _ := k.post(t, "/rme/poli/"+vid+"/simpan/hiv", isianHIVUji, nil); code != http.StatusForbidden {
			t.Errorf("%s: simpan hiv = %d, want 403", user, code)
		}
	}
}
