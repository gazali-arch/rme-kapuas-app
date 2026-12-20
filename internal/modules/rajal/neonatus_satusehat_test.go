package rajal_test

import (
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/antropometri"
)

func TestInterpretasiNeonatusSatusehat(t *testing.T) {
	c := katalog(t)
	cek := []struct {
		param string
		nilai int
		kode  string
	}{
		{"berat_lahir", 999, "276612004"}, {"berat_lahir", 1000, "276611006"}, {"berat_lahir", 1499, "276611006"},
		{"berat_lahir", 1500, "276610007"}, {"berat_lahir", 2499, "276610007"}, {"berat_lahir", 2500, "276712009"},
		{"berat_lahir", 3999, "276712009"}, {"berat_lahir", 4000, "276613009"},
		{"bb_u", -301, "OI000007"}, {"bb_u", -300, "248342006"}, {"bb_u", -201, "248342006"}, {"bb_u", -200, "43664005"},
		{"bb_u", 100, "43664005"}, {"bb_u", 101, "OI000010"},
		{"pb_tb_u", -301, "OI000011"}, {"pb_tb_u", -300, "444000005"}, {"pb_tb_u", -200, "17489000"},
		{"pb_tb_u", 300, "17489000"}, {"pb_tb_u", 301, "83077003"},
		{"bb_pb_tb", -301, "OI000001"}, {"bb_pb_tb", -300, "248325000"}, {"bb_pb_tb", -200, "248324001"},
		{"bb_pb_tb", 100, "248324001"}, {"bb_pb_tb", 101, "OI000004"}, {"bb_pb_tb", 200, "OI000004"},
		{"bb_pb_tb", 201, "238131007"}, {"bb_pb_tb", 300, "238131007"}, {"bb_pb_tb", 301, "414915002"},
	}
	for _, x := range cek {
		got, ok := c.InterpretasiNeonatusSatusehat(x.param, x.nilai)
		if !ok || got.Kode != x.kode {
			t.Errorf("%s %d = %q (ok=%v), want %q", x.param, x.nilai, got.Kode, ok, x.kode)
		}
	}
	if _, ok := c.InterpretasiNeonatusSatusehat("parameter_tak_ada", 1); ok {
		t.Error("parameter tak dikenal tidak boleh ada hasil")
	}
}

// Kategori status gizi anak di aplikasi memakai zona SD; setiap zona dalam kategori harus jatuh pada rentang
// z-score lampiran yang kodenya sama dengan padanan yang dicatat.
func TestPadananGiziAnakSesuaiZona(t *testing.T) {
	c := katalog(t)
	wakil := map[antropometri.Zona]int{antropometri.BawahMin3: -350, antropometri.Min3Min2: -250, antropometri.Min2Plus1: 0,
		antropometri.Plus1Plus2: 150, antropometri.Plus2Plus3: 250, antropometri.AtasPlus3: 350}
	if len(c.PadananGiziAnak) != 14 {
		t.Fatalf("padanan status gizi anak = %d, want 14", len(c.PadananGiziAnak))
	}
	for _, p := range c.PadananGiziAnak {
		var kat bool
		for _, k := range c.GiziAnak[p.Kelompok] {
			if k.Hasil != p.Hasil {
				continue
			}
			kat = true
			for _, z := range antropometri.SemuaZona {
				if z < k.ZonaMin || z > k.ZonaMax {
					continue
				}
				got, ok := c.InterpretasiNeonatusSatusehat(p.Parameter, wakil[z])
				if !ok || got.Kode != p.Kode {
					t.Errorf("%s/%s zona %d: lampiran memberi %q, padanan mencatat %q", p.Kelompok, p.Hasil, z, got.Kode, p.Kode)
				}
			}
		}
		if !kat {
			t.Errorf("kategori %s/%s tidak ada di aplikasi", p.Kelompok, p.Hasil)
		}
	}
	got, ok := c.KodeStatusGiziAnak("bb_pb", "Gizi buruk")
	if !ok || got.Kode != "OI000001" || got.Sistem == "" {
		t.Errorf("bb_pb Gizi buruk = %+v (ok=%v)", got, ok)
	}
	if _, ok := c.KodeStatusGiziAnak("imt_u_balita", "Obesitas"); ok {
		t.Error("IMT/U tidak ada di lampiran Neonatus; tidak boleh dipetakan")
	}
}
