package posyandu

// Daftar kunjungan rumah (tahap 3, PRD 12.6, AGENTS 11.7). Daftar disusun dari catatan Posyandu sendiri, bukan dari
// rekam medis: sasaran yang perlu dirujuk tetapi belum tercatat datang ke Puskesmas/Pustu, dan sasaran yang datang
// bulan lalu tetapi belum datang bulan ini. Kader hanya menerima nama, alamat, dan kode tindakan generik.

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

// Kode tindakan generik yang dihitung aplikasi (teksnya di data/posyandu/kunjungan.csv).
const (
	TindakRujukKR = "KR-RUJUK"
	TindakAjakKR  = "KR-AJAK"
)

// Jangka daftar tindak lanjut. Perlu konfirmasi Dinkes (docs/catatan-posyandu.md).
const (
	JangkaRujuk = 60 * 24 * time.Hour // hasil "perlu dirujuk" dipantau 60 hari
	jangkaCari  = 92 * 24 * time.Hour // catatan yang ditelusuri untuk menyusun daftar
)

// KunjunganRumah adalah hasil satu kunjungan rumah kader. Tidak dapat diubah atau dihapus.
type KunjunganRumah struct {
	ID       string
	MutasiID string
	Unit     string
	Posyandu string
	PasienID string
	Kode     string // kode tindakan
	Hasil    string // kode hasil
	Waktu    time.Time
	Oleh     string
	OlehID   string
}

// TindakLanjut adalah satu baris daftar kunjungan rumah.
type TindakLanjut struct {
	PasienID string
	Kode     string
	Sejak    time.Time       // tindak lanjut berlaku sejak (waktu catatan, atau awal bulan untuk ajakan datang)
	Terakhir *KunjunganRumah // kunjungan terakhir yang belum menutup tindak lanjut (mis. tidak ditemui)
}

// Galat kunjungan rumah yang aman ditampilkan.
var (
	ErrBukanDaftar = errors.New("sasaran ini tidak ada di daftar kunjungan rumah untuk tindakan tersebut")
	ErrHasilKR     = errors.New("pilih hasil kunjungan dari daftar")
)

// PenyimpanKunjungan menyimpan hasil kunjungan rumah secara permanen. Penyimpan yang juga memenuhi antarmuka ini
// dipakai untuk kunjungan rumah.
type PenyimpanKunjungan interface {
	SimpanKunjungan(ctx context.Context, k KunjunganRumah) (bool, error)
	MuatKunjunganSejak(ctx context.Context, sejak time.Time) ([]KunjunganRumah, error)
}

// Terlayani memeriksa apakah sasaran tercatat berkunjung ke Puskesmas atau jejaringnya setelah waktu tertentu.
type Terlayani func(pasienID string, sejak time.Time) bool

func awalBulan(t time.Time) time.Time {
	t = t.In(loket.WIB)
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loket.WIB)
}

// DaftarTindakLanjut menyusun daftar kunjungan rumah satu Posyandu pada waktu now. terlayani boleh nil.
func (s *Store) DaftarTindakLanjut(unit, posyandu string, now time.Time, terlayani Terlayani) []TindakLanjut {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.daftar(unit, posyandu, now, terlayani)
}

func (s *Store) daftar(unit, posyandu string, now time.Time, terlayani Terlayani) []TindakLanjut {
	akhir := map[string]*Catatan{} // catatan terakhir tiap sasaran di Posyandu ini
	batas := now.Add(-jangkaCari)
	for _, x := range s.urut {
		if x.Unit == unit && x.Posyandu == posyandu && !x.Waktu.Before(batas) && !x.Waktu.After(now) {
			akhir[x.PasienID] = x
		}
	}
	ini := awalBulan(now)
	lalu := ini.AddDate(0, -1, 0)
	var out []TindakLanjut
	for pid, c := range akhir {
		var t TindakLanjut
		switch {
		case AdaRujuk(c.Temuan) && !c.Waktu.Before(now.Add(-JangkaRujuk)) && (terlayani == nil || !terlayani(pid, c.Waktu)):
			t = TindakLanjut{PasienID: pid, Kode: TindakRujukKR, Sejak: c.Waktu}
		case !c.Waktu.Before(lalu) && c.Waktu.Before(ini):
			t = TindakLanjut{PasienID: pid, Kode: TindakAjakKR, Sejak: ini}
		default:
			continue
		}
		tutup := false
		for _, k := range s.kr {
			if k.Unit != unit || k.PasienID != pid || k.Kode != t.Kode || k.Waktu.Before(t.Sejak) {
				continue
			}
			if h, _ := cariPilihan(s.M.HasilKR, k.Hasil); h.Tutup {
				tutup = true
			} else {
				salinan := *k
				t.Terakhir = &salinan
			}
		}
		if !tutup {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kode != out[j].Kode {
			return out[i].Kode == TindakRujukKR
		}
		if !out[i].Sejak.Equal(out[j].Sejak) {
			return out[i].Sejak.Before(out[j].Sejak)
		}
		return out[i].PasienID < out[j].PasienID
	})
	return out
}

// SimpanKunjunganRumah mencatat hasil kunjungan rumah. Hanya untuk sasaran yang ada di daftar dengan kode itu.
// Kiriman ulang dengan client_mutation_id yang sama tidak menggandakan catatan (baru=false).
func (s *Store) SimpanKunjunganRumah(ctx context.Context, k KunjunganRumah, terlayani Terlayani, oleh audit.Pelaku) (bool, error) {
	if !MutasiSah(k.MutasiID) {
		return false, ErrMutasi
	}
	if _, ok := cariPilihan(s.M.HasilKR, k.Hasil); !ok {
		return false, ErrHasilKR
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ada := s.krMutasi[k.MutasiID]; ada {
		return false, nil
	}
	now := s.Now()
	ada := false
	for _, t := range s.daftar(k.Unit, k.Posyandu, now, terlayani) {
		ada = ada || (t.PasienID == k.PasienID && t.Kode == k.Kode)
	}
	if !ada {
		return false, ErrBukanDaftar
	}
	k.ID, k.Waktu = "PKR-"+k.MutasiID, now.Truncate(time.Microsecond)
	if pk, ok := s.simpan.(PenyimpanKunjungan); ok {
		baru, err := pk.SimpanKunjungan(ctx, k)
		if err != nil {
			return false, fmt.Errorf("simpan kunjungan rumah: %w", err)
		}
		if !baru {
			return false, nil
		}
	}
	x := &k
	s.kr = append(s.kr, x)
	s.krMutasi[k.MutasiID] = x
	if s.Audit != nil {
		s.Audit(oleh, "CREATE kunjungan rumah posyandu "+k.Kode+" "+k.Hasil, k.ID)
	}
	return true, nil
}

func (s *Store) muatKunjungan(ctx context.Context, p Penyimpan) error {
	pk, ok := p.(PenyimpanKunjungan)
	if !ok {
		return nil
	}
	ks, err := pk.MuatKunjunganSejak(ctx, s.Now().Add(-JangkaMuat))
	if err != nil {
		return fmt.Errorf("muat kunjungan rumah Posyandu: %w", err)
	}
	for i := range ks {
		x := ks[i]
		s.kr = append(s.kr, &x)
		s.krMutasi[x.MutasiID] = &x
	}
	return nil
}

// SimpanKunjungan menyisipkan hasil kunjungan rumah; false bila client_mutation_id sudah ada.
func (pg *Postgres) SimpanKunjungan(ctx context.Context, k KunjunganRumah) (bool, error) {
	isi, err := json.Marshal(k)
	if err != nil {
		return false, fmt.Errorf("kodekan kunjungan rumah: %w", err)
	}
	n, err := kueri.New(pg.Pool).SimpanKunjunganRumah(ctx, kueri.SimpanKunjunganRumahParams{ID: k.ID, ClientMutationID: k.MutasiID,
		FacilityID: k.Unit, PosyanduID: k.Posyandu, PatientID: k.PasienID, Kode: k.Kode, Hasil: k.Hasil, VisitedAt: k.Waktu, Isi: isi, Oleh: k.Oleh})
	if err != nil {
		return false, fmt.Errorf("simpan kunjungan rumah: %w", err)
	}
	return n == 1, nil
}

// MuatKunjunganSejak membaca hasil kunjungan rumah sejak waktu tertentu (filter tanggal wajib).
func (pg *Postgres) MuatKunjunganSejak(ctx context.Context, sejak time.Time) ([]KunjunganRumah, error) {
	rows, err := kueri.New(pg.Pool).KunjunganRumahSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("baca kunjungan rumah: %w", err)
	}
	out := make([]KunjunganRumah, 0, len(rows))
	for _, isi := range rows {
		var k KunjunganRumah
		if err := json.Unmarshal(isi, &k); err != nil {
			return nil, fmt.Errorf("baca kunjungan rumah: %w", err)
		}
		out = append(out, k)
	}
	return out, nil
}
