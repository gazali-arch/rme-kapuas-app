// Package satusehat berisi antrean pengiriman ke SATUSEHAT (Transactional Outbox) dan penyusun payload FHIR. Handler
// klinis hanya menaruh pekerjaan di antrean; pekerja latar yang mengirim, sehingga layar petugas tidak pernah menunggu
// API eksternal (AGENTS Bagian 2). Pengirim HTTP ke SATUSEHAT belum ada: tanpa pengirim terpasang, pekerjaan menunggu di
// status MENUNGGU_KONFIGURASI dan tidak dihitung gagal.
package satusehat

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"sort"
	"sync"
	"time"
)

// Status pekerjaan antrean.
const (
	StatusMenunggu            = "MENUNGGU"
	StatusMenungguKonfigurasi = "MENUNGGU_KONFIGURASI"
	StatusGagalSementara      = "GAGAL_SEMENTARA"
	StatusBerhasil            = "BERHASIL"
	StatusDeadLetter          = "DEAD_LETTER"
)

// VersiTerminologi adalah versi pemetaan terminologi yang dipakai penyusun payload (Lampiran Standar Terminologi
// SATUSEHAT V12.0). Disimpan pada setiap pekerjaan agar penolakan 4xx dapat dipetakan ulang dan dikirim ulang.
const VersiTerminologi = "SATUSEHAT-terminologi-V12.0"

// Batas percobaan: penolakan data (4xx) yang berulang sampai batas ini dialihkan ke DEAD_LETTER (AGENTS 8B.D.3).
const BatasPenolakan = 3

// Galat pengirim.
var (
	// ErrBelumDikonfigurasi: kredensial SATUSEHAT belum dipasang di A-Dinkes; pekerjaan menunggu, bukan gagal.
	ErrBelumDikonfigurasi = errors.New("kredensial SATUSEHAT belum dikonfigurasi")
	// ErrTidakAda: pekerjaan tidak ditemukan.
	ErrTidakAda = errors.New("pekerjaan antrean tidak ditemukan")
	// ErrBukanDeadLetter: hanya pekerjaan DEAD_LETTER yang dapat dikirim ulang manual.
	ErrBukanDeadLetter = errors.New("hanya pekerjaan DEAD_LETTER yang dapat dikirim ulang")
)

// ErrDitolak adalah penolakan data oleh SATUSEHAT (HTTP 4xx): data harus diperbaiki, bukan sekadar dicoba lagi.
type ErrDitolak struct{ Rincian string }

func (e *ErrDitolak) Error() string { return "data ditolak SATUSEHAT: " + e.Rincian }

// Pekerjaan adalah satu pengiriman.
type Pekerjaan struct {
	ID          string    `json:"id"`
	Dibuat      time.Time `json:"dibuat"`
	Unit        string    `json:"facility_id"`
	Jenis       string    `json:"jenis"`
	Kunci       string    `json:"kunci"` // kunci idempotensi, mis. "ranap:R-0001:pulang"
	RefID       string    `json:"ref_id"`
	Terminologi string    `json:"terminology_version"`
	Payload     []byte    `json:"payload"`
	Peringatan  []string  `json:"peringatan,omitempty"`
	Status      string    `json:"status"`
	Percobaan   int       `json:"percobaan"`
	Galat       string    `json:"galat,omitempty"`
	Berikut     time.Time `json:"berikut"`
	Diubah      time.Time `json:"diubah"`
}

// Final menyatakan pekerjaan tidak diproses lagi tanpa tindakan manual.
func (p Pekerjaan) Final() bool { return p.Status == StatusBerhasil || p.Status == StatusDeadLetter }

// Pengirim mengirim payload ke SATUSEHAT. nil berarti belum terpasang.
type Pengirim interface {
	Kirim(ctx context.Context, p Pekerjaan) error
}

// Penyimpan menyimpan pekerjaan secara permanen.
type Penyimpan interface {
	Simpan(ctx context.Context, p Pekerjaan) error
	Muat(ctx context.Context, sejak time.Time) ([]Pekerjaan, error)
}

// Store menyimpan antrean di memori dan menulis lebih dulu ke Penyimpan bila dipasang.
type Store struct {
	mu       sync.Mutex
	data     map[string]*Pekerjaan
	kunci    map[string]string
	simpan   Penyimpan
	Pengirim Pengirim
	Now      func() time.Time
	// Jeda menghitung jeda coba ulang setelah percobaan ke-n (n mulai 1); bawaan eksponensial dengan batas satu jam.
	Jeda func(n int) time.Duration
	// MenungguKonfigurasi adalah jeda pengecekan ulang bila kredensial belum ada.
	MenungguKonfigurasi time.Duration
}

// NewStore membuat Store.
func NewStore(now func() time.Time) *Store {
	return &Store{data: map[string]*Pekerjaan{}, kunci: map[string]string{}, Now: now, Jeda: jedaBawaan, MenungguKonfigurasi: 5 * time.Minute}
}

func jedaBawaan(n int) time.Duration {
	d := time.Minute << min(max(n-1, 0), 6)
	return min(d, time.Hour)
}

// PakaiPenyimpan memuat pekerjaan yang belum final dan yang dibuat 90 hari terakhir, lalu menulis ke database.
func (s *Store) PakaiPenyimpan(ctx context.Context, p Penyimpan) error {
	daftar, err := p.Muat(ctx, s.Now().Add(-90*24*time.Hour))
	if err != nil {
		return fmt.Errorf("muat antrean SATUSEHAT: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.simpan = p
	for i := range daftar {
		x := daftar[i]
		s.data[x.ID] = &x
		s.kunci[x.Kunci] = x.ID
	}
	return nil
}

func (s *Store) tulis(ctx context.Context, p Pekerjaan) error {
	if s.simpan == nil {
		return nil
	}
	if err := s.simpan.Simpan(ctx, p); err != nil {
		return fmt.Errorf("antrean SATUSEHAT belum tersimpan: %w", err)
	}
	return nil
}

func idBaru() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("buat id pekerjaan: %w", err)
	}
	return "OB-" + hex.EncodeToString(b), nil
}

// Enqueue menaruh pekerjaan di antrean. Kunci yang sama tidak membuat pekerjaan kedua (idempoten): pekerjaan lama
// dikembalikan dengan baru=false.
func (s *Store) Enqueue(ctx context.Context, unit, jenis, kunci, refID string, payload []byte, peringatan []string) (Pekerjaan, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id, ada := s.kunci[kunci]; ada {
		return *s.data[id], false, nil
	}
	id, err := idBaru()
	if err != nil {
		return Pekerjaan{}, false, err
	}
	now := s.Now().Truncate(time.Microsecond)
	p := Pekerjaan{ID: id, Dibuat: now, Unit: unit, Jenis: jenis, Kunci: kunci, RefID: refID, Terminologi: VersiTerminologi,
		Payload: payload, Peringatan: peringatan, Status: StatusMenunggu, Berikut: now, Diubah: now}
	if err := s.tulis(ctx, p); err != nil {
		return Pekerjaan{}, false, err
	}
	s.data[id], s.kunci[kunci] = &p, id
	return p, true, nil
}

// Daftar mengembalikan pekerjaan unit (semua unit bila unit kosong), terbaru lebih dulu. Payload tidak disertakan.
func (s *Store) Daftar(unit string) []Pekerjaan {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Pekerjaan
	for _, p := range s.data {
		if unit != "" && p.Unit != unit {
			continue
		}
		cp := *p
		cp.Payload = nil
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dibuat.After(out[j].Dibuat) })
	return out
}

// Ambil mengembalikan satu pekerjaan lengkap dengan payload.
func (s *Store) Ambil(id string) (Pekerjaan, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.data[id]
	if !ok {
		return Pekerjaan{}, false
	}
	return *p, true
}

// Ulang mengembalikan pekerjaan DEAD_LETTER ke antrean setelah datanya diperbaiki (aksi Admin Puskesmas).
func (s *Store) Ulang(ctx context.Context, id, unit string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.data[id]
	if !ok || p.Unit != unit {
		return ErrTidakAda
	}
	if p.Status != StatusDeadLetter {
		return ErrBukanDeadLetter
	}
	baru := *p
	now := s.Now().Truncate(time.Microsecond)
	baru.Status, baru.Percobaan, baru.Galat, baru.Berikut, baru.Diubah = StatusMenunggu, 0, "", now, now
	if err := s.tulis(ctx, baru); err != nil {
		return err
	}
	*p = baru
	return nil
}

// Proses memproses semua pekerjaan yang jatuh tempo pada waktu sekarang dan mengembalikan jumlah yang dicoba.
func (s *Store) Proses(ctx context.Context) int {
	s.mu.Lock()
	var tempo []string
	now := s.Now()
	for id, p := range s.data {
		if !p.Final() && p.Status != StatusBerhasil && !p.Berikut.After(now) {
			tempo = append(tempo, id)
		}
	}
	s.mu.Unlock()
	sort.Strings(tempo)
	for _, id := range tempo {
		s.coba(ctx, id)
	}
	return len(tempo)
}

func (s *Store) coba(ctx context.Context, id string) {
	p, ok := s.Ambil(id)
	if !ok {
		return
	}
	var err error
	if s.Pengirim == nil {
		err = ErrBelumDikonfigurasi
	} else {
		err = s.Pengirim.Kirim(ctx, p)
	}
	now := s.Now().Truncate(time.Microsecond)
	p.Diubah = now
	var ditolak *ErrDitolak
	switch {
	case err == nil:
		p.Status, p.Galat = StatusBerhasil, ""
	case errors.Is(err, ErrBelumDikonfigurasi):
		p.Status, p.Galat, p.Berikut = StatusMenungguKonfigurasi, err.Error(), now.Add(s.MenungguKonfigurasi)
	case errors.As(err, &ditolak):
		p.Percobaan++
		p.Galat = ditolak.Error()
		if p.Percobaan >= BatasPenolakan {
			p.Status = StatusDeadLetter
		} else {
			p.Status, p.Berikut = StatusGagalSementara, now.Add(s.Jeda(p.Percobaan))
		}
	default:
		p.Percobaan++
		p.Status, p.Galat, p.Berikut = StatusGagalSementara, err.Error(), now.Add(s.Jeda(p.Percobaan))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.tulis(ctx, p); err != nil {
		log.Printf("antrean SATUSEHAT %s: %v", id, err)
		return
	}
	if lama, ada := s.data[id]; ada {
		*lama = p
	}
}

// Jalan menjalankan pekerja latar sampai ctx dibatalkan. Panic dipulihkan agar layanan tidak tumbang (AGENTS 3.1).
func (s *Store) Jalan(ctx context.Context, selang time.Duration) {
	t := time.NewTicker(selang)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.prosesAman(ctx)
		}
	}
}

func (s *Store) prosesAman(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("pekerja antrean SATUSEHAT: panic dipulihkan: %v", r)
		}
	}()
	s.Proses(ctx)
}

// Ringkas menghitung pekerjaan unit per status.
func (s *Store) Ringkas(unit string) map[string]int {
	out := map[string]int{}
	for _, p := range s.Daftar(unit) {
		out[p.Status]++
	}
	return out
}
