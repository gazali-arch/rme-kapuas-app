package reporting_test

import (
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/reporting"
)

func tgl(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 9, 0, 0, 0, time.UTC) }

func TestIndeksUmurBatas(t *testing.T) {
	k := tgl(2026, 12, 15)
	tests := []struct {
		lahir time.Time
		want  int
	}{
		{tgl(2026, 12, 15), 0},  // hari lahir
		{tgl(2026, 12, 8), 0},   // 7 hari
		{tgl(2026, 12, 7), 1},   // 8 hari
		{tgl(2026, 11, 17), 1},  // 28 hari
		{tgl(2026, 11, 16), 2},  // 29 hari
		{tgl(2025, 12, 16), 2},  // 11 bulan 29 hari
		{tgl(2025, 12, 15), 3},  // tepat 1 tahun
		{tgl(2021, 12, 16), 3},  // 4 tahun 11 bulan
		{tgl(2021, 12, 15), 4},  // tepat 5 tahun
		{tgl(2011, 12, 15), 6},  // tepat 15 tahun
		{tgl(2006, 12, 16), 6},  // 19 tahun
		{tgl(2006, 12, 15), 7},  // tepat 20 tahun
		{tgl(1981, 12, 16), 7},  // 44 tahun (sehari menjelang 45)
		{tgl(1981, 12, 15), 8},  // tepat 45 tahun
		{tgl(1966, 12, 16), 8},  // 59 tahun
		{tgl(1966, 12, 15), 9},  // tepat 60 tahun
		{time.Time{}, -1},       // tidak diketahui
		{tgl(2026, 12, 16), -1}, // lahir setelah kunjungan
	}
	for _, tc := range tests {
		if got := reporting.IndeksUmur(tc.lahir, k); got != tc.want {
			t.Errorf("IndeksUmur(%s) = %d, want %d", tc.lahir.Format("2006-01-02"), got, tc.want)
		}
	}
}

func TestBlokZ(t *testing.T) {
	for kode, want := range map[string]bool{"Z00.0": true, "Z30": true, "Z99.9": true, "z34.0": true, "A09": false, "J06.9": false, "ZZ1": false} {
		if got := reporting.BlokZ(kode); got != want {
			t.Errorf("BlokZ(%q) = %v, want %v", kode, got, want)
		}
	}
}

func TestHitungLB1(t *testing.T) {
	k := tgl(2026, 12, 15)
	kasus := []reporting.Kasus{
		{Kode: "J06.9", Lahir: tgl(2022, 1, 1), JK: "L", Kunjungan: k},
		{Kode: "J06.0", Lahir: tgl(2022, 1, 1), JK: "P", Kunjungan: k},
		{Kode: "I10", Lahir: tgl(1960, 1, 1), JK: "P", Kunjungan: k, Lama: true},
		{Kode: "Z00.0", Lahir: tgl(1960, 1, 1), JK: "P", Kunjungan: k},
		{Kode: "A09", Lahir: tgl(1990, 1, 1), JK: "", Kunjungan: k},
		{Kode: "K29.7", Lahir: time.Time{}, JK: "L", Kunjungan: k},
	}
	nama := func(k string) string { return "nama " + k }
	l := reporting.HitungLB1(kasus, []string{"J06", "I10", "A09", "B35", "Z34"}, nama)
	got := map[string]reporting.BarisLB1{}
	for _, b := range l.Baris {
		got[b.Kode] = b
	}
	if len(l.Baris) != 4 {
		t.Errorf("baris = %d, want 4 (J06, I10, A09, B35 acuan; Z34 acuan diabaikan; K29 tanpa umur tidak menambah baris berisi)", len(l.Baris))
	}
	j := got["J06"]
	if j.Baru[3] != [2]int{1, 1} || j.Total != 2 || j.Nama != "nama J06" {
		t.Errorf("J06 = %+v, want 1–4 th L1 P1 total 2", j)
	}
	if i := got["I10"]; i.Lama != [2]int{0, 1} || i.Total != 1 || i.JumlahBaru() != [2]int{} {
		t.Errorf("I10 = %+v, want kasus lama P1", i)
	}
	if b := got["B35"]; !b.Rujukan || b.Total != 0 {
		t.Errorf("B35 acuan harus tetap ada dengan nol: %+v", b)
	}
	if l.BlokZ != 1 || l.TanpaJK != 1 || l.TanpaUmur != 1 {
		t.Errorf("dilewati Z=%d JK=%d umur=%d, want 1/1/1", l.BlokZ, l.TanpaJK, l.TanpaUmur)
	}
	for i := 1; i < len(l.Baris); i++ {
		if l.Baris[i-1].Kode > l.Baris[i].Kode {
			t.Fatal("baris harus urut kode")
		}
	}
}

// TestPenyakitDiLuarAcuan: diagnosis di luar 144 diagnosis FKTP tetap masuk LB-1 sebagai baris tambahan.
func TestPenyakitDiLuarAcuan(t *testing.T) {
	k := tgl(2026, 12, 15)
	l := reporting.HitungLB1([]reporting.Kasus{{Kode: "C50.9", Lahir: tgl(1970, 1, 1), JK: "P", Kunjungan: k}}, []string{"J06"}, func(k string) string { return k })
	if len(l.Baris) != 2 || l.Baris[0].Kode != "C50" || l.Baris[0].Rujukan || l.Baris[0].Total != 1 {
		t.Errorf("baris = %+v; want C50 (di luar acuan) terisi 1 dan J06 acuan nol", l.Baris)
	}
}

func TestSepuluhBesar(t *testing.T) {
	k := tgl(2026, 12, 15)
	var kasus []reporting.Kasus
	tambah := func(kode string, n int, lama bool) {
		for range n {
			kasus = append(kasus, reporting.Kasus{Kode: kode, Lahir: tgl(1990, 1, 1), JK: "L", Kunjungan: k, Lama: lama})
		}
	}
	tambah("J06.9", 5, false)
	tambah("I10", 3, true)
	tambah("I10", 2, false) // I10 total 5, baru 2: di bawah J06 (baru 5)
	tambah("K29.7", 4, false)
	tambah("Z00.0", 9, false) // blok Z tidak ikut
	for i, kode := range []string{"A01", "A02", "A03", "A04", "A05", "A06", "A07", "A08", "A09"} {
		tambah(kode, 1+i%2, false)
	}
	l := reporting.HitungLB1(kasus, []string{"B35"}, func(k string) string { return k })
	top := reporting.SepuluhBesar(l, 10)
	if len(top) != 10 || top[0].Kode != "J06" || top[1].Kode != "I10" || top[2].Kode != "K29" {
		t.Fatalf("urutan = %v; want J06, I10, K29 di atas", kodeDari(top))
	}
	for _, b := range top {
		if b.Kode == "Z00" || b.Kode == "B35" || b.Total == 0 {
			t.Errorf("10 besar tidak boleh memuat %s (total %d)", b.Kode, b.Total)
		}
	}
	if top[3].Kode != "A02" || top[9].Kode != "A05" {
		t.Errorf("seri harus urut kode: %v", kodeDari(top))
	}
	if got := reporting.TotalKasus(l); got != 5+5+4+13 {
		t.Errorf("total kasus = %d, want 27", got)
	}
	for _, tc := range [][3]int{{1, 3, 333}, {2, 3, 667}, {0, 5, 0}, {5, 0, 0}, {27, 27, 1000}} {
		if got := reporting.Persepuluhan(tc[0], tc[1]); got != tc[2] {
			t.Errorf("Persepuluhan(%d,%d) = %d, want %d", tc[0], tc[1], got, tc[2])
		}
	}
}

func kodeDari(b []reporting.BarisLB1) []string {
	var out []string
	for _, x := range b {
		out = append(out, x.Kode)
	}
	return out
}
