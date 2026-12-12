package apotek

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres menyimpan stok dan penyerahan obat di PostgreSQL.
type Postgres struct {
	Pool *pgxpool.Pool
}

func jml(n int) int32 { return int32(min(max(n, -1_000_000), 1_000_000)) } // #nosec G115 -- dibatasi ±1 juta

// AdaStok menyatakan apakah tabel stok sudah berisi.
func (pg *Postgres) AdaStok(ctx context.Context) (bool, error) {
	ada, err := kueri.New(pg.Pool).AdaStokObat(ctx)
	if err != nil {
		return false, fmt.Errorf("periksa stok: %w", err)
	}
	return ada, nil
}

// TambahStok menambah satu batch.
func (pg *Postgres) TambahStok(ctx context.Context, b Batch) (int64, error) {
	id, err := kueri.New(pg.Pool).TambahStokObat(ctx, kueri.TambahStokObatParams{FacilityID: b.Unit, KfaKode: b.KFA, Nama: b.Nama,
		Batch: b.Batch, Ed: b.ED, Jumlah: jml(b.Jumlah)})
	if err != nil {
		return 0, fmt.Errorf("tambah stok %s %s: %w", b.KFA, b.Batch, err)
	}
	return id, nil
}

// MuatStok membaca seluruh stok.
func (pg *Postgres) MuatStok(ctx context.Context) ([]Batch, error) {
	rows, err := kueri.New(pg.Pool).SemuaStokObat(ctx)
	if err != nil {
		return nil, fmt.Errorf("baca stok: %w", err)
	}
	out := make([]Batch, 0, len(rows))
	for _, r := range rows {
		out = append(out, Batch{ID: r.ID, Unit: r.FacilityID, KFA: r.KfaKode, Nama: r.Nama, Batch: r.Batch, ED: r.Ed, Jumlah: int(r.Jumlah)})
	}
	return out, nil
}

// MuatPenyerahan membaca penyerahan sejak waktu tertentu.
func (pg *Postgres) MuatPenyerahan(ctx context.Context, sejak time.Time) ([]Penyerahan, error) {
	rows, err := kueri.New(pg.Pool).PenyerahanObatSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("baca penyerahan: %w", err)
	}
	out := make([]Penyerahan, 0, len(rows))
	for _, r := range rows {
		var p Penyerahan
		if err := json.Unmarshal(r.Isi, &p); err != nil {
			return nil, fmt.Errorf("baca penyerahan %s: %w", r.EncounterID, err)
		}
		out = append(out, p)
	}
	return out, nil
}

// Serahkan memotong stok setiap alokasi, mencatat mutasi KELUAR_RESEP, dan menyimpan penyerahan dalam satu
// transaksi. Potongan memakai UPDATE bersyarat: bila stok di database sudah tidak cukup (diubah proses lain),
// seluruh transaksi dibatalkan dengan ErrStokBerubah.
func (pg *Postgres) Serahkan(ctx context.Context, p Penyerahan, visitedAt time.Time) error {
	isi, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("kodekan penyerahan: %w", err)
	}
	tx, err := pg.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("mulai transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := kueri.New(tx)
	vid := p.VID
	for _, b := range p.Baris {
		for _, a := range b.Alokasi {
			_, err := q.KurangiStokObat(ctx, kueri.KurangiStokObatParams{Jumlah: jml(a.Jumlah), ID: a.BatchID, FacilityID: p.Unit})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrStokBerubah
			}
			if err != nil {
				return fmt.Errorf("potong stok: %w", err)
			}
			if err := q.CatatMutasiStok(ctx, kueri.CatatMutasiStokParams{StokID: a.BatchID, FacilityID: p.Unit, EncounterID: &vid,
				Jumlah: -jml(a.Jumlah), Jenis: "KELUAR_RESEP", Oleh: p.OlehNama}); err != nil {
				return fmt.Errorf("catat mutasi: %w", err)
			}
		}
	}
	if err := q.SimpanPenyerahanObat(ctx, kueri.SimpanPenyerahanObatParams{EncounterID: p.VID, VisitedAt: visitedAt, FacilityID: p.Unit,
		Isi: isi, DiserahkanOleh: p.OlehNama, DiserahkanAt: p.Waktu}); err != nil {
		return fmt.Errorf("simpan penyerahan: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("simpan penyerahan: %w", err)
	}
	return nil
}
