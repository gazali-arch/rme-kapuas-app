package rajal

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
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
	TTD       *TandaTangan        `json:"tanda_tangan,omitempty"`
}

// SimpanPemeriksaan menyisipkan atau memperbarui pemeriksaan. Database menolak perubahan bila sudah selesai.
func (pg *Postgres) SimpanPemeriksaan(ctx context.Context, e Encounter, visitedAt time.Time) error {
	b, err := json.Marshal(isi{e.Fields, e.Multi, e.Dx, e.Resep, e.Diabaikan, e.Templates, e.TTD})
	if err != nil {
		return fmt.Errorf("kodekan pemeriksaan %s: %w", e.VID, err)
	}
	var selesaiAt *time.Time
	if e.Selesai {
		t := e.SelesaiAt
		selesaiAt = &t
	}
	err = kueri.New(pg.Pool).SimpanPemeriksaan(ctx, kueri.SimpanPemeriksaanParams{
		EncounterID: e.VID, VisitedAt: visitedAt, Isi: b, Selesai: e.Selesai, SelesaiAt: selesaiAt,
	})
	if err != nil {
		return fmt.Errorf("simpan pemeriksaan %s: %w", e.VID, err)
	}
	return nil
}

// MuatPemeriksaan membaca pemeriksaan sejak waktu tertentu.
func (pg *Postgres) MuatPemeriksaan(ctx context.Context, sejak time.Time) ([]Encounter, error) {
	rows, err := kueri.New(pg.Pool).PemeriksaanSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("baca pemeriksaan: %w", err)
	}
	out := make([]Encounter, 0, len(rows))
	for _, r := range rows {
		e := Encounter{VID: r.EncounterID, Selesai: r.Selesai}
		var x isi
		if err := json.Unmarshal(r.Isi, &x); err != nil {
			return nil, fmt.Errorf("baca isi pemeriksaan %s: %w", r.EncounterID, err)
		}
		e.Fields, e.Multi, e.Dx, e.Resep, e.Diabaikan, e.Templates, e.TTD = x.Fields, x.Multi, x.Dx, x.Resep, x.Diabaikan, x.Templates, x.TTD
		if r.SelesaiAt != nil {
			e.SelesaiAt = *r.SelesaiAt
		}
		out = append(out, e)
	}
	return out, nil
}
