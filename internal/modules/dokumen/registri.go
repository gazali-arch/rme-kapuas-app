package dokumen

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Status dokumen pada registri QR.
const (
	StatusSah        = "SAH"
	StatusDibatalkan = "DIBATALKAN"
	StatusDiganti    = "DIGANTI"
)

// Alasan baku pada status non-SAH. Sengaja bukan alasan bebas dari petugas (bisa memuat data pribadi); alasan aslinya
// tetap di tabel sumber dan jejak aktivitas.
const (
	AlasanKuitansiBatal = "Kuitansi dibatalkan pada hari pembayaran"
	AlasanSBBKDikoreksi = "SBBK dikoreksi (jurnal balik)"
)

// kunciVersiBawaan adalah versi kunci HMAC yang dipakai Penanda saat ini. Naikkan bersama rotasi kunci.
const kunciVersiBawaan = 1

var (
	// ErrRegistri: registri tidak dapat dibaca. Halaman verifikasi menampilkan gangguan sementara, bukan "tidak ditemukan".
	ErrRegistri = errors.New("registri verifikasi dokumen sedang tidak dapat dibaca")
	// ErrRegistriTulis: dokumen tidak dapat didaftarkan. Cetak PDF ditolak (gagal-tertutup) agar tidak ada QR yang tidak dapat diverifikasi.
	ErrRegistriTulis = errors.New("dokumen belum dapat didaftarkan untuk verifikasi QR")
)

// Ringkasan adalah isi baris registri: hanya yang sudah tampil di halaman verifikasi publik. Tidak memuat NIK,
// ID pasien, diagnosis, isi dokumen, maupun PIN.
type Ringkasan struct {
	Jenis  string // kode jenis: JenisKuitansi, JenisLab, dan seterusnya
	Unit   string // ID fasilitas penerbit
	Status string // kosong dibaca StatusSah
	Alasan string
	Info   Info // Kode, Jenis (judul), Nomor, Faskes, NamaSamar, penandatangan, Waktu, Ditandatangani, SidikSah
}

// Terdaftar adalah baris registri yang dibaca kembali.
type Terdaftar struct {
	Ringkasan
	Terbit time.Time
}

// Registri menyimpan ringkasan publik dokumen ber-QR secara permanen (PostgreSQL). Nil pada Pemeriksa berarti mode
// tanpa database: verifikasi hanya mencocokkan dokumen yang ada di memori.
type Registri interface {
	// Daftarkan idempoten per kode. Status SAH hanya dapat bergeser ke DIBATALKAN/DIGANTI, tidak sebaliknya.
	Daftarkan(ctx context.Context, r Ringkasan, terbit time.Time) error
	// CariKode mengembalikan baris menurut kode; ada false bila belum terdaftar.
	CariKode(ctx context.Context, kode string) (Terdaftar, bool, error)
	// UbahStatus mengubah status semua versi cetak dokumen (jenis, nomor, unit) yang masih SAH. Nol baris terpengaruh
	// (dokumen belum pernah dicetak) bukan galat. Status harus StatusDibatalkan atau StatusDiganti.
	UbahStatus(ctx context.Context, jenis, nomor, unit, status, alasan string, waktu time.Time) (int64, error)
}

// Daftarkan mendaftarkan ringkasan; lihat Registri.
func (pg *Postgres) Daftarkan(ctx context.Context, r Ringkasan, terbit time.Time) error {
	status := r.Status
	if status == "" {
		status = StatusSah
	}
	if status != StatusSah && status != StatusDibatalkan && status != StatusDiganti {
		return fmt.Errorf("daftarkan dokumen %s: status %q tidak dikenal", r.Info.Nomor, status)
	}
	var statusAt *time.Time
	if status != StatusSah {
		statusAt = &terbit
	}
	err := kueri.New(pg.Pool).DaftarkanDokumenTerbit(ctx, kueri.DaftarkanDokumenTerbitParams{
		Kode: r.Info.Kode, Jenis: r.Jenis, Nomor: r.Info.Nomor, FacilityID: r.Unit, Judul: r.Info.Jenis, Faskes: r.Info.Faskes,
		TerbitAt: terbit, NamaSamar: r.Info.NamaSamar, Ditandatangani: r.Info.Ditandatangani, Penandatangan: r.Info.Penandatangan,
		Peran: r.Info.Peran, Waktu: waktuAtauNil(r.Info.Waktu), SidikSah: r.Info.SidikSah, KunciVersi: kunciVersiBawaan,
		Status: status, StatusAt: statusAt, AlasanStatus: r.Alasan,
	})
	if err != nil {
		return fmt.Errorf("daftarkan dokumen %s %s: %w", r.Jenis, r.Info.Nomor, err)
	}
	return nil
}

// CariKode membaca satu baris registri.
func (pg *Postgres) CariKode(ctx context.Context, kode string) (Terdaftar, bool, error) {
	x, err := kueri.New(pg.Pool).CariDokumenTerbit(ctx, kode)
	if errors.Is(err, pgx.ErrNoRows) {
		return Terdaftar{}, false, nil
	}
	if err != nil {
		return Terdaftar{}, false, fmt.Errorf("baca registri dokumen: %w", err)
	}
	in := Info{Kode: x.Kode, Jenis: x.Judul, Nomor: x.Nomor, Faskes: x.Faskes, NamaSamar: x.NamaSamar, Ditandatangani: x.Ditandatangani,
		Penandatangan: x.Penandatangan, Peran: x.Peran, SidikSah: x.SidikSah, Status: x.Status}
	if x.Waktu != nil {
		in.Waktu = x.Waktu.In(loket.WIB)
	}
	return Terdaftar{Ringkasan: Ringkasan{Jenis: x.Jenis, Unit: x.FacilityID, Status: x.Status, Alasan: x.AlasanStatus, Info: in},
		Terbit: x.TerbitAt.In(loket.WIB)}, true, nil
}

// UbahStatus mengubah status semua versi cetak dokumen; lihat Registri.
func (pg *Postgres) UbahStatus(ctx context.Context, jenis, nomor, unit, status, alasan string, waktu time.Time) (int64, error) {
	if status != StatusDibatalkan && status != StatusDiganti {
		return 0, fmt.Errorf("ubah status dokumen %s: status %q tidak boleh dipakai", nomor, status)
	}
	n, err := kueri.New(pg.Pool).UbahStatusDokumenTerbit(ctx, kueri.UbahStatusDokumenTerbitParams{
		Status: status, StatusAt: &waktu, AlasanStatus: alasan, Jenis: jenis, Nomor: nomor, FacilityID: unit,
	})
	if err != nil {
		return 0, fmt.Errorf("ubah status dokumen %s %s: %w", jenis, nomor, err)
	}
	return n, nil
}

func waktuAtauNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
