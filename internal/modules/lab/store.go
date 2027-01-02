// Package lab adalah Laboratorium Puskesmas tahap 1: worklist permintaan dari Poli, pengisian hasil dengan tanda
// normal/rendah/tinggi/kritis menurut rujukan berversi, dan validasi analis yang mengunci hasil.
package lab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Item adalah hasil satu pemeriksaan.
type Item struct {
	Kode  string `json:"kode"`
	Nilai string `json:"nilai"`
	Tanda string `json:"tanda"`
}

// Hasil adalah hasil laboratorium satu kunjungan.
type Hasil struct {
	VID         string    `json:"vid"`
	Unit        string    `json:"facility_id"`
	Item        []Item    `json:"item"`
	Catatan     string    `json:"catatan,omitempty"`
	DiisiOleh   string    `json:"diisi_oleh"`
	DiisiAt     time.Time `json:"diisi_at"`
	Valid       bool      `json:"valid"`
	ValidOleh   string    `json:"valid_oleh,omitempty"`
	ValidOlehID string    `json:"valid_oleh_id,omitempty"`
	ValidAt     time.Time `json:"valid_at,omitempty"`
}

// Nilai mengembalikan hasil satu kode pemeriksaan.
func (h Hasil) Nilai(kode string) (Item, bool) {
	for _, x := range h.Item {
		if x.Kode == kode {
			return x, true
		}
	}
	return Item{}, false
}

// Galat yang boleh ditampilkan.
var (
	ErrTervalidasi  = errors.New("hasil sudah divalidasi dan terkunci")
	ErrTanpaOrder   = errors.New("kunjungan ini tidak memiliki permintaan laboratorium")
	ErrBelumLengkap = errors.New("isi semua hasil pemeriksaan yang diminta sebelum validasi")
)

// ErrNilai menandai nilai yang tidak sah untuk satu pemeriksaan.
type ErrNilai struct{ Nama string }

func (e ErrNilai) Error() string {
	return "nilai " + e.Nama + " tidak sah (angka dengan paling banyak satu desimal, atau salah satu pilihan)"
}

// Penyimpan menulis hasil ke database.
type Penyimpan interface {
	Simpan(ctx context.Context, h Hasil, visitedAt time.Time) error
	Muat(ctx context.Context, sejak time.Time) ([]Hasil, error)
}

// Store menyimpan hasil di memori, ditulis lebih dulu ke Penyimpan bila dipasang.
type Store struct {
	mu     sync.Mutex
	rj     *rajal.Store
	hasil  map[string]Hasil
	simpan Penyimpan
}

// NewStore membuat Store.
func NewStore(rj *rajal.Store) *Store { return &Store{rj: rj, hasil: map[string]Hasil{}} }

func salinHasil(h Hasil) Hasil {
	if h.Item != nil {
		h.Item = append([]Item(nil), h.Item...)
	}
	return h
}

// PakaiPenyimpan memuat hasil 90 hari terakhir dan menulis ke database berikutnya.
func (s *Store) PakaiPenyimpan(ctx context.Context, p Penyimpan) error {
	h, err := p.Muat(ctx, s.rj.Lk.Now().Add(-loket.JendelaMuat))
	if err != nil {
		return fmt.Errorf("muat hasil lab: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.simpan = p
	for _, x := range h {
		s.hasil[x.VID] = salinHasil(x)
	}
	return nil
}

// JumlahEntri mengembalikan jumlah hasil laboratorium yang tersimpan di memori (O(1), tanpa pemindaian data).
func (s *Store) JumlahEntri() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.hasil)
}

// Hasil mengembalikan hasil kunjungan.
func (s *Store) Hasil(vid string) (Hasil, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.hasil[vid]
	return salinHasil(h), ok
}

// HasilPeriode mengembalikan hasil tervalidasi pada unit dalam rentang kunjungan [sejak, sampai).
// Pembaca ini hanya dipakai agregasi read-only e-Kinerja.
func (s *Store) HasilPeriode(unit string, sejak, sampai time.Time) []Hasil {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Hasil, 0)
	for vid, h := range s.hasil {
		if h.Unit != unit || !h.Valid {
			continue
		}
		if b, ok := s.rj.Lk.KunjunganByID(vid); ok {
			if b.K.Daftar.Before(sejak) || !b.K.Daftar.Before(sampai) {
				continue
			}
		} else {
			continue
		}
		out = append(out, salinHasil(h))
	}
	return out
}

// Order mengembalikan pemeriksaan yang diminta pada kunjungan, sesuai katalog.
func (s *Store) Order(vid string) []rajal.LabDef {
	var out []rajal.LabDef
	for _, k := range s.rj.Get(vid).Multi["lab"] {
		if d, ok := s.rj.Cat.LabByKode(k); ok {
			out = append(out, d)
		}
	}
	return out
}

func (s *Store) tulis(ctx context.Context, h Hasil, visitedAt time.Time) error {
	if s.simpan == nil {
		return nil
	}
	if err := s.simpan.Simpan(ctx, h, visitedAt); err != nil {
		return fmt.Errorf("simpan hasil lab: %w", err)
	}
	return nil
}

// Isi menyimpan nilai hasil (kosong boleh, untuk diisi bertahap). Tanda dihitung dari rujukan dan batas kritis.
func (s *Store) Isi(ctx context.Context, b loket.Baris, unit string, nilai map[string]string, catatan, olehNama string, oleh audit.Pelaku) (Hasil, error) {
	order := s.Order(b.K.ID)
	if len(order) == 0 {
		return Hasil{}, ErrTanpaOrder
	}
	h := Hasil{VID: b.K.ID, Unit: unit, Catatan: strings.TrimSpace(catatan), DiisiOleh: olehNama, DiisiAt: s.rj.Lk.Now().Truncate(time.Microsecond)}
	if len([]rune(h.Catatan)) > 500 {
		h.Catatan = string([]rune(h.Catatan)[:500])
	}
	for _, d := range order {
		v := strings.TrimSpace(nilai[d.Kode])
		if v == "" {
			continue
		}
		t, ok := d.TandaiHasil(v, b.P.JK)
		if !ok {
			return Hasil{}, ErrNilai{d.Nama}
		}
		h.Item = append(h.Item, Item{Kode: d.Kode, Nilai: d.NilaiBaku(v), Tanda: t})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if lama, ok := s.hasil[b.K.ID]; ok && lama.Valid {
		return Hasil{}, ErrTervalidasi
	}
	if err := s.tulis(ctx, h, b.K.Daftar); err != nil {
		return Hasil{}, err
	}
	s.hasil[b.K.ID] = h
	s.rj.Lk.Catat(oleh, "UPDATE hasil lab", b.K.ID)
	return salinHasil(h), nil
}

// ErrBukanPoCT menandai pemeriksaan di luar daftar PoCT atau kunjungan yang bukan di titik layanan Pustu.
var ErrBukanPoCT = errors.New("hanya pemeriksaan PoCT pada kunjungan di titik layanan Pustu yang dapat diisi nakes Pustu")

// IsiPoCT menyimpan hasil PoCT yang dikerjakan nakes Pustu sendiri (Pedoman Kerja Pustu 2024 hlm. 346). Hasil yang
// diisi sebagian tersimpan sementara. Setelah semua pemeriksaan yang diminta terisi, hasil langsung divalidasi atas
// nama pemeriksa (selesai true) dan terkunci. Hanya pemeriksaan bertanda PoCT pada kunjungan titik layanan.
func (s *Store) IsiPoCT(ctx context.Context, b loket.Baris, unit string, nilai map[string]string, nama string, oleh audit.Pelaku) (bool, error) {
	if b.K.TitikLayanan == "" {
		return false, ErrBukanPoCT
	}
	order := s.Order(b.K.ID)
	for _, d := range order {
		if !d.PoCT {
			return false, ErrBukanPoCT
		}
	}
	if _, err := s.Isi(ctx, b, unit, nilai, "", nama, oleh); err != nil {
		return false, err
	}
	h, _ := s.Hasil(b.K.ID)
	for _, d := range order {
		if _, ada := h.Nilai(d.Kode); !ada {
			return false, nil
		}
	}
	if _, err := s.Validasi(ctx, b, nama, oleh); err != nil {
		return false, err
	}
	return true, nil
}

// NilaiPoCT mengembalikan nilai yang sudah tersimpan (belum atau sudah tervalidasi) per kode pemeriksaan.
func (s *Store) NilaiPoCT(vid string) map[string]string {
	out := map[string]string{}
	if h, ok := s.Hasil(vid); ok {
		for _, x := range h.Item {
			out[x.Kode] = x.Nilai
		}
	}
	return out
}

// Validasi mengunci hasil setelah semua pemeriksaan yang diminta terisi.
func (s *Store) Validasi(ctx context.Context, b loket.Baris, olehNama string, oleh audit.Pelaku) (Hasil, error) {
	order := s.Order(b.K.ID)
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.hasil[b.K.ID]
	if ok && h.Valid {
		return Hasil{}, ErrTervalidasi
	}
	h = salinHasil(h)
	for _, d := range order {
		if _, ada := h.Nilai(d.Kode); !ada {
			return Hasil{}, ErrBelumLengkap
		}
	}
	if len(order) == 0 {
		return Hasil{}, ErrTanpaOrder
	}
	h.Valid, h.ValidOleh, h.ValidOlehID, h.ValidAt = true, olehNama, oleh.UserID, s.rj.Lk.Now().Truncate(time.Microsecond)
	if err := s.tulis(ctx, h, b.K.Daftar); err != nil {
		return Hasil{}, err
	}
	s.hasil[b.K.ID] = h
	s.rj.Lk.Catat(oleh, "SIGN hasil lab", b.K.ID)
	return salinHasil(h), nil
}

// ErrRujukanTidakSesuai menandai hasil rujukan yang tidak cocok dengan kunjungan atau permintaan laboratoriumnya.
var ErrRujukanTidakSesuai = errors.New("hasil rujukan tidak sesuai dengan permintaan laboratorium kunjungan")

// TerimaHasilRujukan menyimpan hasil pemeriksaan yang dikerjakan Labkesda (spesimen kode) ke RME Puskesmas pengirim
// sebagai hasil tervalidasi, atas nama PJ Labkesda. Hasil tidak ditimpa bila sudah divalidasi Puskesmas; pemanggilan
// ulang untuk spesimen yang sama aman (idempoten).
func (s *Store) TerimaHasilRujukan(ctx context.Context, vid, kode string, nilai map[string]string, validOleh string) error {
	b, ok := s.rj.Lk.KunjunganByID(vid)
	if !ok {
		return ErrRujukanTidakSesuai
	}
	unit := s.rj.Lk.UnitKunjungan(vid)
	order := s.Order(vid)
	ket := "Dikerjakan Labkesda, spesimen " + kode
	s.mu.Lock()
	defer s.mu.Unlock()
	h := salinHasil(s.hasil[vid])
	if h.Valid {
		if strings.Contains(h.Catatan, ket) {
			return nil
		}
		return ErrTervalidasi
	}
	h.VID, h.Unit = vid, unit
	h.Catatan = strings.TrimSpace(strings.TrimSpace(h.Catatan) + " " + ket)
	diisi := 0
	for _, d := range order {
		v := strings.TrimSpace(nilai[d.Kode])
		if v == "" {
			continue
		}
		t, ok := d.TandaiHasil(v, b.P.JK)
		if !ok {
			return ErrNilai{d.Nama}
		}
		it := Item{Kode: d.Kode, Nilai: d.NilaiBaku(v), Tanda: t}
		sudah := false
		for i := range h.Item {
			if h.Item[i].Kode == d.Kode {
				h.Item[i], sudah = it, true
			}
		}
		if !sudah {
			h.Item = append(h.Item, it)
		}
		diisi++
	}
	if diisi == 0 {
		return ErrRujukanTidakSesuai
	}
	now := s.rj.Lk.Now().Truncate(time.Microsecond)
	h.DiisiOleh, h.DiisiAt = "Labkesda Kabupaten Kapuas", now
	h.Valid, h.ValidOleh, h.ValidAt = true, validOleh, now
	if err := s.tulis(ctx, h, b.K.Daftar); err != nil {
		return err
	}
	s.hasil[vid] = h
	s.rj.Lk.Catat(audit.Pelaku{Peran: "labkesda", FacilityID: unit}, "SIGN hasil lab rujukan", vid)
	return nil
}

// HasilTervalidasi memenuhi rajal.PembacaLab: ringkasan hasil yang sudah divalidasi untuk layar dokter dan rekam medis.
func (s *Store) HasilTervalidasi(vid string) ([]rajal.HasilLabRingkas, string, bool) {
	h, ok := s.Hasil(vid)
	if !ok || !h.Valid {
		return nil, "", false
	}
	jk := ""
	if b, ok := s.rj.Lk.KunjunganByID(vid); ok {
		jk = b.P.JK
	}
	var out []rajal.HasilLabRingkas
	for _, x := range h.Item {
		d, _ := s.rj.Cat.LabByKode(x.Kode)
		out = append(out, rajal.HasilLabRingkas{Nama: d.Nama, Nilai: x.Nilai, Satuan: d.Satuan, Rujukan: d.TeksRujukan(jk), Tanda: x.Tanda, Kritis: rajal.Kritis(x.Tanda), Sensitif: d.Sensitif})
	}
	return out, h.ValidOleh, true
}

// Postgres menyimpan hasil lab di PostgreSQL.
type Postgres struct{ Pool *pgxpool.Pool }

// Simpan menyisipkan atau memperbarui hasil; database menolak perubahan hasil yang sudah divalidasi.
func (pg *Postgres) Simpan(ctx context.Context, h Hasil, visitedAt time.Time) error {
	b, err := json.Marshal(h)
	if err != nil {
		return fmt.Errorf("kodekan hasil lab: %w", err)
	}
	var at *time.Time
	if h.Valid {
		t := h.ValidAt
		at = &t
	}
	if err := kueri.New(pg.Pool).SimpanHasilLab(ctx, kueri.SimpanHasilLabParams{EncounterID: h.VID, VisitedAt: visitedAt, FacilityID: h.Unit,
		Isi: b, Divalidasi: h.Valid, DivalidasiAt: at}); err != nil {
		return fmt.Errorf("simpan hasil lab %s: %w", h.VID, err)
	}
	return nil
}

// Muat membaca hasil sejak waktu tertentu.
func (pg *Postgres) Muat(ctx context.Context, sejak time.Time) ([]Hasil, error) {
	rows, err := kueri.New(pg.Pool).HasilLabSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("baca hasil lab: %w", err)
	}
	out := make([]Hasil, 0, len(rows))
	for _, r := range rows {
		var h Hasil
		if err := json.Unmarshal(r.Isi, &h); err != nil {
			return nil, fmt.Errorf("baca hasil lab %s: %w", r.EncounterID, err)
		}
		out = append(out, h)
	}
	return out, nil
}

// Tervalidasi mengembalikan seluruh hasil tervalidasi yang termuat di memori (untuk verifikasi QR dokumen).
func (s *Store) Tervalidasi() []Hasil {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Hasil, 0, len(s.hasil))
	for _, h := range s.hasil {
		if h.Valid {
			out = append(out, salinHasil(h))
		}
	}
	return out
}

// NomorDokumen menyusun nomor dokumen hasil laboratorium: kode Puskesmas, nomor kunjungan, tahun kunjungan.
func NomorDokumen(u loket.Unit, b loket.Baris) string {
	kode := u.Kode
	if kode == "" {
		kode = u.ID
	}
	return fmt.Sprintf("LAB/%s/%s/%d", kode, b.K.ID, b.K.Daftar.In(loket.WIB).Year())
}
