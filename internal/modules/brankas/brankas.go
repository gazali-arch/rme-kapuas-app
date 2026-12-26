// Package brankas adalah Brankas Arsip Terpadu A-Dinkes (AGENTS 8B.A): arsip administrasi (rekap absen, KAK/TOR/RAB BOK,
// dokumen MMD, berita acara stok opname, laporan terkunci). Isi berkas disimpan di luar static/ dengan nama UUID; hanya
// PDF, XLSX, dan DOCX sampai 5 MB yang diterima dan tipenya ditentukan dari isi berkas (magic bytes), bukan ekstensi.
// Setiap petugas Dinkes hanya melihat kategori yang sesuai ruang lingkup bidangnya (kepegawaian, perencanaan, logistik),
// dan berkas tidak pernah dihapus, hanya dibatalkan dengan alasan. Tidak ada data pasien di brankas ini.
package brankas

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
)

// MaksUkuran adalah batas ukuran berkas (5 MB).
const MaksUkuran = 5 << 20

// Lingkup khusus: kategori yang boleh dilihat semua bidang.
const LingkupUmum = "umum"

// Kategori adalah satu golongan berkas arsip dan ruang lingkup bidang yang boleh mengaksesnya.
type Kategori struct{ Kode, Nama, Lingkup string }

// Katalog adalah daftar kategori. Kategori absensi hanya untuk kepegawaian; KAK/TOR/RAB BOK dan MMD hanya untuk perencanaan;
// berita acara stok opname hanya untuk logistik (AGENTS 8B.A.2).
var Katalog = []Kategori{
	{"absensi", "Rekap absensi pegawai", "kepegawaian"},
	{"kak_tor_rab_bok", "KAK, TOR, dan RAB BOK", "perencanaan"},
	{"mmd", "Dokumen MMD (Musyawarah Masyarakat Desa)", "perencanaan"},
	{"berita_acara_stok_opname", "Berita acara stok opname", "logistik"},
	{"laporan_terkunci", "Laporan bulanan terkunci", LingkupUmum},
}

// KategoriByKode mengembalikan kategori menurut kodenya.
func KategoriByKode(kode string) (Kategori, bool) {
	for _, k := range Katalog {
		if k.Kode == kode {
			return k, true
		}
	}
	return Kategori{}, false
}

// Boleh menyatakan apakah petugas dengan ruang lingkup bidang boleh melihat dan mengunggah kategori. Bidang kosong
// (belum ditetapkan Tim IT) tidak punya akses apa pun.
func Boleh(bidang string, k Kategori) bool {
	return bidang != "" && (k.Lingkup == bidang || k.Lingkup == LingkupUmum)
}

// KategoriUntuk mengembalikan kategori yang boleh diakses bidang.
func KategoriUntuk(bidang string) []Kategori {
	var out []Kategori
	for _, k := range Katalog {
		if Boleh(bidang, k) {
			out = append(out, k)
		}
	}
	return out
}

// BidangAdmin adalah ruang lingkup bidang Admin A-Dinkes; hanya bidang ini yang boleh membatalkan berkas orang lain.
// Nilainya harus sama dengan dinkes.BidangAdmin (paket ini tidak mengimpor dinkes).
const BidangAdmin = "admin"

// BolehBatal menyatakan apakah pemanggil boleh membatalkan dokumen: bidang Admin, atau pengunggah. Berkas dengan OlehID
// hanya dicocokkan lewat ID akun, tidak pernah lewat nama. Hanya berkas lama tanpa OlehID memakai cadangan nama tampil
// persis (lihat docs/catatan-brankas-pembatalan.md). Kategori dokumen tetap harus boleh diakses bidangnya.
func BolehBatal(bidang, pemanggilID, pemanggilNama string, d Dokumen) bool {
	k, _ := KategoriByKode(d.Kategori)
	if !Boleh(bidang, k) {
		return false
	}
	if bidang == BidangAdmin {
		return true
	}
	if d.OlehID != "" {
		return pemanggilID == d.OlehID
	}
	// Berkas lama tanpa ID: cadangan pencocokan nama tampil persis.
	return pemanggilNama != "" && d.Oleh == pemanggilNama
}

// Galat yang boleh ditampilkan.
var (
	ErrLingkup = errors.New("kategori ini di luar ruang lingkup bidang Anda")
	// ErrBukanPengunggah membungkus ErrLingkup, sehingga errors.Is(err, ErrLingkup) tetap benar.
	ErrBukanPengunggah = fmt.Errorf("hanya pengunggah atau Admin A-Dinkes yang dapat membatalkan berkas ini: %w", ErrLingkup)
	ErrKategori        = errors.New("pilih kategori berkas")
	ErrKosong          = errors.New("berkas kosong")
	ErrBesar           = errors.New("berkas lebih dari 5 MB")
	ErrTipe            = errors.New("hanya berkas PDF, XLSX, atau DOCX yang sah yang diterima; isi berkas harus sesuai ekstensinya")
	ErrPeriode         = errors.New("periode berformat YYYY-MM atau YYYY, atau kosongkan")
	ErrTidakAda        = errors.New("berkas tidak ditemukan")
	ErrAlasan          = errors.New("tulis alasan pembatalan minimal 5 huruf")
	ErrSudahBatal      = errors.New("berkas sudah dibatalkan")
	ErrIntegritas      = errors.New("isi berkas tidak sesuai catatan; hubungi Tim IT")
	ErrPenyimpanan     = errors.New("penyimpanan berkas belum dikonfigurasi (APP_BRANKAS_DIR)")
)

var (
	rePeriode = regexp.MustCompile(`^(\d{4}(-(0[1-9]|1[0-2]))?)?$`)
	reID      = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
)

// Dokumen adalah metadata satu berkas arsip.
type Dokumen struct {
	ID, Kategori, Nama, Tipe, SHA256, Periode, Oleh string
	// OlehID adalah ID akun pengunggah; kosong pada berkas lama (sebelum migrasi 0051).
	OlehID       string
	Ukuran       int
	Waktu        time.Time
	Dibatalkan   bool
	DibatalkanAt time.Time
	AlasanBatal  string
}

// UkuranKB mengembalikan ukuran dalam kilobyte satu desimal (untuk tampilan).
func (d Dokumen) UkuranKB() string { return fmt.Sprintf("%.1f", float64(d.Ukuran)/1024) }

// NamaKategori mengembalikan nama kategori dokumen.
func (d Dokumen) NamaKategori() string {
	if k, ok := KategoriByKode(d.Kategori); ok {
		return k.Nama
	}
	return d.Kategori
}

// Periksa memeriksa isi dan nama berkas, lalu mengembalikan nama bersih, tipe, dan SHA-256. Tipe ditentukan dari isi:
// "%PDF-" untuk PDF; arsip ZIP berisi xl/workbook.xml untuk XLSX atau word/document.xml untuk DOCX. Ekstensi nama berkas
// harus sama dengan tipe yang terdeteksi.
func Periksa(nama string, data []byte) (bersih, tipe, sha string, err error) {
	if len(data) == 0 {
		return "", "", "", ErrKosong
	}
	if len(data) > MaksUkuran {
		return "", "", "", ErrBesar
	}
	switch {
	case bytes.HasPrefix(data, []byte("%PDF-")):
		tipe = "pdf"
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		if tipe, err = tipeOOXML(data); err != nil {
			return "", "", "", err
		}
	default:
		return "", "", "", ErrTipe
	}
	bersih = BersihkanNama(nama)
	if strings.ToLower(strings.TrimPrefix(path.Ext(bersih), ".")) != tipe {
		return "", "", "", ErrTipe
	}
	h := sha256.Sum256(data)
	return bersih, tipe, hex.EncodeToString(h[:]), nil
}

// tipeOOXML menentukan XLSX atau DOCX dari isi arsip ZIP, dengan batas jumlah entri dan ukuran terurai (anti zip bomb).
func tipeOOXML(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(zr.File) > 5000 {
		return "", ErrTipe
	}
	var total uint64
	tipe := ""
	for _, f := range zr.File {
		total += f.UncompressedSize64
		if total > 100<<20 {
			return "", ErrTipe
		}
		switch f.Name {
		case "xl/workbook.xml":
			tipe = "xlsx"
		case "word/document.xml":
			tipe = "docx"
		}
	}
	if tipe == "" {
		return "", ErrTipe
	}
	return tipe, nil
}

// BersihkanNama mengambil nama berkas saja (tanpa direktori), membuang karakter kendali, dan membatasi 120 karakter.
func BersihkanNama(nama string) string {
	nama = strings.ReplaceAll(nama, `\`, "/")
	nama = path.Base(nama)
	var b strings.Builder
	for _, r := range nama {
		if !unicode.IsControl(r) && r != '"' && r != '<' && r != '>' && r != '|' && r != ':' && r != '*' && r != '?' {
			b.WriteRune(r)
		}
	}
	s := strings.TrimSpace(b.String())
	if r := []rune(s); len(r) > 120 {
		// pertahankan ekstensi
		ext := path.Ext(s)
		s = string(r[:120-utf8.RuneCountInString(ext)]) + ext
	}
	if s == "" || s == "." || s == ".." {
		return "berkas"
	}
	return s
}

// Berkas menyimpan isi berkas. DirBerkas menulisnya ke direktori di luar static/.
type Berkas interface {
	Tulis(id, tipe string, data []byte) error
	Baca(id, tipe string) ([]byte, error)
}

// DirBerkas menyimpan berkas sebagai <dir>/<uuid>.<tipe> dengan izin hanya pemilik proses.
type DirBerkas struct{ Dir string }

func (d DirBerkas) jalur(id, tipe string) (string, error) {
	if d.Dir == "" {
		return "", ErrPenyimpanan
	}
	if !reID.MatchString(id) || (tipe != "pdf" && tipe != "xlsx" && tipe != "docx") {
		return "", ErrTidakAda
	}
	return filepath.Join(d.Dir, id+"."+tipe), nil
}

// Tulis menulis berkas baru (gagal bila sudah ada).
func (d DirBerkas) Tulis(id, tipe string, data []byte) error {
	p, err := d.jalur(id, tipe)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d.Dir, 0o700); err != nil {
		return fmt.Errorf("buat direktori brankas: %w", err)
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304 -- jalur dari UUID tervalidasi di direktori brankas
	if err != nil {
		return fmt.Errorf("buat berkas brankas: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(p)
		return fmt.Errorf("tulis berkas brankas: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(p)
		return fmt.Errorf("tutup berkas brankas: %w", err)
	}
	return nil
}

// Baca membaca isi berkas.
func (d DirBerkas) Baca(id, tipe string) ([]byte, error) {
	p, err := d.jalur(id, tipe)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p) // #nosec G304 -- jalur dari UUID tervalidasi di direktori brankas
	if err != nil {
		return nil, fmt.Errorf("baca berkas brankas: %w", err)
	}
	return b, nil
}

// Hapus menghapus berkas dari disk. Hanya dipakai membersihkan unggahan yang metadatanya gagal disimpan.
func (d DirBerkas) hapus(id, tipe string) {
	if p, err := d.jalur(id, tipe); err == nil {
		_ = os.Remove(p)
	}
}

// Penyimpan menulis metadata ke database.
type Penyimpan interface {
	Tambah(ctx context.Context, d Dokumen) error
	Muat(ctx context.Context, sejak time.Time) ([]Dokumen, error)
	Batalkan(ctx context.Context, id, oleh, alasan string, at time.Time) error
}

// Store menyimpan metadata di memori, ditulis lebih dulu ke Penyimpan bila dipasang.
type Store struct {
	mu     sync.Mutex
	docs   []*Dokumen
	simpan Penyimpan
	Disk   Berkas
	Now    func() time.Time
}

// NewStore membuat Store. disk nil berarti penyimpanan belum dikonfigurasi (unggah ditolak).
func NewStore(disk Berkas, now func() time.Time) *Store { return &Store{Disk: disk, Now: now} }

// PakaiPenyimpan memuat metadata dan menulis ke database berikutnya.
func (s *Store) PakaiPenyimpan(ctx context.Context, p Penyimpan) error {
	daftar, err := p.Muat(ctx, time.Time{})
	if err != nil {
		return fmt.Errorf("muat brankas: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.simpan, s.docs = p, nil
	for i := range daftar {
		d := daftar[i]
		s.docs = append(s.docs, &d)
	}
	return nil
}

func idBaru() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("buat id: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}

// Unggah memeriksa dan menyimpan berkas ke kategori yang sesuai ruang lingkup bidang petugas.
func (s *Store) Unggah(ctx context.Context, bidang, kategori, nama, periode, oleh, olehID string, data []byte) (Dokumen, error) {
	k, ok := KategoriByKode(kategori)
	if !ok {
		return Dokumen{}, ErrKategori
	}
	if !Boleh(bidang, k) {
		return Dokumen{}, ErrLingkup
	}
	periode = strings.TrimSpace(periode)
	if !rePeriode.MatchString(periode) {
		return Dokumen{}, ErrPeriode
	}
	bersih, tipe, sha, err := Periksa(nama, data)
	if err != nil {
		return Dokumen{}, err
	}
	if s.Disk == nil {
		return Dokumen{}, ErrPenyimpanan
	}
	id, err := idBaru()
	if err != nil {
		return Dokumen{}, err
	}
	d := Dokumen{ID: id, Kategori: k.Kode, Nama: bersih, Tipe: tipe, SHA256: sha, Periode: periode, Oleh: oleh, OlehID: olehID, Ukuran: len(data), Waktu: s.Now().Truncate(time.Microsecond)}
	if err := s.Disk.Tulis(id, tipe, data); err != nil {
		return Dokumen{}, fmt.Errorf("simpan isi berkas: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.simpan != nil {
		if err := s.simpan.Tambah(ctx, d); err != nil {
			if db, ok := s.Disk.(DirBerkas); ok {
				db.hapus(id, tipe)
			}
			return Dokumen{}, fmt.Errorf("simpan metadata berkas: %w", err)
		}
	}
	cp := d
	s.docs = append(s.docs, &cp)
	return d, nil
}

// Daftar mengembalikan berkas pada kategori yang boleh diakses bidang (terbaru lebih dulu); kategori lain tidak pernah
// ikut. kategori kosong: semua kategori yang boleh.
func (s *Store) Daftar(bidang, kategori string) []Dokumen {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Dokumen
	for i := len(s.docs) - 1; i >= 0; i-- {
		d := s.docs[i]
		k, ok := KategoriByKode(d.Kategori)
		if !ok || !Boleh(bidang, k) || (kategori != "" && d.Kategori != kategori) {
			continue
		}
		out = append(out, *d)
	}
	return out
}

func (s *Store) cari(id string) *Dokumen {
	for _, d := range s.docs {
		if d.ID == id {
			return d
		}
	}
	return nil
}

// Ambil mengembalikan metadata satu berkas bila boleh diakses bidang. Berkas di luar ruang lingkup dilaporkan ErrLingkup.
func (s *Store) Ambil(bidang, id string) (Dokumen, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.cari(id)
	if d == nil {
		return Dokumen{}, ErrTidakAda
	}
	if k, _ := KategoriByKode(d.Kategori); !Boleh(bidang, k) {
		return Dokumen{}, ErrLingkup
	}
	return *d, nil
}

// Isi mengembalikan metadata dan isi berkas (diperiksa ulang terhadap SHA-256). Berkas dibatalkan tidak dapat diunduh.
func (s *Store) Isi(bidang, id string) (Dokumen, []byte, error) {
	d, err := s.Ambil(bidang, id)
	if err != nil {
		return Dokumen{}, nil, err
	}
	if d.Dibatalkan {
		return d, nil, ErrSudahBatal
	}
	if s.Disk == nil {
		return Dokumen{}, nil, ErrPenyimpanan
	}
	b, err := s.Disk.Baca(d.ID, d.Tipe)
	if err != nil {
		return Dokumen{}, nil, fmt.Errorf("baca isi berkas: %w", err)
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != d.SHA256 {
		return Dokumen{}, nil, ErrIntegritas
	}
	return d, b, nil
}

// Batalkan menandai berkas dibatalkan dengan alasan (satu kali). Isi berkas tetap tersimpan.
func (s *Store) Batalkan(ctx context.Context, bidang, id, alasan, oleh, olehID string) (Dokumen, error) {
	alasan = strings.TrimSpace(alasan)
	if utf8.RuneCountInString(alasan) < 5 {
		return Dokumen{}, ErrAlasan
	}
	if r := []rune(alasan); len(r) > 200 {
		alasan = string(r[:200])
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.cari(id)
	if d == nil {
		return Dokumen{}, ErrTidakAda
	}
	if k, _ := KategoriByKode(d.Kategori); !Boleh(bidang, k) {
		return Dokumen{}, ErrLingkup
	}
	if !BolehBatal(bidang, olehID, oleh, *d) {
		return Dokumen{}, ErrBukanPengunggah
	}
	if d.Dibatalkan {
		return Dokumen{}, ErrSudahBatal
	}
	at := s.Now().Truncate(time.Microsecond)
	if s.simpan != nil {
		if err := s.simpan.Batalkan(ctx, id, oleh, alasan, at); err != nil {
			return Dokumen{}, fmt.Errorf("simpan pembatalan: %w", err)
		}
	}
	d.Dibatalkan, d.DibatalkanAt, d.AlasanBatal = true, at, alasan
	return *d, nil
}

// Postgres menyimpan metadata brankas di PostgreSQL.
type Postgres struct{ Pool *pgxpool.Pool }

// Tambah menyimpan metadata satu berkas.
func (pg *Postgres) Tambah(ctx context.Context, d Dokumen) error {
	if err := kueri.New(pg.Pool).TambahDokumenBrankas(ctx, kueri.TambahDokumenBrankasParams{ID: d.ID, Kategori: d.Kategori, NamaBerkas: d.Nama, Tipe: d.Tipe,
		Ukuran: int32(d.Ukuran), Sha256: d.SHA256, Periode: d.Periode, DiunggahOleh: d.Oleh, DiunggahOlehID: d.OlehID, DiunggahAt: d.Waktu}); err != nil { // #nosec G115 -- ukuran dibatasi 5 MB
		return fmt.Errorf("simpan dokumen brankas: %w", err)
	}
	return nil
}

// Muat memuat seluruh metadata (terlama lebih dulu).
func (pg *Postgres) Muat(ctx context.Context, sejak time.Time) ([]Dokumen, error) {
	rows, err := kueri.New(pg.Pool).DaftarDokumenBrankas(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("muat brankas: %w", err)
	}
	out := make([]Dokumen, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		d := Dokumen{ID: r.ID, Kategori: r.Kategori, Nama: r.NamaBerkas, Tipe: r.Tipe, SHA256: r.Sha256, Periode: r.Periode, Oleh: r.DiunggahOleh, OlehID: r.DiunggahOlehID, Ukuran: int(r.Ukuran), Waktu: r.DiunggahAt, AlasanBatal: r.AlasanBatal}
		if r.DibatalkanAt != nil {
			d.Dibatalkan, d.DibatalkanAt = true, *r.DibatalkanAt
		}
		out = append(out, d)
	}
	return out, nil
}

// Batalkan menandai berkas dibatalkan; database menolak pembatalan kedua.
func (pg *Postgres) Batalkan(ctx context.Context, id, oleh, alasan string, at time.Time) error {
	n, err := kueri.New(pg.Pool).BatalkanDokumenBrankas(ctx, kueri.BatalkanDokumenBrankasParams{DibatalkanAt: &at, DibatalkanOleh: &oleh, AlasanBatal: &alasan, ID: id})
	if err != nil {
		return fmt.Errorf("batalkan dokumen brankas: %w", err)
	}
	if n == 0 {
		return ErrSudahBatal
	}
	return nil
}
