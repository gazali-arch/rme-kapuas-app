package main

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/labkesda"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// TestLabkesdaRujukanFilterIsolasiDanBatasQ menguji filter status & alasan penolakan di /rme/lab/rujukan,
// validasi ?kode= milik unit sendiri, jejak VIEW rujukan Labkesda tanpa PII/query, serta batas 80 rune q mandiri.
func TestLabkesdaRujukanFilterIsolasiDanBatasQ(t *testing.T) {
	var audPencatat audit.Pencatat
	bungkusAudit = func(p audit.Pencatat) audit.Pencatat {
		audPencatat = p
		return p
	}
	t.Cleanup(func() { bungkusAudit = nil })

	srv := testServer(t)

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
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/penunjang", url.Values{"lab": {"GDS"}}, nil); code != http.StatusSeeOther && code != http.StatusOK {
		t.Fatalf("simpan order GDS = %d", code)
	}

	lab := masuk(t, srv, "lab1")
	codeRjk, _, hRjk := lab.do(t, lab.tahan, http.MethodPost, "/rme/lab/"+vid+"/rujuk", url.Values{"tes": {"GDS"}}, nil)
	if codeRjk != http.StatusSeeOther {
		t.Fatalf("rujuk GDS = %d", codeRjk)
	}
	kodeTolak := rujukKode(t, hRjk)

	lk := tamu(t, srv)
	if code, j := masukPortal(t, lk, "labkesda", "labkesda1", "demo"); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk labkesda1 = %d %+v", code, j)
	}
	const alasan = "ALASANUNIK-RUJUKAN-42"
	if code, _ := lk.post(t, "/labkesda/spesimen/"+kodeTolak+"/tolak", url.Values{"alasan": {alasan}}, nil); code != http.StatusSeeOther {
		t.Fatalf("tolak spesimen = %d", code)
	}

	// Filter status=DITOLAK menampilkan kode dan alasan penolakan; status=SELESAI menampilkan empty state.
	code, bodyTolak, _ := lab.get(t, "/rme/lab/rujukan?status=DITOLAK", nil)
	if code != http.StatusOK || !strings.Contains(bodyTolak, kodeTolak) || !strings.Contains(bodyTolak, alasan) || !strings.Contains(bodyTolak, "Reset filter") {
		t.Errorf("GET /rme/lab/rujukan?status=DITOLAK tidak sesuai (code=%d)", code)
	}
	assertBersihCSP(t, "lab_rujukan DITOLAK", bodyTolak)

	code, bodySelesai, _ := lab.get(t, "/rme/lab/rujukan?status=SELESAI", nil)
	if code != http.StatusOK || strings.Contains(bodySelesai, kodeTolak) || !strings.Contains(bodySelesai, "Belum ada spesimen rujukan pada status ini.") {
		t.Errorf("GET /rme/lab/rujukan?status=SELESAI tidak sesuai (code=%d)", code)
	}

	// ?ok=1&kode=VALID memunculkan kode milik unit sendiri; ?kode=PALSU tidak dipantulkan.
	if _, b, _ := lab.get(t, "/rme/lab/rujukan?ok=1&kode="+url.QueryEscape(kodeTolak), nil); !strings.Contains(b, "Kode: <strong class=\"mono\">"+kodeTolak+"</strong>") {
		t.Error("kode rujukan valid milik unit sendiri harus tampil")
	}
	if _, b, _ := lab.get(t, "/rme/lab/rujukan?ok=1&kode=KODE-PALSU-XYZ", nil); strings.Contains(b, "KODE-PALSU-XYZ") {
		t.Error("kode rujukan palsu tidak boleh dipantulkan")
	}

	// Spesimen pasien mandiri (bukan milik pkm-mantangai) tidak boleh dipantulkan lewat ?kode=.
	_, hm, _ := lk.get(t, "/labkesda/mandiri?q=9999000000000008", nil)
	mp := regexp.MustCompile(`name="pasien"\s+value="([^"]+)"`).FindStringSubmatch(hm)
	if mp == nil {
		t.Fatal("pasien P-0008 tidak ditemukan")
	}
	codeMd, _, hMd := lk.do(t, lk.tahan, http.MethodPost, "/labkesda/mandiri/daftar", url.Values{"pasien": {mp[1]}, "tes": {"LK-01"}}, nil)
	kodeMandiri := regexp.MustCompile(`LAB-\d{4}-\d{4}`).FindString(hMd.Get("Location"))
	if codeMd != http.StatusSeeOther || kodeMandiri == "" {
		t.Fatalf("daftar mandiri = %d %q", codeMd, hMd.Get("Location"))
	}
	if _, b, _ := lab.get(t, "/rme/lab/rujukan?ok=1&kode="+url.QueryEscape(kodeMandiri), nil); strings.Contains(b, kodeMandiri) {
		t.Error("kode spesimen pasien mandiri tidak boleh dipantulkan di rujukan Puskesmas")
	}

	// Batas q 80 rune pada /labkesda/mandiri dan kebersihan CSP.
	qPanjang := strings.Repeat("7", 110)
	if code, b, _ := lk.get(t, "/labkesda/mandiri?q="+qPanjang, nil); code != http.StatusOK || strings.Contains(b, `value="`+qPanjang+`"`) || !strings.Contains(b, `value="`+strings.Repeat("7", 80)+`"`) {
		t.Errorf("batas 80 rune /labkesda/mandiri tidak berlaku (code=%d)", code)
	} else {
		assertBersihCSP(t, "labkesda_mandiri", b)
	}
	if code, b, _ := lab.get(t, "/rme/lab/rujukan?status=NGAWUR", nil); code != http.StatusOK || !strings.Contains(b, kodeTolak) {
		t.Errorf("status tidak dikenal harus fallback ke semua (code=%d)", code)
	}

	// Jejak audit VIEW rujukan Labkesda tercatat tanpa PII, alasan tolak, atau query kode palsu.
	if audPencatat == nil {
		t.Fatal("pencatat audit tidak tertangkap")
	}
	entri, err := audPencatat.Terbaru(context.Background(), "pkm-mantangai", 200)
	if err != nil {
		t.Fatalf("Terbaru: %v", err)
	}
	var adaView bool
	for _, e := range entri {
		if e.Aksi == "VIEW rujukan Labkesda" && e.Target == "pkm-mantangai" {
			adaView = true
		}
		for _, larang := range []string{alasan, "KODE-PALSU-XYZ", qPanjang, labkesda.StatusDitolak} {
			if strings.Contains(e.Aksi+"|"+e.Target, larang) {
				t.Errorf("audit VIEW rujukan membocorkan %q", larang)
			}
		}
	}
	if !adaView {
		t.Error("entri audit VIEW rujukan Labkesda|pkm-mantangai tidak ditemukan")
	}
}
