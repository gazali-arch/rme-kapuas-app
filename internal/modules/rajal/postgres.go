package rajal

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres menyimpan pemeriksaan ke tabel pemeriksaan.
type Postgres struct {
	Pool *pgxpool.Pool
}

// isi adalah bentuk jsonb kolom pemeriksaan.isi.
type isi struct {
	Fields    map[string]string   `json:"fields"`
	Multi     map[string][]string `json:"multi,omitempty"`
	Dx        []Dx                `json:"diagnosis,omitempty"`
	Resep     []Resep             `json:"resep,omitempty"`
	Diabaikan []string            `json:"peringatan_diabaikan,omitempty"`
	Templates []string            `json:"template,omitempty"`
}

// SimpanPemeriksaan menyisipkan atau memperbarui pemeriksaan. Database menolak perubahan bila sudah selesai.
func (pg *Postgres) SimpanPemeriksaan(ctx context.Context, e Encounter, visitedAt time.Time) error {
	b, err := json.Marshal(isi{e.Fields, e.Multi, e.Dx, e.Resep, e.Diabaikan, e.Templates})
	if err != nil {
		return fmt.Errorf("kodekan pemeriksaan %s: %w", e.VID, err)
	}
	var selesaiAt *time.Time
	if e.Selesai {
		t := e.SelesaiAt
		selesaiAt = &t
	}
	_, err = pg.Pool.Exec(ctx, `
		INSERT INTO pemeriksaan (encounter_id, visited_at, isi, selesai, selesai_at) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (encounter_id) DO UPDATE SET
		    isi = EXCLUDED.isi, selesai = EXCLUDED.selesai, selesai_at = EXCLUDED.selesai_at, updated_at = now()`,
		e.VID, visitedAt, b, e.Selesai, selesaiAt)
	if err != nil {
		return fmt.Errorf("simpan pemeriksaan %s: %w", e.VID, err)
	}
	return nil
}

// MuatPemeriksaan membaca pemeriksaan sejak waktu tertentu.
func (pg *Postgres) MuatPemeriksaan(ctx context.Context, sejak time.Time) ([]Encounter, error) {
	rows, err := pg.Pool.Query(ctx, `
		SELECT encounter_id, isi, selesai, selesai_at FROM pemeriksaan WHERE visited_at >= $1 ORDER BY visited_at`, sejak)
	if err != nil {
		return nil, fmt.Errorf("baca pemeriksaan: %w", err)
	}
	defer rows.Close()
	var out []Encounter
	for rows.Next() {
		var e Encounter
		var b []byte
		var selesaiAt *time.Time
		if err := rows.Scan(&e.VID, &b, &e.Selesai, &selesaiAt); err != nil {
			return nil, fmt.Errorf("baca pemeriksaan: %w", err)
		}
		var x isi
		if err := json.Unmarshal(b, &x); err != nil {
			return nil, fmt.Errorf("baca isi pemeriksaan %s: %w", e.VID, err)
		}
		e.Fields, e.Multi, e.Dx, e.Resep, e.Diabaikan, e.Templates = x.Fields, x.Multi, x.Dx, x.Resep, x.Diabaikan, x.Templates
		if selesaiAt != nil {
			e.SelesaiAt = *selesaiAt
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("baca pemeriksaan: %w", err)
	}
	return out, nil
}
