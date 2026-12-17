package pws_test

import (
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pws"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func cari(h pws.Hasil, desa, kode string) pws.Baris {
	for _, d := range h.Desa {
		if d.Nama != desa {
			continue
		}
		for _, b := range d.Baris {
			if b.Indikator.Kode == kode {
				return b
			}
		}
	}
	return pws.Baris{}
}

func TestHitungCapaianPerDesa(t *testing.T) {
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

	p, ok := lk.PasienByID("P-0004") // lahir 1962, lansia
	if !ok {
		t.Fatal("P-0004 tidak ada")
	}
	oleh := audit.Pelaku{UserID: "u1", Peran: "dokter", FacilityID: unit.ID}
	k, err := lk.DaftarKunjungan(unit, p.ID, "SEHAT", "Ns. Contoh E", "UMUM", "Sehat", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if err := lk.UbahStatus(k.ID, "DIPERIKSA", oleh); err != nil {
		t.Fatal(err)
	}
	if err := rj.Simpan(k.ID, "sehat", map[string]string{"td_sis": "120", "td_dia": "80", "anc_kunjungan": "K4"}, nil, oleh); err != nil {
		t.Fatal(err)
	}
	// Kunjungan belum selesai tidak dihitung.
	desa := []loket.DesaOpsi{{Nama: p.Desa, Kode: "62.03.99.9999"}, {Nama: "Desa Lain", Kode: "62.03.99.9998"}}
	sasaran := func(tahun int, kode, kelompok string) (int, bool) {
		if tahun == 2026 && kode == "62.03.99.9999" && kelompok == "ibu_hamil" {
			return 100, true
		}
		return 0, false
	}
	awal := time.Date(2026, time.December, 1, 0, 0, 0, 0, loket.WIB)
	h := pws.Hitung(lk, rj, unit, desa, awal, sasaran)
	if got := cari(h, p.Desa, "TD").Capaian; got != 0 {
		t.Errorf("TD sebelum selesai = %d, want 0", got)
	}
	ttd := &rajal.TandaTangan{UserID: "u1", Nama: "Dokter", Peran: "dokter", Unit: unit.ID}
	if err := rj.SelesaiTTD(k.ID, nil, oleh, ttd); err != nil {
		t.Fatal(err)
	}
	h = pws.Hitung(lk, rj, unit, desa, awal, sasaran)
	if got := cari(h, p.Desa, "TD").Capaian; got != 1 {
		t.Errorf("TD = %d, want 1", got)
	}
	if got := cari(h, p.Desa, "ANC_K4").Capaian; got != 1 {
		t.Errorf("ANC K4 = %d, want 1", got)
	}
	if got := cari(h, p.Desa, "ANC_K1").Capaian; got != 0 {
		t.Errorf("ANC K1 = %d, want 0 (K4 bukan K1)", got)
	}
	if got := cari(h, "Desa Lain", "TD").Capaian; got != 0 {
		t.Errorf("desa lain = %d, want 0", got)
	}
	b := cari(h, p.Desa, "ANC_K4")
	if pr, ok := b.Persen(); !ok || pr != 10 || b.PersenTeks() != "1,0%" {
		t.Errorf("persen = %d %v %q, want 10 true 1,0%%", pr, ok, b.PersenTeks())
	}
	if _, ok := cari(h, p.Desa, "TD").Persen(); ok {
		t.Error("tanpa sasaran tidak ada persen")
	}
	if cari(h, p.Desa, "TD").PersenTeks() != "–" {
		t.Error("tanpa sasaran tampil –")
	}
	// Bulan lain tidak terhitung.
	if got := cari(pws.Hitung(lk, rj, unit, desa, awal.AddDate(0, -1, 0), sasaran), p.Desa, "TD").Capaian; got != 0 {
		t.Errorf("bulan lalu = %d, want 0", got)
	}
}
