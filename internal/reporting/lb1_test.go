package reporting_test

import (
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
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

func formUji() []reporting.DefF11 {
	return []reporting.DefF11{
		{Jenis: "kelompok", No: "A", Nama: "UMUM"},
		{Jenis: "penyakit", No: "1", Nama: "TB selain paru", Pola: []string{"A18"}},
		{Jenis: "penyakit", No: "2", Nama: "Hipertensi", Pola: []string{"I10"}},
		{Jenis: "penyakit", No: "3", Nama: "Diare", Pola: []string{"A09"}},
		{Jenis: "penyakit", No: "4", Nama: "Dermatofitosis", Pola: []string{"B35"}},
		{Jenis: "sub", No: "a", Nama: "Tinea capitis", Pola: []string{"B35.0"}},
		{Jenis: "penyakit", No: "5", Nama: "HIV", Pola: []string{"Z21"}},
		{Jenis: "penyakit", No: "6", Nama: "Anxietas", Pola: []string{"F40#"}},
		{Jenis: "penyakit", No: "7", Nama: "Perkembangan anak", Pola: []string{"F80-90#"}},
		{Jenis: "penyakit", No: "8", Nama: "Perdarahan GI", Pola: []string{"K92.2", "K62.5"}},
	}
}

func TestCariBaris(t *testing.T) {
	f := formUji()
	for kode, want := range map[string]int{"A18": 1, "A18.4": 1, "A180": -1, "I10": 2, "A09.0": 3, "B35.0": 5, "B35.8": 4, "Z21": 6, "Z00.0": -1,
		"F40.1": 7, "F41.0": -1, "F84.0": 8, "F90": 8, "F91.0": -1, "K62.5": 9, "J06.9": -1} {
		if got := reporting.CariBaris(f, kode); got != want {
			t.Errorf("CariBaris(%s) = %d, want %d", kode, got, want)
		}
	}
}

func TestFormulir11Resmi(t *testing.T) {
	f, err := reporting.MuatFormulir11(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	kelompok, berkode := 0, 0
	for _, d := range f {
		if d.Jenis == "kelompok" {
			kelompok++
		}
		if len(d.Pola) > 0 {
			berkode++
		}
	}
	if kelompok != 15 || berkode < 230 {
		t.Errorf("Formulir 11: %d kelompok (want 15, A–O), %d baris berkode (want ≥ 230)", kelompok, berkode)
	}
	nama := func(kode string) string { return f[reporting.CariBaris(f, kode)].Nama }
	for kode, want := range map[string]string{"I10": "Hipertensi esensial", "B35.4": "Tinea corporis", "A18.4": "Skrofuloderma", "J18.9": "Pneumonia",
		"Z21": "HIV/AIDS tanpa komplikasi", "F32.1": "", "E11.9": "Diabetes mellitus tipe 2", "O92.1": "Cracked nipple", "K35.9": "Apendisitis akut"} {
		i := reporting.CariBaris(f, kode)
		if want == "" {
			if i >= 0 {
				t.Errorf("%s tidak tercantum di Formulir 11, tetapi cocok dengan %q", kode, f[i].Nama)
			}
			continue
		}
		if i < 0 || nama(kode) != want {
			t.Errorf("%s -> %d, want %q", kode, i, want)
		}
	}
}

func TestHitungLB1(t *testing.T) {
	k := tgl(2026, 12, 15)
	kasus := []reporting.Kasus{
		{Kode: "A18.4", Lahir: tgl(2022, 1, 1), JK: "L", Kunjungan: k},
		{Kode: "A18", Lahir: tgl(2022, 1, 1), JK: "P", Kunjungan: k},
		{Kode: "I10", Lahir: tgl(1960, 1, 1), JK: "P", Kunjungan: k, Lama: true},
		{Kode: "Z00.0", Lahir: tgl(1960, 1, 1), JK: "P", Kunjungan: k},
		{Kode: "Z21", Lahir: tgl(1990, 1, 1), JK: "L", Kunjungan: k},
		{Kode: "A09", Lahir: tgl(1990, 1, 1), JK: "", Kunjungan: k},
		{Kode: "K29.7", Lahir: time.Time{}, JK: "L", Kunjungan: k},
		{Kode: "C50.9", Lahir: tgl(1970, 1, 1), JK: "P", Kunjungan: k},
	}
	l := reporting.HitungLB1(kasus, formUji(), func(k string) string { return "nama " + k })
	if len(l.Baris) != 12 {
		t.Fatalf("baris = %d, want 10 baris formulir + kelompok LAINNYA + C50", len(l.Baris))
	}
	if tb := l.Baris[1]; tb.Baru[3] != [2]int{1, 1} || tb.Total != 2 || tb.BaruUmur(3) != 2 {
		t.Errorf("TB = %+v, want 1–4 th L1 P1", tb)
	}
	if ht := l.Baris[2]; ht.Lama != [2]int{0, 1} || ht.JumlahBaru() != [2]int{} {
		t.Errorf("hipertensi = %+v, want kasus lama P1", ht)
	}
	if hiv := l.Baris[6]; hiv.Total != 1 {
		t.Errorf("Z21 tercantum di Formulir 11 harus dihitung: %+v", hiv)
	}
	if d := l.Baris[4]; d.Total != 0 || !d.Rujukan {
		t.Errorf("baris nol tetap ada: %+v", d)
	}
	if g := l.Baris[10]; g.Jenis != "kelompok" || l.Baris[11].Kode != "C50" || l.Baris[11].Jenis != "lainnya" || l.Baris[11].Nama != "nama C50" {
		t.Errorf("penyakit di luar daftar harus di kelompok LAINNYA: %+v %+v", g, l.Baris[11])
	}
	if l.BlokZ != 1 || l.TanpaJK != 1 || l.TanpaUmur != 1 {
		t.Errorf("dilewati Z=%d JK=%d umur=%d, want 1/1/1", l.BlokZ, l.TanpaJK, l.TanpaUmur)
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
	tambah("A09", 5, false)
	tambah("I10", 3, true)
	tambah("I10", 2, false) // total 5, baru 2: di bawah K92.2 (baru 4) karena peringkat menurut kasus baru (Tabel 14)
	tambah("K92.2", 4, false)
	tambah("E11", 6, true) // hanya kasus lama: tidak masuk peringkat walau totalnya terbesar
	tambah("Z00.0", 9, false)
	for i, kode := range []string{"C01", "C02", "C03", "C04", "C05", "C06", "C07", "C08", "C09"} {
		tambah(kode, 1+i%2, false)
	}
	l := reporting.HitungLB1(kasus, formUji(), func(k string) string { return k })
	top := reporting.SepuluhBesar(l, 10)
	if len(top) != 10 || top[0].Kode != "A09" || top[1].Kode != "K92.2; K62.5" || top[2].Kode != "I10" {
		t.Fatalf("urutan = %v", kodeDari(top))
	}
	for _, b := range top {
		if !b.Berkode() || b.Total == 0 {
			t.Errorf("10 besar tidak boleh memuat %s (%s, total %d)", b.Kode, b.Jenis, b.Total)
		}
	}
	if top[3].Kode != "C02" || top[9].Kode != "C05" {
		t.Errorf("seri harus urut kode: %v", kodeDari(top))
	}
	if got := reporting.TotalKasus(l); got != 5+5+4+6+13 {
		t.Errorf("total kasus = %d, want 33", got)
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

// TestTandaiKasusLama: kunjungan pertama dengan penyakit pada bulan itu baru; berikutnya pada bulan yang sama lama;
// bulan berikutnya baru lagi; penyakit lain baru; dua kode di baris Formulir 11 yang sama dianggap penyakit sama.
func TestTandaiKasusLama(t *testing.T) {
	k := []reporting.Kasus{
		{Pasien: "A", Kode: "I10", Kunjungan: tgl(2026, 12, 20)},
		{Pasien: "A", Kode: "I10", Kunjungan: tgl(2026, 12, 3)},
		{Pasien: "A", Kode: "I10", Kunjungan: tgl(2027, 1, 2)},
		{Pasien: "A", Kode: "A09", Kunjungan: tgl(2026, 12, 20)},
		{Pasien: "B", Kode: "I10", Kunjungan: tgl(2026, 12, 21)},
		{Pasien: "C", Kode: "K92.2", Kunjungan: tgl(2026, 12, 1)},
		{Pasien: "C", Kode: "K62.5", Kunjungan: tgl(2026, 12, 9)},
		{Pasien: "D", Kode: "J06.9", Kunjungan: tgl(2026, 12, 1)},
		{Pasien: "D", Kode: "J06.0", Kunjungan: tgl(2026, 12, 2)},
		{Pasien: "", Kode: "I10", Kunjungan: tgl(2026, 12, 22)},
	}
	reporting.TandaiKasusLama(k, formUji())
	want := []bool{true, false, false, false, false, false, true, false, true, false}
	for i, x := range k {
		if x.Lama != want[i] {
			t.Errorf("kasus %d (%s %s %s) lama=%v, want %v", i, x.Pasien, x.Kode, x.Kunjungan.Format("01-02"), x.Lama, want[i])
		}
	}
}

func TestIndeksUmurGigi(t *testing.T) {
	k := tgl(2026, 12, 15)
	for _, tc := range []struct {
		lahir time.Time
		want  int
	}{{tgl(2022, 12, 16), 0}, {tgl(2021, 12, 15), 1}, {tgl(2019, 12, 16), 1}, {tgl(2019, 12, 15), 2}, {tgl(2014, 12, 15), 3},
		{tgl(2013, 12, 15), 4}, {tgl(2011, 12, 15), 5}, {tgl(2007, 12, 16), 5}, {tgl(2007, 12, 15), 6}, {tgl(1981, 12, 15), 8},
		{tgl(1962, 12, 15), 8}, {tgl(1961, 12, 15), 9}, {time.Time{}, -1}, {tgl(2027, 1, 1), -1}} {
		if got := reporting.IndeksUmurGigi(tc.lahir, k); got != tc.want {
			t.Errorf("IndeksUmurGigi(%s) = %d, want %d", tc.lahir.Format("2006-01-02"), got, tc.want)
		}
	}
}

// TestFormulir13: daftar resmi 13 penyakit; diagnosis gigi di luar daftar (K06) masuk LAINNYA; diagnosis non-gigi
// tidak masuk Formulir 13.
func TestFormulir13(t *testing.T) {
	f, err := reporting.MuatDaftar(rmekapuas.Assets, "data/laporan/formulir-13.csv")
	if err != nil || len(f) != 13 {
		t.Fatalf("Formulir 13 = %d baris, %v", len(f), err)
	}
	k := tgl(2026, 12, 15)
	gigi := func(kode string) bool { kat := reporting.Kategori(kode); return kat >= "K00" && kat <= "K14" }
	l := reporting.HitungFormulir([]reporting.Kasus{
		{Kode: "K02.1", Lahir: tgl(2018, 1, 1), JK: "L", Kunjungan: k},
		{Kode: "K06.0", Lahir: tgl(1990, 1, 1), JK: "P", Kunjungan: k},
		{Kode: "J06.9", Lahir: tgl(1990, 1, 1), JK: "P", Kunjungan: k},
	}, f, func(k string) string { return k }, reporting.Opsi{Umur: reporting.IndeksUmurGigi, Lainnya: gigi})
	if l.Baris[2].Total != 1 || l.Baris[2].BaruUmur(2) != 1 {
		t.Errorf("karies = %+v, want 1 kasus umur 7–11 th", l.Baris[2])
	}
	if n := len(l.Baris); n != 15 || l.Baris[14].Kode != "K06" {
		t.Errorf("baris = %d, want 13 + LAINNYA + K06 (J06 tidak masuk)", n)
	}
}
