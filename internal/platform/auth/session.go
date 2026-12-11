package auth

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Penugasan adalah satu peran pada satu fasilitas. FacilityID kosong untuk peran tingkat kabupaten.
type Penugasan struct{ Peran, FacilityID string }

// User adalah akun petugas.
type User struct {
	ID, Username, Nama, PasswordHash string
	Aktif                            bool
	WajibGantiSandi                  bool // kata sandi sementara; wajib diganti sebelum memakai aplikasi
	PunyaTOTP                        bool // aplikasi autentikator sudah terpasang
	Penugasan                        []Penugasan
}

// Session adalah sesi di sisi server. Satu sesi membawa tepat satu peran aktif (AGENTS 3.6).
type Session struct {
	ID        string
	UserID    string
	Username  string
	Nama      string
	Penugasan []Penugasan
	Aktif     Penugasan
	// WajibGantiSandi: hanya halaman ganti kata sandi dan keluar yang boleh dibuka.
	WajibGantiSandi bool
	// Tahap kosong berarti sesi penuh; selain itu hanya halaman TOTP dan keluar yang boleh dibuka.
	Tahap    string
	Dibuat   time.Time
	Terakhir time.Time
}

// Peran mengembalikan daftar kode peran yang dimiliki pengguna tanpa duplikat.
func (s Session) Peran() []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range s.Penugasan {
		if !seen[p.Peran] {
			seen[p.Peran] = true
			out = append(out, p.Peran)
		}
	}
	return out
}

// ErrPeranTidakDimiliki dikembalikan bila pengguna meminta peran yang tidak ditugaskan kepadanya.
var ErrPeranTidakDimiliki = errors.New("peran tidak ditugaskan kepada pengguna ini")

// Sessions menyimpan sesi di memori. Sesi hilang bila server dimulai ulang.
type Sessions struct {
	mu   sync.Mutex
	m    map[string]*Session
	idle time.Duration
	now  func() time.Time
}

// NewSessions membuat penyimpan sesi dengan batas diam (idle timeout), 30 menit untuk petugas (AGENTS 3.7).
func NewSessions(idle time.Duration) *Sessions {
	return &Sessions{m: map[string]*Session{}, idle: idle, now: time.Now}
}

func acak(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("acak: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Create membuat sesi baru dengan peran aktif pertama pengguna.
func (s *Sessions) Create(u User) (Session, error) {
	if len(u.Penugasan) == 0 {
		return Session{}, errors.New("pengguna belum punya peran")
	}
	id, err := acak(32)
	if err != nil {
		return Session{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sapu()
	now := s.now()
	ss := &Session{ID: id, UserID: u.ID, Username: u.Username, Nama: u.Nama, Penugasan: append([]Penugasan(nil), u.Penugasan...), Aktif: u.Penugasan[0], WajibGantiSandi: u.WajibGantiSandi, Dibuat: now, Terakhir: now}
	s.m[id] = ss
	return *ss, nil
}

// Get mengembalikan salinan sesi dan memperbarui waktu aktif. Sesi yang melewati batas diam dihapus.
func (s *Sessions) Get(id string) (Session, bool) {
	if id == "" {
		return Session{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, ok := s.m[id]
	if !ok {
		return Session{}, false
	}
	now := s.now()
	if now.Sub(ss.Terakhir) > s.idle {
		delete(s.m, id)
		return Session{}, false
	}
	ss.Terakhir = now
	return *ss, true
}

// SetTahap mengubah tahap sesi (kosong = sesi penuh).
func (s *Sessions) SetTahap(id, tahap string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ss, ok := s.m[id]; ok {
		ss.Tahap = tahap
	}
}

// SelesaiGantiSandi mencabut kewajiban ganti kata sandi pada sesi.
func (s *Sessions) SelesaiGantiSandi(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ss, ok := s.m[id]; ok {
		ss.WajibGantiSandi = false
	}
}

// Delete menghapus sesi (keluar).
func (s *Sessions) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, id)
}

// SetPeran mengganti peran aktif dengan peran yang memang ditugaskan kepada pengguna.
func (s *Sessions) SetPeran(id, peran string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, ok := s.m[id]
	if !ok {
		return errors.New("sesi tidak ditemukan")
	}
	for _, p := range ss.Penugasan {
		if p.Peran == peran {
			ss.Aktif = p
			return nil
		}
	}
	return ErrPeranTidakDimiliki
}

// Jumlah mengembalikan banyaknya sesi yang tersimpan (untuk uji).
func (s *Sessions) Jumlah() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.m)
}

// sapu menghapus sesi kedaluwarsa. Pemanggil memegang kunci.
func (s *Sessions) sapu() {
	now := s.now()
	for id, ss := range s.m {
		if now.Sub(ss.Terakhir) > s.idle {
			delete(s.m, id)
		}
	}
}
