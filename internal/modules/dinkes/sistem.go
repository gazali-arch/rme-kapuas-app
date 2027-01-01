package dinkes

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/housekeeping"
)

// Panel Kesehatan Sistem (AGENTS 6 dan 7.3): antrean gagal (DLQ), pekerja housekeeping dan partisi bulan depan,
// kapasitas disk, query lambat (pg_stat_statements), dan catatan uji restore backup bulanan. Seluruhnya agregat teknis;
// tidak ada data pasien.

// Ambang panel. Disk dalam persen ruang bebas; uji restore dalam hari sejak uji terakhir; query lambat dalam milidetik
// rata-rata. Angka ini ambang operasional bawaan, bukan koefisien klinis; perlu ditinjau Tim IT Dinkes.
const (
	AmbangDiskPerhatian   = 15.0
	AmbangDiskKritis      = 5.0
	BatasUjiRestoreHari   = 35
	AmbangQueryLambatMS   = 500.0
	JumlahQueryLambat     = 10
	BatasMemoriBawaan     = uint64(3 << 30) // 3 GiB: batas bawaan container Go pada server 8 GB RAM
	AmbangMemoriPerhatian = 70.0
	AmbangMemoriKritis    = 85.0
)

// Tingkat temuan.
const (
	TingkatBaik      = "baik"
	TingkatPerhatian = "perhatian"
	TingkatKritis    = "kritis"
)

// Hasil uji restore.
const (
	HasilRestoreBerhasil = "BERHASIL"
	HasilRestoreGagal    = "GAGAL"
)

// Galat yang boleh ditampilkan.
var (
	ErrUjiTanggal = errors.New("tanggal uji tidak sah atau di masa depan")
	ErrUjiHasil   = errors.New("pilih hasil uji restore")
	ErrUjiCatatan = errors.New("tulis catatan uji restore minimal 5 huruf")
	ErrDiskTiada  = errors.New("kapasitas disk tidak dapat dibaca di platform ini")
)

// UjiRestore adalah satu catatan uji restore backup.
type UjiRestore struct {
	DiujiPada time.Time
	Hasil     string
	Catatan   string
	Oleh      string
	DicatatAt time.Time
}

// QueryLambat adalah satu baris pg_stat_statements.
type QueryLambat struct {
	Cuplikan  string
	Panggilan int64
	RataMS    float64
	TotalMS   float64
}

// SumberSistem menyediakan catatan uji restore dan query lambat.
type SumberSistem interface {
	UjiRestoreTerbaru(ctx context.Context, n int) ([]UjiRestore, error)
	CatatUjiRestore(ctx context.Context, u UjiRestore) error
	QueryLambat(ctx context.Context, n int) ([]QueryLambat, error)
}

// SistemMemori menyimpan catatan uji restore di memori (mode tanpa database); tanpa data query lambat.
type SistemMemori struct {
	mu  sync.Mutex
	uji []UjiRestore
}

// UjiRestoreTerbaru mengembalikan catatan terbaru lebih dulu.
func (m *SistemMemori) UjiRestoreTerbaru(_ context.Context, n int) ([]UjiRestore, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]UjiRestore, 0, n)
	for i := len(m.uji) - 1; i >= 0 && len(out) < n; i-- {
		out = append(out, m.uji[i])
	}
	return out, nil
}

// CatatUjiRestore menambah catatan.
func (m *SistemMemori) CatatUjiRestore(_ context.Context, u UjiRestore) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.uji = append(m.uji, u)
	return nil
}

// QueryLambat selalu kosong tanpa database.
func (m *SistemMemori) QueryLambat(context.Context, int) ([]QueryLambat, error) { return nil, nil }

// SistemPostgres menyimpan catatan uji restore dan membaca query lambat dari PostgreSQL.
type SistemPostgres struct{ Pool *pgxpool.Pool }

// UjiRestoreTerbaru mengembalikan catatan terbaru lebih dulu.
func (pg *SistemPostgres) UjiRestoreTerbaru(ctx context.Context, n int) ([]UjiRestore, error) {
	rows, err := kueri.New(pg.Pool).UjiRestoreTerbaru(ctx, int32(min(max(n, 1), 100))) // #nosec G115 -- dibatasi 1..100
	if err != nil {
		return nil, fmt.Errorf("muat uji restore: %w", err)
	}
	out := make([]UjiRestore, 0, len(rows))
	for _, r := range rows {
		out = append(out, UjiRestore{DiujiPada: r.DiujiPada, Hasil: r.Hasil, Catatan: r.Catatan, Oleh: r.DicatatOleh, DicatatAt: r.DicatatAt})
	}
	return out, nil
}

// CatatUjiRestore menambah catatan (append-only di database).
func (pg *SistemPostgres) CatatUjiRestore(ctx context.Context, u UjiRestore) error {
	if err := kueri.New(pg.Pool).CatatUjiRestore(ctx, kueri.CatatUjiRestoreParams{DiujiPada: u.DiujiPada, Hasil: u.Hasil, Catatan: u.Catatan, DicatatOleh: u.Oleh}); err != nil {
		return fmt.Errorf("catat uji restore: %w", err)
	}
	return nil
}

// QueryLambat membaca query paling lambat; kosong bila pg_stat_statements tidak tersedia.
func (pg *SistemPostgres) QueryLambat(ctx context.Context, n int) ([]QueryLambat, error) {
	rows, err := kueri.New(pg.Pool).QueryLambat(ctx, int32(min(max(n, 1), 50))) // #nosec G115 -- dibatasi 1..50
	if err != nil {
		return nil, fmt.Errorf("muat query lambat: %w", err)
	}
	out := make([]QueryLambat, 0, len(rows))
	for _, r := range rows {
		out = append(out, QueryLambat{Cuplikan: r.Cuplikan, Panggilan: r.Panggilan, RataMS: r.RataMs, TotalMS: r.TotalMs})
	}
	return out, nil
}

// DiskInfo adalah kapasitas satu volume dalam byte.
type DiskInfo struct{ Total, Bebas uint64 }

// PersenBebas mengembalikan ruang bebas dalam persen (0 bila total nol).
func (d DiskInfo) PersenBebas() float64 {
	if d.Total == 0 {
		return 0
	}
	return float64(d.Bebas) * 100 / float64(d.Total)
}

// MemoriInfo adalah ringkasan memori runtime Go dalam byte.
type MemoriInfo struct {
	HeapAlloc uint64
	HeapInuse uint64
	Sys       uint64
	NumGC     uint32
	Goroutine int
	BatasByte uint64
}

func (m MemoriInfo) batasEfektif() uint64 {
	if m.BatasByte > 0 {
		return m.BatasByte
	}
	return BatasMemoriBawaan
}

// HeapAllocMB mengembalikan HeapAlloc dalam MiB.
func (m MemoriInfo) HeapAllocMB() float64 { return float64(m.HeapAlloc) / (1 << 20) }

// HeapInuseMB mengembalikan HeapInuse dalam MiB.
func (m MemoriInfo) HeapInuseMB() float64 { return float64(m.HeapInuse) / (1 << 20) }

// SysMB mengembalikan Sys dalam MiB.
func (m MemoriInfo) SysMB() float64 { return float64(m.Sys) / (1 << 20) }

// BatasGB mengembalikan batas acuan memori dalam GiB.
func (m MemoriInfo) BatasGB() float64 { return float64(m.batasEfektif()) / (1 << 30) }

// PersenTerpakai mengembalikan persentase HeapInuse terhadap batas acuan memori.
func (m MemoriInfo) PersenTerpakai() float64 {
	return float64(m.HeapInuse) * 100 / float64(m.batasEfektif())
}

// EntriMemori adalah satu baris ringkasan jumlah entri di memori per modul (agregat teknis, tanpa data pasien).
type EntriMemori struct {
	Modul  string
	Jumlah int
}

func bacaMemori() MemoriInfo {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	batas := BatasMemoriBawaan
	if lim := debug.SetMemoryLimit(-1); lim > 0 && lim < math.MaxInt64 {
		batas = uint64(lim) // #nosec G115 -- sudah diperiksa positif dan di bawah MaxInt64
	}
	return MemoriInfo{
		HeapAlloc: ms.HeapAlloc,
		HeapInuse: ms.HeapInuse,
		Sys:       ms.Sys,
		NumGC:     ms.NumGC,
		Goroutine: runtime.NumGoroutine(),
		BatasByte: batas,
	}
}

// Temuan adalah satu hasil penilaian kesehatan sistem.
type Temuan struct {
	Bagian, Tingkat, Pesan string
}

// MasukanKesehatan adalah data yang dinilai NilaiKesehatan.
type MasukanKesehatan struct {
	Sekarang           time.Time
	DeadLetter         int
	GagalSementara     int
	DatabaseTersambung bool
	Housekeeping       housekeeping.StatusSnapshot
	Disk               *DiskInfo // nil bila tidak dapat dibaca
	Memori             *MemoriInfo
	Uji                []UjiRestore
	Lambat             []QueryLambat
}

// NilaiKesehatan menilai tiap bagian dan mengembalikan satu temuan per bagian (urutan tetap).
func NilaiKesehatan(in MasukanKesehatan) []Temuan {
	var out []Temuan
	tambah := func(bagian, tingkat, pesan string) {
		out = append(out, Temuan{Bagian: bagian, Tingkat: tingkat, Pesan: pesan})
	}

	switch {
	case in.DeadLetter > 0:
		tambah("Antrean pengiriman", TingkatKritis, fmt.Sprintf("%d pekerjaan ditolak (dead letter) dan menunggu perbaikan Admin Puskesmas.", in.DeadLetter))
	case in.GagalSementara > 0:
		tambah("Antrean pengiriman", TingkatPerhatian, fmt.Sprintf("%d pekerjaan gagal sementara dan dicoba ulang otomatis.", in.GagalSementara))
	default:
		tambah("Antrean pengiriman", TingkatBaik, "Tidak ada pekerjaan yang macet.")
	}

	switch {
	case !in.DatabaseTersambung:
		tambah("Pekerja latar dan partisi", TingkatPerhatian, "Aplikasi belum tersambung ke database; pekerja housekeeping tidak berjalan.")
	case in.Housekeeping.MonthlyPartitions.MissingNextMonthPartitions > 0:
		tambah("Pekerja latar dan partisi", TingkatKritis, fmt.Sprintf("Partisi bulan depan belum lengkap (%d tabel). Tanpa partisi, pencatatan bulan depan akan gagal.", in.Housekeeping.MonthlyPartitions.MissingNextMonthPartitions))
	case in.Housekeeping.MonthlyPartitions.LastError != "" || in.Housekeeping.ExpiredSessions.LastError != "":
		tambah("Pekerja latar dan partisi", TingkatPerhatian, "Pekerja housekeeping melaporkan galat pada putaran terakhir.")
	case in.Housekeeping.MonthlyPartitions.LastRun.IsZero():
		tambah("Pekerja latar dan partisi", TingkatPerhatian, "Pekerja partisi belum pernah berjalan sejak server mulai.")
	default:
		tambah("Pekerja latar dan partisi", TingkatBaik, "Partisi bulan depan lengkap dan pekerja berjalan.")
	}

	switch {
	case in.Disk == nil:
		tambah("Kapasitas disk", TingkatPerhatian, ErrDiskTiada.Error()+".")
	case in.Disk.PersenBebas() <= AmbangDiskKritis:
		tambah("Kapasitas disk", TingkatKritis, fmt.Sprintf("Ruang bebas tinggal %.1f%% (batas kritis %.0f%%).", in.Disk.PersenBebas(), AmbangDiskKritis))
	case in.Disk.PersenBebas() <= AmbangDiskPerhatian:
		tambah("Kapasitas disk", TingkatPerhatian, fmt.Sprintf("Ruang bebas %.1f%% (batas perhatian %.0f%%).", in.Disk.PersenBebas(), AmbangDiskPerhatian))
	default:
		tambah("Kapasitas disk", TingkatBaik, fmt.Sprintf("Ruang bebas %.1f%%.", in.Disk.PersenBebas()))
	}

	if in.Memori != nil {
		persen := in.Memori.PersenTerpakai()
		switch {
		case persen >= AmbangMemoriKritis:
			tambah("Memori aplikasi", TingkatKritis, fmt.Sprintf("Heap terpakai %.1f MB (%.1f%% dari batas %.1f GB, ambang kritis %.0f%%).", in.Memori.HeapInuseMB(), persen, in.Memori.BatasGB(), AmbangMemoriKritis))
		case persen >= AmbangMemoriPerhatian:
			tambah("Memori aplikasi", TingkatPerhatian, fmt.Sprintf("Heap terpakai %.1f MB (%.1f%% dari batas %.1f GB, ambang perhatian %.0f%%).", in.Memori.HeapInuseMB(), persen, in.Memori.BatasGB(), AmbangMemoriPerhatian))
		default:
			tambah("Memori aplikasi", TingkatBaik, fmt.Sprintf("Heap terpakai %.1f MB (%.1f%% dari batas %.1f GB).", in.Memori.HeapInuseMB(), persen, in.Memori.BatasGB()))
		}
	}

	lambat := 0
	for _, q := range in.Lambat {
		if q.RataMS >= AmbangQueryLambatMS {
			lambat++
		}
	}
	switch {
	case !in.DatabaseTersambung:
		tambah("Query lambat", TingkatPerhatian, "Database belum tersambung.")
	case len(in.Lambat) == 0:
		tambah("Query lambat", TingkatPerhatian, "Data pg_stat_statements tidak tersedia (ekstensi belum diaktifkan Tim IT).")
	case lambat > 0:
		tambah("Query lambat", TingkatPerhatian, fmt.Sprintf("%d query berrata-rata di atas %.0f ms.", lambat, AmbangQueryLambatMS))
	default:
		tambah("Query lambat", TingkatBaik, fmt.Sprintf("Tidak ada query berrata-rata di atas %.0f ms.", AmbangQueryLambatMS))
	}

	hari := func(t time.Time) int {
		a := time.Date(in.Sekarang.In(loket.WIB).Year(), in.Sekarang.In(loket.WIB).Month(), in.Sekarang.In(loket.WIB).Day(), 0, 0, 0, 0, time.UTC)
		return int(a.Sub(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)).Hours() / 24)
	}
	switch {
	case len(in.Uji) == 0:
		tambah("Uji restore backup", TingkatPerhatian, "Belum ada catatan uji restore backup.")
	case in.Uji[0].Hasil == HasilRestoreGagal:
		tambah("Uji restore backup", TingkatKritis, "Uji restore terakhir GAGAL. Backup belum terbukti dapat dipulihkan.")
	case hari(in.Uji[0].DiujiPada) > BatasUjiRestoreHari:
		tambah("Uji restore backup", TingkatPerhatian, fmt.Sprintf("Uji restore terakhir %d hari lalu (batas %d hari).", hari(in.Uji[0].DiujiPada), BatasUjiRestoreHari))
	default:
		tambah("Uji restore backup", TingkatBaik, fmt.Sprintf("Uji restore terakhir %d hari lalu, berhasil.", hari(in.Uji[0].DiujiPada)))
	}
	return out
}

// Ringkasan menghitung temuan menurut tingkat.
func Ringkasan(t []Temuan) (baik, perhatian, kritis int) {
	for _, x := range t {
		switch x.Tingkat {
		case TingkatKritis:
			kritis++
		case TingkatPerhatian:
			perhatian++
		default:
			baik++
		}
	}
	return baik, perhatian, kritis
}

// kumpulkan membaca semua sumber dan menilai. Galat salah satu sumber tidak menggagalkan halaman.
func (h *Handler) kumpulkan(ctx context.Context) (MasukanKesehatan, []Temuan) {
	in := MasukanKesehatan{Sekarang: h.lk.Now(), DatabaseTersambung: h.Housekeeping != nil}
	if h.Antrean != nil {
		_, tot := h.susunSinkron()
		in.DeadLetter, in.GagalSementara = tot.DeadLetter, tot.GagalSementara
	}
	if h.Housekeeping != nil {
		in.Housekeeping = h.Housekeeping()
	}
	if d, err := h.diskFn()(h.diskPath()); err == nil {
		in.Disk = &d
	}
	mem := h.memoriFn()()
	in.Memori = &mem
	if h.Sistem != nil {
		var err error
		if in.Uji, err = h.Sistem.UjiRestoreTerbaru(ctx, 12); err != nil {
			log.Printf("dinkes: uji restore: %v", err)
		}
		if in.DatabaseTersambung {
			if in.Lambat, err = h.Sistem.QueryLambat(ctx, JumlahQueryLambat); err != nil {
				log.Printf("dinkes: query lambat: %v", err)
			}
		}
	}
	return in, NilaiKesehatan(in)
}

func (h *Handler) diskFn() func(string) (DiskInfo, error) {
	if h.Disk != nil {
		return h.Disk
	}
	return diskInfo
}

func (h *Handler) memoriFn() func() MemoriInfo {
	if h.Memori != nil {
		return h.Memori
	}
	return bacaMemori
}

func (h *Handler) diskPath() string {
	if h.DiskPath != "" {
		return h.DiskPath
	}
	return "/"
}

func (h *Handler) sistem(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "Kesehatan Sistem", "sistem")
	in, temuan := h.kumpulkan(r.Context())
	p.Temuan, p.Disk, p.Uji, p.Lambat = temuan, in.Disk, in.Uji, in.Lambat
	p.Memori = in.Memori
	if h.EntriStore != nil {
		p.EntriStore = h.EntriStore()
	}
	p.Baik, p.Perhatian, p.Kritis = Ringkasan(temuan)
	p.HK, p.DB = in.Housekeeping, in.DatabaseTersambung
	p.Sinkron, p.Jumlah = h.susunSinkron()
	p.AmbangLambat = AmbangQueryLambatMS
	p.Hari = in.Sekarang.In(loket.WIB).Format("2006-01-02")
	if r.URL.Query().Get("ok") != "" {
		p.Berhasil = "Catatan uji restore tersimpan."
	}
	h.catat(r, "VIEW A-Dinkes kesehatan sistem", "")
	h.render(w, "dinkes_sistem", p)
}

func (h *Handler) ujiRestore(w http.ResponseWriter, r *http.Request) {
	if h.tolakBidang(w, r, bidangBolehUjiRestore, "CREATE_RESTORE_TEST", "", "Hanya Admin A-Dinkes yang dapat mencatat uji restore.") {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	now := h.lk.Now().In(loket.WIB)
	u := UjiRestore{Hasil: r.PostFormValue("hasil"), Catatan: strings.TrimSpace(r.PostFormValue("catatan")), Oleh: namaPetugas(r), DicatatAt: now}
	err := validasiUji(&u, r.PostFormValue("diuji_pada"), now)
	if err == nil && h.Sistem != nil {
		err = h.Sistem.CatatUjiRestore(r.Context(), u)
	}
	if err != nil {
		p := h.base(r, "Kesehatan Sistem", "sistem")
		in, temuan := h.kumpulkan(r.Context())
		p.Temuan, p.Disk, p.Uji, p.Lambat = temuan, in.Disk, in.Uji, in.Lambat
		p.Memori = in.Memori
		if h.EntriStore != nil {
			p.EntriStore = h.EntriStore()
		}
		p.Baik, p.Perhatian, p.Kritis = Ringkasan(temuan)
		p.HK, p.DB, p.AmbangLambat = in.Housekeeping, in.DatabaseTersambung, AmbangQueryLambatMS
		p.Sinkron, p.Jumlah = h.susunSinkron()
		p.Hari = now.Format("2006-01-02")
		p.Pesan = pesanSistem(err)
		h.render422(w, "dinkes_sistem", p)
		return
	}
	h.catat(r, "CREATE uji restore backup", u.Hasil+" "+u.DiujiPada.Format("2006-01-02"))
	http.Redirect(w, r, Awalan+"/sistem?ok=1", http.StatusSeeOther)
}

func namaPetugas(r *http.Request) string {
	if sess, ok := auth.FromContext(r.Context()); ok {
		return sess.Nama
	}
	return "dinkes_bidang"
}

// validasiUji memeriksa isian uji restore dan mengisi tanggal uji.
func validasiUji(u *UjiRestore, tanggal string, now time.Time) error {
	t, err := time.ParseInLocation("2006-01-02", tanggal, loket.WIB)
	if err != nil || t.After(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loket.WIB)) {
		return ErrUjiTanggal
	}
	if u.Hasil != HasilRestoreBerhasil && u.Hasil != HasilRestoreGagal {
		return ErrUjiHasil
	}
	if len([]rune(u.Catatan)) < 5 {
		return ErrUjiCatatan
	}
	if r := []rune(u.Catatan); len(r) > 300 {
		u.Catatan = string(r[:300])
	}
	u.DiujiPada = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return nil
}

func pesanSistem(err error) string {
	for _, aman := range []error{ErrUjiTanggal, ErrUjiHasil, ErrUjiCatatan} {
		if errors.Is(err, aman) {
			m := aman.Error()
			return strings.ToUpper(m[:1]) + m[1:] + "."
		}
	}
	log.Printf("dinkes: sistem: %v", err)
	return "Catatan belum tersimpan karena gangguan. Coba lagi."
}
