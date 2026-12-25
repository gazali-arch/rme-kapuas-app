package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

const (
	kfaAmoxUji = "92000284" // Amoxicillin Trihydrate 250 mg Tablet
	kfaParaUji = "92001267" // Paracetamol 500 mg Tablet
)

func TestAlergiObatPeringatanResep(t *testing.T) {
	srv := testServer(t)
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	const umum = "Pasien punya catatan alergi obat: Amoxicillin. Periksa kembali."

	// Tanpa catatan alergi: tidak ada peringatan.
	for _, kfa := range []string{kfaAmoxUji, kfaParaUji} {
		if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {kfa}}, nil); code != http.StatusSeeOther {
			t.Fatalf("tambah resep %s = %d", kfa, code)
		}
	}
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if r := bagian(t, page, `id="resep"`, "</details>"); strings.Contains(r, "catatan alergi obat") || strings.Contains(r, "PERINGATAN ALERGI") {
		t.Error("peringatan alergi muncul tanpa catatan alergi")
	}

	// Alergi Makanan tidak memicu peringatan obat.
	dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"alergi_jenis": {"Makanan"}, "alergi_ket": {"Amoxicillin"}}, nil)
	_, page, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if strings.Contains(bagian(t, page, `id="resep"`, "</details>"), "catatan alergi obat") {
		t.Error("alergi makanan memicu peringatan alergi obat")
	}

	// Alergi obat: peringatan di bagian resep, merah hanya pada obat yang namanya cocok.
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"alergi_jenis": {"Obat"}, "alergi_ket": {"Amoxicillin"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan anamnesis = %d", code)
	}
	_, page, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	r := bagian(t, page, `id="resep"`, "</details>")
	if !strings.Contains(r, umum) {
		t.Errorf("bagian resep tanpa %q", umum)
	}
	if n := strings.Count(r, "PERINGATAN ALERGI"); n != 1 || !strings.Contains(r, "Amoxicillin Trihydrate 250 mg Tablet</strong>") {
		t.Errorf("peringatan merah = %d, want tepat 1 (amoxicillin)", n)
	}
	if !strings.Contains(r, "cocok dengan catatan alergi pasien (amoxicillin)") {
		t.Error("peringatan merah tidak menyebut kata yang cocok")
	}

	// Penyimpanan resep tidak terblokir saat alergi ada.
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep/0/ubah", url.Values{"dosis": {"3 x 1"}, "aturan": {"sesudah makan"}, "jumlah": {"15"}}, nil); code != http.StatusSeeOther {
		t.Errorf("ubah resep = %d, want 303", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep/1/ubah", url.Values{"dosis": {"3 x 1"}, "aturan": {"bila demam"}, "jumlah": {"10"}}, nil); code != http.StatusSeeOther {
		t.Errorf("ubah resep 2 = %d, want 303", code)
	}

	// Selesaikan: peringatan tampil (lunak), lalu "tetap" tetap menyelesaikan.
	code, page := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil)
	if code != http.StatusOK || !strings.Contains(page, umum) || !strings.Contains(page, `class="warn-merah"`) || !strings.Contains(page, "cocok dengan catatan alergi pasien") {
		t.Errorf("selesai tanpa tetap = %d; peringatan alergi tidak lengkap", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai dengan tetap = %d, want 303 (peringatan tidak memblokir)", code)
	}

	// Apotek menampilkan alergi seperti sebelumnya, dan teks alergi tidak masuk jejak audit.
	ap := masuk(t, srv, "apoteker1")
	if _, page, _ := ap.get(t, "/rme/apotek/resep/"+vid, nil); !strings.Contains(page, "Alergi: Obat Amoxicillin") {
		t.Error("layar apotek tanpa catatan alergi")
	}
	admin := masuk(t, srv, "admin1")
	_, jejak, _ := admin.get(t, "/rme/admin/jejak", nil)
	for _, b := range uraiJejak(t, jejak) {
		if b.target == vid && strings.Contains(strings.ToLower(b.aksi), "amoxicillin") {
			t.Errorf("jejak memuat teks alergi: %+v", b)
		}
	}
	if strings.Contains(jejak, "catatan alergi obat") {
		t.Error("jejak memuat teks peringatan alergi")
	}
}

// Tebus luar: tidak memotong stok, tampil di layar apotek dan etiket, selesai tidak terblokir.
func TestTebusLuarApotek(t *testing.T) {
	srv := testServer(t)
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	dok.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {kfaParaUji}}, nil)
	dok.post(t, "/rme/poli/"+vid+"/resep/0/ubah", url.Values{"dosis": {"3 x 1 tablet"}, "aturan": {"Bila demam"}, "jumlah": {"10"}}, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep/0/tebus", url.Values{"tebus": {"ya"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("tandai tebus luar = %d", code)
	}
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if r := bagian(t, page, `id="resep"`, "</details>"); !strings.Contains(r, "tebus di luar") || !strings.Contains(r, "Batalkan tebus di luar") {
		t.Error("baris resep tanpa tanda tebus di luar")
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d", code)
	}

	ap := masuk(t, srv, "apoteker1")
	_, sebelum, _ := ap.get(t, "/rme/apotek/stok", nil)
	_, telaah, _ := ap.get(t, "/rme/apotek/resep/"+vid, nil)
	if !strings.Contains(telaah, "Tebus di luar") || strings.Contains(telaah, "kurang 10") || strings.Contains(telaah, "Sebagian obat stoknya kurang") {
		t.Error("layar telaah: tebus luar tidak tampil atau dihitung sebagai kekurangan stok")
	}
	serah := url.Values{"telaah": {"administratif", "farmasetik", "klinis"}, "penerima": {"Pasien sendiri"}}
	if code, _ := ap.post(t, "/rme/apotek/resep/"+vid+"/serahkan", serah, nil); code != http.StatusSeeOther {
		t.Fatalf("serahkan = %d", code)
	}
	if _, sesudah, _ := ap.get(t, "/rme/apotek/stok", nil); sesudah != sebelum {
		t.Error("stok berubah padahal baris tebus luar")
	}
	_, telaah, _ = ap.get(t, "/rme/apotek/resep/"+vid, nil)
	if !strings.Contains(telaah, "Obat sudah diserahkan") || !strings.Contains(telaah, "Tebus di luar") {
		t.Error("catatan penyerahan tanpa keterangan tebus di luar")
	}
	_, et, _ := ap.get(t, "/rme/apotek/resep/"+vid+"/etiket", nil)
	for _, want := range []string{"Paracetamol 500 mg Tablet", "TEBUS DI LUAR", "Jumlah: 10 tablet"} {
		if !strings.Contains(et, want) {
			t.Errorf("etiket tanpa %q", want)
		}
	}
	if strings.Contains(et, "Batch ") {
		t.Error("etiket tebus luar memuat batch Puskesmas")
	}

	// Audit mencatat aksi tebus luar tanpa KFA.
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	n := 0
	for _, b := range uraiJejak(t, jejak) {
		if b.aksi == "UPDATE resep tebus luar" && b.target == vid {
			n++
		}
	}
	if n != 1 {
		t.Errorf("entri audit tebus luar = %d, want 1", n)
	}
	if strings.Contains(jejak, "tebus luar "+kfaParaUji) {
		t.Error("audit tebus luar memuat KFA")
	}
}

// Kunjungan HIV: tanda tebus luar mengikuti penjagaan yang sama dengan ubah resep, dan peringatan alergi tidak
// membuka keberadaan resep bagi yang tak berhak.
func TestTebusLuarDanAlergiKunjunganHIV(t *testing.T) {
	srv := testServer(t)
	vid, dok := siapkanKunjunganHIV(t, srv, "UMUM|dr. Contoh A")
	dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"alergi_jenis": {"Obat"}, "alergi_ket": {"Paracetamol"}}, nil)
	_, per, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	sebelum := bagian(t, per, `id="resep"`, "</details>")
	if !strings.Contains(sebelum, "Pasien punya catatan alergi obat: Paracetamol") || !strings.Contains(sebelum, "PERINGATAN ALERGI") {
		t.Fatal("dokter pemeriksa tidak melihat peringatan alergi pada resepnya")
	}
	for nama, k := range bukanBerhak(t, func(u string) *klien { return masuk(t, srv, u) }) {
		for _, idx := range []string{"0", "1", "99"} {
			code, body := k.post(t, "/rme/poli/"+vid+"/resep/"+idx+"/tebus", url.Values{"tebus": {"ya"}}, nil)
			if code != http.StatusForbidden || !strings.Contains(body, "dokter pemeriksa") || strings.Contains(body, "tidak ditemukan") {
				t.Errorf("%s idx %s: tebus = %d", nama, idx, code)
			}
		}
		_, page, _ := k.get(t, "/rme/poli/periksa/"+vid, nil)
		r := bagian(t, page, `id="resep"`, "</details>")
		if strings.Contains(r, "alergi") || strings.Contains(r, "PERINGATAN ALERGI") || strings.Contains(r, namaARVUji) {
			t.Errorf("%s: bagian resep terbatas membocorkan alergi atau obat", nama)
		}
	}
	_, per, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if sesudah := bagian(t, per, `id="resep"`, "</details>"); sesudah != sebelum {
		t.Error("resep berubah oleh yang tak berhak")
	}
	// Dokter pemeriksa tetap bisa menandai.
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep/1/tebus", url.Values{"tebus": {"ya"}}, nil); code != http.StatusSeeOther {
		t.Errorf("dokter pemeriksa tandai tebus = %d", code)
	}
}
