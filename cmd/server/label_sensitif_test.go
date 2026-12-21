package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestKasirDanTVTidakMembukaLabelSensitif: nama tes HIV tidak tampil pada layar kasir, kuitansi, dan rekap kasir;
// poli TB tidak tampil pada TV ruang tunggu.
func TestKasirDanTVTidakMembukaLabelSensitif(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	daftar := func(poli string) string {
		t.Helper()
		code, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{
			"poli": {poli}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"},
		}, nil)
		m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
		if code != http.StatusSeeOther || m == nil {
			t.Fatalf("daftar %s = %d ke %q", poli, code, h.Get("Location"))
		}
		return m[1]
	}
	vid := daftar("UMUM|dr. Contoh A")
	if code, body := lk.post(t, "/rme/loket/kasir/"+vid+"/item", url.Values{"kode": {"I.3.d"}, "qty": {"1"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("tambah tarif sensitif = %d: %.200s", code, body)
	}
	_, detail, _ := lk.get(t, "/rme/loket/kasir/"+vid, nil)
	if !strings.Contains(detail, "Pemeriksaan laboratorium") || !strings.Contains(detail, "35.000") {
		t.Errorf("kasir harus memuat uraian generik dan tarif asli: %.0s", detail)
	}
	if code, body := lk.post(t, "/rme/loket/kasir/"+vid+"/bayar", url.Values{"metode": {"Tunai"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("bayar = %d: %.200s", code, body)
	}
	_, kuitansi, _ := lk.get(t, "/rme/loket/kuitansi/"+vid, nil)
	_, rekap, _ := lk.get(t, "/rme/loket/kasir/rekap", nil)
	for nama, body := range map[string]string{"kasir": detail, "kuitansi": kuitansi, "rekap": rekap} {
		for _, dilarang := range []string{"HIV", "Narkoba", "BTA", "Syphilis", "HBsAg"} {
			if strings.Contains(body, dilarang) {
				t.Errorf("%s membuka nama tes sensitif %q", nama, dilarang)
			}
		}
	}
	if !strings.Contains(kuitansi, "Pemeriksaan laboratorium") {
		t.Error("kuitansi tidak memuat uraian generik")
	}

	daftar("TB|Ns. Contoh H")
	for _, path := range []string{"/rme/loket/tv", "/rme/loket/tv/isi"} {
		_, body, _ := lk.get(t, path, nil)
		if !strings.Contains(body, "Ruang Periksa") {
			t.Errorf("%s tidak memuat nama generik", path)
		}
		for _, dilarang := range []string{"Poli TB", "Paru", "TB dan"} {
			if strings.Contains(body, dilarang) {
				t.Errorf("%s membuka poli sensitif %q", path, dilarang)
			}
		}
		if regexp.MustCompile(`\bTB\b`).MatchString(body) {
			t.Errorf("%s memuat kata TB", path)
		}
	}
}
