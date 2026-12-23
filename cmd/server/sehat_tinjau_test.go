package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestSehatPerluDitinjau: Kunjungan Sehat menampilkan peringatan lunak (faktor risiko PTM, nifas) di layar tanpa
// menghalangi penyelesaian, dan isian faktor risiko PTM tersimpan lewat bagian PTM.
func TestSehatPerluDitinjau(t *testing.T) {
	srv := testServer(t)
	loket := masuk(t, srv, "loket1")
	_, _, h := loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/daftar/P-0001", url.Values{
		"poli": {"SEHAT|Ns. Contoh E"}, "penjamin": {"BPJS"}, "setuju": {"PASIEN_TERTULIS"}, "jenis": {"Sehat"}, "lanjut": {"1"},
	}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar Layanan Sehat gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	p := masuk(t, srv, "perawat1")
	p.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	p.post(t, "/rme/poli/"+vid+"/simpan/sehat", url.Values{"layanan": {"ptm"}, "tb": {"160"}, "bb": {"60"}, "td_sis": {"118"}, "td_dia": {"76"}}, nil)
	_, page, _ := p.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"Riwayat dan faktor risiko PTM", "Perlu ditinjau", "faktor risiko (merokok"} {
		if !strings.Contains(page, want) {
			t.Errorf("layar Kunjungan Sehat tidak memuat %q", want)
		}
	}
	if code, _ := p.post(t, "/rme/poli/"+vid+"/simpan/ptm", url.Values{"lp": {"78"}, "fr_merokok": {"Tidak"}, "fr_gula": {"Tidak"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan ptm = %d", code)
	}
	_, page, _ = p.get(t, "/rme/poli/periksa/"+vid, nil)
	if strings.Contains(page, "faktor risiko (merokok") {
		t.Error("peringatan faktor risiko harus hilang setelah dijawab")
	}
}
