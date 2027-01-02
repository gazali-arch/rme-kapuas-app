package tagihan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
func (pg *Postgres) Ubah(ctx context.Context, rawatID string, fn func(t *Tagihan, beriNomor Penomor) error, efek *EfekDokumen) (Tagihan, error) {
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
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "42501" {
		// Bisa penolakan aturan (batal di hari lain) atau salah hak rme_app; pesan pemakai netral, rinciannya di log server.
		log.Printf("tagihan %s: ditolak database (42501): %s", rawatID, pe.Message)
		return Tagihan{}, fmt.Errorf("%w (%s)", ErrDitolakDatabase, rawatID)
	}
	if err != nil {
		return Tagihan{}, fmt.Errorf("simpan tagihan %s: %w", rawatID, err)
	}
	// Waktu bayar resmi adalah jam database (trigger menimpa nilai kiriman aplikasi); kembalikan nilai yang tersimpan.
	baru.Dibayar = time.Time{}
	if tersimpan != nil {
		baru.Dibayar = *tersimpan
	}
	if err := efekRegistri(ctx, q, lama, baru, efek); err != nil {
		return Tagihan{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Tagihan{}, fmt.Errorf("simpan tagihan %s: %w", rawatID, err)
	}
	return baru, nil
}

// efekRegistri menerapkan efek registri QR di transaksi yang sama dengan perubahan tagihan: kuitansi baru didaftarkan
// (idempoten per kode) dan kuitansi yang dibatalkan ditandai DIBATALKAN untuk SEMUA baris (versi kunci HMAC) nomor itu.
// Penjaga constraint trigger 00070 memeriksa hasilnya saat COMMIT.
func efekRegistri(ctx context.Context, q *kueri.Queries, lama, baru Tagihan, efek *EfekDokumen) error {
	bayar := lama.Status != StatusLunas && baru.Status == StatusLunas
	batal := lama.Status == StatusLunas && baru.Status != StatusLunas
	if !bayar && !batal {
		return nil
	}
	if efek == nil || efek.Kode == nil {
		return ErrDokumenWajib
	}
	if bayar {
		dibayar := baru.Dibayar
		if err := q.DaftarkanDokumenTerbit(ctx, kueri.DaftarkanDokumenTerbitParams{
			Kode: efek.Kode(baru.NomorKuitansi), Jenis: efek.Jenis, Nomor: baru.NomorKuitansi, FacilityID: baru.Unit, Judul: efek.Judul,
			Faskes: efek.Faskes, TerbitAt: dibayar, NamaSamar: efek.NamaSamar, Ditandatangani: true, Penandatangan: efek.Penandatangan,
			Peran: efek.Peran, Waktu: &dibayar, SidikSah: true, KunciVersi: efek.KunciVersi, Status: "SAH",
		}); err != nil {
			return fmt.Errorf("%w: daftarkan kuitansi %s: %v", ErrRegistri, baru.NomorKuitansi, err)
		}
		return nil
	}
	waktu := baru.Diubah
	if _, err := q.UbahStatusDokumenTerbit(ctx, kueri.UbahStatusDokumenTerbitParams{Status: "DIBATALKAN", StatusAt: &waktu,
		AlasanStatus: efek.AlasanBatal, Jenis: efek.Jenis, Nomor: lama.NomorKuitansi, FacilityID: lama.Unit}); err != nil {
		return fmt.Errorf("%w: tandai kuitansi %s batal: %v", ErrRegistri, lama.NomorKuitansi, err)
	}
	return nil
}

// PastikanTerdaftar mendaftarkan KWR untuk tagihan LUNAS di bawah kunci baris tagihan; lihat Repositori.
func (pg *Postgres) PastikanTerdaftar(ctx context.Context, rawatID string, efek *EfekDokumen) (Tagihan, error) {
	if efek == nil || efek.Kode == nil {
		return Tagihan{}, ErrDokumenWajib
	}
	tx, err := pg.Pool.Begin(ctx)
	if err != nil {
		return Tagihan{}, fmt.Errorf("mulai transaksi pendaftaran KWR: %w", err)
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
	t, err := dariBaris(r)
	if err != nil {
		return Tagihan{}, err
	}
	if t.Status != StatusLunas || t.NomorKuitansi == "" {
		return Tagihan{}, ErrBukanLunas
	}
	if err := efekRegistri(ctx, q, Tagihan{Status: StatusBelum}, t, efek); err != nil {
		return Tagihan{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Tagihan{}, fmt.Errorf("simpan pendaftaran KWR %s: %w", rawatID, err)
	}
	return t, nil
}

// PerNomor membaca tagihan menurut nomor kuitansi aktif.
func (pg *Postgres) PerNomor(ctx context.Context, unit, nomor string) (Tagihan, bool, error) {
	r, err := kueri.New(pg.Pool).TagihanRanapByNomor(ctx, kueri.TagihanRanapByNomorParams{FacilityID: unit, NomorKuitansi: nomor})
	if errors.Is(err, pgx.ErrNoRows) {
		return Tagihan{}, false, nil
	}
	if err != nil {
		return Tagihan{}, false, fmt.Errorf("baca tagihan menurut nomor: %w", err)
	}
	t, err := dariBaris(r)
	return t, err == nil, err
}

// Hari membaca data rekap kas dalam satu transaksi baca-saja REPEATABLE READ, supaya tiga bagiannya satu pandangan.
func (pg *Postgres) Hari(ctx context.Context, unit string, dari, sampai time.Time) (HariKas, error) {
	tx, err := pg.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return HariKas{}, fmt.Errorf("mulai transaksi rekap: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := kueri.New(tx)
	var out HariKas
	lunas, err := q.TagihanRanapLunasHari(ctx, kueri.TagihanRanapLunasHariParams{FacilityID: unit, Dari: &dari, Sampai: &sampai})
	if err != nil {
		return HariKas{}, fmt.Errorf("baca tagihan lunas hari itu: %w", err)
	}
	for _, r := range lunas {
		t, err := dariBaris(r)
		if err != nil {
			return HariKas{}, err
		}
		out.Lunas = append(out.Lunas, t)
	}
	batal, err := q.TagihanRanapBatalHari(ctx, kueri.TagihanRanapBatalHariParams{FacilityID: unit, Dari: dari, Sampai: sampai})
	if err != nil {
		return HariKas{}, fmt.Errorf("baca tagihan batal hari itu: %w", err)
	}
	for _, r := range batal {
		t, err := dariBaris(r)
		if err != nil {
			return HariKas{}, err
		}
		out.Batal = append(out.Batal, t)
	}
	n, err := q.HitungTagihanRanapJKNHari(ctx, kueri.HitungTagihanRanapJKNHariParams{FacilityID: unit, Dari: dari, Sampai: sampai})
	if err != nil {
		return HariKas{}, fmt.Errorf("hitung tagihan JKN hari itu: %w", err)
	}
	out.JKN = int(n)
	return out, nil
}
