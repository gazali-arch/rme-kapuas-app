package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// TestSkriningPTMPuskesmas: sub-layanan "Skrining PTM" pada Kunjungan Sehat di Puskesmas memunculkan skrining PTM
// (dan geriatri untuk lansia) dengan syarat yang sama seperti di Pustu.
func TestSkriningPTMPuskesmas(t *testing.T) {
	srv := testServer(t)
	loket := masuk(t, srv, "loket1")
	daftar := func(pasien string) string {
		t.Helper()
		_, _, h := loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/daftar/"+pasien, url.Values{
			"poli": {"SEHAT|Ns. Contoh E"}, "penjamin": {"BPJS"}, "setuju": {"PASIEN_TERTULIS"}, "jenis": {"Sehat"}, "lanjut": {"1"},
		}, nil)
		m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
		if m == nil {
			t.Fatalf("daftar Layanan Sehat %s gagal: %q", pasien, h.Get("Location"))
		}
		return m[1]
	}
	p := masuk(t, srv, "perawat1")

	// Dewasa 36 tahun: pengukuran dasar cukup, gula darah tidak wajib bila hasil normal.
	vid := daftar("P-0001")
	p.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	_, page, _ := p.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "Skrining PTM (dewasa dan lansia)") || strings.Contains(page, "Lingkar perut (cm)") {
		t.Error("sub-layanan Skrining PTM harus tersedia, tetapi bagian skriningnya baru muncul setelah dicentang")
	}
	p.post(t, "/rme/poli/"+vid+"/simpan/sehat", url.Values{"layanan": {"ptm"}, "tb": {"160"}, "bb": {"60"}, "td_sis": {"118"}, "td_dia": {"76"}}, nil)
	_, page, _ = p.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "Skrining PTM dewasa") || !strings.Contains(page, "Lingkar perut (cm)") || strings.Contains(page, "Skrining geriatri") {
		t.Error("skrining PTM dewasa harus tampil setelah sub-layanan dicentang")
	}
	if code, body := p.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Lingkar perut belum diisi") {
		t.Errorf("selesai tanpa lingkar perut = %d, harus 422", code)
	}
	if code, _ := p.post(t, "/rme/poli/"+vid+"/simpan/ptm", url.Values{"lp": {"78"}, "ptm_jiwa": {"Normal"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan ptm = %d", code)
	}
	if code, body := p.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Errorf("selesai skrining PTM lengkap = %d, want 303: %.200s", code, body)
	}

	// Lansia: gula darah dan geriatri wajib.
	vid2 := daftar("P-0004")
	p.post(t, "/rme/poli/"+vid2+"/mulai", nil, nil)
	p.post(t, "/rme/poli/"+vid2+"/simpan/sehat", url.Values{"layanan": {"ptm"}, "tb": {"165"}, "bb": {"62"}, "td_sis": {"120"}, "td_dia": {"80"}}, nil)
	p.post(t, "/rme/poli/"+vid2+"/simpan/ptm", url.Values{"lp": {"85"}}, nil)
	_, page, _ = p.get(t, "/rme/poli/periksa/"+vid2, nil)
	if !strings.Contains(page, "Skrining PTM dan geriatri lansia") {
		t.Error("lansia harus mendapat skrining geriatri")
	}
	code, body := p.post(t, "/rme/poli/"+vid2+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil)
	for _, want := range []string{"Gula darah wajib diperiksa", "SKILAS belum dijawab lengkap"} {
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, want) {
			t.Errorf("selesai lansia = %d, tidak memuat %q", code, want)
		}
	}

	// Balita tidak memakai skrining PTM.
	vid3 := daftar("P-0011")
	p.post(t, "/rme/poli/"+vid3+"/mulai", nil, nil)
	p.post(t, "/rme/poli/"+vid3+"/simpan/sehat", url.Values{"layanan": {"ptm"}}, nil)
	if code, body := p.post(t, "/rme/poli/"+vid3+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "belum 18 tahun") {
		t.Errorf("skrining PTM untuk balita = %d, harus 422", code)
	}
}
