package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// TestKlaimJKNNonKapitasi: ANC dan KB peserta BPJS yang selesai masuk daftar kerja klaim non-kapitasi; KB metode
// tindakan tidak dapat diselesaikan tanpa informed consent; daftar hanya untuk Admin Puskesmas dan Kapus.
func TestKlaimJKNNonKapitasi(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0009", url.Values{
		"poli": {"SEHAT|Ns. Contoh E"}, "penjamin": {"BPJS"}, "setuju": {"PASIEN_TERTULIS"}, "jenis": {"Sehat"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar Layanan Sehat gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	p := masuk(t, srv, "perawat1")
	if code, _ := p.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("mulai = %d", code)
	}
	_, page, _ := p.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "ANC terpadu") || !strings.Contains(page, "Skrining pre-eklampsia") || !strings.Contains(page, "Kunjungan nifas") {
		t.Fatal("layar Kunjungan Sehat harus memuat ANC terpadu dan nifas")
	}
	auto := map[string]string{"X-Autosave": "1"}
	isian := url.Values{"layanan": {"anc", "kb"}, "td_sis": {"110"}, "td_dia": {"70"}, "bb": {"58"}, "anc_uk": {"24"}, "anc_kunjungan": {"K2"},
		"anc_tfu": {"22"}, "anc_djj": {"140"}, "anc_butir": {"fisik", "obstetri", "ttd"}, "kb_metode": {"Implan"}, "kb_kunjungan": {"Peserta baru"}}
	if code, body := p.post(t, "/rme/poli/"+vid+"/simpan/sehat", isian, auto); code != http.StatusOK || !strings.Contains(body, "informed consent") {
		t.Fatalf("simpan tanpa informed consent = %d: %.300s", code, body)
	}
	if code, page := p.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "informed consent") {
		t.Fatalf("selesai KB Implan tanpa informed consent = %d, want 422", code)
	}
	isian.Set("kb_ic", "ya")
	if code, _ := p.post(t, "/rme/poli/"+vid+"/simpan/sehat", isian, auto); code != http.StatusOK {
		t.Fatalf("simpan = %d", code)
	}
	if code, _ := p.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d", code)
	}

	adm := masuk(t, srv, "admin1")
	code, page, _ := adm.get(t, "/rme/klaim", nil)
	if code != http.StatusOK || !strings.Contains(page, "Marlina Dummy") || !strings.Contains(page, "K2 · 24 minggu") || !strings.Contains(page, "Implan · Peserta baru") {
		t.Fatalf("daftar klaim = %d, harus memuat ANC dan KB peserta BPJS", code)
	}
	if strings.Count(page, "Belum lengkap") != 0 {
		t.Error("ANC dan KB yang lengkap tidak boleh ditandai belum lengkap")
	}
	code, page, _ = adm.get(t, "/rme/klaim/cetak?jenis=ANC", nil)
	if code != http.StatusOK || !strings.Contains(page, "Rekap Pelayanan Pemeriksaan kehamilan (ANC) Peserta JKN") || !strings.Contains(page, "0009990000009") || strings.Contains(page, "Implan") {
		t.Errorf("lembar rekap ANC = %d", code)
	}
	if code, _, _ := adm.get(t, "/rme/klaim/cetak?jenis=GIGI", nil); code != http.StatusNotFound {
		t.Errorf("jenis klaim tidak dikenal = %d, want 404", code)
	}
	if _, jejak, _ := adm.get(t, "/rme/admin/jejak", nil); !strings.Contains(jejak, "EXPORT_DATA klaim JKN non-kapitasi") {
		t.Error("cetak rekap klaim harus tercatat di jejak aktivitas")
	}
	for _, user := range []string{"dokter1", "loket1", "perawat1"} {
		if code, _, _ := masuk(t, srv, user).getTahan(t, "/rme/klaim"); code != http.StatusForbidden {
			t.Errorf("%s membuka klaim JKN = %d, want 403", user, code)
		}
	}
	if code, _, _ := masuk(t, srv, "kapus1").get(t, "/rme/klaim", nil); code != http.StatusOK {
		t.Errorf("Kapus membuka klaim JKN = %d", code)
	}
}
