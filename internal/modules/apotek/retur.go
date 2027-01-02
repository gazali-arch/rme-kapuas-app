package apotek

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Retur obat rawat inap ke Apotek (Gelombang 2b-1). Dua langkah dengan jejak audit penuh:
//
//  1. Perawat atau bidan mengajukan retur atas permintaan obat yang sudah DISERAHKAN (AjukanRetur). Belum ada perubahan stok.
//  2. Apoteker memeriksa fisik obat lalu menerima per batch asal dan kondisi (TerimaRetur) atau menolak (TolakRetur). Hanya yang
//     LAYAK menambah stok tersedia batch asal (mutasi MASUK_RETUR); RUSAK, TERBUKA, dan KEDALUWARSA hanya tercatat (daftar
//     pemusnahan). Pengaju dapat membatalkan selama belum diputuskan (BatalkanRetur).
//
// Penyimpanan selalu PostgreSQL (migrasi 00071). Tanpa database (mode lokal, pool == nil) seluruh fitur nonaktif dan menjawab
// ErrReturNonaktif; tidak ada penyimpan memori untuk retur. Batas jumlah dihitung database dari catatan penyerahan, di bawah
// kunci per penyerahan; pemeriksaan di Go di sini hanya memberi pesan yang ramah dan tidak mengikat.

// Status retur.
const (
	ReturDiajukan = "DIAJUKAN"
	ReturDiterima = "DITERIMA"
	ReturDitolak  = "DITOLAK"
	ReturBatal    = "BATAL"
)

// Kondisi obat retur yang diterima. LAYAK menambah stok; yang lain tidak. KEDALUWARSA hanya dihasilkan database: penilaian
// LAYAK pada batch yang sudah lewat ED (tanggal WIB database) menjadi KEDALUWARSA.
const (
	KondisiLayak       = "LAYAK"
	KondisiRusak       = "RUSAK"
	KondisiTerbuka     = "TERBUKA"
	KondisiKedaluwarsa = "KEDALUWARSA"
)

// JenisMasukRetur adalah mutasi stok untuk obat layak yang kembali ke batch asalnya.
const JenisMasukRetur = "MASUK_RETUR"

// PeranBidan adalah peran pengaju retur selain perawat (ruang bersalin dan PONED).
const PeranBidan = "bidan"

// JendelaReturHari adalah lama pengajuan retur masih dibuka setelah pasien pulang, dihitung dalam hari kalender WIB:
// pulang tanggal D berarti pengajuan terakhir pada tanggal D+7 pukul 23.59 WIB.
const JendelaReturHari = 7

const (
	maksBarisRetur  = ranap.MaksItemPermintaan
	maksTerimaRetur = 40
	maksJumlahRetur = 999
)

// AlasanRetur adalah alasan baku pengajuan (kode disimpan, teks bebas melengkapi).
var AlasanRetur = []struct{ Kode, Nama string }{
	{"DOSIS_BERUBAH", "Dosis atau terapi diubah"},
	{"PASIEN_PULANG", "Pasien pulang, obat tersisa"},
	{"PASIEN_MENINGGAL", "Pasien meninggal"},
	{"SALAH_OBAT", "Salah obat atau salah jumlah"},
	{"ALERGI_EFEK_SAMPING", "Alergi atau efek samping"},
	{"PINDAH_RAWAT", "Pasien pindah rawat atau dirujuk"},
	{"LAINNYA", "Lainnya"},
}

// Galat retur yang aman ditampilkan.
var (
	ErrReturNonaktif        = errors.New("retur obat rawat inap memerlukan database; tidak tersedia pada mode lokal tanpa database")
	ErrReturPeran           = errors.New("peran ini tidak berwenang untuk langkah retur tersebut")
	ErrReturPelaku          = errors.New("identitas akun dan Puskesmas wajib ada untuk retur obat")
	ErrReturRawatTidak      = errors.New("rawat inap tidak ditemukan pada Puskesmas ini")
	ErrReturBelumDiserahkan = errors.New("permintaan obat belum diserahkan Apotek, jadi belum dapat diretur")
	ErrReturJendela         = errors.New("batas pengajuan retur (7 hari setelah pasien pulang) sudah lewat")
	ErrReturAlasan          = errors.New("pilih alasan retur dan tulis keterangan 5 sampai 200 karakter")
	ErrReturIsian           = errors.New("isian retur tidak lengkap atau tidak sah")
	ErrReturObatTidakAda    = errors.New("obat tidak dapat diretur: tidak diserahkan pada permintaan ini, racikan, atau ditebus di luar")
	ErrReturMelebihi        = errors.New("jumlah retur melebihi jumlah obat yang diserahkan")
	ErrReturBatchMelebihi   = errors.New("jumlah diterima melebihi jumlah yang diserahkan dari batch itu")
	ErrReturTidakAda        = errors.New("retur obat tidak ditemukan pada Puskesmas ini")
	ErrReturSelesai         = errors.New("retur obat ini sudah diputuskan (diterima, ditolak, atau dibatalkan)")
	ErrReturSendiri         = errors.New("retur tidak boleh diputuskan oleh akun yang sama dengan pengaju")
	ErrReturBatalPengaju    = errors.New("retur hanya dapat dibatalkan oleh pengajunya sendiri")
	ErrReturBatchTidak      = errors.New("batch tidak termasuk penyerahan atau bukan stok Apotek Puskesmas ini")
	ErrReturKondisi         = errors.New("kondisi obat harus LAYAK, RUSAK, atau TERBUKA")
	ErrReturCatatan         = errors.New("catatan penolakan wajib diisi 5 sampai 200 karakter")
	ErrReturLebihAjuan      = errors.New("jumlah diterima melebihi jumlah yang diajukan")
	ErrReturKosong          = errors.New("isi paling sedikit satu obat dengan jumlah lebih dari nol")
)

// BarisRetur adalah obat yang diajukan.
type BarisRetur struct {
	KFA, Nama string
	Jumlah    int
}

// TerimaRetur adalah hasil pemeriksaan fisik satu batch asal pada satu kondisi. KondisiInput adalah penilaian apoteker;
// Kondisi adalah hasil akhir (LAYAK menjadi KEDALUWARSA bila batch sudah lewat ED).
type TerimaRetur struct {
	ID                    int64
	StokID                int64
	KFA, Batch            string
	ED                    time.Time
	Jumlah                int
	KondisiInput, Kondisi string
}

// ReturObat adalah satu retur obat rawat inap beserta jejak pengaju dan pemutusnya.
type ReturObat struct {
	ID                           int64
	Unit, RawatID, PermintaanID  string
	KunciSerah, Status           string
	AlasanKode, Alasan           string
	DiajukanOlehID, DiajukanOleh string
	DiajukanPeran                string
	DiajukanAt                   time.Time
	DiputusOlehID, DiputusOleh   string
	DiputusPeran, CatatanPutus   string
	DiputusAt                    time.Time // nol selama DIAJUKAN
	Baris                        []BarisRetur
	Terima                       []TerimaRetur
}

// IsianBarisRetur adalah satu obat pada isian pengajuan.
type IsianBarisRetur struct {
	KFA    string
	Jumlah int
}

// IsianRetur adalah isian pengajuan retur.
type IsianRetur struct {
	RawatID, PermintaanID string
	AlasanKode, Alasan    string
	Baris                 []IsianBarisRetur
}

// IsianTerima adalah satu baris hasil pemeriksaan fisik: batch asal, jumlah, dan kondisi (LAYAK, RUSAK, TERBUKA).
type IsianTerima struct {
	StokID  int64
	Jumlah  int
	Kondisi string
}

// PutusanRetur adalah identitas pemutus dan catatannya (diisi Store dari sesi, bukan dari formulir).
type PutusanRetur struct {
	OlehID, Nama, Peran, Catatan string
}

// JatahBatch adalah alokasi satu batch pada penyerahan beserta jumlah yang sudah diterima kembali dari batch itu.
type JatahBatch struct {
	StokID     int64
	Batch      string
	ED         time.Time
	Diserahkan int
	Diterima   int
}

// JatahObat adalah sisa yang dapat diretur untuk satu obat pada satu penyerahan.
type JatahObat struct {
	KFA, Nama  string
	Diserahkan int
	Diajukan   int // sedang menunggu Apotek
	Diterima   int // sudah diterima fisik
	Batch      []JatahBatch
}

// Sisa adalah jumlah yang masih dapat diajukan.
func (j JatahObat) Sisa() int { return max(j.Diserahkan-j.Diajukan-j.Diterima, 0) }

// ReturLayak adalah jumlah obat layak yang sudah diterima kembali per permintaan (masukan tagihan, tahap 2b-2).
type ReturLayak struct {
	PermintaanID, KFA string
	Jumlah            int
}

// ReturTidakLayak adalah satu baris obat retur yang diterima tetapi tidak layak pakai (bahan daftar pemusnahan).
type ReturTidakLayak struct {
	ReturID               int64
	RawatID, PermintaanID string
	Waktu                 time.Time
	KFA, Batch, Kondisi   string
	ED                    time.Time
	Jumlah                int
}

// HasilTerima adalah hasil penerimaan: retur yang sudah diputuskan dan tambahan stok per batch (hanya yang LAYAK).
type HasilTerima struct {
	Retur  ReturObat
	Tambah map[int64]int
}

// PenyimpanRetur menulis retur ke database. Setiap metode tulis atomik di bawah kunci penyerahan.
type PenyimpanRetur interface {
	AjukanRetur(ctx context.Context, r ReturObat) (ReturObat, error)
	TerimaRetur(ctx context.Context, unit string, id int64, p PutusanRetur, terima []IsianTerima) (HasilTerima, error)
	TolakRetur(ctx context.Context, unit string, id int64, p PutusanRetur) (ReturObat, error)
	BatalkanRetur(ctx context.Context, unit string, id int64, p PutusanRetur) (ReturObat, error)
	BacaRetur(ctx context.Context, unit string, id int64) (ReturObat, error)
	ReturMenunggu(ctx context.Context, unit string) ([]ReturObat, error)
	ReturRawat(ctx context.Context, unit, rawatID string) ([]ReturObat, error)
	JatahRetur(ctx context.Context, unit, kunciSerah string) ([]JatahObat, error)
	ReturLayakRawat(ctx context.Context, unit, rawatID string) ([]ReturLayak, error)
	ReturTidakLayak(ctx context.Context, unit string, sebelumID int64, batas int) ([]ReturTidakLayak, error)
}

// SumberRawat memberi catatan rawat inap untuk memeriksa pengajuan (dipenuhi *ranap.Store).
type SumberRawat interface {
	Get(id string) (ranap.Rawat, bool)
}

// SetRawat memasang sumber rawat inap untuk retur. nil: pengajuan retur ditolak (ErrReturRawatTidak).
func (s *Store) SetRawat(r SumberRawat) {
	s.mu.Lock()
	s.rawat = r
	s.mu.Unlock()
}

// ReturAktif menyatakan apakah retur tersedia (database tersambung).
func (s *Store) ReturAktif() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.retur != nil
}

// BatasRetur mengembalikan akhir jendela pengajuan (eksklusif) bagi pasien yang pulang pada waktu tertentu: awal hari WIB
// ke-8 sejak tanggal pulang, jadi pulang tanggal D masih dapat mengajukan sampai D+7 pukul 23.59.59 WIB.
func BatasRetur(pulang time.Time) time.Time {
	w := pulang.In(loket.WIB)
	awal := time.Date(w.Year(), w.Month(), w.Day(), 0, 0, 0, 0, loket.WIB)
	return awal.AddDate(0, 0, JendelaReturHari+1)
}

// JendelaReturTerbuka menyatakan apakah retur masih dapat diajukan pada waktu now: selama pasien dirawat atau belum lewat BatasRetur.
func JendelaReturTerbuka(r ranap.Rawat, now time.Time) bool {
	if r.Pulang == nil {
		return true
	}
	return now.Before(BatasRetur(r.Pulang.Waktu))
}

func (s *Store) returPenyimpan() (PenyimpanRetur, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.retur == nil {
		return nil, ErrReturNonaktif
	}
	return s.retur, nil
}

func peranPengaju(peran string) bool { return peran == ranap.PeranRanap || peran == PeranBidan }

func bersihkan(teks string) string { return strings.Join(strings.Fields(teks), " ") }

func cekPelaku(oleh audit.Pelaku, nama string) error {
	if strings.TrimSpace(oleh.UserID) == "" || strings.TrimSpace(oleh.FacilityID) == "" || bersihkan(nama) == "" {
		return ErrReturPelaku
	}
	return nil
}

// JatahRetur mengembalikan sisa yang dapat diretur per obat pada satu permintaan obat rawat inap (kosong bila tidak ada
// penyerahan atau semuanya racikan/tebus luar).
func (s *Store) JatahRetur(ctx context.Context, unit, rawatID, permintaanID string) ([]JatahObat, error) {
	p, err := s.returPenyimpan()
	if err != nil {
		return nil, err
	}
	j, err := p.JatahRetur(ctx, unit, ranap.KunciSerah(rawatID, permintaanID))
	if err != nil {
		return nil, fmt.Errorf("jatah retur: %w", err)
	}
	return j, nil
}

// AjukanRetur mencatat pengajuan retur oleh perawat atau bidan. Rawat inap harus milik Puskesmas pelaku, permintaan harus
// sudah DISERAHKAN, dan pasien masih dirawat atau belum lewat BatasRetur. Mengembalikan retur yang tersimpan.
func (s *Store) AjukanRetur(ctx context.Context, in IsianRetur, nama string, oleh audit.Pelaku) (ReturObat, error) {
	pg, err := s.returPenyimpan()
	if err != nil {
		return ReturObat{}, err
	}
	if err := cekPelaku(oleh, nama); err != nil {
		return ReturObat{}, err
	}
	if !peranPengaju(oleh.Peran) {
		return ReturObat{}, ErrReturPeran
	}
	unit := oleh.FacilityID
	s.mu.Lock()
	sumber := s.rawat
	s.mu.Unlock()
	if sumber == nil {
		return ReturObat{}, ErrReturRawatTidak
	}
	r, ok := sumber.Get(in.RawatID)
	if !ok || r.Unit != unit {
		return ReturObat{}, ErrReturRawatTidak
	}
	var permintaan *ranap.PermintaanObat
	for i := range r.PermintaanObat {
		if r.PermintaanObat[i].ID == in.PermintaanID {
			permintaan = &r.PermintaanObat[i]
		}
	}
	if permintaan == nil || permintaan.Status != ranap.ObatDiserahkan {
		return ReturObat{}, ErrReturBelumDiserahkan
	}
	if !JendelaReturTerbuka(r, s.Now()) {
		return ReturObat{}, ErrReturJendela
	}
	alasan := bersihkan(in.Alasan)
	sahKode := false
	for _, a := range AlasanRetur {
		sahKode = sahKode || a.Kode == in.AlasanKode
	}
	if !sahKode || utf8.RuneCountInString(alasan) < 5 || utf8.RuneCountInString(alasan) > 200 {
		return ReturObat{}, ErrReturAlasan
	}
	if len(in.Baris) == 0 || len(in.Baris) > maksBarisRetur {
		return ReturObat{}, ErrReturKosong
	}
	kunci := ranap.KunciSerah(in.RawatID, in.PermintaanID)
	jatah, err := pg.JatahRetur(ctx, unit, kunci)
	if err != nil {
		return ReturObat{}, fmt.Errorf("jatah retur: %w", err)
	}
	peta := map[string]JatahObat{}
	for _, j := range jatah {
		peta[j.KFA] = j
	}
	baris := make([]BarisRetur, 0, len(in.Baris))
	dipakai := map[string]bool{}
	for _, b := range in.Baris {
		kfa := strings.TrimSpace(b.KFA)
		if kfa == "" || b.Jumlah < 1 || b.Jumlah > maksJumlahRetur || dipakai[kfa] {
			return ReturObat{}, ErrReturIsian
		}
		dipakai[kfa] = true
		j, ada := peta[kfa]
		if !ada {
			return ReturObat{}, ErrReturObatTidakAda
		}
		if b.Jumlah > j.Sisa() {
			return ReturObat{}, ErrReturMelebihi
		}
		baris = append(baris, BarisRetur{KFA: kfa, Nama: j.Nama, Jumlah: b.Jumlah})
	}
	sort.Slice(baris, func(i, j int) bool { return baris[i].KFA < baris[j].KFA })
	hasil, err := pg.AjukanRetur(ctx, ReturObat{Unit: unit, RawatID: in.RawatID, PermintaanID: in.PermintaanID, KunciSerah: kunci,
		AlasanKode: in.AlasanKode, Alasan: alasan, DiajukanOlehID: oleh.UserID, DiajukanOleh: bersihkan(nama), DiajukanPeran: oleh.Peran, Baris: baris})
	if err != nil {
		return ReturObat{}, fmt.Errorf("simpan pengajuan retur: %w", err)
	}
	s.rj.Lk.Catat(oleh, "CREATE retur obat rawat inap", fmt.Sprintf("RT-%d %s", hasil.ID, kunci))
	return hasil, nil
}

func validasiTerima(terima []IsianTerima) error {
	if len(terima) == 0 || len(terima) > maksTerimaRetur {
		return ErrReturKosong
	}
	dipakai := map[string]bool{}
	for _, t := range terima {
		if t.StokID <= 0 || t.Jumlah < 1 || t.Jumlah > maksJumlahRetur {
			return ErrReturIsian
		}
		if t.Kondisi != KondisiLayak && t.Kondisi != KondisiRusak && t.Kondisi != KondisiTerbuka {
			return ErrReturKondisi
		}
		k := fmt.Sprintf("%d/%s", t.StokID, t.Kondisi)
		if dipakai[k] {
			return ErrReturIsian
		}
		dipakai[k] = true
	}
	return nil
}

func (s *Store) putusan(oleh audit.Pelaku, nama, catatan string) PutusanRetur {
	return PutusanRetur{OlehID: oleh.UserID, Nama: bersihkan(nama), Peran: oleh.Peran, Catatan: bersihkan(catatan)}
}

// TerimaRetur mencatat hasil pemeriksaan fisik oleh apoteker. Baris LAYAK menambah stok batch asal (mutasi MASUK_RETUR);
// baris lain hanya tercatat. Akun penerima harus berbeda dari pengaju. Jumlah diterima per obat tidak boleh melebihi yang
// diajukan, dan per batch tidak boleh melebihi alokasi batch itu pada penyerahan.
func (s *Store) TerimaRetur(ctx context.Context, id int64, terima []IsianTerima, catatan, nama string, oleh audit.Pelaku) (ReturObat, error) {
	pg, err := s.returPenyimpan()
	if err != nil {
		return ReturObat{}, err
	}
	if err := cekPelaku(oleh, nama); err != nil {
		return ReturObat{}, err
	}
	if oleh.Peran != PeranApotek {
		return ReturObat{}, ErrReturPeran
	}
	if err := validasiTerima(terima); err != nil {
		return ReturObat{}, err
	}
	if utf8.RuneCountInString(bersihkan(catatan)) > 200 {
		return ReturObat{}, ErrReturIsian
	}
	unit := oleh.FacilityID
	hasil, err := pg.TerimaRetur(ctx, unit, id, s.putusan(oleh, nama, catatan), terima)
	if err != nil {
		return ReturObat{}, fmt.Errorf("terima retur: %w", err)
	}
	// Stok di memori mengikuti database: batch yang jumlahnya 0 (habis) otomatis kembali ke urutan FEFO karena FEFO hanya
	// melewati batch berjumlah 0 atau kedaluwarsa.
	s.mu.Lock()
	for stokID, n := range hasil.Tambah {
		if b := s.batch(unit, stokID); b != nil {
			b.Jumlah += n
		}
	}
	s.mu.Unlock()
	s.rj.Lk.Catat(oleh, "UPDATE retur obat rawat inap diterima", fmt.Sprintf("RT-%d %s", hasil.Retur.ID, hasil.Retur.KunciSerah))
	return hasil.Retur, nil
}

// TolakRetur menolak pengajuan (mis. obat tidak dibawa kembali). Catatan wajib 5 sampai 200 karakter. Akun penolak harus
// berbeda dari pengaju.
func (s *Store) TolakRetur(ctx context.Context, id int64, catatan, nama string, oleh audit.Pelaku) (ReturObat, error) {
	pg, err := s.returPenyimpan()
	if err != nil {
		return ReturObat{}, err
	}
	if err := cekPelaku(oleh, nama); err != nil {
		return ReturObat{}, err
	}
	if oleh.Peran != PeranApotek {
		return ReturObat{}, ErrReturPeran
	}
	if n := utf8.RuneCountInString(bersihkan(catatan)); n < 5 || n > 200 {
		return ReturObat{}, ErrReturCatatan
	}
	r, err := pg.TolakRetur(ctx, oleh.FacilityID, id, s.putusan(oleh, nama, catatan))
	if err != nil {
		return ReturObat{}, fmt.Errorf("tolak retur: %w", err)
	}
	s.rj.Lk.Catat(oleh, "UPDATE retur obat rawat inap ditolak", fmt.Sprintf("RT-%d %s", r.ID, r.KunciSerah))
	return r, nil
}

// BatalkanRetur membatalkan pengajuan yang belum diputuskan. Hanya akun pengaju (pada Puskesmas yang sama) yang boleh.
func (s *Store) BatalkanRetur(ctx context.Context, id int64, nama string, oleh audit.Pelaku) (ReturObat, error) {
	pg, err := s.returPenyimpan()
	if err != nil {
		return ReturObat{}, err
	}
	if err := cekPelaku(oleh, nama); err != nil {
		return ReturObat{}, err
	}
	if !peranPengaju(oleh.Peran) {
		return ReturObat{}, ErrReturPeran
	}
	r, err := pg.BatalkanRetur(ctx, oleh.FacilityID, id, s.putusan(oleh, nama, ""))
	if err != nil {
		return ReturObat{}, fmt.Errorf("batalkan retur: %w", err)
	}
	s.rj.Lk.Catat(oleh, "CANCEL retur obat rawat inap", fmt.Sprintf("RT-%d %s", r.ID, r.KunciSerah))
	return r, nil
}

// BacaRetur membaca satu retur milik Puskesmas ini.
func (s *Store) BacaRetur(ctx context.Context, unit string, id int64) (ReturObat, error) {
	pg, err := s.returPenyimpan()
	if err != nil {
		return ReturObat{}, err
	}
	r, err := pg.BacaRetur(ctx, unit, id)
	if err != nil {
		return ReturObat{}, fmt.Errorf("baca retur: %w", err)
	}
	return r, nil
}

// ReturMenunggu mengembalikan pengajuan yang belum diputuskan, yang paling lama lebih dulu.
func (s *Store) ReturMenunggu(ctx context.Context, unit string) ([]ReturObat, error) {
	pg, err := s.returPenyimpan()
	if err != nil {
		return nil, err
	}
	r, err := pg.ReturMenunggu(ctx, unit)
	if err != nil {
		return nil, fmt.Errorf("baca retur menunggu: %w", err)
	}
	return r, nil
}

// ReturRawat mengembalikan seluruh retur satu rawat inap.
func (s *Store) ReturRawat(ctx context.Context, unit, rawatID string) ([]ReturObat, error) {
	pg, err := s.returPenyimpan()
	if err != nil {
		return nil, err
	}
	r, err := pg.ReturRawat(ctx, unit, rawatID)
	if err != nil {
		return nil, fmt.Errorf("baca retur rawat inap: %w", err)
	}
	return r, nil
}

// ReturLayakRawat mengembalikan jumlah obat layak yang sudah diterima kembali per permintaan dan obat. Tanpa database
// tidak ada retur, jadi hasilnya kosong tanpa galat (masukan tagihan tetap dapat dihitung di mode lokal).
func (s *Store) ReturLayakRawat(ctx context.Context, unit, rawatID string) ([]ReturLayak, error) {
	pg, err := s.returPenyimpan()
	if errors.Is(err, ErrReturNonaktif) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r, err := pg.ReturLayakRawat(ctx, unit, rawatID)
	if err != nil {
		return nil, fmt.Errorf("baca retur layak: %w", err)
	}
	return r, nil
}

// MaksHalamanTidakLayak adalah jumlah retur terbanyak dalam satu halaman daftar tidak layak.
const MaksHalamanTidakLayak = 200

// ReturTidakLayak mengembalikan satu halaman obat retur yang diterima tetapi tidak layak (bahan daftar pemusnahan), per retur
// dengan yang terbaru lebih dulu. Halaman pertama: sebelumID 0. Halaman berikutnya: ID retur terkecil pada halaman sebelumnya
// (ReturTidakLayak.ReturID). Satu retur tidak pernah terpotong di tengah halaman; batas dijepit ke 1 sampai MaksHalamanTidakLayak.
func (s *Store) ReturTidakLayak(ctx context.Context, unit string, sebelumID int64, batas int) ([]ReturTidakLayak, error) {
	pg, err := s.returPenyimpan()
	if err != nil {
		return nil, err
	}
	r, err := pg.ReturTidakLayak(ctx, unit, sebelumID, batas)
	if err != nil {
		return nil, fmt.Errorf("baca retur tidak layak: %w", err)
	}
	return r, nil
}
