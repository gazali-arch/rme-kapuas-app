package rajal_test

import (
	"context"
	"sync"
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

// Menyimpan bagian apa pun (termasuk tanda vital dan simpan otomatis) tidak menetapkan pemeriksa, juga bagi dokter.
func TestSimpanTidakMenetapkanPemeriksa(t *testing.T) {
	_, s := stores(t)
	if err := s.Simpan("V-0002", "anamnesis", map[string]string{"keluhan_utama": "x"}, nil, pelakuUji("dokter", "u-3")); err != nil {
		t.Fatal(err)
	}
	if got := s.Get("V-0002").PemeriksaID; got != "" {
		t.Errorf("simpan menetapkan PemeriksaID %q", got)
	}
}

// Dua dokter yang menekan Mulai bersamaan: tepat satu menjadi pemeriksa, dan tidak berganti sesudahnya.
func TestTetapkanPemeriksaBalapan(t *testing.T) {
	for i := 0; i < 50; i++ {
		_, s := stores(t)
		const vid = "V-0001"
		mulai := make(chan struct{})
		var wg sync.WaitGroup
		galat := make(chan error, 2)
		for _, id := range []string{"u-1", "u-2"} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-mulai
				galat <- s.TetapkanPemeriksa(vid, pelakuUji("dokter", id))
			}()
		}
		close(mulai)
		wg.Wait()
		close(galat)
		for err := range galat {
			if err != nil {
				t.Fatal(err)
			}
		}
		menang := s.Get(vid).PemeriksaID
		if menang != "u-1" && menang != "u-2" {
			t.Fatalf("PemeriksaID = %q", menang)
		}
		for _, id := range []string{"u-1", "u-2"} {
			if err := s.TetapkanPemeriksa(vid, pelakuUji("dokter", id)); err != nil {
				t.Fatal(err)
			}
		}
		if got := s.Get(vid).PemeriksaID; got != menang {
			t.Fatalf("pemeriksa berganti dari %q ke %q", menang, got)
		}
	}
}

// SimpanTahan mempertahankan nilai tersimpan isian yang ditahan (tidak mengosongkan) dan menulis isian lain.
func TestSimpanTahanMempertahankanNilaiLama(t *testing.T) {
	_, s := stores(t)
	const vid = "V-0001"
	dok := pelakuUji("dokter", "u-1")
	if err := s.Simpan(vid, "tb", map[string]string{"tb_hiv": "Menolak tes", "tb_hiv_edukasi_tgl": "2026-01-02", "tb_periksa": "TCM TB"}, nil, dok); err != nil {
		t.Fatal(err)
	}
	err := s.SimpanTahan(vid, "tb", map[string]string{"tb_hiv": "Tes HIV dilakukan, hasil positif", "tb_periksa": "BTA"}, nil, pelakuUji("perawat", "u-p"), []string{"tb_hiv", "tb_hiv_edukasi_tgl"})
	if err != nil {
		t.Fatal(err)
	}
	f := s.Get(vid).Fields
	if f["tb_hiv"] != "Menolak tes" || f["tb_hiv_edukasi_tgl"] != "2026-01-02" {
		t.Errorf("isian HIV di TB berubah: %q %q", f["tb_hiv"], f["tb_hiv_edukasi_tgl"])
	}
	if f["tb_periksa"] != "BTA" {
		t.Errorf("isian lain tidak tersimpan: %q", f["tb_periksa"])
	}
}

// Peringatan status HIV di bagian TB tidak disertakan bagi yang tidak berhak.
func TestPeringatanTBAksesTanpaHIV(t *testing.T) {
	e := rajal.Encounter{Fields: map[string]string{"tb_g_batuk2m": "ya"}, Dx: []rajal.Dx{{Kode: "A15.0"}}}
	ada := func(w []rajal.Peringatan) bool {
		for _, p := range w {
			if p.Kode == "tb-hiv" {
				return true
			}
		}
		return false
	}
	if !ada(rajal.PeringatanTBAkses(e, true)) {
		t.Fatal("peringatan tb-hiv hilang bagi yang berhak")
	}
	if ada(rajal.PeringatanTBAkses(e, false)) {
		t.Error("peringatan tb-hiv tampil bagi yang tidak berhak")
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
