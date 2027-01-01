package auth

import (
	"errors"
	"fmt"
	"strings"

	"github.com/pquerna/otp/totp"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Galat konfirmasi ulang yang aman ditampilkan.
var (
	ErrKonfirmasi         = errors.New("kode konfirmasi tidak sesuai")
	ErrKonfirmasiDiblokir = errors.New("terlalu banyak konfirmasi salah; coba lagi 15 menit lagi")
)

// KonfirmasiPakaiTOTP menyatakan konfirmasi ulang memakai kode TOTP. Bila TOTP tidak aktif (lingkungan uji dengan
// APP_TOTP=mati), konfirmasi ulang memakai kata sandi akun.
func (s *Service) KonfirmasiPakaiTOTP() bool { return s.TOTP != nil }

// KonfirmasiUlang meminta bukti segar sebelum aksi sensitif (mis. menyimpan kredensial bridging, AGENTS 14): kode TOTP
// 6 digit bila TOTP aktif, atau kata sandi akun bila TOTP tidak aktif. Kode TOTP yang sudah dipakai ditolak. Lima kali
// salah memblokir konfirmasi akun selama 15 menit. Kegagalan dicatat ke jejak aktivitas.
func (s *Service) KonfirmasiUlang(sess Session, oleh audit.Pelaku, kode, aksi string) error {
	kunci := "konfirmasi:" + sess.UserID
	if s.perPIN.Terblokir(kunci) {
		return ErrKonfirmasiDiblokir
	}
	benar, err := s.cekKonfirmasi(sess, kode)
	if err != nil {
		return err
	}
	if !benar {
		s.perPIN.Gagal(kunci)
		s.audit(oleh, "FAILED_CONFIRM", aksi+" "+sess.Username)
		if s.perPIN.Terblokir(kunci) {
			return ErrKonfirmasiDiblokir
		}
		return ErrKonfirmasi
	}
	s.perPIN.Reset(kunci)
	return nil
}

func (s *Service) cekKonfirmasi(sess Session, kode string) (bool, error) {
	if s.TOTP == nil {
		u, ada, err := s.Users.Cari(sess.Username)
		if err != nil {
			return false, fmt.Errorf("cari akun: %w", err)
		}
		if !ada {
			return false, nil
		}
		benar, err := s.Hasher.Verify(kode, u.PasswordHash)
		return err == nil && benar, nil
	}
	ps, err := s.penyimpanTOTP()
	if err != nil {
		return false, err
	}
	kode = normalKode(kode)
	if len(kode) != 6 || strings.Contains(kode, "-") {
		return false, nil
	}
	enc, err := ps.RahasiaTOTP(sess.UserID)
	if err != nil {
		return false, fmt.Errorf("baca rahasia TOTP: %w", err)
	}
	rahasia, err := s.TOTP.Kunci.Dekripsi(enc, sess.UserID)
	if err != nil {
		return false, err
	}
	if !totp.Validate(kode, string(rahasia)) {
		return false, nil
	}
	// Kode yang sudah dipakai (login atau konfirmasi lain) ditolak; klaim atomik dan gagal-tertutup.
	return s.TOTP.klaimKode(sess.UserID, kode)
}
