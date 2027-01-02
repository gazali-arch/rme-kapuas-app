package posyandu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"sync"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Catatan adalah hasil kegiatan Posyandu untuk satu sasaran. Tidak dapat diubah atau dihapus (AGENTS 3.3).
type Catatan struct {
	ID       string
	MutasiID string // client_mutation_id: kiriman ulang formulir tidak menggandakan catatan (AGENTS 7.3)
	Unit     string // facility_id Puskesmas induk
	Posyandu string
	PasienID string
	Kelompok string
	Waktu    time.Time
	Isian    map[string]string
	Temuan   []Temuan
	Selisih  string // perubahan berat badan dibanding penimbangan sebelumnya di kelompok yang sama
	Sumber   string // "daring" (formulir) atau "luring" (dicatat tanpa sinyal, dikirim kemudian)
	Oleh     string
	OlehID   string
}

// Sumber catatan.
const (
	SumberDaring = "daring"
	SumberLuring = "luring"
)

// Rujuk menyatakan catatan memuat temuan yang perlu dirujuk ke nakes.
func (c Catatan) Rujuk() bool { return AdaRujuk(c.Temuan) }

// Galat yang aman ditampilkan kepada kader.
var (
	ErrMutasi      = errors.New("formulir tidak lengkap; buka ulang formulir pencatatan")
	ErrTidakCocok  = errors.New("sasaran tidak sesuai kelompok ini (periksa umur dan jenis kelamin)")
	ErrTanpaTglLhr = errors.New("tanggal lahir sasaran belum tercatat; minta nakes Puskesmas melengkapinya")
)

// reMutasi menerima 32 digit heksadesimal (formulir daring) atau UUID (sinkronisasi tanpa sinyal tahap berikutnya).
var reMutasi = regexp.MustCompile(`^([0-9a-f]{32}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)

// MutasiSah menyatakan client_mutation_id berformat sah.
func MutasiSah(id string) bool { return reMutasi.MatchString(id) }

// Penyimpan menyimpan catatan secara permanen.
type Penyimpan interface {
	// Simpan mengembalikan false bila client_mutation_id sudah pernah tersimpan.
	Simpan(ctx context.Context, c Catatan) (bool, error)
	MuatSejak(ctx context.Context, sejak time.Time) ([]Catatan, error)
}

// Store menyimpan catatan Posyandu di memori, berurutan menurut waktu.
type Store struct {
	mu     sync.Mutex
	M      *Master
	Now    func() time.Time
	Audit  func(oleh audit.Pelaku, aksi, target string)
	urut   []*Catatan
	mutasi map[string]*Catatan
	byID   map[string]*Catatan
	simpan Penyimpan
	// Hasil kunjungan rumah kader (kunjungan.go).
	kr       []*KunjunganRumah
	krMutasi map[string]*KunjunganRumah
	// Pantau memberi sasaran pemantauan lanjutan dari Pustu untuk daftar kunjungan rumah (SumberPantau). nil: tanpa.
	Pantau func(unit, posyandu string, now time.Time) []Pantau
	// Rekap mingguan dari kader (rekap.go).
	rm       []*RekapMingguan
	rmMutasi map[string]*RekapMingguan
}

// NewStore membuat Store.
func NewStore(m *Master, now func() time.Time) *Store {
	return &Store{M: m, Now: now, mutasi: map[string]*Catatan{}, byID: map[string]*Catatan{}, krMutasi: map[string]*KunjunganRumah{}, rmMutasi: map[string]*RekapMingguan{}}
}

// JangkaMuat adalah rentang catatan yang dimuat saat server mulai (riwayat penimbangan dan rekap 12 bulan).
const JangkaMuat = 13 * 31 * 24 * time.Hour

// PakaiPenyimpan memuat catatan 13 bulan terakhir dan memakai penyimpan untuk catatan berikutnya.
func (s *Store) PakaiPenyimpan(ctx context.Context, p Penyimpan) error {
	cs, err := p.MuatSejak(ctx, s.Now().Add(-JangkaMuat))
	if err != nil {
		return fmt.Errorf("muat catatan Posyandu: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.muatKunjungan(ctx, p); err != nil {
		return err
	}
	if err := s.muatRekap(ctx, p); err != nil {
		return err
	}
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].Waktu.Before(cs[j].Waktu) })
	for i := range cs {
		s.tambah(cs[i])
	}
	s.simpan = p
	return nil
}

func (s *Store) tambah(c Catatan) *Catatan {
	x := &c
	// Catatan luring dapat bertanggal lebih awal: sisipkan pada urutan waktunya (biasanya di akhir).
	i := len(s.urut)
	for i > 0 && s.urut[i-1].Waktu.After(c.Waktu) {
		i--
	}
	s.urut = append(s.urut, nil)
	copy(s.urut[i+1:], s.urut[i:])
	s.urut[i] = x
	s.mutasi[c.MutasiID], s.byID[c.ID] = x, x
	return x
}

func salin(c *Catatan) Catatan {
	out := *c
	out.Isian = make(map[string]string, len(c.Isian))
	for k, v := range c.Isian {
		out.Isian[k] = v
	}
	out.Temuan = append([]Temuan(nil), c.Temuan...)
	return out
}

// Simpan menyimpan satu catatan. Isian sudah divalidasi; temuan dan selisih berat badan dihitung di sini. Bila
// client_mutation_id sudah tersimpan, catatan lama dikembalikan dengan baru=false (tidak ada catatan ganda).
// c.Waktu kosong berarti sekarang; catatan luring membawa waktu pencatatan yang sudah diperiksa pemanggil.
func (s *Store) Simpan(ctx context.Context, c Catatan, jk string, bulan int, oleh audit.Pelaku) (Catatan, bool, error) {
	if !MutasiSah(c.MutasiID) {
		return Catatan{}, false, ErrMutasi
	}
	k, ok := s.M.KelompokByKode(c.Kelompok)
	switch {
	case !ok:
		return Catatan{}, false, ErrTidakCocok
	case bulan < 0:
		return Catatan{}, false, ErrTanpaTglLhr
	case !k.Cocok(bulan, jk):
		return Catatan{}, false, ErrTidakCocok
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if lama, ada := s.mutasi[c.MutasiID]; ada {
		if lama.Unit != c.Unit || lama.Posyandu != c.Posyandu {
			return Catatan{}, false, ErrMutasi
		}
		return salin(lama), false, nil
	}
	c.ID = "PSY-" + c.MutasiID
	if c.Waktu.IsZero() {
		c.Waktu = s.Now()
	}
	c.Waktu = c.Waktu.Truncate(time.Microsecond)
	if c.Sumber == "" {
		c.Sumber = SumberDaring
	}
	c.Temuan = s.M.Nilai(c.Kelompok, jk, bulan, c.Isian)
	if t, ok := s.naikTidak(c, bulan); ok {
		c.Temuan = append([]Temuan{t}, c.Temuan...)
	}
	c.Selisih = s.selisih(c)
	if s.simpan != nil {
		baru, err := s.simpan.Simpan(ctx, c)
		if err != nil {
			return Catatan{}, false, fmt.Errorf("simpan catatan Posyandu: %w", err)
		}
		if !baru {
			// Sudah tersimpan oleh proses lain (mis. dua tab). Catatan itu dimuat saat server mulai ulang.
			return c, false, nil
		}
	}
	x := s.tambah(c)
	if s.Audit != nil {
		s.Audit(oleh, "CREATE catatan posyandu "+c.Kelompok, c.ID)
	}
	return salin(x), true, nil
}

// selisih membandingkan berat badan dengan penimbangan sebelumnya pada kelompok yang sama. Hanya angka, tanpa
// penilaian naik cukup atau tidak (tabel kenaikan berat badan minimal belum ada di data, perlu konfirmasi).
func (s *Store) selisih(c Catatan) string {
	bb, ok := rajal.Persepuluhan(c.Isian["bb"])
	if !ok {
		return ""
	}
	for i := len(s.urut) - 1; i >= 0; i-- {
		x := s.urut[i]
		if x.PasienID != c.PasienID || x.Kelompok != c.Kelompok || !x.Waktu.Before(c.Waktu) {
			continue
		}
		lama, ok := rajal.Persepuluhan(x.Isian["bb"])
		if !ok {
			continue
		}
		t := TglID(x.Waktu)
		switch d := bb - lama; {
		case d > 0:
			return "Naik " + rajal.TeksPersepuluhan(d) + " kg dibanding penimbangan " + t
		case d < 0:
			return "Turun " + rajal.TeksPersepuluhan(-d) + " kg dibanding penimbangan " + t
		default:
			return "Tetap dibanding penimbangan " + t
		}
	}
	return "Penimbangan pertama yang tercatat"
}

var namaBulan = [...]string{"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

// TglID menulis tanggal WIB singkat, mis. "12 Nov 2026".
func TglID(t time.Time) string {
	t = t.In(loket.WIB)
	return fmt.Sprintf("%d %s %d", t.Day(), namaBulan[t.Month()], t.Year())
}

// Penilaian naik/tidak naik berat badan balita (KMS Buku KIA 2024): Naik (N) bila kenaikan berat badan dibanding
// penimbangan bulan lalu sama dengan KBM atau lebih; Tidak naik (T) bila kurang, dan dirujuk. Bila bulan lalu tidak
// ditimbang atau ini penimbangan pertama, belum dapat dinilai.
const (
	PemeriksaanNT  = "Kenaikan berat badan (N/T)"
	HasilNaik      = "Naik (N)"
	HasilTidakNaik = "Tidak naik (T)"
)

func bulanKe(t time.Time) int {
	t = t.In(loket.WIB)
	return t.Year()*12 + int(t.Month())
}

// naikTidak dipanggil dengan s.mu terkunci.
func (s *Store) naikTidak(c Catatan, bulan int) (Temuan, bool) {
	if c.Kelompok != Balita {
		return Temuan{}, false
	}
	bb, ok := rajal.Persepuluhan(c.Isian["bb"])
	if !ok {
		return Temuan{}, false
	}
	kbm, ok := s.M.KBMUntuk(bulan)
	if !ok {
		return Temuan{}, false
	}
	ini := bulanKe(c.Waktu)
	for i := len(s.urut) - 1; i >= 0; i-- {
		x := s.urut[i]
		if x.PasienID != c.PasienID || x.Kelompok != Balita || !x.Waktu.Before(c.Waktu) {
			continue
		}
		lama, ok := rajal.Persepuluhan(x.Isian["bb"])
		if !ok {
			continue
		}
		switch bulanKe(x.Waktu) {
		case ini:
			continue // penimbangan lain di bulan yang sama: bandingkan dengan bulan lalu
		case ini - 1:
			naik := (bb - lama) * 100 // persepuluhan kg ke gram
			nilai := fmt.Sprintf("%+d g (KBM %d g)", naik, kbm)
			if naik >= kbm {
				return Temuan{Pemeriksaan: PemeriksaanNT, Nilai: nilai, Hasil: HasilNaik}, true
			}
			return Temuan{Pemeriksaan: PemeriksaanNT, Nilai: nilai, Hasil: HasilTidakNaik, Rujuk: true}, true
		default:
			return Temuan{Pemeriksaan: PemeriksaanNT, Hasil: "Belum dapat dinilai: bulan lalu tidak ditimbang"}, true
		}
	}
	return Temuan{Pemeriksaan: PemeriksaanNT, Hasil: "Belum dapat dinilai: penimbangan pertama"}, true
}

// ByID mengembalikan catatan menurut ID.
func (s *Store) ByID(id string) (Catatan, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	x, ok := s.byID[id]
	if !ok {
		return Catatan{}, false
	}
	return salin(x), true
}

// Antara mengembalikan catatan satu Posyandu pada [dari, sampai), urut waktu.
func (s *Store) Antara(unit, posyandu string, dari, sampai time.Time) []Catatan {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Catatan
	for _, x := range s.urut {
		if x.Unit == unit && x.Posyandu == posyandu && !x.Waktu.Before(dari) && x.Waktu.Before(sampai) {
			out = append(out, salin(x))
		}
	}
	return out
}

// CatatanUnit mengembalikan catatan seluruh Posyandu milik unit pada [dari, sampai), urut waktu.
func (s *Store) CatatanUnit(unit string, dari, sampai time.Time) []Catatan {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Catatan
	for _, x := range s.urut {
		if x.Unit == unit && !x.Waktu.Before(dari) && x.Waktu.Before(sampai) {
			out = append(out, salin(x))
		}
	}
	return out
}

// Riwayat mengembalikan paling banyak n catatan terakhir sasaran pada kelompok, terbaru lebih dulu.
func (s *Store) Riwayat(pasien, kelompok string, n int) []Catatan {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Catatan
	for i := len(s.urut) - 1; i >= 0 && len(out) < n; i-- {
		if x := s.urut[i]; x.PasienID == pasien && x.Kelompok == kelompok {
			out = append(out, salin(x))
		}
	}
	return out
}

// BarisRekap adalah rekap satu Posyandu dalam satu periode.
type BarisRekap struct {
	Posyandu string
	Jumlah   map[string]int // per kelompok
	Total    int
	Sasaran  int // sasaran berbeda yang tercatat
	Rujuk    int // catatan dengan temuan perlu dirujuk
	// Balita naik (N) dan tidak naik (T) menurut KBM.
	Naik, TidakNaik int
}

// Rekap menghitung catatan per Posyandu milik unit pada [dari, sampai). Posyandu tanpa catatan tidak ada di peta;
// pemanggil menampilkan baris nol (zero reporting).
func (s *Store) Rekap(unit string, dari, sampai time.Time) map[string]*BarisRekap {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]*BarisRekap{}
	unik := map[string]map[string]bool{}
	for _, x := range s.urut {
		if x.Unit != unit || x.Waktu.Before(dari) || !x.Waktu.Before(sampai) {
			continue
		}
		b, ok := out[x.Posyandu]
		if !ok {
			b = &BarisRekap{Posyandu: x.Posyandu, Jumlah: map[string]int{}}
			out[x.Posyandu], unik[x.Posyandu] = b, map[string]bool{}
		}
		b.Jumlah[x.Kelompok]++
		b.Total++
		if !unik[x.Posyandu][x.PasienID] {
			unik[x.Posyandu][x.PasienID] = true
			b.Sasaran++
		}
		if AdaRujuk(x.Temuan) {
			b.Rujuk++
		}
		for _, t := range x.Temuan {
			if t.Pemeriksaan == PemeriksaanNT {
				switch t.Hasil {
				case HasilNaik:
					b.Naik++
				case HasilTidakNaik:
					b.TidakNaik++
				}
			}
		}
	}
	return out
}

// Postgres menyimpan catatan di tabel posyandu_catatan.
type Postgres struct{ Pool *pgxpool.Pool }

// Simpan menyisipkan catatan; false bila client_mutation_id sudah ada.
func (pg *Postgres) Simpan(ctx context.Context, c Catatan) (bool, error) {
	isi, err := json.Marshal(c)
	if err != nil {
		return false, fmt.Errorf("kodekan catatan Posyandu: %w", err)
	}
	n, err := kueri.New(pg.Pool).SimpanCatatanPosyandu(ctx, kueri.SimpanCatatanPosyanduParams{ID: c.ID, ClientMutationID: c.MutasiID,
		FacilityID: c.Unit, PosyanduID: c.Posyandu, PatientID: c.PasienID, Kelompok: c.Kelompok, VisitedAt: c.Waktu, Isi: isi, Oleh: c.Oleh})
	if err != nil {
		return false, fmt.Errorf("simpan catatan Posyandu: %w", err)
	}
	return n == 1, nil
}

// MuatSejak membaca catatan sejak waktu tertentu (filter tanggal wajib).
func (pg *Postgres) MuatSejak(ctx context.Context, sejak time.Time) ([]Catatan, error) {
	rows, err := kueri.New(pg.Pool).CatatanPosyanduSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("baca catatan Posyandu: %w", err)
	}
	out := make([]Catatan, 0, len(rows))
	for _, isi := range rows {
		var c Catatan
		if err := json.Unmarshal(isi, &c); err != nil {
			return nil, fmt.Errorf("baca catatan Posyandu: %w", err)
		}
		out = append(out, c)
	}
	return out, nil
}
