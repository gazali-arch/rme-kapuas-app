package ranap

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres menyimpan rawat inap di tabel rawat_inap.
type Postgres struct{ Pool *pgxpool.Pool }

// Simpan menyisipkan atau memperbarui rawat inap; database menolak perubahan setelah pasien pulang.
func (pg *Postgres) Simpan(ctx context.Context, r Rawat) error {
	b, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("kodekan rawat inap %s: %w", r.ID, err)
	}
	var pulangAt *time.Time
	if r.Pulang != nil {
		t := r.Pulang.Waktu
		pulangAt = &t
	}
	err = kueri.New(pg.Pool).SimpanRawatInap(ctx, kueri.SimpanRawatInapParams{ID: r.ID, Nomor: int32(min(max(r.Nomor, 0), 1<<30)), // #nosec G115 -- nomor urut dibatasi
		FacilityID: r.Unit, PatientID: r.PasienID, AsalEncounterID: r.AsalVID, MasukAt: r.Masuk, Isi: b, Pulang: r.Pulang != nil, PulangAt: pulangAt})
	if err != nil {
		return fmt.Errorf("simpan rawat inap %s: %w", r.ID, err)
	}
	return nil
}

// Muat membaca pasien yang masih dirawat dan yang masuk sejak waktu tertentu.
func (pg *Postgres) Muat(ctx context.Context, sejak time.Time) ([]Rawat, error) {
	rows, err := kueri.New(pg.Pool).RawatInapSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("baca rawat inap: %w", err)
	}
	out := make([]Rawat, 0, len(rows))
	for _, x := range rows {
		var r Rawat
		if err := json.Unmarshal(x.Isi, &r); err != nil {
			return nil, fmt.Errorf("baca rawat inap %s: %w", x.ID, err)
		}
		out = append(out, r)
	}
	return out, nil
}

// NomorTerakhir mengembalikan nomor urut rawat inap terbesar.
func (pg *Postgres) NomorTerakhir(ctx context.Context) (int, error) {
	n, err := kueri.New(pg.Pool).NomorRawatInapTerakhir(ctx)
	if err != nil {
		return 0, fmt.Errorf("nomor rawat inap: %w", err)
	}
	return int(n), nil
}
