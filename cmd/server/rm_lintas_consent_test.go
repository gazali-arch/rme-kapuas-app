package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Kode dasar baku pembukaan rekam medis lintas Puskesmas (sama dengan paket rajal).
const (
	DasarPasien   = "PERSETUJUAN_PASIEN"
	DasarKeluarga = "PERSETUJUAN_KELUARGA"
	DasarDarurat  = "GAWAT_DARURAT"
)

// formLintas membuat isian sah minimal untuk satu dasar pembukaan.
func formLintas(pid, dasar string) url.Values {
	f := url.Values{"pid": {pid}, "dasar": {dasar}}
	switch dasar {
	case DasarPasien:
		f.Set("bentuk", "TERTULIS")
	case DasarKeluarga:
		f.Set("bentuk", "ELEKTRONIK")
		f.Set("hubungan", "ANAK_DEWASA")
	}
	return f
}

func siapkanLintas(t *testing.T) (srv interface{ Close() }, dokter *klien, jejak func() string) {
	t.Helper()
	s := testServer(t)
	daftarCelah(t, s, "pkm-palingkau", "P-0008", url.Values{
		"poli": {"GIGI|drg. Contoh F"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	vid := daftarCelah(t, s, "pkm-mantangai", "P-0008", url.Values{
		"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok := masuk(t, s, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	return s, dok, func() string {
		_, j, _ := masuk(t, s, "admin1").get(t, "/rme/admin/jejak", nil)
		return j
	}
}

// TestLintasDasarSahDicatatBaku: tiap dasar sah membuka rincian Puskesmas lain dan tercatat sebagai kode baku.
func TestLintasDasarSahDicatatBaku(t *testing.T) {
	_, dok, jejak := siapkanLintas(t)
	kasus := []struct {
		nama string
		form url.Values
		want []string
	}{
		{"pasien", formLintas("P-0008", DasarPasien), []string{"dasar=PERSETUJUAN_PASIEN", "bentuk=TERTULIS"}},
		{"keluarga", formLintas("P-0008", DasarKeluarga), []string{"dasar=PERSETUJUAN_KELUARGA", "bentuk=ELEKTRONIK", "hubungan=ANAK_DEWASA"}},
		{"darurat tanpa catatan", formLintas("P-0008", DasarDarurat), []string{"dasar=GAWAT_DARURAT"}},
	}
	for _, k := range kasus {
		code, page := dok.post(t, "/rme/poli/rm-lintas", k.form, nil)
		if code != http.StatusOK || strings.Contains(page, "Rincian tertutup") || !strings.Contains(page, "pita-gigi") {
			t.Errorf("%s: buka lintas = %d, rincian belum terbuka", k.nama, code)
		}
	}
	j := jejak()
	if n := strings.Count(j, "VIEW_CROSS_FACILITY_RECORD"); n != 3 {
		t.Errorf("entri VIEW_CROSS_FACILITY_RECORD = %d, want 3", n)
	}
	for _, k := range kasus {
		for _, w := range k.want {
			if !strings.Contains(j, w) {
				t.Errorf("%s: jejak tanpa %q", k.nama, w)
			}
		}
	}
	for _, w := range []string{"pasien=P-0008", "dokter1", "dokter"} {
		if !strings.Contains(j, w) {
			t.Errorf("jejak tanpa %q (pelaku, peran, atau target)", w)
		}
	}
}

// TestLintasDasarTakSahDitolak: dasar kosong atau di luar pilihan baku, bentuk/hubungan wajib yang kosong, dan
// catatan terlalu panjang ditolak 422 dengan galat per kolom; rincian tetap tertutup dan tidak ada audit.
func TestLintasDasarTakSahDitolak(t *testing.T) {
	_, dok, jejak := siapkanLintas(t)
	kasus := []struct {
		nama string
		form url.Values
		want string
	}{
		{"tanpa dasar", url.Values{"pid": {"P-0008"}}, "Pilih dasar pembukaan"},
		{"dasar teks bebas lama", url.Values{"pid": {"P-0008"}, "alasan": {"pasien HIV perlu riwayat"}}, "Pilih dasar pembukaan"},
		{"dasar di luar pilihan", url.Values{"pid": {"P-0008"}, "dasar": {"ASAL"}}, "Pilih dasar pembukaan"},
		{"pasien tanpa bentuk", url.Values{"pid": {"P-0008"}, "dasar": {DasarPasien}}, "Pilih bentuk persetujuan"},
		{"bentuk di luar pilihan", url.Values{"pid": {"P-0008"}, "dasar": {DasarPasien}, "bentuk": {"LISAN"}}, "Pilih bentuk persetujuan"},
		{"keluarga tanpa hubungan", url.Values{"pid": {"P-0008"}, "dasar": {DasarKeluarga}, "bentuk": {"TERTULIS"}}, "Pilih hubungan keluarga"},
		{"keluarga hubungan di luar pilihan", url.Values{"pid": {"P-0008"}, "dasar": {DasarKeluarga}, "bentuk": {"TERTULIS"}, "hubungan": {"TETANGGA"}}, "Pilih hubungan keluarga"},
		{"keluarga tanpa bentuk dan hubungan", url.Values{"pid": {"P-0008"}, "dasar": {DasarKeluarga}}, "Pilih bentuk persetujuan"},
		{"darurat catatan 101 karakter", url.Values{"pid": {"P-0008"}, "dasar": {DasarDarurat}, "catatan": {strings.Repeat("a", 101)}}, "paling banyak 100 karakter"},
	}
	for _, k := range kasus {
		code, page := dok.post(t, "/rme/poli/rm-lintas", k.form, nil)
		if code != http.StatusUnprocessableEntity || !strings.Contains(page, k.want) {
			t.Errorf("%s: kode %d, want 422 dengan %q", k.nama, code, k.want)
		}
		if !strings.Contains(page, "Rincian tertutup") {
			t.Errorf("%s: rincian Puskesmas lain terbuka tanpa dasar sah", k.nama)
		}
	}
	// Galat kolom hubungan muncul bersama bentuk pada isian keluarga yang kosong, tanpa panic.
	if _, page := dok.post(t, "/rme/poli/rm-lintas", url.Values{"pid": {"P-0008"}, "dasar": {DasarKeluarga}}, nil); !strings.Contains(page, "Pilih hubungan keluarga") {
		t.Error("galat hubungan tidak tampil bersama galat bentuk")
	}
	// Isian lain tidak dihapus: dasar dan bentuk yang sah tetap terpilih saat hubungan kurang.
	_, page := dok.post(t, "/rme/poli/rm-lintas", url.Values{"pid": {"P-0008"}, "dasar": {DasarKeluarga}, "bentuk": {"TERTULIS"}}, nil)
	if !strings.Contains(page, `value="PERSETUJUAN_KELUARGA" checked`) || !strings.Contains(page, `value="TERTULIS" checked`) {
		t.Error("isian dasar dan bentuk hilang setelah galat")
	}
	if code, _ := dok.post(t, "/rme/poli/rm-lintas", url.Values{"pid": {"P-0008"}, "dasar": {DasarDarurat}, "catatan": {strings.Repeat("a", 101)}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("catatan panjang = %d", code)
	}
	if n := strings.Count(jejak(), "VIEW_CROSS_FACILITY_RECORD"); n != 0 {
		t.Errorf("pembukaan ditolak tetap tercatat %d entri", n)
	}
}

// TestLintasAuditTanpaTeksBebas: catatan gawat darurat dan teks lama (alasan) tidak masuk jejak aktivitas.
func TestLintasAuditTanpaTeksBebas(t *testing.T) {
	_, dok, jejak := siapkanLintas(t)
	f := formLintas("P-0008", DasarDarurat)
	f.Set("catatan", "korban kecelakaan lalu lintas")
	f.Set("alasan", "pasien HIV rahasia")
	f.Set("hubungan", "SUAMI_ISTRI") // tidak relevan untuk gawat darurat
	code, page := dok.post(t, "/rme/poli/rm-lintas", f, nil)
	if code != http.StatusOK || !strings.Contains(page, "korban kecelakaan lalu lintas") {
		t.Fatalf("buka darurat dengan catatan = %d", code)
	}
	j := jejak()
	for _, dilarang := range []string{"korban kecelakaan", "HIV", "alasan=", "catatan=", "hubungan=SUAMI_ISTRI"} {
		if strings.Contains(j, dilarang) {
			t.Errorf("jejak memuat %q", dilarang)
		}
	}
	if !strings.Contains(j, "dasar=GAWAT_DARURAT") {
		t.Error("jejak tidak mencatat gawat darurat")
	}
	// Peringatan di layar agar petugas tidak menulis diagnosis.
	_, form, _ := dok.get(t, "/rme/poli/rm/P-0008", nil)
	if !strings.Contains(form, "Jangan menulis nama penyakit atau diagnosis") || !strings.Contains(form, `maxlength="100"`) || strings.Contains(form, `name="alasan"`) {
		t.Error("formulir tanpa peringatan diagnosis, batas 100, atau masih memuat kolom alasan")
	}
}

// TestLintasHakAksesTetap: hanya peran pemeriksa yang boleh membuka; yang lain tetap 403 dan tidak tercatat.
func TestLintasHakAksesTetap(t *testing.T) {
	srv := testServer(t)
	for _, u := range []string{"loket1", "kapus1", "admin1"} {
		k := masuk(t, srv, u)
		if code, _ := k.post(t, "/rme/poli/rm-lintas", formLintas("P-0008", DasarPasien), nil); code != http.StatusForbidden {
			t.Errorf("%s membuka lintas = %d, want 403", u, code)
		}
		if code, _ := k.post(t, "/rme/poli/rm-lintas", formLintas("P-0008", DasarDarurat), nil); code != http.StatusForbidden {
			t.Errorf("%s membuka lintas darurat = %d, want 403", u, code)
		}
	}
	_, j, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	if strings.Contains(j, "VIEW_CROSS_FACILITY_RECORD") {
		t.Error("percobaan peran tak berhak tercatat sebagai pembukaan")
	}
}

// TestLintasIsolasiTidakMelonggar: dasar sah hanya membuka rincian di layar rekam medis; pasien tak dikenal 404,
// dan rincian kunjungan Puskesmas lain tetap tidak dapat dibuka lewat layar pemeriksaan Puskesmas aktif.
func TestLintasIsolasiTidakMelonggar(t *testing.T) {
	s := testServer(t)
	vidLain := daftarCelah(t, s, "pkm-palingkau", "P-0008", url.Values{
		"poli": {"GIGI|drg. Contoh F"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok := masuk(t, s, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	if code, _ := dok.post(t, "/rme/poli/rm-lintas", formLintas("P-TIDAK-ADA", DasarDarurat), nil); code != http.StatusNotFound {
		t.Errorf("pasien tak dikenal = %d, want 404", code)
	}
	if code, _ := dok.post(t, "/rme/poli/rm-lintas", formLintas("P-0008", DasarDarurat), nil); code != http.StatusOK {
		t.Fatalf("buka lintas = %d", code)
	}
	if code, _, _ := dok.get(t, "/rme/poli/periksa/"+vidLain, nil); code == http.StatusOK {
		t.Errorf("layar pemeriksaan kunjungan Puskesmas lain terbuka (%d) setelah dasar lintas", code)
	}
	// Dasar tidak "menempel": tanpa dasar baru, tampilan biasa tetap menutup rincian.
	_, page, _ := dok.get(t, "/rme/poli/rm/P-0008", nil)
	if !strings.Contains(page, "Rincian tertutup") {
		t.Error("rincian Puskesmas lain tetap terbuka pada tampilan biasa setelah satu kali pembukaan")
	}
	// Pustu: tetap tertutup untuk kunjungan di luar desa penugasan, apa pun dasarnya.
	pu := masuk(t, s, "pustu1")
	_, p2 := pu.post(t, "/rme/poli/rm-lintas", formLintas("P-0008", DasarDarurat), nil)
	if strings.Contains(p2, "pita-gigi") && !strings.Contains(p2, "luar desa penugasan Anda") {
		t.Error("Pustu melihat rincian di luar desa penugasan")
	}
}
