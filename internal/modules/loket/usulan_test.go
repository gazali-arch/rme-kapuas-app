package loket_test

import (
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// TestTerapkanUsulanIdempoten: usulan menambah baris baru, menaikkan jumlah hanya sampai jumlah usulan, mengabaikan kode
// tidak dikenal, dan tidak menggandakan bila diterapkan ulang.
func TestTerapkanUsulanIdempoten(t *testing.T) {
	s := newStore(t)
	oleh := audit.Sebagai("loket_kasir")
	k, err := s.DaftarKunjungan(s.UnitByID("pkm-mantangai"), "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.TambahItem(k.ID, "I.4.a", 1, oleh); err != nil {
		t.Fatal(err)
	}
	us := []loket.Usulan{{Kode: "I.4.a", Qty: 2}, {Kode: "I.1.a", Qty: 1}, {Kode: "TIDAK-ADA", Qty: 1}, {Kode: "P.1", Qty: 1}}
	n, err := s.TerapkanUsulan(k.ID, us, oleh)
	if err != nil || n != 3 {
		t.Fatalf("terapkan = %d %v, want 3 baris berubah", n, err)
	}
	b, _ := s.KunjunganByID(k.ID)
	want := 10000 + 2*15000 + 20000 + 15000
	if b.K.Bayar.Total != want || len(b.K.Bayar.Items) != 4 {
		t.Errorf("total %d dengan %d baris, want %d dengan 4 baris", b.K.Bayar.Total, len(b.K.Bayar.Items), want)
	}
	if n, err := s.TerapkanUsulan(k.ID, us, oleh); err != nil || n != 0 {
		t.Errorf("terapkan ulang = %d %v, want 0 (idempoten)", n, err)
	}
	if b2, _ := s.KunjunganByID(k.ID); b2.K.Bayar.Total != want {
		t.Errorf("total setelah terapkan ulang %d, want %d", b2.K.Bayar.Total, want)
	}
	if err := s.Bayar(s.UnitByID("pkm-mantangai"), k.ID, "Tunai", oleh); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TerapkanUsulan(k.ID, us, oleh); err == nil {
		t.Error("usulan pada rincian yang sudah dibayar harus ditolak")
	}
}
