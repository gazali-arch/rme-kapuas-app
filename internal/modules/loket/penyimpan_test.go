package loket_test

import (
	"context"
	"errors"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"reflect"
	"strings"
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
	k.Bayar.Batal = append([]loket.KuitansiBatal(nil), k.Bayar.Batal...)
	for i := range k.Bayar.Batal {
		k.Bayar.Batal[i].Items = append([]loket.Item(nil), k.Bayar.Batal[i].Items...)
	}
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
	if len(m.pasien) != 11 || len(m.kunjungan) != 4 {
		t.Fatalf("data contoh tersalin: %d pasien, %d kunjungan; want 11 dan 4", len(m.pasien), len(m.kunjungan))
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
	sebelumBatalGagal, _ := s.KunjunganByID(k.ID)
	if err := s.BatalkanKuitansi(u, k.ID, "Salah rincian tarif", audit.Sebagai("loket_kasir")); err == nil {
		t.Error("BatalkanKuitansi harus gagal bila penyimpanan gagal")
	}
	sesudahBatalGagal, _ := s.KunjunganByID(k.ID)
	if !reflect.DeepEqual(sesudahBatalGagal.K.Bayar, sebelumBatalGagal.K.Bayar) {
		t.Errorf("pembatalan gagal mengubah memori: sebelum %+v, sesudah %+v", sebelumBatalGagal.K.Bayar, sesudahBatalGagal.K.Bayar)
	}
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
	if p2.ID == p.ID || p2.ID != "P-0013" {
		t.Errorf("ID pasien setelah mulai ulang = %s, want P-0013 (melanjutkan, tidak bertabrakan)", p2.ID)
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

func TestPenyimpanMempertahankanUrutanNomorKuitansiBatal(t *testing.T) {
	s := newStore(t)
	now := time.Date(2027, 1, 4, 10, 0, 0, 0, loket.WIB)
	s.Now = func() time.Time { return now }
	m := newMem()
	if err := s.PakaiPenyimpan(context.Background(), m, true); err != nil {
		t.Fatal(err)
	}
	u := s.UnitByID("pkm-mantangai")
	oleh := audit.Sebagai("loket_kasir")
	k, err := s.DaftarKunjungan(u, "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Bayar(u, k.ID, "Tunai", oleh); err != nil {
		t.Fatal(err)
	}
	sebelumBatal, _ := s.KunjunganByID(k.ID)
	noLama := sebelumBatal.K.Bayar.NoKuitansi
	if err := s.BatalkanKuitansi(u, k.ID, "Salah rincian tarif", oleh); err != nil {
		t.Fatal(err)
	}

	s2 := newStore(t)
	s2.Now = func() time.Time { return now }
	if err := s2.PakaiPenyimpan(context.Background(), m, false); err != nil {
		t.Fatal(err)
	}
	if err := s2.Bayar(u, k.ID, "Tunai", oleh); err != nil {
		t.Fatal(err)
	}
	sesudahMuat, _ := s2.KunjunganByID(k.ID)
	if sesudahMuat.K.Bayar.NoKuitansi == "" || sesudahMuat.K.Bayar.NoKuitansi == noLama {
		t.Errorf("nomor setelah muat ulang = %q, kuitansi batal %q", sesudahMuat.K.Bayar.NoKuitansi, noLama)
	}
	if len(sesudahMuat.K.Bayar.Batal) != 1 || sesudahMuat.K.Bayar.Batal[0].NoKuitansi != noLama {
		t.Errorf("riwayat batal setelah muat ulang = %+v", sesudahMuat.K.Bayar.Batal)
	}
}

// penyimpanTarif menambahkan SumberTarif ke memPenyimpan.
type penyimpanTarif struct {
	*memPenyimpan
	tarif []loket.Tarif
}

func (p penyimpanTarif) TarifBerlaku(context.Context, time.Time) ([]loket.Tarif, error) {
	return p.tarif, nil
}

// TestPakaiPenyimpanMenolakTarifTanpaKodeSensitif: tarif dari database yang kehilangan kode sensitif ditolak
// dan tarif aktif tidak berubah.
func TestPakaiPenyimpanMenolakTarifTanpaKodeSensitif(t *testing.T) {
	s := newStore(t)
	awal := s.Tarif
	var tanpa []loket.Tarif
	for _, x := range awal {
		if x.Kode != "I.3.d" {
			tanpa = append(tanpa, x)
		}
	}
	err := s.PakaiPenyimpan(context.Background(), penyimpanTarif{newMem(), tanpa}, false)
	if err == nil || !strings.Contains(err.Error(), "I.3.d") {
		t.Fatalf("err = %v, want galat menyebut I.3.d", err)
	}
	if len(s.Tarif) != len(awal) {
		t.Error("tarif aktif berubah padahal pemuatan ditolak")
	}
	if err := s.PakaiPenyimpan(context.Background(), penyimpanTarif{newMem(), awal}, false); err != nil {
		t.Errorf("tarif lengkap ditolak: %v", err)
	}
}
