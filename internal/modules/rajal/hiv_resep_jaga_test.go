package rajal_test

import (
	"errors"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// Penjagaan HIV Store dinilai di dalam kunci penulisan terhadap isi terkini: izin yang ditolak pada kunjungan HIV
// mengembalikan ErrHIVTertutup sebelum duplikat atau indeks dinilai, dan data tidak berubah.
func TestStoreJagaHIV(t *testing.T) {
	_, s := stores(t)
	const vid = "V-0001"
	dok := pelakuUji("dokter", "u-1")
	per := pelakuUji("perawat", "u-p")
	tolak := rajal.IzinHIV(func(rajal.Encounter) bool { return false })
	var dilihat []rajal.Encounter
	izinCatat := rajal.IzinHIV(func(e rajal.Encounter) bool { dilihat = append(dilihat, e); return false })

	// Kunjungan non-HIV: penjagaan tidak berlaku, galat biasa tetap muncul.
	if err := s.TambahDx(vid, "J06.9", "", dok); err != nil {
		t.Fatal(err)
	}
	if err := s.TambahResepJaga(vid, "92001267", per, tolak); err != nil {
		t.Fatalf("non-HIV tambah: %v", err)
	}
	if err := s.TambahResepJaga(vid, "92001267", per, tolak); err == nil || errors.Is(err, rajal.ErrHIVTertutup) {
		t.Fatalf("non-HIV duplikat: %v, want galat biasa", err)
	}
	if err := s.HapusResepJaga(vid, 9, per, tolak); err == nil || errors.Is(err, rajal.ErrHIVTertutup) {
		t.Fatalf("non-HIV indeks luar: %v, want galat biasa", err)
	}

	// Dokter menambah diagnosis HIV: kunjungan kini HIV, penilaian memakai isi terkini (balapan tertutup).
	if err := s.TambahDx(vid, "B20.0", "", dok); err != nil {
		t.Fatal(err)
	}
	sebelum := s.Get(vid)
	for ket, err := range map[string]error{
		"tambah duplikat": s.TambahResepJaga(vid, "92001267", per, izinCatat),
		"tambah baru":     s.TambahResepJaga(vid, "92001058", per, tolak),
		"ubah di luar":    s.UbahResepJaga(vid, 99, "1", "x", 1, per, tolak),
		"hapus di luar":   s.HapusResepJaga(vid, 99, per, tolak),
		"dx hapus":        s.HapusDxJaga(vid, 1, per, tolak),
		"dx utama":        s.UtamakanDxJaga(vid, 1, per, tolak),
		"dx kasus":        s.UbahKasusDxJaga(vid, 1, rajal.KasusLama, per, tolak),
		"dx tambah":       s.TambahDxJaga(vid, "B24", "", per, tolak),
	} {
		if !errors.Is(err, rajal.ErrHIVTertutup) {
			t.Errorf("%s: err = %v, want ErrHIVTertutup", ket, err)
		}
	}
	if len(dilihat) == 0 || !rajal.KunjunganHIV(dilihat[0]) {
		t.Error("izin tidak menilai isi terkini (diagnosis HIV)")
	}
	sesudah := s.Get(vid)
	if len(sesudah.Resep) != len(sebelum.Resep) || len(sesudah.Dx) != len(sebelum.Dx) {
		t.Errorf("data berubah: resep %d->%d, dx %d->%d", len(sebelum.Resep), len(sesudah.Resep), len(sebelum.Dx), len(sesudah.Dx))
	}

	// Izin diberikan atau tanpa penjagaan: perilaku biasa.
	ok := rajal.IzinHIV(func(rajal.Encounter) bool { return true })
	if err := s.TambahResepJaga(vid, "92001058", dok, ok); err != nil {
		t.Errorf("izin true: %v", err)
	}
	if err := s.TambahResepJaga(vid, "92001058", dok, nil); err == nil || errors.Is(err, rajal.ErrHIVTertutup) {
		t.Errorf("tanpa penjagaan duplikat: %v", err)
	}
}
