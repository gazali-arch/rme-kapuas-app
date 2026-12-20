package rajal_test

import (
	"testing"
	"time"
)

func TestValidasiSehat(t *testing.T) {
	c := katalog(t)
	if len(c.Vaksin) < 10 {
		t.Fatalf("vaksin program = %d", len(c.Vaksin))
	}
	hari := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	imun := []string{"imunisasi"}
	err := c.ValidasiSehat(map[string]string{}, imun, hari)
	for _, k := range []string{"imun_vaksin", "imun_batch", "imun_ed"} {
		if err[k] == "" {
			t.Errorf("imunisasi tanpa %s harus ditolak", k)
		}
	}
	f := map[string]string{"imun_vaksin": "MR", "imun_batch": "MR-2026-118", "imun_ed": "2027-01-03"}
	if c.ValidasiSehat(f, imun, hari)["imun_ed"] == "" {
		t.Error("vaksin kedaluwarsa kemarin harus ditolak")
	}
	f["imun_ed"] = "2027-01-04"
	if e := c.ValidasiSehat(f, imun, hari); len(e) != 0 {
		t.Errorf("vaksin berlaku sampai hari ini harus diterima: %v", e)
	}
	if c.ValidasiSehat(map[string]string{"kb_metode": "Akupuntur"}, []string{"kb"}, hari)["kb_metode"] == "" {
		t.Error("metode KB di luar daftar harus ditolak")
	}
	if len(c.ValidasiSehat(map[string]string{}, nil, hari)) != 0 {
		t.Error("tanpa layanan dan tanpa isian tidak ada galat")
	}
}

func TestPadananSatusehatImunisasi(t *testing.T) {
	c := katalog(t)
	if len(c.ImunisasiJenis) != 24 {
		t.Fatalf("jenis imunisasi lampiran = %d, want 24", len(c.ImunisasiJenis))
	}
	cek := map[string]struct{ group, cvx string }{"HB0": {"VG45", ""}, "BCG": {"VG19", ""}, "DPT-HB-HIB": {"VG45", "198"},
		"OPV": {"VG89", "178"}, "IPV": {"VG89", "10"}, "MR": {"VG03", "04"}, "PCV": {"VG152", ""}, "ROTA": {"VG122", ""},
		"JE": {"VG129", ""}, "DT": {"VG107", ""}, "TD": {"VG139", ""}, "HPV": {"VG137", ""}}
	for kode, want := range cek {
		x, ok := c.KodeImunisasiSatusehat(kode)
		if !ok || x.GroupKode[0] != want.group || x.CVXKode != want.cvx {
			t.Errorf("vaksin %s = %+v (ok=%v), want grup %s, CVX %q", kode, x, ok, want.group, want.cvx)
		}
	}
	if x, _ := c.KodeImunisasiSatusehat("DPT-HB-HIB"); len(x.GroupKode) != 3 || x.GroupKode[1] != "VG17" || x.GroupKode[2] != "VG107" {
		t.Errorf("DPT-HB-Hib harus punya tiga kelompok CVX: %+v", x.GroupKode)
	}
	if _, ok := c.KodeImunisasiSatusehat("DPT-HB-HIB-IPV"); ok {
		t.Error("heksavalen tidak ada di lampiran; tidak boleh dipetakan")
	}
	if len(c.KIPIGejala) != 58 {
		t.Errorf("gejala KIPI = %d, want 58", len(c.KIPIGejala))
	}
	for kode, ket := range map[string]string{"39579001": "Anafilaksis", "91175000": "Kejang", "74964007": "Lainnya"} {
		if g, ok := c.GejalaKIPIDariKode(kode); !ok || g.Keterangan != ket {
			t.Errorf("KIPI %s = %+v (ok=%v), want %q", kode, g, ok, ket)
		}
	}
	if _, ok := c.GejalaKIPIDariKode("000"); ok {
		t.Error("kode tak dikenal tidak boleh ada hasil")
	}
}
