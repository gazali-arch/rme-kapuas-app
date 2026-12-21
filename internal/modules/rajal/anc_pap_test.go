package rajal_test

import (
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func TestANCPapDanLetakJanin(t *testing.T) {
	c := katalog(t)
	if got := strings.Join(c.OpsiANCKode("anc_pap"), "|"); got != "Masuk panggul|Belum masuk panggul" {
		t.Errorf("pilihan PAP = %q", got)
	}
	if got := strings.Join(c.OpsiANCKode("anc_letak_janin"), "|"); got != "Intrauteri|Ekstrauteri" {
		t.Errorf("pilihan letak janin = %q", got)
	}
	cek := map[[2]string]string{{"anc_pap", "Masuk panggul"}: "249112006", {"anc_pap", "Belum masuk panggul"}: "62098001",
		{"anc_letak_janin", "Intrauteri"}: "398236008", {"anc_letak_janin", "Ekstrauteri"}: "298109001"}
	for k, want := range cek {
		if x, ok := c.KodeANCDariPilihan(k[0], k[1]); !ok || x.Kode11 != want {
			t.Errorf("%s %q = %+v (ok=%v), want %s", k[0], k[1], x, ok, want)
		}
	}
	kode := "," + strings.Join(rajal.KodeANCTambahan(), ",") + ","
	if !strings.Contains(kode, ",anc_pap,") || !strings.Contains(kode, ",anc_letak_janin,") {
		t.Error("daftar putih ANC tidak memuat isian baru")
	}

	hari := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	dasar := map[string]string{"anc_uk": "30", "anc_kunjungan": "K4"}
	galat := func(tambah map[string]string) map[string]string {
		f := map[string]string{}
		for k, v := range dasar {
			f[k] = v
		}
		for k, v := range tambah {
			f[k] = v
		}
		return c.ValidasiSehat(f, []string{"anc"}, hari)
	}
	if g := galat(map[string]string{"anc_pap": "Masuk panggul", "anc_usg": "Ya", "anc_letak_janin": "Intrauteri"}); g["anc_pap"] != "" || g["anc_letak_janin"] != "" {
		t.Errorf("isian valid bergalat: %v", g)
	}
	if g := galat(map[string]string{"anc_pap": "Sudah masuk"}); g["anc_pap"] == "" {
		t.Error("pilihan PAP di luar daftar harus bergalat")
	}
	if g := galat(map[string]string{"anc_usg": "Tidak", "anc_letak_janin": "Intrauteri"}); g["anc_letak_janin"] == "" {
		t.Error("letak janin tanpa USG harus bergalat")
	}

	pk := func(f map[string]string) string {
		var s []string
		for _, w := range c.PeringatanKIA(rajal.Encounter{Fields: f, Multi: map[string][]string{"layanan": {"anc"}}}) {
			s = append(s, w.Kode)
		}
		return strings.Join(s, ",")
	}
	if got := pk(map[string]string{"anc_usg": "Ya", "anc_letak_janin": "Ekstrauteri"}); got != "anc-ekstrauteri" {
		t.Errorf("ekstrauteri = %q", got)
	}
	if got := pk(map[string]string{"anc_usg": "Ya"}); got != "anc-letak-usg" {
		t.Errorf("USG tanpa letak janin = %q", got)
	}
	if got := pk(map[string]string{"anc_usg": "Ya", "anc_letak_janin": "Intrauteri"}); got != "" {
		t.Errorf("intrauteri = %q", got)
	}
}
