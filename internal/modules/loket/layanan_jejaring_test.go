package loket_test

import (
	"errors"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Layanan siklus hidup Pustu: jenis kunjungan ditentukan layanan, umur pasien harus masuk kelompok layanan, dan satu
// pasien boleh mendapat layanan berbeda di hari yang sama (mis. CKG lalu KIA-KB), tetapi tidak layanan yang sama dua kali.
func TestDaftarLayananJejaring(t *testing.T) {
	s := newStore(t)
	now := hari(0, 9, 0)
	s.Now = func() time.Time { return now }
	u := s.UnitByID("pkm-mantangai")
	const desa = "62.03.09.2005"
	titik := s.TitikDesa(desa)[0].ID
	oleh := audit.Pelaku{UserID: "pustu-1", Peran: "nakes_pustu", FacilityID: u.ID}
	daftar := func(pid, layanan string) (loket.Kunjungan, error) {
		return s.DaftarLayananJejaring(u, desa, pid, titik, "Bd. Pustu", "UMUM", layanan, oleh)
	}

	// P-0001 perempuan dewasa (lahir 1990).
	k, err := daftar("P-0001", loket.LayananKIAKB)
	if err != nil {
		t.Fatal(err)
	}
	if k.Jenis != "Sehat" || k.Layanan != loket.LayananKIAKB || k.Bayar.Status != "TANPA_RETRIBUSI" || k.LayananInfo().Nama != "KIA dan KB" {
		t.Errorf("KIA-KB = %+v", k)
	}
	if _, err := daftar("P-0001", loket.LayananKIAKB); !errors.Is(err, loket.ErrSudahTerdaftar) {
		t.Errorf("layanan sama dua kali = %v", err)
	}
	if k, err := daftar("P-0001", loket.LayananPTM); err != nil || k.Jenis != "Sehat" {
		t.Errorf("PTM di hari yang sama = %+v %v", k, err)
	}
	if k, err := daftar("P-0001", loket.LayananPengobatan); err != nil || k.Jenis != "Sakit" || k.Bayar.Total == 0 {
		t.Errorf("pengobatan terbatas = %+v %v", k, err)
	}
	var ue loket.UmurLayananError
	for _, l := range []string{loket.LayananMTBS, loket.LayananBayiBalita, loket.LayananRemaja, loket.LayananLansia} {
		if _, err := daftar("P-0001", l); !errors.As(err, &ue) {
			t.Errorf("dewasa 36 tahun mendaftar %s = %v, want UmurLayananError", l, err)
		}
	}
	if _, err := daftar("P-0001", "gigi"); !errors.Is(err, loket.ErrLayananJejaring) {
		t.Errorf("poli gigi bukan layanan Pustu = %v", err)
	}
	if _, err := daftar("P-0001", "tb"); !errors.Is(err, loket.ErrLayananJejaring) {
		t.Errorf("poli TB bukan layanan Pustu = %v", err)
	}
	// P-0004 lahir 1962: lansia, bukan PTM dewasa.
	if k, err := daftar("P-0004", loket.LayananLansia); err != nil || k.Jenis != "Sehat" {
		t.Errorf("lansia = %+v %v", k, err)
	}
	if _, err := daftar("P-0004", loket.LayananPTM); !errors.As(err, &ue) {
		t.Errorf("lansia mendaftar PTM dewasa = %v", err)
	}
	if k, err := daftar("P-0004", loket.LayananCKG); err != nil || k.Jenis != "CKG" {
		t.Errorf("CKG = %+v %v", k, err)
	}
}

func TestLayananJejaringBatasUmur(t *testing.T) {
	cek := func(kode string, bulan int, want bool) {
		t.Helper()
		l, ok := loket.LayananJejaringByKode(kode)
		if !ok {
			t.Fatalf("layanan %s tidak ada", kode)
		}
		if got := l.CocokUmur(bulan); got != want {
			t.Errorf("%s umur %d bulan = %v, want %v", kode, bulan, got, want)
		}
	}
	cek(loket.LayananMTBS, 0, true)
	cek(loket.LayananMTBS, 59, true)
	cek(loket.LayananMTBS, 60, false)
	cek(loket.LayananBayiBalita, 71, true)
	cek(loket.LayananBayiBalita, 72, false)
	cek(loket.LayananRemaja, 72, true)
	cek(loket.LayananRemaja, 227, true)
	cek(loket.LayananRemaja, 228, false)
	cek(loket.LayananPTM, 215, false)
	cek(loket.LayananPTM, 216, true)
	cek(loket.LayananPTM, 719, true)
	cek(loket.LayananLansia, 719, false)
	cek(loket.LayananLansia, 720, true)
	cek(loket.LayananKIAKB, 119, false)
	cek(loket.LayananPengobatan, 1, true)
	cek(loket.LayananLansia, -1, true) // umur tidak diketahui tidak ditolak
	if len(loket.LayananPustu) != 10 {
		t.Errorf("jumlah layanan Pustu = %d", len(loket.LayananPustu))
	}
	for _, l := range loket.LayananPustu {
		if l.Jenis != "Sakit" && l.Jenis != "Sehat" && l.Jenis != "CKG" {
			t.Errorf("layanan %s berjenis %q", l.Kode, l.Jenis)
		}
	}
}
