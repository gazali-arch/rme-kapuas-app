package loket_test

import (
	"fmt"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestMasterPasienLingkupDanSaringan(t *testing.T) {
	s := newStore(t)
	oleh := audit.Sebagai("loket_kasir")
	mtg := s.UnitByID("pkm-mantangai")
	h := s.MasterPasien(mtg, loket.FilterPasien{}, oleh)
	if h.Ringkas.Total != 11 || h.Total != 11 {
		t.Fatalf("Mantangai: %d pasien (ringkas %d), want 11 pasien contoh wilayah kerja", h.Total, h.Ringkas.Total)
	}
	// Puskesmas lain tidak melihat pasien Mantangai yang belum pernah berkunjung ke sana.
	lain := s.UnitByID("pkm-danau-rawah")
	if h := s.MasterPasien(lain, loket.FilterPasien{}, oleh); h.Total != 0 {
		t.Errorf("Puskesmas lain melihat %d pasien Mantangai", h.Total)
	}
	p, err := s.TambahPasien(loket.Pasien{Nama: "Tamu Danau Dummy", JK: "L", StatusBPJS: "-", Desa: "Desa Tidak Dikenal"}, oleh)
	if err != nil {
		t.Fatal(err)
	}
	if h := s.MasterPasien(lain, loket.FilterPasien{}, oleh); h.Total != 0 {
		t.Errorf("pasien luar wilayah tanpa kunjungan tidak boleh tampil, dapat %d", h.Total)
	}
	if _, err := s.DaftarKunjungan(lain, p.ID, "UMUM", "dr. Contoh A", "UMUM", "Sakit", oleh); err != nil {
		t.Fatal(err)
	}
	if h := s.MasterPasien(lain, loket.FilterPasien{}, oleh); h.Total != 1 || h.Baris[0].ID != p.ID {
		t.Errorf("pasien yang pernah berkunjung harus tampil di Puskesmas itu, dapat %d", h.Total)
	}

	for _, c := range []struct {
		f    loket.FilterPasien
		want int
	}{
		{loket.FilterPasien{Nama: "balita"}, 1},
		{loket.FilterPasien{Nama: "  DUMMY "}, 11},
		{loket.FilterPasien{Nama: "ai"}, 11}, // kurang dari 3 huruf diabaikan dengan pesan
		{loket.FilterPasien{Q: "9999000000000011"}, 1},
		{loket.FilterPasien{Q: "999900000000"}, 0}, // NIK sebagian tidak dicocokkan
		{loket.FilterPasien{JK: "P"}, 6},
		{loket.FilterPasien{Status: "bpjs_aktif"}, 5},
		{loket.FilterPasien{Status: "tanpa_nik"}, 0},
	} {
		h := s.MasterPasien(mtg, c.f, oleh)
		if h.Total != c.want {
			t.Errorf("saringan %+v = %d, want %d", c.f, h.Total, c.want)
		}
		if c.f.Nama == "ai" && h.Pesan == "" {
			t.Error("nama 2 huruf harus memberi pesan")
		}
	}
}

func TestMasterPasienHalaman(t *testing.T) {
	s := newStore(t)
	oleh := audit.Sebagai("loket_kasir")
	u := s.UnitByID("pkm-mantangai")
	desa := s.MasterPasien(u, loket.FilterPasien{}, oleh).Baris[0].Desa
	for i := range 30 {
		if _, err := s.TambahPasien(loket.Pasien{Nama: fmt.Sprintf("Halaman Dummy %02d", i), JK: "P", StatusBPJS: "-", Desa: desa}, oleh); err != nil {
			t.Fatal(err)
		}
	}
	h := s.MasterPasien(u, loket.FilterPasien{Hal: 2}, oleh)
	if h.Total != 41 || h.JumlahHal != 2 || h.Hal != 2 || len(h.Baris) != 41-loket.PerHalaman {
		t.Errorf("halaman 2: total %d, %d halaman, hal %d, %d baris", h.Total, h.JumlahHal, h.Hal, len(h.Baris))
	}
	if h := s.MasterPasien(u, loket.FilterPasien{Hal: 99}, oleh); h.Hal != 2 {
		t.Errorf("halaman di luar jangkauan harus dibatasi ke halaman terakhir, dapat %d", h.Hal)
	}
	if h := s.MasterPasien(u, loket.FilterPasien{Status: "perlu_dilengkapi"}, oleh); h.Total != 30 {
		t.Errorf("pasien tanpa NIK dan tanggal lahir perlu dilengkapi: %d, want 30", h.Total)
	}
}
