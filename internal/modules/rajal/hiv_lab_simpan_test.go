package rajal_test

import "testing"

// SimpanTahanLab: kode lab yang ditahan tidak dapat ditambah atau dilepas lewat simpan; yang lain berubah seperti biasa.
func TestSimpanTahanLab(t *testing.T) {
	_, s := stores(t)
	const vid = "V-0001"
	dok := pelakuUji("dokter", "u-1")
	if err := s.Simpan(vid, "penunjang", nil, map[string][]string{"lab": {"AHIV", "GDS"}}, dok); err != nil {
		t.Fatal(err)
	}
	tahan := func(k string) bool { return k == "AHIV" || k == "HBSAG" }
	for _, kirim := range [][]string{nil, {"HBSAG"}, {"GDS", "HBSAG", "AHIV"}} {
		if err := s.SimpanTahanLab(vid, "penunjang", nil, map[string][]string{"lab": kirim}, pelakuUji("perawat", "u-p"), nil, tahan); err != nil {
			t.Fatal(err)
		}
		got := s.Get(vid).Multi["lab"]
		has := func(k string) bool {
			for _, x := range got {
				if x == k {
					return true
				}
			}
			return false
		}
		if !has("AHIV") || has("HBSAG") {
			t.Fatalf("kirim %v: lab = %v, want AHIV tetap dan HBSAG tidak bertambah", kirim, got)
		}
	}
	if err := s.SimpanTahanLab(vid, "penunjang", nil, map[string][]string{"lab": nil}, pelakuUji("perawat", "u-p"), nil, tahan); err != nil {
		t.Fatal(err)
	}
	if got := s.Get(vid).Multi["lab"]; len(got) != 1 || got[0] != "AHIV" {
		t.Fatalf("GDS yang tidak dikirim harus lepas; lab = %v", got)
	}
}
