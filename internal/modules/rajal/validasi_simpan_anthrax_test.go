package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

func TestPeriksaSimpanAnthrax(t *testing.T) {
	c := katalog(t)
	for _, jenis := range []string{"Sehat", "CKG"} {
		g := c.PeriksaSimpan(loket.Kunjungan{Jenis: jenis}, "anthrax", map[string]string{}, nil)
		if g == nil || !strings.Contains(g.Pesan, "hanya untuk kunjungan sakit") {
			t.Errorf("anthrax pada kunjungan %s harus ditolak, dapat %+v", jenis, g)
		}
	}
	sakit := loket.Kunjungan{Jenis: "Sakit"}
	if g := c.PeriksaSimpan(sakit, "anthrax", map[string]string{}, nil); g != nil {
		t.Errorf("anthrax kosong harus diterima, dapat %+v", g)
	}
	g := c.PeriksaSimpan(sakit, "anthrax", map[string]string{"anthrax_onset_eskar": "2023-08-28T07:15", "anthrax_waktu_kematian": "2023-08-27T07:15"}, nil)
	if g == nil || g.Err["anthrax_waktu_kematian"] == "" {
		t.Errorf("waktu kematian sebelum eskar harus ditolak per isian, dapat %+v", g)
	}
}
