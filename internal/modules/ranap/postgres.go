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

// SimpanTriase menyisipkan atau memperbarui triase satu kunjungan UGD.
func (pg *Postgres) SimpanTriase(ctx context.Context, c CatatTriase, visitedAt time.Time) error {
	b, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("kodekan triase %s: %w", c.VID, err)
	}
	if err := kueri.New(pg.Pool).SimpanTriaseIGD(ctx, kueri.SimpanTriaseIGDParams{EncounterID: c.VID, VisitedAt: visitedAt, FacilityID: c.Unit, Isi: b}); err != nil {
		return fmt.Errorf("simpan triase %s: %w", c.VID, err)
	}
	return nil
}

// MuatTriase membaca triase kunjungan sejak waktu tertentu.
func (pg *Postgres) MuatTriase(ctx context.Context, sejak time.Time) ([]CatatTriase, error) {
	rows, err := kueri.New(pg.Pool).TriaseIGDSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("baca triase: %w", err)
	}
	out := make([]CatatTriase, 0, len(rows))
	for _, x := range rows {
		var c CatatTriase
		if err := json.Unmarshal(x.Isi, &c); err != nil {
			return nil, fmt.Errorf("baca triase %s: %w", x.EncounterID, err)
		}
		out = append(out, c)
	}
	return out, nil
}

// SimpanKlaim menyisipkan atau memperbarui berkas klaim; database menolak perubahan setelah ditandai siap.
func (pg *Postgres) SimpanKlaim(ctx context.Context, k Klaim) error {
	b, err := json.Marshal(k)
	if err != nil {
		return fmt.Errorf("kodekan klaim %s: %w", k.RawatID, err)
	}
	var siapAt *time.Time
	if k.Siap {
		t := k.SiapAt
		siapAt = &t
	}
	if err := kueri.New(pg.Pool).SimpanKlaimRanap(ctx, kueri.SimpanKlaimRanapParams{RawatID: k.RawatID, FacilityID: k.Unit, Isi: b, Siap: k.Siap, SiapAt: siapAt}); err != nil {
		return fmt.Errorf("simpan klaim %s: %w", k.RawatID, err)
	}
	return nil
}

// MuatKlaim membaca seluruh berkas klaim.
func (pg *Postgres) MuatKlaim(ctx context.Context) ([]Klaim, error) {
	rows, err := kueri.New(pg.Pool).KlaimRanapSemua(ctx)
	if err != nil {
		return nil, fmt.Errorf("baca klaim rawat inap: %w", err)
	}
	out := make([]Klaim, 0, len(rows))
	for _, x := range rows {
		var k Klaim
		if err := json.Unmarshal(x.Isi, &k); err != nil {
			return nil, fmt.Errorf("baca klaim %s: %w", x.RawatID, err)
		}
		out = append(out, k)
	}
	return out, nil
}
