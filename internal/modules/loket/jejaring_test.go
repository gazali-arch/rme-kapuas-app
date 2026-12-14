package loket_test

import (
	"errors"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Kunjungan Pustu: titik harus di desa penugasan dan desa harus wilayah kerja unit; tidak tampil di antrean gedung
// (Loket, TV, Rawat Jalan) tetapi terhitung sebagai kunjungan unit untuk laporan.
func TestDaftarKunjunganJejaring(t *testing.T) {
	s := newStore(t)
	now := hari(0, 9, 0)
	s.Now = func() time.Time { return now }
	u := s.UnitByID("pkm-mantangai")
	const desa = "62.03.09.2005" // Pulau Kaladan, wilayah Puskesmas Mantangai
	titik := s.TitikDesa(desa)
	if len(titik) == 0 {
		t.Fatal("Pulau Kaladan harus punya titik layanan di data UPKDK")
	}
	oleh := audit.Pelaku{UserID: "pustu-1", Peran: "nakes_pustu", FacilityID: u.ID}

	k, err := s.DaftarKunjunganJejaring(u, desa, "P-0002", titik[0].ID, "Bd. Pustu Contoh", "UMUM", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if k.TitikLayanan != titik[0].ID || k.PoliKode != "PUSTU" || k.Nakes != "Bd. Pustu Contoh" || k.Bayar.Status != "TANPA_RETRIBUSI" {
		t.Errorf("kunjungan = %+v", k)
	}
	if _, err := s.DaftarKunjunganJejaring(u, desa, "P-0002", titik[0].ID, "Bd. Pustu Contoh", "UMUM", oleh); !errors.Is(err, loket.ErrSudahTerdaftar) {
		t.Errorf("daftar ganda = %v, want ErrSudahTerdaftar", err)
	}
	if _, err := s.DaftarKunjunganJejaring(u, desa, "P-0003", titik[0].ID, "Bd. Pustu Contoh", "BPJS", oleh); !errors.Is(err, loket.ErrBPJSTidakAktif) {
		t.Errorf("BPJS nonaktif = %v", err)
	}
	if _, err := s.DaftarKunjunganJejaring(u, desa, "P-0001", "upk-6203011006-01", "Bd. Pustu Contoh", "UMUM", oleh); !errors.Is(err, loket.ErrTitikLuarDesa) {
		t.Errorf("titik desa lain = %v, want ErrTitikLuarDesa", err)
	}
	lain := s.UnitByID("pkm-palingkau")
	if _, err := s.DaftarKunjunganJejaring(lain, desa, "P-0001", titik[0].ID, "Bd. Pustu Contoh", "UMUM", oleh); !errors.Is(err, loket.ErrDesaLuarUnit) {
		t.Errorf("desa di luar wilayah kerja = %v, want ErrDesaLuarUnit", err)
	}

	for _, b := range s.HariIni(u, "") {
		if b.K.ID == k.ID {
			t.Error("kunjungan Pustu tidak boleh tampil di antrean gedung Puskesmas")
		}
	}
	if got := s.JejaringHariIni(u, desa); len(got) != 1 || got[0].K.ID != k.ID {
		t.Errorf("JejaringHariIni = %d baris", len(got))
	}
	if got := s.JejaringHariIni(u, "62.03.09.2001"); len(got) != 0 {
		t.Error("kunjungan desa lain tidak boleh tampil")
	}
	ada := false
	for _, b := range s.KunjunganPeriode(u, now.Add(-time.Hour), now.Add(time.Hour)) {
		ada = ada || b.K.ID == k.ID
	}
	if !ada {
		t.Error("kunjungan Pustu harus terhitung dalam kunjungan periode unit (laporan)")
	}
	if _, err := s.DaftarKunjungan(u, "P-0001", "PUSTU", "", "UMUM", "Sakit", oleh); err == nil {
		t.Error("Loket tidak boleh mendaftarkan layanan Pustu")
	}
	for _, p := range s.PoliUntuk(u) {
		if p.Jejaring {
			t.Error("poli Pustu tidak boleh muncul di pilihan poli Loket")
		}
	}
}
