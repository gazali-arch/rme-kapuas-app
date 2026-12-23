package loket

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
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

func nolNil(n int) *int32 {
	if n <= 0 {
		return nil
	}
	v := int32(n) // #nosec G115 -- umur perkiraan 0..130 (dijaga CHECK database)
	return &v
}

func isi(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// SimpanPasien menyisipkan atau memperbarui satu pasien.
func (pg *Postgres) SimpanPasien(ctx context.Context, p Pasien) error {
	var tgl *time.Time
	if !p.TglLahir.IsZero() {
		t := p.TglLahir
		tgl = &t
	}
	status := p.StatusBPJS
	if status == "" {
		status = "-"
	}
	err := kueri.New(pg.Pool).SimpanPasien(ctx, kueri.SimpanPasienParams{
		ID: p.ID, NoRm: p.NoRM, Nik: kosongNil(p.NIK), Nama: p.Nama, Jk: kosongNil(p.JK), TempatLahir: kosongNil(p.TempatLahir),
		TglLahir: tgl, UmurPerkiraan: nolNil(p.UmurPerkiraan), Alamat: kosongNil(p.Alamat), Desa: kosongNil(p.Desa),
		Telepon: kosongNil(p.Telepon), WaOptIn: p.WAOptIn, NoBpjs: kosongNil(p.NoBPJS), StatusBpjs: status, Darurat: p.Darurat,
		Verifikasi: kosongNil(p.Verifikasi), NikIbu: kosongNil(p.NIKIbu), NamaIbu: kosongNil(p.NamaIbu), NamaWali: kosongNil(p.NamaWali),
	})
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
	tgl, err := time.Parse("2006-01-02", k.Tanggal)
	if err != nil {
		return fmt.Errorf("tanggal kunjungan %s: %w", k.ID, err)
	}
	err = kueri.New(pg.Pool).SimpanKunjungan(ctx, kueri.SimpanKunjunganParams{
		ID: k.ID, VisitedAt: k.Daftar, FacilityID: unitID, PatientID: k.PasienID, Tanggal: tgl, PoliKode: k.PoliKode,
		Nakes: kosongNil(k.Nakes), Penjamin: k.Penjamin, Jenis: k.Jenis, NomorAntrean: k.Nomor, Status: k.Status,
		Prioritas: k.Prioritas, Pembayaran: bayar, TitikLayanan: k.TitikLayanan, Layanan: k.Layanan,
		PersetujuanAdmin: k.Persetujuan.Dasar, PersetujuanHubungan: k.Persetujuan.Hubungan,
	})
	if err != nil {
		return fmt.Errorf("simpan kunjungan %s: %w", k.ID, err)
	}
	return nil
}

// Muat membaca semua pasien dan kunjungan sejak waktu tertentu.
func (pg *Postgres) Muat(ctx context.Context, sejak time.Time) ([]Pasien, []KunjunganUnit, error) {
	q := kueri.New(pg.Pool)
	baris, err := q.SemuaPasien(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("baca pasien: %w", err)
	}
	pas := make([]Pasien, 0, len(baris))
	for _, r := range baris {
		p := Pasien{ID: r.ID, NoRM: r.NoRm, NIK: isi(r.Nik), Nama: r.Nama, JK: isi(r.Jk), TempatLahir: isi(r.TempatLahir),
			Alamat: isi(r.Alamat), Desa: isi(r.Desa), Telepon: isi(r.Telepon), WAOptIn: r.WaOptIn, NoBPJS: isi(r.NoBpjs),
			StatusBPJS: r.StatusBpjs, Darurat: r.Darurat, Verifikasi: isi(r.Verifikasi),
			NIKIbu: isi(r.NikIbu), NamaIbu: isi(r.NamaIbu), NamaWali: isi(r.NamaWali)}
		if r.TglLahir != nil {
			p.TglLahir = *r.TglLahir
		}
		if r.UmurPerkiraan != nil {
			p.UmurPerkiraan = int(*r.UmurPerkiraan)
		}
		pas = append(pas, p)
	}
	kb, err := q.KunjunganSejak(ctx, sejak)
	if err != nil {
		return nil, nil, fmt.Errorf("baca kunjungan: %w", err)
	}
	kun := make([]KunjunganUnit, 0, len(kb))
	for _, r := range kb {
		k := KunjunganUnit{UnitID: r.FacilityID, Kunjungan: Kunjungan{ID: r.ID, Daftar: r.VisitedAt.In(WIB), PasienID: r.PatientID,
			Tanggal: r.Tanggal, PoliKode: r.PoliKode, Nakes: r.Nakes, Penjamin: r.Penjamin, Jenis: r.Jenis, Nomor: r.NomorAntrean,
			Status: r.Status, Prioritas: r.Prioritas, TitikLayanan: r.TitikLayanan, Layanan: r.Layanan,
			Persetujuan: Persetujuan{Dasar: r.PersetujuanAdmin, Hubungan: r.PersetujuanHubungan}}}
		if err := json.Unmarshal(r.Pembayaran, &k.Bayar); err != nil {
			return nil, nil, fmt.Errorf("baca pembayaran %s: %w", r.ID, err)
		}
		kun = append(kun, k)
	}
	return pas, kun, nil
}

// TarifBerlaku membaca master tarif yang berlaku pada tanggal tertentu, menurut urutan lampiran Perda.
func (pg *Postgres) TarifBerlaku(ctx context.Context, tgl time.Time) ([]Tarif, error) {
	y, m, d := tgl.In(WIB).Date()
	rows, err := kueri.New(pg.Pool).TarifBerlaku(ctx, time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
	if err != nil {
		return nil, fmt.Errorf("baca tarif: %w", err)
	}
	out := make([]Tarif, 0, len(rows))
	for _, r := range rows {
		out = append(out, Tarif{Kode: r.Kode, Kelompok: r.Kelompok, Uraian: r.Uraian, Satuan: r.Satuan, Tarif: int(r.Tarif),
			Catatan: r.Catatan, BerlakuSejak: r.BerlakuSejak})
	}
	return out, nil
}
