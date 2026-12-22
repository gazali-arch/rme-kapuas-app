package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestAuditLayarSehatDanCKGSensitif: layar Kunjungan Sehat dan CKG yang memuat isian TB tercatat sebagai VIEW
// (tanpa isi) hanya lewat GET; sebelum ada isian sensitif dan saat menyimpan (POST) tidak ada entri.
func TestAuditLayarSehatDanCKGSensitif(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	daftar := func(pid, jenis string) string {
		_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/"+pid, url.Values{
			"poli": {"SEHAT|Ns. Contoh E"}, "penjamin": {"UMUM"}, "jenis": {jenis}, "lanjut": {"1"}}, nil)
		m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
		if m == nil {
			t.Fatalf("daftar %s gagal: %q", jenis, h.Get("Location"))
		}
		return m[1]
	}
	p := masuk(t, srv, "perawat1")
	jumlah := func(vid string) int {
		_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
		return strings.Count(jejak, vid+" bagian sensitif: TB")
	}
	for _, c := range []struct{ pid, jenis string }{{"P-0001", "Sehat"}, {"P-0004", "CKG"}} {
		vid := daftar(c.pid, c.jenis)
		p.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
		if code, _, _ := p.get(t, "/rme/poli/periksa/"+vid, nil); code != http.StatusOK {
			t.Fatalf("%s: layar = %d", c.jenis, code)
		}
		if n := jumlah(vid); n != 0 {
			t.Errorf("%s: sebelum isian TB tercatat %d kali", c.jenis, n)
		}
		if code, _ := p.post(t, "/rme/poli/"+vid+"/simpan/tb", url.Values{"tb_g_batuk2m": {"ya"}, "tb_periksa": {"TCM TB"}}, nil); code != http.StatusSeeOther {
			t.Fatalf("%s: simpan tb = %d", c.jenis, code)
		}
		if n := jumlah(vid); n != 0 {
			t.Errorf("%s: simpan (POST) mencatat VIEW: %d", c.jenis, n)
		}
		p.get(t, "/rme/poli/periksa/"+vid, nil)
		if n := jumlah(vid); n != 1 {
			t.Errorf("%s: entri VIEW sensitif = %d, want 1", c.jenis, n)
		}
	}
}
