package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PenyimpanPercobaan menyimpan hitungan percobaan gagal di luar memori proses, sehingga tahan restart dan dibagi antar
// instance. Limiter memakainya bila dipasang lewat PakaiPenyimpan; tanpa itu hitungan tetap di memori (uji unit dan
// pengembangan lokal tanpa DATABASE_URL).
type PenyimpanPercobaan interface {
	// Baca mengembalikan jumlah dan akhir jendela; ada false bila kunci belum pernah gagal.
	Baca(ctx context.Context, jenis, kunci string) (jumlah int, sampai time.Time, ada bool, err error)
	// Catat menambah satu kegagalan secara atomik dan mengembalikan jumlah terkini. Jendela yang sudah lewat dimulai lagi.
	Catat(ctx context.Context, jenis, kunci string, sekarang, sampai time.Time) (int, error)
	// Reset mengosongkan hitungan setelah berhasil.
	Reset(ctx context.Context, jenis, kunci string, sekarang time.Time) error
}

// batasWaktuPercobaan membatasi satu panggilan database dari jalur masuk.
const batasWaktuPercobaan = 3 * time.Second

// jedaBersih adalah jarak minimal antar pembersihan baris kedaluwarsa; baris disimpan sehari setelah jendelanya lewat.
const (
	jedaBersih    = time.Hour
	simpanSesudah = 24 * time.Hour
)

// PgPercobaan menyimpan hitungan di tabel percobaan_gagal. Kunci asli (IP, nama pengguna, ID akun) tidak ditulis:
// hanya SHA-256 dari jenis dan kunci.
type PgPercobaan struct {
	Pool           *pgxpool.Pool
	bersihTerakhir atomic.Int64 // detik Unix pembersihan terakhir pada proses ini
}

func kunciHash(jenis, kunci string) string {
	h := sha256.Sum256([]byte(jenis + "\x00" + kunci))
	return hex.EncodeToString(h[:])
}

// Baca mengimplementasikan PenyimpanPercobaan.
func (p *PgPercobaan) Baca(ctx context.Context, jenis, kunci string) (int, time.Time, bool, error) {
	r, err := kueri.New(p.Pool).BacaPercobaan(ctx, kueri.BacaPercobaanParams{Jenis: jenis, KunciHash: kunciHash(jenis, kunci)})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, time.Time{}, false, nil
	}
	if err != nil {
		return 0, time.Time{}, false, fmt.Errorf("baca percobaan gagal: %w", err)
	}
	return int(r.Jumlah), r.Sampai, true, nil
}

// Catat mengimplementasikan PenyimpanPercobaan.
func (p *PgPercobaan) Catat(ctx context.Context, jenis, kunci string, sekarang, sampai time.Time) (int, error) {
	n, err := kueri.New(p.Pool).CatatPercobaan(ctx, kueri.CatatPercobaanParams{Jenis: jenis, KunciHash: kunciHash(jenis, kunci), Sampai: sampai, Sekarang: sekarang})
	if err != nil {
		return 0, fmt.Errorf("catat percobaan gagal: %w", err)
	}
	p.bersihkan(ctx, sekarang)
	return int(n), nil
}

// Reset mengimplementasikan PenyimpanPercobaan.
func (p *PgPercobaan) Reset(ctx context.Context, jenis, kunci string, sekarang time.Time) error {
	if err := kueri.New(p.Pool).ResetPercobaan(ctx, kueri.ResetPercobaanParams{Jenis: jenis, KunciHash: kunciHash(jenis, kunci), Sekarang: sekarang}); err != nil {
		return fmt.Errorf("reset percobaan gagal: %w", err)
	}
	return nil
}

// bersihkan menghapus baris yang jendelanya sudah lewat lebih dari sehari, paling sering sekali per jam per proses.
// Kegagalan membersihkan tidak mengganggu pencatatan.
func (p *PgPercobaan) bersihkan(ctx context.Context, sekarang time.Time) {
	terakhir := p.bersihTerakhir.Load()
	if sekarang.Unix()-terakhir < int64(jedaBersih/time.Second) || !p.bersihTerakhir.CompareAndSwap(terakhir, sekarang.Unix()) {
		return
	}
	// Kegagalan membersihkan hanya berarti baris lama bertahan sampai pembersihan berikutnya; dicatat agar terlihat bila
	// hak DELETE rme_app pada percobaan_gagal hilang (docs/catatan-percobaan-gagal.md).
	if err := kueri.New(p.Pool).HapusPercobaanKedaluwarsa(ctx, sekarang.Add(-simpanSesudah)); err != nil {
		log.Printf("bersihkan percobaan_gagal: %v", err)
	}
}
