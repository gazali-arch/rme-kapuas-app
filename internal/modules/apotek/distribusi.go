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
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/jackc/pgx/v5"
)

// Lokasi stok di dalam Puskesmas (migrasi 00023).
const LokasiApotek = ""

// LokasiDesa adalah sub-stok Pustu/UPKDK satu desa (PRD 3.2: sub-stok obat desa).
func LokasiDesa(kodeDesa string) string { return "desa:" + kodeDesa }

// lokasiKirim adalah obat yang sedang dalam perjalanan ke satu desa (sudah keluar dari Apotek, belum diterima Pustu).
func lokasiKirim(kodeDesa string) string { return "kirim:" + kodeDesa }

// Status distribusi.
const (
	StatusDikirim  = "DIKIRIM"
	StatusDiterima = "DITERIMA"
)

// ItemDistribusi adalah satu batch obat yang dikirim.
type ItemDistribusi struct {
	KFA    string    `json:"kfa"`
	Nama   string    `json:"nama"`
	Batch  string    `json:"batch"`
	ED     time.Time `json:"ed"`
	Jumlah int       `json:"jumlah"`
}

// Distribusi adalah satu pengiriman obat dari Apotek Puskesmas ke Pustu satu desa (serah terima dua langkah).
type Distribusi struct {
	ID           string           `json:"id"`
	Unit         string           `json:"facility_id"`
	Desa         string           `json:"desa_kode"`
	Status       string           `json:"status"`
	Item         []ItemDistribusi `json:"item"`
	DikirimOleh  string           `json:"dikirim_oleh"`
	Dikirim      time.Time        `json:"dikirim"`
	DiterimaOleh string           `json:"diterima_oleh,omitempty"`
	Diterima     time.Time        `json:"diterima,omitzero"`
}

// Total adalah jumlah seluruh satuan obat yang dikirim.
func (d Distribusi) Total() int {
	t := 0
	for _, x := range d.Item {
		t += x.Jumlah
	}
	return t
}

// Langkah adalah satu perpindahan stok antarlokasi (pasangan mutasi PINDAH).
type Langkah struct {
	AsalID       int64
	AsalLokasi   string
	TujuanLokasi string
	KFA, Nama    string
	Batch        string
	ED           time.Time
	Jumlah       int
	Oleh         string
}

// Galat distribusi yang boleh ditampilkan.
var (
	ErrDistribusiKosong = errors.New("isi jumlah obat yang dikirim, paling sedikit satu obat")
	ErrDistribusiJumlah = errors.New("jumlah kirim melebihi stok Apotek atau obat sudah kedaluwarsa")
	ErrDesaTujuan       = errors.New("pilih desa tujuan dari wilayah kerja Puskesmas ini")
	ErrDistribusiTidak  = errors.New("kiriman tidak ditemukan atau sudah diterima")
)

// cariBatch mencari batch pada lokasi. s.mu dipegang.
func (s *Store) cariBatch(unit, lokasi, kfa, batch string) *Batch {
	for _, b := range s.stok[unit] {
		if b.Lokasi == lokasi && b.KFA == kfa && b.Batch == batch {
			return b
		}
	}
	return nil
}

// terapkanPindah memindahkan stok di memori dan mencatat mutasinya. tujuanID dari database (0: buat baru di memori).
func (s *Store) terapkanPindah(unit string, l Langkah, tujuanID int64, waktu time.Time) {
	if asal := s.batch(unit, l.AsalID); asal != nil {
		asal.Jumlah -= l.Jumlah
	}
	tj := s.cariBatch(unit, l.TujuanLokasi, l.KFA, l.Batch)
	if tj == nil {
		if tujuanID == 0 {
			s.nextID++
			tujuanID = s.nextID
		}
		tj = &Batch{ID: tujuanID, Unit: unit, KFA: l.KFA, Nama: l.Nama, Batch: l.Batch, ED: l.ED, Lokasi: l.TujuanLokasi}
		s.stok[unit] = append(s.stok[unit], tj)
	}
	tj.Jumlah += l.Jumlah
	s.catatMutasi(Mutasi{Unit: unit, Waktu: waktu, KFA: l.KFA, Nama: l.Nama, Batch: l.Batch, Jumlah: -l.Jumlah, Jenis: JenisPindah,
		Oleh: l.Oleh, Keterangan: "ke " + namaLokasi(l.TujuanLokasi)})
	s.catatMutasi(Mutasi{Unit: unit, Waktu: waktu, KFA: l.KFA, Nama: l.Nama, Batch: l.Batch, Jumlah: l.Jumlah, Jenis: JenisPindah,
		Oleh: l.Oleh, Keterangan: "dari " + namaLokasi(l.AsalLokasi)})
}

func namaLokasi(l string) string {
	switch {
	case l == LokasiApotek:
		return "Apotek"
	case strings.HasPrefix(l, "desa:"):
		return "Pustu desa " + strings.TrimPrefix(l, "desa:")
	case strings.HasPrefix(l, "kirim:"):
		return "kiriman ke desa " + strings.TrimPrefix(l, "kirim:")
	}
	return l
}

// Kirim mencatat obat yang dikirim apoteker ke Pustu satu desa. Stok Apotek berkurang dan obat berada di lokasi
// "dalam perjalanan" sampai nakes Pustu menekan Terima. ambil: ID batch Apotek ke jumlah.
func (s *Store) Kirim(ctx context.Context, unit, desa string, ambil map[int64]int, nama string, oleh audit.Pelaku) (Distribusi, error) {
	if desa == "" {
		return Distribusi{}, ErrDesaTujuan
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.Now().Truncate(time.Microsecond)
	s.distUrut++
	d := Distribusi{ID: fmt.Sprintf("DO-%s-%s-%d", strings.ToUpper(strings.TrimPrefix(unit, "pkm-")), now.In(time.UTC).Format("20060102T150405.000000"), s.distUrut),
		Unit: unit, Desa: desa, Status: StatusDikirim, DikirimOleh: nama, Dikirim: now}
	ids := make([]int64, 0, len(ambil))
	for id, n := range ambil {
		if n > 0 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) == 0 {
		return Distribusi{}, ErrDistribusiKosong
	}
	var langkah []Langkah
	for _, id := range ids {
		b := s.batch(unit, id)
		n := ambil[id]
		if b == nil || b.Lokasi != LokasiApotek || n > b.Jumlah || n > 100_000 || b.Kedaluwarsa(now) {
			return Distribusi{}, ErrDistribusiJumlah
		}
		if tj := s.cariBatch(unit, lokasiKirim(desa), b.KFA, b.Batch); tj != nil && hariKe(tj.ED) != hariKe(b.ED) {
			return Distribusi{}, ErrEDBeda
		}
		langkah = append(langkah, Langkah{AsalID: b.ID, AsalLokasi: LokasiApotek, TujuanLokasi: lokasiKirim(desa), KFA: b.KFA, Nama: b.Nama,
			Batch: b.Batch, ED: b.ED, Jumlah: n, Oleh: nama})
		d.Item = append(d.Item, ItemDistribusi{KFA: b.KFA, Nama: b.Nama, Batch: b.Batch, ED: b.ED, Jumlah: n})
	}
	tujuan := make([]int64, len(langkah))
	if s.simpan != nil {
		var err error
		if tujuan, err = s.simpan.Kirim(ctx, d, langkah); err != nil {
			return Distribusi{}, fmt.Errorf("simpan distribusi: %w", err)
		}
	}
	for i, l := range langkah {
		s.terapkanPindah(unit, l, tujuan[i], now)
	}
	cp := d
	s.distribusi = append(s.distribusi, &cp)
	s.rj.Lk.Catat(oleh, "DISTRIBUSI obat ke Pustu", fmt.Sprintf("%s desa %s %d satuan", d.ID, desa, d.Total()))
	return d, nil
}

// TerimaKiriman dicatat nakes Pustu saat obat sampai: obat pindah dari lokasi "dalam perjalanan" ke sub-stok desa.
func (s *Store) TerimaKiriman(ctx context.Context, unit, desa, id, nama string, oleh audit.Pelaku) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var d *Distribusi
	for _, x := range s.distribusi {
		if x.ID == id && x.Unit == unit && x.Desa == desa && x.Status == StatusDikirim {
			d = x
		}
	}
	if d == nil {
		return ErrDistribusiTidak
	}
	var langkah []Langkah
	for _, it := range d.Item {
		b := s.cariBatch(unit, lokasiKirim(desa), it.KFA, it.Batch)
		if b == nil || b.Jumlah < it.Jumlah {
			return ErrStokBerubah
		}
		if tj := s.cariBatch(unit, LokasiDesa(desa), it.KFA, it.Batch); tj != nil && hariKe(tj.ED) != hariKe(it.ED) {
			return ErrEDBeda
		}
		langkah = append(langkah, Langkah{AsalID: b.ID, AsalLokasi: lokasiKirim(desa), TujuanLokasi: LokasiDesa(desa), KFA: it.KFA, Nama: it.Nama,
			Batch: it.Batch, ED: it.ED, Jumlah: it.Jumlah, Oleh: nama})
	}
	now := s.Now().Truncate(time.Microsecond)
	baru := *d
	baru.Status, baru.DiterimaOleh, baru.Diterima = StatusDiterima, nama, now
	tujuan := make([]int64, len(langkah))
	if s.simpan != nil {
		var err error
		if tujuan, err = s.simpan.TerimaKiriman(ctx, baru, langkah); err != nil {
			return fmt.Errorf("simpan penerimaan kiriman: %w", err)
		}
	}
	for i, l := range langkah {
		s.terapkanPindah(unit, l, tujuan[i], now)
	}
	*d = baru
	s.rj.Lk.Catat(oleh, "TERIMA kiriman obat Pustu", fmt.Sprintf("%s desa %s %d satuan", d.ID, desa, d.Total()))
	return nil
}

// DistribusiUnit mengembalikan kiriman obat Puskesmas (desa kosong: semua desa), terbaru lebih dulu.
func (s *Store) DistribusiUnit(unit, desa string) []Distribusi {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Distribusi
	for i := len(s.distribusi) - 1; i >= 0; i-- {
		x := s.distribusi[i]
		if x.Unit == unit && (desa == "" || x.Desa == desa) {
			cp := *x
			cp.Item = append([]ItemDistribusi(nil), x.Item...)
			out = append(out, cp)
		}
	}
	return out
}

// pindahTx memindahkan satu batch antarlokasi di dalam transaksi dan mencatat pasangan mutasi PINDAH.
func pindahTx(ctx context.Context, q *kueri.Queries, unit string, l Langkah) (int64, error) {
	j, err := jmlCek(l.Jumlah)
	if err != nil {
		return 0, err
	}
	if _, err := q.KurangiStokObat(ctx, kueri.KurangiStokObatParams{Jumlah: j, ID: l.AsalID, FacilityID: unit, Lokasi: l.AsalLokasi}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrStokBerubah
		}
		return 0, fmt.Errorf("potong stok asal: %w", err)
	}
	var id int64
	ada, err := q.CariBatchObat(ctx, kueri.CariBatchObatParams{FacilityID: unit, Lokasi: l.TujuanLokasi, KfaKode: l.KFA, Batch: l.Batch})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if id, err = q.TambahStokObat(ctx, kueri.TambahStokObatParams{FacilityID: unit, KfaKode: l.KFA, Nama: l.Nama, Batch: l.Batch,
			Ed: l.ED, Jumlah: j, Lokasi: l.TujuanLokasi}); err != nil {
			return 0, fmt.Errorf("tambah stok tujuan: %w", err)
		}
	case err != nil:
		return 0, fmt.Errorf("cari batch tujuan: %w", err)
	default:
		if hariKe(ada.Ed) != hariKe(l.ED) {
			return 0, ErrEDBeda
		}
		if _, err := jmlCek(int(ada.Jumlah) + l.Jumlah); err != nil {
			return 0, err
		}
		id = ada.ID
		if _, err := q.TambahJumlahStok(ctx, kueri.TambahJumlahStokParams{Tambah: j, ID: id, FacilityID: unit}); err != nil {
			return 0, fmt.Errorf("tambah stok tujuan: %w", err)
		}
	}
	keAsal, keTujuan := "ke "+namaLokasi(l.TujuanLokasi), "dari "+namaLokasi(l.AsalLokasi)
	if err := q.CatatMutasiStok(ctx, kueri.CatatMutasiStokParams{StokID: l.AsalID, FacilityID: unit, Jumlah: -j, Jenis: JenisPindah,
		Oleh: l.Oleh, Keterangan: &keAsal}); err != nil {
		return 0, fmt.Errorf("catat mutasi keluar: %w", err)
	}
	if err := q.CatatMutasiStok(ctx, kueri.CatatMutasiStokParams{StokID: id, FacilityID: unit, Jumlah: j, Jenis: JenisPindah,
		Oleh: l.Oleh, Keterangan: &keTujuan}); err != nil {
		return 0, fmt.Errorf("catat mutasi masuk: %w", err)
	}
	return id, nil
}

// Kirim menyimpan distribusi dan memindahkan stok ke lokasi dalam perjalanan dalam satu transaksi.
func (pg *Postgres) Kirim(ctx context.Context, d Distribusi, langkah []Langkah) ([]int64, error) {
	ids, err := pg.kirim(ctx, d, langkah)
	return ids, galatKebuntuan(err)
}

func (pg *Postgres) kirim(ctx context.Context, d Distribusi, langkah []Langkah) ([]int64, error) {
	isi, err := json.Marshal(d.Item)
	if err != nil {
		return nil, fmt.Errorf("kodekan distribusi: %w", err)
	}
	tx, err := pg.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("mulai transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := kueri.New(tx)
	if err := kunciBatchLangkah(ctx, q, d.Unit, langkah); err != nil {
		return nil, err
	}
	out := make([]int64, 0, len(langkah))
	for _, l := range langkah {
		id, err := pindahTx(ctx, q, d.Unit, l)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	if err := q.SimpanDistribusiObat(ctx, kueri.SimpanDistribusiObatParams{ID: d.ID, FacilityID: d.Unit, DesaKode: d.Desa, Isi: isi,
		DikirimOleh: d.DikirimOleh, DikirimAt: d.Dikirim}); err != nil {
		return nil, fmt.Errorf("simpan distribusi: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("simpan distribusi: %w", err)
	}
	return out, nil
}

// TerimaKiriman menandai distribusi diterima dan memindahkan stok ke sub-stok desa dalam satu transaksi.
func (pg *Postgres) TerimaKiriman(ctx context.Context, d Distribusi, langkah []Langkah) ([]int64, error) {
	ids, err := pg.terimaKiriman(ctx, d, langkah)
	return ids, galatKebuntuan(err)
}

func (pg *Postgres) terimaKiriman(ctx context.Context, d Distribusi, langkah []Langkah) ([]int64, error) {
	tx, err := pg.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("mulai transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := kueri.New(tx)
	oleh, waktu := d.DiterimaOleh, d.Diterima
	n, err := q.TerimaDistribusiObat(ctx, kueri.TerimaDistribusiObatParams{DiterimaOleh: &oleh, DiterimaAt: &waktu, ID: d.ID, FacilityID: d.Unit, DesaKode: d.Desa})
	if err != nil {
		return nil, fmt.Errorf("terima distribusi: %w", err)
	}
	if n != 1 {
		return nil, ErrDistribusiTidak
	}
	out := make([]int64, 0, len(langkah))
	for _, l := range langkah {
		id, err := pindahTx(ctx, q, d.Unit, l)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("terima distribusi: %w", err)
	}
	return out, nil
}

// MuatDistribusi membaca distribusi sejak waktu tertentu.
func (pg *Postgres) MuatDistribusi(ctx context.Context, sejak time.Time) ([]Distribusi, error) {
	rows, err := kueri.New(pg.Pool).DistribusiObatSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("baca distribusi: %w", err)
	}
	out := make([]Distribusi, 0, len(rows))
	for _, r := range rows {
		d := Distribusi{ID: r.ID, Unit: r.FacilityID, Desa: r.DesaKode, Status: r.Status, DikirimOleh: r.DikirimOleh, Dikirim: r.DikirimAt,
			DiterimaOleh: r.DiterimaOleh}
		if r.DiterimaAt != nil {
			d.Diterima = *r.DiterimaAt
		}
		if err := json.Unmarshal(r.Isi, &d.Item); err != nil {
			return nil, fmt.Errorf("baca distribusi %s: %w", r.ID, err)
		}
		out = append(out, d)
	}
	return out, nil
}
