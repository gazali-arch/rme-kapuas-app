package apotek

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// petaGalatRetur menerjemahkan galat database retur ke galat domain. Galat lain dibungkus apa adanya.
func petaGalatRetur(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.ConstraintName {
	case "retur_obat_ranap_melebihi_serah":
		return ErrReturMelebihi
	case "retur_obat_ranap_batch_melebihi_alokasi":
		return ErrReturBatchMelebihi
	case "retur_obat_ranap_terima_melebihi_ajuan":
		return ErrReturLebihAjuan
	case "retur_obat_ranap_batch_bukan_apotek", "retur_obat_ranap_obat_tak_diajukan":
		return ErrReturBatchTidak
	case "retur_obat_ranap_pisah_tugas":
		return ErrReturSendiri
	case "retur_obat_ranap_batal_pengaju":
		return ErrReturBatalPengaju
	}
	return galatKebuntuan(err)
}

func returDariBaris(r kueri.ReturObatRanap) ReturObat {
	out := ReturObat{ID: r.ID, Unit: r.FacilityID, RawatID: r.RawatID, PermintaanID: r.PermintaanID, KunciSerah: r.KunciSerah,
		Status: r.Status, AlasanKode: r.AlasanKode, Alasan: r.Alasan, DiajukanOlehID: r.DiajukanOlehID, DiajukanOleh: r.DiajukanOleh,
		DiajukanPeran: r.DiajukanPeran, DiajukanAt: r.DiajukanAt, DiputusOlehID: r.DiputusOlehID, DiputusOleh: r.DiputusOleh,
		DiputusPeran: r.DiputusPeran, CatatanPutus: r.CatatanPutus}
	if r.DiputusAt != nil {
		out.DiputusAt = *r.DiputusAt
	}
	return out
}

// lengkapiRetur mengisi baris pengajuan dan baris penerimaan semua retur dengan dua kueri.
func lengkapiRetur(ctx context.Context, q *kueri.Queries, daftar []ReturObat) ([]ReturObat, error) {
	if len(daftar) == 0 {
		return daftar, nil
	}
	ids := make([]int64, len(daftar))
	indeks := map[int64]int{}
	for i, r := range daftar {
		ids[i] = r.ID
		indeks[r.ID] = i
	}
	baris, err := q.BarisReturObat(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("baca baris retur: %w", err)
	}
	for _, b := range baris {
		i := indeks[b.ReturID]
		daftar[i].Baris = append(daftar[i].Baris, BarisRetur{KFA: b.KfaKode, Nama: b.Nama, Jumlah: int(b.Jumlah)})
	}
	terima, err := q.TerimaReturObat(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("baca penerimaan retur: %w", err)
	}
	for _, t := range terima {
		i := indeks[t.ReturID]
		daftar[i].Terima = append(daftar[i].Terima, TerimaRetur{ID: t.ID, StokID: t.StokID, KFA: t.KfaKode, Batch: t.Batch, ED: t.Ed,
			Jumlah: int(t.Jumlah), KondisiInput: t.KondisiInput, Kondisi: t.Kondisi})
	}
	return daftar, nil
}

func muatSatuRetur(ctx context.Context, q *kueri.Queries, r kueri.ReturObatRanap) (ReturObat, error) {
	l, err := lengkapiRetur(ctx, q, []ReturObat{returDariBaris(r)})
	if err != nil {
		return ReturObat{}, err
	}
	return l[0], nil
}

func muatBanyakRetur(ctx context.Context, q *kueri.Queries, rows []kueri.ReturObatRanap) ([]ReturObat, error) {
	daftar := make([]ReturObat, 0, len(rows))
	for _, r := range rows {
		daftar = append(daftar, returDariBaris(r))
	}
	return lengkapiRetur(ctx, q, daftar)
}

// AjukanRetur menyimpan pengajuan dan barisnya di bawah kunci penyerahan, lalu memeriksa batas jumlah di database.
func (pg *Postgres) AjukanRetur(ctx context.Context, r ReturObat) (ReturObat, error) {
	tx, err := pg.Pool.Begin(ctx)
	if err != nil {
		return ReturObat{}, fmt.Errorf("mulai transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := kueri.New(tx)
	if err := q.KunciReturSerah(ctx, kueri.KunciReturSerahParams{FacilityID: r.Unit, KunciSerah: r.KunciSerah}); err != nil {
		return ReturObat{}, petaGalatRetur(fmt.Errorf("kunci penyerahan: %w", err))
	}
	baru, err := q.BuatReturObat(ctx, kueri.BuatReturObatParams{FacilityID: r.Unit, RawatID: r.RawatID, PermintaanID: r.PermintaanID,
		KunciSerah: r.KunciSerah, AlasanKode: r.AlasanKode, Alasan: r.Alasan, DiajukanOlehID: r.DiajukanOlehID, DiajukanOleh: r.DiajukanOleh,
		DiajukanPeran: r.DiajukanPeran})
	if err != nil {
		return ReturObat{}, petaGalatRetur(fmt.Errorf("buat retur: %w", err))
	}
	for _, b := range r.Baris {
		j, err := jmlCek(b.Jumlah)
		if err != nil {
			return ReturObat{}, err
		}
		if err := q.TambahBarisRetur(ctx, kueri.TambahBarisReturParams{ReturID: baru.ID, KfaKode: b.KFA, Nama: b.Nama, Jumlah: j}); err != nil {
			return ReturObat{}, petaGalatRetur(fmt.Errorf("tambah baris retur: %w", err))
		}
	}
	if err := q.CekReturSerah(ctx, kueri.CekReturSerahParams{FacilityID: r.Unit, KunciSerah: r.KunciSerah}); err != nil {
		return ReturObat{}, petaGalatRetur(fmt.Errorf("periksa batas retur: %w", err))
	}
	if err := tx.Commit(ctx); err != nil {
		return ReturObat{}, petaGalatRetur(fmt.Errorf("simpan retur: %w", err))
	}
	r.ID, r.Status, r.DiajukanAt = baru.ID, ReturDiajukan, baru.DiajukanAt
	return r, nil
}

// kunciRetur mengambil kunci penyerahan lalu mengunci baris retur, dengan urutan kunci yang sama di semua jalur tulis. Retur
// milik Puskesmas lain diperlakukan sebagai tidak ada.
func kunciRetur(ctx context.Context, q *kueri.Queries, unit string, id int64) (kueri.ReturObatRanap, error) {
	awal, err := q.BacaReturObat(ctx, kueri.BacaReturObatParams{ID: id, FacilityID: unit})
	if errors.Is(err, pgx.ErrNoRows) {
		return kueri.ReturObatRanap{}, ErrReturTidakAda
	}
	if err != nil {
		return kueri.ReturObatRanap{}, petaGalatRetur(fmt.Errorf("baca retur: %w", err))
	}
	if err := q.KunciReturSerah(ctx, kueri.KunciReturSerahParams{FacilityID: unit, KunciSerah: awal.KunciSerah}); err != nil {
		return kueri.ReturObatRanap{}, petaGalatRetur(fmt.Errorf("kunci penyerahan: %w", err))
	}
	h, err := q.KunciReturObat(ctx, kueri.KunciReturObatParams{ID: id, FacilityID: unit})
	if errors.Is(err, pgx.ErrNoRows) {
		return kueri.ReturObatRanap{}, ErrReturTidakAda
	}
	if err != nil {
		return kueri.ReturObatRanap{}, petaGalatRetur(fmt.Errorf("kunci retur: %w", err))
	}
	return h, nil
}

// putus memindahkan retur dari DIAJUKAN ke status akhir. syarat memeriksa kepala yang sudah terkunci; tambahan dijalankan
// sebelum perpindahan (mis. mencatat penerimaan) dan sesudah perpindahan batas jumlah diperiksa database.
func (pg *Postgres) putus(ctx context.Context, unit string, id int64, status string, p PutusanRetur,
	syarat func(h kueri.ReturObatRanap) error,
	tambahan func(q *kueri.Queries, h kueri.ReturObatRanap) (map[int64]int, error)) (HasilTerima, error) {
	tx, err := pg.Pool.Begin(ctx)
	if err != nil {
		return HasilTerima{}, fmt.Errorf("mulai transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := kueri.New(tx)
	h, err := kunciRetur(ctx, q, unit, id)
	if err != nil {
		return HasilTerima{}, err
	}
	if h.Status != ReturDiajukan {
		return HasilTerima{}, ErrReturSelesai
	}
	if err := syarat(h); err != nil {
		return HasilTerima{}, err
	}
	var hasil HasilTerima
	if tambahan != nil {
		if hasil.Tambah, err = tambahan(q, h); err != nil {
			return HasilTerima{}, err
		}
	}
	if _, err := q.PutusReturObat(ctx, kueri.PutusReturObatParams{Status: status, DiputusOlehID: p.OlehID, DiputusOleh: p.Nama,
		DiputusPeran: p.Peran, CatatanPutus: p.Catatan, ID: id, FacilityID: unit}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return HasilTerima{}, ErrReturSelesai
		}
		return HasilTerima{}, petaGalatRetur(fmt.Errorf("putuskan retur: %w", err))
	}
	if err := q.CekReturSerah(ctx, kueri.CekReturSerahParams{FacilityID: unit, KunciSerah: h.KunciSerah}); err != nil {
		return HasilTerima{}, petaGalatRetur(fmt.Errorf("periksa batas retur: %w", err))
	}
	akhir, err := q.BacaReturObat(ctx, kueri.BacaReturObatParams{ID: id, FacilityID: unit})
	if err != nil {
		return HasilTerima{}, petaGalatRetur(fmt.Errorf("baca retur: %w", err))
	}
	if hasil.Retur, err = muatSatuRetur(ctx, q, akhir); err != nil {
		return HasilTerima{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return HasilTerima{}, petaGalatRetur(fmt.Errorf("simpan putusan retur: %w", err))
	}
	return hasil, nil
}

// TerimaRetur mencatat hasil pemeriksaan fisik, menambah stok batch asal untuk baris LAYAK (mutasi MASUK_RETUR), dan
// memindahkan retur ke DITERIMA, semuanya dalam satu transaksi di bawah kunci penyerahan.
func (pg *Postgres) TerimaRetur(ctx context.Context, unit string, id int64, p PutusanRetur, terima []IsianTerima) (HasilTerima, error) {
	return pg.putus(ctx, unit, id, ReturDiterima, p,
		func(h kueri.ReturObatRanap) error {
			if h.DiajukanOlehID == p.OlehID {
				return ErrReturSendiri
			}
			return nil
		},
		func(q *kueri.Queries, h kueri.ReturObatRanap) (map[int64]int, error) {
			seen := map[int64]bool{}
			var ids []int64
			for _, t := range terima {
				if !seen[t.StokID] {
					seen[t.StokID] = true
					ids = append(ids, t.StokID)
				}
			}
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
			kunci, err := q.KunciBatchRetur(ctx, kueri.KunciBatchReturParams{Ids: ids, FacilityID: unit})
			if err != nil {
				return nil, petaGalatRetur(fmt.Errorf("kunci batch retur: %w", err))
			}
			saat := map[int64]int{}
			for _, b := range kunci {
				saat[b.ID] = int(b.Jumlah)
			}
			if len(saat) != len(ids) {
				return nil, ErrReturBatchTidak
			}
			tambah := map[int64]int{}
			for _, t := range terima {
				j, err := jmlCek(t.Jumlah)
				if err != nil {
					return nil, err
				}
				baris, err := q.CatatTerimaRetur(ctx, kueri.CatatTerimaReturParams{ReturID: h.ID, StokID: t.StokID, Jumlah: j, KondisiInput: t.Kondisi})
				if err != nil {
					return nil, petaGalatRetur(fmt.Errorf("catat penerimaan retur: %w", err))
				}
				if baris.Kondisi == KondisiLayak {
					tambah[t.StokID] += t.Jumlah
				}
			}
			keys := make([]int64, 0, len(tambah))
			for k := range tambah {
				keys = append(keys, k)
			}
			sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
			for _, stokID := range keys {
				n := tambah[stokID]
				if _, err := jmlCek(saat[stokID] + n); err != nil {
					return nil, err
				}
				if _, err := q.TambahJumlahStok(ctx, kueri.TambahJumlahStokParams{Tambah: int32(n), ID: stokID, FacilityID: unit}); err != nil { // #nosec G115 -- n <= 999 per baris, 40 baris
					return nil, petaGalatRetur(fmt.Errorf("tambah stok retur: %w", err))
				}
				kunciSerah, ket := h.KunciSerah, fmt.Sprintf("Retur rawat inap RT-%d", h.ID)
				if err := q.CatatMutasiStok(ctx, kueri.CatatMutasiStokParams{StokID: stokID, FacilityID: unit, EncounterID: &kunciSerah,
					Jumlah: int32(n), Jenis: JenisMasukRetur, Oleh: p.Nama, Keterangan: &ket}); err != nil { // #nosec G115 -- n <= 999 per baris, 40 baris
					return nil, petaGalatRetur(fmt.Errorf("catat mutasi retur: %w", err))
				}
			}
			return tambah, nil
		})
}

// TolakRetur memindahkan retur ke DITOLAK tanpa menyentuh stok.
func (pg *Postgres) TolakRetur(ctx context.Context, unit string, id int64, p PutusanRetur) (ReturObat, error) {
	h, err := pg.putus(ctx, unit, id, ReturDitolak, p, func(h kueri.ReturObatRanap) error {
		if h.DiajukanOlehID == p.OlehID {
			return ErrReturSendiri
		}
		return nil
	}, nil)
	return h.Retur, err
}

// BatalkanRetur memindahkan retur ke BATAL. Hanya akun pengaju yang boleh, dan dijalankan di bawah kunci penyerahan yang
// sama dengan penerimaan, jadi pembatalan dan penerimaan serentak tidak pernah sama-sama berhasil.
func (pg *Postgres) BatalkanRetur(ctx context.Context, unit string, id int64, p PutusanRetur) (ReturObat, error) {
	h, err := pg.putus(ctx, unit, id, ReturBatal, p, func(h kueri.ReturObatRanap) error {
		if h.DiajukanOlehID != p.OlehID {
			return ErrReturBatalPengaju
		}
		return nil
	}, nil)
	return h.Retur, err
}

// BacaRetur membaca satu retur milik Puskesmas.
func (pg *Postgres) BacaRetur(ctx context.Context, unit string, id int64) (ReturObat, error) {
	q := kueri.New(pg.Pool)
	r, err := q.BacaReturObat(ctx, kueri.BacaReturObatParams{ID: id, FacilityID: unit})
	if errors.Is(err, pgx.ErrNoRows) {
		return ReturObat{}, ErrReturTidakAda
	}
	if err != nil {
		return ReturObat{}, fmt.Errorf("baca retur: %w", err)
	}
	return muatSatuRetur(ctx, q, r)
}

// ReturMenunggu membaca pengajuan yang belum diputuskan.
func (pg *Postgres) ReturMenunggu(ctx context.Context, unit string) ([]ReturObat, error) {
	q := kueri.New(pg.Pool)
	rows, err := q.ReturObatMenunggu(ctx, unit)
	if err != nil {
		return nil, fmt.Errorf("baca retur menunggu: %w", err)
	}
	return muatBanyakRetur(ctx, q, rows)
}

// ReturRawat membaca seluruh retur satu rawat inap.
func (pg *Postgres) ReturRawat(ctx context.Context, unit, rawatID string) ([]ReturObat, error) {
	q := kueri.New(pg.Pool)
	rows, err := q.ReturObatRawat(ctx, kueri.ReturObatRawatParams{FacilityID: unit, RawatID: rawatID})
	if err != nil {
		return nil, fmt.Errorf("baca retur rawat inap: %w", err)
	}
	return muatBanyakRetur(ctx, q, rows)
}

// JatahRetur menghitung sisa yang dapat diretur per obat dan per batch dari catatan penyerahan. Aturan pemilihan baris sama
// dengan fungsi database retur_obat_ranap_serah (racikan, bahan racikan, dan tebus luar tidak termasuk); yang mengikat tetap
// pemeriksaan database.
func (pg *Postgres) JatahRetur(ctx context.Context, unit, kunciSerah string) ([]JatahObat, error) {
	q := kueri.New(pg.Pool)
	isi, err := q.IsiPenyerahanRetur(ctx, kueri.IsiPenyerahanReturParams{KunciSerah: kunciSerah, FacilityID: unit})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("baca penyerahan: %w", err)
	}
	var serah Penyerahan
	if err := json.Unmarshal(isi, &serah); err != nil {
		return nil, fmt.Errorf("baca penyerahan %s: %w", kunciSerah, err)
	}
	ajuan, err := q.ReturDiajukanKfa(ctx, kueri.ReturDiajukanKfaParams{FacilityID: unit, KunciSerah: kunciSerah})
	if err != nil {
		return nil, fmt.Errorf("baca retur diajukan: %w", err)
	}
	terima, err := q.ReturDiterimaBatch(ctx, kueri.ReturDiterimaBatchParams{FacilityID: unit, KunciSerah: kunciSerah})
	if err != nil {
		return nil, fmt.Errorf("baca retur diterima: %w", err)
	}
	peta := map[string]*JatahObat{}
	var urut []string
	for _, b := range serah.Baris {
		if b.Racikan || b.BahanRacik || b.TebusLuar {
			continue
		}
		for _, a := range b.Alokasi {
			if a.Jumlah <= 0 {
				continue
			}
			j := peta[b.KFA]
			if j == nil {
				j = &JatahObat{KFA: b.KFA, Nama: b.Nama}
				peta[b.KFA] = j
				urut = append(urut, b.KFA)
			}
			j.Diserahkan += a.Jumlah
			ada := false
			for i := range j.Batch {
				if j.Batch[i].StokID == a.BatchID {
					j.Batch[i].Diserahkan += a.Jumlah
					ada = true
				}
			}
			if !ada {
				j.Batch = append(j.Batch, JatahBatch{StokID: a.BatchID, Batch: a.Batch, ED: a.ED, Diserahkan: a.Jumlah})
			}
		}
	}
	for _, a := range ajuan {
		if j := peta[a.KfaKode]; j != nil {
			j.Diajukan = int(a.Jumlah)
		}
	}
	for _, t := range terima {
		if j := peta[t.KfaKode]; j != nil {
			j.Diterima += int(t.Jumlah)
			for i := range j.Batch {
				if j.Batch[i].StokID == t.StokID {
					j.Batch[i].Diterima += int(t.Jumlah)
				}
			}
		}
	}
	sort.Strings(urut)
	out := make([]JatahObat, 0, len(urut))
	for _, k := range urut {
		out = append(out, *peta[k])
	}
	return out, nil
}

// ReturLayakRawat membaca jumlah obat layak yang sudah diterima kembali per permintaan dan obat.
func (pg *Postgres) ReturLayakRawat(ctx context.Context, unit, rawatID string) ([]ReturLayak, error) {
	rows, err := kueri.New(pg.Pool).ReturLayakRawat(ctx, kueri.ReturLayakRawatParams{FacilityID: unit, RawatID: rawatID})
	if err != nil {
		return nil, fmt.Errorf("baca retur layak: %w", err)
	}
	out := make([]ReturLayak, 0, len(rows))
	for _, r := range rows {
		out = append(out, ReturLayak{PermintaanID: r.PermintaanID, KFA: r.KfaKode, Jumlah: int(r.Jumlah)})
	}
	return out, nil
}

// ReturTidakLayak membaca satu halaman obat retur diterima yang tidak layak pakai (per retur, terbaru dulu).
func (pg *Postgres) ReturTidakLayak(ctx context.Context, unit string, sebelumID int64, batas int) ([]ReturTidakLayak, error) {
	rows, err := kueri.New(pg.Pool).BarisTidakLayakUnit(ctx, kueri.BarisTidakLayakUnitParams{FacilityID: unit, SebelumID: sebelumID,
		Batas: int32(min(max(batas, 1), MaksHalamanTidakLayak))}) // #nosec G115 -- dibatasi 1..MaksHalamanTidakLayak
	if err != nil {
		return nil, fmt.Errorf("baca retur tidak layak: %w", err)
	}
	out := make([]ReturTidakLayak, 0, len(rows))
	for _, r := range rows {
		x := ReturTidakLayak{ReturID: r.ReturID, RawatID: r.RawatID, PermintaanID: r.PermintaanID, KFA: r.KfaKode, Batch: r.Batch,
			ED: r.Ed, Jumlah: int(r.Jumlah), Kondisi: r.Kondisi}
		if r.DiputusAt != nil {
			x.Waktu = *r.DiputusAt
		}
		out = append(out, x)
	}
	return out, nil
}
