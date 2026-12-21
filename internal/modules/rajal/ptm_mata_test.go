package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestKatalogMataTelinga(t *testing.T) {
	c := katalog(t)
	if len(c.PTMVisus) != 12 || len(c.PTMMata) != 12 {
		t.Fatalf("pilihan visus = %d, isian mata dan telinga = %d, want 12 dan 12", len(c.PTMVisus), len(c.PTMMata))
	}
	kode := "," + strings.Join(c.KodePTM(), ",") + ","
	for _, want := range []string{"mt_visus_ka", "mt_pinhole_ki", "mt_berbisik_ka", "mt_omsk_ki"} {
		if !strings.Contains(kode, ","+want+",") {
			t.Errorf("daftar putih PTM tidak memuat %s", want)
		}
	}
	for _, x := range c.PTMMata {
		if strings.HasPrefix(x.Kode, "visus_") || strings.HasPrefix(x.Kode, "pinhole_") {
			if len(x.Pilihan) != len(c.PTMVisus) || x.Pilihan[0] != "6/6" {
				t.Errorf("%s: pilihan visus = %v", x.Kode, x.Pilihan)
			}
		}
	}
	if v, ok := c.VisusDari("Lambaian tangan"); !ok || v.KodeLanjutan != "260295004" || v.Pembilang != "" {
		t.Errorf("lambaian tangan = %+v", v)
	}
}

func TestInterpretasiPinhole(t *testing.T) {
	c := katalog(t)
	cek := map[string]string{"6/6": "Kelainan refraksi", "6/12": "Kelainan refraksi", "6/18": "Kelainan organik", "3/60": "Kelainan organik", "Hitung jari": ""}
	for nilai, want := range cek {
		got := c.InterpretasiPinhole(map[string]string{rajal.IsianMata("pinhole_ka"): nilai})
		switch {
		case want == "" && len(got) != 0:
			t.Errorf("pinhole %s tidak ada di lampiran, tidak boleh ditafsirkan: %+v", nilai, got)
		case want != "" && (len(got) != 1 || got[0].Interpretasi != want || got[0].Mata != "Mata kanan"):
			t.Errorf("pinhole %s = %+v, want %s", nilai, got, want)
		}
	}
	got := c.InterpretasiPinhole(map[string]string{rajal.IsianMata("pinhole_ka"): "6/9", rajal.IsianMata("pinhole_ki"): "6/24"})
	if len(got) != 2 || got[0].Kode != "39021009" || got[1].Kode != "OI000044" {
		t.Errorf("dua mata = %+v", got)
	}
	if g := c.ValidasiMataTelinga(map[string]string{rajal.IsianMata("visus_ka"): "6/7", rajal.IsianMata("berbisik_ki"): "Normal"}); g[rajal.IsianMata("visus_ka")] == "" || len(g) != 1 {
		t.Errorf("validasi = %v", g)
	}
}

func TestSimpanMataTelinga(t *testing.T) {
	lk, s := stores(t)
	const vid = "V-0002"
	if err := lk.UbahStatus(vid, "DIPERIKSA", audit.Sebagai("perawat")); err != nil {
		t.Fatal(err)
	}
	in := map[string]string{rajal.IsianMata("visus_ka"): "6/12", rajal.IsianMata("pinhole_ka"): "6/6", rajal.IsianMata("serumen_ki"): "Ya"}
	if err := s.Simpan(vid, "ptm", in, nil, audit.Sebagai("perawat")); err != nil {
		t.Fatal(err)
	}
	f := s.Get(vid).Fields
	for k, v := range in {
		if f[k] != v {
			t.Errorf("%s = %q, want %q", k, f[k], v)
		}
	}
}
