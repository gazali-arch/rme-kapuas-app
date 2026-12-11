package lansia_test

import (
	"errors"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/lansia"
)

func muat(t *testing.T) *lansia.Instrumen {
	t.Helper()
	ins, err := lansia.Muat(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	return ins
}

func semuaAKS(ins *lansia.Instrumen, pakaiMaks bool) map[string]string {
	f := map[string]string{}
	for _, fn := range ins.AKS {
		v := 0
		if pakaiMaks {
			v = fn.Maks
		}
		f[fn.Kode] = itoa(v)
	}
	return f
}

func itoa(n int) string { return string(rune('0' + n)) }

func TestInstrumenSesuaiBukuLansia(t *testing.T) {
	ins := muat(t)
	if len(ins.SKILAS) != 11 || len(ins.AKS) != 10 {
		t.Fatalf("SKILAS %d butir, AKS %d fungsi; want 11 dan 10", len(ins.SKILAS), len(ins.AKS))
	}
	total := 0
	for _, f := range ins.AKS {
		total += f.Maks
	}
	if total != 20 {
		t.Errorf("skor AKS maksimal = %d, want 20", total)
	}
}

// Batas kategori AKS: tepat di, di bawah, dan di atas tiap ambang.
func TestKategoriAKS(t *testing.T) {
	ins := muat(t)
	f := semuaAKS(ins, true)
	for _, c := range []struct {
		kurangi int
		want    string
	}{{0, "Mandiri"}, {1, "Ketergantungan ringan"}, {8, "Ketergantungan ringan"}, {9, "Ketergantungan sedang"}, {11, "Ketergantungan sedang"},
		{12, "Ketergantungan berat"}, {15, "Ketergantungan berat"}, {16, "Ketergantungan total"}, {20, "Ketergantungan total"}} {
		g := map[string]string{}
		for k, v := range f {
			g[k] = v
		}
		sisa := c.kurangi
		for _, fn := range ins.AKS {
			if sisa == 0 {
				break
			}
			turun := min(sisa, fn.Maks)
			g[fn.Kode] = itoa(fn.Maks - turun)
			sisa -= turun
		}
		skor, k, err := ins.SkorAKS(g)
		if err != nil || skor != 20-c.kurangi || k.Hasil != c.want {
			t.Errorf("skor %d: %q %v, want %q", 20-c.kurangi, k.Hasil, err, c.want)
		}
	}
	delete(f, "aks_mandi")
	if _, _, err := ins.SkorAKS(f); !errors.Is(err, lansia.ErrAKSBelumLengkap) {
		t.Errorf("AKS belum lengkap: %v", err)
	}
	f["aks_mandi"] = "2" // mandi hanya 0 atau 1
	if _, _, err := ins.SkorAKS(f); err == nil {
		t.Error("skor di luar pilihan harus ditolak")
	}
}

func TestSKILAS(t *testing.T) {
	ins := muat(t)
	f := map[string]string{}
	for _, b := range ins.SKILAS {
		if b.PositifJika == "Ya" {
			f[b.Kode] = "Tidak"
		} else {
			f[b.Kode] = "Ya"
		}
	}
	if pos, lengkap := ins.HasilSKILAS(f); len(pos) != 0 || !lengkap {
		t.Fatalf("semua normal: %v %v", pos, lengkap)
	}
	f["mob_kursi"] = "Tidak"
	f["dep_minat"] = "Ya"
	f["gizi_bb"], f["gizi_lila"] = "Ya", "Ya"
	pos, _ := ins.HasilSKILAS(f)
	if len(pos) != 3 {
		t.Errorf("domain positif = %v, want mobilisasi, malnutrisi (sekali), depresi", pos)
	}
	// Ada masalah mata: tes hitung jari tidak wajib.
	f["lihat_masalah"] = "Ya"
	delete(f, "lihat_jari")
	if _, lengkap := ins.HasilSKILAS(f); !lengkap {
		t.Error("tes hitung jari tidak wajib bila sudah ada masalah mata")
	}
	delete(f, "dengar_bisik")
	if _, lengkap := ins.HasilSKILAS(f); lengkap {
		t.Error("butir yang belum dijawab membuat SKILAS belum lengkap")
	}
}
