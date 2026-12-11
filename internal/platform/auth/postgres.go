package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PgUsers membaca akun dan penugasan peran aktif (revoked_at kosong) dari tabel users dan user_roles.
type PgUsers struct {
	Pool *pgxpool.Pool
}

// Cari mencari akun menurut nama pengguna (tidak peka huruf besar).
func (p *PgUsers) Cari(username string) (User, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var u User
	var status string
	err := p.Pool.QueryRow(ctx,
		`SELECT id::text, username, nama_lengkap, password_hash, status, wajib_ganti_sandi, totp_secret IS NOT NULL
		   FROM users WHERE lower(username) = lower($1)`,
		strings.TrimSpace(username)).Scan(&u.ID, &u.Username, &u.Nama, &u.PasswordHash, &status, &u.WajibGantiSandi, &u.PunyaTOTP)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, fmt.Errorf("baca akun: %w", err)
	}
	u.Aktif = status == "active"
	rows, err := p.Pool.Query(ctx,
		`SELECT role_kode, coalesce(facility_id, '') FROM user_roles
		  WHERE user_id = $1::uuid AND revoked_at IS NULL ORDER BY id`, u.ID)
	if err != nil {
		return User{}, false, fmt.Errorf("baca peran: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var pg Penugasan
		if err := rows.Scan(&pg.Peran, &pg.FacilityID); err != nil {
			return User{}, false, fmt.Errorf("baca peran: %w", err)
		}
		u.Penugasan = append(u.Penugasan, pg)
	}
	if err := rows.Err(); err != nil {
		return User{}, false, fmt.Errorf("baca peran: %w", err)
	}
	return u, true, nil
}

// akunSistem adalah pemberi peran untuk akun contoh. Statusnya nonaktif dan hash-nya tidak valid, jadi tidak bisa masuk.
const akunSistem = "sistem.contoh"

// SalinAkunContoh menyalin akun contoh ke database (HANYA lingkungan uji). Setiap peran Puskesmas ditugaskan di semua
// Puskesmas karena pada prototipe Puskesmas dipilih saat masuk. Aman dijalankan berulang: kata sandi dan status
// diperbarui, penugasan yang sudah ada tidak digandakan.
func SalinAkunContoh(ctx context.Context, pool *pgxpool.Pool, users []User) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("salin akun contoh: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var sistem string
	err = tx.QueryRow(ctx, `
		INSERT INTO users (username, nama_lengkap, password_hash, status) VALUES ($1, 'Sistem (akun contoh)', '!', 'inactive')
		ON CONFLICT ((lower(username))) DO UPDATE SET updated_at = now()
		RETURNING id::text`, akunSistem).Scan(&sistem)
	if err != nil {
		return fmt.Errorf("akun sistem: %w", err)
	}
	for _, u := range users {
		status := "inactive"
		if u.Aktif {
			status = "active"
		}
		var id string
		err := tx.QueryRow(ctx, `
			INSERT INTO users (username, nama_lengkap, password_hash, status) VALUES ($1, $2, $3, $4)
			ON CONFLICT ((lower(username))) DO UPDATE
			   SET nama_lengkap = EXCLUDED.nama_lengkap, password_hash = EXCLUDED.password_hash,
			       status = EXCLUDED.status, updated_at = now()
			RETURNING id::text`, u.Username, u.Nama, u.PasswordHash, status).Scan(&id)
		if err != nil {
			return fmt.Errorf("akun %s: %w", u.Username, err)
		}
		for _, pg := range u.Penugasan {
			_, err := tx.Exec(ctx, `
				INSERT INTO user_roles (user_id, role_kode, facility_id, assigned_by)
				SELECT $1::uuid, $2, f.id, $3::uuid FROM facilities f
				 WHERE f.jenis = 'PUSKESMAS' AND f.id <> 'pkm-uji'
				ON CONFLICT (user_id, role_kode, COALESCE(facility_id, '')) WHERE revoked_at IS NULL DO NOTHING`,
				id, pg.Peran, sistem)
			if err != nil {
				return fmt.Errorf("peran %s untuk %s: %w", pg.Peran, u.Username, err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("salin akun contoh: %w", err)
	}
	return nil
}

// SimpanSandi menyimpan kata sandi baru dan mencabut kewajiban ganti sandi.
func (p *PgUsers) SimpanSandi(userID, hash string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tag, err := p.Pool.Exec(ctx, `UPDATE users SET password_hash = $1, wajib_ganti_sandi = false, updated_at = now() WHERE id = $2::uuid`, hash, userID)
	if err != nil {
		return fmt.Errorf("simpan kata sandi: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errors.New("akun tidak ditemukan")
	}
	return nil
}

// RahasiaTOTP membaca rahasia TOTP terenkripsi.
func (p *PgUsers) RahasiaTOTP(userID string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var b []byte
	if err := p.Pool.QueryRow(ctx, `SELECT totp_secret FROM users WHERE id = $1::uuid AND totp_secret IS NOT NULL`, userID).Scan(&b); err != nil {
		return nil, fmt.Errorf("baca rahasia TOTP: %w", err)
	}
	return b, nil
}

// SimpanTOTP menyimpan rahasia terenkripsi dan mengganti seluruh kode pemulihan lama.
func (p *PgUsers) SimpanTOTP(userID string, rahasia []byte, hashPemulihan []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, err := p.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("simpan TOTP: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE users SET totp_secret = $1, updated_at = now() WHERE id = $2::uuid`, rahasia, userID); err != nil {
		return fmt.Errorf("simpan TOTP: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM user_recovery_codes WHERE user_id = $1::uuid`, userID); err != nil {
		return fmt.Errorf("hapus kode pemulihan lama: %w", err)
	}
	for _, h := range hashPemulihan {
		if _, err := tx.Exec(ctx, `INSERT INTO user_recovery_codes (user_id, code_hash) VALUES ($1::uuid, $2)`, userID, h); err != nil {
			return fmt.Errorf("simpan kode pemulihan: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("simpan TOTP: %w", err)
	}
	return nil
}

// PakaiKodePemulihan menandai satu kode pemulihan yang cocok sebagai terpakai.
func (p *PgUsers) PakaiKodePemulihan(userID string, cocok func(hash string) bool) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := p.Pool.Query(ctx, `SELECT id, code_hash FROM user_recovery_codes WHERE user_id = $1::uuid AND used_at IS NULL`, userID)
	if err != nil {
		return false, fmt.Errorf("baca kode pemulihan: %w", err)
	}
	var id int64
	ketemu := false
	for rows.Next() {
		var x int64
		var h string
		if err := rows.Scan(&x, &h); err != nil {
			rows.Close()
			return false, fmt.Errorf("baca kode pemulihan: %w", err)
		}
		if !ketemu && cocok(h) {
			id, ketemu = x, true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("baca kode pemulihan: %w", err)
	}
	if !ketemu {
		return false, nil
	}
	tag, err := p.Pool.Exec(ctx, `UPDATE user_recovery_codes SET used_at = now() WHERE id = $1 AND used_at IS NULL`, id)
	if err != nil {
		return false, fmt.Errorf("pakai kode pemulihan: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}
