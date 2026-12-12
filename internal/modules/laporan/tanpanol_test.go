package laporan

import (
	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/reporting"
)

func TestTanpaNolMenyertakanInduk(t *testing.T) {
	b := []reporting.BarisLB1{
		{Jenis: "kelompok", No: "K"},
		{Jenis: "penyakit", No: "9", Total: 0},
		{Jenis: "penyakit", No: "10", Total: 0},
		{Jenis: "sub", No: "a", Total: 0},
		{Jenis: "sub", No: "b", Total: 2},
		{Jenis: "kelompok", No: "L"},
		{Jenis: "penyakit", No: "1", Total: 0},
	}
	var got []string
	for _, x := range tanpaNol(b) {
		got = append(got, x.No)
	}
	if want := "K 10 b"; join(got) != want {
		t.Errorf("tanpaNol = %q, want %q", join(got), want)
	}
}

func join(s []string) string {
	out := ""
	for i, x := range s {
		if i > 0 {
			out += " "
		}
		out += x
	}
	return out
}

func TestKatalogLaporan(t *testing.T) {
	kat, err := MuatKatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	n := map[string]int{}
	for _, x := range kat {
		for _, s := range x.Subtema {
			for _, it := range s.Item {
				n[x.Nama]++
				if len(it.LabelKlaster()) == 0 {
					t.Errorf("%s tanpa penanda klaster", it.Kode)
				}
			}
		}
	}
	if n[BagianPMK] != 20 || n[BagianKlaster] < 5 {
		t.Errorf("katalog = %v, want 20 formulir PMK", n)
	}
}
