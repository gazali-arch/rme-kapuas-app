package main

import (
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/dokumen"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/labkesda"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// TestLabkesdaPDFDanVerifikasiQR menguji tombol & rute PDF ber-QR Labkesda, RBAC, audit gagal-tertutup (bila Typst terpasang),
// serta verifikasi QR publik 2 lapis yang menahan hasil sensitif sesuai Pasal 33 UU PDP.
func TestLabkesdaPDFDanVerifikasiQR(t *testing.T) {
	var sakelar *pencatatSakelar
	bungkusAudit = func(p audit.Pencatat) audit.Pencatat { sakelar = &pencatatSakelar{Pencatat: p}; return sakelar }
	t.Cleanup(func() { bungkusAudit = nil })
	srv := testServer(t)

	// 1. Rujukan Puskesmas (GDS + AHIV) -> SELESAI.
	lkt := masuk(t, srv, "loket1")
	_, _, hl := lkt.do(t, lkt.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{
		"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"},
	}, nil)
	mv := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(hl.Get("Location"))
	if mv == nil {
		t.Fatalf("daftar P-0008 gagal: %q", hl.Get("Location"))
	}
	vid := mv[1]
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/penunjang", url.Values{"lab": {"GDS", "AHIV"}}, nil); code != http.StatusSeeOther && code != http.StatusOK {
		t.Fatalf("order GDS+AHIV = %d", code)
	}
	lab := masuk(t, srv, "lab1")
	_, _, hRjk := lab.do(t, lab.tahan, http.MethodPost, "/rme/lab/"+vid+"/rujuk", url.Values{"tes": {"GDS", "AHIV"}}, nil)
	kodeRjk := rujukKode(t, hRjk)

	lk := tamu(t, srv)
	if code, j := masukPortal(t, lk, "labkesda", "labkesda1", "demo"); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk labkesda1 = %d %+v", code, j)
	}
	cekAll := url.Values{"pin": {auth.DemoPIN}}
	for _, it := range labkesda.CeklisValidasi {
		cekAll.Set("cek_"+it.Kode, "1")
	}
	baseRjk := "/labkesda/spesimen/" + kodeRjk
	if code, _ := lk.post(t, baseRjk+"/terima", url.Values{"kondisi": {"Baik"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("terima rujukan = %d", code)
	}
	if code, _ := lk.post(t, baseRjk+"/hasil", url.Values{"n_GDS": {"118.5"}, "n_AHIV": {"Reaktif"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("hasil rujukan = %d", code)
	}
	if code, _ := lk.post(t, baseRjk+"/validasi", cekAll, nil); code != http.StatusSeeOther {
		t.Fatalf("validasi rujukan = %d", code)
	}

	// 2. Pasien mandiri (LK-01 + LK-21) -> SELESAI.
	_, hm, _ := lk.get(t, "/labkesda/mandiri?q=9999000000000008", nil)
	mp := regexp.MustCompile(`name="pasien"\s+value="([^"]+)"`).FindStringSubmatch(hm)
	if mp == nil {
		t.Fatal("pasien P-0008 tidak ditemukan")
	}
	_, _, hMd := lk.do(t, lk.tahan, http.MethodPost, "/labkesda/mandiri/daftar", url.Values{"pasien": {mp[1]}, "tes": {"LK-01", "LK-21"}}, nil)
	kodeM := regexp.MustCompile(`LAB-\d{4}-\d{4}`).FindString(hMd.Get("Location"))
	if kodeM == "" {
		t.Fatalf("daftar mandiri gagal: %q", hMd.Get("Location"))
	}
	baseM := "/labkesda/spesimen/" + kodeM
	if code, _ := lk.post(t, baseM+"/bayar", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("bayar mandiri = %d", code)
	}
	if code, _ := lk.post(t, baseM+"/terima", url.Values{"kondisi": {"Baik"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("terima mandiri = %d", code)
	}
	if code, _ := lk.post(t, baseM+"/hasil", url.Values{"n_LK-01": {"95 mg/dL"}, "n_LK-21": {"Reaktif"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("hasil mandiri = %d", code)
	}
	if code, _ := lk.post(t, baseM+"/validasi", cekAll, nil); code != http.StatusSeeOther {
		t.Fatalf("validasi mandiri = %d", code)
	}

	// Tombol Unduh PDF ber-QR tampil di halaman detail.
	if _, det, _ := lk.get(t, baseRjk, nil); !strings.Contains(det, baseRjk+"/pdf") || !strings.Contains(det, "Unduh PDF ber-QR") {
		t.Error("halaman detail spesimen SELESAI harus menampilkan tombol Unduh PDF ber-QR")
	}

	// Unduh PDF (atau fallback ramah bila Typst tidak terpasang).
	_, adaTypst := exec.LookPath("typst")
	if adaTypst == nil {
		sakelar.gagal.Store(true)
		code, body, hx := lk.get(t, baseRjk+"/pdf", nil)
		if code != http.StatusInternalServerError || strings.TrimSpace(body) != audit.PesanGagalKeras || hx.Get("Content-Type") == "application/pdf" {
			t.Errorf("PDF Labkesda saat audit gagal = %d %q, want 500 tanpa PDF", code, body)
		}
		sakelar.gagal.Store(false)
		code, pdf, hx := lk.do(t, lk.tahan, http.MethodGet, baseRjk+"/pdf", nil, nil)
		if code != http.StatusOK || hx.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(pdf, "%PDF") {
			t.Errorf("PDF Labkesda = %d %q (%d byte), want 200 PDF", code, hx.Get("Content-Type"), len(pdf))
		}
	} else {
		code, _, hx := lk.do(t, lk.tahan, http.MethodGet, baseRjk+"/pdf", nil, nil)
		if code != http.StatusSeeOther || !strings.Contains(hx.Get("Location"), "pdf=tidak") {
			t.Errorf("PDF Labkesda tanpa Typst = %d %q, want 303 ?pdf=tidak", code, hx.Get("Location"))
		}
		codeB, bodyB, _ := lk.get(t, hx.Get("Location"), nil)
		if codeB != http.StatusOK || !strings.Contains(bodyB, "Typst belum terpasang") {
			t.Errorf("banner ?pdf=tidak tidak tampil (code=%d)", codeB)
		} else {
			assertBersihCSP(t, "labkesda detail pdf=tidak", bodyB)
		}
	}

	// RBAC: seluruh peran non-Labkesda ditolak 403 pada rute PDF Labkesda.
	// Pakai ulang sesi lab/dok/lkt yang sudah login agar hemat waktu Argon2id di CI.
	for nama, k := range map[string]*klien{"lab1": lab, "dokter1": dok, "loket1": lkt} {
		if code, _, _ := k.get(t, baseRjk+"/pdf", nil); code != http.StatusForbidden {
			t.Errorf("%s GET %s/pdf = %d, want 403", nama, baseRjk, code)
		}
	}
	for _, user := range []string{"gfk1", "dinkes1", "admin1"} {
		if code, _, _ := masuk(t, srv, user).get(t, baseRjk+"/pdf", nil); code != http.StatusForbidden {
			t.Errorf("%s GET %s/pdf = %d, want 403", user, baseRjk, code)
		}
	}

	// Verifikasi QR publik 2 lapis (Pasal 33 UU PDP): rujukan & mandiri.
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env = "staging"
	pen := dokumen.NewPenanda(dokumen.Kunci(cfg, nil))
	tm := tamu(t, srv)

	for _, tc := range []struct {
		nama, no, wajibAda string
		larang             []string
	}{
		{"rujukan", kodeRjk, "118,5", []string{"Reaktif", "Anti-HIV"}},
		{"mandiri", kodeM, "95 mg/dL", []string{"Reaktif", "HBsAg"}},
	} {
		kodeQR := pen.Kode(dokumen.JenisLabkesda, tc.no)
		pinQR := pen.PIN(dokumen.JenisLabkesda, tc.no)
		code, p1, _ := tm.get(t, "/public/verify-qr/"+kodeQR, nil)
		if code != http.StatusOK || !strings.Contains(p1, "Dokumen sah") || !strings.Contains(p1, tc.no) {
			t.Fatalf("verifikasi QR %s lapis 1 = %d", tc.nama, code)
		}
		if strings.Contains(p1, tc.wajibAda) || strings.Contains(p1, "Reaktif") {
			t.Errorf("verifikasi QR %s lapis 1 tidak boleh memuat hasil", tc.nama)
		}
		_, p2 := tm.post(t, "/public/verify-qr/"+kodeQR, url.Values{"pin": {pinQR}}, nil)
		if !strings.Contains(p2, tc.wajibAda) || !strings.Contains(p2, "sensitif") {
			t.Errorf("verifikasi QR %s lapis 2 tidak memuat %q atau catatan sensitif", tc.nama, tc.wajibAda)
		}
		for _, l := range tc.larang {
			if strings.Contains(p2, l) {
				t.Errorf("verifikasi QR %s lapis 2 membocorkan hasil sensitif %q", tc.nama, l)
			}
		}
	}
}
