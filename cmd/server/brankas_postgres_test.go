package main

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/brankas"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgresBrankasDanBidang: ruang lingkup bidang petugas Dinkes tersimpan di user_roles dan terbaca sesi; metadata
// brankas tersimpan, dimuat ulang, dibatalkan satu kali, dan tidak dapat diubah atau dihapus di database.
func TestPostgresBrankasDanBidang(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL_UJI")
	if dsn == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := db.Buka(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM user_roles; DELETE FROM users`); err != nil {
			t.Errorf("hapus akun uji: %v", err)
		}
		if err := db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env, cfg.Version, cfg.DemoPassword, cfg.BrankasDir = "staging", "uji", "demo", t.TempDir()
	cfg.TampilSandiDemo = true
	if _, err := newHandler(cfg, hasherUji{}, pool); err != nil {
		t.Fatalf("newHandler: %v", err)
	}

	// Bidang akun contoh terbaca dari database pada setiap penugasan; Tim IT dapat mengubah dan mencabutnya.
	pg := &auth.PgUsers{Pool: pool}
	bidang := func(username string) map[string]bool {
		u, ok, err := pg.Cari(username)
		if err != nil || !ok {
			t.Fatalf("Cari %s: %v %v", username, ok, err)
		}
		out := map[string]bool{}
		for _, p := range u.Penugasan {
			if p.Peran == "dinkes_bidang" {
				out[p.Bidang] = true
			}
		}
		return out
	}
	if b := bidang("dinkes1"); len(b) != 1 || !b["perencanaan"] {
		t.Errorf("bidang dinkes1 = %v", b)
	}
	if b := bidang("dinkes2"); len(b) != 1 || !b["kepegawaian"] {
		t.Errorf("bidang dinkes2 = %v", b)
	}
	if err := auth.TetapkanBidang(ctx, pool, "dinkes1", "logistik"); err != nil {
		t.Fatal(err)
	}
	if b := bidang("dinkes1"); len(b) != 1 || !b["logistik"] {
		t.Errorf("bidang setelah diubah = %v", b)
	}
	if err := auth.TetapkanBidang(ctx, pool, "dinkes1", ""); err != nil {
		t.Fatal(err)
	}
	if b := bidang("dinkes1"); len(b) != 1 || !b[""] {
		t.Errorf("bidang setelah dicabut = %v", b)
	}
	if err := auth.TetapkanBidang(ctx, pool, "dinkes1", "ngawur"); !errors.Is(err, auth.ErrBidang) {
		t.Errorf("bidang asing = %v", err)
	}
	if err := auth.TetapkanBidang(ctx, pool, "kapus1", "perencanaan"); !errors.Is(err, auth.ErrAkunTidakAda) {
		t.Errorf("bidang untuk akun tanpa peran dinkes_bidang = %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE user_roles SET bidang = 'bebas' WHERE role_kode = 'dinkes_bidang'`); err == nil {
		t.Error("bidang di luar daftar harus ditolak database")
	}

	// Brankas: metadata di database.
	now := func() time.Time { return time.Date(2027, 3, 15, 10, 0, 0, 0, time.UTC) }
	s := brankas.NewStore(brankas.DirBerkas{Dir: t.TempDir()}, now)
	if err := s.PakaiPenyimpan(ctx, &brankas.Postgres{Pool: pool}); err != nil {
		t.Fatal(err)
	}
	const idUnggah = "6f1c2a3e-8b4d-4c5e-9a7f-1d2e3f4a5b6c"
	isi := append([]byte("%PDF-1.7\n"), []byte("isi arsip")...)
	d, err := s.Unggah(ctx, "perencanaan", "kak_tor_rab_bok", "KAK 2027.pdf", "2027", "Petugas", idUnggah, isi)
	if err != nil {
		t.Fatalf("Unggah: %v", err)
	}
	s2 := brankas.NewStore(s.Disk, now)
	if err := s2.PakaiPenyimpan(ctx, &brankas.Postgres{Pool: pool}); err != nil {
		t.Fatal(err)
	}
	if l := s2.Daftar("perencanaan", ""); len(l) != 1 || l[0].ID != d.ID || l[0].Nama != "KAK 2027.pdf" || l[0].SHA256 != d.SHA256 || l[0].Ukuran != len(isi) || l[0].OlehID != idUnggah || l[0].Oleh != "Petugas" {
		t.Fatalf("dimuat ulang = %+v", l)
	}
	if n := len(s2.Daftar("kepegawaian", "")); n != 0 {
		t.Errorf("kepegawaian melihat %d berkas perencanaan setelah dimuat ulang", n)
	}
	if _, err := s.Batalkan(ctx, "perencanaan", d.ID, "salah unggah versi", "Petugas", idUnggah); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Batalkan(ctx, "perencanaan", d.ID, "salah unggah lagi", "Petugas", idUnggah); !errors.Is(err, brankas.ErrSudahBatal) {
		t.Errorf("batal dua kali = %v", err)
	}
	s3 := brankas.NewStore(s.Disk, now)
	if err := s3.PakaiPenyimpan(ctx, &brankas.Postgres{Pool: pool}); err != nil {
		t.Fatal(err)
	}
	if l := s3.Daftar("perencanaan", ""); len(l) != 1 || !l[0].Dibatalkan || l[0].AlasanBatal != "salah unggah versi" {
		t.Errorf("pembatalan dimuat ulang = %+v", l)
	}
	// Berkas lama (sebelum migrasi 0051) bernilai NULL dan terbaca dengan OlehID kosong; ID pengunggah tidak dapat diubah.
	if _, err := pool.Exec(ctx, `INSERT INTO brankas_dokumen (id, kategori, nama_berkas, tipe, ukuran, sha256, diunggah_oleh, diunggah_at)
		VALUES ('7a1c2a3e-8b4d-4c5e-9a7f-1d2e3f4a5b6c', 'mmd', 'lama.pdf', 'pdf', 1, 'x', 'Lama', now())`); err != nil {
		t.Fatalf("sisip berkas lama: %v", err)
	}
	s4 := brankas.NewStore(s.Disk, now)
	if err := s4.PakaiPenyimpan(ctx, &brankas.Postgres{Pool: pool}); err != nil {
		t.Fatal(err)
	}
	var ditemukan bool
	for _, d := range s4.Daftar("perencanaan", "mmd") {
		if d.Nama == "lama.pdf" {
			ditemukan = true
			if d.OlehID != "" || d.Oleh != "Lama" {
				t.Errorf("berkas lama = %+v, OlehID harus kosong", d)
			}
		}
	}
	if !ditemukan {
		t.Error("berkas lama tidak termuat")
	}
	for nama, q := range map[string]string{
		"ubah id pengunggah": `UPDATE brankas_dokumen SET diunggah_oleh_id = '8b1c2a3e-8b4d-4c5e-9a7f-1d2e3f4a5b6c', dibatalkan_at = now(), alasan_batal = 'x' WHERE nama_berkas = 'lama.pdf'`,
		"ubah nama":          `UPDATE brankas_dokumen SET nama_berkas = 'lain.pdf'`,
		"batal kedua":        `UPDATE brankas_dokumen SET dibatalkan_at = now(), alasan_batal = 'lagi'`,
		"hapus":              `DELETE FROM brankas_dokumen`,
		"kategori asing":     `INSERT INTO brankas_dokumen (kategori, nama_berkas, tipe, ukuran, sha256, diunggah_oleh, diunggah_at) VALUES ('rahasia', 'a.pdf', 'pdf', 1, 'x', 'u', now())`,
		"ukuran di atas 5":   `INSERT INTO brankas_dokumen (kategori, nama_berkas, tipe, ukuran, sha256, diunggah_oleh, diunggah_at) VALUES ('mmd', 'a.pdf', 'pdf', 5242881, 'x', 'u', now())`,
	} {
		if _, err := pool.Exec(ctx, q); err == nil {
			t.Errorf("%s harus ditolak database", nama)
		}
	}
}
