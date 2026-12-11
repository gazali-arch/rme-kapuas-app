package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"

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
	var id string
	err := tx.QueryRow(ctx, `
		INSERT INTO users (username, nama_lengkap, password_hash, status) VALUES ($1, 'Sistem (Tim IT Dinkes)', '!', 'inactive')
		ON CONFLICT ((lower(username))) DO UPDATE SET updated_at = now()
		RETURNING id::text`, akunSistemIT).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("akun sistem: %w", err)
	}
	return id, nil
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
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO users (username, nama_lengkap, password_hash, wajib_ganti_sandi) VALUES ($1, $2, $3, true) RETURNING id::text`,
		username, strings.TrimSpace(nama), hash).Scan(&id)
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
	var fac *string
	if facilityID != "" {
		fac = &facilityID
	}
	_, err := tx.Exec(ctx, `INSERT INTO user_roles (user_id, role_kode, facility_id, assigned_by) VALUES ($1::uuid, $2, $3, $4::uuid)`,
		userID, peran, fac, oleh)
	if err != nil {
		return fmt.Errorf("tugaskan peran %s di %q (periksa kode peran dan Puskesmas): %w", peran, facilityID, err)
	}
	return nil
}

func idAkun(ctx context.Context, tx pgx.Tx, username string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM users WHERE lower(username) = lower($1) AND username <> $2`,
		strings.TrimSpace(username), akunSistemIT).Scan(&id)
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
	return nil
}

// Nonaktifkan menonaktifkan akun (pegawai mutasi). Akun tidak dihapus.
func Nonaktifkan(ctx context.Context, pool *pgxpool.Pool, username string) error {
	tag, err := pool.Exec(ctx, `UPDATE users SET status = 'inactive', updated_at = now() WHERE lower(username) = lower($1) AND username <> $2`,
		strings.TrimSpace(username), akunSistemIT)
	if err != nil {
		return fmt.Errorf("nonaktifkan: %w", err)
	}
	if tag.RowsAffected() == 0 {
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
	tag, err := pool.Exec(ctx, `UPDATE users SET password_hash = $1, wajib_ganti_sandi = true, updated_at = now() WHERE lower(username) = lower($2) AND username <> $3`,
		hash, strings.TrimSpace(username), akunSistemIT)
	if err != nil {
		return fmt.Errorf("ganti sandi: %w", err)
	}
	if tag.RowsAffected() == 0 {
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
	if _, err := tx.Exec(ctx, `UPDATE users SET totp_secret = NULL, updated_at = now() WHERE id = $1::uuid`, id); err != nil {
		return fmt.Errorf("reset TOTP: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM user_recovery_codes WHERE user_id = $1::uuid`, id); err != nil {
		return fmt.Errorf("reset TOTP: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sesi WHERE user_id = $1::uuid`, id); err != nil {
		return fmt.Errorf("reset TOTP: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("reset TOTP: %w", err)
	}
	return nil
}

// hapusSesiNama mengakhiri semua sesi akun di database; server yang sedang berjalan menyadarinya dalam SelaSentuh.
func hapusSesiNama(ctx context.Context, pool *pgxpool.Pool, username string) error {
	if _, err := pool.Exec(ctx, `DELETE FROM sesi WHERE user_id = (SELECT id FROM users WHERE lower(username) = lower($1))`, strings.TrimSpace(username)); err != nil {
		return fmt.Errorf("akhiri sesi: %w", err)
	}
	return nil
}
