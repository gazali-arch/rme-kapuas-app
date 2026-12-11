//go:build tools

// Package deps menahan dependensi yang akan dipakai fondasi Fase 0 agar `go mod tidy` tidak membuangnya
// sebelum kodenya ada. Berkas ini tidak ikut dibangun (tag `tools`). Hapus impor yang sudah dipakai kode asli.
package deps

import (
	_ "github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/pressly/goose/v3"
	_ "golang.org/x/crypto/argon2"
)
