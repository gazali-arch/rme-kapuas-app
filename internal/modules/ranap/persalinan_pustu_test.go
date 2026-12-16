package ranap_test

import (
	"context"
	"errors"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Persalinan di titik layanan Pustu/UPKDK: dibuka dari kunjungan KIA dan KB, memakai formulir PONED tanpa tempat tidur,
// tidak terhitung rawat inap, dan hanya dapat dibuka nakes Pustu di desa penugasannya.
func TestPersalinanPustu(t *testing.T) {
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	s := ranap.NewStore(rajal.NewStore(lk, cat), master(t))
	ctx, oleh := context.Background(), audit.Sebagai("nakes_pustu")
	u := lk.UnitByID("pkm-mantangai")
	const desa = "62.03.09.2005"
	titik := lk.TitikDesa(desa)[0].ID
	pustu := func(pid, layanan string) loket.Kunjungan {
		t.Helper()
		k, err := lk.DaftarLayananJejaring(u, desa, pid, titik, "Bd. Pustu", "UMUM", layanan, oleh)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}

	// Hanya dari layanan KIA dan KB di titik layanan.
	if _, err := s.MasukPustu(ctx, u, pustu("P-0009", loket.LayananPTM).ID, "Bd. Pustu", oleh); !errors.Is(err, ranap.ErrBukanKIAKB) {
		t.Errorf("dari layanan PTM = %v, want ErrBukanKIAKB", err)
	}
	gedung, err := lk.DaftarKunjungan(u, "P-0005", "UGD", "Bd. Jaga Contoh", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.MasukPustu(ctx, u, gedung.ID, "Bd. Pustu", oleh); !errors.Is(err, ranap.ErrBukanPustu) {
		t.Errorf("dari kunjungan gedung = %v, want ErrBukanPustu", err)
	}

	k := pustu("P-0001", loket.LayananKIAKB)
	if _, err := s.MasukPustu(ctx, u, k.ID, "", oleh); !errors.Is(err, ranap.ErrWajib) {
		t.Errorf("tanpa nama = %v", err)
	}
	r, err := s.MasukPustu(ctx, u, k.ID, "Bd. Pustu", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Kebidanan || r.TitikLayanan != titik || r.Bed != "" || r.Unit != u.ID || r.AsalVID != k.ID {
		t.Fatalf("rawat = %+v", r)
	}
	if _, err := s.MasukPustu(ctx, u, k.ID, "Bd. Pustu", oleh); !errors.Is(err, ranap.ErrSudahMasuk) {
		t.Errorf("buka ganda = %v", err)
	}
	if id, ada := s.DariKunjungan(k.ID); !ada || id != r.ID {
		t.Errorf("DariKunjungan = %q %v", id, ada)
	}

	// Bukan rawat inap: tidak ada di papan tempat tidur dan di rekap rawat inap.
	if len(s.Aktif(u.ID)) != 0 || len(s.BedTerisi(u.ID)) != 0 || len(s.Periode(u.ID, lk.Now().Add(-time.Hour), lk.Now().Add(time.Hour))) != 0 {
		t.Error("persalinan di Pustu tidak boleh terhitung rawat inap")
	}
	if len(s.Daftar(u.ID, nil)) != 1 {
		t.Error("persalinan di Pustu tetap harus terdaftar untuk laporan kelahiran dan SKL")
	}

	// Formulir PONED yang sama dapat dipakai; daftar periksa klaim tidak menuntut resume pulang.
	lahir := lk.Now().Add(-2 * time.Hour).In(loket.WIB)
	if err := s.TambahBayi(ctx, r.ID, u.ID, ranap.IsianBayi{Lahir: lahir.Format(ranap.FormatWaktu), JK: "L", Jenis: "TUNGGAL", AnakKe: "1", Gestasi: "39", BB: "3100", PB: "49", LK: "34", Keadaan: "HIDUP"}, "Bd. Pustu", oleh); err != nil {
		t.Fatal(err)
	}
	x, _ := s.Get(r.ID)
	for _, y := range s.KelengkapanKlaim(x) {
		if y.Nama == "Resume pulang ditandatangani" {
			t.Error("daftar periksa persalinan Pustu tidak boleh menuntut resume pulang")
		}
	}

	// Akses: nakes Pustu di desa penugasan boleh; desa lain, dan peran tanpa izin, tidak.
	sesi := func(peran, desaSesi string) auth.Session {
		return auth.Session{Aktif: auth.Penugasan{Peran: peran, FacilityID: u.ID, Desa: desaSesi}}
	}
	if !s.BolehAkses(sesi("nakes_pustu", desa), x) {
		t.Error("nakes Pustu di desa penugasan harus boleh")
	}
	if s.BolehAkses(sesi("nakes_pustu", "62.03.09.2001"), x) || s.BolehAkses(sesi("nakes_pustu", ""), x) {
		t.Error("nakes Pustu desa lain atau tanpa desa tidak boleh")
	}
	if !s.BolehAkses(sesi("bidan", ""), x) {
		t.Error("bidan rawat inap Puskesmas boleh membuka catatan unitnya")
	}
	if s.BolehAkses(sesi("loket_kasir", ""), x) {
		t.Error("loket tidak boleh")
	}
	// Catatan rawat inap di gedung tidak dapat dibuka nakes Pustu.
	gedungRawat := ranap.Rawat{Unit: u.ID, Kebidanan: true}
	if s.BolehAkses(sesi("nakes_pustu", desa), gedungRawat) {
		t.Error("nakes Pustu tidak boleh membuka rawat inap di gedung")
	}
}
