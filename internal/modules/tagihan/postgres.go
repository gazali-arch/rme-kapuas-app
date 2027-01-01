package tagihan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
)

// Postgres menyimpan tagihan rawat inap di tabel tagihan_ranap dan nomor_kuitansi_ranap (migrasi 00069). Tagihan tidak
// disimpan di memori: setiap pembacaan dan perubahan langsung ke database.
type Postgres struct{ Pool *pgxpool.Pool }

var _ Repositori = (*Postgres)(nil)

func dariBaris(r kueri.TagihanRanap) (Tagihan, error) {
	t := Tagihan{RawatID: r.RawatID, Unit: r.FacilityID, PasienID: r.PatientID, Penjamin: r.Penjamin, Status: r.Status, Total: int(r.Total),
		Metode: r.Metode, NomorKuitansi: r.NomorKuitansi, Versi: int(r.Versi), Dibuka: r.DibukaAt, Diubah: r.DiubahAt}
	if r.DibayarAt != nil {
		t.Dibayar = *r.DibayarAt
	}
	if err := json.Unmarshal(r.Items, &t.Items); err != nil {
		return Tagihan{}, fmt.Errorf("baca rincian tagihan %s: %w", r.RawatID, err)
	}
	if err := json.Unmarshal(r.Batal, &t.Batal); err != nil {
		return Tagihan{}, fmt.Errorf("baca riwayat batal tagihan %s: %w", r.RawatID, err)
	}
	return t, nil
}

// jsonItems dan jsonBatal selalu menghasilkan larik JSON (bukan null), sesuai CHECK tabel.
func jsonItems(items []Item) ([]byte, error) {
	if items == nil {
		items = []Item{}
	}
	b, err := json.Marshal(items)
	if err != nil {
		return nil, fmt.Errorf("kodekan rincian: %w", err)
	}
	return b, nil
}

func jsonBatal(batal []Batal) ([]byte, error) {
	if batal == nil {
		batal = []Batal{}
	}
	b, err := json.Marshal(batal)
	if err != nil {
		return nil, fmt.Errorf("kodekan riwayat batal: %w", err)
	}
	return b, nil
}

// Ambil membaca satu tagihan.
func (pg *Postgres) Ambil(ctx context.Context, rawatID string) (Tagihan, bool, error) {
	r, err := kueri.New(pg.Pool).TagihanRanapByID(ctx, rawatID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tagihan{}, false, nil
	}
	if err != nil {
		return Tagihan{}, false, fmt.Errorf("baca tagihan %s: %w", rawatID, err)
	}
	t, err := dariBaris(r)
	return t, err == nil, err
}

// Unit membaca tagihan satu Puskesmas menurut daftar ID rawat inap.
func (pg *Postgres) Unit(ctx context.Context, unit string, rawatIDs []string) (map[string]Tagihan, error) {
	out := map[string]Tagihan{}
	if len(rawatIDs) == 0 {
		return out, nil
	}
	rows, err := kueri.New(pg.Pool).TagihanRanapUnit(ctx, kueri.TagihanRanapUnitParams{FacilityID: unit, RawatIds: rawatIDs})
	if err != nil {
		return nil, fmt.Errorf("baca tagihan unit %s: %w", unit, err)
	}
	for _, r := range rows {
		t, err := dariBaris(r)
		if err != nil {
			return nil, err
		}
		out[t.RawatID] = t
	}
	return out, nil
}

// Buka membuat tagihan baru; idempoten terhadap pembukaan serentak (ON CONFLICT DO NOTHING).
func (pg *Postgres) Buka(ctx context.Context, t Tagihan) (Tagihan, bool, error) {
	items, err := jsonItems(t.Items)
	if err != nil {
		return Tagihan{}, false, err
	}
	n, err := kueri.New(pg.Pool).BukaTagihanRanap(ctx, kueri.BukaTagihanRanapParams{RawatID: t.RawatID, FacilityID: t.Unit, PatientID: t.PasienID,
		Penjamin: t.Penjamin, Status: t.Status, Items: items, Total: int32(t.Total), DibukaAt: t.Dibuka}) // #nosec G115 -- total dibatasi rincian (maks. puluhan juta)
	if err != nil {
		return Tagihan{}, false, fmt.Errorf("buka tagihan %s: %w", t.RawatID, err)
	}
	ada, ok, err := pg.Ambil(ctx, t.RawatID)
	if err != nil {
		return Tagihan{}, false, err
	}
	if !ok {
		return Tagihan{}, false, fmt.Errorf("tagihan %s tidak terbaca setelah dibuka", t.RawatID)
	}
	return ada, n == 1, nil
}

// Ubah membaca dan mengunci tagihan, menjalankan fn, lalu menulis hasilnya dan menaikkan versi dalam satu transaksi.
func (pg *Postgres) Ubah(ctx context.Context, rawatID string, fn func(t *Tagihan, beriNomor Penomor) error) (Tagihan, error) {
	tx, err := pg.Pool.Begin(ctx)
	if err != nil {
		return Tagihan{}, fmt.Errorf("mulai transaksi tagihan: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := kueri.New(tx)
	r, err := q.KunciTagihanRanap(ctx, rawatID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tagihan{}, ErrTidakAda
	}
	if err != nil {
		return Tagihan{}, fmt.Errorf("kunci tagihan %s: %w", rawatID, err)
	}
	lama, err := dariBaris(r)
	if err != nil {
		return Tagihan{}, err
	}
	baru := lama.Salin()
	penomor := func(unit string, waktu time.Time) (string, error) {
		n, err := q.NomorKuitansiRanapBerikut(ctx, kueri.NomorKuitansiRanapBerikutParams{FacilityID: unit, Periode: periode(waktu)})
		if err != nil {
			return "", fmt.Errorf("nomor kuitansi rawat inap: %w", err)
		}
		return FormatNomor(unit, waktu, int(n)), nil
	}
	if err := fn(&baru, penomor); err != nil {
		return Tagihan{}, err
	}
	items, err := jsonItems(baru.Items)
	if err != nil {
		return Tagihan{}, err
	}
	batal, err := jsonBatal(baru.Batal)
	if err != nil {
		return Tagihan{}, err
	}
	var dibayar *time.Time
	if !baru.Dibayar.IsZero() {
		d := baru.Dibayar
		dibayar = &d
	}
	baru.Versi = lama.Versi + 1
	tersimpan, err := q.UbahTagihanRanap(ctx, kueri.UbahTagihanRanapParams{Status: baru.Status, Items: items, Total: int32(baru.Total), Metode: baru.Metode, // #nosec G115 -- total dibatasi rincian
		NomorKuitansi: baru.NomorKuitansi, DibayarAt: dibayar, Batal: batal, VersiBaru: int32(baru.Versi), DiubahAt: baru.Diubah, // #nosec G115 -- versi kecil
		RawatID: rawatID, VersiLama: int32(lama.Versi)}) // #nosec G115 -- versi kecil
	if errors.Is(err, pgx.ErrNoRows) {
		return Tagihan{}, ErrBasi
	}
	if err != nil {
		return Tagihan{}, fmt.Errorf("simpan tagihan %s: %w", rawatID, err)
	}
	// Waktu bayar resmi adalah jam database (trigger menimpa nilai kiriman aplikasi); kembalikan nilai yang tersimpan.
	baru.Dibayar = time.Time{}
	if tersimpan != nil {
		baru.Dibayar = *tersimpan
	}
	if err := tx.Commit(ctx); err != nil {
		return Tagihan{}, fmt.Errorf("simpan tagihan %s: %w", rawatID, err)
	}
	return baru, nil
}
