package loket_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// usulanUji: Hb (I.4.a x1 = 15.000) dan paket obat I (P.1 x1 = 15.000), selain A.1 Rp10.000 yang sudah di rincian.
var usulanUji = []loket.Usulan{{Kode: "I.4.a", Qty: 1, Asal: "Laboratorium"}, {Kode: "P.1", Qty: 1, Asal: "Resep"}}

func kunjunganUmum(t *testing.T, s *loket.Store) (loket.Unit, loket.Kunjungan) {
	t.Helper()
	u := s.UnitByID("pkm-mantangai")
	k, err := s.DaftarKunjungan(u, "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	return u, k
}

func TestBayarOpsiMasukkanUsulanLaluBayar(t *testing.T) {
	s := newStore(t)
	u, k := kunjunganUmum(t, s)
	oleh := audit.Sebagai("loket_kasir")
	if err := s.BayarOpsi(u, k.ID, "Tunai", loket.OpsiBayar{Usulan: usulanUji}, oleh); err != nil {
		t.Fatal(err)
	}
	b, _ := s.KunjunganByID(k.ID)
	if b.K.Bayar.Status != "LUNAS" || b.K.Bayar.Total != 40000 || len(b.K.Bayar.Items) != 3 || b.K.Bayar.TanpaUsulan != "" {
		t.Errorf("pembayaran = %+v, want LUNAS Rp40.000 dengan 3 baris tanpa penanda", b.K.Bayar)
	}
	jumlah := 0
	for _, it := range b.K.Bayar.Items {
		jumlah += it.Jumlah
	}
	if jumlah != b.K.Bayar.Total {
		t.Errorf("jumlah baris %d != total %d", jumlah, b.K.Bayar.Total)
	}
	// Idempoten: bayar kedua tetap ditolak seperti sebelumnya dan rincian tidak berubah.
	if err := s.BayarOpsi(u, k.ID, "Tunai", loket.OpsiBayar{Usulan: usulanUji}, oleh); err == nil {
		t.Error("pembayaran kedua harus ditolak")
	}
	if b2, _ := s.KunjunganByID(k.ID); b2.K.Bayar.Total != 40000 || b2.K.Bayar.NoKuitansi != b.K.Bayar.NoKuitansi {
		t.Errorf("rincian berubah setelah pembayaran kedua: %+v", b2.K.Bayar)
	}
}

// Usulan yang sudah ada di rincian tidak digandakan saat "masukkan lalu bayar".
func TestBayarOpsiUsulanSudahDiterapkanTidakGanda(t *testing.T) {
	s := newStore(t)
	u, k := kunjunganUmum(t, s)
	oleh := audit.Sebagai("loket_kasir")
	if _, err := s.TerapkanUsulan(k.ID, usulanUji, oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.BayarOpsi(u, k.ID, "Tunai", loket.OpsiBayar{Usulan: usulanUji}, oleh); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.KunjunganByID(k.ID); b.K.Bayar.Total != 40000 {
		t.Errorf("total = %d, want 40000 tanpa ganda", b.K.Bayar.Total)
	}
}

// Pembayaran yang gagal (metode salah) tidak boleh meninggalkan usulan yang setengah diterapkan.
func TestBayarOpsiGagalTidakMengubahRincian(t *testing.T) {
	s := newStore(t)
	u, k := kunjunganUmum(t, s)
	if err := s.BayarOpsi(u, k.ID, "Kartu kredit", loket.OpsiBayar{Usulan: usulanUji}, audit.Sebagai("loket_kasir")); err == nil {
		t.Fatal("metode tidak dikenal harus ditolak")
	}
	if b, _ := s.KunjunganByID(k.ID); b.K.Bayar.Total != 10000 || b.K.Bayar.Status != "BELUM" {
		t.Errorf("rincian berubah setelah pembayaran gagal: %+v", b.K.Bayar)
	}
}

func TestBayarOpsiTanpaUsulanWajibAlasanBaku(t *testing.T) {
	s := newStore(t)
	u, k := kunjunganUmum(t, s)
	oleh := olehSetuju // memuat FacilityID agar entri jejak terbaca per Puskesmas
	for _, buruk := range []string{"obat dibawa sendiri", "obat_sendiri", "OBAT_SENDIRI ", "<script>"} {
		if err := s.BayarOpsi(u, k.ID, "Tunai", loket.OpsiBayar{TanpaUsulan: buruk}, oleh); err == nil {
			t.Errorf("alasan %q harus ditolak", buruk)
		}
	}
	if err := s.BayarOpsi(u, k.ID, "Tunai", loket.OpsiBayar{TanpaUsulan: "OBAT_SENDIRI", Usulan: usulanUji}, oleh); err == nil {
		t.Error("usulan dan alasan tanpa usulan tidak boleh bersamaan")
	}
	if b, _ := s.KunjunganByID(k.ID); b.K.Bayar.Status != "BELUM" {
		t.Fatalf("status = %s setelah penolakan, want BELUM", b.K.Bayar.Status)
	}
	if err := s.BayarOpsi(u, k.ID, "Tunai", loket.OpsiBayar{TanpaUsulan: "OBAT_SENDIRI"}, oleh); err != nil {
		t.Fatal(err)
	}
	b, _ := s.KunjunganByID(k.ID)
	if b.K.Bayar.Status != "LUNAS" || b.K.Bayar.Total != 10000 || b.K.Bayar.TanpaUsulan != "OBAT_SENDIRI" {
		t.Errorf("pembayaran = %+v, want LUNAS Rp10.000 dengan penanda OBAT_SENDIRI", b.K.Bayar)
	}
	ada := false
	for _, e := range s.Jejak(u.ID, 100) {
		if e.Aksi == "UPDATE pembayaran" && strings.HasSuffix(e.Target, " tanpa usulan OBAT_SENDIRI") && strings.HasPrefix(e.Target, k.ID+" KW/") {
			ada = true
		}
	}
	if !ada {
		t.Error("audit UPDATE pembayaran harus memuat penanda \"tanpa usulan OBAT_SENDIRI\"")
	}
	if err := s.BayarOpsi(u, k.ID, "Tunai", loket.OpsiBayar{TanpaUsulan: "LAINNYA"}, oleh); err == nil {
		t.Error("pembayaran kedua harus ditolak")
	}
	// Pembatalan kuitansi menghapus penanda agar pembayaran ulang menentukan sendiri.
	if err := s.BatalkanKuitansi(u, k.ID, "Salah memilih alasan baku", oleh); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.KunjunganByID(k.ID); b.K.Bayar.TanpaUsulan != "" {
		t.Errorf("penanda tersisa setelah pembatalan: %q", b.K.Bayar.TanpaUsulan)
	}
}

func TestBayarTanpaOpsiTidakBerubah(t *testing.T) {
	s := newStore(t)
	u, k := kunjunganUmum(t, s)
	if err := s.Bayar(u, k.ID, "Tunai", audit.Sebagai("loket_kasir")); err != nil {
		t.Fatal(err)
	}
	b, _ := s.KunjunganByID(k.ID)
	if b.K.Bayar.Status != "LUNAS" || b.K.Bayar.Total != 10000 || b.K.Bayar.TanpaUsulan != "" {
		t.Errorf("perilaku lama berubah: %+v", b.K.Bayar)
	}
}

func TestBayarOpsiJKNDanTanpaRetribusiTidakTerpengaruh(t *testing.T) {
	s := newStore(t)
	u := s.UnitByID("pkm-mantangai")
	oleh := audit.Sebagai("loket_kasir")
	kb, err := s.DaftarKunjungan(u, "P-0001", "PTM", "dr. Contoh A", "BPJS", "Sakit", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.BayarOpsi(u, kb.ID, "Tunai", loket.OpsiBayar{TanpaUsulan: "LAINNYA"}, oleh); err == nil {
		t.Error("kunjungan JKN tidak dibayar lewat kasir")
	}
	if b, _ := s.KunjunganByID(kb.ID); b.K.Bayar.Status != "DITANGGUNG_JKN" || b.K.Bayar.Total != 0 || b.K.Bayar.TanpaUsulan != "" {
		t.Errorf("JKN berubah: %+v", b.K.Bayar)
	}
	// Kunjungan Sehat tanpa retribusi tetap ditutup tanpa usulan dan tanpa penanda.
	ks, err := s.DaftarKunjungan(u, "P-0008", "SEHAT", "Ns. Contoh E", "UMUM", "Sehat", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Bayar(u, ks.ID, "Tunai", oleh); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.KunjunganByID(ks.ID); b.K.Bayar.Status != "TANPA_RETRIBUSI" || b.K.Bayar.TanpaUsulan != "" {
		t.Errorf("tanpa retribusi: %+v", b.K.Bayar)
	}
}

func TestRekapMenampilkanBayarTanpaUsulan(t *testing.T) {
	s := newStore(t)
	u := s.UnitByID("pkm-mantangai")
	oleh := audit.Sebagai("loket_kasir")
	bayarTanpa := func(pasien, alasan string) {
		t.Helper()
		k, err := s.DaftarKunjungan(u, pasien, "UMUM", "dr. Contoh A", "UMUM", "Sakit", oleh)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.BayarOpsi(u, k.ID, "Tunai", loket.OpsiBayar{TanpaUsulan: alasan}, oleh); err != nil {
			t.Fatal(err)
		}
	}
	bayarTanpa("P-0008", "OBAT_SENDIRI")
	bayarTanpa("P-0007", "OBAT_SENDIRI")
	bayarTanpa("P-0006", "PEMERIKSAAN_BATAL")
	k, _ := s.DaftarKunjungan(u, "P-0005", "UMUM", "dr. Contoh A", "UMUM", "Sakit", oleh)
	if err := s.Bayar(u, k.ID, "Tunai", oleh); err != nil {
		t.Fatal(err)
	}
	r := s.Rekap(u, s.Now())
	got := map[string][2]int{}
	for _, x := range r.TanpaUsulan {
		got[x.Kode] = [2]int{x.Jumlah, x.Total}
	}
	if got["OBAT_SENDIRI"] != [2]int{2, 20000} || got["PEMERIKSAAN_BATAL"] != [2]int{1, 10000} || got["LAINNYA"] != [2]int{0, 0} || got["DITANGGUNG_PROGRAM"] != [2]int{0, 0} {
		t.Errorf("rekap tanpa usulan = %v", got)
	}
	if r.TotalLunas != 40000 {
		t.Errorf("total lunas = %d, want 40000", r.TotalLunas)
	}
}
