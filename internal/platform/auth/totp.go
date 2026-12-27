package auth

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
	"strings"
	"sync"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// Tahap sesi sebelum aplikasi boleh dipakai.
const (
	TahapDaftarTOTP = "daftar_totp" // akun wajib TOTP belum memasang aplikasi autentikator
	TahapKodeTOTP   = "kode_totp"   // kata sandi benar, menunggu kode TOTP
	// TahapDaftarTOTPKode: kode pasang dari Tim IT sudah diverifikasi pada sesi ini; rahasia TOTP boleh dibuat.
	// Berlaku untuk sesi itu saja: sesi baru tanpa pendaftaran selesai membutuhkan kode pasang baru.
	TahapDaftarTOTPKode = "daftar_totp_kode"
)

// JalurTOTP adalah halaman pemasangan dan pemeriksaan TOTP.
const JalurTOTP = "/rme/totp"

// PeranWajibTOTP adalah peran yang wajib TOTP (AGENTS 3.7: A-Dinkes, Kapus, Admin, GFK).
var PeranWajibTOTP = map[string]bool{"kapus": true, "admin_puskesmas": true, "gfk": true, "dinkes_bidang": true, "superadmin_it": true}

// PenyimpanTOTP dipenuhi UserStore yang menyimpan rahasia TOTP dan kode pemulihan.
type PenyimpanTOTP interface {
	RahasiaTOTP(userID string) ([]byte, error)
	SimpanTOTP(userID string, rahasia []byte, hashPemulihan []string) error
	// PakaiKodePemulihan menandai satu kode pemulihan terpakai bila cocok.
	PakaiKodePemulihan(userID string, cocok func(hash string) bool) (bool, error)
}

// TOTP mengatur kewajiban dan pemeriksaan TOTP. Nil berarti TOTP tidak diwajibkan.
type TOTP struct {
	Kunci    *Kunci
	Penerbit string
	mu       sync.Mutex
	calon    map[string]string // ID sesi -> URL kunci yang sedang dipasang (belum dikonfirmasi)
	terpakai map[string]string // ID akun -> kode terakhir yang diterima (cegah dipakai ulang)
	// gagal menghitung kode salah per ID akun (bukan per sesi), jadi login sandi ulang tidak mereset hitungan.
	// Disimpan di memori proses: hilang saat restart dan tidak dibagi antarinstance (lihat docs/catatan-totp-batas-percobaan.md).
	gagal *Limiter
	// gagalKode menghitung kode pasang salah per ID akun (5 gagal, blokir 15 menit). Terpisah dari gagal agar kode
	// TOTP yang benar tidak mereset hitungan kode pasang, dan login sandi tidak menyentuhnya. Juga hanya di memori.
	gagalKode *Limiter
	// sekarang adalah jam; nil berarti time.Now. Disuntik oleh tes.
	sekarang func() time.Time
}

// NewTOTP membuat pengatur TOTP.
func NewTOTP(k *Kunci, penerbit string) *TOTP {
	return &TOTP{Kunci: k, Penerbit: penerbit, calon: map[string]string{}, terpakai: map[string]string{}, gagal: NewLimiter(batasKodeSalah, jendelaBlokirTOTP), gagalKode: NewLimiter(batasKodeSalah, jendelaBlokirTOTP)}
}

// PakaiPenyimpanPercobaan memindahkan hitungan kode TOTP salah dan kode pasang salah ke penyimpan bersama (PostgreSQL).
// Panggil sekali saat server mulai.
func (t *TOTP) PakaiPenyimpanPercobaan(p PenyimpanPercobaan) {
	t.gagal.PakaiPenyimpan("totp", p)
	t.gagalKode.PakaiPenyimpan("totp_kode", p)
}

// ErrKodeTOTP dikembalikan bila kode autentikator atau kode pemulihan salah.
var ErrKodeTOTP = errors.New("kode tidak sesuai")

// ErrTOTPDiblokir dikembalikan selama akun diblokir karena terlalu banyak kode TOTP salah. Kode benar pun ditolak.
var ErrTOTPDiblokir = errors.New("terlalu banyak percobaan; coba lagi nanti")

// PesanTOTPDiblokir adalah pesan netral untuk petugas saat tahap TOTP diblokir.
const PesanTOTPDiblokir = "Terlalu banyak percobaan. Coba lagi nanti."

// batasKodeSalah dan jendelaBlokirTOTP sama dengan penguncian login sandi (5 gagal, 15 menit), dihitung per akun.
const (
	batasKodeSalah    = 5
	jendelaBlokirTOTP = 15 * time.Minute
)

func perluTOTP(u User) bool {
	for _, p := range u.Penugasan {
		if PeranWajibTOTP[p.Peran] {
			return true
		}
	}
	return false
}

func (s *Service) penyimpanTOTP() (PenyimpanTOTP, error) {
	p, ok := s.Users.(PenyimpanTOTP)
	if !ok || s.TOTP == nil {
		return nil, errors.New("TOTP tidak tersedia pada penyimpanan akun ini")
	}
	return p, nil
}

// MulaiDaftarTOTP membuat (atau memakai ulang) rahasia calon untuk sesi ini dan mengembalikan rahasia teks serta
// gambar QR sebagai data URI PNG. Memuat ulang halaman tidak mengganti rahasia yang sudah dipindai.
func (s *Service) MulaiDaftarTOTP(sess Session) (rahasia, qr string, err error) {
	if s.TOTP == nil || (sess.Tahap != TahapDaftarTOTP && sess.Tahap != TahapDaftarTOTPKode) {
		return "", "", errors.New("pemasangan TOTP tidak diperlukan")
	}
	// Rahasia dan QR baru dibuat setelah kode pasang dari Tim IT diverifikasi pada sesi ini.
	if s.KodePasangDiperlukan(sess) {
		return "", "", ErrKodePasangDiperlukan
	}
	t := s.TOTP
	t.mu.Lock()
	defer t.mu.Unlock()
	var key *otp.Key
	if u, ok := t.calon[sess.ID]; ok {
		key, err = otp.NewKeyFromURL(u)
	} else {
		key, err = totp.Generate(totp.GenerateOpts{Issuer: t.Penerbit, AccountName: sess.Username})
	}
	if err != nil {
		return "", "", fmt.Errorf("rahasia TOTP: %w", err)
	}
	t.calon[sess.ID] = key.URL()
	img, err := key.Image(220, 220)
	if err != nil {
		return key.Secret(), "", nil //nolint:nilerr // QR gagal dibuat: rahasia teks tetap bisa diketik manual
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return key.Secret(), "", nil //nolint:nilerr // idem
	}
	return key.Secret(), "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func normalKode(k string) string { return strings.ReplaceAll(strings.TrimSpace(k), " ", "") }

// KonfirmasiDaftarTOTP menyimpan rahasia setelah kode dari aplikasi autentikator benar, lalu mengembalikan
// 8 kode pemulihan (ditampilkan sekali).
func (s *Service) KonfirmasiDaftarTOTP(sess Session, oleh audit.Pelaku, kode string) ([]string, error) {
	if s.KodePasangDiperlukan(sess) {
		return nil, ErrKodePasangDiperlukan
	}
	ps, err := s.penyimpanTOTP()
	if err != nil {
		return nil, err
	}
	t := s.TOTP
	t.mu.Lock()
	u, ok := t.calon[sess.ID]
	t.mu.Unlock()
	if !ok {
		return nil, ErrKodeTOTP
	}
	key, err := otp.NewKeyFromURL(u)
	if err != nil {
		return nil, fmt.Errorf("rahasia TOTP: %w", err)
	}
	rahasia := key.Secret()
	if !totp.Validate(normalKode(kode), rahasia) {
		return nil, ErrKodeTOTP
	}
	enc, err := t.Kunci.Enkripsi([]byte(rahasia), sess.UserID)
	if err != nil {
		return nil, err
	}
	var kodePulih, hash []string
	for i := 0; i < 8; i++ {
		a, err := acakHuruf(4)
		if err != nil {
			return nil, err
		}
		b, err := acakHuruf(4)
		if err != nil {
			return nil, err
		}
		k := a + "-" + b
		h, err := s.Hasher.Hash(k)
		if err != nil {
			return nil, fmt.Errorf("hash kode pemulihan: %w", err)
		}
		kodePulih, hash = append(kodePulih, k), append(hash, h)
	}
	if err := ps.SimpanTOTP(sess.UserID, enc, hash); err != nil {
		return nil, fmt.Errorf("simpan TOTP: %w", err)
	}
	t.mu.Lock()
	delete(t.calon, sess.ID)
	t.terpakai[sess.UserID] = normalKode(kode)
	t.mu.Unlock()
	s.Sessions.SetTahap(sess.ID, "")
	s.audit(oleh, "CREATE totp", sess.Username)
	return kodePulih, nil
}

// VerifikasiTOTP memeriksa kode 6 digit atau kode pemulihan. Kode salah dihitung per akun; setelah 5 kali salah
// akun diblokir 15 menit (ErrTOTPDiblokir) dan sesi diakhiri.
func (s *Service) VerifikasiTOTP(sess Session, oleh audit.Pelaku, kode string) error {
	ps, err := s.penyimpanTOTP()
	if err != nil {
		return err
	}
	if sess.Tahap != TahapKodeTOTP {
		return errors.New("kode TOTP tidak diperlukan")
	}
	t := s.TOTP
	// Hitungan per akun. Satu percobaan dicatat sebelum kode diperiksa agar permintaan serentak tidak melewati batas;
	// hitungan dihapus bila kode benar.
	if t.gagal.Terblokir(sess.UserID) {
		s.audit(oleh, "FAILED_LOGIN", "totp diblokir "+sess.Username)
		return ErrTOTPDiblokir
	}
	n := t.gagal.Gagal(sess.UserID)
	if n > batasKodeSalah {
		s.audit(oleh, "FAILED_LOGIN", "totp diblokir "+sess.Username)
		return ErrTOTPDiblokir
	}
	kode = normalKode(kode)
	benar := false
	if strings.Contains(kode, "-") {
		benar, err = ps.PakaiKodePemulihan(sess.UserID, func(h string) bool {
			ok, e := s.Hasher.Verify(strings.ToUpper(kode), h)
			return e == nil && ok
		})
		if err != nil {
			return fmt.Errorf("periksa kode pemulihan: %w", err)
		}
	} else {
		enc, err := ps.RahasiaTOTP(sess.UserID)
		if err != nil {
			return fmt.Errorf("baca rahasia TOTP: %w", err)
		}
		rahasia, err := s.TOTP.Kunci.Dekripsi(enc, sess.UserID)
		if err != nil {
			return err
		}
		s.TOTP.mu.Lock()
		dipakai := s.TOTP.terpakai[sess.UserID] == kode
		s.TOTP.mu.Unlock()
		benar = !dipakai && totp.Validate(kode, string(rahasia))
	}
	if !benar {
		s.audit(oleh, "FAILED_LOGIN", "totp kode salah "+sess.Username)
		if n >= batasKodeSalah {
			s.audit(oleh, "FAILED_LOGIN", "totp diblokir "+sess.Username)
			s.Sessions.Delete(sess.ID)
		}
		return ErrKodeTOTP
	}
	t.gagal.Reset(sess.UserID)
	t.mu.Lock()
	if !strings.Contains(kode, "-") {
		t.terpakai[sess.UserID] = kode
	}
	t.mu.Unlock()
	s.Sessions.SetTahap(sess.ID, "")
	s.audit(oleh, "LOGIN_TOTP", sess.Username)
	return nil
}

// HapusCalon membuang rahasia calon milik sesi (saat keluar).
func (t *TOTP) HapusCalon(sessID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.calon, sessID)
}
