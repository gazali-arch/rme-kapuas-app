package kop

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
)

// Postgres menyimpan kop surat di tabel kop_surat (migrasi 00063). Tabelnya append-only.
type Postgres struct{ Pool *pgxpool.Pool }

// Tambah menyisipkan satu versi. Versi ganda per Puskesmas ditolak UNIQUE.
func (pg *Postgres) Tambah(ctx context.Context, k Konfigurasi) error {
	err := kueri.New(pg.Pool).TambahKopSurat(ctx, kueri.TambahKopSuratParams{
		FacilityID: k.Unit, Versi: int32(k.Versi), Model: k.Model, // #nosec G115 -- versi kecil
		TeksPemerintah: k.Pemerintah, TeksDinas: k.Dinas, NamaTampil: k.Nama, Alamat: k.Alamat, Telepon: k.Telepon,
		Email: k.Email, Situs: k.Situs, TampilKode: k.TampilKode, LogoKiri: k.LogoKiri, LogoKanan: k.LogoKanan, Logo: k.Logo,
		DiubahAt: k.Diubah, DiubahOleh: k.Oleh,
	})
	if err != nil {
		return fmt.Errorf("sisip kop surat %s versi %d: %w", k.Unit, k.Versi, err)
	}
	return nil
}

// Muat membaca versi tertinggi tiap Puskesmas.
func (pg *Postgres) Muat(ctx context.Context) ([]Konfigurasi, error) {
	rows, err := kueri.New(pg.Pool).KopSuratTerbaru(ctx)
	if err != nil {
		return nil, fmt.Errorf("baca kop surat: %w", err)
	}
	out := make([]Konfigurasi, 0, len(rows))
	for _, x := range rows {
		out = append(out, Konfigurasi{
			Isian: Isian{Model: x.Model, Pemerintah: x.TeksPemerintah, Dinas: x.TeksDinas, Nama: x.NamaTampil, Alamat: x.Alamat,
				Telepon: x.Telepon, Email: x.Email, Situs: x.Situs, TampilKode: x.TampilKode, LogoKiri: x.LogoKiri, LogoKanan: x.LogoKanan},
			Unit: x.FacilityID, Versi: int(x.Versi), Logo: x.Logo, Diubah: x.DiubahAt, Oleh: x.DiubahOleh,
		})
	}
	return out, nil
}
