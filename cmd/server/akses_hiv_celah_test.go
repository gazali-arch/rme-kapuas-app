package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const tombolPemeriksa = "Saya dokter pemeriksa kunjungan ini"

var hanyaTBHIV = url.Values{"tb_hiv": {"Tes HIV dilakukan, hasil positif"}, "tb_hiv_edukasi_tgl": {"2026-03-04"}}

func kunjunganUmum(t *testing.T, srv *httptest.Server, pasien string) string {
	t.Helper()
	return daftarCelah(t, srv, "pkm-mantangai", pasien, url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
}

// TestKunjunganHanyaTBHIVTidakBocor: kunjungan yang hanya berisi tb_hiv tidak membuka bagian TB, tidak masuk daftar
// TB, tidak memicu peringatan atau audit "bagian sensitif: TB" bagi peran yang tak berhak HIV.
func TestKunjunganHanyaTBHIVTidakBocor(t *testing.T) {
	srv := testServer(t)
	vid := kunjunganUmum(t, srv, "P-0008")
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/tb", hanyaTBHIV, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan tb_hiv = %d", code)
	}
	pr := masuk(t, srv, "perawat1")
	pr.get(t, "/rme/unit?u=pkm-mantangai", nil)

	// Layar: bagian TB tertutup (tidak terbuka otomatis) bagi perawat, terbuka bagi dokter pemeriksa.
	_, pagePr, _ := pr.get(t, "/rme/poli/periksa/"+vid, nil)
	_, pageDok, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	bukaTB := func(p string) bool {
		return strings.Contains(p, `<details class="card sec" id="tb" open`)
	}
	if !strings.Contains(pagePr, `<details class="card sec" id="tb"`) {
		t.Fatal("bagian TB tidak ada di layar")
	}
	if bukaTB(pagePr) {
		t.Error("perawat: bagian TB terbuka otomatis hanya karena tb_hiv")
	}
	if !bukaTB(pageDok) {
		t.Error("dokter pemeriksa: bagian TB berisi status HIV tidak terbuka")
	}

	// Daftar TB: tidak ikut bagi perawat, ikut bagi dokter pemeriksa.
	_, daftarPr, _ := pr.get(t, "/rme/poli/tb", nil)
	if strings.Contains(daftarPr, "Paulus Dummy") {
		t.Error("daftar TB: kunjungan hanya-tb_hiv ikut daftar bagi perawat")
	}
	_, daftarDok, _ := dok.get(t, "/rme/poli/tb", nil)
	if !strings.Contains(daftarDok, "Paulus Dummy") || !strings.Contains(daftarDok, "Tes HIV dilakukan, hasil positif") {
		t.Error("daftar TB: dokter pemeriksa tidak melihat kunjungan dan status HIV")
	}

	// Audit: tidak ada "bagian sensitif: TB" dari perawat; tidak ada peringatan TB saat Selesaikan.
	_, sel := pr.post(t, "/rme/poli/"+vid+"/selesai", url.Values{}, nil)
	i := strings.Index(sel, `id="h-warn"`)
	if i < 0 {
		t.Fatal("tanpa bagian peringatan")
	}
	if w := sel[i : i+strings.Index(sel[i:], "</ul>")]; strings.Contains(w, "bakteriologis") || strings.Contains(w, "HIV") {
		t.Errorf("perawat: peringatan TB muncul untuk kunjungan hanya-tb_hiv: %s", w)
	}
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	if strings.Contains(jejak, "sensitif: TB") {
		t.Errorf("audit memuat 'bagian sensitif: TB' padahal hanya tb_hiv terisi")
	}
	if !strings.Contains(jejak, "sensitif: HIV, TB") {
		t.Error("audit dokter pemeriksa tidak mencatat HIV, TB")
	}

	// Bila ada isian TB lain, kunjungan masuk daftar dan TB tercatat bagi perawat.
	dok.post(t, "/rme/poli/"+vid+"/simpan/tb", url.Values{"tb_g_batuk2m": {"ya"}, "tb_hiv": {"Tes HIV dilakukan, hasil positif"}}, nil)
	_, daftarPr, _ = pr.get(t, "/rme/poli/tb", nil)
	if !strings.Contains(daftarPr, "Paulus Dummy") || strings.Contains(daftarPr, "Tes HIV dilakukan") {
		t.Error("daftar TB bagi perawat: baris harus ada dengan sel HIV kosong")
	}
}

// TestJadiPemeriksaSetelahPerawatPeriksa: perawat menekan Periksa lebih dulu; dokter menetapkan diri lewat tombol.
func TestJadiPemeriksaSetelahPerawatPeriksa(t *testing.T) {
	srv := testServer(t)
	vid := kunjunganUmum(t, srv, "P-0008")
	pr := masuk(t, srv, "perawat1")
	pr.get(t, "/rme/unit?u=pkm-mantangai", nil)
	pr.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	if _, page, _ := pr.get(t, "/rme/poli/periksa/"+vid, nil); strings.Contains(page, tombolPemeriksa) {
		t.Error("tombol pemeriksa tampil bagi perawat")
	}
	if code, _ := pr.post(t, "/rme/poli/"+vid+"/pemeriksa", nil, nil); code != http.StatusForbidden {
		t.Errorf("perawat POST pemeriksa = %d, want 403", code)
	}

	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, tombolPemeriksa) || punyaBagianHIV(page) {
		t.Fatal("dokter: tombol harus tampil dan HIV belum terbuka")
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/pemeriksa", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("dokter POST pemeriksa = %d", code)
	}
	_, page, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !punyaBagianHIV(page) || strings.Contains(page, tombolPemeriksa) {
		t.Error("setelah menetapkan: HIV harus terbuka dan tombol hilang")
	}
	// Dokter kedua: tombol tidak tampil, POST ditolak, tidak merebut.
	lain := masuk(t, srv, "kapus1")
	sebagaiDokterKedua(t, lain)
	_, pl, _ := lain.get(t, "/rme/poli/periksa/"+vid, nil)
	if strings.Contains(pl, tombolPemeriksa) || punyaBagianHIV(pl) {
		t.Error("dokter kedua melihat tombol atau HIV")
	}
	if code, _ := lain.post(t, "/rme/poli/"+vid+"/pemeriksa", nil, nil); code != http.StatusConflict {
		t.Errorf("dokter kedua POST pemeriksa = %d, want 409", code)
	}
	if _, pd, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil); !punyaBagianHIV(pd) {
		t.Error("pemeriksa asli kehilangan HIV")
	}
	if _, pl, _ = lain.get(t, "/rme/poli/periksa/"+vid, nil); punyaBagianHIV(pl) {
		t.Error("dokter kedua merebut pemeriksa")
	}
	// Penekanan ulang oleh pemeriksa idempoten dan audit tercatat sekali.
	dok.post(t, "/rme/poli/"+vid+"/pemeriksa", nil, nil)
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	if n := strings.Count(jejak, "UPDATE pemeriksa"); n != 1 {
		t.Errorf("entri UPDATE pemeriksa = %d, want 1", n)
	}
}

// TestJadiPemeriksaSyarat: tidak berlaku pada kunjungan yang belum dimulai.
func TestJadiPemeriksaBelumDimulai(t *testing.T) {
	srv := testServer(t)
	vid := kunjunganUmum(t, srv, "P-0008")
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/pemeriksa", nil, nil); code != http.StatusConflict {
		t.Errorf("POST pemeriksa sebelum dimulai = %d, want 409", code)
	}
}

// TestAuditDaftarTBKolomHIV: daftar TB mencatat satu entri tanpa isi bila kolom status HIV tampil bagi yang berhak,
// diredam per jendela; perawat yang tak berhak tidak menghasilkan entri itu.
func TestAuditDaftarTBKolomHIV(t *testing.T) {
	srv := testServer(t)
	vid := kunjunganUmum(t, srv, "P-0008")
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	dok.post(t, "/rme/poli/"+vid+"/simpan/tb", isianTBHIVUji, nil)
	pr := masuk(t, srv, "perawat1")
	pr.get(t, "/rme/unit?u=pkm-mantangai", nil)
	for i := 0; i < 3; i++ {
		pr.get(t, "/rme/poli/tb", nil)
	}
	adm := masuk(t, srv, "admin1")
	_, jejak, _ := adm.get(t, "/rme/admin/jejak", nil)
	if strings.Contains(jejak, "kolom status HIV") {
		t.Error("perawat menghasilkan entri audit kolom status HIV")
	}
	for i := 0; i < 3; i++ {
		dok.get(t, "/rme/poli/tb", nil)
	}
	_, jejak, _ = adm.get(t, "/rme/admin/jejak", nil)
	if n := strings.Count(jejak, "VIEW daftar pasien TB, kolom status HIV"); n != 1 {
		t.Errorf("entri kolom status HIV = %d, want 1 (diredam)", n)
	}
	for _, bocor := range []string{"Tes HIV dilakukan", "2026-03-04"} {
		if strings.Contains(jejak, bocor) {
			t.Errorf("jejak memuat %q", bocor)
		}
	}
}
