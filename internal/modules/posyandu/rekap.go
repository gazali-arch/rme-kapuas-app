package posyandu

// Rekap mingguan kunjungan rumah dari kader ke Pustu (Pedoman Kerja Pustu 2024 hlm. 378–380): jumlah sasaran yang tidak
// mengakses layanan, tidak patuh pengobatan, memiliki tanda bahaya, dan bergejala TBC atau malaria pada kunjungan rumah
// minggu itu. Hanya angka agregat tanpa identitas. Angka gejala TBC atau malaria tidak ditampilkan per Posyandu, hanya
// sebagai jumlah per desa (AGENTS 11.7). Kiriman ulang untuk minggu yang sama menggantikan angka sebelumnya; semua kiriman
// tersimpan dan tidak dapat diubah.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// MaksRekap adalah batas wajar jumlah per kategori dalam satu minggu satu Posyandu.
const MaksRekap = 999

// JendelaRekap adalah jumlah minggu terakhir (termasuk minggu berjalan) yang dapat diisi atau diperbaiki kader.
const JendelaRekap = 4

// RekapMingguan adalah laporan kader satu Posyandu untuk satu minggu.
type RekapMingguan struct {
	ID       string
	MutasiID string
	Unit     string
	Posyandu string
	Minggu   time.Time // Senin 00.00 WIB
	// Jumlah sasaran pada kunjungan rumah minggu itu.
	TidakAkses, TidakPatuh, TandaBahaya, GejalaTBMalaria int
	Waktu                                                time.Time
	Oleh                                                 string
	OlehID                                               string
}

// Galat rekap mingguan yang aman ditampilkan.
var (
	ErrMingguRekap = errors.New("minggu rekap harus salah satu dari empat minggu terakhir")
	ErrJumlahRekap = errors.New("jumlah harus bilangan bulat 0 sampai 999")
)

// PenyimpanRekap menyimpan rekap mingguan secara permanen.
type PenyimpanRekap interface {
	SimpanRekap(ctx context.Context, r RekapMingguan) (bool, error)
	MuatRekapSejak(ctx context.Context, sejak time.Time) ([]RekapMingguan, error)
}

// AwalMingguRekap mengembalikan Senin 00.00 WIB dari minggu yang memuat t.
func AwalMingguRekap(t time.Time) time.Time {
	t = t.In(loket.WIB)
	return time.Date(t.Year(), t.Month(), t.Day()-(int(t.Weekday())+6)%7, 0, 0, 0, 0, loket.WIB)
}

// MingguRekapSah menyatakan minggu adalah Senin salah satu dari JendelaRekap minggu terakhir.
func MingguRekapSah(minggu, now time.Time) bool {
	ini := AwalMingguRekap(now)
	m := minggu.In(loket.WIB)
	for i := 0; i < JendelaRekap; i++ {
		if m.Equal(ini.AddDate(0, 0, -7*i)) {
			return true
		}
	}
	return false
}

// SimpanRekapMingguan mencatat rekap mingguan. Kiriman ulang dengan client_mutation_id yang sama tidak menggandakan
// catatan (baru=false).
func (s *Store) SimpanRekapMingguan(ctx context.Context, r RekapMingguan, oleh audit.Pelaku) (bool, error) {
	if !MutasiSah(r.MutasiID) {
		return false, ErrMutasi
	}
	for _, n := range []int{r.TidakAkses, r.TidakPatuh, r.TandaBahaya, r.GejalaTBMalaria} {
		if n < 0 || n > MaksRekap {
			return false, ErrJumlahRekap
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.Now()
	if !MingguRekapSah(r.Minggu, now) {
		return false, ErrMingguRekap
	}
	if lama, ada := s.rmMutasi[r.MutasiID]; ada {
		if lama.Unit != r.Unit || lama.Posyandu != r.Posyandu {
			return false, ErrMutasi
		}
		return false, nil
	}
	r.ID, r.Waktu, r.Minggu = "PRM-"+r.MutasiID, now.Truncate(time.Microsecond), r.Minggu.In(loket.WIB)
	if pr, ok := s.simpan.(PenyimpanRekap); ok {
		baru, err := pr.SimpanRekap(ctx, r)
		if err != nil {
			return false, fmt.Errorf("simpan rekap mingguan: %w", err)
		}
		if !baru {
			return false, nil
		}
	}
	x := &r
	s.rm = append(s.rm, x)
	s.rmMutasi[r.MutasiID] = x
	if s.Audit != nil {
		s.Audit(oleh, "CREATE rekap mingguan kunjungan rumah posyandu", r.ID)
	}
	return true, nil
}

// RekapTerakhir mengembalikan kiriman terbaru satu Posyandu untuk satu minggu.
func (s *Store) RekapTerakhir(unit, posyandu string, minggu time.Time) (RekapMingguan, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rekapTerakhir(unit, posyandu, minggu)
}

func (s *Store) rekapTerakhir(unit, posyandu string, minggu time.Time) (RekapMingguan, bool) {
	var out RekapMingguan
	ada := false
	for _, x := range s.rm {
		if x.Unit == unit && x.Posyandu == posyandu && x.Minggu.Equal(minggu) && (!ada || !x.Waktu.Before(out.Waktu)) {
			out, ada = *x, true
		}
	}
	return out, ada
}

// RekapPerPosyandu mengembalikan kiriman terbaru tiap Posyandu (berurut menurut ID) untuk satu minggu.
func (s *Store) RekapPerPosyandu(unit string, posyandu []string, minggu time.Time) map[string]RekapMingguan {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]RekapMingguan{}
	for _, id := range posyandu {
		if r, ok := s.rekapTerakhir(unit, id, minggu); ok {
			out[id] = r
		}
	}
	return out
}

func (s *Store) muatRekap(ctx context.Context, p Penyimpan) error {
	pr, ok := p.(PenyimpanRekap)
	if !ok {
		return nil
	}
	rs, err := pr.MuatRekapSejak(ctx, s.Now().Add(-JangkaMuat))
	if err != nil {
		return fmt.Errorf("muat rekap mingguan Posyandu: %w", err)
	}
	sort.SliceStable(rs, func(i, j int) bool { return rs[i].Waktu.Before(rs[j].Waktu) })
	for i := range rs {
		x := rs[i]
		s.rm = append(s.rm, &x)
		s.rmMutasi[x.MutasiID] = &x
	}
	return nil
}

// SimpanRekap menyisipkan rekap mingguan; false bila client_mutation_id sudah ada.
func (pg *Postgres) SimpanRekap(ctx context.Context, r RekapMingguan) (bool, error) {
	isi, err := json.Marshal(r)
	if err != nil {
		return false, fmt.Errorf("kodekan rekap mingguan: %w", err)
	}
	n, err := kueri.New(pg.Pool).SimpanRekapMingguan(ctx, kueri.SimpanRekapMingguanParams{ID: r.ID, ClientMutationID: r.MutasiID,
		FacilityID: r.Unit, PosyanduID: r.Posyandu, Minggu: r.Minggu, SubmittedAt: r.Waktu, Isi: isi, Oleh: r.Oleh})
	if err != nil {
		return false, fmt.Errorf("simpan rekap mingguan: %w", err)
	}
	return n == 1, nil
}

// MuatRekapSejak membaca rekap mingguan sejak waktu tertentu (filter tanggal wajib).
func (pg *Postgres) MuatRekapSejak(ctx context.Context, sejak time.Time) ([]RekapMingguan, error) {
	rows, err := kueri.New(pg.Pool).RekapMingguanSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("baca rekap mingguan: %w", err)
	}
	out := make([]RekapMingguan, 0, len(rows))
	for _, isi := range rows {
		var r RekapMingguan
		if err := json.Unmarshal(isi, &r); err != nil {
			return nil, fmt.Errorf("baca rekap mingguan: %w", err)
		}
		out = append(out, r)
	}
	return out, nil
}
