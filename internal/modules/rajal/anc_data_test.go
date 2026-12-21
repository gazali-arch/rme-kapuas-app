package rajal_test

import (
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func TestHPLdanTargetKenaikanBB(t *testing.T) {
	c := katalog(t)
	if len(c.KenaikanBB) != 4 {
		t.Fatalf("rentang kenaikan BB = %d, want 4", len(c.KenaikanBB))
	}
	hari := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	x := c.InfoANCDari(map[string]string{"anc_hpht": "2026-03-01"}, hari)
	if x.HPL != "06/12/2026" {
		t.Errorf("HPL dari HPHT 1 Maret 2026 = %q, want 06/12/2026 (280 hari)", x.HPL)
	}
	if x.UsiaHPHTMgg != "42" {
		t.Errorf("usia menurut HPHT = %q, want 42", x.UsiaHPHTMgg)
	}
	cases := []struct{ bb, tb, kategori, target string }{
		{"45", "160", "Kurus", "12,5 - 18"},    // IMT 17,6
		{"55", "160", "Normal", "11,5 - 16"},   // IMT 21,5
		{"70", "160", "Gemuk", "7 - 11,5"},     // IMT 27,3
		{"90", "160", "Obesitas", "5 - 9"},     // IMT 35,2
		{"47,4", "160", "Normal", "11,5 - 16"}, // IMT 18,5 batas bawah normal
	}
	for _, tc := range cases {
		x := c.InfoANCDari(map[string]string{"anc_bb_pra": tc.bb, "tb": tc.tb}, hari)
		if x.Kategori != tc.kategori || x.TargetKg != tc.target {
			t.Errorf("BB %s TB %s: %q %q, want %q %q", tc.bb, tc.tb, x.Kategori, x.TargetKg, tc.kategori, tc.target)
		}
	}
	if x := c.InfoANCDari(map[string]string{"anc_hpht": "bukan tanggal"}, hari); x.HPL != "" {
		t.Errorf("HPHT tidak sah menghasilkan HPL %q", x.HPL)
	}
}

func TestValidasiSehatANCTambahan(t *testing.T) {
	c := katalog(t)
	hari := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	f := map[string]string{"anc_uk": "20", "anc_kunjungan": "K2", "anc_gravida": "2", "anc_partus": "1", "anc_abortus": "0", "anc_hpht": "2026-08-01", "anc_janin": "1"}
	if errs := c.ValidasiSehat(f, []string{"anc"}, hari); len(errs) != 0 {
		t.Errorf("isian wajar ditolak: %v", errs)
	}
	f["anc_partus"], f["anc_abortus"] = "1", "1"
	f["anc_hpht"] = "2027-01-01"
	f["anc_janin"] = "9"
	errs := c.ValidasiSehat(f, []string{"anc"}, hari)
	for _, k := range []string{"anc_partus", "anc_hpht", "anc_janin"} {
		if errs[k] == "" {
			t.Errorf("galat %s tidak muncul", k)
		}
	}
	if n := len(rajal.KodeANCTambahan()); n != 27+9 {
		t.Errorf("isian ANC tambahan = %d, want 36 (termasuk kepala terhadap PAP dan letak janin)", n)
	}
}

func TestKomplikasiKehamilanANC(t *testing.T) {
	c := katalog(t)
	if len(c.ANCKomplikasi) != 59 {
		t.Fatalf("komplikasi kehamilan = %d, want 59 (lampiran ANC Tabel 2)", len(c.ANCKomplikasi))
	}
	var tri1, tri23 int
	for _, x := range c.ANCKomplikasi {
		if x.Trimester == "1" {
			tri1++
		} else {
			tri23++
		}
	}
	if tri1 != 16 || tri23 != 43 {
		t.Errorf("trimester 1 = %d, trimester 2-3 = %d, want 16 dan 43", tri1, tri23)
	}
	for kode, deskripsi := range map[string]string{"O14.1": "Preeklampsia Berat (PEB)", "O20.0": "Abortus iminens", "O36.4": "IUFD", "O48": "Postterm > 42 mgg"} {
		x, ok := c.KomplikasiKehamilan(kode)
		if !ok || x.Deskripsi != deskripsi {
			t.Errorf("%s = %+v (ok=%v), want %q", kode, x, ok, deskripsi)
		}
	}
	if x, _ := c.KomplikasiKehamilan("O20.0"); x.Trimester != "1" {
		t.Errorf("O20.0 trimester = %q, want 1", x.Trimester)
	}
	if _, ok := c.KomplikasiKehamilan("J06.9"); ok {
		t.Error("J06.9 bukan komplikasi kehamilan")
	}
}
