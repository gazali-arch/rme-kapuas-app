package loket_test

import (
	"context"
	"errors"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// memPenyimpan mencatat apa yang disimpan dan bisa dibuat gagal.
type memPenyimpan struct {
	pasien    map[string]loket.Pasien
	kunjungan map[string]loket.KunjunganUnit
	gagal     bool
}

func newMem() *memPenyimpan {
	return &memPenyimpan{pasien: map[string]loket.Pasien{}, kunjungan: map[string]loket.KunjunganUnit{}}
}

var errUji = errors.New("database mati (uji)")

func (m *memPenyimpan) SimpanPasien(_ context.Context, p loket.Pasien) error {
	if m.gagal {
		return errUji
	}
	m.pasien[p.ID] = p
	return nil
}

func (m *memPenyimpan) SimpanKunjungan(_ context.Context, k loket.Kunjungan, unit string) error {
	if m.gagal {
		return errUji
	}
	k.Bayar.Items = append([]loket.Item(nil), k.Bayar.Items...)
	m.kunjungan[k.ID] = loket.KunjunganUnit{Kunjungan: k, UnitID: unit}
	return nil
}

func (m *memPenyimpan) Muat(context.Context, time.Time) ([]loket.Pasien, []loket.KunjunganUnit, error) {
	var p []loket.Pasien
	for _, x := range m.pasien {
		p = append(p, x)
	}
	var k []loket.KunjunganUnit
	for _, x := range m.kunjungan {
		k = append(k, x)
	}
	return p, k, nil
}

func TestPenyimpanTulisDuluDanMuatUlang(t *testing.T) {
	s := newStore(t)
	m := newMem()
	if err := s.PakaiPenyimpan(context.Background(), m, true); err != nil {
		t.Fatal(err)
	}
	if len(m.pasien) != 10 || len(m.kunjungan) != 4 {
		t.Fatalf("data contoh tersalin: %d pasien, %d kunjungan; want 10 dan 4", len(m.pasien), len(m.kunjungan))
	}
	u := s.UnitByID("pkm-mantangai")
	p, err := s.TambahPasien(loket.Pasien{Nama: "Pasien Baru Dummy", JK: "L", StatusBPJS: "-"}, audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	k, err := s.DaftarKunjungan(u, p.ID, "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Bayar(u, k.ID, "Tunai", audit.Sebagai("loket_kasir")); err != nil {
		t.Fatal(err)
	}
	if got := m.kunjungan[k.ID].Bayar; got.Status != "LUNAS" || got.NoKuitansi == "" {
		t.Fatalf("pembayaran tersimpan = %+v", got)
	}

	// Penyimpanan gagal: memori tidak berubah dan pengguna mendapat galat.
	m.gagal = true
	if _, err := s.TambahPasien(loket.Pasien{Nama: "Gagal Dummy", StatusBPJS: "-"}, audit.Sebagai("loket_kasir")); err == nil {
		t.Error("TambahPasien harus gagal bila penyimpanan gagal")
	}
	k2, _ := s.KunjunganByID(k.ID)
	if err := s.UbahStatus(k.ID, "DIPANGGIL", audit.Sebagai("loket_kasir")); err == nil {
		t.Error("UbahStatus harus gagal bila penyimpanan gagal")
	}
	if k3, _ := s.KunjunganByID(k.ID); k3.K.Status != k2.K.Status {
		t.Errorf("status berubah padahal tidak tersimpan: %s", k3.K.Status)
	}
	m.gagal = false

	// Server mulai ulang: Store baru memuat dari penyimpan, nomor berikutnya melanjutkan.
	s2 := newStore(t)
	if err := s2.PakaiPenyimpan(context.Background(), m, true); err != nil {
		t.Fatal(err)
	}
	if _, ok := s2.PasienByID(p.ID); !ok {
		t.Fatal("pasien baru tidak termuat ulang")
	}
	if b, ok := s2.KunjunganByID(k.ID); !ok || b.K.Bayar.NoKuitansi != m.kunjungan[k.ID].Bayar.NoKuitansi {
		t.Fatal("kunjungan dan kuitansi tidak termuat ulang")
	}
	p2, err := s2.TambahPasien(loket.Pasien{Nama: "Sesudah Mulai Ulang Dummy", StatusBPJS: "-"}, audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if p2.ID == p.ID || p2.ID != "P-0012" {
		t.Errorf("ID pasien setelah mulai ulang = %s, want P-0012 (melanjutkan, tidak bertabrakan)", p2.ID)
	}
	k4, err := s2.DaftarKunjungan(u, p2.ID, "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if k4.Nomor == k.Nomor || k4.ID == k.ID {
		t.Errorf("nomor antrean/ID bertabrakan setelah mulai ulang: %s %s", k4.ID, k4.Nomor)
	}
}

func TestPenyimpanKosongTanpaContoh(t *testing.T) {
	s := newStore(t)
	if err := s.PakaiPenyimpan(context.Background(), newMem(), false); err != nil {
		t.Fatal(err)
	}
	if got := s.HariIni(s.UnitByID("pkm-mantangai"), ""); len(got) != 0 {
		t.Errorf("produksi tanpa data contoh: %d kunjungan, want 0", len(got))
	}
}
