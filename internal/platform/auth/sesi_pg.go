package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PenyimpanSesi menyimpan sesi secara permanen. idHash adalah SHA-256 token; token asli tidak pernah disimpan.
type PenyimpanSesi interface {
	SimpanSesi(ctx context.Context, idHash string, s Session) error
	MuatSesi(ctx context.Context, idHash string) (Session, bool, error)
	// SentuhSesi memperbarui waktu aktif; false bila baris sudah tidak ada (dicabut dari tempat lain).
	SentuhSesi(ctx context.Context, idHash string, t time.Time) (bool, error)
	HapusSesi(ctx context.Context, idHash string) error
	HapusSesiAkun(ctx context.Context, userID string) error
	HapusKedaluwarsa(ctx context.Context, sebelum time.Time) error
}

func hashToken(id string) string {
	h := sha256.Sum256([]byte(id))
	return hex.EncodeToString(h[:])
}

// PgSesi menyimpan sesi di tabel sesi.
type PgSesi struct {
	Pool *pgxpool.Pool
}

// SimpanSesi menyisipkan atau memperbarui sesi. Token tidak ikut disimpan di data.
func (p *PgSesi) SimpanSesi(ctx context.Context, idHash string, s Session) error {
	s.ID = ""
	b, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("kodekan sesi: %w", err)
	}
	_, err = p.Pool.Exec(ctx, `
		INSERT INTO sesi (id_hash, user_id, data, dibuat, terakhir) VALUES ($1, $2::uuid, $3, $4, $5)
		ON CONFLICT (id_hash) DO UPDATE SET data = EXCLUDED.data, terakhir = EXCLUDED.terakhir`,
		idHash, s.UserID, b, s.Dibuat, s.Terakhir)
	if err != nil {
		return fmt.Errorf("simpan sesi: %w", err)
	}
	return nil
}

// MuatSesi membaca sesi; akun yang sudah nonaktif dianggap tidak punya sesi.
func (p *PgSesi) MuatSesi(ctx context.Context, idHash string) (Session, bool, error) {
	var b []byte
	var terakhir time.Time
	err := p.Pool.QueryRow(ctx, `SELECT s.data, s.terakhir FROM sesi s JOIN users u ON u.id = s.user_id
		WHERE s.id_hash = $1 AND u.status = 'active'`, idHash).Scan(&b, &terakhir)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, fmt.Errorf("muat sesi: %w", err)
	}
	var s Session
	if err := json.Unmarshal(b, &s); err != nil {
		return Session{}, false, fmt.Errorf("baca sesi: %w", err)
	}
	s.Terakhir = terakhir
	return s, true, nil
}

// SentuhSesi memperbarui waktu aktif sesi milik akun yang masih aktif.
func (p *PgSesi) SentuhSesi(ctx context.Context, idHash string, t time.Time) (bool, error) {
	tag, err := p.Pool.Exec(ctx, `UPDATE sesi SET terakhir = $2 WHERE id_hash = $1
		AND EXISTS (SELECT 1 FROM users u WHERE u.id = sesi.user_id AND u.status = 'active')`, idHash, t)
	if err != nil {
		return false, fmt.Errorf("sentuh sesi: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// HapusSesi menghapus satu sesi (keluar).
func (p *PgSesi) HapusSesi(ctx context.Context, idHash string) error {
	if _, err := p.Pool.Exec(ctx, `DELETE FROM sesi WHERE id_hash = $1`, idHash); err != nil {
		return fmt.Errorf("hapus sesi: %w", err)
	}
	return nil
}

// HapusSesiAkun mengakhiri semua sesi satu akun (dilepas, dinonaktifkan, atau sandinya direset).
func (p *PgSesi) HapusSesiAkun(ctx context.Context, userID string) error {
	if _, err := p.Pool.Exec(ctx, `DELETE FROM sesi WHERE user_id = $1::uuid`, userID); err != nil {
		return fmt.Errorf("hapus sesi akun: %w", err)
	}
	return nil
}

// HapusKedaluwarsa menghapus sesi yang diam sejak sebelum waktu tertentu.
func (p *PgSesi) HapusKedaluwarsa(ctx context.Context, sebelum time.Time) error {
	if _, err := p.Pool.Exec(ctx, `DELETE FROM sesi WHERE terakhir < $1`, sebelum); err != nil {
		return fmt.Errorf("hapus sesi kedaluwarsa: %w", err)
	}
	return nil
}
