package auth

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// PIN tanda tangan elektronik pemeriksa (AGENTS 8B.E.1): 6 digit, disimpan sebagai hash Argon2id, terpisah dari
// kata sandi. Dipakai saat menyelesaikan pemeriksaan agar setiap catatan klinis terikat pada pemeriksa yang sah.

// PenyimpanPIN dipenuhi UserStore yang dapat menyimpan hash PIN tanda tangan.
type PenyimpanPIN interface {
	HashPIN(userID string) (hash string, ada bool, err error)
	SimpanPIN(userID, hash string) error
}

// Galat PIN yang boleh ditampilkan ke petugas.
var (
	ErrPINBelumAda = errors.New("PIN tanda tangan belum diatur; atur di Pengaturan → PIN tanda tangan")
	ErrPINSalah    = errors.New("PIN tanda tangan tidak sesuai")
	// ErrPINKosong membungkus ErrPINSalah agar pemeriksa lama tetap menganggapnya aman ditampilkan.
	ErrPINKosong   = fmt.Errorf("isi PIN tanda tangan: %w", ErrPINSalah)
	ErrPINDiblokir = errors.New("PIN salah 5 kali; coba lagi 15 menit lagi")
	ErrPINFormat   = errors.New("PIN harus 6 digit angka dan tidak boleh berurutan atau berulang (mis. 123456, 111111)")
)

var rePIN = regexp.MustCompile(`^[0-9]{6}$`)

// PINLayak menolak PIN yang bukan 6 digit, semua digit sama, atau berurutan naik/turun.
func PINLayak(pin string) error {
	if !rePIN.MatchString(pin) {
		return ErrPINFormat
	}
	sama, naik, turun := true, true, true
	for i := 1; i < len(pin); i++ {
		d := int(pin[i]) - int(pin[i-1])
		sama = sama && d == 0
		naik = naik && d == 1
		turun = turun && d == -1
	}
	if sama || naik || turun {
		return ErrPINFormat
	}
	return nil
}

func (s *Service) penyimpanPIN() (PenyimpanPIN, error) {
	p, ok := s.Users.(PenyimpanPIN)
	if !ok {
		return nil, errors.New("penyimpanan akun ini tidak mendukung PIN tanda tangan")
	}
	return p, nil
}

// AturPIN menyimpan PIN tanda tangan baru setelah kata sandi akun dicek.
func (s *Service) AturPIN(sess Session, oleh audit.Pelaku, sandi, pin, ulangi string) error {
	p, err := s.penyimpanPIN()
	if err != nil {
		return err
	}
	u, ada, err := s.Users.Cari(sess.Username)
	if err != nil {
		return fmt.Errorf("cari akun: %w", err)
	}
	benar, err := s.Hasher.Verify(sandi, u.PasswordHash)
	if err != nil || !ada || !benar {
		return errors.New("kata sandi tidak sesuai")
	}
	pin = strings.TrimSpace(pin)
	if pin != strings.TrimSpace(ulangi) {
		return errors.New("ulangi PIN dengan sama persis")
	}
	if err := PINLayak(pin); err != nil {
		return err
	}
	hash, err := s.Hasher.Hash(pin)
	if err != nil {
		return fmt.Errorf("hash PIN: %w", err)
	}
	if err := p.SimpanPIN(u.ID, hash); err != nil {
		return fmt.Errorf("simpan PIN: %w", err)
	}
	s.perPIN.Reset(u.ID)
	s.audit(oleh, "UPDATE pin_ttd", sess.Username)
	return nil
}

// PunyaPIN menyatakan apakah akun sudah mengatur PIN tanda tangan.
func (s *Service) PunyaPIN(sess Session) bool {
	p, err := s.penyimpanPIN()
	if err != nil {
		return false
	}
	_, ada, err := p.HashPIN(sess.UserID)
	return err == nil && ada
}

// CekPIN memeriksa PIN tanda tangan pemilik sesi. Lima kali salah memblokir tanda tangan 15 menit.
func (s *Service) CekPIN(sess Session, oleh audit.Pelaku, pin string) error {
	if s.perPIN.Terblokir(sess.UserID) {
		return ErrPINDiblokir
	}
	if strings.TrimSpace(pin) == "" {
		return ErrPINKosong
	}
	p, err := s.penyimpanPIN()
	if err != nil {
		return err
	}
	hash, ada, err := p.HashPIN(sess.UserID)
	if err != nil {
		return fmt.Errorf("baca PIN: %w", err)
	}
	if !ada {
		return ErrPINBelumAda
	}
	benar, err := s.Hasher.Verify(strings.TrimSpace(pin), hash)
	if err != nil || !benar {
		s.perPIN.Gagal(sess.UserID)
		s.audit(oleh, "FAILED_SIGN", sess.Username)
		if s.perPIN.Terblokir(sess.UserID) {
			return ErrPINDiblokir
		}
		return ErrPINSalah
	}
	s.perPIN.Reset(sess.UserID)
	return nil
}

// HashPIN membaca hash PIN akun di memori.
func (m *MemUsers) HashPIN(userID string) (string, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	h, ok := m.pin[userID]
	return h, ok, nil
}

// SimpanPIN menyimpan hash PIN akun di memori.
func (m *MemUsers) SimpanPIN(userID, hash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pin[userID] = hash
	return nil
}
