package kop

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"log"
	"sync"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Penyimpan menyimpan versi kop surat secara tetap (PostgreSQL). Tambah hanya menambah baris.
type Penyimpan interface {
	Tambah(ctx context.Context, k Konfigurasi) error
	// Muat mengembalikan versi tertinggi tiap Puskesmas.
	Muat(ctx context.Context) ([]Konfigurasi, error)
}

// Data adalah kop yang dikirim ke template Typst (data.json, kunci "kop"). Semuanya teks biasa, bukan markup; Typst
// mencetaknya sebagai string. Field kosong tidak dicetak. LogoKiri dan LogoKanan adalah nama berkas lampiran di
// direktori kerja Typst, bukan jalur dari pengguna.
type Data struct {
	Model      string `json:"model"`
	Pemerintah string `json:"pemerintah"`
	Dinas      string `json:"dinas"`
	Nama       string `json:"nama"`
	Alamat     string `json:"alamat"`
	Telepon    string `json:"telepon"`
	Email      string `json:"email"`
	Situs      string `json:"situs"`
	Kode       string `json:"kode"`
	LogoKiri   string `json:"logo_kiri"`
	LogoKanan  string `json:"logo_kanan"`
}

// Berkas aset logo bawaan (static/img) dan nama lampiran di direktori kerja Typst.
const (
	asetKabupaten = "static/img/lambang-kabupaten-kapuas.png"
	asetPuskesmas = "static/img/logo-puskesmas.svg"
)

// Store menyimpan konfigurasi kop per Puskesmas di memori, dengan penyimpan tetap opsional (staging tanpa database).
type Store struct {
	// Aset berisi static/img untuk logo bawaan; nil berarti logo bawaan tidak dicetak.
	Aset fs.FS
	Now  func() time.Time

	mu     sync.RWMutex
	per    map[string]Konfigurasi
	simpan Penyimpan
}

// NewStore membuat Store kosong. now nil memakai jam sistem.
func NewStore(aset fs.FS, now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{Aset: aset, Now: now, per: map[string]Konfigurasi{}}
}

// PakaiPenyimpan memuat konfigurasi tersimpan lalu memasang penyimpan.
func (s *Store) PakaiPenyimpan(ctx context.Context, p Penyimpan) error {
	daftar, err := p.Muat(ctx)
	if err != nil {
		return fmt.Errorf("muat kop surat: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range daftar {
		s.per[k.Unit] = k
	}
	s.simpan = p
	return nil
}

// Get mengembalikan konfigurasi berlaku satu Puskesmas; false bila belum pernah diatur.
func (s *Store) Get(unit string) (Konfigurasi, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	k, ok := s.per[unit]
	k.Logo = bytes.Clone(k.Logo)
	return k, ok
}

// Simpan menambahkan versi baru. Logo nil mempertahankan logo versi sebelumnya; hapusLogo menghapusnya. Isian harus
// sudah lolos Periksa. Penyimpan tetap ditulis lebih dulu; bila gagal, memori tidak berubah.
func (s *Store) Simpan(ctx context.Context, unit string, in Isian, logoBaru []byte, hapusLogo bool, oleh string) (Konfigurasi, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lama := s.per[unit]
	k := Konfigurasi{Isian: in, Unit: unit, Versi: lama.Versi + 1, Logo: lama.Logo, Diubah: s.Now(), Oleh: oleh}
	switch {
	case len(logoBaru) > 0:
		k.Logo = logoBaru
	case hapusLogo:
		k.Logo = nil
	}
	if s.simpan != nil {
		if err := s.simpan.Tambah(ctx, k); err != nil {
			return Konfigurasi{}, fmt.Errorf("simpan kop surat %s: %w", unit, err)
		}
	}
	s.per[unit] = k
	out := k
	out.Logo = bytes.Clone(k.Logo)
	return out, nil
}

// DataBawaan adalah kop tanpa konfigurasi: model Sederhana dari profil Puskesmas (perilaku sebelum ada pengaturan kop).
// Alamat atau kode kosong dicetak "—" seperti sebelumnya.
func DataBawaan(u loket.Unit) Data {
	return Data{Model: ModelSederhana, Nama: u.Nama, Alamat: atauStrip(u.Alamat), Kode: atauStrip(u.Kode)}
}

func atauStrip(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// Susun mengembalikan kop dan lampiran logo (nama berkas ke isi) untuk surat dari Puskesmas u. Tanpa konfigurasi:
// DataBawaan tanpa lampiran. Logo yang tidak dapat disediakan dilewati, kop tetap tercetak tanpa logo itu.
func (s *Store) Susun(u loket.Unit) (Data, map[string][]byte) {
	if s == nil {
		return DataBawaan(u), nil
	}
	k, ada := s.Get(u.ID)
	if !ada {
		return DataBawaan(u), nil
	}
	d := Data{Model: k.Model, Nama: k.Nama, Alamat: k.Alamat, Telepon: k.Telepon, Email: k.Email, Situs: k.Situs}
	if k.Model == ModelPemerintah || k.Model == ModelDuaLogo {
		d.Pemerintah, d.Dinas = k.Pemerintah, k.Dinas
	}
	if k.TampilKode {
		d.Kode = u.Kode
	}
	lamp := map[string][]byte{}
	if PakaiKiri(k.Model) {
		d.LogoKiri = s.pasangLogo(lamp, "kop-kiri", k.LogoKiri, k.Logo)
	}
	if PakaiKanan(k.Model) {
		d.LogoKanan = s.pasangLogo(lamp, "kop-kanan", k.LogoKanan, k.Logo)
	}
	return d, lamp
}

// pasangLogo menaruh isi logo pilihan ke lampiran dan mengembalikan nama berkasnya ("" bila tanpa logo).
func (s *Store) pasangLogo(lamp map[string][]byte, dasar, pilihan string, unggahan []byte) string {
	var isi []byte
	var ekstensi string
	switch pilihan {
	case LogoUnggah:
		isi, ekstensi = unggahan, ".png"
	case LogoKabupaten:
		isi, ekstensi = s.baca(asetKabupaten), ".png"
	case LogoPuskesmas:
		isi, ekstensi = s.baca(asetPuskesmas), ".svg"
	}
	if len(isi) == 0 {
		return ""
	}
	lamp[dasar+ekstensi] = isi
	return dasar + ekstensi
}

func (s *Store) baca(nama string) []byte {
	if s.Aset == nil {
		return nil
	}
	b, err := fs.ReadFile(s.Aset, nama)
	if err != nil {
		log.Printf("logo bawaan kop %s: %v", nama, err)
		return nil
	}
	return b
}
