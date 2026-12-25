package rajal

import (
	"context"
	"fmt"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Penyimpan menyimpan isi pemeriksaan secara permanen. Setiap perubahan ditulis lebih dulu; memori baru diubah bila
// penulisan berhasil.
type Penyimpan interface {
	SimpanPemeriksaan(ctx context.Context, e Encounter, visitedAt time.Time) error
	MuatPemeriksaan(ctx context.Context, sejak time.Time) ([]Encounter, error)
}

func (s *Store) simpanEnc(e Encounter) error {
	if s.simpan == nil {
		return nil
	}
	waktu := s.Nowf()
	if b, ok := s.Lk.KunjunganByID(e.VID); ok {
		waktu = b.K.Daftar
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.simpan.SimpanPemeriksaan(ctx, e, waktu); err != nil {
		return fmt.Errorf("isian pemeriksaan belum tersimpan, coba lagi: %w", err)
	}
	return nil
}

// PakaiPenyimpan menyambungkan Store ke penyimpan dan memuat pemeriksaan 90 hari terakhir.
func (s *Store) PakaiPenyimpan(ctx context.Context, p Penyimpan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	daftar, err := p.MuatPemeriksaan(ctx, s.Nowf().Add(-loket.JendelaMuat))
	if err != nil {
		return fmt.Errorf("muat pemeriksaan: %w", err)
	}
	// Addendum dimuat sebelum state Store berubah: bila gagal, tidak ada pemasangan sebagian (penyimpan terpasang tanpa
	// addendum akan menulis addendum hanya ke memori). main menghentikan start pada galat ini, seperti penyimpan lain.
	add, err := s.muatAddendum(ctx, p)
	if err != nil {
		return err
	}
	s.enc = map[string]*Encounter{}
	for i := range daftar {
		e := daftar[i]
		if e.Fields == nil {
			e.Fields = map[string]string{}
		}
		if e.Multi == nil {
			e.Multi = map[string][]string{}
		}
		s.enc[e.VID] = &e
	}
	s.simpan = p
	s.pasangAddendumLocked(p, add)
	return nil
}
