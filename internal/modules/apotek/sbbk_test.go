package apotek_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func jumlahObat(s *apotek.Store, unit, kfa string) int {
	n := 0
	for _, b := range s.Stok(unit) {
		if b.KFA == kfa {
			n += b.Jumlah
		}
	}
	return n
}

// TestSBBKPindahStokFEFO: stok GFK dipotong FEFO (batch ED terdekat dulu, batch kedaluwarsa tidak dipakai) dan stok
// Apotek Puskesmas tujuan bertambah sebesar yang sama. Nomor berurut per tahun.
func TestSBBKPindahStokFEFO(t *testing.T) {
	s := store(t)
	ctx, oleh := context.Background(), audit.Sebagai("gfk")
	jam := time.Date(2026, 12, 10, 9, 0, 0, 0, loket.WIB)
	s.Now = func() time.Time { return jam }
	const kfa, tujuan = "92004604", "pkm-mantangai"
	if _, err := s.Terima(ctx, apotek.PenerimaanStok{Unit: apotek.UnitGFK, KFA: kfa, Nama: "Obat Uji", Batch: "G1", ED: jam.AddDate(0, 3, 0), Jumlah: 100, Sumber: "Pengadaan BLUD", OlehNama: "G"}, oleh); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Terima(ctx, apotek.PenerimaanStok{Unit: apotek.UnitGFK, KFA: kfa, Nama: "Obat Uji", Batch: "G2", ED: jam.AddDate(1, 0, 0), Jumlah: 100, Sumber: "Pengadaan BLUD", OlehNama: "G"}, oleh); err != nil {
		t.Fatal(err)
	}
	awalGFK, awalPkm := jumlahObat(s, apotek.UnitGFK, kfa), jumlahObat(s, tujuan, kfa)

	sb, err := s.KirimSBBK(ctx, apotek.PermintaanSBBK{Asal: apotek.UnitGFK, Tujuan: tujuan, Jumlah: map[string]int{kfa: 150}, OlehNama: "Petugas GFK"}, oleh)
	if err != nil {
		t.Fatalf("KirimSBBK: %v", err)
	}
	if sb.Nomor != "SBBK/GFK/2026/0001" || sb.Total() != 150 {
		t.Errorf("SBBK = %+v", sb)
	}
	// FEFO: G1 (ED 3 bulan) habis 100 dulu, sisa 50 dari G2 (ED 1 tahun).
	if len(sb.Item) != 2 || sb.Item[0].Batch != "G1" || sb.Item[0].Jumlah != 100 || sb.Item[1].Batch != "G2" || sb.Item[1].Jumlah != 50 {
		t.Errorf("item SBBK = %+v, want G1:100 lalu G2:50", sb.Item)
	}
	if got := jumlahObat(s, apotek.UnitGFK, kfa); got != awalGFK-150 {
		t.Errorf("stok GFK = %d, want %d", got, awalGFK-150)
	}
	if got := jumlahObat(s, tujuan, kfa); got != awalPkm+150 {
		t.Errorf("stok Puskesmas = %d, want %d", got, awalPkm+150)
	}
	sb2, err := s.KirimSBBK(ctx, apotek.PermintaanSBBK{Asal: apotek.UnitGFK, Tujuan: "pkm-palingkau", Jumlah: map[string]int{kfa: 1}, OlehNama: "G"}, oleh)
	if err != nil || sb2.Nomor != "SBBK/GFK/2026/0002" {
		t.Errorf("SBBK kedua = %+v %v", sb2, err)
	}
	if got, ok := s.SBBKByNomor(sb.Nomor); !ok || got.Tujuan != tujuan {
		t.Error("SBBK harus dapat dibuka menurut nomornya")
	}
	if n := len(s.SBBKTerbaru(tujuan, 10)); n != 1 {
		t.Errorf("SBBK ke %s = %d, want 1", tujuan, n)
	}
}

// TestSBBKBatasDanGalat: validasi tujuan dan jumlah (di bawah, tepat di, dan di atas batas); stok kurang tidak
// mengubah apa pun; batch kedaluwarsa tidak dikirim.
func TestSBBKBatasDanGalat(t *testing.T) {
	s := store(t)
	ctx, oleh := context.Background(), audit.Sebagai("gfk")
	jam := time.Date(2026, 12, 10, 9, 0, 0, 0, loket.WIB)
	s.Now = func() time.Time { return jam }
	const kfa, tujuan = "92004604", "pkm-mantangai"
	if _, err := s.Terima(ctx, apotek.PenerimaanStok{Unit: apotek.UnitGFK, KFA: kfa, Nama: "Obat Uji", Batch: "B1", ED: jam.AddDate(1, 0, 0), Jumlah: 100_000, Sumber: "Pengadaan BLUD", OlehNama: "G"}, oleh); err != nil {
		t.Fatal(err)
	}
	kirim := func(tj string, n int) error {
		_, err := s.KirimSBBK(ctx, apotek.PermintaanSBBK{Asal: apotek.UnitGFK, Tujuan: tj, Jumlah: map[string]int{kfa: n}, OlehNama: "G"}, oleh)
		if err != nil {
			return fmt.Errorf("kirim SBBK: %w", err)
		}
		return nil
	}
	if err := kirim("", 1); !errors.Is(err, apotek.ErrSBBKTujuan) {
		t.Errorf("tujuan kosong = %v", err)
	}
	if err := kirim("pkm-tidak-ada", 1); !errors.Is(err, apotek.ErrSBBKTujuan) {
		t.Errorf("tujuan tak dikenal = %v", err)
	}
	if err := kirim(apotek.UnitGFK, 1); !errors.Is(err, apotek.ErrSBBKTujuan) {
		t.Errorf("tujuan sama dengan asal = %v", err)
	}
	if err := kirim(tujuan, 0); !errors.Is(err, apotek.ErrSBBKKosong) {
		t.Errorf("jumlah 0 = %v", err)
	}
	if err := kirim(tujuan, -1); !errors.Is(err, apotek.ErrSBBKJumlah) {
		t.Errorf("jumlah -1 = %v", err)
	}
	if err := kirim(tujuan, 100_001); !errors.Is(err, apotek.ErrSBBKJumlah) {
		t.Errorf("jumlah 100001 = %v", err)
	}
	// Stok total GFK untuk obat ini lebih sedikit dari 100000 + contoh? Minta tepat di atas stok: ditolak tanpa perubahan.
	total := jumlahObat(s, apotek.UnitGFK, kfa)
	pkm := jumlahObat(s, tujuan, kfa)
	if total < 100_000 {
		if err := kirim(tujuan, total+1); !errors.Is(err, apotek.ErrSBBKStok) {
			t.Errorf("melebihi stok = %v", err)
		}
	} else if err := kirim(tujuan, 100_000); err != nil { // tepat batas atas jumlah per SBBK
		t.Errorf("jumlah 100000 = %v", err)
	}
	if err := kirim(tujuan, total+100_000); err == nil {
		t.Error("jumlah di atas stok harus ditolak")
	}
	if jumlahObat(s, apotek.UnitGFK, kfa) < total-100_000 || jumlahObat(s, tujuan, kfa) > pkm+100_000 {
		t.Error("penolakan tidak boleh mengubah stok")
	}
	// Batch kedaluwarsa tidak dikirim: geser waktu sampai semua batch kedaluwarsa.
	s.Now = func() time.Time { return jam.AddDate(10, 0, 0) }
	if err := kirim(tujuan, 1); !errors.Is(err, apotek.ErrSBBKStok) {
		t.Errorf("semua batch kedaluwarsa = %v, want ErrSBBKStok", err)
	}
}

// TestSBBKStokLPLPOPuskesmas: penerimaan lewat SBBK masuk ke kolom Terima LPLPO Puskesmas tujuan.
func TestSBBKMenjadiPenerimaanLPLPO(t *testing.T) {
	s := store(t)
	ctx, oleh := context.Background(), audit.Sebagai("gfk")
	jam := time.Date(2026, 12, 10, 9, 0, 0, 0, loket.WIB)
	s.Now = func() time.Time { return jam }
	const kfa, tujuan = "92004604", "pkm-mantangai"
	if _, err := s.Terima(ctx, apotek.PenerimaanStok{Unit: apotek.UnitGFK, KFA: kfa, Nama: "Obat Uji", Batch: "L1", ED: jam.AddDate(1, 0, 0), Jumlah: 500, Sumber: "Pengadaan BLUD", OlehNama: "G"}, oleh); err != nil {
		t.Fatal(err)
	}
	before, err := s.LPLPO(ctx, tujuan, jam)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.KirimSBBK(ctx, apotek.PermintaanSBBK{Asal: apotek.UnitGFK, Tujuan: tujuan, Jumlah: map[string]int{kfa: 40}, OlehNama: "G"}, oleh); err != nil {
		t.Fatal(err)
	}
	after, err := s.LPLPO(ctx, tujuan, jam)
	if err != nil {
		t.Fatal(err)
	}
	terima := func(l apotek.LPLPO) int {
		for _, b := range l.Baris {
			if b.KFA == kfa {
				return b.Terima
			}
		}
		return 0
	}
	if terima(after)-terima(before) != 40 {
		t.Errorf("Terima LPLPO naik %d, want 40", terima(after)-terima(before))
	}
}
