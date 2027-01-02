package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// TestSinkronBridgingOtorisasiLengkap memeriksa otorisasi lintas peran, pengalihan tamu, batas aktif-role-only,
// serta header keamanan pada rute /rme/admin/bridging dan /rme/admin/bridging/{id}/ulang.
func TestSinkronBridgingOtorisasiLengkap(t *testing.T) {
	srv := testServer(t)

	// Tamu diarahkan ke /login/rme?next=.
	anon := tamu(t, srv)
	if code, _, h := anon.getTahan(t, "/rme/admin/bridging"); code != http.StatusSeeOther || !strings.HasPrefix(h.Get("Location"), "/login/rme?next=") {
		t.Errorf("tamu GET /rme/admin/bridging = %d loc=%q, want 303 /login/rme?next=", code, h.Get("Location"))
	}
	if code, _, h := anon.do(t, anon.tahan, http.MethodPost, "/rme/admin/bridging/OB-uji/ulang", url.Values{}, nil); code != http.StatusSeeOther || !strings.HasPrefix(h.Get("Location"), "/login/rme?next=") {
		t.Errorf("tamu POST ulang = %d loc=%q, want 303 /login/rme?next=", code, h.Get("Location"))
	}

	// Seluruh 12 peran non-admin ditolak 403.
	nonAdmin := []string{
		"loket1", "dokter1", "perawat1", "bidan1", "apoteker1", "lab1",
		"dinkes1", "admindinkes1", "dinkes0", "gfk1", "pustu1", "kader1",
	}
	for _, user := range nonAdmin {
		k := masuk(t, srv, user)
		if code, _, _ := k.getTahan(t, "/rme/admin/bridging"); code != http.StatusForbidden {
			t.Errorf("%s GET /rme/admin/bridging = %d, want 403", user, code)
		}
		if code, _ := k.post(t, "/rme/admin/bridging/OB-uji/ulang", url.Values{}, nil); code != http.StatusForbidden {
			t.Errorf("%s POST ulang = %d, want 403", user, code)
		}
	}

	// labkesda1: GET dialihkan ke /labkesda, POST ditolak 403.
	lk := masuk(t, srv, "labkesda1")
	if code, _, h := lk.getTahan(t, "/rme/admin/bridging"); code != http.StatusSeeOther || h.Get("Location") != "/labkesda" {
		t.Errorf("labkesda1 GET /rme/admin/bridging = %d loc=%q, want 303 /labkesda", code, h.Get("Location"))
	}
	if code, _ := lk.post(t, "/rme/admin/bridging/OB-uji/ulang", url.Values{}, nil); code != http.StatusForbidden {
		t.Errorf("labkesda1 POST ulang = %d, want 403", code)
	}

	// kapus1: boleh membuka halaman bridging saat peran aktif kapus, tetapi 403 setelah pindah ke dokter.
	kapus := masuk(t, srv, "kapus1")
	if code, _, _ := kapus.getTahan(t, "/rme/admin/bridging"); code != http.StatusOK {
		t.Errorf("kapus1 GET /rme/admin/bridging = %d, want 200", code)
	}
	if code, _, _ := kapus.do(t, kapus.tahan, http.MethodPost, "/rme/peran", url.Values{"peran": {"dokter"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("kapus1 switch peran dokter = %d", code)
	}
	if code, _, _ := kapus.getTahan(t, "/rme/admin/bridging"); code != http.StatusForbidden {
		t.Errorf("kapus1 (aktif=dokter) GET /rme/admin/bridging = %d, want 403", code)
	}
	if code, _ := kapus.post(t, "/rme/admin/bridging/OB-uji/ulang", url.Values{}, nil); code != http.StatusForbidden {
		t.Errorf("kapus1 (aktif=dokter) POST ulang = %d, want 403", code)
	}

	// admin1: 200 dengan seluruh header keamanan wajib.
	adm := masuk(t, srv, "admin1")
	code, _, h := adm.getTahan(t, "/rme/admin/bridging")
	if code != http.StatusOK {
		t.Fatalf("admin1 GET /rme/admin/bridging = %d, want 200", code)
	}
	if got := h.Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Errorf("Cache-Control = %q, harus memuat no-store", got)
	}
	if got := h.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := h.Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q, want DENY", got)
	}
	if h.Get("Content-Security-Policy") == "" {
		t.Error("Content-Security-Policy tidak boleh kosong")
	}
}

// TestSinkronBridgingCSRFLintasOrigin memastikan POST kirim ulang dari origin asing ditolak 403.
func TestSinkronBridgingCSRFLintasOrigin(t *testing.T) {
	srv := testServer(t)
	adm := masuk(t, srv, "admin1")
	for nama, hdr := range map[string]map[string]string{
		"Origin asing": {"Origin": "https://jahat.contoh"},
		"cross-site":   {"Sec-Fetch-Site": "cross-site"},
	} {
		code, body := adm.post(t, "/rme/admin/bridging/OB-uji/ulang", url.Values{}, hdr)
		if code != http.StatusForbidden || !strings.Contains(body, "Permintaan ditolak") {
			t.Errorf("%s: kode=%d, want 403 Permintaan ditolak", nama, code)
		}
	}
}

// TestSinkronBridgingValidasiIDDanAuditHTTP menguji respons HTTP untuk ID tidak dikenal, payload XSS pada ID,
// serta memastikan percobaan gagal tidak menulis jejak kirim ulang.
func TestSinkronBridgingValidasiIDDanAuditHTTP(t *testing.T) {
	srv := testServer(t)
	adm := masuk(t, srv, "admin1")

	code, body, h := adm.do(t, adm.tahan, http.MethodPost, "/rme/admin/bridging/OB-tidak-ada/ulang", url.Values{}, nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "Pekerjaan antrean tidak ditemukan.") {
		t.Errorf("ulang OB-tidak-ada = %d", code)
	}
	if got := h.Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Errorf("Cache-Control respons 422 = %q, harus memuat no-store", got)
	}

	code, body, _ = adm.do(t, adm.tahan, http.MethodPost, "/rme/admin/bridging/%3Cscript%3Ealert(1)%3C%2Fscript%3E/ulang", url.Values{}, nil)
	if code != http.StatusUnprocessableEntity {
		t.Errorf("ulang XSS ID = %d, want 422", code)
	}
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Error("respons XSS ID memuat skrip mentah")
	}

	_, jejak, _ := adm.get(t, "/rme/admin/jejak", nil)
	if strings.Contains(jejak, "UPDATE antrean SATUSEHAT kirim ulang") {
		t.Error("jejak tidak boleh mencatat kirim ulang untuk percobaan gagal")
	}
}
