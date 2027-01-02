package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func setUnitCookie(t *testing.T, k *klien, unit string) {
	t.Helper()
	u, err := url.Parse(k.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	k.ikuti.Jar.SetCookies(u, []*http.Cookie{{Name: auth.CookieUnit, Value: unit, Path: "/"}})
}

func buatOrderLabUnit(t *testing.T, srv *httptest.Server, unit, pasien string, tes []string) string {
	t.Helper()
	lk := masuk(t, srv, "loket1")
	dok := masuk(t, srv, "dokter1")
	if unit != "" {
		setUnitCookie(t, lk, unit)
		setUnitCookie(t, dok, unit)
	}
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/"+pasien,
		url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar kunjungan unit=%q gagal: %q", unit, h.Get("Location"))
	}
	vid := m[1]
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	form := url.Values{"lab": tes}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/penunjang", form, nil); code != http.StatusSeeOther && code != http.StatusOK {
		t.Fatalf("simpan order lab unit=%q vid=%s = %d", unit, vid, code)
	}
	return vid
}

// TestLabPuskesmasOtorisasiLengkap memeriksa penolakan tamu (303), seluruh peran non-lab (403, atau 303 ke /labkesda
// untuk GET labkesda1) pada seluruh rute /rme/lab*.
func TestLabPuskesmasOtorisasiLengkap(t *testing.T) {
	srv := testServer(t)
	vidA := buatOrderLabUnit(t, srv, "pkm-mantangai", "P-0008", []string{"GDS"})

	rute := []struct {
		method, path string
		form         url.Values
	}{
		{http.MethodGet, "/rme/lab", nil},
		{http.MethodGet, "/rme/lab/" + vidA, nil},
		{http.MethodPost, "/rme/lab/" + vidA + "/simpan", url.Values{"aksi": {"simpan"}, "n_GDS": {"100"}}},
	}

	anon := tamu(t, srv)
	for _, rt := range rute {
		code, _, h := anon.do(t, anon.tahan, rt.method, rt.path, rt.form, nil)
		if code != http.StatusSeeOther || !strings.HasPrefix(h.Get("Location"), "/login/rme?next=") {
			t.Errorf("tamu %s %s = %d loc=%q, want 303 ke /login/rme", rt.method, rt.path, code, h.Get("Location"))
		}
	}

	nonLab := []string{
		"loket1", "dokter1", "perawat1", "bidan1", "apoteker1", "kapus1", "admin1",
		"dinkes1", "admindinkes1", "dinkes0", "gfk1", "pustu1", "kader1",
	}
	for _, user := range nonLab {
		k := masuk(t, srv, user)
		for _, rt := range rute {
			code, _, _ := k.do(t, k.tahan, rt.method, rt.path, rt.form, nil)
			if code != http.StatusForbidden {
				t.Errorf("%s %s %s = %d, want 403", user, rt.method, rt.path, code)
			}
		}
	}

	lk := masuk(t, srv, "labkesda1")
	for _, rt := range rute {
		code, _, h := lk.do(t, lk.tahan, rt.method, rt.path, rt.form, nil)
		if rt.method == http.MethodGet {
			if code != http.StatusSeeOther || h.Get("Location") != "/labkesda" {
				t.Errorf("labkesda1 %s %s = %d loc=%q, want 303 /labkesda", rt.method, rt.path, code, h.Get("Location"))
			}
		} else if code != http.StatusForbidden {
			t.Errorf("labkesda1 %s %s = %d, want 403", rt.method, rt.path, code)
		}
	}
}

// TestLabPuskesmasAlurValidasiPINdanIsolasiUnit menguji isolasi lintas Puskesmas, penyimpanan draf, validasi PIN,
// penguncian hasil, dan audit tanpa membocorkan nilai hasil sensitif (AHIV).
func TestLabPuskesmasAlurValidasiPINdanIsolasiUnit(t *testing.T) {
	srv := testServer(t)
	vidA := buatOrderLabUnit(t, srv, "pkm-mantangai", "P-0008", []string{"GDS", "AHIV"})
	vidB := buatOrderLabUnit(t, srv, "pkm-palingkau", "P-0008", []string{"GDS"})

	lab := masuk(t, srv, "lab1")
	setUnitCookie(t, lab, "pkm-mantangai")

	code, wl, _ := lab.get(t, "/rme/lab", nil)
	if code != http.StatusOK || !strings.Contains(wl, vidA) {
		t.Fatalf("worklist Mantangai = %d, harus memuat %s", code, vidA)
	}
	if strings.Contains(wl, vidB) {
		t.Errorf("worklist Mantangai tidak boleh memuat kunjungan Palingkau %s", vidB)
	}
	if code, _, _ := lab.getTahan(t, "/rme/lab/"+vidB); code != http.StatusNotFound {
		t.Errorf("GET hasil unit lain = %d, want 404", code)
	}
	if code, _ := lab.post(t, "/rme/lab/"+vidB+"/simpan", url.Values{"aksi": {"simpan"}, "n_GDS": {"100"}}, nil); code != http.StatusNotFound {
		t.Errorf("POST simpan unit lain = %d, want 404", code)
	}

	// Simpan sementara GDS.
	code, _, h := lab.do(t, lab.tahan, http.MethodPost, "/rme/lab/"+vidA+"/simpan",
		url.Values{"aksi": {"simpan"}, "n_GDS": {"105"}}, nil)
	if code != http.StatusSeeOther || h.Get("Location") != "/rme/lab/"+vidA+"?ok=simpan" {
		t.Fatalf("simpan draf = %d %q", code, h.Get("Location"))
	}

	// PIN salah -> 422.
	if code, _ := lab.post(t, "/rme/lab/"+vidA+"/simpan",
		url.Values{"aksi": {"validasi"}, "n_GDS": {"105"}, "n_AHIV": {"Reaktif"}, "pin": {"000000"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("validasi PIN salah = %d, want 422", code)
	}

	// PIN benar tetapi AHIV belum diisi -> 422 (belum lengkap).
	if code, body := lab.post(t, "/rme/lab/"+vidA+"/simpan",
		url.Values{"aksi": {"validasi"}, "n_GDS": {"105"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Isi semua hasil pemeriksaan") {
		t.Errorf("validasi belum lengkap = %d", code)
	}

	// Validasi lengkap -> 303 & terkunci.
	code, _, h = lab.do(t, lab.tahan, http.MethodPost, "/rme/lab/"+vidA+"/simpan",
		url.Values{"aksi": {"validasi"}, "n_GDS": {"105"}, "n_AHIV": {"Reaktif"}, "pin": {auth.DemoPIN}}, nil)
	if code != http.StatusSeeOther || h.Get("Location") != "/rme/lab/"+vidA {
		t.Fatalf("validasi sah = %d %q", code, h.Get("Location"))
	}
	code, page, _ := lab.get(t, "/rme/lab/"+vidA, nil)
	if code != http.StatusOK || !strings.Contains(page, "Divalidasi oleh") {
		t.Fatalf("halaman hasil tervalidasi = %d", code)
	}

	// Ubah setelah tervalidasi -> 422 terkunci.
	if code, body := lab.post(t, "/rme/lab/"+vidA+"/simpan",
		url.Values{"aksi": {"simpan"}, "n_GDS": {"90"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "terkunci") {
		t.Errorf("ubah setelah tervalidasi = %d, want 422 terkunci", code)
	}

	// Audit tidak membocorkan nilai/kode sensitif.
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	for _, want := range []string{"UPDATE hasil lab", "SIGN hasil lab"} {
		if !strings.Contains(jejak, want) {
			t.Errorf("jejak admin tanpa %q", want)
		}
	}
	for _, larang := range []string{"Reaktif", "AHIV"} {
		if strings.Contains(jejak, larang) {
			t.Errorf("jejak admin membocorkan %q", larang)
		}
	}
}

// TestLabPuskesmasKonkurensiHTTP memeriksa validasi paralel pada kunjungan yang sama serta pembacaan paralel /rme/lab.
func TestLabPuskesmasKonkurensiHTTP(t *testing.T) {
	srv := testServer(t)
	vid := buatOrderLabUnit(t, srv, "pkm-mantangai", "P-0008", []string{"GDS"})
	lab := masuk(t, srv, "lab1")
	setUnitCookie(t, lab, "pkm-mantangai")

	const n = 8
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			form := url.Values{"aksi": {"validasi"}, "n_GDS": {"102"}, "pin": {auth.DemoPIN}}
			req, err := http.NewRequest(http.MethodPost, srv.URL+"/rme/lab/"+vid+"/simpan", strings.NewReader(form.Encode()))
			if err != nil {
				t.Errorf("req %d: %v", idx, err)
				return
			}
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			resp, err := lab.tahan.Do(req)
			if err != nil {
				t.Errorf("do %d: %v", idx, err)
				return
			}
			_, _ = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			codes[idx] = resp.StatusCode
		}(i)
	}
	wg.Wait()

	ok, tolak := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusSeeOther:
			ok++
		case http.StatusUnprocessableEntity:
			tolak++
		default:
			t.Errorf("status validasi paralel tak terduga: %d", c)
		}
	}
	if ok != 1 || tolak != n-1 {
		t.Fatalf("hasil validasi paralel = 303:%d 422:%d, want 1 dan %d", ok, tolak, n-1)
	}

	var wgRead sync.WaitGroup
	for _, path := range []string{"/rme/lab", "/rme/lab/" + vid} {
		wgRead.Add(1)
		go func(p string) {
			defer wgRead.Done()
			req, err := http.NewRequest(http.MethodGet, srv.URL+p, nil)
			if err != nil {
				t.Errorf("req %s: %v", p, err)
				return
			}
			resp, err := lab.ikuti.Do(req)
			if err != nil {
				t.Errorf("do %s: %v", p, err)
				return
			}
			_, _ = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Errorf("GET %s paralel = %d", p, resp.StatusCode)
			}
		}(path)
	}
	wgRead.Wait()
}
