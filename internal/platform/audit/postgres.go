package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres menulis jejak ke tabel audit_logs (berpartisi bulanan; trigger menolak UPDATE dan DELETE).
type Postgres struct {
	Pool *pgxpool.Pool
}

// reUUID memeriksa bentuk UUID; akun contoh di memori memakai ID bukan UUID dan disimpan tanpa user_id.
var reUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func kosongNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Catat menyisipkan satu baris. Hanya INSERT: tabel menolak perubahan dan penghapusan.
func (p *Postgres) Catat(ctx context.Context, e Entri) error {
	if e.Waktu.IsZero() {
		e.Waktu = time.Now()
	}
	var uid *string
	if reUUID.MatchString(e.UserID) {
		uid = &e.UserID
	}
	detail, err := json.Marshal(map[string]string{"username": e.Username})
	if err != nil {
		return fmt.Errorf("catat audit: %w", err)
	}
	_, err = p.Pool.Exec(ctx,
		`INSERT INTO audit_logs (occurred_at, user_id, facility_id, active_role, action, target, detail)
		 VALUES ($1, $2::uuid, $3, $4, $5, $6, $7)`,
		e.Waktu, uid, kosongNil(e.FacilityID), e.Peran, e.Aksi, e.Target, detail)
	if err != nil {
		return fmt.Errorf("catat audit: %w", err)
	}
	return nil
}

// Terbaru membaca n baris terakhir satu Puskesmas dalam 90 hari terakhir (filter tanggal untuk partition pruning).
func (p *Postgres) Terbaru(ctx context.Context, facilityID string, n int) ([]Entri, error) {
	rows, err := p.Pool.Query(ctx,
		`SELECT occurred_at, coalesce(user_id::text, ''), coalesce(detail->>'username', ''), coalesce(facility_id, ''),
		        coalesce(active_role, ''), action, coalesce(target, '')
		   FROM audit_logs
		  WHERE facility_id = $1 AND occurred_at >= now() - interval '90 days'
		  ORDER BY occurred_at DESC, id DESC LIMIT $2`, facilityID, n)
	if err != nil {
		return nil, fmt.Errorf("baca audit: %w", err)
	}
	defer rows.Close()
	var out []Entri
	for rows.Next() {
		var e Entri
		if err := rows.Scan(&e.Waktu, &e.UserID, &e.Username, &e.FacilityID, &e.Peran, &e.Aksi, &e.Target); err != nil {
			return nil, fmt.Errorf("baca audit: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("baca audit: %w", err)
	}
	return out, nil
}
