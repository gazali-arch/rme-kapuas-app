package auth

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
	"strings"
	"sync"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// Tahap sesi sebelum aplikasi boleh dipakai.
const (
	TahapDaftarTOTP = "daftar_totp" // akun wajib TOTP belum memasang aplikasi autentikator
	TahapKodeTOTP   = "kode_totp"   // kata sandi benar, menunggu kode TOTP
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
	gagal    map[string]int    // ID sesi -> jumlah kode salah
}

// NewTOTP membuat pengatur TOTP.
func NewTOTP(k *Kunci, penerbit string) *TOTP {
	return &TOTP{Kunci: k, Penerbit: penerbit, calon: map[string]string{}, terpakai: map[string]string{}, gagal: map[string]int{}}
}

// ErrKodeTOTP dikembalikan bila kode autentikator atau kode pemulihan salah.
var ErrKodeTOTP = errors.New("kode tidak sesuai")

// batasKodeSalah: setelah ini sesi diakhiri dan petugas harus masuk ulang.
const batasKodeSalah = 5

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
	if s.TOTP == nil || sess.Tahap != TahapDaftarTOTP {
		return "", "", errors.New("pemasangan TOTP tidak diperlukan")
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

// VerifikasiTOTP memeriksa kode 6 digit atau kode pemulihan. Setelah 5 kali salah sesi diakhiri.
func (s *Service) VerifikasiTOTP(sess Session, oleh audit.Pelaku, kode string) error {
	ps, err := s.penyimpanTOTP()
	if err != nil {
		return err
	}
	if sess.Tahap != TahapKodeTOTP {
		return errors.New("kode TOTP tidak diperlukan")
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
	t := s.TOTP
	t.mu.Lock()
	defer t.mu.Unlock()
	if !benar {
		t.gagal[sess.ID]++
		s.audit(oleh, "FAILED_LOGIN", "totp "+sess.Username)
		if t.gagal[sess.ID] >= batasKodeSalah {
			delete(t.gagal, sess.ID)
			s.Sessions.Delete(sess.ID)
		}
		return ErrKodeTOTP
	}
	delete(t.gagal, sess.ID)
	if !strings.Contains(kode, "-") {
		t.terpakai[sess.UserID] = kode
	}
	s.Sessions.SetTahap(sess.ID, "")
	s.audit(oleh, "LOGIN_TOTP", sess.Username)
	return nil
}

// HapusCalon membuang rahasia calon milik sesi (saat keluar).
func (t *TOTP) HapusCalon(sessID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.calon, sessID)
	delete(t.gagal, sessID)
}
