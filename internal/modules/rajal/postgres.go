package rajal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres menyimpan pemeriksaan ke tabel pemeriksaan.
type Postgres struct {
	Pool *pgxpool.Pool
}

// isi adalah bentuk jsonb kolom pemeriksaan.isi.
type isi struct {
	Fields    map[string]string   `json:"fields"`
	Multi     map[string][]string `json:"multi,omitempty"`
	Dx        []Dx                `json:"diagnosis,omitempty"`
	Resep     []Resep             `json:"resep,omitempty"`
	Diabaikan []string            `json:"peringatan_diabaikan,omitempty"`
	Templates []string            `json:"template,omitempty"`
	TTD       *TandaTangan        `json:"tanda_tangan,omitempty"`
	Tindakan  []Tindakan          `json:"tindakan,omitempty"`
	// PemeriksaID memuat UserID dokter pemeriksa; field baru di jsonb, tanpa migrasi (data lama kosong).
	PemeriksaID string `json:"pemeriksa_id,omitempty"`
}

// SimpanPemeriksaan menyisipkan atau memperbarui pemeriksaan. Database menolak perubahan bila sudah selesai.
func (pg *Postgres) SimpanPemeriksaan(ctx context.Context, e Encounter, visitedAt time.Time) error {
	b, err := json.Marshal(isi{e.Fields, e.Multi, e.Dx, e.Resep, e.Diabaikan, e.Templates, e.TTD, e.Tindakan, e.PemeriksaID})
	if err != nil {
		return fmt.Errorf("kodekan pemeriksaan %s: %w", e.VID, err)
	}
	var selesaiAt *time.Time
	if e.Selesai {
		t := e.SelesaiAt
		selesaiAt = &t
	}
	err = kueri.New(pg.Pool).SimpanPemeriksaan(ctx, kueri.SimpanPemeriksaanParams{
		EncounterID: e.VID, VisitedAt: visitedAt, Isi: b, Selesai: e.Selesai, SelesaiAt: selesaiAt,
	})
	if err != nil {
		return fmt.Errorf("simpan pemeriksaan %s: %w", e.VID, err)
	}
	return nil
}

// MuatPemeriksaan membaca pemeriksaan sejak waktu tertentu.
func (pg *Postgres) MuatPemeriksaan(ctx context.Context, sejak time.Time) ([]Encounter, error) {
	rows, err := kueri.New(pg.Pool).PemeriksaanSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("baca pemeriksaan: %w", err)
	}
	out := make([]Encounter, 0, len(rows))
	for _, r := range rows {
		e := Encounter{VID: r.EncounterID, Selesai: r.Selesai}
		var x isi
		if err := json.Unmarshal(r.Isi, &x); err != nil {
			return nil, fmt.Errorf("baca isi pemeriksaan %s: %w", r.EncounterID, err)
		}
		e.Fields, e.Multi, e.Dx, e.Resep, e.Diabaikan, e.Templates, e.TTD = x.Fields, x.Multi, x.Dx, x.Resep, x.Diabaikan, x.Templates, x.TTD
		e.Tindakan = x.Tindakan
		e.PemeriksaID = x.PemeriksaID
		if r.SelesaiAt != nil {
			e.SelesaiAt = *r.SelesaiAt
		}
		out = append(out, e)
	}
	return out, nil
}

// ArsipKunjungan adalah satu kunjungan arsip beserta isi pemeriksaannya.
type ArsipKunjungan struct {
	K      loket.Kunjungan
	UnitID string
	E      Encounter
	// Addenda adalah addendum kunjungan itu, berurutan ID.
	Addenda []Addendum
}

// ArsipRM membaca riwayat kunjungan pasien dari database (di luar jendela memori).
type ArsipRM interface {
	RiwayatLama(ctx context.Context, pasienID string, sejak, sampai time.Time, batas int) ([]ArsipKunjungan, error)
}

// RiwayatLama membaca kunjungan pasien di semua Puskesmas dalam rentang [sejak, sampai), terbaru lebih dulu.
func (pg *Postgres) RiwayatLama(ctx context.Context, pasienID string, sejak, sampai time.Time, batas int) ([]ArsipKunjungan, error) {
	rows, err := kueri.New(pg.Pool).RiwayatKunjunganPasien(ctx, kueri.RiwayatKunjunganPasienParams{
		PatientID: pasienID, Sejak: sejak, Sampai: sampai, Batas: int32(min(max(batas, 1), 1000)), // #nosec G115 -- dibatasi 1..1000
	})
	if err != nil {
		return nil, fmt.Errorf("baca arsip rekam medis: %w", err)
	}
	out := make([]ArsipKunjungan, 0, len(rows))
	for _, r := range rows {
		a := ArsipKunjungan{UnitID: r.FacilityID, K: loket.Kunjungan{ID: r.ID, PasienID: pasienID, PoliKode: r.PoliKode, Nakes: r.Nakes,
			Penjamin: r.Penjamin, Jenis: r.Jenis, Nomor: r.NomorAntrean, Tanggal: r.Tanggal, Daftar: r.VisitedAt.In(loket.WIB), Status: r.Status}}
		var x isi
		if err := json.Unmarshal(r.Isi, &x); err != nil {
			return nil, fmt.Errorf("baca isi pemeriksaan %s: %w", r.ID, err)
		}
		a.E = Encounter{VID: r.ID, Fields: x.Fields, Multi: x.Multi, Dx: x.Dx, Resep: x.Resep, Diabaikan: x.Diabaikan,
			Templates: x.Templates, TTD: x.TTD, Tindakan: x.Tindakan, PemeriksaID: x.PemeriksaID, Selesai: r.Selesai}
		if a.E.Fields == nil {
			a.E.Fields = map[string]string{}
		}
		if r.SelesaiAt != nil {
			a.E.SelesaiAt = *r.SelesaiAt
		}
		out = append(out, a)
	}
	add, err := kueri.New(pg.Pool).AddendumPasien(ctx, kueri.AddendumPasienParams{PasienID: pasienID, Sejak: sejak, Sampai: sampai})
	if err != nil {
		return nil, fmt.Errorf("baca addendum pasien: %w", err)
	}
	per := map[string][]Addendum{}
	for _, x := range add {
		per[x.EncounterID] = append(per[x.EncounterID], dariBarisAddendum(x))
	}
	for i := range out {
		out[i].Addenda = per[out[i].K.ID]
	}
	return out, nil
}

func dariBarisAddendum(x kueri.MedicalRecordAmendment) Addendum {
	return Addendum{ID: x.ID, VID: x.EncounterID, Unit: x.FacilityID, PasienID: x.PasienID, UserID: x.DibuatOleh, Nama: x.Nama,
		Peran: x.Peran, Waktu: x.Waktu.In(loket.WIB), Alasan: x.Alasan, Isi: x.Isi, Bagian: x.Bagian, Metode: x.TtdMetode,
		Sidik: x.TtdSidik, Token: x.TokenFormulir}
}

// TambahAddendum menyisipkan satu addendum. Database menolak UPDATE, DELETE, dan TRUNCATE tabelnya. Kiriman ulang dengan
// token formulir yang sama tidak menambah baris: yang dikembalikan adalah baris yang sudah ada dan baru=false.
func (pg *Postgres) TambahAddendum(ctx context.Context, a Addendum, visitedAt time.Time) (Addendum, bool, error) {
	q := kueri.New(pg.Pool)
	id, err := q.TambahAddendum(ctx, kueri.TambahAddendumParams{
		EncounterID: a.VID, VisitedAt: visitedAt, FacilityID: a.Unit, PasienID: a.PasienID, DibuatOleh: a.UserID, Nama: a.Nama,
		Peran: a.Peran, Waktu: a.Waktu, Alasan: a.Alasan, Isi: a.Isi, Bagian: a.Bagian, TtdMetode: a.Metode, TtdSidik: a.Sidik,
		TokenFormulir: a.Token,
	})
	switch {
	case err == nil:
		a.ID = id
		return a, true, nil
	case errors.Is(err, pgx.ErrNoRows): // ON CONFLICT DO NOTHING: token sudah dipakai
		ada, err := q.AddendumByToken(ctx, kueri.AddendumByTokenParams{EncounterID: a.VID, TokenFormulir: a.Token, VisitedAt: visitedAt})
		if err != nil {
			return Addendum{}, false, fmt.Errorf("baca addendum token %s: %w", a.VID, err)
		}
		return dariBarisAddendum(ada), false, nil
	default:
		return Addendum{}, false, fmt.Errorf("simpan addendum %s: %w", a.VID, err)
	}
}

// UnitKunjunganArsip mengembalikan unit kunjungan yang sudah di luar jendela memori (visited_at < sebelum).
func (pg *Postgres) UnitKunjunganArsip(ctx context.Context, vid string, sebelum time.Time) (string, bool, error) {
	unit, err := kueri.New(pg.Pool).UnitKunjunganArsip(ctx, kueri.UnitKunjunganArsipParams{ID: vid, Sebelum: sebelum})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("baca unit kunjungan arsip: %w", err)
	}
	return unit, true, nil
}

// MuatAddendum membaca addendum kunjungan sejak waktu tertentu, berurutan ID.
func (pg *Postgres) MuatAddendum(ctx context.Context, sejak time.Time) ([]Addendum, error) {
	rows, err := kueri.New(pg.Pool).AddendumSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("baca addendum: %w", err)
	}
	out := make([]Addendum, 0, len(rows))
	for _, x := range rows {
		out = append(out, dariBarisAddendum(x))
	}
	return out, nil
}
