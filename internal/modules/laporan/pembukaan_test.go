package laporan

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

func TestBatasPembukaan(t *testing.T) {
	s := NewStorePembukaan()
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, loket.WIB)
	buka := func(unit, per, alasan string, hari int) error {
		_, err := s.Buka(ctx, unit, per, alasan, hari, "Admin", now)
		return err
	}
	tests := []struct {
		nama, per, alasan string
		hari              int
		want              error
	}{
		{"alasan 9 huruf", "2026-11", "123456789", 3, ErrBukaAlasan},
		{"alasan 10 huruf", "2026-11", "1234567890", 3, nil},
		{"0 hari", "2026-10", "alasan sah dua", 0, ErrBukaHari},
		{"-1 hari", "2026-10", "alasan sah dua", -1, ErrBukaHari},
		{"1 hari", "2026-10", "alasan sah dua", 1, nil},
		{"7 hari", "2026-09", "alasan sah tiga", 7, nil},
		{"8 hari", "2026-08", "alasan sah empat", 8, ErrBukaHari},
		{"periode ngawur", "2026-13", "alasan sah lima", 3, ErrBukaPeriode},
		{"periode pendek", "2026-8", "alasan sah lima", 3, ErrBukaPeriode},
		{"periode kosong", "", "alasan sah lima", 3, ErrBukaPeriode},
	}
	for _, tc := range tests {
		if err := buka("pkm-mantangai", tc.per, tc.alasan, tc.hari); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.nama, err, tc.want)
		}
	}
	// Satu pembukaan aktif per Puskesmas dan periode; Puskesmas lain boleh.
	if err := buka("pkm-mantangai", "2026-11", "alasan lain lagi", 3); !errors.Is(err, ErrSudahDibuka) {
		t.Errorf("buka ganda = %v", err)
	}
	if err := buka("pkm-palingkau", "2026-11", "alasan puskesmas lain", 3); err != nil {
		t.Errorf("Puskesmas lain = %v", err)
	}
	// Batas waktu: aktif sampai tepat sebelum batas, tidak aktif tepat pada batas.
	sampai := now.AddDate(0, 0, 1)
	if !s.Terbuka("pkm-mantangai", "2026-10", sampai.Add(-time.Nanosecond)) || s.Terbuka("pkm-mantangai", "2026-10", sampai) {
		t.Error("pembukaan 1 hari harus aktif sampai tepat sebelum batas")
	}
	// Tutup kembali: sekali; setelah itu dapat dibuka lagi.
	later := now.Add(time.Hour)
	if err := s.Tutup(ctx, "pkm-mantangai", "2026-11", "Admin", later); err != nil {
		t.Fatal(err)
	}
	if s.Terbuka("pkm-mantangai", "2026-11", later) {
		t.Error("setelah ditutup kembali tidak boleh terbuka")
	}
	if err := s.Tutup(ctx, "pkm-mantangai", "2026-11", "Admin", later); !errors.Is(err, ErrTidakDibuka) {
		t.Errorf("tutup dua kali = %v", err)
	}
	if err := s.Tutup(ctx, "pkm-mantangai", "2025-01", "Admin", later); !errors.Is(err, ErrTidakDibuka) {
		t.Errorf("tutup yang tidak pernah dibuka = %v", err)
	}
	if _, err := s.Buka(ctx, "pkm-mantangai", "2026-11", "dibuka lagi setelah ditutup", 2, "Admin", later); err != nil {
		t.Errorf("buka lagi setelah ditutup = %v", err)
	}
	if err := s.Tutup(ctx, "pkm-mantangai", "2026-09", "Admin", now.AddDate(0, 0, 7)); !errors.Is(err, ErrTidakDibuka) {
		t.Errorf("tutup setelah lewat batas = %v, want ErrTidakDibuka", err)
	}
	if d := s.Daftar(2); len(d) != 2 || !d[0].Dibuka.After(d[1].Dibuka) && !d[0].Dibuka.Equal(d[1].Dibuka) {
		t.Errorf("Daftar = %+v", d)
	}
}

// TestTerkunciDibukaSementara: laporan yang sudah terkunci dapat diisi lagi selama pembukaan berlaku, sedangkan snapshot
// resmi tidak berubah; setelah lewat batas atau ditutup kembali, kembali terkunci. Periode draf tidak terpengaruh.
func TestTerkunciDibukaSementara(t *testing.T) {
	h, lk, _ := siapkanHandler(t)
	h.Tutup = NewStoreTutup()
	h.Buka = NewStorePembukaan()
	ctx := context.Background()
	u := lk.UnitByID("pkm-mantangai")
	nov := time.Date(2026, 11, 1, 0, 0, 0, 0, loket.WIB)
	des := time.Date(2026, 12, 1, 0, 0, 0, 0, loket.WIB)
	sekarang := time.Date(2026, 12, 10, 9, 0, 0, 0, loket.WIB) // setelah batas 5 Desember
	lk.Now = func() time.Time { return sekarang }

	if !h.Terkunci(ctx, u, nov) {
		t.Fatal("November harus terkunci sistem setelah tanggal 5 Desember")
	}
	resmi := h.StatusPeriode(ctx, u, nov, sekarang)
	if resmi.Status != StatusOtomatis {
		t.Fatalf("status = %s", resmi.Status)
	}
	if h.Terkunci(ctx, u, des) {
		t.Error("Desember masih draf: tidak terkunci")
	}
	if _, err := h.Buka.Buka(ctx, u.ID, "2026-11", "Permohonan perbaikan nomor surat 12", 3, "Admin", sekarang); err != nil {
		t.Fatal(err)
	}
	if h.Terkunci(ctx, u, nov) {
		t.Error("selama pembukaan, November tidak terkunci untuk pengisian")
	}
	if got := h.StatusPeriode(ctx, u, nov, sekarang); !reflect.DeepEqual(got, resmi) {
		t.Errorf("snapshot resmi berubah saat dibuka:\n%+v\n%+v", got, resmi)
	}
	lain := lk.UnitByID("pkm-palingkau")
	if !h.Terkunci(ctx, lain, nov) {
		t.Error("Puskesmas lain tetap terkunci")
	}
	sekarang = sekarang.AddDate(0, 0, 3).Add(-time.Second) // tepat sebelum batas
	if h.Terkunci(ctx, u, nov) {
		t.Error("sebelum batas pembukaan masih terbuka")
	}
	sekarang = sekarang.Add(time.Second) // tepat pada batas
	if !h.Terkunci(ctx, u, nov) {
		t.Error("pada batas pembukaan kembali terkunci")
	}
	if got := h.StatusPeriode(ctx, u, nov, sekarang); !reflect.DeepEqual(got, resmi) {
		t.Error("snapshot resmi berubah setelah pembukaan berakhir")
	}
	// Tutup kembali lebih awal.
	if _, err := h.Buka.Buka(ctx, u.ID, "2026-11", "Pembukaan kedua untuk koreksi", 5, "Admin", sekarang); err != nil {
		t.Fatal(err)
	}
	if h.Terkunci(ctx, u, nov) {
		t.Error("pembukaan kedua harus membuka")
	}
	if err := h.Buka.Tutup(ctx, u.ID, "2026-11", "Admin", sekarang.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !h.Terkunci(ctx, u, nov) {
		t.Error("setelah ditutup kembali, terkunci lagi")
	}
}

// TestPostgresPembukaan: pembukaan tersimpan dan dimuat ulang, hanya satu pembukaan aktif per Puskesmas dan periode, batas
// 7 hari dijaga database, dan catatan tidak dapat diubah (selain ditutup kembali sekali) atau dihapus.
func TestPostgresPembukaan(t *testing.T) {
	url := os.Getenv("DATABASE_URL_UJI")
	if url == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := db.Buka(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})
	now := time.Now().Truncate(time.Microsecond)
	s := NewStorePembukaan()
	if err := s.PakaiPenyimpan(ctx, &PostgresPembukaan{Pool: pool}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Buka(ctx, "pkm-mantangai", "2026-11", "Permohonan perbaikan isian", 3, "Admin", now); err != nil {
		t.Fatal(err)
	}
	// Dimuat ulang oleh store lain (mis. setelah server dimulai ulang) ia melihat pembukaan yang sama dan menolak yang ganda.
	s2 := NewStorePembukaan()
	if err := s2.PakaiPenyimpan(ctx, &PostgresPembukaan{Pool: pool}, now); err != nil {
		t.Fatal(err)
	}
	if !s2.Terbuka("pkm-mantangai", "2026-11", now.Add(time.Hour)) {
		t.Error("pembukaan harus terbaca setelah dimuat ulang")
	}
	if _, err := s2.Buka(ctx, "pkm-mantangai", "2026-11", "Permohonan ganda dari sesi lain", 3, "Admin", now); !errors.Is(err, ErrSudahDibuka) {
		t.Errorf("buka ganda = %v", err)
	}
	// Penjaga database: store tanpa pengetahuan pembukaan aktif (data lama kosong) tetap ditolak oleh INSERT bersyarat.
	s3 := NewStorePembukaan()
	s3.simpan = &PostgresPembukaan{Pool: pool}
	if _, err := s3.Buka(ctx, "pkm-mantangai", "2026-11", "Permohonan ganda tanpa memuat", 3, "Admin", now); !errors.Is(err, ErrSudahDibuka) {
		t.Errorf("buka ganda tanpa memuat = %v, want ErrSudahDibuka dari database", err)
	}
	if err := s2.Tutup(ctx, "pkm-mantangai", "2026-11", "Admin", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := s3.Buka(ctx, "pkm-mantangai", "2026-11", "Permohonan setelah ditutup", 2, "Admin", now.Add(2*time.Minute)); err != nil {
		t.Errorf("buka setelah ditutup kembali = %v", err)
	}
	for nama, q := range map[string]string{
		"hapus":          `DELETE FROM pembukaan_tutup_buku`,
		"ubah alasan":    `UPDATE pembukaan_tutup_buku SET alasan = 'diubah diam-diam'`,
		"tutup dua kali": `UPDATE pembukaan_tutup_buku SET ditutup_at = now(), ditutup_oleh = 'x' WHERE ditutup_at IS NOT NULL`,
		"lebih 7 hari":   `INSERT INTO pembukaan_tutup_buku (facility_id, periode, alasan, dibuka_oleh, dibuka_at, berlaku_sampai) VALUES ('pkm-mantangai', '2026-10', 'alasan cukup panjang', 'x', now(), now() + interval '8 days')`,
		"alasan pendek":  `INSERT INTO pembukaan_tutup_buku (facility_id, periode, alasan, dibuka_oleh, dibuka_at, berlaku_sampai) VALUES ('pkm-mantangai', '2026-10', 'pendek', 'x', now(), now() + interval '1 day')`,
		"periode ngawur": `INSERT INTO pembukaan_tutup_buku (facility_id, periode, alasan, dibuka_oleh, dibuka_at, berlaku_sampai) VALUES ('pkm-mantangai', '2026-1', 'alasan cukup panjang', 'x', now(), now() + interval '1 day')`,
	} {
		if _, err := pool.Exec(ctx, q); err == nil {
			t.Errorf("%s harus ditolak database", nama)
		}
	}
}
