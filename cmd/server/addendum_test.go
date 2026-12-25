package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// selesaiBiasa mendaftarkan kunjungan sakit P-0008 di Mantangai (dx J06.9 atau dx lain), mengisinya sebagai dokter1,
// dan menyelesaikannya dengan PIN. Mengembalikan ID kunjungan dan klien dokter1.
func selesaiBiasa(t *testing.T, srv *httptest.Server, pid, dx string) (string, *klien) {
	t.Helper()
	vid := daftarCelah(t, srv, "pkm-mantangai", pid, url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {"Batuk tiga hari"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan anamnesis = %d", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {dx}}, nil); code != http.StatusSeeOther {
		t.Fatalf("tambah dx = %d", code)
	}
	if code, page := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d %.300s", code, page)
	}
	return vid, dok
}

func formAddendum(alasan, bagian, isi, pin string) url.Values {
	return url.Values{"alasan": {alasan}, "bagian": {bagian}, "isi": {isi}, "pin": {pin}}
}

func TestAddendumDitambahDanTampil(t *testing.T) {
	srv := testServer(t)
	vid, dok := selesaiBiasa(t, srv, "P-0008", "J06.9")

	_, sebelum, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(sebelum, "Batuk tiga hari") || !strings.Contains(sebelum, "Tambah addendum") || strings.Contains(sebelum, "belum tersedia di prototipe") {
		t.Fatal("layar terkunci tanpa isi asli, tombol Addendum, atau masih memuat pesan lama")
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {"diubah"}}, nil); code != http.StatusConflict {
		t.Errorf("simpan langsung setelah selesai = %d, want 409", code)
	}

	code, _ := dok.post(t, "/rme/poli/"+vid+"/addendum", formAddendum("Salah ketik lama batuk", "anamnesis", "Lama batuk sebenarnya lima hari.", auth.DemoPIN), nil)
	if code != http.StatusSeeOther {
		t.Fatalf("tambah addendum = %d, want 303", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/addendum", formAddendum("Tambahan kedua", "", "Pasien diminta kontrol.", auth.DemoPIN), nil); code != http.StatusSeeOther {
		t.Fatalf("addendum kedua = %d", code)
	}

	_, per, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	i1, i2 := strings.Index(per, "Lama batuk sebenarnya lima hari."), strings.Index(per, "Pasien diminta kontrol.")
	if i1 < 0 || i2 < 0 || i1 > i2 {
		t.Fatalf("addendum tidak tampil berurutan di layar periksa (%d, %d)", i1, i2)
	}
	for _, want := range []string{"Salah ketik lama batuk", "Anamnesis", "WIB", "(dokter)", "Batuk tiga hari"} {
		if !strings.Contains(per, want) {
			t.Errorf("layar periksa tanpa %q", want)
		}
	}
	if strings.Contains(per, "Tanda tangan tidak sah") || !strings.Contains(per, "Ditandatangani secara elektronik") {
		t.Error("tanda tangan pemeriksaan asli tidak lagi sah setelah addendum")
	}
	// Isi asli tetap, dalam formulir yang terkunci.
	if !strings.Contains(bagian(t, per, `id="anamnesis"`, `id="h-fisik"`), "Batuk tiga hari") {
		t.Error("keluhan utama asli berubah")
	}

	_, rm, _ := dok.get(t, "/rme/poli/rm/P-0008", nil)
	var ent string
	for _, e := range entriRM(rm) {
		if strings.Contains(e, vid) {
			ent = e
		}
	}
	if ent == "" {
		t.Fatal("kunjungan tidak ada di rekam medis")
	}
	for _, want := range []string{"Addendum", "Lama batuk sebenarnya lima hari.", "Salah ketik lama batuk", "Pasien diminta kontrol.", "Batuk tiga hari"} {
		if !strings.Contains(ent, want) {
			t.Errorf("rekam medis tanpa %q", want)
		}
	}
}

func TestAddendumGalatPerKolomDanPIN(t *testing.T) {
	srv := testServer(t)
	vid, dok := selesaiBiasa(t, srv, "P-0008", "J06.9")
	kasus := []struct {
		nama string
		form url.Values
		want string
	}{
		{"alasan kosong", formAddendum("", "diagnosis", "Isi koreksi", auth.DemoPIN), "Alasan addendum wajib diisi."},
		{"isi kosong", formAddendum("Alasan", "", "  ", auth.DemoPIN), "Isi koreksi wajib diisi."},
		{"alasan 501", formAddendum(strings.Repeat("a", 501), "", "Isi", auth.DemoPIN), "Alasan terlalu panjang"},
		{"isi 4001", formAddendum("Alasan", "", strings.Repeat("b", 4001), auth.DemoPIN), "Isi koreksi terlalu panjang"},
		{"bagian tak baku", formAddendum("Alasan", "fisik", "Isi", auth.DemoPIN), "Pilih bagian dari daftar."},
		{"PIN salah", formAddendum("Alasan", "", "Isi", "000000"), "PIN tanda tangan tidak sesuai."},
		{"PIN kosong", formAddendum("Alasan", "", "Isi", ""), "Isi PIN tanda tangan."},
	}
	for _, k := range kasus {
		code, page := dok.post(t, "/rme/poli/"+vid+"/addendum", k.form, nil)
		if code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status = %d, want 422", k.nama, code)
		}
		if !strings.Contains(page, k.want) {
			t.Errorf("%s: halaman tanpa %q", k.nama, k.want)
		}
	}
	_, per, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(per, "Belum ada addendum.") {
		t.Error("ada addendum tersimpan dari kiriman yang ditolak")
	}
	// Isian yang sudah diketik tetap di formulir saat PIN salah.
	_, page := dok.post(t, "/rme/poli/"+vid+"/addendum", formAddendum("Alasan saya", "", "Isi saya", "000000"), nil)
	if !strings.Contains(page, "Alasan saya") || !strings.Contains(page, "Isi saya") {
		t.Error("isian hilang setelah PIN salah")
	}
}

func TestAddendumPemeriksaanBelumSelesaiDitolak(t *testing.T) {
	srv := testServer(t)
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/addendum", formAddendum("Alasan", "", "Isi", auth.DemoPIN), nil); code != http.StatusConflict {
		t.Errorf("addendum pada pemeriksaan terbuka = %d, want 409", code)
	}
}

func TestAddendumPeranTanpaIzinDanUnitLain(t *testing.T) {
	srv := testServer(t)
	vid, _ := selesaiBiasa(t, srv, "P-0008", "J06.9")

	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)
	if code, _ := lk.post(t, "/rme/poli/"+vid+"/addendum", formAddendum("Alasan", "", "Isi", auth.DemoPIN), nil); code != http.StatusForbidden {
		t.Errorf("loket menambah addendum = %d, want 403", code)
	}

	// Kunjungan di Puskesmas lain: 404 bagi dokter yang bekerja di Mantangai.
	lain := daftarCelah(t, srv, "pkm-palingkau", "P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	if code, _ := dok.post(t, "/rme/poli/"+lain+"/addendum", formAddendum("Alasan", "", "Isi", auth.DemoPIN), nil); code != http.StatusNotFound {
		t.Errorf("addendum pada kunjungan unit lain = %d, want 404", code)
	}
	if code, _ := dok.post(t, "/rme/poli/V-9999/addendum", formAddendum("Alasan", "", "Isi", auth.DemoPIN), nil); code != http.StatusNotFound {
		t.Errorf("addendum pada kunjungan tak ada = %d, want 404", code)
	}
	_, per, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(per, "Belum ada addendum.") {
		t.Error("ada addendum tersimpan dari penolakan")
	}
}

// TestAddendumKunjunganHIV: yang tak berhak atas data HIV ditolak 403 dengan pesan netral (tanpa kata HIV), tidak
// melihat isi addendum di layar periksa maupun rekam medis, dan penolakan tercatat tanpa isi. Dokter pemeriksa dapat
// menambah dan membaca.
func TestAddendumKunjunganHIV(t *testing.T) {
	srv := testServer(t)
	vid, dok := selesaiBiasa(t, srv, "P-0008", dxHIVUji)

	tak := bukanBerhak(t, func(u string) *klien { return masuk(t, srv, u) })
	for nama, k := range tak {
		code, page := k.post(t, "/rme/poli/"+vid+"/addendum", formAddendum("Alasan", "", "Isi", auth.DemoPIN), nil)
		if code != http.StatusForbidden {
			t.Errorf("%s: addendum pada kunjungan HIV = %d, want 403", nama, code)
		}
		if strings.Contains(strings.ToLower(page), "hiv") || strings.Contains(page, dxHIVUji) {
			t.Errorf("%s: pesan penolakan tidak netral", nama)
		}
		_, per, _ := k.get(t, "/rme/poli/periksa/"+vid, nil)
		if strings.Contains(per, `action="/rme/poli/`+vid+`/addendum"`) {
			t.Errorf("%s: formulir addendum tampil", nama)
		}
	}

	const rahasia = "CATATAN-KOREKSI-RAHASIA-XYZ"
	if code, page := dok.post(t, "/rme/poli/"+vid+"/addendum", formAddendum("Koreksi rencana", "rencana", rahasia, auth.DemoPIN), nil); code != http.StatusSeeOther {
		t.Fatalf("dokter pemeriksa menambah addendum = %d %.200s", code, page)
	}
	_, per, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(per, rahasia) {
		t.Error("dokter pemeriksa tidak melihat addendumnya")
	}
	_, rm, _ := dok.get(t, "/rme/poli/rm/P-0008", nil)
	if !strings.Contains(rm, rahasia) {
		t.Error("dokter pemeriksa tidak melihat addendum di rekam medis")
	}
	for nama, k := range tak {
		_, per, _ := k.get(t, "/rme/poli/periksa/"+vid, nil)
		_, rm, _ := k.get(t, "/rme/poli/rm/P-0008", nil)
		for tempat, halaman := range map[string]string{"layar periksa": per, "rekam medis": rm} {
			if strings.Contains(halaman, rahasia) || strings.Contains(halaman, "Koreksi rencana") {
				t.Errorf("%s: %s memuat isi addendum kunjungan HIV", nama, tempat)
			}
			if !strings.Contains(halaman, "Ada addendum pada kunjungan ini (terbatas).") {
				t.Errorf("%s: %s tanpa keterangan netral", nama, tempat)
			}
		}
	}
}

// TestAddendumJejakTanpaIsi: jejak aktivitas memuat CREATE addendum untuk ID kunjungan, tanpa alasan atau isi.
func TestAddendumJejakTanpaIsi(t *testing.T) {
	srv := testServer(t)
	vid, dok := selesaiBiasa(t, srv, "P-0008", "J06.9")
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/addendum", formAddendum("ALASAN-UNIK-QWE", "diagnosis", "ISI-UNIK-RTY J06.9 92000892", auth.DemoPIN), nil); code != http.StatusSeeOther {
		t.Fatalf("tambah addendum = %d", code)
	}
	adm := masuk(t, srv, "admin1")
	adm.get(t, "/rme/unit?u=pkm-mantangai", nil)
	_, page, _ := adm.get(t, "/rme/admin/jejak", nil)
	var n int
	for _, b := range uraiJejak(t, page) {
		if b.aksi == "CREATE addendum" {
			n++
			if !regexp.MustCompile(`^V-\d+$`).MatchString(b.target) || b.target != vid {
				t.Errorf("target CREATE addendum = %q, want %q", b.target, vid)
			}
		}
	}
	if n != 1 {
		t.Errorf("entri CREATE addendum = %d, want 1", n)
	}
	for _, dilarang := range []string{"ALASAN-UNIK-QWE", "ISI-UNIK-RTY", "92000892"} {
		if strings.Contains(page, dilarang) {
			t.Errorf("jejak memuat %q", dilarang)
		}
	}
}
