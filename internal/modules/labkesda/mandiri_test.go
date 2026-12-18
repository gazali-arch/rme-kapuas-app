package labkesda

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestMuatTarifLabkesda(t *testing.T) {
	tarif, err := MuatTarif(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	if len(tarif) != 26 {
		t.Fatalf("jumlah pemeriksaan = %d, want 26 (daftar tarif Labkesda)", len(tarif))
	}
	oleh := map[string]TarifLab{}
	for _, x := range tarif {
		oleh[x.Kode] = x
	}
	if oleh["LK-01"].Uraian != "Glukosa" || oleh["LK-01"].Tarif != 15000 {
		t.Errorf("LK-01 = %+v", oleh["LK-01"])
	}
	if !oleh["LK-21"].Sensitif || oleh["LK-21"].Uraian != "HBsAg" {
		t.Errorf("HBsAg harus sensitif: %+v", oleh["LK-21"])
	}
	if !oleh["LK-25"].Sensitif || oleh["LK-25"].Tarif != 245000 {
		t.Errorf("NAPZA harus sensitif dan Rp245.000: %+v", oleh["LK-25"])
	}
	if oleh["LK-02"].Sensitif {
		t.Error("kolesterol tidak sensitif")
	}
}

// Alur pasien mandiri: daftar, wajib bayar sebelum sampel, hasil bebas, validasi, dan tidak bocor ke daftar Puskesmas.
func TestAlurPasienMandiri(t *testing.T) {
	b := siapkan(t)
	ctx := context.Background()
	oleh := audit.Pelaku{UserID: "u2", Peran: PeranLab, FacilityID: UnitLabkesda}
	pas, ok := b.lk.PasienByID("P-0001")
	if !ok {
		t.Fatal("pasien contoh tidak ada")
	}
	if _, err := b.s.Mandiri(ctx, pas, "", nil, "Loket", oleh); !errors.Is(err, ErrTesKosong) {
		t.Errorf("tanpa pemeriksaan: %v, want ErrTesKosong", err)
	}
	if _, err := b.s.Mandiri(ctx, pas, "", []string{"GDS"}, "Loket", oleh); !errors.Is(err, ErrTesTidak) {
		t.Errorf("kode di luar tarif Labkesda: %v, want ErrTesTidak", err)
	}
	sp, err := b.s.Mandiri(ctx, pas, "dr. Praktik Swasta", []string{"LK-21", "LK-01", "LK-01"}, "Loket", oleh)
	if err != nil {
		t.Fatalf("Mandiri: %v", err)
	}
	if !sp.Mandiri || sp.UnitAsal != UnitLabkesda || sp.VID != "" || sp.Tagihan != 40000 || len(sp.Tes) != 2 || sp.NoRM != pas.NoRM {
		t.Fatalf("spesimen mandiri = %+v", sp)
	}
	if _, err := b.s.Terima(ctx, sp.Kode, "Analis", oleh); !errors.Is(err, ErrBelumBayar) {
		t.Errorf("terima sebelum bayar: %v, want ErrBelumBayar", err)
	}
	if x, err := b.s.Bayar(ctx, sp.Kode, "Kasir", oleh); err != nil || x.Bayar == nil || x.Bayar.Jumlah != 40000 {
		t.Fatalf("Bayar: %v %+v", err, x.Bayar)
	}
	if _, err := b.s.Bayar(ctx, sp.Kode, "Kasir", oleh); !errors.Is(err, ErrSudahBayar) {
		t.Errorf("bayar dua kali: %v, want ErrSudahBayar", err)
	}
	if _, err := b.s.Terima(ctx, sp.Kode, "Analis", oleh); err != nil {
		t.Fatalf("Terima: %v", err)
	}
	if _, err := b.s.IsiHasil(ctx, sp.Kode, map[string]string{"LK-01": "95 mg/dL", "LK-21": strings.Repeat("x", 61)}, "", "Analis", oleh); !errors.Is(err, ErrHasilPanjang) {
		t.Errorf("hasil terlalu panjang: %v, want ErrHasilPanjang", err)
	}
	x, err := b.s.IsiHasil(ctx, sp.Kode, map[string]string{"LK-01": "95 mg/dL", "LK-21": "Non reaktif"}, "", "Analis", oleh)
	if err != nil || x.Status != StatusDiperiksa {
		t.Fatalf("IsiHasil: %v status=%s", err, x.Status)
	}
	if x, err = b.s.Validasi(ctx, sp.Kode, "PJ", oleh); err != nil || x.Status != StatusSelesai {
		t.Fatalf("Validasi: %v status=%s", err, x.Status)
	}
	// Daftar Puskesmas hanya memuat rujukannya sendiri.
	for _, r := range b.s.Daftar("pkm-mantangai") {
		if r.Mandiri {
			t.Errorf("spesimen mandiri %s muncul di daftar Puskesmas", r.Kode)
		}
	}
	// Bayar hanya untuk pasien mandiri.
	for _, r := range b.s.Daftar("pkm-mantangai") {
		if _, err := b.s.Bayar(ctx, r.Kode, "Kasir", oleh); !errors.Is(err, ErrBukanMandiri) {
			t.Errorf("bayar spesimen rujukan: %v, want ErrBukanMandiri", err)
		}
	}
}

// Halaman pasien mandiri hanya untuk petugas Labkesda dan menemukan pasien dari nomor RM.
func TestHalamanPasienMandiri(t *testing.T) {
	b := siapkan(t)
	pas, _ := b.lk.PasienByID("P-0001")
	lab := sesi(PeranLab, UnitLabkesda)
	code, body := b.get("/labkesda/mandiri?q="+pas.NoRM, lab)
	if code != http.StatusOK || !strings.Contains(body, pas.NoRM) || !strings.Contains(body, "Glukosa") {
		t.Fatalf("halaman mandiri = %d, harus memuat pasien dan daftar tarif", code)
	}
	if code, _ := b.get("/labkesda/mandiri/baru", lab); code != http.StatusOK {
		t.Errorf("formulir pasien baru = %d", code)
	}
	pkm := sesi(PeranLab, "pkm-mantangai")
	for _, path := range []string{"/labkesda/mandiri", "/labkesda/mandiri/baru"} {
		if code, _ := b.get(path, pkm); code != http.StatusForbidden {
			t.Errorf("analis Puskesmas membuka %s = %d, want 403", path, code)
		}
	}
}

// Kondisi spesimen dan nilai rujukan tercatat, dan validasi menuntut seluruh butir daftar periksa (KMK 2011/2022).
func TestCeklisKondisiDanRujukan(t *testing.T) {
	b := siapkan(t)
	ctx := context.Background()
	oleh := audit.Pelaku{UserID: "u2", Peran: PeranLab, FacilityID: UnitLabkesda}
	pas, _ := b.lk.PasienByID("P-0001")
	sp, err := b.s.Mandiri(ctx, pas, "", []string{"LK-01"}, "Loket", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.Bayar(ctx, sp.Kode, "Kasir", oleh); err != nil {
		t.Fatal(err)
	}
	x, err := b.s.TerimaKondisi(ctx, sp.Kode, "  Hemolisis ringan ", "Analis", oleh)
	if err != nil || x.Kondisi != "Hemolisis ringan" || !strings.Contains(x.Riwayat[len(x.Riwayat)-1].Catatan, "Hemolisis ringan") {
		t.Fatalf("TerimaKondisi: %v %+v", err, x)
	}
	if _, err := b.s.AturRujukan(ctx, sp.Kode, map[string]string{"LK-01": strings.Repeat("9", 41)}, oleh); !errors.Is(err, ErrRujukan) {
		t.Errorf("rujukan terlalu panjang: %v, want ErrRujukan", err)
	}
	if x, err = b.s.AturRujukan(ctx, sp.Kode, map[string]string{"LK-01": "70-139 mg/dL", "LK-99": "x"}, oleh); err != nil || x.Rujukan["LK-01"] != "70-139 mg/dL" || len(x.Rujukan) != 1 {
		t.Fatalf("AturRujukan: %v %+v", err, x.Rujukan)
	}
	if _, err := b.s.IsiHasil(ctx, sp.Kode, map[string]string{"LK-01": "95 mg/dL"}, "", "Analis", oleh); err != nil {
		t.Fatal(err)
	}
	semua := map[string]bool{}
	for _, it := range CeklisValidasi {
		semua[it.Kode] = true
	}
	kurang := map[string]bool{}
	for k, v := range semua {
		kurang[k] = v
	}
	delete(kurang, "ana2")
	if _, err := b.s.ValidasiTerperiksa(ctx, sp.Kode, kurang, "PJ", oleh); !errors.Is(err, ErrCeklis) {
		t.Fatalf("daftar periksa kurang satu butir: %v, want ErrCeklis", err)
	}
	if cur, _ := b.s.Ambil(sp.Kode); cur.Status != StatusDiperiksa {
		t.Fatalf("status setelah ditolak = %s, want DIPERIKSA", cur.Status)
	}
	x, err = b.s.ValidasiTerperiksa(ctx, sp.Kode, semua, "PJ", oleh)
	if err != nil || x.Status != StatusSelesai || !strings.Contains(x.Riwayat[len(x.Riwayat)-1].Catatan, VersiCeklis) {
		t.Fatalf("ValidasiTerperiksa: %v %+v", err, x.Riwayat)
	}
	// Halaman spesimen memuat kondisi dan nilai rujukan.
	code, body := b.get("/labkesda/spesimen/"+sp.Kode, sesi(PeranLab, UnitLabkesda))
	if code != http.StatusOK || !strings.Contains(body, "Hemolisis ringan") || !strings.Contains(body, "70-139 mg/dL") {
		t.Errorf("halaman spesimen = %d, harus memuat kondisi dan rujukan", code)
	}
}
