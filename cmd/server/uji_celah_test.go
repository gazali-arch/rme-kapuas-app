package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// daftarCelah mendaftarkan pasien lewat Loket pada unit tertentu dan mengembalikan ID kunjungan.
func daftarCelah(t *testing.T, srv *httptest.Server, unit, pid string, form url.Values) string {
	t.Helper()
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u="+unit, nil)
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/"+pid, form, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar %s di %s gagal: %q", pid, unit, h.Get("Location"))
	}
	return m[1]
}

// TestUjiCelahAuditHIVKunjunganSehat: layar Kunjungan Sehat tidak punya bagian HIV, jadi tidak ada formulir
// simpan HIV di layar. Isian hiv_* yang tetap dikirim lewat POST langsung ditolak, tidak tersimpan, dan tidak
// mencatat entri VIEW. Perawat (bukan pemeriksa HIV) mendapat 403; dokter pemeriksa tetap 422 karena jenis kunjungan.
func TestUjiCelahAuditHIVKunjunganSehat(t *testing.T) {
	srv := testServer(t)
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0001", url.Values{
		"poli": {"SEHAT|Ns. Contoh E"}, "penjamin": {"UMUM"}, "jenis": {"Sehat"}, "lanjut": {"1"}})
	p := masuk(t, srv, "perawat1")
	p.get(t, "/rme/unit?u=pkm-mantangai", nil)
	if code, _ := p.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("mulai = %d", code)
	}
	code, page, _ := p.get(t, "/rme/poli/periksa/"+vid, nil)
	if code != http.StatusOK {
		t.Fatalf("layar sehat = %d", code)
	}
	if strings.Contains(page, "/simpan/hiv") {
		t.Error("layar Kunjungan Sehat memuat formulir HIV")
	}
	jumlah := func() int {
		_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
		return strings.Count(jejak, vid+" bagian sensitif: HIV")
	}
	if n := jumlah(); n != 0 {
		t.Fatalf("sebelum isian HIV tercatat %d kali", n)
	}
	isian := url.Values{"hiv_populasi": {"Populasi umum"}, "hiv_jenis_tes": {"Rapid HIV diagnostik (R1, R2, R3)"}, "hiv_r1": {"Reaktif"}}
	if code, _ := p.post(t, "/rme/poli/"+vid+"/simpan/hiv", isian, nil); code != http.StatusForbidden {
		t.Fatalf("simpan hiv oleh perawat pada Kunjungan Sehat = %d, harus ditolak (403)", code)
	}
	// Dokter pemeriksa lolos pemeriksaan hak akses HIV, tetapi tetap ditolak karena jenis kunjungannya (422).
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("mulai dokter = %d", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/hiv", isian, nil); code != http.StatusUnprocessableEntity {
		t.Fatalf("simpan hiv pada Kunjungan Sehat = %d, harus ditolak (422)", code)
	}
	if code, auto := dok.post(t, "/rme/poli/"+vid+"/simpan/hiv", isian, map[string]string{"X-Autosave": "1"}); code != http.StatusUnprocessableEntity || !strings.Contains(auto, "hanya untuk kunjungan sakit") {
		t.Errorf("simpan otomatis hiv pada Kunjungan Sehat = %d %s, harus 422", code, auto)
	}
	if n := jumlah(); n != 0 {
		t.Errorf("simpan (POST) mencatat VIEW: %d", n)
	}
	_, layar, _ := p.get(t, "/rme/poli/periksa/"+vid, nil)
	if n := jumlah(); n != 0 {
		t.Errorf("isian HIV yang ditolak tidak boleh tersimpan, tetapi entri VIEW HIV = %d", n)
	}
	if strings.Contains(layar, "Reaktif") {
		t.Error("layar Kunjungan Sehat memuat isi HIV yang ditolak")
	}
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	if strings.Contains(jejak, "Reaktif") {
		t.Error("jejak memuat isi HIV")
	}
}

// TestUjiCelahPustuDesaSendiri: nakes Pustu tetap melihat rincian kunjungan di titik layanan desanya sendiri
// pada rekam medis, sedangkan kunjungan Puskesmas induk untuk pasien yang sama tertutup.
func TestUjiCelahPustuDesaSendiri(t *testing.T) {
	srv := testServer(t)
	pu := masuk(t, srv, "pustu1")
	if code, _ := pu.post(t, "/rme/pustu/daftar", url.Values{"pasien": {"P-0002"}, "titik": {"upk-6203092005-03"}, "penjamin": {"UMUM"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("daftar kunjungan Pustu = %d", code)
	}
	_, page, _ := pu.get(t, "/rme/pustu", nil)
	m := regexp.MustCompile(`/rme/poli/(V-\d+)/mulai`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("kunjungan Pustu tidak tampil")
	}
	vid := m[1]
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("mulai = %d", code)
	}
	const keluhan = "Pusing desa sendiri uji celah"
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {keluhan}}, map[string]string{"X-Autosave": "1"}); code != http.StatusOK {
		t.Fatalf("simpan anamnesis = %d", code)
	}
	code, rm, _ := pu.get(t, "/rme/poli/rm/P-0002", nil)
	if code != http.StatusOK || !strings.Contains(rm, keluhan) {
		t.Errorf("rekam medis Pustu desa sendiri = %d, rincian kunjungan desa tidak tampil", code)
	}
	if strings.Contains(rm, "Rincian tertutup (kunjungan di luar desa penugasan Anda)") && !strings.Contains(rm, keluhan) {
		t.Error("kunjungan desa sendiri ditandai tertutup")
	}
}

// TestUjiCelahLintasPuskesmasTercatat: dokter membuka rekam medis pasien yang punya kunjungan di Puskesmas lain
// dengan dasar baku; pembukaan tercatat VIEW_CROSS_FACILITY_RECORD memuat pasien dan dasar, dan hanya setelah dasar dikirim.
func TestUjiCelahLintasPuskesmasTercatat(t *testing.T) {
	srv := testServer(t)
	daftarCelah(t, srv, "pkm-palingkau", "P-0008", url.Values{
		"poli": {"GIGI|drg. Contoh F"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", url.Values{
		"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	jumlah := func() int {
		_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
		return strings.Count(jejak, "VIEW_CROSS_FACILITY_RECORD")
	}
	if code, _, _ := dok.get(t, "/rme/poli/rm/P-0008?v="+vid, nil); code != http.StatusOK {
		t.Fatalf("rekam medis = %d", code)
	}
	if n := jumlah(); n != 0 {
		t.Fatalf("sebelum dasar dikirim tercatat %d entri lintas", n)
	}
	if code, _ := dok.post(t, "/rme/poli/rm-lintas", formLintas("P-0008", DasarPasien), nil); code != http.StatusOK {
		t.Fatalf("buka lintas = %d", code)
	}
	if n := jumlah(); n != 1 {
		t.Errorf("entri VIEW_CROSS_FACILITY_RECORD = %d, want 1", n)
	}
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	if !strings.Contains(jejak, "pasien=P-0008") || !strings.Contains(jejak, "dasar=PERSETUJUAN_PASIEN") || !strings.Contains(jejak, "dokter1") {
		t.Error("entri lintas tanpa pasien, dasar, atau pelaku")
	}
}

// TestUjiCelahManajemenPINKosong: aksi P1 yang memakai PIN (tetapkan) dengan PIN kosong oleh Kepala Puskesmas
// ditolak dengan pesan "Isi PIN tanda tangan." dan dokumen tidak ditetapkan.
func TestUjiCelahManajemenPINKosong(t *testing.T) {
	srv := testServer(t)
	tahun := strconv.Itoa(time.Now().In(loket.WIB).Year() + 1)
	kp := masuk(t, srv, "kapus1")
	code, lokasi := postLokasi(t, kp, "/rme/manajemen/p1/"+tahun+"/tetapkan", url.Values{"pin": {""}})
	if code != http.StatusSeeOther {
		t.Fatalf("tetapkan PIN kosong = %d", code)
	}
	u, err := url.Parse(lokasi)
	if err != nil {
		t.Fatalf("lokasi %q: %v", lokasi, err)
	}
	if got := u.Query().Get("galat"); got != "Isi PIN tanda tangan." {
		t.Errorf("galat = %q, want %q (lokasi %q)", got, "Isi PIN tanda tangan.", lokasi)
	}
}
