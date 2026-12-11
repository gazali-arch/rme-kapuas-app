package audit

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres menulis jejak ke tabel audit_logs (berpartisi bulanan; trigger menolak UPDATE dan DELETE).
type Postgres struct {
	Pool *pgxpool.Pool
}

// Catat menyisipkan satu baris. Hanya INSERT: tabel menolak perubahan dan penghapusan.
func (p *Postgres) Catat(ctx context.Context, e Entri) error {
	if e.Waktu.IsZero() {
		e.Waktu = time.Now()
	}
	_, err := p.Pool.Exec(ctx,
		`INSERT INTO audit_logs (occurred_at, active_role, action, target) VALUES ($1, $2, $3, $4)`,
		e.Waktu, e.Peran, e.Aksi, e.Target)
	if err != nil {
		return fmt.Errorf("catat audit: %w", err)
	}
	return nil
}

// Terbaru membaca n baris terakhir, terbaru lebih dulu.
func (p *Postgres) Terbaru(ctx context.Context, n int) ([]Entri, error) {
	rows, err := p.Pool.Query(ctx,
		`SELECT occurred_at, coalesce(active_role, ''), action, coalesce(target, '')
		   FROM audit_logs ORDER BY occurred_at DESC, id DESC LIMIT $1`, n)
	if err != nil {
		return nil, fmt.Errorf("baca audit: %w", err)
	}
	defer rows.Close()
	var out []Entri
	for rows.Next() {
		var e Entri
		if err := rows.Scan(&e.Waktu, &e.Peran, &e.Aksi, &e.Target); err != nil {
			return nil, fmt.Errorf("baca audit: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("baca audit: %w", err)
	}
	return out, nil
}
