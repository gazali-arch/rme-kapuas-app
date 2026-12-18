package manajemen

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/jackc/pgx/v5/pgxpool"
)

// P2 Lokakarya Mini (Juknis ILP Klaster 1, bagian Penggerakan dan Pelaksanaan). Notulen wajib memuat tanggal dan
// waktu, pemimpin, peserta, permasalahan yang dibahas, usulan pemecahan, kesimpulan, RTL, dan dokumentasi. RTL
// lokakarya sebelumnya dipantau pada lokakarya berikutnya. Setiap perubahan adalah revisi baru (AGENTS 11.9).

// JenisLokmin adalah satu jenis lokakarya mini beserta agenda bakunya (data/manajemen/lokmin.csv).
type JenisLokmin struct {
	Kode, Nama string
	Agenda     []string
}

// muatLokmin membaca data/manajemen/lokmin.csv.
func muatLokmin(fsys fs.FS) ([]JenisLokmin, error) {
	rows, err := bacaCSV(fsys, "data/manajemen/lokmin.csv")
	if err != nil {
		return nil, err
	}
	idx := map[string]int{}
	var out []JenisLokmin
	for i, r := range rows {
		if r["jenis"] == "" || r["agenda"] == "" {
			return nil, fmt.Errorf("lokmin.csv baris %d tidak lengkap", i+2)
		}
		j, ada := idx[r["jenis"]]
		if !ada {
			j = len(out)
			idx[r["jenis"]] = j
			out = append(out, JenisLokmin{Kode: r["jenis"], Nama: r["nama"]})
		}
		out[j].Agenda = append(out[j].Agenda, r["agenda"])
	}
	return out, nil
}

// JenisLokminByKode mengembalikan jenis lokakarya mini.
func (m *Master) JenisLokminByKode(kode string) (JenisLokmin, bool) {
	for _, j := range m.Lokmin {
		if j.Kode == kode {
			return j, true
		}
	}
	return JenisLokmin{}, false
}

// NamaJenisLokmin mengembalikan nama jenis lokakarya mini (untuk template).
func (m *Master) NamaJenisLokmin(kode string) string {
	if j, ok := m.JenisLokminByKode(kode); ok {
		return j.Nama
	}
	return kode
}

// Status RTL.
const (
	RTLBelum   = "BELUM"
	RTLProses  = "PROSES"
	RTLSelesai = "SELESAI"
)

// StatusRTL adalah pilihan status pemantauan RTL.
var StatusRTL = []Pilihan{{RTLBelum, "Belum dilaksanakan"}, {RTLProses, "Sedang berjalan"}, {RTLSelesai, "Selesai"}}

// Pembahasan adalah satu permasalahan yang dibahas beserta usulan pemecahannya.
type Pembahasan struct {
	Klaster string `json:"klaster"`
	Masalah string `json:"masalah"`
	Usulan  string `json:"usulan"`
	Batal   bool   `json:"batal,omitempty"`
}

// RTL adalah satu rencana tindak lanjut.
type RTL struct {
	ID       string    `json:"id"`
	Kegiatan string    `json:"kegiatan"`
	PJ       string    `json:"penanggung_jawab"`
	Tenggat  time.Time `json:"tenggat"`
	Batal    bool      `json:"batal,omitempty"`
}

// PantauRTL adalah pemantauan satu RTL lokakarya sebelumnya (agenda "Pemantauan RTL" lokmin bulanan rutin).
type PantauRTL struct {
	Asal     string `json:"lokmin_asal"`
	RTLID    string `json:"rtl_id"`
	Kegiatan string `json:"kegiatan"`
	PJ       string `json:"penanggung_jawab"`
	Status   string `json:"status"`
	Catatan  string `json:"catatan,omitempty"`
}

// Lokmin adalah notulen satu lokakarya mini (satu revisi).
type Lokmin struct {
	ID          string       `json:"id"`
	Unit        string       `json:"facility_id"`
	Jenis       string       `json:"jenis"`
	Waktu       time.Time    `json:"waktu"` // tanggal dan jam pelaksanaan
	Tempat      string       `json:"tempat,omitempty"`
	Pemimpin    string       `json:"pemimpin,omitempty"`
	Peserta     []string     `json:"peserta,omitempty"`
	Agenda      []string     `json:"agenda,omitempty"` // agenda baku yang dibahas
	Pembahasan  []Pembahasan `json:"pembahasan,omitempty"`
	Kesimpulan  string       `json:"kesimpulan,omitempty"`
	RTL         []RTL        `json:"rtl,omitempty"`
	Pantau      []PantauRTL  `json:"pantau_rtl,omitempty"`
	Dokumentasi string       `json:"dokumentasi,omitempty"` // keterangan foto dan daftar hadir (berkas tidak disimpan di aplikasi)
	Tautan      string       `json:"tautan,omitempty"`      // tautan https opsional ke dokumentasi di Drive Puskesmas; hanya dicatat, tidak dibuka server
	Status      string       `json:"status"`
	Versi       int          `json:"versi"`
	Oleh        string       `json:"oleh"`
	Diubah      time.Time    `json:"diubah"`
	Ditetapkan  *Penetapan   `json:"ditetapkan,omitempty"`
}

// Terkunci menyatakan notulen sudah ditetapkan.
func (l Lokmin) Terkunci() bool { return l.Status == StatusDitetapkan }

// PembahasanAktif mengembalikan pembahasan yang tidak dibatalkan.
func (l Lokmin) PembahasanAktif() []Pembahasan {
	var out []Pembahasan
	for _, p := range l.Pembahasan {
		if !p.Batal {
			out = append(out, p)
		}
	}
	return out
}

// RTLAktif mengembalikan RTL yang tidak dibatalkan.
func (l Lokmin) RTLAktif() []RTL {
	var out []RTL
	for _, r := range l.RTL {
		if !r.Batal {
			out = append(out, r)
		}
	}
	return out
}

// Dibahas menyatakan agenda baku termasuk yang dibahas.
func (l Lokmin) Dibahas(agenda string) bool {
	for _, a := range l.Agenda {
		if a == agenda {
			return true
		}
	}
	return false
}

func salinLokmin(l Lokmin) Lokmin {
	cp := l
	cp.Peserta = append([]string(nil), l.Peserta...)
	cp.Agenda = append([]string(nil), l.Agenda...)
	cp.Pembahasan = append([]Pembahasan(nil), l.Pembahasan...)
	cp.RTL = append([]RTL(nil), l.RTL...)
	cp.Pantau = append([]PantauRTL(nil), l.Pantau...)
	if l.Ditetapkan != nil {
		d := *l.Ditetapkan
		cp.Ditetapkan = &d
	}
	return cp
}

// Galat lokakarya mini yang aman ditampilkan.
var (
	ErrJenisLokmin   = errors.New("pilih jenis lokakarya mini")
	ErrWaktuLokmin   = errors.New("isi tanggal dan jam pelaksanaan")
	ErrNotulenKurang = errors.New("notulen belum lengkap: isi pemimpin, peserta, dan kesimpulan sebelum ditetapkan")
)

// PenyimpanLokmin menyimpan revisi notulen (append-only).
type PenyimpanLokmin interface {
	SimpanRevisiLokmin(ctx context.Context, l Lokmin) error
	MuatLokminTerakhir(ctx context.Context) ([]Lokmin, error)
}

// StoreLokmin menyimpan revisi terakhir tiap notulen di memori.
type StoreLokmin struct {
	mu     sync.Mutex
	M      *Master
	Now    func() time.Time
	Audit  func(oleh audit.Pelaku, aksi, target string)
	dok    map[string]*Lokmin // kunci: unit|id
	seq    map[string]int     // nomor terakhir per unit
	simpan PenyimpanLokmin
}

// NewStoreLokmin membuat StoreLokmin.
func NewStoreLokmin(m *Master, now func() time.Time) *StoreLokmin {
	return &StoreLokmin{M: m, Now: now, dok: map[string]*Lokmin{}, seq: map[string]int{}}
}

// PakaiPenyimpan memuat revisi terakhir dari penyimpan.
func (s *StoreLokmin) PakaiPenyimpan(ctx context.Context, p PenyimpanLokmin) error {
	ls, err := p.MuatLokminTerakhir(ctx)
	if err != nil {
		return fmt.Errorf("muat notulen lokakarya mini: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range ls {
		l := ls[i]
		s.dok[l.Unit+"|"+l.ID] = &l
		if n, err := strconv.Atoi(strings.TrimPrefix(l.ID, "LM-")); err == nil && n > s.seq[l.Unit] {
			s.seq[l.Unit] = n
		}
	}
	s.simpan = p
	return nil
}

// Daftar mengembalikan notulen unit pada satu tahun, terbaru lebih dulu.
func (s *StoreLokmin) Daftar(unit string, tahun int) []Lokmin {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Lokmin
	for _, l := range s.dok {
		if l.Unit == unit && l.Waktu.Year() == tahun {
			out = append(out, salinLokmin(*l))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Waktu.After(out[j].Waktu) })
	return out
}

// Get mengembalikan notulen.
func (s *StoreLokmin) Get(unit, id string) (Lokmin, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.dok[unit+"|"+id]
	if !ok {
		return Lokmin{}, false
	}
	return salinLokmin(*l), true
}

// tulis menyimpan l sebagai revisi baru. s.mu dipegang.
func (s *StoreLokmin) tulis(ctx context.Context, l Lokmin, nama string, oleh audit.Pelaku, aksi string) error {
	l.Versi++
	l.Oleh, l.Diubah = nama, s.Now().Truncate(time.Microsecond)
	if s.simpan != nil {
		if err := s.simpan.SimpanRevisiLokmin(ctx, l); err != nil {
			return fmt.Errorf("simpan notulen %s: %w", l.ID, err)
		}
	}
	s.dok[l.Unit+"|"+l.ID] = &l
	if s.Audit != nil {
		s.Audit(oleh, "UPDATE lokakarya mini "+aksi, fmt.Sprintf("%s revisi %d", l.ID, l.Versi))
	}
	return nil
}

// Buat membuat notulen baru. RTL dari notulen yang ditetapkan sebelumnya dan belum selesai otomatis masuk daftar
// pemantauan (agenda "Pemantauan RTL lokakarya mini sebelumnya").
func (s *StoreLokmin) Buat(ctx context.Context, unit, jenis string, waktu time.Time, nama string, oleh audit.Pelaku) (Lokmin, error) {
	if _, ok := s.M.JenisLokminByKode(jenis); !ok {
		return Lokmin{}, ErrJenisLokmin
	}
	if waktu.IsZero() || waktu.Year() < 2000 || waktu.Year() > 2100 {
		return Lokmin{}, ErrWaktuLokmin
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	l := Lokmin{Unit: unit, Jenis: jenis, Waktu: waktu, Status: StatusDraf}
	var lalu *Lokmin
	for _, x := range s.dok {
		if x.Unit == unit && x.Terkunci() && x.Waktu.Before(waktu) && (lalu == nil || x.Waktu.After(lalu.Waktu)) {
			lalu = x
		}
	}
	if lalu != nil {
		for _, p := range lalu.Pantau {
			if p.Status != RTLSelesai {
				p.Catatan = ""
				l.Pantau = append(l.Pantau, p)
			}
		}
		for _, r := range lalu.RTLAktif() {
			l.Pantau = append(l.Pantau, PantauRTL{Asal: lalu.ID, RTLID: r.ID, Kegiatan: r.Kegiatan, PJ: r.PJ, Status: RTLBelum})
		}
	}
	s.seq[unit]++
	l.ID = "LM-" + strconv.Itoa(s.seq[unit])
	if err := s.tulis(ctx, l, nama, oleh, "buat"); err != nil {
		s.seq[unit]--
		return Lokmin{}, err
	}
	return salinLokmin(*s.dok[unit+"|"+l.ID]), nil
}

// Ubah menerapkan fn pada salinan notulen yang belum ditetapkan lalu menyimpannya sebagai revisi baru.
func (s *StoreLokmin) Ubah(ctx context.Context, unit, id, nama string, oleh audit.Pelaku, aksi string, fn func(l *Lokmin) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	lama, ok := s.dok[unit+"|"+id]
	if !ok {
		return ErrTidakAda
	}
	if lama.Terkunci() {
		return ErrTerkunci
	}
	l := salinLokmin(*lama)
	if err := fn(&l); err != nil {
		return err
	}
	return s.tulis(ctx, l, nama, oleh, aksi)
}

// IsianUmum adalah isian pokok notulen.
type IsianUmum struct {
	Tempat, Pemimpin, Kesimpulan, Dokumentasi, Tautan string
	Peserta, Agenda                                   []string
}

// ErrTautan menolak tautan dokumentasi yang bukan alamat https dari penyimpanan awan yang dikenal.
var ErrTautan = errors.New("tautan dokumentasi harus alamat https dari Google Drive, Google Docs, OneDrive, atau SharePoint")

// maksTautan membatasi panjang tautan yang disimpan.
const maksTautan = 500

// TautanDokumentasi memeriksa tautan dokumentasi: kosong diperbolehkan; selain itu harus https, tanpa nama pengguna atau port,
// dan hostnya salah satu penyimpanan awan yang dikenal (drive.google.com, docs.google.com, 1drv.ms, onedrive.live.com, atau
// subdomain sharepoint.com). Aplikasi hanya mencatat alamatnya; tidak pernah membuka atau mengunduh isinya.
func TautanDokumentasi(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if len(s) > maksTautan {
		return "", ErrTautan
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Host == "" {
		return "", ErrTautan
	}
	h := strings.ToLower(u.Hostname())
	switch h {
	case "drive.google.com", "docs.google.com", "1drv.ms", "onedrive.live.com":
	default:
		if !strings.HasSuffix(h, ".sharepoint.com") || len(h) <= len(".sharepoint.com") {
			return "", ErrTautan
		}
	}
	return u.String(), nil
}

// SimpanUmum menyimpan isian pokok notulen. Agenda hanya dari daftar baku jenis lokakarya mini ini.
func (s *StoreLokmin) SimpanUmum(ctx context.Context, unit, id string, in IsianUmum, nama string, oleh audit.Pelaku) error {
	for _, f := range []*string{&in.Tempat, &in.Pemimpin, &in.Kesimpulan, &in.Dokumentasi} {
		t, ok := teks(*f)
		if !ok {
			return ErrIsian
		}
		*f = t
	}
	tautan, err := TautanDokumentasi(in.Tautan)
	if err != nil {
		return err
	}
	var peserta []string
	for _, p := range in.Peserta {
		if t, ok := teks(p); ok && t != "" {
			peserta = append(peserta, t)
		}
	}
	if len(peserta) > maksBaris {
		return ErrIsian
	}
	return s.Ubah(ctx, unit, id, nama, oleh, "notulen", func(l *Lokmin) error {
		j, _ := s.M.JenisLokminByKode(l.Jenis)
		var agenda []string
		for _, a := range j.Agenda {
			for _, x := range in.Agenda {
				if x == a {
					agenda = append(agenda, a)
					break
				}
			}
		}
		l.Tempat, l.Pemimpin, l.Kesimpulan, l.Dokumentasi, l.Peserta, l.Agenda = in.Tempat, in.Pemimpin, in.Kesimpulan, in.Dokumentasi, peserta, agenda
		l.Tautan = tautan
		return nil
	})
}

// TambahPembahasan menambah satu permasalahan dan usulan pemecahannya.
func (s *StoreLokmin) TambahPembahasan(ctx context.Context, unit, id string, p Pembahasan, nama string, oleh audit.Pelaku) error {
	var ok1, ok2 bool
	p.Masalah, ok1 = teks(p.Masalah)
	p.Usulan, ok2 = teks(p.Usulan)
	if !ok1 || !ok2 || p.Masalah == "" || (p.Klaster != "" && !ada(s.M.Klaster, p.Klaster)) {
		return ErrIsian
	}
	p.Batal = false
	return s.Ubah(ctx, unit, id, nama, oleh, "pembahasan", func(l *Lokmin) error {
		if len(l.Pembahasan) >= maksBaris {
			return ErrIsian
		}
		l.Pembahasan = append(l.Pembahasan, p)
		return nil
	})
}

// TambahRTL menambah satu rencana tindak lanjut.
func (s *StoreLokmin) TambahRTL(ctx context.Context, unit, id string, r RTL, nama string, oleh audit.Pelaku) error {
	var ok1, ok2 bool
	r.Kegiatan, ok1 = teks(r.Kegiatan)
	r.PJ, ok2 = teks(r.PJ)
	if !ok1 || !ok2 || r.Kegiatan == "" || r.PJ == "" {
		return ErrIsian
	}
	return s.Ubah(ctx, unit, id, nama, oleh, "RTL", func(l *Lokmin) error {
		if len(l.RTL) >= maksBaris {
			return ErrIsian
		}
		r.ID, r.Batal = idBaru("R", len(l.RTL)), false
		l.RTL = append(l.RTL, r)
		return nil
	})
}

// Pantau mencatat status satu RTL lokakarya sebelumnya.
func (s *StoreLokmin) Pantau(ctx context.Context, unit, id, asal, rtlID, status, catatan, nama string, oleh audit.Pelaku) error {
	if !ada(StatusRTL, status) {
		return ErrIsian
	}
	catatan, ok := teks(catatan)
	if !ok {
		return ErrIsian
	}
	return s.Ubah(ctx, unit, id, nama, oleh, "pantau RTL", func(l *Lokmin) error {
		for i := range l.Pantau {
			if l.Pantau[i].Asal == asal && l.Pantau[i].RTLID == rtlID {
				l.Pantau[i].Status, l.Pantau[i].Catatan = status, catatan
				return nil
			}
		}
		return ErrTidakAda
	})
}

// BatalBaris menandai pembahasan ("P-<no>") atau RTL ("R-<no>") sebagai salah input; baris tetap ada di revisi.
func (s *StoreLokmin) BatalBaris(ctx context.Context, unit, id, baris, nama string, oleh audit.Pelaku) error {
	return s.Ubah(ctx, unit, id, nama, oleh, "batal "+baris, func(l *Lokmin) error {
		if strings.HasPrefix(baris, "P-") {
			n, err := strconv.Atoi(strings.TrimPrefix(baris, "P-"))
			if err != nil || n < 1 || n > len(l.Pembahasan) || l.Pembahasan[n-1].Batal {
				return ErrTidakAda
			}
			l.Pembahasan[n-1].Batal = true
			return nil
		}
		for i := range l.RTL {
			if l.RTL[i].ID == baris && !l.RTL[i].Batal {
				l.RTL[i].Batal = true
				return nil
			}
		}
		return ErrTidakAda
	})
}

// Tetapkan mengunci notulen dengan tanda tangan Kepala Puskesmas.
func (s *StoreLokmin) Tetapkan(ctx context.Context, unit, id string, p Penetapan, oleh audit.Pelaku) error {
	return s.Ubah(ctx, unit, id, p.Nama, oleh, "tetapkan", func(l *Lokmin) error {
		if l.Pemimpin == "" || len(l.Peserta) == 0 || l.Kesimpulan == "" {
			return ErrNotulenKurang
		}
		p.Waktu = s.Now().Truncate(time.Microsecond)
		l.Status, l.Ditetapkan = StatusDitetapkan, &p
		return nil
	})
}

// PostgresLokmin menyimpan revisi notulen di PostgreSQL (tabel lokmin_revisi).
type PostgresLokmin struct{ Pool *pgxpool.Pool }

// SimpanRevisiLokmin menyisipkan satu revisi; revisi lama tidak dapat diganti.
func (pg *PostgresLokmin) SimpanRevisiLokmin(ctx context.Context, l Lokmin) error {
	isi, err := json.Marshal(l)
	if err != nil {
		return fmt.Errorf("kodekan notulen: %w", err)
	}
	if l.Versi < 1 || l.Versi > 1_000_000 {
		return errors.New("versi notulen tidak valid")
	}
	err = kueri.New(pg.Pool).SimpanRevisiLokmin(ctx, kueri.SimpanRevisiLokminParams{FacilityID: l.Unit, ID: l.ID,
		Versi: int32(l.Versi), Status: l.Status, Waktu: l.Waktu, Isi: isi, Oleh: l.Oleh, DibuatAt: l.Diubah}) // #nosec G115 -- rentang diperiksa di atas
	if err != nil {
		return fmt.Errorf("simpan revisi notulen: %w", err)
	}
	return nil
}

// MuatLokminTerakhir membaca revisi terakhir setiap notulen.
func (pg *PostgresLokmin) MuatLokminTerakhir(ctx context.Context) ([]Lokmin, error) {
	rows, err := kueri.New(pg.Pool).RevisiLokminTerakhir(ctx)
	if err != nil {
		return nil, fmt.Errorf("baca notulen: %w", err)
	}
	out := make([]Lokmin, 0, len(rows))
	for _, x := range rows {
		var l Lokmin
		if err := json.Unmarshal(x.Isi, &l); err != nil {
			return nil, fmt.Errorf("baca notulen %s %s: %w", x.FacilityID, x.ID, err)
		}
		out = append(out, l)
	}
	return out, nil
}
