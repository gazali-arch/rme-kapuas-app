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
