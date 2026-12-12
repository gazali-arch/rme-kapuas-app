package antropometri_test

import (
	"errors"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/antropometri"
)

func muat(t *testing.T) *antropometri.Standar {
	t.Helper()
	s, err := antropometri.Muat(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Rentang tiap tabel sesuai judul tabel Permenkes 2/2020.
func TestRentangTabel(t *testing.T) {
	s := muat(t)
	for _, c := range []struct {
		ind    string
		lo, hi int
	}{
		{antropometri.BBU, 0, 60}, {antropometri.PBU, 0, 24}, {antropometri.TBU, 24, 60},
		{antropometri.BBPB, 450, 1100}, {antropometri.BBTB, 650, 1200}, {antropometri.IMTU, 0, 228},
	} {
		for _, jk := range []string{"L", "P"} {
			lo, hi, ok := s.Rentang(c.ind, jk)
			if !ok || lo != c.lo || hi != c.hi {
				t.Errorf("%s %s = %d–%d, want %d–%d", c.ind, jk, lo, hi, c.lo, c.hi)
			}
		}
	}
}

// Batas zona pada BB/U laki-laki umur 0 bulan (Tabel 1: 2,1 2,5 2,9 3,3 3,9 4,4 5,0): di bawah, tepat di, dan di atas garis.
func TestZonaBatas(t *testing.T) {
	s := muat(t)
	for nilai, want := range map[int]antropometri.Zona{
		20: antropometri.BawahMin3, 21: antropometri.Min3Min2, 24: antropometri.Min3Min2, 25: antropometri.Min2Plus1,
		39: antropometri.Min2Plus1, 40: antropometri.Plus1Plus2, 44: antropometri.Plus1Plus2, 45: antropometri.Plus2Plus3,
		50: antropometri.Plus2Plus3, 51: antropometri.AtasPlus3,
	} {
		got, err := s.ZonaNilai(antropometri.BBU, "L", 0, nilai)
		if err != nil || got != want {
			t.Errorf("BB/U L 0 bln, BB %d = %d %v, want %d", nilai, got, err, want)
		}
	}
}

// Umur 24 bulan memakai tabel IMT/U 24–60 bulan (Tabel 7, -2 SD = 13,8), bukan tabel 0–24 bulan (Tabel 6, -2 SD = 13,6).
func TestIMTU24BulanMemakaiTabelTinggiBadan(t *testing.T) {
	z, err := muat(t).ZonaNilai(antropometri.IMTU, "L", 24, 137)
	if err != nil || z != antropometri.Min3Min2 {
		t.Errorf("IMT/U L 24 bln 13,7 = %d %v, want gizi kurang (-3 s.d. <-2 SD)", z, err)
	}
}

func TestPanjangDibulatkanDanDiLuarTabel(t *testing.T) {
	for in, want := range map[int]int{720: 720, 722: 720, 723: 725, 727: 725, 728: 730} {
		if got := antropometri.BulatkanSetengah(in); got != want {
			t.Errorf("BulatkanSetengah(%d) = %d, want %d", in, got, want)
		}
	}
	s := muat(t)
	// BB/PB L 82,0 cm: -3 SD 8,5; -2 SD 9,2. Panjang 82,2 cm dibulatkan ke 82,0.
	if z, err := s.ZonaNilai(antropometri.BBPB, "L", 822, 91); err != nil || z != antropometri.Min3Min2 {
		t.Errorf("BB/PB L 82,2 cm 9,1 kg = %d %v, want gizi kurang", z, err)
	}
	if _, err := s.ZonaNilai(antropometri.BBPB, "L", 440, 30); !errors.Is(err, antropometri.ErrDiLuarTabel) {
		t.Errorf("panjang 44 cm harus di luar tabel, err = %v", err)
	}
	if _, err := s.ZonaNilai(antropometri.BBU, "P", 61, 150); !errors.Is(err, antropometri.ErrDiLuarTabel) {
		t.Errorf("BB/U umur 61 bulan harus di luar tabel, err = %v", err)
	}
}
