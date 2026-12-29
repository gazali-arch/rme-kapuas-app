package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// TestApotekResepRawatInapHTTP: permintaan obat dokter di rawat inap muncul di antrean Apotek, diserahkan dengan telaah dan
// penerima, lalu berstatus Diserahkan di rawat inap. Penolakan: tanpa telaah atau penerima, penyerahan ganda, peran lain.
func TestApotekResepRawatInapHTTP(t *testing.T) {
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	kfa := cat.KFAPaket()[0]
	obat, _ := cat.Obat(kfa)
	srv := testServer(t)
	rid, dok := rawatInapUji(t, srv)
	if code, _ := dok.post(t, "/rme/ranap/"+rid+"/minta_obat", url.Values{"o1_obat": {kfa}, "o1_dosis": {"500 mg"}, "o1_aturan": {"3x sehari"}, "o1_jumlah": {"3"}, "catatan_obat": {"Cek alergi"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("dokter menulis permintaan obat = %d", code)
	}

	ap := masuk(t, srv, "apoteker1")
	ap.get(t, "/rme/unit?u=pkm-mantangai", nil)
	code, page, _ := ap.get(t, "/rme/apotek", nil)
	if code != http.StatusOK || !strings.Contains(page, "Resep rawat inap") || !strings.Contains(page, "/rme/apotek/ranap/"+rid+"/O1") || !strings.Contains(page, "Telaah dan serahkan") {
		t.Fatalf("antrean Apotek (kode %d) harus memuat resep rawat inap %s/O1", code, rid)
	}
	code, page, _ = ap.get(t, "/rme/apotek/ranap/"+rid+"/O1", nil)
	if code != http.StatusOK || !strings.Contains(page, obat.Nama) || !strings.Contains(page, "Cek alergi") || !strings.Contains(page, "Serahkan obat") {
		t.Fatalf("layar telaah (kode %d) harus memuat obat, catatan, dan tombol serah", code)
	}

	// Penolakan: peran lain.
	for _, u := range []string{"perawat1", "dokter1", "loket1", "kapus1", "gfk1"} {
		k := masuk(t, srv, u)
		if c, _, _ := k.get(t, "/rme/apotek/ranap/"+rid+"/O1", nil); c != http.StatusForbidden {
			t.Errorf("%s membuka layar resep rawat inap Apotek = %d, want 403", u, c)
		}
		if c, _ := k.post(t, "/rme/apotek/ranap/"+rid+"/O1/serahkan", url.Values{"penerima": {"X"}}, nil); c != http.StatusForbidden {
			t.Errorf("%s menyerahkan resep rawat inap = %d, want 403", u, c)
		}
	}
	// Penolakan: Apotek Puskesmas lain tidak melihat rawat inap unit ini.
	lain := masuk(t, srv, "apoteker1")
	lain.get(t, "/rme/unit?u=pkm-palingkau", nil)
	if c, _, _ := lain.get(t, "/rme/apotek/ranap/"+rid+"/O1", nil); c != http.StatusNotFound && c != http.StatusForbidden {
		t.Errorf("Apotek Puskesmas lain membuka resep rawat inap = %d, want 404 atau 403", c)
	}

	// Telaah dan penerima wajib; tidak ada yang tersimpan.
	semua := url.Values{"penerima": {"Ns. Uji"}}
	for _, tl := range apotek.TelaahResep {
		semua.Add("telaah", tl.Kode)
	}
	if c, body := ap.post(t, "/rme/apotek/ranap/"+rid+"/O1/serahkan", url.Values{"penerima": {"Ns. Uji"}}, nil); c != http.StatusUnprocessableEntity || !strings.Contains(strings.ToLower(body), "telaah") {
		t.Errorf("serah tanpa telaah = %d, want 422 yang menyebut telaah", c)
	}
	if c, _ := ap.post(t, "/rme/apotek/ranap/"+rid+"/O1/serahkan", url.Values{"telaah": semua["telaah"]}, nil); c != http.StatusUnprocessableEntity {
		t.Errorf("serah tanpa penerima = %d, want 422", c)
	}
	if _, page, _ := dok.get(t, "/rme/ranap/"+rid+"?tab=cppt", nil); !strings.Contains(page, "Menunggu Apotek") {
		t.Error("setelah penolakan, permintaan harus masih Menunggu Apotek")
	}

	// Berhasil: status Diserahkan di Apotek dan di rawat inap.
	if c, body := ap.post(t, "/rme/apotek/ranap/"+rid+"/O1/serahkan", semua, nil); c != http.StatusSeeOther {
		t.Fatalf("serah = %d: %.300s", c, body)
	}
	_, page, _ = ap.get(t, "/rme/apotek/ranap/"+rid+"/O1", nil)
	if !strings.Contains(page, "Obat sudah diserahkan") || !strings.Contains(page, "Ns. Uji") {
		t.Error("layar resep harus menampilkan penyerahan")
	}
	if !strings.Contains(page, "DMY") {
		t.Error("penyerahan harus mencatat batch stok yang dipotong (FEFO)")
	}
	_, page, _ = dok.get(t, "/rme/ranap/"+rid+"?tab=cppt", nil)
	if !strings.Contains(page, "Diserahkan") || strings.Contains(page, "Menunggu Apotek") || !strings.Contains(page, "penerima Ns. Uji") {
		t.Error("rawat inap harus menampilkan status Diserahkan beserta penerima")
	}
	if c, _ := ap.post(t, "/rme/apotek/ranap/"+rid+"/O1/serahkan", semua, nil); c != http.StatusUnprocessableEntity {
		t.Errorf("serah ganda = %d, want 422", c)
	}
	if c, _ := dok.post(t, "/rme/ranap/"+rid+"/batal_obat", url.Values{"pid": {"O1"}, "alasan": {"terlambat"}}, nil); c != http.StatusUnprocessableEntity {
		t.Errorf("batal setelah diserahkan = %d, want 422", c)
	}
	_, page, _ = ap.get(t, "/rme/apotek", nil)
	if !strings.Contains(page, "Diserahkan") {
		t.Error("antrean Apotek harus menandai resep rawat inap Diserahkan")
	}
}

// rawatInapUji menyiapkan satu rawat inap aktif di Puskesmas Mantangai dan mengembalikan ID-nya beserta sesi dokter1.
func rawatInapUji(t *testing.T, srv *httptest.Server) (string, *klien) {
	t.Helper()
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0005", url.Values{"poli": {"UGD|dr. Jaga Contoh"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar UGD gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {"A09"}}, nil)
	dok.post(t, "/rme/poli/"+vid+"/simpan/akhir", url.Values{"rtl": {"Rujuk ke rawat inap"}, "prognosis": {"Baik"}}, nil)
	pr := masuk(t, srv, "perawat1")
	_, _, h = pr.do(t, pr.tahan, http.MethodPost, "/rme/ranap/masuk", url.Values{"vid": {vid}, "bed": {"B-1"}, "dpjp": {"dr. Jaga Contoh"}, "indikasi": {"Diare"}}, nil)
	rm := regexp.MustCompile(`^/rme/ranap/(R-\d+)\?`).FindStringSubmatch(h.Get("Location"))
	if rm == nil {
		t.Fatalf("terima pasien gagal: %q", h.Get("Location"))
	}
	return rm[1], dok
}

// Stok kurang: permintaan melebihi stok tetap diserahkan sebagian, dan kekurangan tampil di rawat inap agar dokter menulis
// permintaan baru untuk sisanya.
func TestApotekResepRawatInapStokKurang(t *testing.T) {
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	kfa := cat.KFAPaket()[1]
	obat, _ := cat.Obat(kfa)
	srv := testServer(t)
	rid, dok := rawatInapUji(t, srv)
	if code, _ := dok.post(t, "/rme/ranap/"+rid+"/minta_obat", url.Values{"o1_obat": {kfa}, "o1_dosis": {"1 tab"}, "o1_aturan": {"3x"}, "o1_jumlah": {"999"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("permintaan = %d", code)
	}
	ap := masuk(t, srv, "apoteker1")
	ap.get(t, "/rme/unit?u=pkm-mantangai", nil)
	semua := url.Values{"penerima": {"Ns. Uji"}}
	for _, tl := range apotek.TelaahResep {
		semua.Add("telaah", tl.Kode)
	}
	if c, body := ap.post(t, "/rme/apotek/ranap/"+rid+"/O1/serahkan", semua, nil); c != http.StatusSeeOther {
		t.Fatalf("serah = %d: %.300s", c, body)
	}
	_, page, _ := dok.get(t, "/rme/ranap/"+rid+"?tab=cppt", nil)
	if !strings.Contains(page, "Diserahkan sebagian") || !strings.Contains(page, "stok kurang") || !strings.Contains(page, obat.Nama) {
		t.Error("rawat inap harus menampilkan penyerahan sebagian beserta nama obat yang kurang")
	}
}
