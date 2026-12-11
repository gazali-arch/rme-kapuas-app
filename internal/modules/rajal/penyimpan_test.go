package rajal_test

import (
	"context"
	"errors"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

type memPeriksa struct {
	isi   map[string]rajal.Encounter
	gagal bool
}

func (m *memPeriksa) SimpanPemeriksaan(_ context.Context, e rajal.Encounter, _ time.Time) error {
	if m.gagal {
		return errors.New("database mati (uji)")
	}
	if lama, ok := m.isi[e.VID]; ok && lama.Selesai {
		return errors.New("terkunci")
	}
	m.isi[e.VID] = e
	return nil
}

func (m *memPeriksa) MuatPemeriksaan(context.Context, time.Time) ([]rajal.Encounter, error) {
	var out []rajal.Encounter
	for _, e := range m.isi {
		out = append(out, e)
	}
	return out, nil
}

func TestPemeriksaanTulisDuluDanMuatUlang(t *testing.T) {
	lk, s := stores(t)
	m := &memPeriksa{isi: map[string]rajal.Encounter{}}
	if err := s.PakaiPenyimpan(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	const vid = "V-0001"
	if err := s.Simpan(vid, "anamnesis", map[string]string{"keluhan_utama": "batuk 3 hari"}, nil, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	if err := s.TambahDx(vid, "J06.9", "ISPA", audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	if got := m.isi[vid]; got.Fields["keluhan_utama"] != "batuk 3 hari" || len(got.Dx) != 1 {
		t.Fatalf("tersimpan = %+v", got)
	}

	m.gagal = true
	if err := s.Simpan(vid, "anamnesis", map[string]string{"keluhan_utama": "tidak tersimpan"}, nil, audit.Sebagai("dokter")); err == nil {
		t.Error("Simpan harus gagal bila penyimpanan gagal")
	}
	if got := s.Get(vid); got.Fields["keluhan_utama"] != "batuk 3 hari" {
		t.Errorf("isian berubah padahal tidak tersimpan: %q", got.Fields["keluhan_utama"])
	}
	m.gagal = false

	if err := lk.UbahStatus(vid, "DIPERIKSA", audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	if err := s.Selesai(vid, nil, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	s2 := rajal.NewStore(lk, s.Cat)
	if err := s2.PakaiPenyimpan(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	got := s2.Get(vid)
	if !got.Selesai || got.Fields["keluhan_utama"] != "batuk 3 hari" || len(got.Dx) != 1 || got.Dx[0].Kode != "J06.9" {
		t.Fatalf("termuat ulang = %+v", got)
	}
	if err := s2.Simpan(vid, "soap", map[string]string{"soap_s": "x"}, nil, audit.Sebagai("dokter")); !errors.Is(err, rajal.ErrTerkunci) {
		t.Errorf("setelah muat ulang pemeriksaan harus tetap terkunci, galat = %v", err)
	}
}
