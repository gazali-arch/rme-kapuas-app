package kualitas

import (
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

func ambang(t *testing.T) Ambang {
	t.Helper()
	a, err := MuatAmbang(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// Kategori data individu Juknis Pusdatin Tabel 2.1: >= 90% Baik, 80–89% Sedang, < 80% Kurang (batas tepat).
func TestKategoriTabel21(t *testing.T) {
	a := ambang(t)
	for _, c := range []struct {
		permil int
		want   string
	}{{1000, "Baik"}, {900, "Baik"}, {899, "Sedang"}, {800, "Sedang"}, {799, "Kurang"}, {0, "Kurang"}} {
		if got := a.Kategori(c.permil); got != c.want {
			t.Errorf("Kategori(%d) = %s, want %s", c.permil, got, c.want)
		}
	}
}

func skor(h Hasil, dimensi string) Skor {
	for _, s := range h.Skor {
		if s.Dimensi == dimensi {
			return s
		}
	}
	return Skor{}
}

func TestNilaiEmpatDimensi(t *testing.T) {
	now := time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC)
	tgl := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }
	lengkap := loket.Pasien{ID: "P-1", NoRM: "RM-1", NIK: "9999000000000001", Nama: "A", JK: "P", TglLahir: tgl(1990, 1, 1), Alamat: "Jl. A", Desa: "X", NoBPJS: "0009990000001"}
	xs := []Individu{
		{P: lengkap, Layanan: []time.Time{now}},
		// No. BPJS sama dengan P-1 (keunikan), alamat kosong (kelengkapan).
		{P: loket.Pasien{ID: "P-2", NoRM: "RM-2", NIK: "9999000000000002", Nama: "B", JK: "L", TglLahir: tgl(1985, 5, 5), Desa: "X", NoBPJS: "0009990000001"}, Layanan: []time.Time{now}},
		// Balita tanpa NIK dengan nama ibu: lengkap (ASIK). Telepon tidak sesuai format (akurasi).
		{P: loket.Pasien{ID: "P-3", NoRM: "RM-3", Nama: "C", JK: "L", TglLahir: tgl(2025, 6, 1), Alamat: "RT 1", Desa: "X", NamaIbu: "Ibu C", Telepon: "12ab"}, Layanan: []time.Time{now}, UkurBalita: []time.Time{now}},
		// Layanan sebelum tanggal lahir dan diukur sebagai balita pada umur 6 tahun (validitas).
		{P: loket.Pasien{ID: "P-4", NoRM: "RM-4", NIK: "9999000000000004", Nama: "D", JK: "P", TglLahir: tgl(2020, 1, 1), Alamat: "RT 2", Desa: "X"},
			Layanan: []time.Time{tgl(2019, 12, 1), now}, UkurBalita: []time.Time{now}},
	}
	h := Nilai(xs, ambang(t), now)
	if s := skor(h, Keunikan); s.Permil != 500 || s.Kategori != "Kurang" {
		t.Errorf("keunikan = %+v, want 500 (2 dari 4 individu ganda No. BPJS)", s)
	}
	// Kelengkapan: 1000 + 833 (5/6) + 1000 + 1000 = 3833 / 4 = 958.
	if s := skor(h, Kelengkapan); s.Permil != 958 || s.Kategori != "Baik" {
		t.Errorf("kelengkapan = %+v, want 958", s)
	}
	// Akurasi P-3: JK, tanggal lahir benar, telepon tidak (2/3 = 667); lainnya 1000 → (3000+667)/4 = 917.
	if s := skor(h, Akurasi); s.Permil != 917 {
		t.Errorf("akurasi = %+v, want 917", s)
	}
	// Validitas P-4: 3 logic, 1 sesuai = 333; tiga lainnya 1000 → (3000+333)/4 = 833.
	if s := skor(h, Validitas); s.Permil != 833 || s.Kategori != "Sedang" || s.Dinilai != 4 {
		t.Errorf("validitas = %+v, want 833 Sedang", s)
	}
	gabung := ""
	for _, m := range h.Masalah {
		gabung += m.NoRM + ":" + m.Uraian + "\n"
		if strings.Contains(m.Uraian, "9999") || strings.Contains(m.Uraian, "Ibu C") {
			t.Errorf("temuan memuat NIK atau nama: %+v", m)
		}
	}
	for _, want := range []string{"RM-1:NIK atau No. BPJS sama dengan RM-2", "RM-2:Belum diisi: alamat", "RM-3:nomor telepon", "RM-4:Tanggal layanan mendahului", "RM-4:Diukur sebagai balita"} {
		if !strings.Contains(gabung, want) {
			t.Errorf("temuan tanpa %q:\n%s", want, gabung)
		}
	}
	if strings.Contains(gabung, "RM-3:Belum diisi") {
		t.Error("balita tanpa NIK dengan data ibu kandung seharusnya lengkap")
	}
}
