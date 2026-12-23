package main

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
)

var isianTBHIVUji = url.Values{"tb_g_batuk2m": {"ya"}, "tb_periksa": {"TCM TB"}, "tb_hiv": {"Tes HIV dilakukan, hasil positif"}, "tb_hiv_edukasi_tgl": {"2026-03-04"}}

const keteranganKhusus = "Sebagian bagian khusus tidak tersedia untuk peran atau kunjungan ini."

// TestAksesHIVBagianTB: status HIV di bagian TB mengikuti aturan yang sama dengan bagian HIV. Peran yang tidak
// berhak tidak melihat isiannya, tidak menimpa nilai tersimpan (simpan biasa maupun otomatis), tidak mendapat
// peringatan status HIV, dan sel HIV di daftar pasien TB disamarkan. Bagian TB lainnya tetap bekerja.
func TestAksesHIVBagianTB(t *testing.T) {
	srv := testServer(t)
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/tb", isianTBHIVUji, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan tb dokter pemeriksa = %d", code)
	}
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{`name="tb_hiv"`, `name="tb_hiv_edukasi_tgl"`, "2026-03-04", "status HIV"} {
		if !strings.Contains(page, want) {
			t.Errorf("dokter pemeriksa: layar tanpa %q", want)
		}
	}
	if strings.Contains(page, keteranganKhusus) {
		t.Error("keterangan bagian khusus tampil bagi yang berhak")
	}

	pr := masuk(t, srv, "perawat1")
	pr.get(t, "/rme/unit?u=pkm-mantangai", nil)
	lain := masuk(t, srv, "kapus1")
	sebagaiDokterKedua(t, lain)
	for nama, k := range map[string]*klien{"perawat1": pr, "dokter lain": lain} {
		_, page, _ := k.get(t, "/rme/poli/periksa/"+vid, nil)
		for _, bocor := range []string{`name="tb_hiv"`, `name="tb_hiv_edukasi_tgl"`, "tb_hiv", "Tes HIV dilakukan", "2026-03-04", "status HIV", "Status HIV"} {
			if strings.Contains(page, bocor) {
				t.Errorf("%s: layar memuat %q", nama, bocor)
			}
		}
		if !strings.Contains(page, `name="tb_periksa"`) || !strings.Contains(page, `id="tb"`) {
			t.Errorf("%s: bagian TB lainnya ikut hilang", nama)
		}
		if !strings.Contains(page, keteranganKhusus) {
			t.Errorf("%s: tanpa keterangan netral", nama)
		}
		// Formulir TB tanpa kolom HIV (simpan otomatis) dan kiriman yang memaksa kolom HIV: nilai lama tetap.
		for _, form := range []url.Values{
			{"tb_g_batuk2m": {"ya"}, "tb_periksa": {"Biakan"}},
			{"tb_g_batuk2m": {"ya"}, "tb_periksa": {"Biakan"}, "tb_hiv": {"Menolak tes"}, "tb_hiv_edukasi_tgl": {"2020-01-01"}},
		} {
			if code, _ := k.post(t, "/rme/poli/"+vid+"/simpan/tb", form, map[string]string{"X-Autosave": "1"}); code >= 400 {
				t.Errorf("%s: simpan otomatis tb = %d", nama, code)
			}
			if code, _ := k.post(t, "/rme/poli/"+vid+"/simpan/tb", form, nil); code != http.StatusSeeOther {
				t.Errorf("%s: simpan tb = %d", nama, code)
			}
		}
	}
	// Nilai HIV tersimpan utuh dan bagian TB lain tersimpan oleh perawat.
	_, page, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "2026-03-04") || !strings.Contains(page, "Tes HIV dilakukan, hasil positif") || strings.Contains(page, "2020-01-01") {
		t.Error("nilai status HIV di bagian TB tertimpa oleh peran yang tidak berhak")
	}
	if !strings.Contains(page, `<option selected>Biakan</option>`) {
		t.Error("isian TB lain (tb_periksa) tidak tersimpan")
	}

	// Peringatan saat Selesaikan: diagnosis TB tanpa status HIV hanya diperingatkan bagi yang berhak.
	vid2 := daftarCelah(t, srv, "pkm-mantangai", "P-0007", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok.post(t, "/rme/poli/"+vid2+"/mulai", nil, nil)
	dok.post(t, "/rme/poli/"+vid2+"/simpan/tb", url.Values{"tb_g_batuk2m": {"ya"}}, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid2+"/dx", url.Values{"kode": {"A15.0"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("tambah diagnosis TB = %d", code)
	}
	if _, page := lain.post(t, "/rme/poli/"+vid2+"/selesai", url.Values{}, nil); strings.Contains(page, "Status HIV pasien TB") || !strings.Contains(page, "pemeriksaan bakteriologis") {
		t.Error("peringatan TB bagi dokter lain: status HIV tampil atau peringatan TB lain hilang")
	}
	if _, page := dok.post(t, "/rme/poli/"+vid2+"/selesai", url.Values{}, nil); !strings.Contains(page, "Status HIV pasien TB") {
		t.Error("dokter pemeriksa tidak mendapat peringatan status HIV TB")
	}

	// Daftar pasien TB: kolom HIV terlihat bagi pemeriksa, kosong bagi perawat; daftar tetap terbuka.
	if _, page, _ := dok.get(t, "/rme/poli/tb", nil); !strings.Contains(page, "Tes HIV dilakukan, hasil positif") {
		t.Error("daftar TB: dokter pemeriksa tidak melihat status HIV")
	}
	code, page, _ := pr.get(t, "/rme/poli/tb", nil)
	if code != http.StatusOK || !strings.Contains(page, "Paulus Dummy") {
		t.Fatalf("daftar TB bagi perawat = %d, pasien harus tetap tampil", code)
	}
	if strings.Contains(page, "Tes HIV dilakukan") || strings.Contains(page, "Menolak tes") {
		t.Error("daftar TB memuat status HIV bagi perawat")
	}
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	for _, bocor := range []string{"Tes HIV dilakukan", "tb_hiv", "2026-03-04"} {
		if strings.Contains(jejak, bocor) {
			t.Errorf("jejak memuat %q", bocor)
		}
	}
}

// TestAksesHIVBagianTBPoliTB: di Poli TB semua pemegang IzinPeriksa tetap melihat dan mengisi status HIV di bagian TB.
func TestAksesHIVBagianTBPoliTB(t *testing.T) {
	srv := testServer(t)
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", url.Values{"poli": {"TB|Ns. Contoh H"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	pr := masuk(t, srv, "perawat1")
	pr.get(t, "/rme/unit?u=pkm-mantangai", nil)
	if code, _ := pr.post(t, "/rme/poli/"+vid+"/simpan/tb", isianTBHIVUji, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan tb di Poli TB = %d", code)
	}
	_, page, _ := pr.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, `name="tb_hiv"`) || !strings.Contains(page, "2026-03-04") || strings.Contains(page, keteranganKhusus) {
		t.Error("petugas Poli TB tidak melihat status HIV di bagian TB")
	}
	if _, page, _ := pr.get(t, "/rme/poli/tb", nil); !strings.Contains(page, "Tes HIV dilakukan, hasil positif") {
		t.Error("daftar TB: status HIV tidak tampil bagi petugas Poli TB")
	}
}

// TestPemeriksaTidakDariSimpan: pemeriksa hanya ditetapkan oleh tombol Mulai (dokter), tidak oleh simpan bagian apa
// pun. Dokter pengganti yang menyimpan tanda vital lebih dulu tidak menjadi pemeriksa.
func TestPemeriksaTidakDariSimpan(t *testing.T) {
	srv := testServer(t)
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	pengganti := masuk(t, srv, "kapus1")
	sebagaiDokterKedua(t, pengganti)
	pengganti.post(t, "/rme/poli/"+vid+"/simpan/fisik", url.Values{"td_sis": {"120"}, "td_dia": {"80"}}, map[string]string{"X-Autosave": "1"})
	pengganti.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {"x"}}, nil)
	if _, page, _ := pengganti.get(t, "/rme/poli/periksa/"+vid, nil); punyaBagianHIV(page) {
		t.Fatal("dokter yang hanya menyimpan bagian menjadi pemeriksa")
	}
	if code, _ := pengganti.post(t, "/rme/poli/"+vid+"/simpan/hiv", isianHIVUji, nil); code != http.StatusForbidden {
		t.Errorf("simpan hiv tanpa pemeriksa = %d, want 403", code)
	}
	asli := masuk(t, srv, "dokter1")
	asli.get(t, "/rme/unit?u=pkm-mantangai", nil)
	asli.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	if _, page, _ := asli.get(t, "/rme/poli/periksa/"+vid, nil); !punyaBagianHIV(page) {
		t.Error("dokter yang menekan Mulai tidak menjadi pemeriksa")
	}
	if _, page, _ := pengganti.get(t, "/rme/poli/periksa/"+vid, nil); punyaBagianHIV(page) {
		t.Error("dokter pengganti ikut berhak")
	}
}

// TestMulaiBalapanDuaDokter: dua dokter menekan Mulai bersamaan (uji -race). Pemeriksa tetap satu dan tidak berganti.
func TestMulaiBalapanDuaDokter(t *testing.T) {
	srv := testServer(t)
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	a := masuk(t, srv, "dokter1")
	a.get(t, "/rme/unit?u=pkm-mantangai", nil)
	b := masuk(t, srv, "kapus1")
	sebagaiDokterKedua(t, b)

	mulai := make(chan struct{})
	var wg sync.WaitGroup
	for _, k := range []*klien{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-mulai
			k.do(t, k.tahan, http.MethodPost, "/rme/poli/"+vid+"/mulai", nil, nil)
		}()
	}
	close(mulai)
	wg.Wait()

	lihat := func() (bool, bool) {
		_, pa, _ := a.get(t, "/rme/poli/periksa/"+vid, nil)
		_, pb, _ := b.get(t, "/rme/poli/periksa/"+vid, nil)
		return punyaBagianHIV(pa), punyaBagianHIV(pb)
	}
	ha, hb := lihat()
	if ha == hb {
		t.Fatalf("pemeriksa harus tepat satu: dokter1=%v kapus1=%v", ha, hb)
	}
	// Penekanan Mulai berikutnya oleh keduanya tidak mengganti pemeriksa.
	a.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	b.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	ha2, hb2 := lihat()
	if ha2 != ha || hb2 != hb {
		t.Errorf("pemeriksa berganti: sebelum (%v,%v) sesudah (%v,%v)", ha, hb, ha2, hb2)
	}
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	if n := strings.Count(jejak, "UPDATE pemeriksa"); n != 1 {
		t.Errorf("entri UPDATE pemeriksa = %d, want 1", n)
	}
}

// TestDeniedSimpanHIVDiredam: penolakan simpan HIV berulang (simpan otomatis) dari pelaku yang sama pada kunjungan
// yang sama dicatat sekali per jendela, bukan tiap permintaan. Pelaku lain tetap dicatat.
func TestDeniedSimpanHIVDiredam(t *testing.T) {
	srv := testServer(t)
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	pr := masuk(t, srv, "perawat1")
	pr.get(t, "/rme/unit?u=pkm-mantangai", nil)
	bd := masuk(t, srv, "bidan1")
	bd.get(t, "/rme/unit?u=pkm-mantangai", nil)
	for i := 0; i < 8; i++ {
		if code, _ := pr.post(t, "/rme/poli/"+vid+"/simpan/hiv", url.Values{"hiv_r1": {"Non reaktif"}}, map[string]string{"X-Autosave": "1"}); code != http.StatusForbidden {
			t.Fatalf("simpan otomatis ke-%d = %d, want 403", i, code)
		}
	}
	bd.post(t, "/rme/poli/"+vid+"/simpan/hiv", url.Values{"hiv_r1": {"Non reaktif"}}, nil)
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	if n := strings.Count(jejak, "DENIED simpan bagian HIV"); n != 2 {
		t.Errorf("entri DENIED = %d, want 2 (satu per pelaku, diredam)", n)
	}
}
