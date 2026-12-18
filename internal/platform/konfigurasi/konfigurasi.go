// Package konfigurasi menyimpan konfigurasi berversi A-Dinkes (AGENTS 8.2, 10.3, 11.3): rasio sasaran dan CBR,
// indikator dan target PWS, bank pertanyaan SMD, jadwal siklus P1, dan versi terminologi. Setiap perubahan adalah versi
// baru yang berlaku mulai tanggal tertentu; versi lama tidak pernah diubah atau dihapus. Modul lain membaca nilai yang
// berlaku pada suatu tanggal lewat Aktif, sehingga angka tidak ditulis tetap di kode dan laporan lama dapat dihitung ulang.
// Nilai angka disimpan sebagai teks desimal dan dibandingkan dengan math/big (tanpa float).
package konfigurasi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
)

// Tipe isian.
const (
	TipeDesimal = "desimal" // angka dengan paling banyak 4 desimal
	TipeBulat   = "bulat"
	TipeTeks    = "teks"
)

// Bidang adalah satu isian nilai suatu jenis konfigurasi. Min dan Max (teks desimal) berlaku untuk tipe angka;
// MaksPanjang untuk teks.
type Bidang struct {
	Kode, Label, Tipe string
	Wajib             bool
	Min, Max          string
	MaksPanjang       int
}

// Jenis adalah satu golongan konfigurasi dan isian nilainya.
type Jenis struct {
	Kode, Nama, Keterangan string
	Bidang                 []Bidang
}

// Katalog adalah daftar jenis konfigurasi. Isinya struktur isian, bukan nilai: nilai ada di database berversi.
var Katalog = []Jenis{
	{Kode: "sasaran", Nama: "Rasio sasaran dan CBR", Keterangan: "Koefisien kalkulator sasaran (CBR, persen Bumil Risti, pengali). Kode kunci mis. cbr, persen_bumil_risti.",
		Bidang: []Bidang{
			{Kode: "nilai", Label: "Nilai", Tipe: TipeDesimal, Wajib: true, Min: "0", Max: "100000"},
			{Kode: "satuan", Label: "Satuan", Tipe: TipeTeks, Wajib: true, MaksPanjang: 30}}},
	{Kode: "indikator_pws", Nama: "Indikator dan target PWS", Keterangan: "Daftar indikator PWS, target tahunan, dan batas minimal sasaran. Kode kunci = kode indikator.",
		Bidang: []Bidang{
			{Kode: "nama", Label: "Nama indikator", Tipe: TipeTeks, Wajib: true, MaksPanjang: 120},
			{Kode: "target_tahunan", Label: "Target tahunan (%)", Tipe: TipeDesimal, Wajib: true, Min: "0", Max: "1000"},
			{Kode: "min_sasaran", Label: "Batas minimal sasaran (data terbatas)", Tipe: TipeBulat, Min: "0", Max: "1000000"}}},
	{Kode: "smd_pertanyaan", Nama: "Bank pertanyaan SMD", Keterangan: "Pertanyaan Survei Mawas Diri per kode indikator kesenjangan. Kode kunci = kode indikator.",
		Bidang: []Bidang{
			{Kode: "pertanyaan", Label: "Pertanyaan", Tipe: TipeTeks, Wajib: true, MaksPanjang: 300},
			{Kode: "pilihan", Label: "Pilihan jawaban (opsional)", Tipe: TipeTeks, MaksPanjang: 120}}},
	{Kode: "terminologi", Nama: "Versi terminologi", Keterangan: "Label versi tabel terminologi yang dipakai (dicatat pada setiap pekerjaan kirim). Kode kunci = nama sistem.",
		Bidang: []Bidang{
			{Kode: "label_versi", Label: "Label versi", Tipe: TipeTeks, Wajib: true, MaksPanjang: 60},
			{Kode: "sumber", Label: "Sumber (dokumen)", Tipe: TipeTeks, MaksPanjang: 200}}},
	{Kode: "jadwal_p1", Nama: "Jadwal siklus P1", Keterangan: "Bulan mulai dan selesai pengingat siklus perencanaan P1. Kode kunci mis. siklus_p1.",
		Bidang: []Bidang{
			{Kode: "bulan_mulai", Label: "Bulan mulai (1-12)", Tipe: TipeBulat, Wajib: true, Min: "1", Max: "12"},
			{Kode: "bulan_selesai", Label: "Bulan selesai (1-12)", Tipe: TipeBulat, Wajib: true, Min: "1", Max: "12"}}},
	{Kode: "target_mutu", Nama: "Target indikator mutu dan SPM", Keterangan: "Target indikator yang tertulis pada peraturan resmi (Indikator Nasional Mutu Puskesmas, SPM Kesehatan) dan target tambahan yang ditetapkan Dinkes. Dipakai sebagai acuan pengisian P1 Perencanaan. Kode kunci mis. inm_apd atau spm_ibu_hamil.",
		Bidang: []Bidang{
			{Kode: "nama", Label: "Nama indikator", Tipe: TipeTeks, Wajib: true, MaksPanjang: 120},
			{Kode: "kelompok", Label: "Kelompok", Tipe: TipeTeks, Wajib: true, MaksPanjang: 40},
			{Kode: "target", Label: "Target", Tipe: TipeDesimal, Wajib: true, Min: "0", Max: "1000"},
			{Kode: "satuan", Label: "Satuan (persen atau skor)", Tipe: TipeTeks, Wajib: true, MaksPanjang: 20},
			{Kode: "arah", Label: "Arah (minimal atau maksimal)", Tipe: TipeTeks, Wajib: true, MaksPanjang: 10},
			{Kode: "sumber", Label: "Sumber (peraturan dan pasal)", Tipe: TipeTeks, Wajib: true, MaksPanjang: 200}}},
	{Kode: "ambang_skdr", Nama: "Ambang peringatan SKDR", Keterangan: "Ambang jumlah kasus (dan kematian, opsional) per minggu per Puskesmas yang memicu peringatan dini. Kode kunci = skdr_ diikuti kode SMS SKDR huruf kecil, mis. skdr_a untuk Diare Akut (Lampiran 2 Buku Pedoman SKDR atau penetapan Dinkes).",
		Bidang: []Bidang{
			{Kode: "kasus", Label: "Ambang kasus per minggu", Tipe: TipeBulat, Wajib: true, Min: "1", Max: "100000"},
			{Kode: "meninggal", Label: "Ambang meninggal per minggu (opsional)", Tipe: TipeBulat, Min: "1", Max: "100000"}}},
}

// JenisByKode mengembalikan jenis menurut kodenya.
func JenisByKode(kode string) (Jenis, bool) {
	for _, j := range Katalog {
		if j.Kode == kode {
			return j, true
		}
	}
	return Jenis{}, false
}

// Galat yang boleh ditampilkan.
var (
	ErrJenis           = errors.New("jenis konfigurasi tidak dikenal")
	ErrKunci           = errors.New("kode kunci 2 sampai 40 karakter: huruf kecil, angka, atau garis bawah")
	ErrAlasan          = errors.New("tulis alasan perubahan minimal 10 huruf")
	ErrTanggal         = errors.New("tanggal mulai berlaku tidak sah")
	ErrTanggalLalu     = errors.New("tanggal mulai berlaku harus setelah versi sebelumnya dan tidak lebih dari hari ini untuk perubahan yang sudah berlaku")
	ErrBentrok         = errors.New("konfigurasi berubah saat diproses; muat ulang lalu ulangi")
	ErrSamaDenganAktif = errors.New("nilai sama dengan versi terakhir; tidak ada yang berubah")
)

// ErrIsian menandai isian nilai yang tidak sah.
type ErrIsian struct{ Label, Alasan string }

func (e ErrIsian) Error() string { return e.Label + " " + e.Alasan }

var (
	reKunci   = regexp.MustCompile(`^[a-z0-9_]{2,40}$`)
	reDesimal = regexp.MustCompile(`^-?[0-9]{1,9}(\.[0-9]{1,4})?$`)
	reBulat   = regexp.MustCompile(`^[0-9]{1,9}$`)
)

// Versi adalah satu versi konfigurasi.
type Versi struct {
	Jenis, Kunci string
	Nomor        int
	BerlakuMulai time.Time // tanggal saja (UTC tengah malam)
	Nilai        map[string]string
	Alasan       string
	Oleh         string
	Dibuat       time.Time
}

// Masukan adalah isian perubahan konfigurasi.
type Masukan struct {
	Jenis, Kunci string
	BerlakuMulai string // YYYY-MM-DD
	Nilai        map[string]string
	Alasan       string
	Oleh         string
}

// Normalisasi memeriksa dan merapikan isian menurut katalog. Mengembalikan jenis, nilai bersih, dan tanggal berlaku.
func Normalisasi(m Masukan) (Jenis, map[string]string, time.Time, error) {
	j, ok := JenisByKode(m.Jenis)
	if !ok {
		return Jenis{}, nil, time.Time{}, ErrJenis
	}
	if !reKunci.MatchString(m.Kunci) {
		return Jenis{}, nil, time.Time{}, ErrKunci
	}
	t, err := time.Parse("2006-01-02", m.BerlakuMulai)
	if err != nil {
		return Jenis{}, nil, time.Time{}, ErrTanggal
	}
	if utf8.RuneCountInString(strings.TrimSpace(m.Alasan)) < 10 {
		return Jenis{}, nil, time.Time{}, ErrAlasan
	}
	bersih := map[string]string{}
	for _, b := range j.Bidang {
		v := strings.TrimSpace(m.Nilai[b.Kode])
		if v == "" {
			if b.Wajib {
				return Jenis{}, nil, time.Time{}, ErrIsian{b.Label, "wajib diisi"}
			}
			continue
		}
		switch b.Tipe {
		case TipeTeks:
			if utf8.RuneCountInString(v) > b.MaksPanjang {
				return Jenis{}, nil, time.Time{}, ErrIsian{b.Label, fmt.Sprintf("terlalu panjang (maksimal %d huruf)", b.MaksPanjang)}
			}
		case TipeBulat, TipeDesimal:
			re := reDesimal
			if b.Tipe == TipeBulat {
				re = reBulat
			}
			if !re.MatchString(v) {
				return Jenis{}, nil, time.Time{}, ErrIsian{b.Label, "harus berupa angka" + map[string]string{TipeBulat: " bulat", TipeDesimal: " (paling banyak 4 desimal)"}[b.Tipe]}
			}
			x, _ := new(big.Rat).SetString(v)
			if b.Min != "" {
				lo, _ := new(big.Rat).SetString(b.Min)
				if x.Cmp(lo) < 0 {
					return Jenis{}, nil, time.Time{}, ErrIsian{b.Label, "tidak boleh kurang dari " + b.Min}
				}
			}
			if b.Max != "" {
				hi, _ := new(big.Rat).SetString(b.Max)
				if x.Cmp(hi) > 0 {
					return Jenis{}, nil, time.Time{}, ErrIsian{b.Label, "tidak boleh lebih dari " + b.Max}
				}
			}
		}
		bersih[b.Kode] = v
	}
	if j.Kode == "jadwal_p1" {
		a, _ := new(big.Rat).SetString(bersih["bulan_mulai"])
		z, _ := new(big.Rat).SetString(bersih["bulan_selesai"])
		if a.Cmp(z) > 0 {
			return Jenis{}, nil, time.Time{}, ErrIsian{"Bulan selesai", "tidak boleh sebelum bulan mulai"}
		}
	}
	if j.Kode == "target_mutu" {
		if s := bersih["satuan"]; s != "persen" && s != "skor" {
			return Jenis{}, nil, time.Time{}, ErrIsian{"Satuan", "harus persen atau skor"}
		}
		if a := bersih["arah"]; a != "minimal" && a != "maksimal" {
			return Jenis{}, nil, time.Time{}, ErrIsian{"Arah", "harus minimal atau maksimal"}
		}
	}
	return j, bersih, time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
}

// Penyimpan menulis versi ke database.
type Penyimpan interface {
	Semua(ctx context.Context) ([]Versi, error)
	Simpan(ctx context.Context, v Versi) (int, error)
}

// Store menyimpan seluruh versi di memori (jumlahnya kecil), ditulis lebih dulu ke Penyimpan bila dipasang.
type Store struct {
	mu     sync.Mutex
	data   map[string][]Versi // kunci "jenis/kunci", urut versi
	simpan Penyimpan
	Now    func() time.Time
}

// NewStore membuat Store kosong.
func NewStore(now func() time.Time) *Store { return &Store{data: map[string][]Versi{}, Now: now} }

// PakaiPenyimpan memuat semua versi dari database dan menulis ke database berikutnya.
func (s *Store) PakaiPenyimpan(ctx context.Context, p Penyimpan) error {
	semua, err := p.Semua(ctx)
	if err != nil {
		return fmt.Errorf("muat konfigurasi: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.simpan, s.data = p, map[string][]Versi{}
	for _, v := range semua {
		k := v.Jenis + "/" + v.Kunci
		s.data[k] = append(s.data[k], v)
	}
	return nil
}

// Aktif mengembalikan versi yang berlaku pada tanggal (versi dengan tanggal mulai terakhir yang tidak melewati tanggal).
func (s *Store) Aktif(jenis, kunci string, tanggal time.Time) (Versi, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return aktif(s.data[jenis+"/"+kunci], tanggal)
}

func aktif(daftar []Versi, tanggal time.Time) (Versi, bool) {
	y, m, d := tanggal.Date()
	hari := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	var out Versi
	ada := false
	for _, v := range daftar {
		if v.BerlakuMulai.After(hari) {
			continue
		}
		if !ada || v.BerlakuMulai.After(out.BerlakuMulai) || (v.BerlakuMulai.Equal(out.BerlakuMulai) && v.Nomor > out.Nomor) {
			out, ada = v, true
		}
	}
	return out, ada
}

// Riwayat mengembalikan seluruh versi satu kunci (terlama dulu).
func (s *Store) Riwayat(jenis, kunci string) []Versi {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Versi(nil), s.data[jenis+"/"+kunci]...)
}

// Baris adalah satu kunci beserta versi yang berlaku sekarang dan jumlah versinya.
type Baris struct {
	Jenis, Kunci string
	Aktif        Versi
	AdaAktif     bool
	Jumlah       int
	Terakhir     Versi
}

// Daftar mengembalikan semua kunci suatu jenis (urut kode) dengan versi yang berlaku pada tanggal.
func (s *Store) Daftar(jenis string, tanggal time.Time) []Baris {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Baris
	for k, v := range s.data {
		if !strings.HasPrefix(k, jenis+"/") || len(v) == 0 {
			continue
		}
		b := Baris{Jenis: jenis, Kunci: strings.TrimPrefix(k, jenis+"/"), Jumlah: len(v), Terakhir: v[len(v)-1]}
		b.Aktif, b.AdaAktif = aktif(v, tanggal)
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kunci < out[j].Kunci })
	return out
}

// Tambah menambah versi baru setelah isian diperiksa. Tanggal mulai harus setelah tanggal mulai versi sebelumnya, dan nilai
// harus berbeda dari versi terakhir.
func (s *Store) Tambah(ctx context.Context, m Masukan) (Versi, error) {
	j, nilai, mulai, err := Normalisasi(m)
	if err != nil {
		return Versi{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := j.Kode + "/" + m.Kunci
	lama := s.data[k]
	if n := len(lama); n > 0 {
		akhir := lama[n-1]
		if !mulai.After(akhir.BerlakuMulai) {
			return Versi{}, ErrTanggalLalu
		}
		if samaNilai(akhir.Nilai, nilai) {
			return Versi{}, ErrSamaDenganAktif
		}
	}
	v := Versi{Jenis: j.Kode, Kunci: m.Kunci, Nomor: len(lama) + 1, BerlakuMulai: mulai, Nilai: nilai, Alasan: strings.TrimSpace(m.Alasan), Oleh: m.Oleh, Dibuat: s.Now().Truncate(time.Microsecond)}
	if s.simpan != nil {
		no, err := s.simpan.Simpan(ctx, v)
		if err != nil {
			return Versi{}, fmt.Errorf("simpan konfigurasi: %w", err)
		}
		v.Nomor = no
	}
	s.data[k] = append(s.data[k], v)
	return v, nil
}

func samaNilai(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// Postgres menyimpan konfigurasi di PostgreSQL.
type Postgres struct{ Pool *pgxpool.Pool }

// Semua memuat seluruh versi.
func (pg *Postgres) Semua(ctx context.Context) ([]Versi, error) {
	rows, err := kueri.New(pg.Pool).SemuaKonfigurasi(ctx)
	if err != nil {
		return nil, fmt.Errorf("muat konfigurasi: %w", err)
	}
	out := make([]Versi, 0, len(rows))
	for _, r := range rows {
		v := Versi{Jenis: r.Jenis, Kunci: r.Kunci, Nomor: int(r.Versi), BerlakuMulai: r.BerlakuMulai, Alasan: r.Alasan, Oleh: r.DibuatOleh, Dibuat: r.DibuatAt}
		if err := json.Unmarshal(r.Nilai, &v.Nilai); err != nil {
			return nil, fmt.Errorf("baca nilai %s/%s v%d: %w", r.Jenis, r.Kunci, r.Versi, err)
		}
		out = append(out, v)
	}
	return out, nil
}

// Simpan menambah versi dan mengembalikan nomor versi dari database. Bentrok kunci utama menjadi ErrBentrok.
func (pg *Postgres) Simpan(ctx context.Context, v Versi) (int, error) {
	b, err := json.Marshal(v.Nilai)
	if err != nil {
		return 0, fmt.Errorf("kodekan nilai: %w", err)
	}
	no, err := kueri.New(pg.Pool).SimpanKonfigurasi(ctx, kueri.SimpanKonfigurasiParams{Jenis: v.Jenis, Kunci: v.Kunci, BerlakuMulai: v.BerlakuMulai, Nilai: b, Alasan: v.Alasan, DibuatOleh: v.Oleh})
	if err != nil {
		if strings.Contains(err.Error(), "23505") || strings.Contains(err.Error(), "duplicate key") {
			return 0, ErrBentrok
		}
		return 0, fmt.Errorf("simpan konfigurasi: %w", err)
	}
	return int(no), nil
}

// IsiBawaan menambahkan nilai bawaan yang tertulis eksplisit di PRD dan AGENTS (sama dengan seed migrasi) untuk mode tanpa
// database. Kunci yang sudah ada dilewati.
func (s *Store) IsiBawaan(ctx context.Context) error {
	for _, m := range []Masukan{
		{Jenis: "sasaran", Kunci: "persen_bumil_risti", BerlakuMulai: "2026-01-01", Nilai: map[string]string{"nilai": "20", "satuan": "persen"},
			Alasan: "PRD 4.D.6: Sasaran Bumil Risti = 20% x Sasaran Bumil", Oleh: "seed"},
		{Jenis: "jadwal_p1", Kunci: "siklus_p1", BerlakuMulai: "2026-01-01", Nilai: map[string]string{"bulan_mulai": "7", "bulan_selesai": "8"},
			Alasan: "AGENTS 8.1: pengingat siklus P1 default Juli sampai Agustus", Oleh: "seed"},
	} {
		if len(s.Riwayat(m.Jenis, m.Kunci)) > 0 {
			continue
		}
		if _, err := s.Tambah(ctx, m); err != nil {
			return fmt.Errorf("isi bawaan %s/%s: %w", m.Jenis, m.Kunci, err)
		}
	}
	for _, t := range DaftarTargetAwal {
		m := t.Masukan()
		if len(s.Riwayat(m.Jenis, m.Kunci)) > 0 {
			continue
		}
		if _, err := s.Tambah(ctx, m); err != nil {
			return fmt.Errorf("isi bawaan %s/%s: %w", m.Jenis, m.Kunci, err)
		}
	}
	return nil
}
