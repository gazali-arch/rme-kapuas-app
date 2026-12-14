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

	k, err := s.DaftarKunjunganJejaring(u, desa, "P-0002", titik[0].ID, "Bd. Pustu Contoh", "UMUM", "Sakit", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if k.TitikLayanan != titik[0].ID || k.PoliKode != "PUSTU" || k.Nakes != "Bd. Pustu Contoh" || k.Bayar.Status != "BELUM" || k.Bayar.Total != 10000 {
		t.Errorf("kunjungan = %+v", k)
	}
	if _, err := s.DaftarKunjunganJejaring(u, desa, "P-0002", titik[0].ID, "Bd. Pustu Contoh", "UMUM", "Sakit", oleh); !errors.Is(err, loket.ErrSudahTerdaftar) {
		t.Errorf("daftar ganda = %v, want ErrSudahTerdaftar", err)
	}
	if _, err := s.DaftarKunjunganJejaring(u, desa, "P-0003", titik[0].ID, "Bd. Pustu Contoh", "BPJS", "Sakit", oleh); !errors.Is(err, loket.ErrBPJSTidakAktif) {
		t.Errorf("BPJS nonaktif = %v", err)
	}
	if _, err := s.DaftarKunjunganJejaring(u, desa, "P-0001", "upk-6203011006-01", "Bd. Pustu Contoh", "UMUM", "Sakit", oleh); !errors.Is(err, loket.ErrTitikLuarDesa) {
		t.Errorf("titik desa lain = %v, want ErrTitikLuarDesa", err)
	}
	lain := s.UnitByID("pkm-palingkau")
	if _, err := s.DaftarKunjunganJejaring(lain, desa, "P-0001", titik[0].ID, "Bd. Pustu Contoh", "UMUM", "Sakit", oleh); !errors.Is(err, loket.ErrDesaLuarUnit) {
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

// Retribusi Pustu: dipungut nakes Pustu, disetor ke Puskesmas, lalu diterima kasir (serah terima dua langkah).
func TestRetribusiDanSetoranPustu(t *testing.T) {
	s := newStore(t)
	now := hari(0, 9, 0)
	s.Now = func() time.Time { return now }
	u := s.UnitByID("pkm-mantangai")
	const desa = "62.03.09.2005"
	titik := s.TitikDesa(desa)
	oleh := audit.Pelaku{UserID: "pustu-1", Peran: "nakes_pustu", FacilityID: u.ID}
	k, err := s.DaftarKunjunganJejaring(u, desa, "P-0002", titik[0].ID, "Bd. Pustu Contoh", "UMUM", "Sakit", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.BayarJejaring(u, "62.03.09.2001", k.ID, "Bd. Pustu Contoh", oleh); !errors.Is(err, loket.ErrBukanPustu) {
		t.Errorf("bayar dari desa lain = %v, want ErrBukanPustu", err)
	}
	if _, err := s.SetorPustu(u, desa, "Bd. Pustu Contoh", oleh); !errors.Is(err, loket.ErrTanpaSetoran) {
		t.Errorf("setor tanpa retribusi = %v", err)
	}
	if err := s.BayarJejaring(u, desa, k.ID, "Bd. Pustu Contoh", oleh); err != nil {
		t.Fatal(err)
	}
	b, _ := s.KunjunganByID(k.ID)
	if b.K.Bayar.Status != "LUNAS" || b.K.Bayar.NoKuitansi == "" || b.K.Bayar.DipungutDi != titik[0].ID {
		t.Fatalf("pembayaran = %+v", b.K.Bayar)
	}
	r := s.RetribusiPustu(u, desa)
	if len(r.BelumDisetor) != 1 || r.TotalBelum != 10000 {
		t.Errorf("belum disetor = %d Rp%d", len(r.BelumDisetor), r.TotalBelum)
	}
	if got := s.Rekap(u, now).TotalLunas; got != 10000 {
		t.Errorf("rekap harian Puskesmas harus memuat retribusi Pustu, dapat %d", got)
	}
	no, err := s.SetorPustu(u, desa, "Bd. Pustu Contoh", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.BatalkanKuitansi(u, k.ID, "salah input pembayaran", oleh); err == nil {
		t.Error("kuitansi yang sudah disetor tidak boleh dibatalkan")
	}
	r = s.RetribusiPustu(u, "")
	if len(r.BelumDisetor) != 0 || len(r.Menunggu) != 1 || r.Menunggu[0].No != no || r.Menunggu[0].Total != 10000 || r.Menunggu[0].DiterimaOleh != "" {
		t.Errorf("setoran = %+v", r.Menunggu)
	}
	kasir := audit.Pelaku{UserID: "kasir", Peran: "loket_kasir", FacilityID: u.ID}
	if err := s.TerimaSetoranPustu(u, no, "Petugas Kasir", kasir); err != nil {
		t.Fatal(err)
	}
	if err := s.TerimaSetoranPustu(u, no, "Petugas Kasir", kasir); !errors.Is(err, loket.ErrSetoranTakAda) {
		t.Errorf("terima dua kali = %v", err)
	}
	if r := s.RetribusiPustu(u, desa); r.Menunggu[0].DiterimaOleh != "Petugas Kasir" {
		t.Errorf("setoran belum tercatat diterima: %+v", r.Menunggu)
	}
}

// Kunjungan sehat dan CKG di Pustu: tanpa retribusi; jenis lain ditolak; satu pasien boleh sakit dan sehat di hari sama.
func TestKunjunganSehatPustu(t *testing.T) {
	s := newStore(t)
	now := hari(0, 9, 0)
	s.Now = func() time.Time { return now }
	u := s.UnitByID("pkm-mantangai")
	const desa = "62.03.09.2005"
	titik := s.TitikDesa(desa)
	oleh := audit.Pelaku{UserID: "pustu-1", Peran: "nakes_pustu", FacilityID: u.ID}
	k, err := s.DaftarKunjunganJejaring(u, desa, "P-0001", titik[0].ID, "Bd. Pustu", "UMUM", "Sehat", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if k.Jenis != "Sehat" || k.Bayar.Status != "TANPA_RETRIBUSI" || k.Bayar.Total != 0 {
		t.Errorf("kunjungan sehat = %+v", k)
	}
	if _, err := s.DaftarKunjunganJejaring(u, desa, "P-0001", titik[0].ID, "Bd. Pustu", "UMUM", "Sakit", oleh); err != nil {
		t.Errorf("pasien yang sama boleh berkunjung sakit di hari yang sama: %v", err)
	}
	if _, err := s.DaftarKunjunganJejaring(u, desa, "P-0001", titik[0].ID, "Bd. Pustu", "UMUM", "Lainnya", oleh); !errors.Is(err, loket.ErrJenisJejaring) {
		t.Errorf("jenis Lainnya = %v, want ErrJenisJejaring", err)
	}
}

// Rekap per titik layanan: titik tanpa kunjungan tetap tercantum (nol), kunjungan batal tidak dihitung.
func TestRekapJejaring(t *testing.T) {
	s := newStore(t)
	now := hari(0, 9, 0)
	s.Now = func() time.Time { return now }
	u := s.UnitByID("pkm-mantangai")
	const desa = "62.03.09.2005"
	titik := s.TitikDesa(desa)
	oleh := audit.Pelaku{UserID: "pustu-1", Peran: "nakes_pustu", FacilityID: u.ID}
	k, err := s.DaftarKunjunganJejaring(u, desa, "P-0002", titik[0].ID, "Bd. Pustu", "UMUM", "Sakit", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DaftarKunjunganJejaring(u, desa, "P-0001", titik[0].ID, "Bd. Pustu", "BPJS", "Sehat", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.BayarJejaring(u, desa, k.ID, "Bd. Pustu", oleh); err != nil {
		t.Fatal(err)
	}
	r := s.RekapJejaring(u, desa, now.Add(-time.Hour), now.Add(time.Hour))
	if len(r) != len(titik) {
		t.Fatalf("rekap %d baris, want %d (semua titik desa, termasuk yang nol)", len(r), len(titik))
	}
	var x loket.BarisJejaring
	for _, b := range r {
		if b.Titik.ID == titik[0].ID {
			x = b
		} else if b.Total() != 0 {
			t.Errorf("titik %s seharusnya nol", b.Titik.Nama)
		}
	}
	if x.Sakit != 1 || x.Sehat != 1 || x.Umum != 1 || x.BPJS != 1 || x.Retribusi != 10000 || x.Disetorkan != 0 {
		t.Errorf("rekap titik = %+v", x)
	}
	semua := s.RekapJejaring(u, "", now.Add(-time.Hour), now.Add(time.Hour))
	if len(semua) <= len(titik) {
		t.Errorf("rekap seluruh wilayah kerja harus memuat titik desa lain, dapat %d", len(semua))
	}
}
