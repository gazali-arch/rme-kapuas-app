// Package ranap adalah Rawat Inap Puskesmas tahap 1 (PRD 4.C): penerimaan dari UGD/Poli (SPR), persetujuan dan
// orientasi 3P, asesmen awal dan penilaian risiko, observasi TTV dengan EWS otomatis, CPPT dan pemberian obat (MAR),
// serta resume pulang yang mengunci catatan. Tab 5 PONED/persalinan menyusul.
package ranap

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// RTLRawatInap adalah rencana tindak lanjut pemeriksaan yang menjadi Surat Perintah Rawat (SPR).
const RTLRawatInap = "Rujuk ke rawat inap"

// Status rawat inap.
const (
	StatusAktif  = "AKTIF"
	StatusPulang = "PULANG"
)

// Batas panjang isian bebas.
const (
	maksTeks  = 2000
	maksBaris = 200
)

// Peristiwa adalah satu catatan riwayat (statusHistory, pindah tempat tidur, ganti DPJP).
type Peristiwa struct {
	Waktu  time.Time `json:"waktu"`
	Jenis  string    `json:"jenis"`
	Uraian string    `json:"uraian"`
	Oleh   string    `json:"oleh"`
}

// Persetujuan adalah persetujuan dirawat (RM 3), orientasi 3P (RM 4), dan sentralisasi obat (RM 5).
type Persetujuan struct {
	Waktu        time.Time `json:"waktu"`
	Penanggung   string    `json:"penanggung"`
	Hubungan     string    `json:"hubungan"`
	Orientasi    []string  `json:"orientasi"`
	Sentralisasi bool      `json:"sentralisasi_obat"`
	Oleh         string    `json:"oleh"`
}

// Pernyataan adalah pernyataan penolakan (dirawat, tindakan, minum obat) atau pulang atas permintaan sendiri.
type Pernyataan struct {
	Waktu      time.Time `json:"waktu"`
	Jenis      string    `json:"jenis"`
	Isi        string    `json:"isi"`
	Penanggung string    `json:"penanggung"`
	Hubungan   string    `json:"hubungan"`
	Oleh       string    `json:"oleh"`
}

// SerahTerima adalah serah terima pasien antarpetugas atau antarshift dengan format SBAR.
type SerahTerima struct {
	Waktu       time.Time `json:"waktu"`
	Dari        string    `json:"dari"`
	Ke          string    `json:"ke"`
	Situasi     string    `json:"s"`
	Latar       string    `json:"b"`
	Asesmen     string    `json:"a"`
	Rekomendasi string    `json:"r"`
}

// CatatPenilaian adalah penilaian risiko beserta waktu dan pengisi.
type CatatPenilaian struct {
	Penilaian
	Waktu time.Time `json:"waktu"`
	Oleh  string    `json:"oleh"`
}

// Observasi adalah satu baris lembar observasi TTV (RM 8). Suhu dalam persepuluhan derajat Celsius.
type Observasi struct {
	Waktu     time.Time `json:"waktu"`
	RR        int       `json:"rr"`
	SpO2      int       `json:"spo2"`
	O2        string    `json:"o2"`
	O2Lpm     int       `json:"o2_lpm,omitempty"`
	Sistolik  int       `json:"sistolik"`
	Diastolik int       `json:"diastolik"`
	Nadi      int       `json:"nadi"`
	Suhu      int       `json:"suhu_persepuluhan"`
	Kesadaran int       `json:"kesadaran"`
	Nyeri     int       `json:"nyeri"`
	Intake    *int      `json:"intake_ml,omitempty"`
	Output    *int      `json:"output_ml,omitempty"`
	EWS       EWS       `json:"ews"`
	Oleh      string    `json:"oleh"`
}

// SuhuTeks menampilkan suhu dengan satu desimal.
func (o Observasi) SuhuTeks() string { return fmt.Sprintf("%d,%d", o.Suhu/10, o.Suhu%10) }

// TTD adalah tanda tangan elektronik (PIN) pada catatan rawat inap.
type TTD struct {
	UserID string    `json:"user_id"`
	Nama   string    `json:"nama"`
	Peran  string    `json:"peran"`
	Waktu  time.Time `json:"waktu"`
	Sidik  string    `json:"sha256,omitempty"`
	Metode string    `json:"metode"`
}

// CPPT adalah satu catatan perkembangan pasien terintegrasi (RM 7). Instruksi lisan (PO/VO) wajib diverifikasi
// DPJP dengan tanda tangan (remote sign-off).
type CPPT struct {
	Waktu     time.Time `json:"waktu"`
	Profesi   string    `json:"profesi"`
	Oleh      string    `json:"oleh"`
	OlehID    string    `json:"oleh_id,omitempty"`
	S         string    `json:"s"`
	O         string    `json:"o"`
	A         string    `json:"a"`
	P         string    `json:"p"`
	Instruksi string    `json:"instruksi,omitempty"`
	Jenis     string    `json:"jenis,omitempty"` // "", "PO", atau "VO"
	Pemberi   string    `json:"pemberi,omitempty"`
	Verif     *TTD      `json:"verifikasi,omitempty"`
}

// PerluVerifikasi menyatakan instruksi lisan yang belum diverifikasi.
func (c CPPT) PerluVerifikasi() bool { return c.Jenis != "" && c.Verif == nil }

// MAR adalah satu catatan pemberian obat (RM 9).
type MAR struct {
	Waktu   time.Time `json:"waktu"`
	Kode    string    `json:"kode"`
	Catatan string    `json:"catatan,omitempty"`
	Oleh    string    `json:"oleh"`
}

// Obat adalah satu baris lembar pemberian obat.
type Obat struct {
	Nama      string    `json:"nama"`
	Dosis     string    `json:"dosis"`
	Rute      string    `json:"rute"`
	Frekuensi string    `json:"frekuensi"`
	Mulai     time.Time `json:"mulai"`
	Oleh      string    `json:"oleh"`
	Henti     bool      `json:"henti,omitempty"`
	HentiAt   time.Time `json:"henti_at,omitzero"`
	MAR       []MAR     `json:"mar,omitempty"`
}

// Pulang adalah resume pulang (Tab 6). Setelah diisi catatan rawat inap terkunci.
type Pulang struct {
	Waktu   time.Time  `json:"waktu"`
	Cara    string     `json:"cara"`
	Kondisi string     `json:"kondisi"`
	Dx      []rajal.Dx `json:"dx"`
	Resume  string     `json:"resume"`
	Kontrol string     `json:"kontrol,omitempty"`
	Oleh    string     `json:"oleh"`
	TTD     *TTD       `json:"tanda_tangan,omitempty"`
}

// Rawat adalah satu episode rawat inap (Encounter class IMP).
type Rawat struct {
	ID          string     `json:"id"`
	Nomor       int        `json:"nomor"`
	Unit        string     `json:"facility_id"`
	PasienID    string     `json:"patient_id"`
	AsalVID     string     `json:"asal_encounter_id"`
	Masuk       time.Time  `json:"masuk"`
	Bed         string     `json:"bed"`
	DPJP        string     `json:"dpjp"`
	DPJPBersama []string   `json:"dpjp_rawat_bersama,omitempty"`
	Indikasi    string     `json:"indikasi"`
	DxMasuk     []rajal.Dx `json:"dx_masuk,omitempty"`
	Kebidanan   bool       `json:"kebidanan,omitempty"`
	// TitikLayanan adalah ID titik layanan Pustu/UPKDK bila persalinan dicatat di sana (tanpa tempat tidur dan tanpa
	// rawat inap); kosong untuk rawat inap di gedung Puskesmas.
	TitikLayanan string            `json:"titik_layanan,omitempty"`
	Riwayat      []Peristiwa       `json:"riwayat,omitempty"`
	Persetujuan  *Persetujuan      `json:"persetujuan,omitempty"`
	Pernyataan   []Pernyataan      `json:"pernyataan,omitempty"`
	SerahTerima  []SerahTerima     `json:"serah_terima,omitempty"`
	Asesmen      map[string]string `json:"asesmen,omitempty"`
	Penilaian    []CatatPenilaian  `json:"penilaian,omitempty"`
	Observasi    []Observasi       `json:"observasi,omitempty"`
	CPPT         []CPPT            `json:"cppt,omitempty"`
	Obat         []Obat            `json:"obat,omitempty"`
	// PermintaanObat adalah resep rawat inap ke Apotek (permintaan_obat.go).
	PermintaanObat []PermintaanObat `json:"permintaan_obat,omitempty"`
	Pulang         *Pulang          `json:"pulang,omitempty"`
	Persalinan     *Persalinan      `json:"persalinan,omitempty"`
}

// Status mengembalikan AKTIF atau PULANG.
func (r Rawat) Status() string {
	if r.Pulang != nil {
		return StatusPulang
	}
	return StatusAktif
}

// Terkunci menyatakan catatan sudah dipulangkan.
func (r Rawat) Terkunci() bool { return r.Pulang != nil }

// HariRawat menghitung lama dirawat: tanggal keluar dikurangi tanggal masuk, paling sedikit 1 hari. Pasien yang masih
// dirawat dihitung sampai now.
func (r Rawat) HariRawat(now time.Time) int {
	akhir := now
	if r.Pulang != nil {
		akhir = r.Pulang.Waktu
	}
	a := time.Date(r.Masuk.In(loket.WIB).Year(), r.Masuk.In(loket.WIB).Month(), r.Masuk.In(loket.WIB).Day(), 0, 0, 0, 0, time.UTC)
	b := time.Date(akhir.In(loket.WIB).Year(), akhir.In(loket.WIB).Month(), akhir.In(loket.WIB).Day(), 0, 0, 0, 0, time.UTC)
	return max(1, int(b.Sub(a).Hours()/24))
}

// ObsTerakhir mengembalikan observasi terbaru.
func (r Rawat) ObsTerakhir() (Observasi, bool) {
	if len(r.Observasi) == 0 {
		return Observasi{}, false
	}
	return r.Observasi[len(r.Observasi)-1], true
}

// ObsAkhir mengembalikan observasi terbaru untuk template (nil bila belum ada).
func (r Rawat) ObsAkhir() *Observasi {
	if o, ok := r.ObsTerakhir(); ok {
		return &o
	}
	return nil
}

// NilaiAkhir mengembalikan penilaian terbaru satu instrumen untuk template (nil bila belum ada).
func (r Rawat) NilaiAkhir(instr string) *CatatPenilaian {
	if p, ok := r.PenilaianTerakhir(instr); ok {
		return &p
	}
	return nil
}

// PenilaianTerakhir mengembalikan penilaian terbaru satu instrumen.
func (r Rawat) PenilaianTerakhir(instr string) (CatatPenilaian, bool) {
	for i := len(r.Penilaian) - 1; i >= 0; i-- {
		if r.Penilaian[i].Instrumen == instr {
			return r.Penilaian[i], true
		}
	}
	return CatatPenilaian{}, false
}

// InstruksiTertunda menghitung instruksi lisan yang belum diverifikasi DPJP.
func (r Rawat) InstruksiTertunda() int {
	n := 0
	for _, c := range r.CPPT {
		if c.PerluVerifikasi() {
			n++
		}
	}
	return n
}

// AdaPernyataan menyatakan ada pernyataan berjenis tertentu.
func (r Rawat) AdaPernyataan(jenis string) bool {
	for _, p := range r.Pernyataan {
		if p.Jenis == jenis {
			return true
		}
	}
	return false
}

// Galat yang boleh ditampilkan.
var (
	ErrTidakAda      = errors.New("data rawat inap tidak ditemukan pada Puskesmas ini")
	ErrTerkunci      = errors.New("pasien sudah dipulangkan; catatan rawat inap terkunci")
	ErrBukanSPR      = errors.New("kunjungan ini tidak memiliki rencana tindak lanjut rawat inap")
	ErrSudahMasuk    = errors.New("kunjungan ini sudah diterima di rawat inap")
	ErrBedTerpakai   = errors.New("tempat tidur sedang terisi pasien lain")
	ErrBedTidakAda   = errors.New("pilih tempat tidur yang tersedia")
	ErrWajib         = errors.New("lengkapi isian yang wajib")
	ErrPilihan       = errors.New("pilihan tidak dikenal")
	ErrTTV           = errors.New("nilai tanda vital tidak sah")
	ErrIndeks        = errors.New("baris tidak ditemukan")
	ErrSudahVerif    = errors.New("instruksi sudah diverifikasi")
	ErrBukanLisan    = errors.New("hanya instruksi lisan (PO/VO) yang diverifikasi")
	ErrObatHenti     = errors.New("obat sudah dihentikan")
	ErrPerluAPS      = errors.New("pulang atas permintaan sendiri wajib disertai pernyataan pulang atas permintaan sendiri di Tab 1")
	ErrDxPulang      = errors.New("isi diagnosis pulang dengan kode ICD-10 yang dikenal")
	ErrBukanRanap    = errors.New("puskesmas ini bukan Puskesmas Rawat Inap")
	ErrPasienTakAda  = errors.New("pasien tidak ditemukan")
	ErrBukanUnitAsal = errors.New("kunjungan tidak ditemukan pada Puskesmas ini")
	ErrAngka         = errors.New("isi dengan bilangan bulat")
	ErrWaktu         = errors.New("isi tanggal dan jam dengan benar")
)

// Penyimpan menyimpan rawat inap secara permanen; ditulis lebih dulu, memori diubah bila penulisan berhasil.
type Penyimpan interface {
	Simpan(ctx context.Context, r Rawat) error
	Muat(ctx context.Context, sejak time.Time) ([]Rawat, error)
	NomorTerakhir(ctx context.Context) (int, error)
	SimpanKlaim(ctx context.Context, k Klaim) error
	MuatKlaim(ctx context.Context) ([]Klaim, error)
	SimpanTriase(ctx context.Context, c CatatTriase, visitedAt time.Time) error
	MuatTriase(ctx context.Context, sejak time.Time) ([]CatatTriase, error)
}

// Store menyimpan rawat inap di memori.
type Store struct {
	mu     sync.Mutex
	Lk     *loket.Store
	Rj     *rajal.Store
	M      *Master
	rawat  map[string]*Rawat
	triase map[string]*CatatTriase
	klaim  map[string]*Klaim
	nomor  int
	simpan Penyimpan
	// SetelahPulang dipanggil (di luar kunci) sesudah pasien berhasil dipulangkan, mis. untuk menaruh pengiriman SATUSEHAT
	// di antrean. Galatnya hanya dicatat; tidak membatalkan pemulangan.
	SetelahPulang func(Rawat)
	// CekSerah menyatakan Apotek sudah mencatat penyerahan untuk kunci tertentu (KunciSerah). Dipakai agar permintaan yang
	// stoknya sudah terpotong tidak dapat dibatalkan walau penandaan DISERAHKAN belum selesai. Boleh nil.
	CekSerah func(kunci string) bool
}

// NewStore membuat Store.
func NewStore(rj *rajal.Store, m *Master) *Store {
	return &Store{Lk: rj.Lk, Rj: rj, M: m, rawat: map[string]*Rawat{}, triase: map[string]*CatatTriase{}, klaim: map[string]*Klaim{}}
}

// PakaiPenyimpan memuat pasien yang masih dirawat, yang masuk 90 hari terakhir, dan triase UGD 90 hari terakhir,
// lalu menulis ke database.
func (s *Store) PakaiPenyimpan(ctx context.Context, p Penyimpan) error {
	daftar, err := p.Muat(ctx, s.Lk.Now().Add(-loket.JendelaMuat))
	if err != nil {
		return fmt.Errorf("muat rawat inap: %w", err)
	}
	n, err := p.NomorTerakhir(ctx)
	if err != nil {
		return fmt.Errorf("nomor rawat inap: %w", err)
	}
	tr, err := p.MuatTriase(ctx, s.Lk.Now().Add(-loket.JendelaMuat))
	if err != nil {
		return fmt.Errorf("muat triase UGD: %w", err)
	}
	kl, err := p.MuatKlaim(ctx)
	if err != nil {
		return fmt.Errorf("muat klaim rawat inap: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range daftar {
		r := daftar[i]
		s.rawat[r.ID] = &r
		s.nomor = max(s.nomor, r.Nomor)
	}
	s.nomor = max(s.nomor, n)
	for i := range tr {
		c := tr[i]
		s.triase[c.VID] = &c
	}
	for i := range kl {
		k := kl[i]
		s.klaim[k.RawatID] = &k
	}
	s.simpan = p
	return nil
}

// JumlahEntri mengembalikan jumlah episode rawat inap, triase UGD, dan klaim di memori (O(1), tanpa pemindaian data).
func (s *Store) JumlahEntri() (rawat, triase, klaim int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.rawat), len(s.triase), len(s.klaim)
}

func (s *Store) tulis(ctx context.Context, r Rawat) error {
	if s.simpan == nil {
		return nil
	}
	if err := s.simpan.Simpan(ctx, r); err != nil {
		return fmt.Errorf("catatan rawat inap belum tersimpan, coba lagi: %w", err)
	}
	return nil
}

func salin(r *Rawat) (Rawat, error) {
	b, err := json.Marshal(r)
	if err != nil {
		return Rawat{}, fmt.Errorf("salin rawat inap: %w", err)
	}
	var cp Rawat
	if err := json.Unmarshal(b, &cp); err != nil {
		return Rawat{}, fmt.Errorf("salin rawat inap: %w", err)
	}
	return cp, nil
}

// Get mengembalikan salinan rawat inap.
func (s *Store) Get(id string) (Rawat, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rawat[id]
	if !ok {
		return Rawat{}, false
	}
	cp, err := salin(r)
	return cp, err == nil
}

// Daftar mengembalikan rawat inap unit yang memenuhi saring, terbaru masuk lebih dulu.
func (s *Store) Daftar(unit string, saring func(r *Rawat) bool) []Rawat {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Rawat
	for _, r := range s.rawat {
		if r.Unit != unit || (saring != nil && !saring(r)) {
			continue
		}
		if cp, err := salin(r); err == nil {
			out = append(out, cp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Masuk.After(out[j].Masuk) })
	return out
}

// Aktif mengembalikan pasien yang sedang dirawat di unit.
func (s *Store) Aktif(unit string) []Rawat {
	return s.Daftar(unit, func(r *Rawat) bool { return r.Pulang == nil && r.TitikLayanan == "" })
}

// Periode mengembalikan rawat inap unit yang masuk sebelum sampai dan belum pulang atau pulang sejak dari.
func (s *Store) Periode(unit string, dari, sampai time.Time) []Rawat {
	return s.Daftar(unit, func(r *Rawat) bool {
		return r.TitikLayanan == "" && r.Masuk.Before(sampai) && (r.Pulang == nil || !r.Pulang.Waktu.Before(dari))
	})
}

// DariKunjungan mencari rawat inap dari kunjungan asal.
func (s *Store) DariKunjungan(vid string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dariKunjungan(vid)
}

func (s *Store) dariKunjungan(vid string) (string, bool) {
	for _, r := range s.rawat {
		if r.AsalVID == vid {
			return r.ID, true
		}
	}
	return "", false
}

// BedTerisi memetakan kode tempat tidur unit ke ID rawat inap aktif.
func (s *Store) BedTerisi(unit string) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bedTerisi(unit)
}

func (s *Store) bedTerisi(unit string) map[string]string {
	out := map[string]string{}
	for _, r := range s.rawat {
		if r.Unit == unit && r.Pulang == nil && r.TitikLayanan == "" {
			out[r.Bed] = r.ID
		}
	}
	return out
}

// Calon mengembalikan kunjungan 3 hari terakhir di unit dengan rencana tindak lanjut rawat inap yang belum diterima.
func (s *Store) Calon(u loket.Unit) []loket.Baris {
	now := s.Lk.Now()
	var out []loket.Baris
	for _, b := range s.Lk.KunjunganPeriode(u, now.AddDate(0, 0, -3), now.Add(time.Hour)) {
		if b.K.Status == "BATAL" || s.Rj.Get(b.K.ID).Fields["rtl"] != RTLRawatInap {
			continue
		}
		if _, ada := s.DariKunjungan(b.K.ID); ada {
			continue
		}
		out = append(out, b)
	}
	return out
}

func potong(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// Masuk menerima pasien ke rawat inap dari kunjungan dengan SPR (rencana tindak lanjut rawat inap).
func (s *Store) Masuk(ctx context.Context, u loket.Unit, vid, bed, dpjp, indikasi string, kebidanan bool, nama string, oleh audit.Pelaku) (Rawat, error) {
	if !u.Ranap() {
		return Rawat{}, ErrBukanRanap
	}
	b, ok := s.Lk.KunjunganByID(vid)
	if !ok || s.Lk.UnitKunjungan(vid) != u.ID {
		return Rawat{}, ErrBukanUnitAsal
	}
	e := s.Rj.Get(vid)
	if e.Fields["rtl"] != RTLRawatInap {
		return Rawat{}, ErrBukanSPR
	}
	dpjp, indikasi = potong(dpjp, maksBaris), potong(indikasi, maksTeks)
	if dpjp == "" || indikasi == "" {
		return Rawat{}, ErrWajib
	}
	if _, ok := s.M.CariTT(u.ID, bed); !ok {
		return Rawat{}, ErrBedTidakAda
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ada := s.dariKunjungan(vid); ada {
		return Rawat{}, ErrSudahMasuk
	}
	if _, terisi := s.bedTerisi(u.ID)[bed]; terisi {
		return Rawat{}, ErrBedTerpakai
	}
	now := s.Lk.Now().Truncate(time.Microsecond)
	n := s.nomor + 1
	r := Rawat{ID: fmt.Sprintf("R-%04d", n), Nomor: n, Unit: u.ID, PasienID: b.P.ID, AsalVID: vid, Masuk: now, Bed: bed,
		DPJP: dpjp, Indikasi: indikasi, DxMasuk: append([]rajal.Dx(nil), e.Dx...), Kebidanan: kebidanan,
		Asesmen: map[string]string{},
		Riwayat: []Peristiwa{{Waktu: now, Jenis: "MASUK", Uraian: "Diterima di tempat tidur " + bed + " dari " + b.Poli.Nama + ", DPJP " + dpjp, Oleh: nama}}}
	if err := s.tulis(ctx, r); err != nil {
		return Rawat{}, err
	}
	s.nomor = n
	s.rawat[r.ID] = &r
	s.Lk.Catat(oleh, "CREATE rawat inap", r.ID+" dari "+vid)
	return r, nil
}

// Galat persalinan di Pustu.
var (
	ErrBukanPustu     = errors.New("persalinan di Pustu hanya dari kunjungan di titik layanan Pustu/UPKDK")
	ErrBukanKIAKB     = errors.New("buka dari kunjungan layanan KIA dan KB")
	ErrKunjunganBatal = errors.New("kunjungan sudah dibatalkan")
)

// MasukPustu mencatat persalinan di titik layanan Pustu/UPKDK dari kunjungan layanan KIA dan KB. Catatan memakai formulir
// PONED yang sama (partograf, catatan persalinan, kala IV, bayi, SHK, Keterangan Lahir, nifas) tanpa tempat tidur, rawat
// inap, dan resume pulang. Persalinan di titik layanan desa dibuka di semua Pustu/UPKDK (keputusan Zali, Desember 2026).
func (s *Store) MasukPustu(ctx context.Context, u loket.Unit, vid, nama string, oleh audit.Pelaku) (Rawat, error) {
	b, ok := s.Lk.KunjunganByID(vid)
	if !ok || s.Lk.UnitKunjungan(vid) != u.ID {
		return Rawat{}, ErrBukanUnitAsal
	}
	switch {
	case b.K.TitikLayanan == "":
		return Rawat{}, ErrBukanPustu
	case b.K.Layanan != loket.LayananKIAKB:
		return Rawat{}, ErrBukanKIAKB
	case b.K.Status == "BATAL":
		return Rawat{}, ErrKunjunganBatal
	}
	nama = potong(nama, maksBaris)
	if nama == "" {
		return Rawat{}, ErrWajib
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ada := s.dariKunjungan(vid); ada {
		return Rawat{}, ErrSudahMasuk
	}
	now := s.Lk.Now().Truncate(time.Microsecond)
	n := s.nomor + 1
	ttk, _ := s.Lk.TitikByID(b.K.TitikLayanan)
	r := Rawat{ID: fmt.Sprintf("R-%04d", n), Nomor: n, Unit: u.ID, PasienID: b.P.ID, AsalVID: vid, Masuk: now,
		DPJP: nama, Indikasi: "Persalinan di " + ttk.Nama, Kebidanan: true, TitikLayanan: b.K.TitikLayanan, Asesmen: map[string]string{},
		Riwayat: []Peristiwa{{Waktu: now, Jenis: "MASUK", Uraian: "Persalinan dicatat di " + ttk.Nama + " oleh " + nama, Oleh: nama}}}
	if err := s.tulis(ctx, r); err != nil {
		return Rawat{}, err
	}
	s.nomor = n
	s.rawat[r.ID] = &r
	s.Lk.Catat(oleh, "CREATE persalinan Pustu", r.ID+" dari "+vid)
	return r, nil
}

// BolehAkses menyatakan sesi boleh membuka catatan ini. Peran rawat inap (izin IGD) boleh membuka semua catatan unitnya;
// nakes Pustu hanya catatan persalinan di titik layanan pada desa penugasannya.
func (s *Store) BolehAkses(sess auth.Session, x Rawat) bool {
	if auth.Boleh(sess.Aktif.Peran, auth.IzinIGD) {
		return true
	}
	if !auth.Boleh(sess.Aktif.Peran, auth.IzinPustu) || x.TitikLayanan == "" || sess.Aktif.Desa == "" {
		return false
	}
	t, ok := s.Lk.TitikByID(x.TitikLayanan)
	return ok && t.KodeDesa == sess.Aktif.Desa
}

// edit menjalankan fn pada salinan catatan yang belum terkunci, menulis ke penyimpan, lalu mengganti memori.
func (s *Store) edit(ctx context.Context, id, unit string, oleh audit.Pelaku, aksi string, fn func(r *Rawat, now time.Time) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	asli, ok := s.rawat[id]
	if !ok || asli.Unit != unit {
		return ErrTidakAda
	}
	if asli.Pulang != nil {
		return ErrTerkunci
	}
	r, err := salin(asli)
	if err != nil {
		return err
	}
	if r.Asesmen == nil {
		r.Asesmen = map[string]string{}
	}
	if err := fn(&r, s.Lk.Now().Truncate(time.Microsecond)); err != nil {
		return err
	}
	if err := s.tulis(ctx, r); err != nil {
		return err
	}
	s.rawat[id] = &r
	s.Lk.Catat(oleh, aksi, id)
	return nil
}

func (s *Store) opsi(kelompok, kode string) error {
	if _, ok := s.M.Opsi(kelompok, kode); !ok {
		return ErrPilihan
	}
	return nil
}

// Setujui mencatat persetujuan dirawat, orientasi 3P, dan persetujuan sentralisasi obat.
func (s *Store) Setujui(ctx context.Context, id, unit, penanggung, hubungan string, orientasi []string, sentralisasi bool, nama string, oleh audit.Pelaku) error {
	penanggung = potong(penanggung, maksBaris)
	if penanggung == "" {
		return ErrWajib
	}
	if err := s.opsi("hubungan", hubungan); err != nil {
		return err
	}
	var or []string
	for _, o := range orientasi {
		if err := s.opsi("orientasi", o); err != nil {
			return err
		}
		or = append(or, o)
	}
	return s.edit(ctx, id, unit, oleh, "UPDATE rawat inap persetujuan", func(r *Rawat, now time.Time) error {
		r.Persetujuan = &Persetujuan{Waktu: now, Penanggung: penanggung, Hubungan: hubungan, Orientasi: or, Sentralisasi: sentralisasi, Oleh: nama}
		return nil
	})
}

// Nyatakan mencatat pernyataan penolakan atau pulang atas permintaan sendiri.
func (s *Store) Nyatakan(ctx context.Context, id, unit, jenis, isi, penanggung, hubungan, nama string, oleh audit.Pelaku) error {
	isi, penanggung = potong(isi, maksTeks), potong(penanggung, maksBaris)
	if isi == "" || penanggung == "" {
		return ErrWajib
	}
	if err := errors.Join(s.opsi("pernyataan", jenis), s.opsi("hubungan", hubungan)); err != nil {
		return ErrPilihan
	}
	return s.edit(ctx, id, unit, oleh, "CREATE rawat inap pernyataan "+jenis, func(r *Rawat, now time.Time) error {
		r.Pernyataan = append(r.Pernyataan, Pernyataan{Waktu: now, Jenis: jenis, Isi: isi, Penanggung: penanggung, Hubungan: hubungan, Oleh: nama})
		return nil
	})
}

// SerahTerimakan mencatat serah terima SBAR.
func (s *Store) SerahTerimakan(ctx context.Context, id, unit string, st SerahTerima, nama string, oleh audit.Pelaku) error {
	st.Dari, st.Ke = nama, potong(st.Ke, maksBaris)
	st.Situasi, st.Latar = potong(st.Situasi, maksTeks), potong(st.Latar, maksTeks)
	st.Asesmen, st.Rekomendasi = potong(st.Asesmen, maksTeks), potong(st.Rekomendasi, maksTeks)
	if st.Ke == "" || st.Situasi == "" || st.Rekomendasi == "" {
		return ErrWajib
	}
	return s.edit(ctx, id, unit, oleh, "CREATE rawat inap serah terima", func(r *Rawat, now time.Time) error {
		st.Waktu = now
		r.SerahTerima = append(r.SerahTerima, st)
		return nil
	})
}

// PindahBed memindahkan pasien ke tempat tidur lain yang kosong.
func (s *Store) PindahBed(ctx context.Context, id, unit, bed, nama string, oleh audit.Pelaku) error {
	if _, ok := s.M.CariTT(unit, bed); !ok {
		return ErrBedTidakAda
	}
	return s.edit(ctx, id, unit, oleh, "UPDATE rawat inap pindah tempat tidur", func(r *Rawat, now time.Time) error {
		if bed == r.Bed {
			return nil
		}
		if _, terisi := s.bedTerisi(unit)[bed]; terisi {
			return ErrBedTerpakai
		}
		lama, _ := s.M.CariTT(unit, r.Bed)
		baru, _ := s.M.CariTT(unit, bed)
		uraian := "Pindah dari " + r.Bed + " ke " + bed
		if lama.Kelas != baru.Kelas {
			uraian += " (kelas " + lama.Kelas + " ke kelas " + baru.Kelas + ")"
		}
		r.Riwayat = append(r.Riwayat, Peristiwa{Waktu: now, Jenis: "PINDAH_BED", Uraian: uraian, Oleh: nama})
		r.Bed = bed
		return nil
	})
}

// GantiDPJP mengganti dokter penanggung jawab pelayanan.
func (s *Store) GantiDPJP(ctx context.Context, id, unit, dpjp, nama string, oleh audit.Pelaku) error {
	dpjp = potong(dpjp, maksBaris)
	if dpjp == "" {
		return ErrWajib
	}
	return s.edit(ctx, id, unit, oleh, "UPDATE rawat inap ganti DPJP", func(r *Rawat, now time.Time) error {
		if dpjp == r.DPJP {
			return nil
		}
		r.Riwayat = append(r.Riwayat, Peristiwa{Waktu: now, Jenis: "GANTI_DPJP", Uraian: "DPJP " + r.DPJP + " diganti " + dpjp, Oleh: nama})
		r.DPJP = dpjp
		return nil
	})
}

// TambahDPJP menambah dokter rawat bersama (Postman Rawat Inap variasi G).
func (s *Store) TambahDPJP(ctx context.Context, id, unit, dpjp, nama string, oleh audit.Pelaku) error {
	dpjp = potong(dpjp, maksBaris)
	if dpjp == "" {
		return ErrWajib
	}
	return s.edit(ctx, id, unit, oleh, "UPDATE rawat inap rawat bersama", func(r *Rawat, now time.Time) error {
		if dpjp == r.DPJP {
			return nil
		}
		for _, x := range r.DPJPBersama {
			if x == dpjp {
				return nil
			}
		}
		r.DPJPBersama = append(r.DPJPBersama, dpjp)
		r.Riwayat = append(r.Riwayat, Peristiwa{Waktu: now, Jenis: "RAWAT_BERSAMA", Uraian: "Rawat bersama dengan " + dpjp, Oleh: nama})
		return nil
	})
}

// SimpanAsesmen menyimpan isian asesmen awal (kode yang dikenal saja).
func (s *Store) SimpanAsesmen(ctx context.Context, id, unit string, isi map[string]string, nama string, oleh audit.Pelaku) error {
	return s.edit(ctx, id, unit, oleh, "UPDATE rawat inap asesmen", func(r *Rawat, now time.Time) error {
		ubah := false
		for k, v := range isi {
			if !s.M.fieldAsesmen(k) {
				continue
			}
			v = potong(v, maksTeks)
			if r.Asesmen[k] != v {
				ubah = true
			}
			if v == "" {
				delete(r.Asesmen, k)
			} else {
				r.Asesmen[k] = v
			}
		}
		if ubah {
			r.Riwayat = append(r.Riwayat, Peristiwa{Waktu: now, Jenis: "ASESMEN", Uraian: "Asesmen awal diperbarui", Oleh: nama})
		}
		return nil
	})
}

// Nilai mencatat satu penilaian risiko.
func (s *Store) Nilai(ctx context.Context, id, unit, instr string, jawaban map[string]int, nama string, oleh audit.Pelaku) (Penilaian, error) {
	p, err := s.M.Skala.Nilai(instr, jawaban)
	if err != nil {
		return Penilaian{}, err
	}
	err = s.edit(ctx, id, unit, oleh, "CREATE rawat inap penilaian "+instr, func(r *Rawat, now time.Time) error {
		r.Penilaian = append(r.Penilaian, CatatPenilaian{Penilaian: p, Waktu: now, Oleh: nama})
		return nil
	})
	return p, err
}

// IsianObservasi adalah nilai observasi dari formulir.
type IsianObservasi struct {
	RR, SpO2, O2, O2Lpm, Sistolik, Diastolik, Nadi, Suhu, Kesadaran, Nyeri, Intake, Output string
}

func bulat(v string, lo, hi int) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	return n, err == nil && n >= lo && n <= hi
}

// Batas kewajaran input (bukan batas klinis): menolak salah ketik, bukan menilai kondisi pasien.
func (in IsianObservasi) urai() (Observasi, int, error) {
	var o Observasi
	var ok [9]bool
	o.RR, ok[0] = bulat(in.RR, 0, 99)
	o.SpO2, ok[1] = bulat(in.SpO2, 0, 100)
	o.Sistolik, ok[2] = bulat(in.Sistolik, 0, 300)
	o.Diastolik, ok[3] = bulat(in.Diastolik, 0, 250)
	o.Nadi, ok[4] = bulat(in.Nadi, 0, 300)
	o.Suhu, ok[5] = rajal.Persepuluhan(in.Suhu)
	ok[5] = ok[5] && o.Suhu >= 250 && o.Suhu <= 450
	var kes int
	kes, ok[6] = bulat(in.Kesadaran, 1, 99)
	o.Nyeri, ok[7] = bulat(in.Nyeri, 0, 10)
	o.O2 = in.O2
	ok[8] = true
	if strings.TrimSpace(in.O2Lpm) != "" {
		o.O2Lpm, ok[8] = bulat(in.O2Lpm, 0, 60)
	}
	for _, x := range ok {
		if !x {
			return Observasi{}, 0, ErrTTV
		}
	}
	for _, p := range []struct {
		s   string
		dst **int
	}{{in.Intake, &o.Intake}, {in.Output, &o.Output}} {
		if strings.TrimSpace(p.s) == "" {
			continue
		}
		n, ok := bulat(p.s, 0, 20000)
		if !ok {
			return Observasi{}, 0, ErrTTV
		}
		*p.dst = &n
	}
	return o, kes, nil
}

// Observasi mencatat TTV dan menghitung EWS.
func (s *Store) Observasi(ctx context.Context, id, unit string, in IsianObservasi, nama string, oleh audit.Pelaku) (Observasi, error) {
	o, kes, err := in.urai()
	if err != nil {
		return Observasi{}, err
	}
	if err := s.opsi("o2", o.O2); err != nil {
		return Observasi{}, err
	}
	if o.EWS, err = s.M.Skala.HitungEWS(o.RR, o.Sistolik, o.Nadi, kes); err != nil {
		return Observasi{}, ErrTTV
	}
	o.Kesadaran, o.Oleh = kes, nama
	err = s.edit(ctx, id, unit, oleh, "CREATE rawat inap observasi", func(r *Rawat, now time.Time) error {
		o.Waktu = now
		r.Observasi = append(r.Observasi, o)
		return nil
	})
	return o, err
}

// TambahCPPT mencatat satu CPPT.
func (s *Store) TambahCPPT(ctx context.Context, id, unit string, c CPPT, oleh audit.Pelaku) error {
	c.S, c.O, c.A, c.P = potong(c.S, maksTeks), potong(c.O, maksTeks), potong(c.A, maksTeks), potong(c.P, maksTeks)
	c.Instruksi, c.Pemberi = potong(c.Instruksi, maksTeks), potong(c.Pemberi, maksBaris)
	if err := errors.Join(s.opsi("profesi", c.Profesi), s.opsi("instruksi", c.Jenis)); err != nil {
		return ErrPilihan
	}
	if c.S == "" && c.O == "" && c.A == "" && c.P == "" {
		return ErrWajib
	}
	if c.Jenis != "" && (c.Instruksi == "" || c.Pemberi == "") {
		return ErrWajib
	}
	c.Verif = nil
	return s.edit(ctx, id, unit, oleh, "CREATE rawat inap CPPT", func(r *Rawat, now time.Time) error {
		c.Waktu = now
		r.CPPT = append(r.CPPT, c)
		return nil
	})
}

// Verifikasi menandatangani instruksi lisan (remote sign-off DPJP).
func (s *Store) Verifikasi(ctx context.Context, id, unit string, idx int, ttd TTD, oleh audit.Pelaku) error {
	return s.edit(ctx, id, unit, oleh, "REMOTE_SIGNOFF rawat inap CPPT "+strconv.Itoa(idx+1), func(r *Rawat, now time.Time) error {
		if idx < 0 || idx >= len(r.CPPT) {
			return ErrIndeks
		}
		c := &r.CPPT[idx]
		if c.Jenis == "" {
			return ErrBukanLisan
		}
		if c.Verif != nil {
			return ErrSudahVerif
		}
		ttd.Waktu = now
		ttd.Sidik = sidik(struct {
			ID  string
			Idx int
			C   CPPT
		}{r.ID, idx, *c})
		c.Verif = &ttd
		return nil
	})
}

// TambahObat menambah baris lembar pemberian obat.
func (s *Store) TambahObat(ctx context.Context, id, unit string, o Obat, oleh audit.Pelaku) error {
	o.Nama, o.Dosis, o.Rute, o.Frekuensi = potong(o.Nama, maksBaris), potong(o.Dosis, maksBaris), potong(o.Rute, maksBaris), potong(o.Frekuensi, maksBaris)
	if o.Nama == "" || o.Dosis == "" || o.Rute == "" || o.Frekuensi == "" {
		return ErrWajib
	}
	o.MAR, o.Henti = nil, false
	return s.edit(ctx, id, unit, oleh, "CREATE rawat inap obat", func(r *Rawat, now time.Time) error {
		o.Mulai = now
		r.Obat = append(r.Obat, o)
		return nil
	})
}

// CatatMAR mencatat pemberian satu obat. Kode REJECT sekaligus mencatat Pernyataan Menolak Minum Obat.
func (s *Store) CatatMAR(ctx context.Context, id, unit string, idx int, kode, catatan, nama string, oleh audit.Pelaku) error {
	if err := s.opsi("mar", kode); err != nil {
		return err
	}
	catatan = potong(catatan, maksBaris)
	return s.edit(ctx, id, unit, oleh, "CREATE rawat inap MAR "+kode, func(r *Rawat, now time.Time) error {
		if idx < 0 || idx >= len(r.Obat) {
			return ErrIndeks
		}
		o := &r.Obat[idx]
		if o.Henti {
			return ErrObatHenti
		}
		o.MAR = append(o.MAR, MAR{Waktu: now, Kode: kode, Catatan: catatan, Oleh: nama})
		if kode == "REJECT" {
			alasan := catatan
			if alasan == "" {
				alasan = "Tanpa alasan tertulis"
			}
			r.Pernyataan = append(r.Pernyataan, Pernyataan{Waktu: now, Jenis: "TOLAK_OBAT", Isi: o.Nama + " " + o.Dosis + ": " + alasan,
				Penanggung: "Pasien", Hubungan: "SENDIRI", Oleh: nama})
		}
		return nil
	})
}

// HentikanObat menghentikan satu obat (baris tetap tersimpan).
func (s *Store) HentikanObat(ctx context.Context, id, unit string, idx int, oleh audit.Pelaku) error {
	return s.edit(ctx, id, unit, oleh, "UPDATE rawat inap obat dihentikan", func(r *Rawat, now time.Time) error {
		if idx < 0 || idx >= len(r.Obat) {
			return ErrIndeks
		}
		if r.Obat[idx].Henti {
			return ErrObatHenti
		}
		r.Obat[idx].Henti, r.Obat[idx].HentiAt = true, now
		return nil
	})
}

func sidik(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// IsianPulang adalah isian resume pulang.
type IsianPulang struct {
	Cara, Kondisi, Resume, Kontrol string
	DxKode                         []string
}

// Pulangkan menyimpan resume pulang dan mengunci catatan. ttd nil bila tanpa tanda tangan (uji unit).
func (s *Store) Pulangkan(ctx context.Context, id, unit string, in IsianPulang, nama string, ttd *TTD, oleh audit.Pelaku) error {
	if err := s.opsi("cara_pulang", in.Cara); err != nil {
		return err
	}
	p := Pulang{Cara: in.Cara, Kondisi: potong(in.Kondisi, maksTeks), Resume: potong(in.Resume, maksTeks), Kontrol: potong(in.Kontrol, maksBaris), Oleh: nama}
	if p.Kondisi == "" || p.Resume == "" {
		return ErrWajib
	}
	for _, k := range in.DxKode {
		k = strings.ToUpper(strings.TrimSpace(k))
		if k == "" {
			continue
		}
		icd, ok := s.Rj.Cat.ICD(k)
		if !ok {
			return ErrDxPulang
		}
		if sudahAdaDx(p.Dx, icd.Kode) {
			continue // kode yang sama ditulis dua kali (mis. huruf kecil dan dibawa otomatis) cukup dicatat sekali
		}
		p.Dx = append(p.Dx, rajal.Dx{Kode: icd.Kode, Display: icd.Display})
	}
	if len(p.Dx) == 0 {
		return ErrDxPulang
	}
	err := s.edit(ctx, id, unit, oleh, "SIGN rawat inap pulang "+in.Cara, func(r *Rawat, now time.Time) error {
		if in.Cara == "APS" && !r.AdaPernyataan("APS") {
			return ErrPerluAPS
		}
		p.Waktu = now
		batalkanSisaPermintaan(r, now, nama)
		r.Riwayat = append(r.Riwayat, Peristiwa{Waktu: now, Jenis: "PULANG", Uraian: s.M.LabelOpsi("cara_pulang", in.Cara), Oleh: nama})
		r.Pulang = &p
		if ttd != nil {
			t := *ttd
			t.Waktu = now
			t.Sidik = sidik(r)
			r.Pulang.TTD = &t
		}
		return nil
	})
	if err != nil {
		return err
	}
	if s.SetelahPulang != nil {
		if x, ok := s.Get(id); ok {
			s.SetelahPulang(x)
		}
	}
	return nil
}

// SidikSah menyatakan sidik tanda tangan pulang masih cocok dengan isi catatan.
func (r Rawat) SidikSah() bool {
	if r.Pulang == nil || r.Pulang.TTD == nil {
		return false
	}
	cp := r
	p := *r.Pulang
	want := p.TTD.Sidik
	p.TTD = nil
	cp.Pulang = &p
	return sidik(&cp) == want
}
