package manajemen

import (
	"context"
	"errors"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

type memSimpan struct{ revisi []Rencana }

func (m *memSimpan) SimpanRevisi(_ context.Context, r Rencana) error {
	m.revisi = append(m.revisi, salin(r))
	return nil
}
func (m *memSimpan) MuatTerakhir(context.Context) ([]Rencana, error) { return nil, nil }

func baru(t *testing.T) (*Store, *memSimpan) {
	t.Helper()
	m, err := MuatMaster(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(m, func() time.Time { return time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC) })
	p := &memSimpan{}
	if err := s.PakaiPenyimpan(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	return s, p
}

var oleh = audit.Pelaku{UserID: "u", Peran: "pj_klaster", FacilityID: "pkm-mantangai"}

// Contoh Tabel C1.2 dan C1.3 Juknis Klaster 1: total adalah penjumlahan nilai (4+3+4 = 11; 10+10+10+10 = 40).
func TestTotalPrioritasSesuaiContohJuknis(t *testing.T) {
	s, _ := baru(t)
	ctx := context.Background()
	for _, m := range []Masalah{
		{Klaster: "1", Indikator: "Sarana sesuai standar", Target: 1000, Capaian: 700, Uraian: "Belum terpenuhinya sarana"},
		{Klaster: "1", Indikator: "Kepatuhan APD", Target: 1000, Capaian: 700, Uraian: "Belum terpenuhinya kepatuhan APD"},
		{Klaster: "3", Indikator: "Skrining usia produktif", Target: 1000, Capaian: 760, Uraian: "Belum tercapainya skrining"},
	} {
		if err := s.TambahMasalah(ctx, "pkm-mantangai", 2027, m, "PJ", oleh); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.NilaiPrioritas(ctx, "pkm-mantangai", 2027, "M-1", MetodeUSG, map[string]int{"U": 4, "S": 3, "G": 4}, "PJ", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.NilaiPrioritas(ctx, "pkm-mantangai", 2027, "M-2", MetodeUSG, map[string]int{"U": 5, "S": 5, "G": 5}, "PJ", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.NilaiPrioritas(ctx, "pkm-mantangai", 2027, "M-3", Metode3H1P, map[string]int{"HR": 10, "HV": 10, "HC": 10, "PP": 10}, "PJ", oleh); err != nil {
		t.Fatal(err)
	}
	r := s.Get("pkm-mantangai", 2027)
	p := r.Prioritas("1")
	if len(p) != 2 || p[0].ID != "M-2" || p[0].Total() != 15 || p[1].Total() != 11 {
		t.Errorf("prioritas klaster 1 = %+v", p)
	}
	if p3 := r.Prioritas("3"); len(p3) != 1 || p3[0].Total() != 40 {
		t.Errorf("prioritas klaster 3 = %+v", p3)
	}
	if r.Masalah[0].Kesenjangan() != 300 || TeksPersen(r.Masalah[2].Kesenjangan()) != "24%" {
		t.Errorf("kesenjangan = %d, %s", r.Masalah[0].Kesenjangan(), TeksPersen(r.Masalah[2].Kesenjangan()))
	}
	// Nilai di luar rentang dan kriteria kurang ditolak.
	for _, skor := range []map[string]int{{"U": 6, "S": 3, "G": 4}, {"U": 0, "S": 3, "G": 4}, {"U": 4, "S": 3}} {
		if err := s.NilaiPrioritas(ctx, "pkm-mantangai", 2027, "M-1", MetodeUSG, skor, "PJ", oleh); !errors.Is(err, ErrSkor) {
			t.Errorf("skor %v = %v, want ErrSkor", skor, err)
		}
	}
}

// Setiap perubahan adalah revisi baru; revisi lama tidak berubah (AGENTS 11.9). Dokumen yang ditetapkan terkunci.
func TestRevisiAppendOnlyDanPenetapan(t *testing.T) {
	s, p := baru(t)
	ctx := context.Background()
	if err := s.Tetapkan(ctx, "pkm-mantangai", 2027, Penetapan{UserID: "k", Nama: "Kapus"}, oleh); !errors.Is(err, ErrTanpaRUK) {
		t.Fatalf("tetapkan tanpa RUK = %v", err)
	}
	if err := s.TambahRUK(ctx, "pkm-mantangai", 2027, BarisRUK{Klaster: "2", Upaya: "UKM-Promotif", Kegiatan: "Kelas ibu hamil", Sasaran: 120, Target: 100, Sumber: "BOK"}, "PJ", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.TambahRincian(ctx, "pkm-mantangai", 2027, "K-1", Rincian{Uraian: "Transport petugas", Volume: 12, Satuan: "OK", Harga: 150000}, "PJ", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.TambahRincian(ctx, "pkm-mantangai", 2027, "K-1", Rincian{Uraian: "Konsumsi", Volume: 100, Satuan: "OK", Harga: 25000}, "PJ", oleh); err != nil {
		t.Fatal(err)
	}
	if got := s.Get("pkm-mantangai", 2027).TotalAnggaran(); got != 12*150000+100*25000 {
		t.Errorf("total anggaran = %d", got)
	}
	if len(p.revisi) != 3 || p.revisi[0].Versi != 1 || p.revisi[2].Versi != 3 || len(p.revisi[1].RUK[0].Rincian) != 1 {
		t.Errorf("revisi = %d, revisi kedua harus tetap memuat satu rincian", len(p.revisi))
	}
	if err := s.TambahRUK(ctx, "pkm-mantangai", 2027, BarisRUK{Klaster: "2", Upaya: "UKM-Promotif", Kegiatan: "X", Sasaran: 10, Target: 11, Sumber: "BOK"}, "PJ", oleh); !errors.Is(err, ErrIsian) {
		t.Errorf("target melebihi sasaran = %v, want ErrIsian", err)
	}
	if err := s.Batalkan(ctx, "pkm-mantangai", 2027, "K-1", "PJ", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.Tetapkan(ctx, "pkm-mantangai", 2027, Penetapan{UserID: "k", Nama: "Kapus"}, oleh); !errors.Is(err, ErrTanpaRUK) {
		t.Errorf("RUK yang dibatalkan tidak dihitung: %v", err)
	}
	if err := s.TambahRUK(ctx, "pkm-mantangai", 2027, BarisRUK{Klaster: "5", Upaya: "UKP-Kuratif", Kegiatan: "Audit rekam medis", Sumber: "BLUD"}, "PJ", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.Tetapkan(ctx, "pkm-mantangai", 2027, Penetapan{UserID: "k", Nama: "Kapus"}, oleh); err != nil {
		t.Fatal(err)
	}
	r := s.Get("pkm-mantangai", 2027)
	if !r.Terkunci() || r.Ditetapkan == nil || r.Ditetapkan.Nama != "Kapus" {
		t.Errorf("dokumen harus ditetapkan: %+v", r.Ditetapkan)
	}
	if err := s.TambahRUK(ctx, "pkm-mantangai", 2027, BarisRUK{Klaster: "2", Upaya: "UKM-Promotif", Kegiatan: "Y", Sumber: "BOK"}, "PJ", oleh); !errors.Is(err, ErrTerkunci) {
		t.Errorf("ubah setelah ditetapkan = %v, want ErrTerkunci", err)
	}
	if s.Get("pkm-palingkau", 2027).Versi != 0 {
		t.Error("dokumen Puskesmas lain harus terpisah")
	}
}

func TestParsePersen(t *testing.T) {
	for in, want := range map[string]int{"95": 950, "95,5": 955, "95.5%": 955, "0": 0, "100": 1000} {
		if got, err := ParsePersen(in); err != nil || got != want {
			t.Errorf("ParsePersen(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "101", "95,55", "-1"} {
		if _, err := ParsePersen(in); err == nil {
			t.Errorf("ParsePersen(%q) harus galat", in)
		}
	}
	if TeksPersen(955) != "95,5%" || TeksPersen(-15) != "-1,5%" {
		t.Error("TeksPersen")
	}
}
