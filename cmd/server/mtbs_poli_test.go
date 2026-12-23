package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// TestMTBSPoliAnakPuskesmas: Poli Anak di Puskesmas memakai bagan MTBS untuk pasien 0–59 bulan; pasien dewasa tetap
// memakai SOAP biasa. Klasifikasi merah tanpa rujukan FKRTL atau rawat inap memunculkan peringatan lunak.
func TestMTBSPoliAnakPuskesmas(t *testing.T) {
	srv := testServer(t)
	loket := masuk(t, srv, "loket1")
	daftar := func(pasien string) string {
		t.Helper()
		_, _, h := loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/daftar/"+pasien, url.Values{
			"poli": {"ANAK|Ns. Contoh E"}, "penjamin": {"BPJS"}, "setuju": {"PASIEN_TERTULIS"}, "jenis": {"Sakit"}, "lanjut": {"1"},
		}, nil)
		m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
		if m == nil {
			t.Fatalf("daftar Poli Anak %s gagal: %q", pasien, h.Get("Location"))
		}
		return m[1]
	}
	p := masuk(t, srv, "perawat1")

	vid := daftar("P-0011") // balita 30 bulan
	if code, _ := p.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("mulai = %d", code)
	}
	_, page, _ := p.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"Bagan MTBS balita sakit (2–59 bulan)", "Batuk dan/atau sukar bernapas", "ke fasilitas rujukan (FKRTL) atau rawat inap"} {
		if !strings.Contains(page, want) {
			t.Errorf("Poli Anak tidak memuat %q", want)
		}
	}
	if code, _ := p.post(t, "/rme/poli/"+vid+"/simpan/mtbs", url.Values{"mtbs_GAWAT_ada": {"ya"}, "mtbs_GAWAT_klas": {"Penyakit Sangat Berat"}, "mtbs_GAWAT_warna": {"Merah"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan MTBS = %d", code)
	}
	if code, body := p.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusOK || !strings.Contains(body, "Rujuk ke FKRTL atau Rujuk ke rawat inap") {
		t.Errorf("selesai dengan klasifikasi merah tanpa rujukan = %d, harus memperingatkan", code)
	}

	vid2 := daftar("P-0001") // dewasa
	p.post(t, "/rme/poli/"+vid2+"/mulai", nil, nil)
	_, page, _ = p.get(t, "/rme/poli/periksa/"+vid2, nil)
	if strings.Contains(page, "Bagan MTBS") {
		t.Error("pasien dewasa di Poli Anak tidak memakai bagan MTBS")
	}
}
