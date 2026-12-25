// Package db membuka koneksi PostgreSQL (pgx) dan menjalankan migrasi goose yang tertanam di biner.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Buka membuat pool koneksi dan memastikan database dapat dihubungi.
func Buka(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("buka database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("hubungi database: %w", err)
	}
	return pool, nil
}

// Migrasi menjalankan seluruh migrasi "up" dari direktori migrations di dalam fsys.
func Migrasi(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) error {
	sqldb := stdlib.OpenDBFromPool(pool)
	defer func() { _ = sqldb.Close() }()
	return jalankan(ctx, sqldb, fsys, true)
}

// MigrasiTurun membatalkan seluruh migrasi. Hanya untuk uji.
func MigrasiTurun(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) error {
	sqldb := stdlib.OpenDBFromPool(pool)
	defer func() { _ = sqldb.Close() }()
	return jalankan(ctx, sqldb, fsys, false)
}

// jalankan mengizinkan migrasi bernomor lebih kecil yang belum tercatat (out-of-order): 00041 disisipkan setelah
// 00060 dan 00061 sudah terpasang di beberapa server.
func jalankan(ctx context.Context, sqldb *sql.DB, fsys fs.FS, naik bool) error {
	sub, err := fs.Sub(fsys, "db/migrations")
	if err != nil {
		return fmt.Errorf("migrasi: %w", err)
	}
	p, err := goose.NewProvider(goose.DialectPostgres, sqldb, sub, goose.WithAllowOutofOrder(true))
	if err != nil {
		return fmt.Errorf("migrasi: %w", err)
	}
	if naik {
		_, err = p.Up(ctx)
	} else {
		_, err = p.DownTo(ctx, 0)
	}
	if err != nil {
		return fmt.Errorf("migrasi: %w", err)
	}
	return nil
}
