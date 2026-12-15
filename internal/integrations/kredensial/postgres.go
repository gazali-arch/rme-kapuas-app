package kredensial

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	db "github.com/gazali-arch/rme-kapuas-app/internal/db"
)

// Postgres menyimpan kredensial bridging di tabel kredensial_bridging (migrasi 00036).
type Postgres struct{ Pool *pgxpool.Pool }

// Simpan menyisipkan atau mengganti kredensial satu Puskesmas dan jenis.
func (pg *Postgres) Simpan(ctx context.Context, c Catatan) error {
	err := db.New(pg.Pool).SimpanKredensialBridging(ctx, db.SimpanKredensialBridgingParams{
		FacilityID: c.Unit, Jenis: c.Jenis, Sandi: c.Sandi, DiubahAt: c.Diubah, DiubahOleh: c.Oleh, BerlakuSampai: c.BerlakuSampai,
	})
	if err != nil {
		return fmt.Errorf("simpan kredensial %s %s: %w", c.Unit, c.Jenis, err)
	}
	return nil
}

// Muat membaca seluruh kredensial tersimpan (masih terenkripsi).
func (pg *Postgres) Muat(ctx context.Context) ([]Catatan, error) {
	rows, err := db.New(pg.Pool).SemuaKredensialBridging(ctx)
	if err != nil {
		return nil, fmt.Errorf("muat kredensial bridging: %w", err)
	}
	out := make([]Catatan, 0, len(rows))
	for _, r := range rows {
		out = append(out, Catatan{Unit: r.FacilityID, Jenis: r.Jenis, Sandi: r.Sandi, Diubah: r.DiubahAt, Oleh: r.DiubahOleh, BerlakuSampai: r.BerlakuSampai})
	}
	return out, nil
}
