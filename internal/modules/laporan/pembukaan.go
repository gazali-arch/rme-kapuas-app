package laporan

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	db "github.com/gazali-arch/rme-kapuas-app/internal/db"
)

// Buka kunci tutup buku (PRD 4.D.7): Admin A-Dinkes dapat membuka sementara laporan bulanan yang sudah terkunci agar Puskesmas
// memperbaiki isian dalam jangka waktu terbatas. Yang berubah hanya status "terkunci" untuk pengisian (Terkunci). Snapshot
// resmi (StatusPeriode, tabel tutup_buku) tetap seperti saat dikunci, jadi angka resmi tidak berubah diam-diam (AGENTS Bagian 2);
// perbaikan tampil sebagai selisih terhadap snapshot. Setiap pembukaan dan penutupan kembali tercatat.

// Batas pembukaan.
const (
	MaksHariBuka   = 7
	HariBukaBawaan = 3
)

// Galat pembukaan yang boleh ditampilkan.
var (
	ErrBukaPeriode = errors.New("periode berformat YYYY-MM")
	ErrBukaAlasan  = errors.New("tulis alasan pembukaan minimal 10 huruf")
	ErrBukaHari    = errors.New("lama pembukaan 1 sampai 7 hari")
	ErrBukaDraf    = errors.New("laporan periode ini belum terkunci; tidak perlu dibuka")
	ErrSudahDibuka = errors.New("periode ini sedang dibuka; tutup kembali dulu atau tunggu batas waktunya")
	ErrTidakDibuka = errors.New("periode ini tidak sedang dibuka")
)

var rePeriodeBuka = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

// Pembukaan adalah satu pembukaan sementara laporan satu Puskesmas pada satu periode.
type Pembukaan struct {
	ID                    int64
	Unit, Periode, Alasan string
	Oleh                  string
	Dibuka, Sampai        time.Time
	Ditutup               time.Time // nol bila belum ditutup kembali
	DitutupOleh           string
}

// Aktif menyatakan pembukaan masih berlaku pada waktu now (belum ditutup kembali dan belum lewat batas).
func (p Pembukaan) Aktif(now time.Time) bool { return p.Ditutup.IsZero() && now.Before(p.Sampai) }

// PenyimpanPembukaan menulis pembukaan ke database.
type PenyimpanPembukaan interface {
	Buka(ctx context.Context, p Pembukaan) error
	Tutup(ctx context.Context, unit, periode, oleh string, at time.Time) error
	Muat(ctx context.Context, sejak time.Time) ([]Pembukaan, error)
}

// StorePembukaan menyimpan pembukaan di memori, ditulis lebih dulu ke PenyimpanPembukaan bila dipasang.
type StorePembukaan struct {
	mu     sync.Mutex
	data   []*Pembukaan
	simpan PenyimpanPembukaan
	nextID int64
}

// NewStorePembukaan membuat store kosong.
func NewStorePembukaan() *StorePembukaan { return &StorePembukaan{} }

// PakaiPenyimpan memuat pembukaan 12 bulan terakhir dan menulis ke database berikutnya.
func (s *StorePembukaan) PakaiPenyimpan(ctx context.Context, p PenyimpanPembukaan, now time.Time) error {
	daftar, err := p.Muat(ctx, now.AddDate(-1, 0, 0))
	if err != nil {
		return fmt.Errorf("muat pembukaan tutup buku: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.simpan, s.data = p, nil
	for i := range daftar {
		x := daftar[i]
		s.data = append(s.data, &x)
	}
	return nil
}

func (s *StorePembukaan) aktif(unit, periode string, now time.Time) *Pembukaan {
	for i := len(s.data) - 1; i >= 0; i-- {
		if x := s.data[i]; x.Unit == unit && x.Periode == periode && x.Aktif(now) {
			return x
		}
	}
	return nil
}

// Terbuka menyatakan apakah periode Puskesmas sedang dibuka pada waktu now.
func (s *StorePembukaan) Terbuka(unit, periode string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.aktif(unit, periode, now) != nil
}

// Aktif mengembalikan pembukaan yang sedang berlaku.
func (s *StorePembukaan) Aktif(unit, periode string, now time.Time) (Pembukaan, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x := s.aktif(unit, periode, now); x != nil {
		return *x, true
	}
	return Pembukaan{}, false
}

// Buka membuka periode selama hari hari (1 sampai 7). Pemanggil wajib sudah memastikan laporan memang terkunci.
func (s *StorePembukaan) Buka(ctx context.Context, unit, periode, alasan string, hari int, oleh string, now time.Time) (Pembukaan, error) {
	alasan = strings.TrimSpace(alasan)
	switch {
	case !rePeriodeBuka.MatchString(periode):
		return Pembukaan{}, ErrBukaPeriode
	case utf8.RuneCountInString(alasan) < 10:
		return Pembukaan{}, ErrBukaAlasan
	case hari < 1 || hari > MaksHariBuka:
		return Pembukaan{}, ErrBukaHari
	}
	if r := []rune(alasan); len(r) > 300 {
		alasan = string(r[:300])
	}
	now = now.Truncate(time.Microsecond)
	p := Pembukaan{Unit: unit, Periode: periode, Alasan: alasan, Oleh: oleh, Dibuka: now, Sampai: now.AddDate(0, 0, hari)}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.aktif(unit, periode, now) != nil {
		return Pembukaan{}, ErrSudahDibuka
	}
	if s.simpan != nil {
		if err := s.simpan.Buka(ctx, p); err != nil {
			return Pembukaan{}, fmt.Errorf("simpan pembukaan: %w", err)
		}
	}
	s.nextID++
	p.ID = s.nextID
	cp := p
	s.data = append(s.data, &cp)
	return p, nil
}

// Tutup menutup kembali pembukaan yang sedang berlaku (periode kembali terkunci untuk pengisian).
func (s *StorePembukaan) Tutup(ctx context.Context, unit, periode, oleh string, now time.Time) error {
	now = now.Truncate(time.Microsecond)
	s.mu.Lock()
	defer s.mu.Unlock()
	x := s.aktif(unit, periode, now)
	if x == nil {
		return ErrTidakDibuka
	}
	if s.simpan != nil {
		if err := s.simpan.Tutup(ctx, unit, periode, oleh, now); err != nil {
			return fmt.Errorf("simpan penutupan kembali: %w", err)
		}
	}
	x.Ditutup, x.DitutupOleh = now, oleh
	return nil
}

// Daftar mengembalikan pembukaan terbaru lebih dulu (paling banyak batas).
func (s *StorePembukaan) Daftar(batas int) []Pembukaan {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Pembukaan, 0, len(s.data))
	for _, x := range s.data {
		out = append(out, *x)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Dibuka.After(out[j].Dibuka) })
	if len(out) > batas {
		out = out[:batas]
	}
	return out
}

// PostgresPembukaan menyimpan pembukaan di PostgreSQL.
type PostgresPembukaan struct{ Pool *pgxpool.Pool }

// Buka menyimpan pembukaan; ditolak bila sudah ada pembukaan aktif pada Puskesmas dan periode yang sama.
func (pg *PostgresPembukaan) Buka(ctx context.Context, p Pembukaan) error {
	n, err := db.New(pg.Pool).BukaTutupBuku(ctx, db.BukaTutupBukuParams{FacilityID: p.Unit, Periode: p.Periode, Alasan: p.Alasan, DibukaOleh: p.Oleh, DibukaAt: p.Dibuka, BerlakuSampai: p.Sampai})
	if err != nil {
		return fmt.Errorf("buka tutup buku %s %s: %w", p.Unit, p.Periode, err)
	}
	if n == 0 {
		return ErrSudahDibuka
	}
	return nil
}

// Tutup menutup kembali pembukaan yang sedang berlaku.
func (pg *PostgresPembukaan) Tutup(ctx context.Context, unit, periode, oleh string, at time.Time) error {
	n, err := db.New(pg.Pool).TutupKembaliBuku(ctx, db.TutupKembaliBukuParams{DitutupAt: &at, DitutupOleh: &oleh, FacilityID: unit, Periode: periode})
	if err != nil {
		return fmt.Errorf("tutup kembali %s %s: %w", unit, periode, err)
	}
	if n == 0 {
		return ErrTidakDibuka
	}
	return nil
}

// Muat memuat pembukaan sejak waktu tertentu (terlama dulu).
func (pg *PostgresPembukaan) Muat(ctx context.Context, sejak time.Time) ([]Pembukaan, error) {
	rows, err := db.New(pg.Pool).PembukaanTutupBukuSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("muat pembukaan: %w", err)
	}
	out := make([]Pembukaan, 0, len(rows))
	for _, r := range rows {
		p := Pembukaan{ID: r.ID, Unit: r.FacilityID, Periode: r.Periode, Alasan: r.Alasan, Oleh: r.DibukaOleh, Dibuka: r.DibukaAt, Sampai: r.BerlakuSampai}
		if r.DitutupAt != nil {
			p.Ditutup = *r.DitutupAt
		}
		if r.DitutupOleh != nil {
			p.DitutupOleh = *r.DitutupOleh
		}
		out = append(out, p)
	}
	return out, nil
}
