package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func formRacikan(ubah func(url.Values)) url.Values {
	f := url.Values{
		"racik_jenis": {"dtd"}, "racik_bentuk": {"kapsul"}, "racik_jumlah": {"20"},
		"racik_dosis": {"3 x 1 kapsul"}, "racik_aturan": {"Sesudah makan"},
		"b1_obat": {"92001267"}, "b1_dosis": {"125"}, "b1_satuand": {"mg"}, "b1_kuat": {"500"}, "b1_satuan": {"mg"},
		"b2_obat": {"92000565"}, "b2_dosis": {"2"}, "b2_satuand": {"mg"}, "b2_kuat": {"4"}, "b2_satuan": {"mg"},
	}
	if ubah != nil {
		ubah(f)
	}
	return f
}

// Alur racikan lewat HTTP: tambah (d.t.d.), isian ditolak tampil dengan isian dipertahankan, narkotika tidak dibulatkan,
// layar apotek, penyerahan, dan satu etiket per racikan. Server uji tanpa PostgreSQL (memori).
func TestResepRacikanAlurHTTP(t *testing.T) {
	srv := testServer(t)
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)

	// Isian tidak sah: 422, pesan per bahan, isian formulir tetap ada.
	code, body := dok.post(t, "/rme/poli/"+vid+"/resep-racikan", formRacikan(func(f url.Values) { f.Set("b2_dosis", "dua") }), nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "Bahan 2") || !strings.Contains(body, "dosis per satuan jadi") {
		t.Fatalf("isian rusak = %d; pesan per bahan tidak ada", code)
	}
	if !strings.Contains(body, `value="dua"`) || !strings.Contains(body, `value="3 x 1 kapsul"`) {
		t.Error("isian formulir hilang setelah ditolak")
	}
	// Narkotika dengan kebutuhan pecahan: ditolak. 125 mg x 15 / 500 = 3,75 tablet.
	code, body = dok.post(t, "/rme/poli/"+vid+"/resep-racikan", formRacikan(func(f url.Values) { f.Set("b1_nar", "ya"); f.Set("racik_jumlah", "15") }), nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "narkotika tidak dibulatkan") {
		t.Fatalf("narkotika pecahan = %d", code)
	}
	// Baris bahan tanpa obat tetapi berisi angka: ditolak, tidak dibuang diam-diam.
	code, body = dok.post(t, "/rme/poli/"+vid+"/resep-racikan", formRacikan(func(f url.Values) { f.Set("b3_dosis", "50") }), nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "Bahan 3: obat belum diisi") {
		t.Errorf("baris bahan tanpa obat = %d", code)
	}
	code, body = dok.post(t, "/rme/poli/"+vid+"/resep-racikan", formRacikan(func(f url.Values) { f.Set("b4_nar", "ya") }), nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "Bahan 4: obat belum diisi") {
		t.Errorf("narkotika tanpa obat = %d", code)
	}
	// Titik dengan tiga angka bisa berarti ribuan: ditolak.
	if code, body = dok.post(t, "/rme/poli/"+vid+"/resep-racikan", formRacikan(func(f url.Values) { f.Set("b1_dosis", "1.000") }), nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "ribuan") {
		t.Errorf("titik ambigu = %d", code)
	}
	// Jumlah bukan angka dan jenis tidak dikenal.
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep-racikan", formRacikan(func(f url.Values) { f.Set("racik_jumlah", "x") }), nil); code != http.StatusUnprocessableEntity {
		t.Errorf("jumlah bukan angka = %d", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep-racikan", formRacikan(func(f url.Values) { f.Set("racik_jenis", "lain") }), nil); code != http.StatusUnprocessableEntity {
		t.Errorf("jenis tidak dikenal = %d", code)
	}
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if strings.Contains(bagian(t, page, `id="resep"`, "</details>"), "Racikan kapsul") {
		t.Fatal("racikan tersimpan padahal semua isian ditolak")
	}

	// Sah.
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep-racikan", formRacikan(nil), nil); code != http.StatusSeeOther {
		t.Fatalf("tambah racikan = %d", code)
	}
	_, page, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	r := bagian(t, page, `id="resep"`, "</details>")
	for _, want := range []string{"Racikan kapsul: Paracetamol 500 mg Tablet &#43; Chlorphenamine", ": 5 sediaan", ": 10 sediaan", "dosis 125 mg per satuan jadi x 20, kekuatan sediaan 500 mg", `chip fx">racikan`} {
		if !strings.Contains(r, want) {
			t.Errorf("bagian resep tanpa %q", want)
		}
	}
	// Ubah jumlah satuan jadi dihitung ulang.
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep/0/ubah", url.Values{"dosis": {"3 x 1 kapsul"}, "aturan": {"Sesudah makan"}, "jumlah": {"40"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("ubah jumlah = %d", code)
	}
	_, page, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(bagian(t, page, `id="resep"`, "</details>"), ": 10 sediaan") {
		t.Error("kebutuhan tidak dihitung ulang setelah jumlah berubah")
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep/0/ubah", url.Values{"dosis": {"x"}, "aturan": {"y"}, "jumlah": {"0"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("jumlah 0 pada racikan = %d, want 422", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep/0/ubah", url.Values{"dosis": {"3 x 1 kapsul"}, "aturan": {"Sesudah makan"}, "jumlah": {"20"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("kembalikan jumlah = %d", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d", code)
	}

	// Apotek: induk racikan dan dua baris bahan; serahkan memotong stok bahan; satu etiket.
	ap := masuk(t, srv, "apoteker1")
	_, telaah, _ := ap.get(t, "/rme/apotek/resep/"+vid, nil)
	for _, want := range []string{"racikan", "bahan racikan", "Stok dipotong pada baris bahan di bawah"} {
		if !strings.Contains(telaah, want) {
			t.Errorf("layar telaah tanpa %q", want)
		}
	}
	_, stokSebelum, _ := ap.get(t, "/rme/apotek/stok", nil)
	serah := url.Values{"telaah": {"administratif", "farmasetik", "klinis"}, "penerima": {"Pasien sendiri"}}
	if code, _ := ap.post(t, "/rme/apotek/resep/"+vid+"/serahkan", serah, nil); code != http.StatusSeeOther {
		t.Fatalf("serahkan = %d", code)
	}
	if _, stokSesudah, _ := ap.get(t, "/rme/apotek/stok", nil); stokSesudah == stokSebelum {
		t.Error("stok tidak berubah setelah racikan diserahkan")
	}
	_, et, _ := ap.get(t, "/rme/apotek/resep/"+vid+"/etiket", nil)
	if n := strings.Count(et, `<p class="obat">Racikan kapsul: Paracetamol`); n != 1 || !strings.Contains(et, "Jumlah: 20 kapsul") {
		t.Errorf("etiket racikan = %d label; want 1 dengan 'Jumlah: 20 kapsul'", n)
	}

	// Audit: aksi tercatat tanpa isi.
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	n := 0
	for _, b := range uraiJejak(t, jejak) {
		if b.aksi == "CREATE resep racikan" && b.target == vid {
			n++
		}
	}
	if n != 1 {
		t.Errorf("entri audit racikan = %d, want 1", n)
	}
	if strings.Contains(jejak, "92001267") || strings.Contains(jejak, "Paracetamol") {
		t.Error("jejak memuat kode atau nama obat")
	}
}

// Kunjungan HIV: tambah racikan oleh yang tak berhak dijawab 403 netral dan resep tidak berubah.
func TestResepRacikanKunjunganHIVTertutup(t *testing.T) {
	srv := testServer(t)
	vid, dok := siapkanKunjunganHIV(t, srv, "UMUM|dr. Contoh A")
	_, per, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	sebelum := bagian(t, per, `id="resep"`, "</details>")
	for nama, k := range bukanBerhak(t, func(u string) *klien { return masuk(t, srv, u) }) {
		code, body := k.post(t, "/rme/poli/"+vid+"/resep-racikan", formRacikan(nil), nil)
		if code != http.StatusForbidden || !strings.Contains(body, pesanResepHIVUji) {
			t.Errorf("%s: racikan = %d, want 403 netral", nama, code)
		}
		if strings.Contains(body, "Racikan") || strings.Contains(body, namaARVUji) {
			t.Errorf("%s: jawaban membocorkan isi", nama)
		}
	}
	_, per, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if bagian(t, per, `id="resep"`, "</details>") != sebelum {
		t.Error("resep berubah walau ditolak")
	}
}

// Racikan tidak tersedia di Pustu: formulir tidak tampil dan POST ditolak.
func TestResepRacikanDitolakDiPustu(t *testing.T) {
	srv := testServer(t)
	pu := tamu(t, srv)
	if code, j, _ := pu.masukCoba(t, "pustu1", "demo"); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk pustu1 = %d", code)
	}
	if code, _ := pu.post(t, "/rme/pustu/daftar", url.Values{"pasien": {"P-0002"}, "titik": {"upk-6203092005-03"}, "penjamin": {"UMUM"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("daftar kunjungan Pustu = %d", code)
	}
	_, page, _ := pu.get(t, "/rme/pustu", nil)
	m := regexp.MustCompile(`/rme/poli/(V-\d+)/mulai`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("kunjungan Pustu tidak tampil")
	}
	vid := m[1]
	pu.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	if _, page, _ := pu.get(t, "/rme/poli/periksa/"+vid, nil); strings.Contains(page, "resep-racikan") {
		t.Error("formulir racikan tampil di Pustu")
	}
	if code, body := pu.post(t, "/rme/poli/"+vid+"/resep-racikan", formRacikan(nil), nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "tidak tersedia di Pustu") {
		t.Errorf("racikan di Pustu = %d", code)
	}
}
