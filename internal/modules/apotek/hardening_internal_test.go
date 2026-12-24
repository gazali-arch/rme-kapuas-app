package apotek

import (
	"context"
	"errors"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// TestHardeningGFKInternal menguji jmlCek (GFK-16), KELUAR_SBBK pada LPLPO memori (GFK-18),
// dan penolakan ED berbeda saat Kirim/TerimaKiriman distribusi Pustu (GFK-20).
func TestHardeningGFKInternal(t *testing.T) {
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(rajal.NewStore(lk, cat))
	if s.Param, err = MuatParameterLPLPO(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	kfa := cat.KFAPaket()[0]
	ctx := context.Background()
	now := s.Now()
	const unit, desa, desa2 = "pkm-mantangai", "62.03.09.2005", "62.03.09.2006"
	oleh := audit.Pelaku{UserID: "u-apo", FacilityID: unit, Peran: "apoteker_unit"}

	// GFK-01: jenis koreksi asing wajib ditolak ErrJenisKoreksi.
	stok := s.Stok(unit)
	if len(stok) == 0 {
		t.Fatal("stok contoh kosong")
	}
	if err := s.Koreksi(ctx, unit, stok[0].ID, 1, "JENIS_PALSU", "uji jenis asing", "Apt", oleh); !errors.Is(err, ErrJenisKoreksi) {
		t.Errorf("Koreksi jenis asing = %v, want ErrJenisKoreksi", err)
	}

	// GFK-16: jmlCek menolak eksplisit nilai di luar ±1.000.000.
	if _, err := jmlCek(1_000_001); !errors.Is(err, ErrBatasJumlah) {
		t.Errorf("jmlCek(+1.000.001) = %v, want ErrBatasJumlah", err)
	}
	if _, err := jmlCek(-1_000_001); !errors.Is(err, ErrBatasJumlah) {
		t.Errorf("jmlCek(-1.000.001) = %v, want ErrBatasJumlah", err)
	}
	if v, err := jmlCek(1_000_000); err != nil || v != 1_000_000 {
		t.Errorf("jmlCek(1.000.000) = %d %v, want 1000000 nil", v, err)
	}

	// GFK-18: KELUAR_SBBK tidak boleh masuk kolom koreksi pada LPLPO mode memori.
	s.catatMutasi(Mutasi{Unit: unit, Waktu: now, KFA: kfa, Nama: "Uji", Batch: "B1", Jumlah: -25, Jenis: JenisKeluarSBBK, Oleh: "GFK"})
	s.catatMutasi(Mutasi{Unit: unit, Waktu: now, KFA: kfa, Nama: "Uji", Batch: "B1", Jumlah: -3, Jenis: JenisKoreksi, Oleh: "Apt"})
	l, err := s.LPLPO(ctx, unit, AwalBulan(now))
	if err != nil {
		t.Fatalf("LPLPO: %v", err)
	}
	ketemu := false
	for _, b := range l.Baris {
		if b.KFA == kfa {
			ketemu = true
			if b.Koreksi != -3 {
				t.Errorf("LPLPO memori Koreksi = %d, want -3 (KELUAR_SBBK tidak boleh ikut)", b.Koreksi)
			}
		}
	}
	if !ketemu {
		t.Fatal("baris obat KFA tidak ditemukan di LPLPO")
	}

	// GFK-20: Kirim dan TerimaKiriman menolak batch sama dengan ED berbeda di tujuan.
	var batchKirim *Batch
	for i := range s.stok[unit] {
		if s.stok[unit][i].Lokasi == LokasiApotek && !s.stok[unit][i].Kedaluwarsa(now) && s.stok[unit][i].Jumlah >= 5 {
			batchKirim = s.stok[unit][i]
			break
		}
	}
	if batchKirim == nil {
		t.Fatal("tidak ada batch layak kirim")
	}
	s.nextID++
	s.stok[unit] = append(s.stok[unit], &Batch{
		ID: s.nextID, Unit: unit, KFA: batchKirim.KFA, Nama: batchKirim.Nama, Batch: batchKirim.Batch,
		ED: batchKirim.ED.AddDate(0, 3, 0), Jumlah: 1, Lokasi: lokasiKirim(desa),
	})
	if _, err := s.Kirim(ctx, unit, desa, map[int64]int{batchKirim.ID: 2}, "Apt", oleh); !errors.Is(err, ErrEDBeda) {
		t.Errorf("Kirim ED beda di lokasiKirim = %v, want ErrEDBeda", err)
	}
	d, err := s.Kirim(ctx, unit, desa2, map[int64]int{batchKirim.ID: 2}, "Apt", oleh)
	if err != nil {
		t.Fatalf("Kirim sah ke desa2: %v", err)
	}
	s.nextID++
	s.stok[unit] = append(s.stok[unit], &Batch{
		ID: s.nextID, Unit: unit, KFA: batchKirim.KFA, Nama: batchKirim.Nama, Batch: batchKirim.Batch,
		ED: batchKirim.ED.AddDate(0, 6, 0), Jumlah: 1, Lokasi: LokasiDesa(desa2),
	})
	if err := s.TerimaKiriman(ctx, unit, desa2, d.ID, "Pustu", oleh); !errors.Is(err, ErrEDBeda) {
		t.Errorf("TerimaKiriman ED beda di LokasiDesa = %v, want ErrEDBeda", err)
	}
}
