package satusehat

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres menyimpan antrean di tabel outbox_jobs.
type Postgres struct{ Pool *pgxpool.Pool }

// Simpan menyisipkan pekerjaan baru atau memperbarui status dan isinya.
func (pg *Postgres) Simpan(ctx context.Context, p Pekerjaan) error {
	b, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("kodekan pekerjaan %s: %w", p.ID, err)
	}
	err = kueri.New(pg.Pool).SimpanOutbox(ctx, kueri.SimpanOutboxParams{ID: p.ID, CreatedAt: p.Dibuat, FacilityID: p.Unit, Jenis: p.Jenis,
		Kunci: p.Kunci, Status: p.Status, BerikutAt: p.Berikut, Isi: b})
	if err != nil {
		return fmt.Errorf("simpan pekerjaan %s: %w", p.ID, err)
	}
	return nil
}

// Muat membaca pekerjaan yang belum berhasil dan yang dibuat sejak waktu tertentu.
func (pg *Postgres) Muat(ctx context.Context, sejak time.Time) ([]Pekerjaan, error) {
	rows, err := kueri.New(pg.Pool).OutboxDimuat(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("baca antrean: %w", err)
	}
	out := make([]Pekerjaan, 0, len(rows))
	for _, x := range rows {
		var p Pekerjaan
		if err := json.Unmarshal(x.Isi, &p); err != nil {
			return nil, fmt.Errorf("baca pekerjaan %s: %w", x.ID, err)
		}
		out = append(out, p)
	}
	return out, nil
}
