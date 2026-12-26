package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PgUsers membaca akun dan penugasan peran aktif (revoked_at kosong) dari tabel users dan user_roles.
type PgUsers struct {
	Pool *pgxpool.Pool
}

func ctxAkun() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

// Cari mencari akun menurut nama pengguna (tidak peka huruf besar).
func (p *PgUsers) Cari(username string) (User, bool, error) {
	ctx, cancel := ctxAkun()
	defer cancel()
	q := kueri.New(p.Pool)
	r, err := q.CariAkun(ctx, strings.TrimSpace(username))
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, fmt.Errorf("baca akun: %w", err)
	}
	u := User{ID: r.ID, Username: r.Username, Nama: r.NamaLengkap, PasswordHash: r.PasswordHash, Aktif: r.Status == "active",
		WajibGantiSandi: r.WajibGantiSandi, PunyaTOTP: r.PunyaTotp}
	peran, err := q.PenugasanAktif(ctx, u.ID)
	if err != nil {
		return User{}, false, fmt.Errorf("baca peran: %w", err)
	}
	for _, pr := range peran {
		u.Penugasan = append(u.Penugasan, Penugasan{Peran: pr.RoleKode, FacilityID: pr.FacilityID, Desa: pr.DesaKode, Posyandu: pr.PosyanduID, Bidang: pr.Bidang})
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
	q := kueri.New(tx)
	sistem, err := q.UpsertAkunSistem(ctx, kueri.UpsertAkunSistemParams{Username: akunSistem, NamaLengkap: "Sistem (akun contoh)"})
	if err != nil {
		return fmt.Errorf("akun sistem: %w", err)
	}
	for _, u := range users {
		status := "inactive"
		if u.Aktif {
			status = "active"
		}
		id, err := q.UpsertAkunContoh(ctx, kueri.UpsertAkunContohParams{Username: u.Username, NamaLengkap: u.Nama, PasswordHash: u.PasswordHash, Status: status})
		if err != nil {
			return fmt.Errorf("akun %s: %w", u.Username, err)
		}
		if u.PINHash != "" {
			if err := q.SetPINTTD(ctx, kueri.SetPINTTDParams{PinTtdHash: u.PINHash, ID: id}); err != nil {
				return fmt.Errorf("PIN %s: %w", u.Username, err)
			}
		}
		for _, pg := range u.Penugasan {
			if pg.FacilityID != "" {
				if err := q.TugaskanContohDiUnit(ctx, kueri.TugaskanContohDiUnitParams{UserID: id, RoleKode: pg.Peran, FacilityID: pg.FacilityID,
					DesaKode: pg.Desa, PosyanduID: pg.Posyandu, AssignedBy: sistem}); err != nil {
					return fmt.Errorf("peran %s untuk %s: %w", pg.Peran, u.Username, err)
				}
				continue
			}
			if err := q.TugaskanDiSemuaPuskesmas(ctx, kueri.TugaskanDiSemuaPuskesmasParams{UserID: id, RoleKode: pg.Peran, Bidang: pg.Bidang, AssignedBy: sistem}); err != nil {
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
	ctx, cancel := ctxAkun()
	defer cancel()
	n, err := kueri.New(p.Pool).SimpanSandiSendiri(ctx, kueri.SimpanSandiSendiriParams{PasswordHash: hash, ID: userID})
	if err != nil {
		return fmt.Errorf("simpan kata sandi: %w", err)
	}
	if n != 1 {
		return errors.New("akun tidak ditemukan")
	}
	return nil
}

// RahasiaTOTP membaca rahasia TOTP terenkripsi.
func (p *PgUsers) RahasiaTOTP(userID string) ([]byte, error) {
	ctx, cancel := ctxAkun()
	defer cancel()
	b, err := kueri.New(p.Pool).RahasiaTOTP(ctx, userID)
	if err != nil {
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
	q := kueri.New(tx)
	if err := q.SetRahasiaTOTP(ctx, kueri.SetRahasiaTOTPParams{TotpSecret: rahasia, ID: userID}); err != nil {
		return fmt.Errorf("simpan TOTP: %w", err)
	}
	if err := q.HapusKodePemulihan(ctx, userID); err != nil {
		return fmt.Errorf("hapus kode pemulihan lama: %w", err)
	}
	for _, h := range hashPemulihan {
		if err := q.TambahKodePemulihan(ctx, kueri.TambahKodePemulihanParams{UserID: userID, CodeHash: h}); err != nil {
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
	q := kueri.New(p.Pool)
	kode, err := q.KodePemulihanAktif(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("baca kode pemulihan: %w", err)
	}
	for _, k := range kode {
		if cocok(k.CodeHash) {
			n, err := q.PakaiKodePemulihan(ctx, k.ID)
			if err != nil {
				return false, fmt.Errorf("pakai kode pemulihan: %w", err)
			}
			return n == 1, nil
		}
	}
	return false, nil
}

// HashPIN membaca hash PIN tanda tangan akun.
func (p *PgUsers) HashPIN(userID string) (string, bool, error) {
	ctx, cancel := ctxAkun()
	defer cancel()
	h, err := kueri.New(p.Pool).HashPINTTD(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("baca PIN: %w", err)
	}
	return h, true, nil
}

// SimpanPIN menyimpan hash PIN tanda tangan akun.
func (p *PgUsers) SimpanPIN(userID, hash string) error {
	ctx, cancel := ctxAkun()
	defer cancel()
	if err := kueri.New(p.Pool).SetPINTTD(ctx, kueri.SetPINTTDParams{PinTtdHash: hash, ID: userID}); err != nil {
		return fmt.Errorf("simpan PIN: %w", err)
	}
	return nil
}

var _ PenyimpanKodePasang = (*PgUsers)(nil)

// KodePasangAktif membaca kode pasang yang belum dipakai dan belum kedaluwarsa pada waktu sekarang.
func (p *PgUsers) KodePasangAktif(userID string, sekarang time.Time) (KodePasang, bool, error) {
	ctx, cancel := ctxAkun()
	defer cancel()
	r, err := kueri.New(p.Pool).KodePasangAktif(ctx, kueri.KodePasangAktifParams{UserID: userID, Sekarang: sekarang})
	if errors.Is(err, pgx.ErrNoRows) {
		return KodePasang{}, false, nil
	}
	if err != nil {
		return KodePasang{}, false, fmt.Errorf("baca kode pasang: %w", err)
	}
	return KodePasang{ID: r.ID, Hash: r.KodeHash, Kedaluwarsa: r.KedaluwarsaAt}, true, nil
}

// PakaiKodePasang menandai kode terpakai dengan satu UPDATE bersyarat; hanya satu permintaan serentak yang mendapat true.
func (p *PgUsers) PakaiKodePasang(id int64, sekarang time.Time) (bool, error) {
	ctx, cancel := ctxAkun()
	defer cancel()
	n, err := kueri.New(p.Pool).PakaiKodePasang(ctx, kueri.PakaiKodePasangParams{ID: id, Sekarang: sekarang})
	if err != nil {
		return false, fmt.Errorf("pakai kode pasang: %w", err)
	}
	return n == 1, nil
}

// CatatGagalKodePasang menambah hitungan salah pada kode pasang aktif.
func (p *PgUsers) CatatGagalKodePasang(id int64) error {
	ctx, cancel := ctxAkun()
	defer cancel()
	if err := kueri.New(p.Pool).CatatGagalKodePasang(ctx, id); err != nil {
		return fmt.Errorf("catat kode pasang salah: %w", err)
	}
	return nil
}
