package loket

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres menyimpan pasien ke tabel patients dan kunjungan ke encounters (berpartisi menurut visited_at).
type Postgres struct {
	Pool *pgxpool.Pool
}

func kosongNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// SimpanPasien menyisipkan atau memperbarui satu pasien.
func (pg *Postgres) SimpanPasien(ctx context.Context, p Pasien) error {
	var tgl *time.Time
	if !p.TglLahir.IsZero() {
		t := p.TglLahir
		tgl = &t
	}
	var umur *int
	if p.UmurPerkiraan > 0 {
		u := p.UmurPerkiraan
		umur = &u
	}
	status := p.StatusBPJS
	if status == "" {
		status = "-"
	}
	_, err := pg.Pool.Exec(ctx, `
		INSERT INTO patients (id, no_rm, nik, nama, jk, tempat_lahir, tgl_lahir, umur_perkiraan, alamat, desa, telepon,
		                      wa_opt_in, no_bpjs, status_bpjs, darurat, verifikasi)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		ON CONFLICT (id) DO UPDATE SET
		    nik = EXCLUDED.nik, nama = EXCLUDED.nama, jk = EXCLUDED.jk, tempat_lahir = EXCLUDED.tempat_lahir,
		    tgl_lahir = EXCLUDED.tgl_lahir, umur_perkiraan = EXCLUDED.umur_perkiraan, alamat = EXCLUDED.alamat,
		    desa = EXCLUDED.desa, telepon = EXCLUDED.telepon, wa_opt_in = EXCLUDED.wa_opt_in, no_bpjs = EXCLUDED.no_bpjs,
		    status_bpjs = EXCLUDED.status_bpjs, darurat = EXCLUDED.darurat, verifikasi = EXCLUDED.verifikasi,
		    updated_at = now()`,
		p.ID, p.NoRM, kosongNil(p.NIK), p.Nama, kosongNil(p.JK), kosongNil(p.TempatLahir), tgl, umur, kosongNil(p.Alamat),
		kosongNil(p.Desa), kosongNil(p.Telepon), p.WAOptIn, kosongNil(p.NoBPJS), status, p.Darurat, kosongNil(p.Verifikasi))
	if err != nil {
		return fmt.Errorf("simpan pasien %s: %w", p.ID, err)
	}
	return nil
}

// SimpanKunjungan menyisipkan atau memperbarui satu kunjungan. Rincian pembayaran disimpan sebagai jsonb.
func (pg *Postgres) SimpanKunjungan(ctx context.Context, k Kunjungan, unitID string) error {
	bayar, err := json.Marshal(k.Bayar)
	if err != nil {
		return fmt.Errorf("kodekan pembayaran %s: %w", k.ID, err)
	}
	_, err = pg.Pool.Exec(ctx, `
		INSERT INTO encounters (id, visited_at, facility_id, patient_id, tanggal, poli_kode, nakes, penjamin, jenis,
		                        nomor_antrean, status, prioritas, pembayaran)
		VALUES ($1, $2, $3, $4, $5::date, $6, $7, $8, $9, $10, $11, $12, $13)
		ON CONFLICT (id, visited_at) DO UPDATE SET
		    nakes = EXCLUDED.nakes, status = EXCLUDED.status, prioritas = EXCLUDED.prioritas,
		    pembayaran = EXCLUDED.pembayaran, updated_at = now()`,
		k.ID, k.Daftar, unitID, k.PasienID, k.Tanggal, k.PoliKode, kosongNil(k.Nakes), k.Penjamin, k.Jenis,
		k.Nomor, k.Status, k.Prioritas, bayar)
	if err != nil {
		return fmt.Errorf("simpan kunjungan %s: %w", k.ID, err)
	}
	return nil
}

// Muat membaca semua pasien dan kunjungan sejak waktu tertentu.
func (pg *Postgres) Muat(ctx context.Context, sejak time.Time) ([]Pasien, []KunjunganUnit, error) {
	rows, err := pg.Pool.Query(ctx, `
		SELECT id, no_rm, coalesce(nik, ''), nama, coalesce(jk, ''), coalesce(tempat_lahir, ''), tgl_lahir,
		       coalesce(umur_perkiraan, 0), coalesce(alamat, ''), coalesce(desa, ''), coalesce(telepon, ''), wa_opt_in,
		       coalesce(no_bpjs, ''), status_bpjs, darurat, coalesce(verifikasi, '')
		  FROM patients ORDER BY id`)
	if err != nil {
		return nil, nil, fmt.Errorf("baca pasien: %w", err)
	}
	var pas []Pasien
	for rows.Next() {
		var p Pasien
		var tgl *time.Time
		if err := rows.Scan(&p.ID, &p.NoRM, &p.NIK, &p.Nama, &p.JK, &p.TempatLahir, &tgl, &p.UmurPerkiraan, &p.Alamat,
			&p.Desa, &p.Telepon, &p.WAOptIn, &p.NoBPJS, &p.StatusBPJS, &p.Darurat, &p.Verifikasi); err != nil {
			rows.Close()
			return nil, nil, fmt.Errorf("baca pasien: %w", err)
		}
		if tgl != nil {
			p.TglLahir = *tgl
		}
		pas = append(pas, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("baca pasien: %w", err)
	}

	rows, err = pg.Pool.Query(ctx, `
		SELECT id, visited_at, facility_id, patient_id, to_char(tanggal, 'YYYY-MM-DD'), poli_kode, coalesce(nakes, ''),
		       penjamin, jenis, nomor_antrean, status, prioritas, pembayaran
		  FROM encounters WHERE visited_at >= $1 ORDER BY visited_at, id`, sejak)
	if err != nil {
		return nil, nil, fmt.Errorf("baca kunjungan: %w", err)
	}
	defer rows.Close()
	var kun []KunjunganUnit
	for rows.Next() {
		var k KunjunganUnit
		var bayar []byte
		if err := rows.Scan(&k.ID, &k.Daftar, &k.UnitID, &k.PasienID, &k.Tanggal, &k.PoliKode, &k.Nakes, &k.Penjamin,
			&k.Jenis, &k.Nomor, &k.Status, &k.Prioritas, &bayar); err != nil {
			return nil, nil, fmt.Errorf("baca kunjungan: %w", err)
		}
		if err := json.Unmarshal(bayar, &k.Bayar); err != nil {
			return nil, nil, fmt.Errorf("baca pembayaran %s: %w", k.ID, err)
		}
		k.Daftar = k.Daftar.In(WIB)
		kun = append(kun, k)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("baca kunjungan: %w", err)
	}
	return pas, kun, nil
}

// TarifBerlaku membaca master tarif yang berlaku pada tanggal tertentu, menurut urutan lampiran Perda.
func (pg *Postgres) TarifBerlaku(ctx context.Context, tgl time.Time) ([]Tarif, error) {
	rows, err := pg.Pool.Query(ctx, `
		SELECT kode, kelompok, uraian, satuan, tarif, coalesce(catatan, ''), to_char(lower(berlaku), 'YYYY-MM-DD')
		  FROM tarif_layanan WHERE berlaku @> $1::date ORDER BY urutan`, tgl.In(WIB).Format("2006-01-02"))
	if err != nil {
		return nil, fmt.Errorf("baca tarif: %w", err)
	}
	defer rows.Close()
	var out []Tarif
	for rows.Next() {
		var t Tarif
		if err := rows.Scan(&t.Kode, &t.Kelompok, &t.Uraian, &t.Satuan, &t.Tarif, &t.Catatan, &t.BerlakuSejak); err != nil {
			return nil, fmt.Errorf("baca tarif: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("baca tarif: %w", err)
	}
	return out, nil
}
