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

// Uraian tanpa No. RM hanya memuat jumlah catatan lain; skor tidak berubah.
func TestUraianTanpaRM(t *testing.T) {
	now := time.Date(2026, 5, 20, 9, 0, 0, 0, loket.WIB)
	lahir := time.Date(1990, 1, 1, 0, 0, 0, 0, loket.WIB)
	mk := func(id, rm string) Individu {
		return Individu{P: loket.Pasien{ID: id, NoRM: rm, Nama: "X", JK: "P", TglLahir: lahir, Alamat: "a", Desa: "d", NIK: "9999000000000000", NoBPJS: "0009990000000"}, Layanan: []time.Time{now}}
	}
	xs := []Individu{mk("P-1", "RM-1"), mk("P-2", "RM-2"), mk("P-3", "RM-3")}
	h := Nilai(xs, ambang(t), now)
	// Nilai tetap: semua individu ganda (keunikan 0), identitas lain lengkap dan sesuai.
	tetap := map[string]int{Keunikan: 0, Kelengkapan: 1000, Akurasi: 1000, Validitas: 1000}
	for dim, want := range tetap {
		if s := skor(h, dim); s.Permil != want {
			t.Errorf("skor %s = %d, want %d", dim, s.Permil, want)
		}
	}
	// Menghapus Lain dari temuan tidak boleh mengubah skor (Lain hanya memengaruhi uraian).
	h2 := Nilai(xs, ambang(t), now)
	for i := range h2.Masalah {
		h2.Masalah[i].Lain = 0
	}
	for dim, want := range tetap {
		if s := skor(h2, dim); s.Permil != want {
			t.Errorf("skor %s tanpa Lain = %d, want %d", dim, s.Permil, want)
		}
	}
	n := 0
	for _, m := range h.Masalah {
		if m.Dimensi != Keunikan {
			continue
		}
		n++
		if m.Lain != 2 || !strings.Contains(m.UraianTanpaRM(), "sama dengan 2 catatan lain") || strings.Contains(m.UraianTanpaRM(), "RM-") {
			t.Errorf("uraian tanpa RM salah: %+v -> %q", m, m.UraianTanpaRM())
		}
		if !strings.Contains(m.Uraian, "RM-") {
			t.Errorf("uraian Puskesmas harus tetap memuat No. RM: %q", m.Uraian)
		}
	}
	if n != 3 {
		t.Errorf("temuan keunikan = %d, want 3", n)
	}
}

// Kasus Lain==1 (dua catatan saling ganda) dan agregasi beberapa jenis temuan.
func TestLainSatuDanJenisTemuan(t *testing.T) {
	now := time.Date(2026, 5, 20, 9, 0, 0, 0, loket.WIB)
	lahir := time.Date(1990, 1, 1, 0, 0, 0, 0, loket.WIB)
	mk := func(id, rm, nik, alamat string) Individu {
		return Individu{P: loket.Pasien{ID: id, NoRM: rm, Nama: "X", JK: "P", TglLahir: lahir, Alamat: alamat, Desa: "d", NIK: nik, NoBPJS: ""}, Layanan: []time.Time{now}}
	}
	h := Nilai([]Individu{
		mk("P-1", "RM-1", "9999000000000001", "a"),
		mk("P-2", "RM-2", "9999000000000001", ""), // ganda NIK + alamat kosong
		mk("P-3", "RM-3", "9999000000000003", ""), // alamat kosong
	}, ambang(t), now)
	jenis := map[string]int{}
	for _, m := range h.Masalah {
		jenis[m.Dimensi+"|"+m.JenisTemuan()]++
		if m.Dimensi == Keunikan {
			if m.Lain != 1 {
				t.Errorf("Lain = %d, want 1: %+v", m.Lain, m)
			}
			if got := m.UraianTanpaRM(); !strings.Contains(got, "sama dengan 1 catatan lain") || strings.Contains(got, "RM-") {
				t.Errorf("uraian tanpa RM = %q", got)
			}
			if got := m.JenisTemuan(); strings.ContainsAny(got, "0123456789") || strings.Contains(got, "RM-") {
				t.Errorf("jenis temuan tidak boleh memuat angka atau No. RM: %q", got)
			}
		}
	}
	if jenis[Keunikan+"|NIK atau No. BPJS dipakai lebih dari satu catatan"] != 2 {
		t.Errorf("agregat keunikan = %v, want 2", jenis)
	}
	alamat := 0
	for k, n := range jenis {
		if strings.HasPrefix(k, Kelengkapan+"|") && strings.Contains(k, "alamat") {
			alamat += n
		}
	}
	if alamat != 2 || len(jenis) < 2 {
		t.Errorf("agregat jenis temuan = %v, want 2 temuan alamat dan lebih dari satu jenis", jenis)
	}
}
