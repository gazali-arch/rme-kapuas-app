package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// akunSistemIT adalah pemberi peran untuk akun yang dibuat Tim IT lewat perintah `akun`. Nonaktif, tidak bisa masuk.
const akunSistemIT = "sistem.it"

var reUsername = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,39}$`)

// ErrAkunTidakAda dikembalikan bila nama pengguna tidak ditemukan.
var ErrAkunTidakAda = errors.New("akun tidak ditemukan")

// SandiSementara membuat kata sandi acak 12 karakter tanpa huruf yang mudah tertukar (0/O, 1/l/I).
func SandiSementara() (string, error) {
	const huruf = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 12)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(huruf))))
		if err != nil {
			return "", fmt.Errorf("sandi acak: %w", err)
		}
		b[i] = huruf[n.Int64()]
	}
	return string(b), nil
}

func idSistemIT(ctx context.Context, tx pgx.Tx) (string, error) {
	id, err := kueri.New(tx).UpsertAkunSistem(ctx, kueri.UpsertAkunSistemParams{Username: akunSistemIT, NamaLengkap: "Sistem (Tim IT Dinkes)"})
	if err != nil {
		return "", fmt.Errorf("akun sistem: %w", err)
	}
	return id, nil
}

// ErrPuskesmasWajib dikembalikan bila peran tingkat Puskesmas ditugaskan tanpa Puskesmas. Penugasan tanpa Puskesmas
// dibaca BolehUnit sebagai lingkup kabupaten, sehingga akun boleh bekerja di semua Puskesmas.
var ErrPuskesmasWajib = errors.New("peran tingkat Puskesmas wajib disertai Puskesmas (mis. -puskesmas pkm-mantangai); tanpa itu akun dianggap tingkat kabupaten dan dapat membuka semua Puskesmas")

// peranKabupaten adalah peran yang memang tingkat kabupaten dan boleh ditugaskan tanpa Puskesmas.
var peranKabupaten = []string{"gfk", "dinkes_bidang", "superadmin_it"}

// ValidasiPenugasan menolak peran tingkat Puskesmas (semua peran selain peranKabupaten) tanpa Puskesmas.
// Kode peran yang tidak dikenal tidak ditolak di sini; basis data menolaknya lewat kunci asing.
func ValidasiPenugasan(peran, facilityID string) error {
	if strings.TrimSpace(facilityID) != "" || slices.Contains(peranKabupaten, peran) {
		return nil
	}
	return ErrPuskesmasWajib
}

// BuatAkun membuat akun petugas baru dengan satu peran pada satu Puskesmas (facilityID boleh kosong untuk peran
// tingkat kabupaten). Kata sandi disimpan sebagai hash.
func BuatAkun(ctx context.Context, pool *pgxpool.Pool, h Hasher, username, nama, sandi, peran, facilityID string) error {
	username = strings.ToLower(strings.TrimSpace(username))
	if !reUsername.MatchString(username) {
		return errors.New("nama pengguna 3–40 karakter: huruf kecil, angka, titik, garis bawah, atau tanda hubung")
	}
	if strings.TrimSpace(nama) == "" {
		return errors.New("nama lengkap wajib diisi")
	}
	if len(sandi) < 10 {
		return errors.New("kata sandi minimal 10 karakter")
	}
	if err := ValidasiPenugasan(peran, facilityID); err != nil {
		return err
	}
	hash, err := h.Hash(sandi)
	if err != nil {
		return fmt.Errorf("hash kata sandi: %w", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("buat akun: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	sistem, err := idSistemIT(ctx, tx)
	if err != nil {
		return err
	}
	id, err := kueri.New(tx).BuatAkunBaru(ctx, kueri.BuatAkunBaruParams{Username: username, NamaLengkap: strings.TrimSpace(nama), PasswordHash: hash})
	if err != nil {
		return fmt.Errorf("buat akun %s (mungkin sudah ada): %w", username, err)
	}
	if err := tambahPeran(ctx, tx, id, peran, facilityID, sistem); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("buat akun: %w", err)
	}
	return nil
}

func tambahPeran(ctx context.Context, tx pgx.Tx, userID, peran, facilityID, oleh string) error {
	if err := ValidasiPenugasan(peran, facilityID); err != nil {
		return err
	}
	var fac *string
	if facilityID != "" {
		fac = &facilityID
	}
	err := kueri.New(tx).TugaskanPeran(ctx, kueri.TugaskanPeranParams{UserID: userID, RoleKode: peran, FacilityID: fac, AssignedBy: oleh})
	if err != nil {
		return fmt.Errorf("tugaskan peran %s di %q (periksa kode peran dan Puskesmas): %w", peran, facilityID, err)
	}
	return nil
}

func idAkun(ctx context.Context, tx pgx.Tx, username string) (string, error) {
	id, err := kueri.New(tx).IDAkunBukanSistem(ctx, kueri.IDAkunBukanSistemParams{Username: strings.TrimSpace(username), Sistem: akunSistemIT})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrAkunTidakAda
	}
	if err != nil {
		return "", fmt.Errorf("cari akun: %w", err)
	}
	return id, nil
}

// TambahPeran menugaskan peran tambahan kepada akun yang sudah ada.
func TambahPeran(ctx context.Context, pool *pgxpool.Pool, username, peran, facilityID string) error {
	if err := ValidasiPenugasan(peran, facilityID); err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("tambah peran: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := idAkun(ctx, tx, username)
	if err != nil {
		return err
	}
	sistem, err := idSistemIT(ctx, tx)
	if err != nil {
		return err
	}
	if err := tambahPeran(ctx, tx, id, peran, facilityID, sistem); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("tambah peran: %w", err)
	}
	// Penugasan disalin ke sesi saat masuk; akhiri sesi aktif agar peran baru berlaku dari sesi baru.
	return akhiriSesiPenugasan(ctx, pool, username, "peran bertambah")
}

// Nonaktifkan menonaktifkan akun (pegawai mutasi). Akun tidak dihapus.
func Nonaktifkan(ctx context.Context, pool *pgxpool.Pool, username string) error {
	n, err := kueri.New(pool).NonaktifkanAkun(ctx, kueri.NonaktifkanAkunParams{Username: strings.TrimSpace(username), Sistem: akunSistemIT})
	if err != nil {
		return fmt.Errorf("nonaktifkan: %w", err)
	}
	if n == 0 {
		return ErrAkunTidakAda
	}
	return hapusSesiNama(ctx, pool, username)
}

// GantiSandi mengganti kata sandi akun (mis. saat petugas lupa sandi).
func GantiSandi(ctx context.Context, pool *pgxpool.Pool, h Hasher, username, sandi string) error {
	if len(sandi) < 10 {
		return errors.New("kata sandi minimal 10 karakter")
	}
	hash, err := h.Hash(sandi)
	if err != nil {
		return fmt.Errorf("hash kata sandi: %w", err)
	}
	n, err := kueri.New(pool).ResetSandiAkun(ctx, kueri.ResetSandiAkunParams{PasswordHash: hash, Username: strings.TrimSpace(username), Sistem: akunSistemIT})
	if err != nil {
		return fmt.Errorf("ganti sandi: %w", err)
	}
	if n == 0 {
		return ErrAkunTidakAda
	}
	return hapusSesiNama(ctx, pool, username)
}

// ResetTOTP mencabut aplikasi autentikator akun (mis. HP hilang). Saat masuk berikutnya petugas memasang ulang.
func ResetTOTP(ctx context.Context, pool *pgxpool.Pool, username string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("reset TOTP: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := idAkun(ctx, tx, username)
	if err != nil {
		return err
	}
	q := kueri.New(tx)
	if err := q.CabutRahasiaTOTP(ctx, id); err != nil {
		return fmt.Errorf("reset TOTP: %w", err)
	}
	if err := q.HapusKodePemulihan(ctx, id); err != nil {
		return fmt.Errorf("reset TOTP: %w", err)
	}
	// Kode pasang aktif lama dicabut dalam transaksi yang sama. Bila penerbitan kode baru gagal sesudah reset, tidak
	// ada kode lama yang masih berlaku untuk akun yang autentikatornya baru dicabut.
	if err := q.CabutKodePasangAktif(ctx, kueri.CabutKodePasangAktifParams{Sekarang: time.Now(), UserID: id}); err != nil {
		return fmt.Errorf("reset TOTP: cabut kode pasang lama: %w", err)
	}
	if err := q.HapusSesiPengguna(ctx, id); err != nil {
		return fmt.Errorf("reset TOTP: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("reset TOTP: %w", err)
	}
	return nil
}

// PunyaTOTP melaporkan apakah akun sudah punya rahasia TOTP aktif. Hanya membaca; rahasia tidak dibaca keluar.
func PunyaTOTP(ctx context.Context, pool *pgxpool.Pool, username string) (bool, error) {
	var punya bool
	err := pool.QueryRow(ctx, `SELECT (totp_secret IS NOT NULL) FROM users WHERE lower(username) = lower($1)`, strings.TrimSpace(username)).Scan(&punya)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrAkunTidakAda
	}
	if err != nil {
		return false, fmt.Errorf("periksa TOTP: %w", err)
	}
	return punya, nil
}

// TerbitkanKodePasang menerbitkan kode pasang TOTP baru untuk akun dan mencabut kode aktif sebelumnya dalam satu
// transaksi. Kode mentah dikembalikan sekali untuk dicetak ke terminal; hanya hash-nya yang disimpan. sekarang
// disuntik agar kedaluwarsa dapat diuji. oleh mencatat penerbit (bukan rahasia).
func TerbitkanKodePasang(ctx context.Context, pool *pgxpool.Pool, h Hasher, k *Kunci, username, oleh string, sekarang time.Time) (kode string, kedaluwarsa time.Time, err error) {
	if k == nil {
		return "", time.Time{}, errors.New("kunci TOTP tidak tersedia (isi APP_TOTP_KEY)")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("terbitkan kode pasang: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := idAkun(ctx, tx, username)
	if err != nil {
		return "", time.Time{}, err
	}
	kode, err = KodePasangAcak()
	if err != nil {
		return "", time.Time{}, err
	}
	hash, err := HashKodePasang(h, k, id, kode)
	if err != nil {
		return "", time.Time{}, err
	}
	kedaluwarsa = sekarang.Add(MasaBerlakuKodePasang)
	q := kueri.New(tx)
	if err := q.CabutKodePasangAktif(ctx, kueri.CabutKodePasangAktifParams{Sekarang: sekarang, UserID: id}); err != nil {
		return "", time.Time{}, fmt.Errorf("cabut kode pasang lama: %w", err)
	}
	err = q.TambahKodePasang(ctx, kueri.TambahKodePasangParams{UserID: id, KodeHash: hash, DibuatAt: sekarang, KedaluwarsaAt: kedaluwarsa, DiterbitkanOleh: oleh})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("simpan kode pasang: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", time.Time{}, fmt.Errorf("terbitkan kode pasang: %w", err)
	}
	return kode, kedaluwarsa, nil
}

// hapusSesiNama mengakhiri semua sesi akun di database; server yang sedang berjalan menyadarinya dalam SelaSentuh.
func hapusSesiNama(ctx context.Context, pool *pgxpool.Pool, username string) error {
	if err := kueri.New(pool).HapusSesiNama(ctx, strings.TrimSpace(username)); err != nil {
		return fmt.Errorf("akhiri sesi: %w", err)
	}
	return nil
}

// BidangDinkes adalah ruang lingkup bidang petugas Dinkes (menentukan berkas Brankas Arsip yang dapat dibuka).
var BidangDinkes = []string{"kepegawaian", "perencanaan", "logistik", "admin"}

// ErrBidang menandai ruang lingkup bidang yang tidak dikenal.
var ErrBidang = errors.New("bidang tidak dikenal; pilih kepegawaian, perencanaan, logistik, atau admin (kosongkan untuk mencabut)")

// TetapkanBidang menetapkan ruang lingkup bidang pada peran dinkes_bidang akun. Bidang kosong mencabutnya (tanpa akses
// Brankas Arsip). Hanya Tim IT lewat perintah akun; Admin Puskesmas tidak dapat melakukannya.
func TetapkanBidang(ctx context.Context, pool *pgxpool.Pool, username, bidang string) error {
	if bidang != "" && !slices.Contains(BidangDinkes, bidang) {
		return ErrBidang
	}
	n, err := kueri.New(pool).TetapkanBidangDinkes(ctx, kueri.TetapkanBidangDinkesParams{Bidang: bidang, Username: strings.TrimSpace(username), Sistem: akunSistemIT})
	if err != nil {
		return fmt.Errorf("tetapkan bidang: %w", err)
	}
	if n == 0 {
		return ErrAkunTidakAda
	}
	// Bidang disalin ke sesi saat masuk; tanpa ini bidang lama berlaku sampai sesi habis.
	return akhiriSesiPenugasan(ctx, pool, username, "bidang berubah")
}

// akhiriSesiPenugasan mengakhiri semua sesi akun (hapusSesiNama: tabel sesi di database, sehingga server yang
// berjalan menolak sesi itu paling lama dalam SelaSentuh) dan mencatat jejak audit. Gagal mencatat jejak tidak
// membatalkan pencabutan.
func akhiriSesiPenugasan(ctx context.Context, pool *pgxpool.Pool, username, sebab string) error {
	if err := hapusSesiNama(ctx, pool, username); err != nil {
		return err
	}
	e := audit.Entri{Peran: "superadmin_it", Aksi: "REVOKE sesi akun (" + sebab + ")", Target: strings.TrimSpace(username)}
	if err := (&audit.Postgres{Pool: pool}).Catat(ctx, e); err != nil {
		log.Printf("jejak audit pencabutan sesi tidak tercatat: %v", err)
	}
	return nil
}
