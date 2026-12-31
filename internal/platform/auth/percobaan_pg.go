package auth

import (
	"context"
	"crypto/hmac"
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

// Pembersihan: baris yang jendelanya lewat lebih dari sehari dihapus paling sering sekali per jam per proses, di latar
// belakang, per 1000 baris (fungsi database percobaan_gagal_bersihkan), paling banyak maksPutaran putaran per jam.
const (
	jedaBersih       = time.Hour
	simpanSesudah    = 24 * time.Hour
	batasBersih      = 1000
	maksPutaran      = 100 // 100 ribu baris per jam: pemindai yang memakai banyak IP menambah baris verifikasi_gagal
	batasWaktuBersih = 10 * time.Second
)

// PgPercobaan menyimpan hitungan di tabel percobaan_gagal. Kunci asli (IP, nama pengguna, ID akun) tidak ditulis: hanya
// HMAC-SHA256 dari jenis dan kunci dengan kunci turunan dari Kunci (APP_TOTP_KEY); tanpa Kunci (staging) SHA-256 polos,
// yang bagi IPv4 atau daftar nama pengguna dapat dibalik oleh pemegang akses tabel. Mengganti APP_TOTP_KEY mengosongkan
// hitungan yang sedang berjalan.
type PgPercobaan struct {
	Pool           *pgxpool.Pool
	Kunci          *Kunci
	bersihTerakhir atomic.Int64 // detik Unix pembersihan terakhir yang berhasil dimulai pada proses ini
}

func (p *PgPercobaan) kunciHash(jenis, kunci string) string {
	if p.Kunci == nil {
		return kunciHash(jenis, kunci)
	}
	m := hmac.New(sha256.New, p.Kunci.turunan("percobaan-gagal/v1"))
	m.Write([]byte(jenis + "\x00" + kunci))
	return hex.EncodeToString(m.Sum(nil))
}

func kunciHash(jenis, kunci string) string {
	h := sha256.Sum256([]byte(jenis + "\x00" + kunci))
	return hex.EncodeToString(h[:])
}

// Baca mengimplementasikan PenyimpanPercobaan.
func (p *PgPercobaan) Baca(ctx context.Context, jenis, kunci string) (int, time.Time, bool, error) {
	r, err := kueri.New(p.Pool).BacaPercobaan(ctx, kueri.BacaPercobaanParams{Jenis: jenis, KunciHash: p.kunciHash(jenis, kunci)})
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
	n, err := kueri.New(p.Pool).CatatPercobaan(ctx, kueri.CatatPercobaanParams{Jenis: jenis, KunciHash: p.kunciHash(jenis, kunci), Sampai: sampai, Sekarang: sekarang})
	if err != nil {
		return 0, fmt.Errorf("catat percobaan gagal: %w", err)
	}
	p.jadwalkanBersih(sekarang)
	return int(n), nil
}

// Reset mengimplementasikan PenyimpanPercobaan.
func (p *PgPercobaan) Reset(ctx context.Context, jenis, kunci string, sekarang time.Time) error {
	if err := kueri.New(p.Pool).ResetPercobaan(ctx, kueri.ResetPercobaanParams{Jenis: jenis, KunciHash: p.kunciHash(jenis, kunci), Sekarang: sekarang}); err != nil {
		return fmt.Errorf("reset percobaan gagal: %w", err)
	}
	return nil
}

// jadwalkanBersih memulai pembersihan di latar belakang bila sudah lewat satu jam sejak percobaan terakhir. Penanda
// dimajukan sebelum mulai (mencegah pembersihan serentak pada proses ini) dan tidak dikembalikan bila gagal: galat
// permanen (mis. hak EXECUTE hilang) hanya menghasilkan satu percobaan dan satu baris log per jam, bukan satu per kegagalan masuk.
func (p *PgPercobaan) jadwalkanBersih(sekarang time.Time) {
	terakhir := p.bersihTerakhir.Load()
	if sekarang.Unix()-terakhir < int64(jedaBersih/time.Second) || !p.bersihTerakhir.CompareAndSwap(terakhir, sekarang.Unix()) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), batasWaktuBersih)
		defer cancel()
		if err := p.Bersihkan(ctx, sekarang); err != nil {
			log.Printf("bersihkan percobaan_gagal: %v", err) // hak EXECUTE fungsi hilang? lihat docs/catatan-percobaan-gagal.md
		}
	}()
}

// Bersihkan menghapus baris yang jendelanya lewat lebih dari sehari sebelum sekarang, per 1000 baris, paling banyak
// maksPutaran putaran per panggilan.
func (p *PgPercobaan) Bersihkan(ctx context.Context, sekarang time.Time) error {
	q := kueri.New(p.Pool)
	for i := 0; i < maksPutaran; i++ {
		n, err := q.BersihkanPercobaan(ctx, sekarang.Add(-simpanSesudah))
		if err != nil {
			return fmt.Errorf("bersihkan percobaan gagal: %w", err)
		}
		if n < batasBersih {
			return nil
		}
	}
	return nil
}
