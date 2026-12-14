package kinerja

import (
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestAgregasiMemisahkanPemeriksaDanRentangBulan(t *testing.T) {
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	rj := rajal.NewStore(lk, cat)
	unit := lk.UnitByID("pkm-mantangai")
	now := time.Date(2026, time.December, 15, 10, 0, 0, 0, loket.WIB)
	lk.Now = func() time.Time { return now }
	rj.Nowf = lk.Now

	olehLoket := audit.Pelaku{UserID: "loket-1", Peran: "loket_kasir", FacilityID: unit.ID}
	buat := func(pasien, poli, nakes, jenis string) string {
		k, err := lk.DaftarKunjungan(unit, pasien, poli, nakes, "UMUM", jenis, olehLoket)
		if err != nil {
			t.Fatal(err)
		}
		if err := lk.UbahStatus(k.ID, "DIPERIKSA", olehLoket); err != nil {
			t.Fatal(err)
		}
		return k.ID
	}
	a := buat("P-0008", "UMUM", "dr. Contoh A", "Sakit")
	b := buat("P-0007", "SEHAT", "Ns. Contoh E", "Sehat")
	c := buat("P-0006", "SEHAT", "Ns. Contoh E", "CKG")

	ttdA := &rajal.TandaTangan{UserID: "dokter-a", Nama: "Dokter A", Peran: "dokter", Unit: unit.ID}
	ttdB := &rajal.TandaTangan{UserID: "dokter-b", Nama: "Dokter B", Peran: "dokter", Unit: unit.ID}
	if err := rj.SelesaiTTD(a, nil, audit.Pelaku{UserID: "dokter-a", Peran: "dokter"}, ttdA); err != nil {
		t.Fatal(err)
	}
	if err := rj.SelesaiTTD(b, nil, audit.Pelaku{UserID: "dokter-b", Peran: "dokter"}, ttdB); err != nil {
		t.Fatal(err)
	}
	if err := rj.SelesaiTTD(c, nil, audit.Pelaku{UserID: "dokter-a", Peran: "dokter"}, ttdA); err != nil {
		t.Fatal(err)
	}

	awal := time.Date(2026, time.December, 1, 0, 0, 0, 0, loket.WIB)
	akhir := awal.AddDate(0, 1, 0)
	gotA := Agregasi(rj, nil, nil, unit, "dokter-a", awal, akhir)
	if len(gotA.Harian) != 1 || gotA.Harian[0].Sakit != 1 || gotA.Harian[0].Sehat != 0 || gotA.Harian[0].CKG != 1 {
		t.Errorf("rekap dokter A = %+v", gotA.Harian)
	}
	gotB := Agregasi(rj, nil, nil, unit, "dokter-b", awal, akhir)
	if len(gotB.Harian) != 1 || gotB.Harian[0].Sehat != 1 {
		t.Errorf("rekap dokter B = %+v", gotB.Harian)
	}

	now = time.Date(2026, time.November, 20, 10, 0, 0, 0, loket.WIB)
	lk.Now = func() time.Time { return now }
	rj.Nowf = lk.Now
	luar := buat("P-0005", "UMUM", "dr. Contoh A", "Sakit")
	if err := rj.SelesaiTTD(luar, nil, audit.Pelaku{UserID: "dokter-a", Peran: "dokter"}, ttdA); err != nil {
		t.Fatal(err)
	}
	gotA = Agregasi(rj, nil, nil, unit, "dokter-a", awal, akhir)
	if gotA.Harian[0].Sakit != 1 {
		t.Errorf("kunjungan luar bulan ikut dihitung: %+v", gotA.Harian)
	}

	// Pemeriksaan tidak selesai tidak dihitung.
	now = time.Date(2026, time.December, 16, 10, 0, 0, 0, loket.WIB)
	lk.Now = func() time.Time { return now }
	rj.Nowf = lk.Now
	draf := buat("P-0004", "UMUM", "dr. Contoh A", "Sakit")
	_ = draf
	gotA = Agregasi(rj, nil, nil, unit, "dokter-a", awal, akhir)
	if gotA.Harian[0].Sakit != 1 {
		t.Errorf("pemeriksaan belum selesai ikut dihitung: %+v", gotA.Harian)
	}
}

// Layanan UGD, Rawat Inap, dan PONED masuk ke rekap; butir di luar bulan atau tanpa jenis diabaikan.
func TestAgregasiLengkapTambahanRanap(t *testing.T) {
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	rj := rajal.NewStore(lk, cat)
	unit := lk.UnitByID("pkm-mantangai")
	awal := time.Date(2026, time.December, 1, 0, 0, 0, 0, loket.WIB)
	akhir := awal.AddDate(0, 1, 0)
	tambahan := []Butir{
		{Waktu: awal.Add(10 * time.Hour), Jenis: "Triase UGD"},
		{Waktu: awal.Add(11 * time.Hour), Jenis: "Triase UGD"},
		{Waktu: awal.Add(30 * time.Hour), Jenis: "Surat Keterangan Lahir"},
		{Waktu: awal.Add(-time.Hour), Jenis: "Triase UGD"},
		{Waktu: akhir, Jenis: "Triase UGD"},
		{Waktu: awal.Add(time.Hour), Jenis: ""},
	}
	got := AgregasiLengkap(rj, nil, nil, unit, "bidan-a", awal, akhir, tambahan)
	jumlah := map[string]int{}
	for _, b := range got.Ringkas {
		jumlah[b.Jenis] = b.Jumlah
	}
	if jumlah["Triase UGD"] != 2 || jumlah["Surat Keterangan Lahir"] != 1 || len(jumlah) != 2 {
		t.Errorf("ringkasan = %+v", got.Ringkas)
	}
	if len(got.Harian) != 2 || got.Harian[0].Ranap != 2 || got.Harian[1].Ranap != 1 {
		t.Errorf("harian = %+v", got.Harian)
	}
}

func TestValidAwalBulanDuaBelasBulan(t *testing.T) {
	now := time.Date(2026, time.December, 15, 10, 0, 0, 0, loket.WIB)
	if _, ok := ValidAwalBulan(now, "2026-01"); !ok {
		t.Error("bulan ke-12 ke belakang harus boleh")
	}
	if _, ok := ValidAwalBulan(now, "2025-12"); ok {
		t.Error("bulan ke-13 ke belakang tidak boleh")
	}
	if _, ok := ValidAwalBulan(now, "2027-01"); ok {
		t.Error("bulan depan tidak boleh")
	}
}
