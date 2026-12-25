package laporan

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	db "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Isian manual Puskesmas: angka agregat untuk baris laporan yang belum tercatat di RME. Disimpan per Puskesmas,
// formulir, periode (YYYY-MM), dan kunci baris. Berlaku di tingkat Puskesmas; lingkup kabupaten menjumlahkan isian
// semua Puskesmas; lingkup desa tidak memakai isian (isian tidak terpilah per desa).

// Nilai isian.
type Nilai struct {
	Baru, Lama *int
	Oleh       string
}

// MaksIsian adalah batas atas satu nilai isian.
const MaksIsian = 1_000_000

// ErrIsian menandai nilai isian yang tidak sah.
var ErrIsian = errors.New("isian harus berupa bilangan bulat 0 sampai 1.000.000, atau dikosongkan")

// PenyimpanIsian menulis isian ke database.
type PenyimpanIsian interface {
	SimpanIsian(ctx context.Context, unit, formulir, periode, kunci string, v Nilai) error
	MuatIsian(ctx context.Context, sejakPeriode string) (map[string]Nilai, error)
}

// StoreIsian menyimpan isian di memori, ditulis lebih dulu ke PenyimpanIsian bila dipasang.
type StoreIsian struct {
	mu     sync.Mutex
	data   map[string]Nilai
	simpan PenyimpanIsian
	Catat  func(oleh audit.Pelaku, aksi, target string)
}

// NewStoreIsian membuat StoreIsian.
func NewStoreIsian() *StoreIsian { return &StoreIsian{data: map[string]Nilai{}} }

func kunciIsian(unit, formulir, periode, kunci string) string {
	return unit + "|" + formulir + "|" + periode + "|" + kunci
}

// PakaiPenyimpan memuat isian 24 bulan terakhir dan menulis ke database berikutnya.
func (s *StoreIsian) PakaiPenyimpan(ctx context.Context, p PenyimpanIsian, now time.Time) error {
	m, err := p.MuatIsian(ctx, now.AddDate(-2, 0, 0).Format("2006-01"))
	if err != nil {
		return fmt.Errorf("muat isian laporan: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.simpan = p
	for k, v := range m {
		s.data[k] = v
	}
	return nil
}

// Ambil mengembalikan isian satu baris.
func (s *StoreIsian) Ambil(unit, formulir, periode, kunci string) (Nilai, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.data[kunciIsian(unit, formulir, periode, kunci)]
	return v, ok
}

// Simpan menulis isian satu baris. Nilai nil berarti dikosongkan.
func (s *StoreIsian) Simpan(ctx context.Context, unit, formulir, periode, kunci string, v Nilai, oleh audit.Pelaku) error {
	for _, n := range []*int{v.Baru, v.Lama} {
		if n != nil && (*n < 0 || *n > MaksIsian) {
			return ErrIsian
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := kunciIsian(unit, formulir, periode, kunci)
	if lama, ok := s.data[k]; ok && samaPtr(lama.Baru, v.Baru) && samaPtr(lama.Lama, v.Lama) {
		return nil
	}
	if s.simpan != nil {
		if err := s.simpan.SimpanIsian(ctx, unit, formulir, periode, kunci, v); err != nil {
			return fmt.Errorf("simpan isian laporan: %w", err)
		}
	}
	s.data[k] = v
	if s.Catat != nil {
		s.Catat(oleh, "UPDATE isian laporan", unit+" "+formulir+" "+periode+" "+kunci)
	}
	return nil
}

func samaPtr(a, b *int) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

// bacaAngka membaca isian formulir: kosong berarti nil.
func bacaAngka(s string) (*int, error) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ".", ""))
	if s == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > MaksIsian {
		return nil, ErrIsian
	}
	return &n, nil
}

// BolehIsi menyatakan apakah peran aktif boleh mengisi isian laporan Puskesmas.
func BolehIsi(r *http.Request) bool {
	sess, ok := auth.FromContext(r.Context())
	return ok && auth.Boleh(sess.Aktif.Peran, auth.IzinIsiLaporan)
}

// isiF10 menyimpan isian baris Formulir 10 untuk Puskesmas sesi dan bulan terpilih.
func (h *Handler) isiF10(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	b := h.base(r, "Formulir 10")
	if !BolehIsi(r) || h.Isian == nil {
		http.Error(w, "Anda tidak berhak mengisi laporan ini.", http.StatusForbidden)
		return
	}
	// Aturan bulan sama dengan layar GET: tanpa bulan memakai bulan berjalan. Bulan tidak valid, belum tiba, atau di
	// luar jendela memori ditolak dengan pesan; isian tidak pernah disimpan ke bulan lain dari yang diminta.
	p := h.pilihPeriode(r.PostFormValue("bulan"), b.Now, BawaanBerjalan, false, b.Unit, Lingkup{})
	if p.Ditolak || p.Sumber != SumberMemori {
		pesan := "Bulan isian harus salah satu dari " + strconv.Itoa(JendelaBulan) + " bulan terakhir (bulan berjalan dan dua bulan sebelumnya); isian tidak disimpan."
		if p.Ditolak {
			pesan = "Bulan yang diminta tidak dikenal atau belum tiba; isian tidak disimpan."
		}
		h.renderF10(w, r, b, p, http.StatusUnprocessableEntity, pesan)
		return
	}
	awal := p.Awal
	per := awal.Format("2006-01")
	if h.Terkunci(r.Context(), b.Unit, awal) {
		h.renderF10(w, r, b, p, http.StatusConflict, "Laporan bulan ini sudah dikunci (tutup buku); isian tidak dapat diubah. Data baru menjadi addendum.")
		return
	}
	oleh := auth.PelakuDari(r, PeranLaporan)
	nama := PeranLaporan
	if sess, ok := auth.FromContext(r.Context()); ok {
		nama = sess.Nama
	}
	for _, d := range h.F10 {
		if d.Sumber != "isian" {
			continue
		}
		k := d.Bagian + "." + d.No
		baru, err1 := bacaAngka(r.PostFormValue("b_" + k))
		lama, err2 := bacaAngka(r.PostFormValue("l_" + k))
		if d.Kolom != "baru_lama" {
			lama, err2 = nil, nil
		}
		if err := errors.Join(err1, err2); err != nil {
			h.renderF10(w, r, b, p, http.StatusUnprocessableEntity, "Baris "+k+": "+ErrIsian.Error()+".")
			return
		}
		if err := h.Isian.Simpan(r.Context(), b.Unit.ID, "F10", per, k, Nilai{Baru: baru, Lama: lama, Oleh: nama}, oleh); err != nil {
			log.Printf("isian Formulir 10: %v", err)
			h.renderF10(w, r, b, p, http.StatusInternalServerError, "Isian belum tersimpan karena gangguan. Coba lagi.")
			return
		}
	}
	http.Redirect(w, r, "/rme/laporan/formulir-10?bulan="+per+"&ok=isian", http.StatusSeeOther) // #nosec G710 -- periode hasil parse YYYY-MM
}

// PostgresIsian menyimpan isian laporan di PostgreSQL.
type PostgresIsian struct{ Pool *pgxpool.Pool }

func ke32(n *int) *int32 {
	if n == nil {
		return nil
	}
	v := int32(*n) // #nosec G115 -- nilai sudah dibatasi 0..1.000.000
	return &v
}

func dari32(n *int32) *int {
	if n == nil {
		return nil
	}
	v := int(*n)
	return &v
}

// SimpanIsian menyisipkan atau memperbarui isian.
func (pg *PostgresIsian) SimpanIsian(ctx context.Context, unit, formulir, periode, kunci string, v Nilai) error {
	if err := db.New(pg.Pool).SimpanIsianLaporan(ctx, db.SimpanIsianLaporanParams{FacilityID: unit, Formulir: formulir, Periode: periode,
		Kunci: kunci, Baru: ke32(v.Baru), Lama: ke32(v.Lama), DiisiOleh: v.Oleh}); err != nil {
		return fmt.Errorf("simpan isian %s %s %s: %w", formulir, periode, kunci, err)
	}
	return nil
}

// MuatIsian membaca isian sejak periode tertentu.
func (pg *PostgresIsian) MuatIsian(ctx context.Context, sejak string) (map[string]Nilai, error) {
	rows, err := db.New(pg.Pool).IsianLaporanSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("baca isian laporan: %w", err)
	}
	out := make(map[string]Nilai, len(rows))
	for _, r := range rows {
		out[kunciIsian(r.FacilityID, r.Formulir, r.Periode, r.Kunci)] = Nilai{Baru: dari32(r.Baru), Lama: dari32(r.Lama), Oleh: r.DiisiOleh}
	}
	return out, nil
}

// isianLingkup menjumlahkan isian Formulir 10 baris k untuk lingkup: Puskesmas atau kabupaten. Lingkup desa atau luar
// wilayah tidak memakai isian. ok false bila tidak ada satu pun nilai terisi.
func (h *Handler) isianLingkup(l Lingkup, per, k string) (baru, lama int, adaBaru, adaLama bool) {
	if h.Isian == nil || l.Desa != "" || l.Luar {
		return 0, 0, false, false
	}
	for _, u := range l.Units {
		if v, ok := h.Isian.Ambil(u.ID, "F10", per, k); ok {
			if v.Baru != nil {
				baru, adaBaru = baru+*v.Baru, true
			}
			if v.Lama != nil {
				lama, adaLama = lama+*v.Lama, true
			}
		}
	}
	return baru, lama, adaBaru, adaLama
}
