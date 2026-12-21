package main

import (
	"archive/zip"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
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

	// xlsx rekap: isi berkas (xlsx berupa zip terkompresi, jadi cek byte mentah dan teks yang diekstrak).
	today := time.Now().In(loket.WIB).Format("2006-01-02")
	if code, xl, _ := lk.get(t, "/rme/loket/kasir/rekap.xlsx?tanggal="+today, nil); code != http.StatusOK {
		t.Errorf("rekap.xlsx = %d", code)
	} else {
		if strings.Contains(xl, "HIV") {
			t.Error("xlsx rekap memuat HIV (byte mentah)")
		}
		if zr, err := zip.NewReader(strings.NewReader(xl), int64(len(xl))); err == nil {
			for _, f := range zr.File {
				rc, err := f.Open()
				if err != nil {
					continue
				}
				isi, _ := io.ReadAll(rc)
				_ = rc.Close()
				if strings.Contains(string(isi), "HIV") {
					t.Errorf("xlsx rekap memuat HIV di %s", f.Name)
				}
			}
		}
	}

	tid := daftar("TB|Ns. Contoh H")
	if code, body := lk.post(t, "/rme/loket/kasir/"+tid+"/item", url.Values{"kode": {"I.5.d"}, "qty": {"1"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("tambah tarif TB = %d: %.200s", code, body)
	}
	_, daftarKasir, _ := lk.get(t, "/rme/loket/kasir", nil)
	_, detailTB, _ := lk.get(t, "/rme/loket/kasir/"+tid, nil)
	if code, body := lk.post(t, "/rme/loket/kasir/"+tid+"/bayar", url.Values{"metode": {"Tunai"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("bayar TB = %d: %.200s", code, body)
	}
	_, kuitansiTB, _ := lk.get(t, "/rme/loket/kuitansi/"+tid, nil)
	for nama, body := range map[string]string{"daftar kasir": daftarKasir, "detail kasir TB": detailTB, "kuitansi TB": kuitansiTB} {
		if strings.Contains(body, "TB dan Paru") || strings.Contains(body, "Poli TB") {
			t.Errorf("%s membuka nama poli TB", nama)
		}
	}
	if !strings.Contains(detailTB, "Ruang Periksa") || !strings.Contains(kuitansiTB, "Ruang Periksa") {
		t.Error("detail kasir/kuitansi TB tidak memuat nama generik")
	}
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
