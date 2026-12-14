package manajemen

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Batas isian agar dokumen tetap wajar ukurannya.
const (
	maksTeks    = 1000
	maksBaris   = 300
	maksWhy     = 5
	maksVolume  = 1_000_000
	maksHarga   = 10_000_000_000 // Rp10 miliar per satuan
	maksSasaran = 10_000_000
)

// Galat yang aman ditampilkan kepada petugas.
var (
	ErrTerkunci = errors.New("dokumen perencanaan sudah ditetapkan Kepala Puskesmas dan tidak dapat diubah")
	ErrTidakAda = errors.New("baris tidak ditemukan")
	ErrIsian    = errors.New("isian belum lengkap atau tidak valid")
	ErrSkor     = errors.New("nilai prioritas di luar rentang yang ditetapkan")
	ErrTanpaRUK = errors.New("RUK belum berisi kegiatan; dokumen belum dapat ditetapkan")
)

// Penyimpan menyimpan revisi dokumen secara permanen. Setiap perubahan adalah revisi baru (append-only).
type Penyimpan interface {
	SimpanRevisi(ctx context.Context, r Rencana) error
	MuatTerakhir(ctx context.Context) ([]Rencana, error)
}

// Store menyimpan revisi terakhir tiap dokumen di memori.
type Store struct {
	mu     sync.Mutex
	M      *Master
	Now    func() time.Time
	Audit  func(oleh audit.Pelaku, aksi, target string)
	dok    map[string]*Rencana
	simpan Penyimpan
}

// NewStore membuat Store.
func NewStore(m *Master, now func() time.Time) *Store {
	return &Store{M: m, Now: now, dok: map[string]*Rencana{}}
}

func kunci(unit string, tahun int) string { return unit + "|" + strconv.Itoa(tahun) }

// PakaiPenyimpan memuat revisi terakhir dari penyimpan dan memakainya untuk perubahan berikutnya.
func (s *Store) PakaiPenyimpan(ctx context.Context, p Penyimpan) error {
	rs, err := p.MuatTerakhir(ctx)
	if err != nil {
		return fmt.Errorf("muat dokumen perencanaan: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range rs {
		r := rs[i]
		s.dok[kunci(r.Unit, r.Tahun)] = &r
	}
	s.simpan = p
	return nil
}

// Get mengembalikan revisi terakhir dokumen (dokumen kosong berversi 0 bila belum ada).
func (s *Store) Get(unit string, tahun int) Rencana {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.dok[kunci(unit, tahun)]; ok {
		return salin(*r)
	}
	return Rencana{Unit: unit, Tahun: tahun, Status: StatusDraf, MasterVer: s.M.Versi}
}

// ubah menerapkan fn pada salinan revisi terakhir lalu menyimpannya sebagai revisi baru.
func (s *Store) ubah(ctx context.Context, unit string, tahun int, nama string, oleh audit.Pelaku, aksi string, fn func(r *Rencana) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := Rencana{Unit: unit, Tahun: tahun, Status: StatusDraf, MasterVer: s.M.Versi}
	if lama, ok := s.dok[kunci(unit, tahun)]; ok {
		r = salin(*lama)
	}
	if r.Terkunci() {
		return ErrTerkunci
	}
	if err := fn(&r); err != nil {
		return err
	}
	r.Versi++
	r.Oleh, r.Waktu = nama, s.Now().Truncate(time.Microsecond)
	if s.simpan != nil {
		if err := s.simpan.SimpanRevisi(ctx, r); err != nil {
			return fmt.Errorf("simpan revisi perencanaan %s %d: %w", unit, tahun, err)
		}
	}
	s.dok[kunci(unit, tahun)] = &r
	if s.Audit != nil {
		s.Audit(oleh, "UPDATE perencanaan P1 "+aksi, fmt.Sprintf("%d revisi %d", tahun, r.Versi))
	}
	return nil
}

func teks(s string) (string, bool) {
	s = strings.TrimSpace(s)
	return s, len([]rune(s)) <= maksTeks
}

func idBaru(awalan string, n int) string { return awalan + "-" + strconv.Itoa(n+1) }

// TambahMasalah menambah satu baris identifikasi masalah.
func (s *Store) TambahMasalah(ctx context.Context, unit string, tahun int, m Masalah, nama string, oleh audit.Pelaku) error {
	var ok1, ok2, ok3 bool
	m.Indikator, ok1 = teks(m.Indikator)
	m.Uraian, ok2 = teks(m.Uraian)
	ok3 = ada(s.M.Klaster, m.Klaster)
	if !ok1 || !ok2 || !ok3 || m.Indikator == "" || m.Uraian == "" || m.Target < 0 || m.Target > 1000 || m.Capaian < 0 || m.Capaian > 1000 {
		return ErrIsian
	}
	m.Metode, m.Skor, m.Why, m.Solusi, m.Batal = "", nil, nil, nil, false
	return s.ubah(ctx, unit, tahun, nama, oleh, "masalah", func(r *Rencana) error {
		if len(r.Masalah) >= maksBaris {
			return ErrIsian
		}
		m.ID = idBaru("M", len(r.Masalah))
		r.Masalah = append(r.Masalah, m)
		return nil
	})
}

// NilaiPrioritas memberi skor prioritas satu masalah dengan metode USG atau 3H1P. Setiap kriteria metode wajib diisi
// dalam rentang yang ditetapkan di data berversi.
func (s *Store) NilaiPrioritas(ctx context.Context, unit string, tahun int, id, metode string, skor map[string]int, nama string, oleh audit.Pelaku) error {
	kr := s.M.KriteriaMetode(metode)
	if len(kr) == 0 {
		return ErrIsian
	}
	bersih := map[string]int{}
	for _, k := range kr {
		v, ok := skor[k.Kode]
		if !ok || v < k.Min || v > k.Maks {
			return ErrSkor
		}
		bersih[k.Kode] = v
	}
	return s.ubah(ctx, unit, tahun, nama, oleh, "prioritas", func(r *Rencana) error {
		i := r.MasalahByID(id)
		if i < 0 || r.Masalah[i].Batal {
			return ErrTidakAda
		}
		r.Masalah[i].Metode, r.Masalah[i].Skor = metode, bersih
		return nil
	})
}

// SimpanWhy menyimpan akar penyebab metode 5 Why (paling banyak lima jawaban berurutan).
func (s *Store) SimpanWhy(ctx context.Context, unit string, tahun int, id string, why []string, nama string, oleh audit.Pelaku) error {
	var bersih []string
	for _, w := range why {
		t, ok := teks(w)
		if !ok {
			return ErrIsian
		}
		if t != "" {
			bersih = append(bersih, t)
		}
	}
	if len(bersih) == 0 || len(bersih) > maksWhy {
		return ErrIsian
	}
	return s.ubah(ctx, unit, tahun, nama, oleh, "akar masalah", func(r *Rencana) error {
		i := r.MasalahByID(id)
		if i < 0 || r.Masalah[i].Batal {
			return ErrTidakAda
		}
		r.Masalah[i].Why = bersih
		return nil
	})
}

// TambahSolusi menambah satu baris matriks pemecahan masalah.
func (s *Store) TambahSolusi(ctx context.Context, unit string, tahun int, id string, x Solusi, nama string, oleh audit.Pelaku) error {
	for _, f := range []*string{&x.Penyebab, &x.Alternatif, &x.Terpilih, &x.Inovasi, &x.Kegiatan, &x.Output, &x.Outcome} {
		t, ok := teks(*f)
		if !ok {
			return ErrIsian
		}
		*f = t
	}
	if x.Penyebab == "" || x.Terpilih == "" || x.Kegiatan == "" {
		return ErrIsian
	}
	return s.ubah(ctx, unit, tahun, nama, oleh, "pemecahan masalah", func(r *Rencana) error {
		i := r.MasalahByID(id)
		if i < 0 || r.Masalah[i].Batal {
			return ErrTidakAda
		}
		if len(r.Masalah[i].Solusi) >= maksBaris {
			return ErrIsian
		}
		r.Masalah[i].Solusi = append(r.Masalah[i].Solusi, x)
		return nil
	})
}

// TambahRUK menambah satu kegiatan RUK.
func (s *Store) TambahRUK(ctx context.Context, unit string, tahun int, b BarisRUK, nama string, oleh audit.Pelaku) error {
	for _, f := range []*string{&b.Kegiatan, &b.Tujuan, &b.PJ, &b.Kebutuhan, &b.Mitra, &b.Indikator, &b.IndKlaster} {
		t, ok := teks(*f)
		if !ok {
			return ErrIsian
		}
		*f = t
	}
	if b.Kegiatan == "" || !ada(s.M.Klaster, b.Klaster) || !ada(s.M.Upaya, b.Upaya) || !ada(s.M.Sumber, b.Sumber) ||
		b.Sasaran < 0 || b.Sasaran > maksSasaran || b.Target < 0 || b.Target > b.Sasaran {
		return ErrIsian
	}
	b.Rincian, b.Batal = nil, false
	return s.ubah(ctx, unit, tahun, nama, oleh, "RUK", func(r *Rencana) error {
		if len(r.RUK) >= maksBaris {
			return ErrIsian
		}
		if b.MasalahID != "" {
			if i := r.MasalahByID(b.MasalahID); i < 0 || r.Masalah[i].Batal {
				return ErrTidakAda
			}
		}
		b.ID = idBaru("K", len(r.RUK))
		r.RUK = append(r.RUK, b)
		return nil
	})
}

// TambahRincian menambah satu butir kebutuhan anggaran pada kegiatan RUK. Harga satuan diisi petugas menurut
// standar harga yang berlaku (data SSH/SBU belum ada di RME); jumlah dihitung di sini dengan bilangan bulat.
func (s *Store) TambahRincian(ctx context.Context, unit string, tahun int, id string, x Rincian, nama string, oleh audit.Pelaku) error {
	var ok1, ok2 bool
	x.Uraian, ok1 = teks(x.Uraian)
	x.Satuan, ok2 = teks(x.Satuan)
	if !ok1 || !ok2 || x.Uraian == "" || x.Volume <= 0 || x.Volume > maksVolume || x.Harga < 0 || x.Harga > maksHarga {
		return ErrIsian
	}
	return s.ubah(ctx, unit, tahun, nama, oleh, "rincian anggaran", func(r *Rencana) error {
		i := r.RUKByID(id)
		if i < 0 || r.RUK[i].Batal {
			return ErrTidakAda
		}
		if len(r.RUK[i].Rincian) >= maksBaris {
			return ErrIsian
		}
		r.RUK[i].Rincian = append(r.RUK[i].Rincian, x)
		return nil
	})
}

// Batalkan menandai satu masalah ("M-…") atau kegiatan RUK ("K-…") sebagai salah input. Baris tetap ada di revisi.
func (s *Store) Batalkan(ctx context.Context, unit string, tahun int, id, nama string, oleh audit.Pelaku) error {
	return s.ubah(ctx, unit, tahun, nama, oleh, "batal "+id, func(r *Rencana) error {
		if i := r.MasalahByID(id); i >= 0 && !r.Masalah[i].Batal {
			r.Masalah[i].Batal = true
			return nil
		}
		if i := r.RUKByID(id); i >= 0 && !r.RUK[i].Batal {
			r.RUK[i].Batal = true
			return nil
		}
		return ErrTidakAda
	})
}

// Tetapkan mengunci dokumen dengan tanda tangan Kepala Puskesmas. Setelah ditetapkan tidak dapat diubah.
func (s *Store) Tetapkan(ctx context.Context, unit string, tahun int, p Penetapan, oleh audit.Pelaku) error {
	return s.ubah(ctx, unit, tahun, p.Nama, oleh, "tetapkan", func(r *Rencana) error {
		if len(r.RUKAktif()) == 0 {
			return ErrTanpaRUK
		}
		p.Waktu = s.Now().Truncate(time.Microsecond)
		r.Status, r.Ditetapkan = StatusDitetapkan, &p
		return nil
	})
}

// Postgres menyimpan revisi dokumen perencanaan di PostgreSQL (tabel rencana_puskesmas_revisi).
type Postgres struct{ Pool *pgxpool.Pool }

// SimpanRevisi menyisipkan satu revisi; revisi yang sudah ada tidak dapat diganti.
func (pg *Postgres) SimpanRevisi(ctx context.Context, r Rencana) error {
	isi, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("kodekan dokumen perencanaan: %w", err)
	}
	if r.Tahun < 2000 || r.Tahun > 2100 || r.Versi < 1 || r.Versi > 1_000_000 {
		return errors.New("tahun atau versi dokumen perencanaan tidak valid")
	}
	err = kueri.New(pg.Pool).SimpanRevisiRencana(ctx, kueri.SimpanRevisiRencanaParams{FacilityID: r.Unit, Tahun: int32(r.Tahun), // #nosec G115 -- rentang diperiksa di atas
		Versi: int32(r.Versi), Status: r.Status, Isi: isi, Oleh: r.Oleh, DibuatAt: r.Waktu}) // #nosec G115 -- rentang diperiksa di atas
	if err != nil {
		return fmt.Errorf("simpan revisi perencanaan: %w", err)
	}
	return nil
}

// MuatTerakhir membaca revisi terakhir setiap dokumen.
func (pg *Postgres) MuatTerakhir(ctx context.Context) ([]Rencana, error) {
	rows, err := kueri.New(pg.Pool).RevisiRencanaTerakhir(ctx)
	if err != nil {
		return nil, fmt.Errorf("baca dokumen perencanaan: %w", err)
	}
	out := make([]Rencana, 0, len(rows))
	for _, x := range rows {
		var r Rencana
		if err := json.Unmarshal(x.Isi, &r); err != nil {
			return nil, fmt.Errorf("baca dokumen perencanaan %s %d: %w", x.FacilityID, x.Tahun, err)
		}
		out = append(out, r)
	}
	return out, nil
}
