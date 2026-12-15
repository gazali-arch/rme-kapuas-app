package laporan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	db "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Tutup buku bulanan (AGENTS Bagian 2): data mengalir sebagai LIVE_DRAFT; tanggal 1–5 bulan berikutnya Kapus
// mengesahkan laporan (VERIFIED_ON_TIME); bila sampai tanggal 5 pukul 23.59 WIB belum disahkan, laporan dikunci
// sistem (AUTO_LOCKED_SYSTEM). Saat dikunci, ringkasan angka disimpan sebagai snapshot resmi. Data klinis yang masuk
// setelahnya tetap tercatat di RME dan ditampilkan sebagai addendum, tanpa mengubah snapshot.

// Status tutup buku.
const (
	StatusDraft    = "LIVE_DRAFT"
	StatusDisahkan = "VERIFIED_ON_TIME"
	StatusOtomatis = "AUTO_LOCKED_SYSTEM"
)

// HariBatasSahkan adalah tanggal terakhir pengesahan pada bulan berikutnya (pukul 23.59 WIB).
const HariBatasSahkan = 5

// Galat tutup buku yang boleh ditampilkan.
var (
	ErrSudahKunci = errors.New("laporan bulan ini sudah dikunci")
	ErrBelumWaktu = errors.New("pengesahan hanya tanggal 1 sampai 5 bulan berikutnya")
	ErrLewatBatas = errors.New("batas pengesahan tanggal 5 pukul 23.59 WIB sudah lewat; laporan dikunci sistem")
	ErrBukanKapus = errors.New("hanya Kepala Puskesmas yang dapat mengesahkan laporan")
)

// Snapshot adalah ringkasan angka resmi saat laporan dikunci.
type Snapshot struct {
	Kunjungan  int            `json:"kunjungan"`
	KasusBaru  int            `json:"kasus_baru"`
	KasusLama  int            `json:"kasus_lama"`
	Formulir11 map[string]int `json:"formulir_11"` // kunci baris (kode) -> total kasus
}

// Kunci adalah catatan tutup buku satu Puskesmas dan periode.
type Kunci struct {
	Status string    `json:"status"`
	Oleh   string    `json:"oleh"`
	Waktu  time.Time `json:"waktu"`
	Isi    Snapshot  `json:"isi"`
}

// PenyimpanTutup menulis tutup buku ke database.
type PenyimpanTutup interface {
	SimpanTutup(ctx context.Context, unit, periode string, k Kunci) (bool, error)
	MuatTutup(ctx context.Context, sejak string) (map[string]Kunci, error)
}

// StoreTutup menyimpan tutup buku.
type StoreTutup struct {
	mu     sync.Mutex
	data   map[string]Kunci
	simpan PenyimpanTutup
	Catat  func(oleh audit.Pelaku, aksi, target string)
}

// NewStoreTutup membuat StoreTutup.
func NewStoreTutup() *StoreTutup { return &StoreTutup{data: map[string]Kunci{}} }

// PakaiPenyimpan memuat tutup buku 24 bulan terakhir.
func (s *StoreTutup) PakaiPenyimpan(ctx context.Context, p PenyimpanTutup, now time.Time) error {
	m, err := p.MuatTutup(ctx, now.AddDate(-2, 0, 0).Format("2006-01"))
	if err != nil {
		return fmt.Errorf("muat tutup buku: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.simpan = p
	for k, v := range m {
		s.data[k] = v
	}
	return nil
}

// Ambil mengembalikan catatan tutup buku (ok false bila masih LIVE_DRAFT).
func (s *StoreTutup) Ambil(unit, periode string) (Kunci, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, ok := s.data[unit+"|"+periode]
	return k, ok
}

// kunci mencatat tutup buku sekali saja. Bila sudah ada, catatan lama dikembalikan tanpa perubahan.
func (s *StoreTutup) kunci(ctx context.Context, unit, periode string, k Kunci, oleh audit.Pelaku) (Kunci, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if lama, ok := s.data[unit+"|"+periode]; ok {
		return lama, ErrSudahKunci
	}
	if s.simpan != nil {
		baru, err := s.simpan.SimpanTutup(ctx, unit, periode, k)
		if err != nil {
			return Kunci{}, fmt.Errorf("simpan tutup buku: %w", err)
		}
		if !baru {
			return Kunci{}, ErrSudahKunci
		}
	}
	s.data[unit+"|"+periode] = k
	if s.Catat != nil {
		s.Catat(oleh, "UPDATE tutup buku "+k.Status, unit+" "+periode)
	}
	return k, nil
}

// BatasSahkan mengembalikan akhir masa pengesahan untuk periode yang dimulai awal: tanggal 5 bulan berikutnya
// pukul 23.59.59 WIB.
func BatasSahkan(awal time.Time) time.Time {
	b := time.Date(awal.Year(), awal.Month()+1, HariBatasSahkan, 23, 59, 59, 0, loket.WIB)
	return b
}

// StatusPeriode mengembalikan status laporan unit untuk periode pada waktu now.
func (h *Handler) StatusPeriode(ctx context.Context, u loket.Unit, awal, now time.Time) Kunci {
	if h.Tutup == nil {
		return Kunci{Status: StatusDraft}
	}
	per := awal.Format("2006-01")
	if k, ok := h.Tutup.Ambil(u.ID, per); ok {
		return k
	}
	if now.After(BatasSahkan(awal)) {
		k, err := h.Tutup.kunci(ctx, u.ID, per, Kunci{Status: StatusOtomatis, Oleh: "Sistem", Waktu: BatasSahkan(awal).UTC(), Isi: h.snapshot(u, awal)}, audit.Sebagai("sistem"))
		if err != nil && !errors.Is(err, ErrSudahKunci) {
			log.Printf("kunci otomatis %q %q: %v", u.ID, per, err) // #nosec G706 -- nilai dikutip (%q) sehingga baris baru tidak dapat disisipkan
			return Kunci{Status: StatusDraft}
		}
		return k
	}
	return Kunci{Status: StatusDraft}
}

// KunciOtomatis mengunci semua Puskesmas yang melewati batas pengesahan bulan lalu (dipanggil berkala).
func (h *Handler) KunciOtomatis(ctx context.Context, now time.Time) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("kunci otomatis tutup buku: panic dipulihkan: %v", r)
		}
	}()
	lalu := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, loket.WIB)
	for _, u := range h.rj.Lk.Units {
		h.StatusPeriode(ctx, u, lalu, now)
	}
}

func (h *Handler) snapshot(u loket.Unit, awal time.Time) Snapshot {
	l := SatuUnit(u)
	s := Snapshot{Kunjungan: len(h.kunjungan(l, awal, awal.AddDate(0, 1, 0))), Formulir11: map[string]int{}}
	for _, b := range h.HitungForm(h.f11(), l, awal).Baris {
		if b.Total == 0 {
			continue
		}
		jb := b.JumlahBaru()
		s.KasusBaru += jb[0] + jb[1]
		s.KasusLama += b.Lama[0] + b.Lama[1]
		s.Formulir11[b.Kode] += b.Total
	}
	return s
}

// Sahkan mengesahkan laporan unit untuk periode (oleh Kapus, tanggal 1–5 bulan berikutnya).
func (h *Handler) Sahkan(ctx context.Context, u loket.Unit, awal, now time.Time, nama string, oleh audit.Pelaku) (Kunci, error) {
	if h.Tutup == nil {
		return Kunci{}, errors.New("tutup buku tidak tersedia")
	}
	if !now.After(time.Date(awal.Year(), awal.Month()+1, 1, 0, 0, 0, 0, loket.WIB).Add(-time.Nanosecond)) {
		return Kunci{}, ErrBelumWaktu
	}
	if now.After(BatasSahkan(awal)) {
		h.StatusPeriode(ctx, u, awal, now)
		return Kunci{}, ErrLewatBatas
	}
	return h.Tutup.kunci(ctx, u.ID, awal.Format("2006-01"), Kunci{Status: StatusDisahkan, Oleh: nama, Waktu: now.UTC().Truncate(time.Microsecond), Isi: h.snapshot(u, awal)}, oleh)
}

// Terkunci menyatakan apakah isian laporan unit untuk periode tidak boleh diubah lagi.
func (h *Handler) Terkunci(ctx context.Context, u loket.Unit, awal time.Time) bool {
	now := h.rj.Lk.Now()
	if h.StatusPeriode(ctx, u, awal, now).Status == StatusDraft {
		return false
	}
	// Dibuka sementara oleh Admin A-Dinkes: pengisian boleh lagi sampai batas waktu; snapshot resmi tidak berubah.
	return h.Buka == nil || !h.Buka.Terbuka(u.ID, awal.Format("2006-01"), now)
}

// sahkan menangani POST /rme/laporan/sahkan.
func (h *Handler) sahkan(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	b := h.base(r, "Tutup buku")
	sess, ok := auth.FromContext(r.Context())
	if !ok || !auth.Boleh(sess.Aktif.Peran, auth.IzinSahkanLaporan) {
		http.Error(w, ErrBukanKapus.Error()+".", http.StatusForbidden)
		return
	}
	awal := bulanLaporan(r.PostFormValue("bulan"), b.Now)
	if _, err := h.Sahkan(r.Context(), b.Unit, awal, b.Now, sess.Nama, auth.PelakuDari(r, PeranLaporan)); err != nil {
		pesan := "Pengesahan belum tersimpan karena gangguan. Coba lagi."
		for _, aman := range []error{ErrSudahKunci, ErrBelumWaktu, ErrLewatBatas} {
			if errors.Is(err, aman) {
				pesan = aman.Error()
			}
		}
		if pesan[0] == 'P' {
			log.Printf("sahkan laporan: %v", err)
		}
		http.Redirect(w, r, "/rme/laporan/pmk?galat="+urlEscape(pesan), http.StatusSeeOther) // #nosec G710 -- jalur tetap, pesan di-escape
		return
	}
	http.Redirect(w, r, "/rme/laporan/pmk?ok=sahkan", http.StatusSeeOther)
}

// PostgresTutup menyimpan tutup buku di PostgreSQL.
type PostgresTutup struct{ Pool *pgxpool.Pool }

// SimpanTutup menyisipkan tutup buku; false bila sudah ada.
func (pg *PostgresTutup) SimpanTutup(ctx context.Context, unit, periode string, k Kunci) (bool, error) {
	isi, err := json.Marshal(k.Isi)
	if err != nil {
		return false, fmt.Errorf("kodekan snapshot: %w", err)
	}
	n, err := db.New(pg.Pool).SimpanTutupBuku(ctx, db.SimpanTutupBukuParams{FacilityID: unit, Periode: periode, Status: k.Status, Oleh: k.Oleh, DikunciAt: k.Waktu, Isi: isi})
	if err != nil {
		return false, fmt.Errorf("simpan tutup buku %s %s: %w", unit, periode, err)
	}
	return n == 1, nil
}

// MuatTutup membaca tutup buku sejak periode.
func (pg *PostgresTutup) MuatTutup(ctx context.Context, sejak string) (map[string]Kunci, error) {
	rows, err := db.New(pg.Pool).TutupBukuSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("baca tutup buku: %w", err)
	}
	out := make(map[string]Kunci, len(rows))
	for _, r := range rows {
		k := Kunci{Status: r.Status, Oleh: r.Oleh, Waktu: r.DikunciAt}
		if err := json.Unmarshal(r.Isi, &k.Isi); err != nil {
			return nil, fmt.Errorf("baca snapshot %s %s: %w", r.FacilityID, r.Periode, err)
		}
		out[r.FacilityID+"|"+r.Periode] = k
	}
	return out, nil
}
