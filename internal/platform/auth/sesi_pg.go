package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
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
	if err := kueri.New(p.Pool).SimpanSesi(ctx, kueri.SimpanSesiParams{IDHash: idHash, UserID: s.UserID, Data: b, Dibuat: s.Dibuat, Terakhir: s.Terakhir}); err != nil {
		return fmt.Errorf("simpan sesi: %w", err)
	}
	return nil
}

// MuatSesi membaca sesi; akun yang sudah nonaktif dianggap tidak punya sesi.
func (p *PgSesi) MuatSesi(ctx context.Context, idHash string) (Session, bool, error) {
	r, err := kueri.New(p.Pool).MuatSesi(ctx, idHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, fmt.Errorf("muat sesi: %w", err)
	}
	var s Session
	if err := json.Unmarshal(r.Data, &s); err != nil {
		return Session{}, false, fmt.Errorf("baca sesi: %w", err)
	}
	s.Terakhir = r.Terakhir
	return s, true, nil
}

// SentuhSesi memperbarui waktu aktif sesi milik akun yang masih aktif.
func (p *PgSesi) SentuhSesi(ctx context.Context, idHash string, t time.Time) (bool, error) {
	n, err := kueri.New(p.Pool).SentuhSesi(ctx, kueri.SentuhSesiParams{Terakhir: t, IDHash: idHash})
	if err != nil {
		return false, fmt.Errorf("sentuh sesi: %w", err)
	}
	return n == 1, nil
}

// HapusSesi menghapus satu sesi (keluar).
func (p *PgSesi) HapusSesi(ctx context.Context, idHash string) error {
	if err := kueri.New(p.Pool).HapusSesi(ctx, idHash); err != nil {
		return fmt.Errorf("hapus sesi: %w", err)
	}
	return nil
}

// HapusSesiAkun mengakhiri semua sesi satu akun (dilepas, dinonaktifkan, atau sandinya direset).
func (p *PgSesi) HapusSesiAkun(ctx context.Context, userID string) error {
	if err := kueri.New(p.Pool).HapusSesiAkun(ctx, userID); err != nil {
		return fmt.Errorf("hapus sesi akun: %w", err)
	}
	return nil
}

// HapusKedaluwarsa menghapus sesi yang diam sejak sebelum waktu tertentu.
func (p *PgSesi) HapusKedaluwarsa(ctx context.Context, sebelum time.Time) error {
	if err := kueri.New(p.Pool).HapusSesiKedaluwarsa(ctx, sebelum); err != nil {
		return fmt.Errorf("hapus sesi kedaluwarsa: %w", err)
	}
	return nil
}
