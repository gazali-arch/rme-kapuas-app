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
