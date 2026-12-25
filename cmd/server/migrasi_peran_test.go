package main

import (
	"context"
	"os"
	"testing"
	"time"
)

// APP_MIGRASI=mati: aplikasi tidak menyentuh pool sama sekali (peran rme_app tidak punya hak DDL).
func TestMigrasiSaatStartDilewatiBilaMati(t *testing.T) {
	t.Setenv("APP_MIGRASI", "mati")
	t.Setenv("DATABASE_URL_PEMILIK", "postgres://tidak-dipakai")
	if err := migrasiSaatStart(context.Background(), nil); err != nil {
		t.Fatalf("migrasiSaatStart: %v", err)
	}
}

func TestJalankanMigrasiButuhURLPemilik(t *testing.T) {
	t.Setenv("DATABASE_URL_PEMILIK", "")
	if err := jalankanMigrasi(); err == nil {
		t.Fatal("jalankanMigrasi tanpa DATABASE_URL_PEMILIK seharusnya galat")
	}
}

// TestPostgresMigrasiPemilik menjalankan migrasi lewat koneksi pemilik dua kali (idempoten, termasuk migrasi
// bernomor lebih kecil yang disisipkan) dengan DATABASE_URL_UJI (CI job migrasi). Dilewati bila kosong.
func TestPostgresMigrasiPemilik(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL_UJI")
	if dsn == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for i := 0; i < 2; i++ {
		if err := migrasiPemilik(ctx, dsn); err != nil {
			t.Fatalf("migrasiPemilik putaran %d: %v", i+1, err)
		}
	}
}
