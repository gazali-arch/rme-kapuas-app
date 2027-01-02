package apotek_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// TestBatasReturWIB: jendela pengajuan dievaluasi menurut tanggal kalender WIB, bukan UTC dan bukan 7x24 jam.
func TestBatasReturWIB(t *testing.T) {
	wib := func(y int, m time.Month, d, h, mi, s int) time.Time {
		return time.Date(y, m, d, h, mi, s, 0, loket.WIB)
	}
	pulang := wib(2026, 3, 9, 23, 30, 0)
	batas := apotek.BatasRetur(pulang)
	if want := wib(2026, 3, 17, 0, 0, 0); !batas.Equal(want) {
		t.Fatalf("BatasRetur = %v, want %v (pulang 9 Mar, pengajuan terakhir 16 Mar 23.59.59 WIB)", batas, want)
	}
	// Pulang tepat awal hari dan akhir hari menghasilkan batas yang sama.
	if b := apotek.BatasRetur(wib(2026, 3, 9, 0, 0, 0)); !b.Equal(batas) {
		t.Errorf("pulang 00.00 WIB = %v, want %v", b, batas)
	}
	// 17.30 UTC tanggal 9 adalah 00.30 WIB tanggal 10: tanggal pulang menurut WIB adalah 10.
	utc := time.Date(2026, 3, 9, 17, 30, 0, 0, time.UTC)
	if b, want := apotek.BatasRetur(utc), wib(2026, 3, 18, 0, 0, 0); !b.Equal(want) {
		t.Errorf("pulang 17.30 UTC = %v, want %v (tanggal WIB 10 Mar)", b, want)
	}
	r := ranap.Rawat{Pulang: &ranap.Pulang{Waktu: pulang}}
	for _, c := range []struct {
		now  time.Time
		want bool
	}{
		{wib(2026, 3, 9, 23, 31, 0), true},
		{wib(2026, 3, 16, 23, 59, 59), true},
		{wib(2026, 3, 17, 0, 0, 0), false},
		{wib(2026, 3, 20, 10, 0, 0), false},
		{time.Date(2026, 3, 16, 16, 59, 59, 0, time.UTC), true}, // 23.59.59 WIB
		{time.Date(2026, 3, 16, 17, 0, 0, 0, time.UTC), false},  // 00.00 WIB 17 Mar
	} {
		if got := apotek.JendelaReturTerbuka(r, c.now); got != c.want {
			t.Errorf("JendelaReturTerbuka(%v) = %v, want %v", c.now, got, c.want)
		}
	}
	if !apotek.JendelaReturTerbuka(ranap.Rawat{}, wib(2030, 1, 1, 0, 0, 0)) {
		t.Error("pasien masih dirawat: jendela retur selalu terbuka")
	}
}

// TestReturNonaktifTanpaDatabase: mode lokal tanpa database menolak semua langkah retur dengan pesan jelas, tanpa panik, dan
// tidak menyimpan apa pun di memori. Pembacaan masukan tagihan tetap kosong tanpa galat.
func TestReturNonaktifTanpaDatabase(t *testing.T) {
	s := store(t)
	ctx := context.Background()
	perawat := audit.Pelaku{UserID: "u-1", Peran: "perawat", FacilityID: "pkm-mantangai"}
	apt := audit.Pelaku{UserID: "u-2", Peran: apotek.PeranApotek, FacilityID: "pkm-mantangai"}
	if s.ReturAktif() {
		t.Fatal("ReturAktif tanpa database harus false")
	}
	if _, err := s.AjukanRetur(ctx, apotek.IsianRetur{RawatID: "R-1", PermintaanID: "O1"}, "Prw", perawat); !errors.Is(err, apotek.ErrReturNonaktif) {
		t.Errorf("AjukanRetur = %v, want ErrReturNonaktif", err)
	}
	if _, err := s.TerimaRetur(ctx, 1, []apotek.IsianTerima{{StokID: 1, Jumlah: 1, Kondisi: apotek.KondisiLayak}}, "", "Apt", apt); !errors.Is(err, apotek.ErrReturNonaktif) {
		t.Errorf("TerimaRetur = %v, want ErrReturNonaktif", err)
	}
	if _, err := s.TolakRetur(ctx, 1, "tidak dibawa", "Apt", apt); !errors.Is(err, apotek.ErrReturNonaktif) {
		t.Errorf("TolakRetur = %v, want ErrReturNonaktif", err)
	}
	if _, err := s.BatalkanRetur(ctx, 1, "Prw", perawat); !errors.Is(err, apotek.ErrReturNonaktif) {
		t.Errorf("BatalkanRetur = %v, want ErrReturNonaktif", err)
	}
	if _, err := s.ReturMenunggu(ctx, "pkm-mantangai"); !errors.Is(err, apotek.ErrReturNonaktif) {
		t.Errorf("ReturMenunggu = %v, want ErrReturNonaktif", err)
	}
	if _, err := s.JatahRetur(ctx, "pkm-mantangai", "R-1", "O1"); !errors.Is(err, apotek.ErrReturNonaktif) {
		t.Errorf("JatahRetur = %v, want ErrReturNonaktif", err)
	}
	if l, err := s.ReturLayakRawat(ctx, "pkm-mantangai", "R-1"); err != nil || len(l) != 0 {
		t.Errorf("ReturLayakRawat tanpa database = %v, %v; want kosong tanpa galat", l, err)
	}
}

// TestHitungLPLPOReturLintasBulan: penyerahan akhir Januari (-10) dan retur layak awal Februari (+4) membuat rumus seimbang di
// kedua bulan: stok awal Februari sama dengan sisa Januari, dan pemakaian Februari (bersih) bernilai -4 tanpa merusak sisa.
func TestHitungLPLPOReturLintasBulan(t *testing.T) {
	p := apotek.ParameterLPLPO{WaktuTunggu: 1, PengamanPersen: 10}
	const sekarang = 114 // 100 masuk Jan, -10 serah 31 Jan, +4 retur 2 Feb, +20 masuk 5 Feb
	jan := apotek.HitungLPLPO(map[string]int{"K": sekarang}, map[string]string{"K": "Obat"},
		[]apotek.RekapMutasi{{KFA: "K", Nama: "Obat", Masuk: 100, KeluarResep: -10, Sesudah: 4 + 20}}, p)
	feb := apotek.HitungLPLPO(map[string]int{"K": sekarang}, map[string]string{"K": "Obat"},
		[]apotek.RekapMutasi{{KFA: "K", Nama: "Obat", Masuk: 20, MasukRetur: 4}}, p)
	if len(jan) != 1 || len(feb) != 1 {
		t.Fatalf("baris = %d dan %d, want 1 dan 1", len(jan), len(feb))
	}
	j, f := jan[0], feb[0]
	if j.Awal != 0 || j.Terima != 100 || j.Pakai != 10 || j.Sisa != 90 {
		t.Errorf("Januari = %+v, want awal 0, terima 100, pakai 10, sisa 90", j)
	}
	if f.Awal != j.Sisa {
		t.Errorf("stok awal Februari %d != sisa Januari %d", f.Awal, j.Sisa)
	}
	if f.Pakai != -4 || f.Terima != 20 || f.Sisa != 114 {
		t.Errorf("Februari = %+v, want pakai -4, terima 20, sisa 114", f)
	}
	for nama, b := range map[string]apotek.BarisLPLPO{"Januari": j, "Februari": f} {
		if got := b.Awal + b.Terima - b.Pakai - b.Rusak + b.Koreksi; got != b.Sisa {
			t.Errorf("%s: awal+terima-pakai-rusak+koreksi = %d != sisa %d", nama, got, b.Sisa)
		}
	}
	if f.Optimum != 0 || f.Permintaan != 0 {
		t.Errorf("pemakaian negatif tidak boleh membuat optimum negatif: %+v", f)
	}
}
