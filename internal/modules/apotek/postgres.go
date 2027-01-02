package apotek

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres menyimpan stok dan penyerahan obat di PostgreSQL.
type Postgres struct {
	Pool *pgxpool.Pool
}

func jmlCek(n int) (int32, error) {
	if n < -1_000_000 || n > 1_000_000 {
		return 0, ErrBatasJumlah
	}
	return int32(n), nil // #nosec G115 -- telah divalidasi ±1 juta
}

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
	j, err := jmlCek(b.Jumlah)
	if err != nil {
		return 0, err
	}
	id, err := kueri.New(pg.Pool).TambahStokObat(ctx, kueri.TambahStokObatParams{FacilityID: b.Unit, KfaKode: b.KFA, Nama: b.Nama,
		Batch: b.Batch, Ed: b.ED, Jumlah: j, Lokasi: b.Lokasi})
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
		out = append(out, Batch{ID: r.ID, Unit: r.FacilityID, KFA: r.KfaKode, Nama: r.Nama, Batch: r.Batch, ED: r.Ed, Jumlah: int(r.Jumlah), Lokasi: r.Lokasi})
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

// galatKebuntuan memetakan kebuntuan (40P01) atau gagal serialisasi (40001) PostgreSQL menjadi ErrStokBerubah, yang aman diulang
// pengguna. Galat lain dikembalikan apa adanya.
func galatKebuntuan(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (pgErr.Code == "40P01" || pgErr.Code == "40001") {
		return ErrStokBerubah
	}
	return err
}

// kunciBatchLangkah mengunci batch asal semua langkah perpindahan menurut urutan baku (ED lalu ID) per lokasi, sebelum dipotong.
func kunciBatchLangkah(ctx context.Context, q *kueri.Queries, unit string, langkah []Langkah) error {
	perLokasi := map[string][]int64{}
	var urut []string
	for _, l := range langkah {
		if _, ada := perLokasi[l.AsalLokasi]; !ada {
			urut = append(urut, l.AsalLokasi)
		}
		perLokasi[l.AsalLokasi] = append(perLokasi[l.AsalLokasi], l.AsalID)
	}
	sort.Strings(urut)
	for _, lokasi := range urut {
		if _, err := q.KunciBatchStok(ctx, kueri.KunciBatchStokParams{Ids: perLokasi[lokasi], FacilityID: unit, Lokasi: lokasi}); err != nil {
			return fmt.Errorf("kunci batch asal: %w", err)
		}
	}
	return nil
}

// kunciBatchTujuan mengunci batch Apotek yang sudah ada (menurut kode KFA dan nomor batch) sebelum ditambah atau dipotong.
func kunciBatchTujuan(ctx context.Context, q *kueri.Queries, unit string, item []ItemSBBK) error {
	kunci := make([]string, 0, len(item))
	for _, it := range item {
		kunci = append(kunci, it.KFA+"|"+it.Batch)
	}
	if _, err := q.KunciBatchPasangan(ctx, kueri.KunciBatchPasanganParams{FacilityID: unit, Lokasi: LokasiApotek, Kunci: kunci}); err != nil {
		return fmt.Errorf("kunci batch tujuan: %w", err)
	}
	return nil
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
	// Semua batch yang akan dipotong dikunci lebih dulu menurut urutan baku (ED lalu ID), bukan menurut urutan baris resep.
	// Penerimaan retur mengunci batch dengan urutan yang sama, jadi dua transaksi tidak pernah saling menunggu dalam lingkaran.
	var kunci []int64
	for _, b := range p.Baris {
		for _, a := range b.Alokasi {
			kunci = append(kunci, a.BatchID)
		}
	}
	if len(kunci) > 0 {
		if _, err := q.KunciBatchStok(ctx, kueri.KunciBatchStokParams{Ids: kunci, FacilityID: p.Unit, Lokasi: p.Lokasi}); err != nil {
			return galatKebuntuan(fmt.Errorf("kunci batch: %w", err))
		}
	}
	for _, b := range p.Baris {
		for _, a := range b.Alokasi {
			j, err := jmlCek(a.Jumlah)
			if err != nil {
				return err
			}
			_, err = q.KurangiStokObat(ctx, kueri.KurangiStokObatParams{Jumlah: j, ID: a.BatchID, FacilityID: p.Unit, Lokasi: p.Lokasi})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrStokBerubah
			}
			if err != nil {
				return galatKebuntuan(fmt.Errorf("potong stok: %w", err))
			}
			if err := q.CatatMutasiStok(ctx, kueri.CatatMutasiStokParams{StokID: a.BatchID, FacilityID: p.Unit, EncounterID: &vid,
				Jumlah: -j, Jenis: JenisKeluarResep, Oleh: p.OlehNama}); err != nil {
				return galatKebuntuan(fmt.Errorf("catat mutasi: %w", err))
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

// Terima menambah batch baru atau menambah jumlah batch yang sama, lalu mencatat mutasi MASUK, dalam satu transaksi.
func (pg *Postgres) Terima(ctx context.Context, b Batch, keterangan, oleh string) (int64, error) {
	j, err := jmlCek(b.Jumlah)
	if err != nil {
		return 0, err
	}
	tx, err := pg.Pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("mulai transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := kueri.New(tx)
	ada, err := q.CariBatchObat(ctx, kueri.CariBatchObatParams{FacilityID: b.Unit, Lokasi: b.Lokasi, KfaKode: b.KFA, Batch: b.Batch})
	var id int64
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if id, err = q.TambahStokObat(ctx, kueri.TambahStokObatParams{FacilityID: b.Unit, KfaKode: b.KFA, Nama: b.Nama, Batch: b.Batch,
			Ed: b.ED, Jumlah: j, Lokasi: b.Lokasi}); err != nil {
			return 0, fmt.Errorf("tambah stok: %w", err)
		}
	case err != nil:
		return 0, fmt.Errorf("cari batch: %w", err)
	default:
		if b.KFA == "" && !strings.EqualFold(ada.Nama, b.Nama) {
			return 0, ErrBatchNamaBeda
		}
		if hariKe(ada.Ed) != hariKe(b.ED) {
			return 0, ErrEDBeda
		}
		if _, err := jmlCek(int(ada.Jumlah) + b.Jumlah); err != nil {
			return 0, err
		}
		id = ada.ID
		if _, err := q.TambahJumlahStok(ctx, kueri.TambahJumlahStokParams{Tambah: j, ID: id, FacilityID: b.Unit}); err != nil {
			return 0, fmt.Errorf("tambah jumlah stok: %w", err)
		}
	}
	if err := q.CatatMutasiStok(ctx, kueri.CatatMutasiStokParams{StokID: id, FacilityID: b.Unit, Jumlah: j, Jenis: JenisMasuk,
		Oleh: oleh, Keterangan: &keterangan}); err != nil {
		return 0, fmt.Errorf("catat mutasi: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("simpan penerimaan: %w", err)
	}
	return id, nil
}

// Koreksi menyetel jumlah batch dengan penguncian optimis (jumlah lama harus masih sama) dan mencatat selisihnya.
func (pg *Postgres) Koreksi(ctx context.Context, unit string, id int64, lama, baru int, jenis, alasan, oleh string) error {
	jLama, err := jmlCek(lama)
	if err != nil {
		return err
	}
	jBaru, err := jmlCek(baru)
	if err != nil {
		return err
	}
	jSelisih, err := jmlCek(baru - lama)
	if err != nil {
		return err
	}
	tx, err := pg.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("mulai transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := kueri.New(tx)
	_, err = q.SetJumlahStok(ctx, kueri.SetJumlahStokParams{Baru: jBaru, ID: id, FacilityID: unit, Lama: jLama})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrStokBerubah
	}
	if err != nil {
		return fmt.Errorf("setel stok: %w", err)
	}
	if err := q.CatatMutasiStok(ctx, kueri.CatatMutasiStokParams{StokID: id, FacilityID: unit, Jumlah: jSelisih, Jenis: jenis,
		Oleh: oleh, Keterangan: &alasan}); err != nil {
		return fmt.Errorf("catat mutasi: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("simpan koreksi: %w", err)
	}
	return nil
}

// EditCepat memperbarui nama obat, kode KFA, dan jumlah fisik dengan penguncian optimis.
// Bila jumlah berubah, mutasi KOREKSI ikut dicatat dalam transaksi yang sama.
func (pg *Postgres) EditCepat(ctx context.Context, unit string, id int64, nama, kfa string, lama, baru int, alasan, oleh string) error {
	jLama, err := jmlCek(lama)
	if err != nil {
		return err
	}
	jBaru, err := jmlCek(baru)
	if err != nil {
		return err
	}
	jSelisih, err := jmlCek(baru - lama)
	if err != nil {
		return err
	}
	tx, err := pg.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("mulai transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := kueri.New(tx)
	_, err = q.EditCepatStokObat(ctx, kueri.EditCepatStokObatParams{
		Nama: nama, KfaKode: kfa, Baru: jBaru, ID: id, FacilityID: unit, Lama: jLama,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrStokBerubah
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrBatchBentrok
	}
	if err != nil {
		return fmt.Errorf("edit cepat stok: %w", err)
	}
	if baru != lama {
		if err := q.CatatMutasiStok(ctx, kueri.CatatMutasiStokParams{
			StokID: id, FacilityID: unit, Jumlah: jSelisih, Jenis: JenisKoreksi, Oleh: oleh, Keterangan: &alasan,
		}); err != nil {
			return fmt.Errorf("catat mutasi edit cepat: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("simpan edit cepat: %w", err)
	}
	return nil
}

// MutasiTerbaru membaca mutasi Puskesmas sejak waktu tertentu, terbaru lebih dulu.
func (pg *Postgres) MutasiTerbaru(ctx context.Context, unit string, sejak time.Time, batas int) ([]Mutasi, error) {
	rows, err := kueri.New(pg.Pool).MutasiStokTerbaru(ctx, kueri.MutasiStokTerbaruParams{FacilityID: unit, Sejak: sejak, Batas: int32(min(max(batas, 1), 500))}) // #nosec G115 -- dibatasi 1..500
	if err != nil {
		return nil, fmt.Errorf("baca mutasi: %w", err)
	}
	out := make([]Mutasi, 0, len(rows))
	for _, r := range rows {
		out = append(out, Mutasi{Unit: unit, Waktu: r.Waktu, KFA: r.KfaKode, Nama: r.Nama, Batch: r.Batch, Jumlah: int(r.Jumlah),
			Jenis: r.Jenis, Oleh: r.Oleh, Keterangan: r.Keterangan, VID: r.EncounterID})
	}
	return out, nil
}

// RekapMutasi menjumlahkan mutasi per obat di dalam [awal, akhir) dan sesudah akhir.
func (pg *Postgres) RekapMutasi(ctx context.Context, unit string, awal, akhir time.Time) ([]RekapMutasi, error) {
	rows, err := kueri.New(pg.Pool).RekapMutasiObat(ctx, kueri.RekapMutasiObatParams{Akhir: akhir, FacilityID: unit, Awal: awal})
	if err != nil {
		return nil, fmt.Errorf("rekap mutasi: %w", err)
	}
	out := make([]RekapMutasi, 0, len(rows))
	for _, r := range rows {
		out = append(out, RekapMutasi{KFA: r.KfaKode, Nama: r.Nama, Masuk: int(r.Masuk), KeluarResep: int(r.KeluarResep),
			KeluarED: int(r.KeluarEd), Koreksi: int(r.Koreksi), MasukRetur: int(r.MasukRetur), Sesudah: int(r.Sesudah)})
	}
	return out, nil
}

// RekapPemakaian menjumlahkan pemakaian bersih pada rentang waktu: obat yang diserahkan untuk resep dikurangi obat layak yang
// kembali lewat retur rawat inap. Nilai bertanda (tidak dipotong di 0).
func (pg *Postgres) RekapPemakaian(ctx context.Context, unit string, sejak, sampai time.Time) ([]PemakaianObat, error) {
	rows, err := kueri.New(pg.Pool).RekapPemakaianStok(ctx, kueri.RekapPemakaianStokParams{
		FacilityID: unit, Sejak: sejak, Sampai: sampai,
	})
	if err != nil {
		return nil, fmt.Errorf("rekap pemakaian obat: %w", err)
	}
	out := make([]PemakaianObat, 0, len(rows))
	for _, row := range rows {
		out = append(out, PemakaianObat{KFA: row.KfaKode, Nama: row.Nama, Jumlah: int(row.Jumlah)})
	}
	return out, nil
}
