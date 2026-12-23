package rajal_test

import (
	"context"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func pelakuUji(peran, id string) audit.Pelaku {
	return audit.Pelaku{Peran: peran, UserID: id, Username: id}
}

// Dokter pertama yang memulai menjadi pemeriksa dan tidak tergantikan; peran lain tidak pernah menetapkan.
func TestTetapkanPemeriksa(t *testing.T) {
	_, s := stores(t)
	const vid = "V-0001"
	for _, bukan := range []audit.Pelaku{pelakuUji("perawat", "u-p"), pelakuUji("bidan", "u-b"), pelakuUji("dokter_gigi", "u-g"), pelakuUji("dokter", "")} {
		if err := s.TetapkanPemeriksa(vid, bukan); err != nil {
			t.Fatal(err)
		}
		if err := s.Simpan(vid, "anamnesis", map[string]string{"keluhan_utama": "x"}, nil, bukan); err != nil {
			t.Fatal(err)
		}
		if got := s.Get(vid).PemeriksaID; got != "" {
			t.Fatalf("peran %q menetapkan PemeriksaID %q", bukan.Peran, got)
		}
	}
	if err := s.TetapkanPemeriksa(vid, pelakuUji("dokter", "u-1")); err != nil {
		t.Fatal(err)
	}
	if got := s.Get(vid).PemeriksaID; got != "u-1" {
		t.Fatalf("PemeriksaID = %q, want u-1", got)
	}
	// Dokter lain tidak merebut, baik lewat Mulai maupun lewat simpan bagian lain.
	if err := s.TetapkanPemeriksa(vid, pelakuUji("dokter", "u-2")); err != nil {
		t.Fatal(err)
	}
	if err := s.Simpan(vid, "soap", map[string]string{"soap_s": "y"}, nil, pelakuUji("dokter", "u-2")); err != nil {
		t.Fatal(err)
	}
	if got := s.Get(vid).PemeriksaID; got != "u-1" {
		t.Errorf("PemeriksaID berubah menjadi %q", got)
	}
}

// Dokter yang menyimpan bagian pertama (tanpa menekan Mulai) menjadi pemeriksa.
func TestPemeriksaDariSimpanPertama(t *testing.T) {
	_, s := stores(t)
	if err := s.Simpan("V-0002", "anamnesis", map[string]string{"keluhan_utama": "x"}, nil, pelakuUji("dokter", "u-3")); err != nil {
		t.Fatal(err)
	}
	if got := s.Get("V-0002").PemeriksaID; got != "u-3" {
		t.Errorf("PemeriksaID = %q, want u-3", got)
	}
}

// PemeriksaID bertahan saat Store dibuat ulang dari penyimpan (restart server).
func TestPemeriksaIDTahanRestart(t *testing.T) {
	lk, s := stores(t)
	m := &memPeriksa{isi: map[string]rajal.Encounter{}}
	if err := s.PakaiPenyimpan(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	if err := s.TetapkanPemeriksa("V-0001", pelakuUji("dokter", "u-1")); err != nil {
		t.Fatal(err)
	}
	s2 := rajal.NewStore(lk, s.Cat)
	if err := s2.PakaiPenyimpan(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	if got := s2.Get("V-0001").PemeriksaID; got != "u-1" {
		t.Errorf("setelah muat ulang PemeriksaID = %q, want u-1", got)
	}
}
