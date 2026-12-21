package loket_test

import (
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// TestPoliSensitifNamaPublik: poli TB memakai nama generik di TV, poli lain tetap memakai namanya.
func TestPoliSensitifNamaPublik(t *testing.T) {
	tb, ok := loket.PoliByKode("TB")
	if !ok || !tb.Sensitif {
		t.Fatalf("poli TB harus bertanda Sensitif: %+v", tb)
	}
	if got := tb.NamaPublik(); got != "Ruang Periksa" {
		t.Errorf("NamaPublik poli TB = %q, want Ruang Periksa", got)
	}
	umum, _ := loket.PoliByKode("UMUM")
	if umum.Sensitif || umum.NamaPublik() != "Poli Umum" {
		t.Errorf("poli umum tidak boleh disamarkan: %q", umum.NamaPublik())
	}
}

// TestUraianSensitifDisamarkanTanpaUbahData: tampilan Kasir menyamarkan nama tes sensitif, sedangkan kode, tarif,
// total, dan uraian tersimpan tidak berubah.
func TestUraianSensitifDisamarkanTanpaUbahData(t *testing.T) {
	s := newStore(t)
	oleh := audit.Sebagai("loket_kasir")
	k, err := s.DaftarKunjungan(s.UnitByID("pkm-mantangai"), "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", oleh)
	if err != nil {
		t.Fatal(err)
	}
	for _, kode := range []string{"I.3.d", "I.3.g", "I.3.j", "I.5.d", "I.6.a", "I.4.a"} {
		if err := s.TambahItem(k.ID, kode, 1, oleh); err != nil {
			t.Fatalf("tambah %s: %v", kode, err)
		}
	}
	b, _ := s.KunjunganByID(k.ID)
	tampil := s.Tampilkan(b)
	if len(tampil.K.Bayar.Items) != len(b.K.Bayar.Items) {
		t.Fatal("jumlah baris berubah")
	}
	for i, it := range tampil.K.Bayar.Items {
		asli := b.K.Bayar.Items[i]
		if it.Kode != asli.Kode || it.Tarif != asli.Tarif || it.Qty != asli.Qty || it.Jumlah != asli.Jumlah {
			t.Errorf("kode/tarif/jumlah berubah pada %s", asli.Kode)
		}
		if asli.Kode == "I.4.a" || asli.Kode == "A.1" {
			if it.Uraian != asli.Uraian {
				t.Errorf("tes non-sensitif tidak boleh disamarkan: %q", it.Uraian)
			}
			continue
		}
		if it.Uraian != loket.UraianGenerikLab {
			t.Errorf("uraian %s = %q, want generik", asli.Kode, it.Uraian)
		}
		if asli.Uraian == loket.UraianGenerikLab {
			t.Errorf("data tersimpan %s ikut berubah", asli.Kode)
		}
	}
	b2, _ := s.KunjunganByID(k.ID)
	if b2.K.Bayar.Total != b.K.Bayar.Total {
		t.Error("total berubah")
	}
}
