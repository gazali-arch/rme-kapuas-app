package auth

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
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
	NIP, Email         string
	Aktif, PunyaTOTP   bool
	WajibGantiSandi    bool
	Peran              []string // peran aktif di Puskesmas ini
	TempatLain         bool     // juga punya peran aktif di Puskesmas lain atau tingkat kabupaten
	DesaPustu          string   // kode desa penugasan nakes_pustu di Puskesmas ini (kosong bila belum ditetapkan)
	PosyanduKader      string   // ID Posyandu tempat kader_posyandu bertugas di Puskesmas ini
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
	rows, err := kueri.New(p.Pool).DaftarAkunUnit(ctx, facilityID)
	if err != nil {
		return nil, fmt.Errorf("daftar akun: %w", err)
	}
	out := make([]AkunUnit, 0, len(rows))
	for _, r := range rows {
		out = append(out, AkunUnit{ID: r.ID, Username: r.Username, Nama: r.NamaLengkap, NIP: r.Nip, Email: r.Email, Aktif: r.Aktif, PunyaTOTP: r.PunyaTotp,
			WajibGantiSandi: r.WajibGantiSandi, Peran: r.Peran, TempatLain: r.TempatLain, DesaPustu: r.DesaPustu, PosyanduKader: r.PosyanduKader})
	}
	return out, nil
}

// akunDiUnit membaca akun sasaran beserta status penugasannya, dan menolak akun sendiri.
func akunDiUnit(ctx context.Context, tx pgx.Tx, oleh audit.Pelaku, username, facilityID string) (id string, diUnit, luar bool, err error) {
	r, err := kueri.New(tx).AkunSasaran(ctx, kueri.AkunSasaranParams{FacilityID: facilityID, Username: strings.TrimSpace(username),
		Sistem: []string{akunSistemIT, akunSistem}})
	id, diUnit, luar = r.ID, r.DiUnit, r.Luar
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
	if err := ValidasiPenugasan(peran, facilityID); err != nil {
		return "", err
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
	q := kueri.New(tx)
	ada, err := q.NamaPenggunaDipakai(ctx, username)
	if err != nil {
		return "", fmt.Errorf("buat akun: %w", err)
	}
	if ada {
		return "", errors.New("nama pengguna sudah dipakai; pilih nama lain")
	}
	id, err := q.BuatAkunBaru(ctx, kueri.BuatAkunBaruParams{Username: username, NamaLengkap: strings.TrimSpace(nama), PasswordHash: hash})
	if err != nil {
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
	if err := ValidasiPenugasan(peran, facilityID); err != nil {
		return err
	}
	return p.tx(ctx, func(tx pgx.Tx) error {
		id, _, _, err := akunDiUnit(ctx, tx, oleh, username, facilityID)
		if err != nil {
			return err
		}
		sudah, err := kueri.New(tx).PeranSudahAda(ctx, kueri.PeranSudahAdaParams{UserID: id, RoleKode: peran, FacilityID: facilityID})
		if err != nil {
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

// ErrBukanNakesPustu: desa hanya ditetapkan untuk akun dengan peran nakes_pustu di Puskesmas ini.
var ErrBukanNakesPustu = errors.New("akun ini belum punya peran nakes_pustu di Puskesmas ini; tambahkan perannya dahulu")

// TetapkanDesaPustu menetapkan desa penugasan nakes Pustu di Puskesmas Admin. Desa harus sudah diperiksa sebagai
// wilayah kerja Puskesmas oleh pemanggil. Sesi akun diakhiri agar penugasan baru langsung berlaku.
func (p *Pengelola) TetapkanDesaPustu(ctx context.Context, oleh audit.Pelaku, facilityID, username, desa string) error {
	var sasaran string
	err := p.tx(ctx, func(tx pgx.Tx) error {
		id, diUnit, _, err := akunDiUnit(ctx, tx, oleh, username, facilityID)
		if err != nil {
			return err
		}
		if !diUnit {
			return ErrAkunTidakAda
		}
		n, err := kueri.New(tx).TetapkanDesaPustu(ctx, kueri.TetapkanDesaPustuParams{DesaKode: desa, UserID: id, FacilityID: facilityID})
		if err != nil {
			return fmt.Errorf("tetapkan desa Pustu: %w", err)
		}
		if n == 0 {
			return ErrBukanNakesPustu
		}
		sasaran = id
		p.catat(oleh, "ASSIGN desa nakes_pustu "+desa, username)
		return nil
	})
	if err == nil {
		p.akhiriSesi(sasaran)
	}
	return err
}

// ErrBukanKader: Posyandu hanya ditetapkan untuk akun dengan peran kader_posyandu di Puskesmas ini.
var ErrBukanKader = errors.New("akun ini belum punya peran kader_posyandu di Puskesmas ini; tambahkan perannya dahulu")

// TetapkanPosyanduKader menetapkan Posyandu tempat kader bertugas. Posyandu harus sudah diperiksa sebagai bagian
// wilayah kerja Puskesmas oleh pemanggil. Sesi akun diakhiri agar penugasan baru langsung berlaku.
func (p *Pengelola) TetapkanPosyanduKader(ctx context.Context, oleh audit.Pelaku, facilityID, username, posyandu string) error {
	var sasaran string
	err := p.tx(ctx, func(tx pgx.Tx) error {
		id, diUnit, _, err := akunDiUnit(ctx, tx, oleh, username, facilityID)
		if err != nil {
			return err
		}
		if !diUnit {
			return ErrAkunTidakAda
		}
		n, err := kueri.New(tx).TetapkanPosyanduKader(ctx, kueri.TetapkanPosyanduKaderParams{PosyanduID: posyandu, UserID: id, FacilityID: facilityID})
		if err != nil {
			return fmt.Errorf("tetapkan Posyandu kader: %w", err)
		}
		if n == 0 {
			return ErrBukanKader
		}
		sasaran = id
		p.catat(oleh, "ASSIGN posyandu kader_posyandu "+posyandu, username)
		return nil
	})
	if err == nil {
		p.akhiriSesi(sasaran)
	}
	return err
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
		n, err := kueri.New(tx).CabutPeranDiUnit(ctx, kueri.CabutPeranDiUnitParams{UserID: id, RoleKode: peran, FacilityID: facilityID})
		if err != nil {
			return fmt.Errorf("cabut peran: %w", err)
		}
		if n == 0 {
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
		if err := kueri.New(tx).CabutSemuaPeranDiUnit(ctx, kueri.CabutSemuaPeranDiUnitParams{UserID: id, FacilityID: facilityID}); err != nil {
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
		if err := kueri.New(tx).SetSandiSementara(ctx, kueri.SetSandiSementaraParams{PasswordHash: hash, ID: id}); err != nil {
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
	err := kueri.New(tx).NonaktifBilaTanpaPeran(ctx, userID)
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
	rows, err := kueri.New(pool).KatalogPeran(ctx)
	if err != nil {
		return nil, fmt.Errorf("katalog peran: %w", err)
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Kode] = r.Nama
	}
	return out, nil
}

var (
	reNIP   = regexp.MustCompile(`^[0-9]{18}$`)
	reEmail = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	// ErrIdentitasDipakai: NIP atau email sudah menjadi identitas masuk akun lain.
	ErrIdentitasDipakai = errors.New("NIP atau email sudah dipakai akun lain")
	ErrNIP              = errors.New("NIP harus 18 digit angka")
	ErrEmail            = errors.New("alamat email tidak valid")
)

// SetIdentitas mengatur NIP dan email sebagai identitas masuk tambahan. Nilai kosong menghapus identitas itu.
// Hanya untuk akun yang semua perannya di Puskesmas ini, karena identitas berlaku di semua Puskesmas.
func (p *Pengelola) SetIdentitas(ctx context.Context, oleh audit.Pelaku, facilityID, username, nip, email string) error {
	nip, email = strings.TrimSpace(nip), strings.ToLower(strings.TrimSpace(email))
	if nip != "" && !reNIP.MatchString(nip) {
		return ErrNIP
	}
	if email != "" && (len(email) > 120 || !reEmail.MatchString(email)) {
		return ErrEmail
	}
	err := p.tx(ctx, func(tx pgx.Tx) error {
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
		q := kueri.New(tx)
		dipakai, err := q.IdentitasDipakai(ctx, kueri.IdentitasDipakaiParams{ID: id, Nip: nip, Email: email})
		if err != nil {
			return fmt.Errorf("periksa identitas: %w", err)
		}
		if dipakai {
			return ErrIdentitasDipakai
		}
		if err := q.SetIdentitasMasuk(ctx, kueri.SetIdentitasMasukParams{Nip: nip, Email: email, ID: id}); err != nil {
			return fmt.Errorf("simpan identitas: %w", err)
		}
		p.catat(oleh, "UPDATE identitas masuk", username)
		return nil
	})
	return err
}
