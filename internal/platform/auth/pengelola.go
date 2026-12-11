package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PeranBolehDitugaskanPuskesmas adalah peran yang boleh ditugaskan Admin Puskesmas di Puskesmasnya sendiri
// (AGENTS 3.6 Lapis 2). kapus dan admin_puskesmas ditetapkan lewat Dinkes; peran sensitif (gfk, dinkes_bidang,
// superadmin_it) hanya lewat Admin Dinkes dengan TOTP.
var PeranBolehDitugaskanPuskesmas = []string{
	"loket_kasir", "dokter", "dokter_gigi", "perawat", "bidan", "apoteker_unit", "lab_analyst",
	"pj_klaster", "koordinator_program", "nakes_pustu", "kader_posyandu",
}

func peranBoleh(peran string) bool {
	for _, p := range PeranBolehDitugaskanPuskesmas {
		if p == peran {
			return true
		}
	}
	return false
}

// Galat pengelolaan akun yang boleh ditampilkan ke Admin.
var (
	ErrPeranTidakBoleh = errors.New("peran ini tidak dapat ditugaskan dari Puskesmas; hubungi Tim IT Dinkes")
	ErrDiriSendiri     = errors.New("akun sendiri tidak dapat diubah dari sini")
	ErrAkunLuar        = errors.New("akun ini juga bertugas di Puskesmas lain; hubungi Tim IT Dinkes")
)

// AkunUnit adalah satu akun dengan peran aktifnya di satu Puskesmas.
type AkunUnit struct {
	ID, Username, Nama string
	Aktif, PunyaTOTP   bool
	WajibGantiSandi    bool
	Peran              []string // peran aktif di Puskesmas ini
	TempatLain         bool     // juga punya peran aktif di Puskesmas lain atau tingkat kabupaten
}

// Pengelola menjalankan pengelolaan akun oleh Admin Puskesmas. Setiap aksi tercatat di jejak.
type Pengelola struct {
	Pool   *pgxpool.Pool
	Hasher Hasher
	Audit  func(oleh audit.Pelaku, aksi, target string)
	// Sesi diakhiri untuk akun yang peran atau kata sandinya diubah. Boleh nil.
	Sesi *Sessions
}

func (p *Pengelola) akhiriSesi(userID string) {
	if p.Sesi != nil && userID != "" {
		p.Sesi.HapusAkun(userID)
	}
}

func (p *Pengelola) catat(oleh audit.Pelaku, aksi, target string) {
	if p.Audit != nil {
		p.Audit(oleh, aksi, target)
	}
}

// Daftar mengembalikan akun yang punya peran aktif di Puskesmas, urut nama.
func (p *Pengelola) Daftar(ctx context.Context, facilityID string) ([]AkunUnit, error) {
	rows, err := p.Pool.Query(ctx, `
		SELECT u.id::text, u.username, u.nama_lengkap, u.status = 'active', u.totp_secret IS NOT NULL, u.wajib_ganti_sandi,
		       coalesce(array_agg(r.role_kode ORDER BY r.role_kode) FILTER (WHERE r.facility_id = $1), '{}'),
		       bool_or(r.facility_id IS DISTINCT FROM $1)
		  FROM users u JOIN user_roles r ON r.user_id = u.id AND r.revoked_at IS NULL
		 WHERE u.id IN (SELECT user_id FROM user_roles WHERE facility_id = $1 AND revoked_at IS NULL)
		 GROUP BY u.id ORDER BY lower(u.nama_lengkap)`, facilityID)
	if err != nil {
		return nil, fmt.Errorf("daftar akun: %w", err)
	}
	defer rows.Close()
	var out []AkunUnit
	for rows.Next() {
		var a AkunUnit
		if err := rows.Scan(&a.ID, &a.Username, &a.Nama, &a.Aktif, &a.PunyaTOTP, &a.WajibGantiSandi, &a.Peran, &a.TempatLain); err != nil {
			return nil, fmt.Errorf("daftar akun: %w", err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("daftar akun: %w", err)
	}
	return out, nil
}

// akunDiUnit membaca akun sasaran beserta status penugasannya, dan menolak akun sendiri.
func akunDiUnit(ctx context.Context, tx pgx.Tx, oleh audit.Pelaku, username, facilityID string) (id string, diUnit, luar bool, err error) {
	err = tx.QueryRow(ctx, `
		SELECT u.id::text,
		       EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.revoked_at IS NULL AND r.facility_id = $2),
		       EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.revoked_at IS NULL AND r.facility_id IS DISTINCT FROM $2)
		  FROM users u WHERE lower(u.username) = lower($1) AND u.username NOT IN ($3, $4) FOR UPDATE OF u`,
		strings.TrimSpace(username), facilityID, akunSistemIT, akunSistem).Scan(&id, &diUnit, &luar)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, false, ErrAkunTidakAda
	}
	if err != nil {
		return "", false, false, fmt.Errorf("cari akun: %w", err)
	}
	if id == oleh.UserID {
		return "", false, false, ErrDiriSendiri
	}
	return id, diUnit, luar, nil
}

// Buat membuat akun baru dengan satu peran di Puskesmas Admin. Mengembalikan kata sandi sementara (tampil sekali).
func (p *Pengelola) Buat(ctx context.Context, oleh audit.Pelaku, facilityID, username, nama, peran string) (string, error) {
	if !peranBoleh(peran) {
		return "", ErrPeranTidakBoleh
	}
	sandi, err := SandiSementara()
	if err != nil {
		return "", err
	}
	username = strings.ToLower(strings.TrimSpace(username))
	if !reUsername.MatchString(username) {
		return "", errors.New("nama pengguna 3–40 karakter: huruf kecil, angka, titik, garis bawah, atau tanda hubung")
	}
	if strings.TrimSpace(nama) == "" {
		return "", errors.New("nama lengkap wajib diisi")
	}
	hash, err := p.Hasher.Hash(sandi)
	if err != nil {
		return "", fmt.Errorf("hash kata sandi: %w", err)
	}
	tx, err := p.Pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("buat akun: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var ada bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE lower(username) = lower($1))`, username).Scan(&ada); err != nil {
		return "", fmt.Errorf("buat akun: %w", err)
	}
	if ada {
		return "", errors.New("nama pengguna sudah dipakai; pilih nama lain")
	}
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO users (username, nama_lengkap, password_hash, wajib_ganti_sandi) VALUES ($1, $2, $3, true) RETURNING id::text`,
		username, strings.TrimSpace(nama), hash).Scan(&id); err != nil {
		return "", fmt.Errorf("buat akun: %w", err)
	}
	if err := tambahPeran(ctx, tx, id, peran, facilityID, oleh.UserID); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("buat akun: %w", err)
	}
	p.catat(oleh, "CREATE akun "+peran, username)
	return sandi, nil
}

// TugaskanPeran menambah peran di Puskesmas Admin kepada akun yang sudah ada (boleh akun dari Puskesmas lain,
// mis. dokter yang juga jaga di sini).
func (p *Pengelola) TugaskanPeran(ctx context.Context, oleh audit.Pelaku, facilityID, username, peran string) error {
	if !peranBoleh(peran) {
		return ErrPeranTidakBoleh
	}
	return p.tx(ctx, func(tx pgx.Tx) error {
		id, _, _, err := akunDiUnit(ctx, tx, oleh, username, facilityID)
		if err != nil {
			return err
		}
		var sudah bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_roles WHERE user_id = $1::uuid AND role_kode = $2 AND facility_id = $3 AND revoked_at IS NULL)`,
			id, peran, facilityID).Scan(&sudah); err != nil {
			return fmt.Errorf("tugaskan peran: %w", err)
		}
		if sudah {
			return errors.New("peran ini sudah dimiliki akun tersebut")
		}
		if err := tambahPeran(ctx, tx, id, peran, facilityID, oleh.UserID); err != nil {
			return err
		}
		p.catat(oleh, "ASSIGN peran "+peran, username)
		return nil
	})
}

// CabutPeran mencabut satu peran di Puskesmas Admin. Bila akun tidak punya peran aktif lagi di mana pun, akun
// dinonaktifkan (pegawai mutasi: nonaktif, tidak dihapus).
func (p *Pengelola) CabutPeran(ctx context.Context, oleh audit.Pelaku, facilityID, username, peran string) error {
	var sasaran string
	err := p.tx(ctx, func(tx pgx.Tx) error {
		id, diUnit, _, err := akunDiUnit(ctx, tx, oleh, username, facilityID)
		if err != nil {
			return err
		}
		if !diUnit {
			return ErrAkunTidakAda
		}
		sasaran = id
		tag, err := tx.Exec(ctx, `UPDATE user_roles SET revoked_at = now() WHERE user_id = $1::uuid AND role_kode = $2 AND facility_id = $3 AND revoked_at IS NULL`,
			id, peran, facilityID)
		if err != nil {
			return fmt.Errorf("cabut peran: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return errors.New("peran ini tidak dimiliki akun tersebut di Puskesmas ini")
		}
		if err := nonaktifBilaTanpaPeran(ctx, tx, id); err != nil {
			return err
		}
		p.catat(oleh, "REVOKE peran "+peran, username)
		return nil
	})
	if err != nil {
		return err
	}
	p.akhiriSesi(sasaran)
	return nil
}

// LepasDariUnit mencabut semua peran akun di Puskesmas Admin (pegawai mutasi atau berhenti).
func (p *Pengelola) LepasDariUnit(ctx context.Context, oleh audit.Pelaku, facilityID, username string) error {
	var sasaran string
	err := p.tx(ctx, func(tx pgx.Tx) error {
		id, diUnit, _, err := akunDiUnit(ctx, tx, oleh, username, facilityID)
		if err != nil {
			return err
		}
		if !diUnit {
			return ErrAkunTidakAda
		}
		sasaran = id
		if _, err := tx.Exec(ctx, `UPDATE user_roles SET revoked_at = now() WHERE user_id = $1::uuid AND facility_id = $2 AND revoked_at IS NULL`, id, facilityID); err != nil {
			return fmt.Errorf("lepas dari Puskesmas: %w", err)
		}
		if err := nonaktifBilaTanpaPeran(ctx, tx, id); err != nil {
			return err
		}
		p.catat(oleh, "DEACTIVATE akun di Puskesmas", username)
		return nil
	})
	if err != nil {
		return err
	}
	p.akhiriSesi(sasaran)
	return nil
}

// ResetSandi membuat kata sandi sementara baru (reset tatap muka oleh Admin, AGENTS 3.7). Hanya untuk akun yang
// semua perannya di Puskesmas ini; akun lintas Puskesmas lewat Tim IT.
func (p *Pengelola) ResetSandi(ctx context.Context, oleh audit.Pelaku, facilityID, username string) (string, error) {
	sandi, err := SandiSementara()
	if err != nil {
		return "", err
	}
	hash, err := p.Hasher.Hash(sandi)
	if err != nil {
		return "", fmt.Errorf("hash kata sandi: %w", err)
	}
	var sasaran string
	err = p.tx(ctx, func(tx pgx.Tx) error {
		id, diUnit, luar, err := akunDiUnit(ctx, tx, oleh, username, facilityID)
		if err != nil {
			return err
		}
		if !diUnit {
			return ErrAkunTidakAda
		}
		if luar {
			return ErrAkunLuar
		}
		sasaran = id
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $1, wajib_ganti_sandi = true, updated_at = now() WHERE id = $2::uuid`, hash, id); err != nil {
			return fmt.Errorf("reset sandi: %w", err)
		}
		p.catat(oleh, "RESET sandi", username)
		return nil
	})
	if err != nil {
		return "", err
	}
	p.akhiriSesi(sasaran)
	return sandi, nil
}

func nonaktifBilaTanpaPeran(ctx context.Context, tx pgx.Tx, userID string) error {
	_, err := tx.Exec(ctx, `UPDATE users SET status = 'inactive', updated_at = now() WHERE id = $1::uuid
		AND NOT EXISTS (SELECT 1 FROM user_roles WHERE user_id = $1::uuid AND revoked_at IS NULL)`, userID)
	if err != nil {
		return fmt.Errorf("nonaktifkan akun: %w", err)
	}
	return nil
}

func (p *Pengelola) tx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := p.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("transaksi: %w", err)
	}
	return nil
}

// NamaPeran mengembalikan nama peran dari katalog untuk tampilan, urut sesuai PeranBolehDitugaskanPuskesmas.
func NamaPeran(ctx context.Context, pool *pgxpool.Pool) (map[string]string, error) {
	rows, err := pool.Query(ctx, `SELECT kode, nama FROM roles`)
	if err != nil {
		return nil, fmt.Errorf("katalog peran: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, n string
		if err := rows.Scan(&k, &n); err != nil {
			return nil, fmt.Errorf("katalog peran: %w", err)
		}
		out[k] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("katalog peran: %w", err)
	}
	return out, nil
}
