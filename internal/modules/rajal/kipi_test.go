package rajal_test

import (
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestValidasiKIPI(t *testing.T) {
	c := katalog(t)
	hari := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	cek := []struct {
		nama  string
		f     map[string]string
		galat string
	}{
		{"kosong", map[string]string{}, ""},
		{"tidak ada", map[string]string{rajal.FKIPI: rajal.KIPITidak}, ""},
		{"terpantau dengan waktu", map[string]string{rajal.FKIPI: rajal.KIPINakes, rajal.FKIPIWaktu: "2026-03-10T09:30"}, ""},
		{"waktu akhir hari", map[string]string{rajal.FKIPI: rajal.KIPIDilapor, rajal.FKIPIWaktu: "2026-03-10T23:59"}, ""},
		{"waktu besok", map[string]string{rajal.FKIPI: rajal.KIPIDilapor, rajal.FKIPIWaktu: "2026-03-11T00:00"}, rajal.FKIPIWaktu},
		{"waktu salah", map[string]string{rajal.FKIPI: rajal.KIPINakes, rajal.FKIPIWaktu: "kemarin"}, rajal.FKIPIWaktu},
		{"waktu tanpa KIPI", map[string]string{rajal.FKIPI: rajal.KIPITidak, rajal.FKIPIWaktu: "2026-03-10T09:30"}, rajal.FKIPIWaktu},
		{"status asing", map[string]string{rajal.FKIPI: "Ringan"}, rajal.FKIPI},
		{"keterangan 301", map[string]string{rajal.FKIPIKet: strings.Repeat("a", 301)}, rajal.FKIPIKet},
	}
	for _, x := range cek {
		g := c.ValidasiKIPI(x.f, hari)
		switch {
		case x.galat == "" && len(g) != 0:
			t.Errorf("%s: galat tak terduga %v", x.nama, g)
		case x.galat != "" && g[x.galat] == "":
			t.Errorf("%s: galat %s tidak muncul (%v)", x.nama, x.galat, g)
		}
	}
	if g := c.ValidasiSehat(map[string]string{rajal.FKIPI: "Ringan"}, []string{"imunisasi"}, hari); g[rajal.FKIPI] == "" {
		t.Error("ValidasiSehat tidak memuat galat KIPI")
	}
	if !rajal.KIPIDilaporkanPasien(rajal.KIPIDilapor) || rajal.KIPIDilaporkanPasien(rajal.KIPINakes) {
		t.Error("reported harus true hanya untuk KIPI dilaporkan pasien")
	}
}

func TestPeringatanKIPI(t *testing.T) {
	c := katalog(t)
	kode := func(f map[string]string, gejala []string) string {
		var s []string
		e := rajal.Encounter{Fields: f, Multi: map[string][]string{"layanan": {"imunisasi"}, rajal.FKIPIGejala: gejala}}
		for _, w := range c.PeringatanKIPI(e) {
			s = append(s, w.Kode)
		}
		return strings.Join(s, ",")
	}
	if got := kode(map[string]string{rajal.FKIPI: rajal.KIPITidak}, nil); got != "" {
		t.Errorf("tanpa KIPI = %q", got)
	}
	if got := kode(map[string]string{}, []string{"39579001"}); got != "kipi-status" {
		t.Errorf("gejala tanpa status = %q", got)
	}
	if got := kode(map[string]string{rajal.FKIPI: rajal.KIPINakes}, nil); got != "kipi-lengkap,kipi-lapor" {
		t.Errorf("KIPI tanpa gejala = %q", got)
	}
	if got := kode(map[string]string{rajal.FKIPI: rajal.KIPINakes, rajal.FKIPIWaktu: "2026-03-10T09:30"}, []string{"39579001"}); got != "kipi-lapor" {
		t.Errorf("KIPI lengkap = %q", got)
	}
	if got := kode(map[string]string{rajal.FKIPI: rajal.KIPINakes, rajal.FKIPIWaktu: "2026-03-10T09:30"}, []string{"000"}); !strings.HasPrefix(got, "kipi-gejala-asing") {
		t.Errorf("gejala asing = %q", got)
	}
	if w := c.PeringatanKIPI(rajal.Encounter{Fields: map[string]string{rajal.FKIPI: rajal.KIPINakes}, Multi: map[string][]string{"layanan": {"anc"}}}); len(w) != 0 {
		t.Errorf("layanan lain mendapat peringatan KIPI: %v", w)
	}
}

func TestSimpanKIPI(t *testing.T) {
	lk, s := stores(t)
	const vid = "V-0002"
	if err := lk.UbahStatus(vid, "DIPERIKSA", audit.Sebagai("bidan")); err != nil {
		t.Fatal(err)
	}
	in := map[string]string{rajal.FKIPI: rajal.KIPINakes, rajal.FKIPIWaktu: "2026-03-10T09:30", rajal.FKIPIKet: "Demam ringan"}
	multi := map[string][]string{"layanan": {"imunisasi"}, rajal.FKIPIGejala: {"25064002", "13791008"}}
	if err := s.Simpan(vid, "sehat", in, multi, audit.Sebagai("bidan")); err != nil {
		t.Fatal(err)
	}
	e := s.Get(vid)
	if e.Fields[rajal.FKIPI] != rajal.KIPINakes || e.Fields[rajal.FKIPIKet] != "Demam ringan" || len(e.Multi[rajal.FKIPIGejala]) != 2 {
		t.Errorf("KIPI tidak tersimpan: %v %v", e.Fields, e.Multi)
	}
}
