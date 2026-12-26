package dokumen

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Postgres menyimpan surat sakit di tabel surat_sakit (migrasi 00062). Tabelnya append-only.
type Postgres struct{ Pool *pgxpool.Pool }

// TambahSuratSakit menyisipkan satu surat. Nomor ganda ditolak UNIQUE (facility_id, tahun, urut).
func (pg *Postgres) TambahSuratSakit(ctx context.Context, s SuratSakit) error {
	err := kueri.New(pg.Pool).TambahSuratSakit(ctx, kueri.TambahSuratSakitParams{
		Nomor: s.Nomor, FacilityID: s.Unit, Tahun: int32(s.Tahun), Urut: int32(s.Urut), EncounterID: s.VID, VisitedAt: s.Kunjungan, // #nosec G115 -- tahun dan urut kecil
		PasienID: s.PasienID, LamaHari: int32(s.LamaHari), Mulai: s.Mulai, CantumDx: s.CantumDx, // #nosec G115 -- 1..14 oleh validasi dan CHECK
		DokterID: s.DokterID, DokterNama: s.DokterNama, DokterPeran: s.DokterPeran, TerbitAt: s.Terbit, Sidik: s.Sidik,
	})
	if err != nil {
		return fmt.Errorf("sisip surat sakit %s: %w", s.Nomor, err)
	}
	return nil
}

// MuatSuratSakit membaca seluruh surat sakit.
func (pg *Postgres) MuatSuratSakit(ctx context.Context) ([]SuratSakit, error) {
	rows, err := kueri.New(pg.Pool).SuratSakitSemua(ctx)
	if err != nil {
		return nil, fmt.Errorf("baca surat sakit: %w", err)
	}
	out := make([]SuratSakit, 0, len(rows))
	for _, x := range rows {
		out = append(out, SuratSakit{Nomor: x.Nomor, Unit: x.FacilityID, Tahun: int(x.Tahun), Urut: int(x.Urut), VID: x.EncounterID,
			Kunjungan: x.VisitedAt.In(loket.WIB), PasienID: x.PasienID, LamaHari: int(x.LamaHari),
			Mulai: tanggalUTC(x.Mulai), CantumDx: x.CantumDx, DokterID: x.DokterID, DokterNama: x.DokterNama, DokterPeran: x.DokterPeran,
			Terbit: x.TerbitAt.In(loket.WIB), Sidik: x.Sidik})
	}
	return out, nil
}
