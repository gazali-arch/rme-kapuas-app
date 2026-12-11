package auth

import (
	"errors"
	"fmt"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"net/http"
	"strings"
	"time"
)

// Galat masuk. Pesan ke pengguna selalu netral agar tidak membocorkan keberadaan akun (AGENTS 3.7).
var (
	ErrKredensial = errors.New("kombinasi pengguna dan kata sandi tidak sesuai")
	ErrDiblokir   = errors.New("terlalu banyak percobaan; coba lagi 15 menit lagi")
)

// UserStore mencari akun menurut nama pengguna. ok bernilai false bila akun tidak ada; err untuk gangguan
// penyimpanan (mis. database tidak terhubung), yang tidak boleh dianggap sebagai kata sandi salah.
type UserStore interface {
	Cari(username string) (u User, ok bool, err error)
}

// MemUsers adalah UserStore di memori (akun contoh pada prototipe).
type MemUsers struct{ m map[string]User }

// NewMemUsers membuat penyimpan akun.
func NewMemUsers(users ...User) *MemUsers {
	m := &MemUsers{m: map[string]User{}}
	for _, u := range users {
		m.m[strings.ToLower(u.Username)] = u
	}
	return m
}

// Cari mengembalikan akun; nama pengguna tidak peka huruf besar.
func (m *MemUsers) Cari(username string) (User, bool, error) {
	u, ok := m.m[strings.ToLower(strings.TrimSpace(username))]
	return u, ok, nil
}

// Semua mengembalikan seluruh akun (dipakai untuk menyalin akun contoh ke database).
func (m *MemUsers) Semua() []User {
	out := make([]User, 0, len(m.m))
	for _, u := range m.m {
		out = append(out, u)
	}
	return out
}

// Service menggabungkan penyimpan akun, hasher, sesi, dan pembatas.
type Service struct {
	Users    UserStore
	Hasher   Hasher
	Sessions *Sessions
	perUser  *Limiter // kunci: IP + nama pengguna
	perIP    *Limiter // kunci: IP
	dummy    string   // hash pembanding agar waktu proses akun tidak ada sama dengan akun ada
	// Audit mencatat LOGIN, FAILED_LOGIN, dan perubahan peran. Boleh nil.
	Audit func(oleh audit.Pelaku, aksi, target string)
}

// NewService membuat layanan. Memanggil Hasher sekali untuk hash pembanding.
func NewService(users UserStore, h Hasher, idle time.Duration) (*Service, error) {
	d, err := h.Hash("bukan-kata-sandi-sungguhan")
	if err != nil {
		return nil, fmt.Errorf("hash pembanding: %w", err)
	}
	return &Service{Users: users, Hasher: h, Sessions: NewSessions(idle), perUser: NewLimiter(5, 15*time.Minute), perIP: NewLimiter(30, 15*time.Minute), dummy: d}, nil
}

func (s *Service) audit(oleh audit.Pelaku, aksi, target string) {
	if s.Audit != nil {
		s.Audit(oleh, aksi, target)
	}
}

// Masuk memeriksa kredensial. Akun tidak ada, tidak aktif, dan kata sandi salah menghasilkan galat yang sama.
// unitID adalah Puskesmas yang dipilih di layar masuk (untuk jejak); boleh kosong.
func (s *Service) Masuk(username, password, ip, unitID string) (Session, error) {
	kunci := ip + "|" + strings.ToLower(strings.TrimSpace(username))
	if s.perUser.Terblokir(kunci) || s.perIP.Terblokir(ip) {
		s.audit(audit.Pelaku{Peran: "-", FacilityID: unitID}, "FAILED_LOGIN", "diblokir "+username)
		return Session{}, ErrDiblokir
	}
	u, ok, err := s.Users.Cari(username)
	if err != nil {
		return Session{}, fmt.Errorf("cari akun: %w", err)
	}
	hash := s.dummy
	if ok {
		hash = u.PasswordHash
	}
	benar, err := s.Hasher.Verify(password, hash)
	if err != nil || !ok || !benar || !u.Aktif || len(u.Penugasan) == 0 {
		s.perUser.Gagal(kunci)
		s.perIP.Gagal(ip)
		s.audit(audit.Pelaku{Peran: "-", FacilityID: unitID}, "FAILED_LOGIN", username)
		return Session{}, ErrKredensial
	}
	sess, err := s.Sessions.Create(u)
	if err != nil {
		return Session{}, fmt.Errorf("buat sesi: %w", err)
	}
	s.perUser.Reset(kunci)
	s.audit(sess.Pelaku(unitID), "LOGIN", u.Username)
	return sess, nil
}

// Keluar menghapus sesi.
func (s *Service) Keluar(id string) { s.Sessions.Delete(id) }

// CookieSesi adalah nama cookie sesi.
const CookieSesi = "rme-sesi"

func aman(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

// Pasang menulis cookie sesi: HttpOnly dan SameSite=Strict (AGENTS 3.7); Secure bila lewat HTTPS.
func Pasang(w http.ResponseWriter, r *http.Request, sess Session) {
	http.SetCookie(w, &http.Cookie{Name: CookieSesi, Value: sess.ID, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: aman(r)})
}

// Hapus menghapus cookie sesi di peramban.
func Hapus(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: CookieSesi, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: aman(r)})
}

// DemoUsers membuat akun contoh untuk prototipe dengan satu kata sandi bersama. Hanya untuk lingkungan uji.
func DemoUsers(h Hasher, password string) (*MemUsers, error) {
	hash, err := h.Hash(password)
	if err != nil {
		return nil, fmt.Errorf("hash kata sandi contoh: %w", err)
	}
	mk := func(username, nama string, peran ...string) User {
		u := User{ID: "demo-" + username, Username: username, Nama: nama, PasswordHash: hash, Aktif: true}
		for _, p := range peran {
			u.Penugasan = append(u.Penugasan, Penugasan{Peran: p})
		}
		return u
	}
	return NewMemUsers(
		mk("loket1", "Petugas Loket Contoh", "loket_kasir"),
		mk("dokter1", "dr. Contoh A", "dokter"),
		mk("perawat1", "Ns. Contoh E", "perawat"),
		mk("bidan1", "Bd. Contoh C", "bidan"),
		mk("kapus1", "dr. Kepala Contoh", "kapus", "dokter"),
		mk("admin1", "Admin Puskesmas Contoh", "admin_puskesmas"),
		User{ID: "demo-nonaktif1", Username: "nonaktif1", Nama: "Pegawai Mutasi Contoh", PasswordHash: hash, Aktif: false, Penugasan: []Penugasan{{Peran: "dokter"}}},
	), nil
}
