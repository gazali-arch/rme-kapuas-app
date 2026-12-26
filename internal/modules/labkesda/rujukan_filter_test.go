package labkesda

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestRujukanPuskesmasFilterAlasanDanValidasiKode(t *testing.T) {
	ctx := context.Background()
	b := siapkan(t)
	oleh := audit.Pelaku{UserID: "u-lab", Peran: PeranLab, FacilityID: UnitLabkesda}
	const alasan = "volume sampel tidak cukup untuk pemeriksaan"
	if _, err := b.s.Tolak(ctx, b.kode, alasan, "Analis Labkesda", oleh); err != nil {
		t.Fatal(err)
	}
	// Tambahkan 1 spesimen mandiri untuk memastikan tidak muncul/dipantulkan di /rme/lab/rujukan.
	pas, _ := b.lk.PasienByID("P-0001")
	spM, err := b.s.Mandiri(ctx, pas, "", []string{"LK-01"}, "Loket", oleh)
	if err != nil {
		t.Fatal(err)
	}

	req := func(target string) (int, string) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, target, nil)
		w := httptest.NewRecorder()
		b.mux.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}

	// Tanpa sesi, auth.UnitID mengembalikan "" dan loket.Store.UnitByID("") jatuh kembali ke pkm-mantangai.
	// Filter status=DITOLAK menampilkan kode & alasan penolakan.
	if code, body := req("/rme/lab/rujukan?status=DITOLAK"); code != http.StatusOK || !strings.Contains(body, b.kode) || !strings.Contains(body, alasan) || !strings.Contains(body, "Reset filter") {
		t.Errorf("GET /rme/lab/rujukan?status=DITOLAK tidak sesuai (code=%d)", code)
	}
	// Filter status=SELESAI menampilkan empty state.
	if code, body := req("/rme/lab/rujukan?status=SELESAI"); code != http.StatusOK || strings.Contains(body, b.kode) || !strings.Contains(body, "Belum ada spesimen rujukan pada status ini.") {
		t.Errorf("GET /rme/lab/rujukan?status=SELESAI tidak sesuai (code=%d)", code)
	}
	// Status tidak dikenal jatuh kembali ke semua rujukan unit ini.
	if code, body := req("/rme/lab/rujukan?status=NGAWUR"); code != http.StatusOK || !strings.Contains(body, b.kode) {
		t.Errorf("GET /rme/lab/rujukan?status=NGAWUR tidak fallback ke semua (code=%d)", code)
	}
	// ?ok=1&kode=VALID memunculkan kode milik unit sendiri; kode palsu & mandiri tidak dipantulkan.
	if code, body := req("/rme/lab/rujukan?ok=1&kode=" + url.QueryEscape(b.kode)); code != http.StatusOK || !strings.Contains(body, `Kode: <strong class="mono">`+b.kode+`</strong>`) {
		t.Errorf("kode valid unit sendiri harus tampil (code=%d)", code)
	}
	if code, body := req("/rme/lab/rujukan?ok=1&kode=TEKS-ACAK-XSS"); code != http.StatusOK || strings.Contains(body, "TEKS-ACAK-XSS") {
		t.Errorf("kode palsu tidak boleh terpantul (code=%d)", code)
	}
	if code, body := req("/rme/lab/rujukan?ok=1&kode=" + url.QueryEscape(spM.Kode)); code != http.StatusOK || strings.Contains(body, spM.Kode) {
		t.Errorf("kode pasien mandiri tidak boleh dipantulkan di rujukan Puskesmas (code=%d)", code)
	}

	// Jalur gagal 422 pada POST /rme/lab/{vid}/rujuk tetap mengisi hitungan tab (bukan Semua (0)).
	reqPost := httptest.NewRequest(http.MethodPost, "/rme/lab/V-TIDAK-ADA/rujuk", strings.NewReader("tes=GDS"))
	reqPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	wPost := httptest.NewRecorder()
	b.mux.ServeHTTP(wPost, reqPost)
	if wPost.Code != http.StatusUnprocessableEntity || !strings.Contains(wPost.Body.String(), "Semua (1)") || !strings.Contains(wPost.Body.String(), "Ditolak (1)") {
		t.Errorf("POST rujuk gagal 422 harus tetap menampilkan hitungan tab Semua (1) & Ditolak (1) (code=%d)", wPost.Code)
	}

	// Batas 80 rune (termasuk karakter multi-byte) pada /labkesda/mandiri.
	panjang := strings.Repeat("é", 120)
	code, body := req("/labkesda/mandiri?q=" + url.QueryEscape(panjang))
	if code != http.StatusOK {
		t.Fatalf("GET /labkesda/mandiri q panjang = %d, want 200", code)
	}
	if strings.Contains(body, `value="`+panjang+`"`) {
		t.Error("input q > 80 rune tidak boleh dipantulkan penuh")
	}
	if !strings.Contains(body, `value="`+strings.Repeat("é", 80)+`"`) || !strings.Contains(body, `maxlength="80"`) {
		t.Error("input q harus dipotong tepat 80 rune dan memiliki maxlength=80")
	}
}
