package laporan

import (
	"context"
	"errors"
	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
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

func TestStoreIsian(t *testing.T) {
	s := NewStoreIsian()
	jejak := 0
	s.Catat = func(audit.Pelaku, string, string) { jejak++ }
	n := func(v int) *int { return &v }
	oleh := audit.Sebagai("kapus")
	if err := s.Simpan(context.Background(), "pkm-a", "F10", "2026-12", "II.1", Nilai{Baru: n(-1)}, oleh); !errors.Is(err, ErrIsian) {
		t.Errorf("nilai negatif = %v, want ErrIsian", err)
	}
	if err := s.Simpan(context.Background(), "pkm-a", "F10", "2026-12", "II.1", Nilai{Baru: n(5)}, oleh); err != nil {
		t.Fatal(err)
	}
	_ = s.Simpan(context.Background(), "pkm-a", "F10", "2026-12", "II.1", Nilai{Baru: n(5)}, oleh) // sama: tidak dicatat ulang
	if v, ok := s.Ambil("pkm-a", "F10", "2026-12", "II.1"); !ok || *v.Baru != 5 || jejak != 1 {
		t.Errorf("ambil = %+v %v, jejak %d", v, ok, jejak)
	}
	if _, ok := s.Ambil("pkm-b", "F10", "2026-12", "II.1"); ok {
		t.Error("isian Puskesmas lain tidak boleh terbaca")
	}
	for in, want := range map[string]int{"12": 12, " 1.200 ": 1200, "0": 0} {
		if v, err := bacaAngka(in); err != nil || *v != want {
			t.Errorf("bacaAngka(%q) = %v %v", in, v, err)
		}
	}
	for _, in := range []string{"x", "-3", "2000000", "1,5"} {
		if _, err := bacaAngka(in); err == nil {
			t.Errorf("bacaAngka(%q) harus galat", in)
		}
	}
	if v, err := bacaAngka(""); v != nil || err != nil {
		t.Error("kosong harus nil")
	}
}
