package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"
)

// Penugasan adalah satu peran pada satu fasilitas. FacilityID kosong untuk peran tingkat kabupaten.
type Penugasan struct {
	Peran, FacilityID string
	// Desa adalah kode desa penugasan nakes_pustu (satu akun per nakes, ditugaskan ke satu desa); kosong untuk peran lain.
	Desa string
	// Posyandu adalah ID Posyandu tempat kader_posyandu bertugas; kosong untuk peran lain.
	Posyandu string
	// Bidang adalah ruang lingkup petugas Dinkes (kepegawaian, perencanaan, logistik); kosong untuk peran lain.
	Bidang string
}

// User adalah akun petugas.
type User struct {
	ID, Username, Nama, PasswordHash string
	NIP, Email                       string // identitas masuk tambahan (opsional)
	PINHash                          string // hanya untuk akun contoh: PIN tanda tangan awal (DemoPIN)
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

// Sessions menyimpan sesi di memori, dan di PenyimpanSesi (database) bila tersambung agar sesi tetap ada saat
// aplikasi dinyalakan ulang. Salinan memori diperiksa ulang ke database paling lama tiap SelaSentuh, sehingga sesi
// yang dicabut dari tempat lain (perintah akun, server lain) berakhir dalam waktu itu.
type Sessions struct {
	mu     sync.Mutex
	m      map[string]*Session
	idle   time.Duration
	umur   time.Duration // umur absolut sejak dibuat; aktivitas tidak memperpanjangnya
	now    func() time.Time
	simpan PenyimpanSesi
	sentuh map[string]time.Time // ID sesi -> terakhir diperiksa ke database
	sapuDB time.Time
}

// SelaSentuh adalah jarak antar-pemeriksaan sesi ke database.
const SelaSentuh = time.Minute

// UmurMaksimumSesi adalah umur absolut sesi sejak dibuat. Sesi berumur sama dengan atau lebih dari batas ini
// kedaluwarsa walau pengguna terus aktif; pengguna harus masuk lagi.
const UmurMaksimumSesi = 12 * time.Hour

// NewSessions membuat penyimpan sesi dengan batas diam (idle timeout), 30 menit untuk petugas (AGENTS 3.7).
func NewSessions(idle time.Duration) *Sessions {
	return &Sessions{m: map[string]*Session{}, idle: idle, umur: UmurMaksimumSesi, now: time.Now, sentuh: map[string]time.Time{}}
}

// PakaiPenyimpan menyambungkan penyimpan permanen. Dipanggil sekali saat server mulai.
func (s *Sessions) PakaiPenyimpan(p PenyimpanSesi) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.simpan = p
}

func ctxSesi() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 3*time.Second)
}

// tulis menyimpan sesi ke database. Pemanggil memegang kunci.
func (s *Sessions) tulis(ss *Session) error {
	if s.simpan == nil {
		return nil
	}
	ctx, cancel := ctxSesi()
	defer cancel()
	salinan := *ss
	salinan.ID = "" // token asli hanya di cookie; database hanya menyimpan sidiknya
	if err := s.simpan.SimpanSesi(ctx, hashToken(ss.ID), salinan); err != nil {
		return fmt.Errorf("tulis sesi: %w", err)
	}
	s.sentuh[ss.ID] = s.now()
	return nil
}

// buang menghapus sesi dari memori dan database. Pemanggil memegang kunci.
func (s *Sessions) buang(id string) {
	delete(s.m, id)
	delete(s.sentuh, id)
	if s.simpan == nil {
		return
	}
	ctx, cancel := ctxSesi()
	defer cancel()
	if err := s.simpan.HapusSesi(ctx, hashToken(id)); err != nil {
		log.Printf("hapus sesi: %v", err)
	}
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
	if err := s.tulis(ss); err != nil {
		return Session{}, fmt.Errorf("simpan sesi: %w", err)
	}
	s.m[id] = ss
	return *ss, nil
}

// Get mengembalikan salinan sesi dan memperbarui waktu aktif. Sesi yang melewati batas diam dihapus. Setelah
// aplikasi dinyalakan ulang, sesi dibaca kembali dari database.
func (s *Sessions) Get(id string) (Session, bool) { return s.get(id, true) }

// Intip membaca sesi tanpa memperpanjang batas diamnya (untuk lonceng pemberitahuan yang memperbarui diri sendiri).
func (s *Sessions) Intip(id string) (Session, bool) { return s.get(id, false) }

func (s *Sessions) get(id string, sentuh bool) (Session, bool) {
	if id == "" {
		return Session{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	ss, ok := s.m[id]
	if !ok && s.simpan != nil {
		ctx, cancel := ctxSesi()
		dimuat, ada, err := s.simpan.MuatSesi(ctx, hashToken(id))
		cancel()
		if err != nil {
			log.Printf("muat sesi: %v", err)
			return Session{}, false
		}
		if ada {
			dimuat.ID = id
			ss, ok = &dimuat, true
			s.m[id] = ss
			s.sentuh[id] = now
		}
	}
	if !ok {
		return Session{}, false
	}
	if s.kedaluwarsa(ss, now) {
		s.buang(id)
		return Session{}, false
	}
	if !sentuh {
		return *ss, true
	}
	if s.simpan != nil && now.Sub(s.sentuh[id]) >= SelaSentuh {
		ctx, cancel := ctxSesi()
		masih, err := s.simpan.SentuhSesi(ctx, hashToken(id), now)
		cancel()
		switch {
		case err != nil:
			log.Printf("sentuh sesi: %v", err) // gangguan sementara: sesi tetap dipakai dari memori
		case !masih:
			delete(s.m, id)
			delete(s.sentuh, id)
			return Session{}, false
		default:
			s.sentuh[id] = now
		}
	}
	ss.Terakhir = now
	return *ss, true
}

// kedaluwarsa benar bila sesi melewati batas diam atau umur absolut (>= UmurMaksimumSesi sejak dibuat).
func (s *Sessions) kedaluwarsa(ss *Session, now time.Time) bool {
	return now.Sub(ss.Terakhir) > s.idle || now.Sub(ss.Dibuat) >= s.umur
}

// SetTahap mengubah tahap sesi (kosong = sesi penuh).
func (s *Sessions) SetTahap(id, tahap string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ss, ok := s.m[id]; ok {
		ss.Tahap = tahap
		if err := s.tulis(ss); err != nil {
			log.Printf("simpan tahap sesi: %v", err)
		}
	}
}

// SelesaiGantiSandi mencabut kewajiban ganti kata sandi pada sesi.
func (s *Sessions) SelesaiGantiSandi(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ss, ok := s.m[id]; ok {
		ss.WajibGantiSandi = false
		if err := s.tulis(ss); err != nil {
			log.Printf("simpan sesi: %v", err)
		}
	}
}

// Delete menghapus sesi (keluar).
func (s *Sessions) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buang(id)
}

// HapusAkun mengakhiri semua sesi satu akun (dilepas, dinonaktifkan, atau kata sandinya direset).
func (s *Sessions) HapusAkun(userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, ss := range s.m {
		if ss.UserID == userID {
			delete(s.m, id)
			delete(s.sentuh, id)
		}
	}
	if s.simpan == nil {
		return
	}
	ctx, cancel := ctxSesi()
	defer cancel()
	if err := s.simpan.HapusSesiAkun(ctx, userID); err != nil {
		log.Printf("hapus sesi akun: %v", err)
	}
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
			lama := ss.Aktif
			ss.Aktif = p
			if err := s.tulis(ss); err != nil {
				ss.Aktif = lama
				return fmt.Errorf("simpan sesi: %w", err)
			}
			return nil
		}
	}
	return ErrPeranTidakDimiliki
}

// Jumlah mengembalikan banyaknya sesi yang tersimpan di memori (untuk uji).
func (s *Sessions) Jumlah() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.m)
}

// sapu menghapus sesi kedaluwarsa dari memori, dan dari database paling sering tiap 10 menit. Pemanggil memegang kunci.
func (s *Sessions) sapu() {
	now := s.now()
	for id, ss := range s.m {
		if s.kedaluwarsa(ss, now) {
			delete(s.m, id)
			delete(s.sentuh, id)
		}
	}
	if s.simpan != nil && now.Sub(s.sapuDB) > 10*time.Minute {
		s.sapuDB = now
		ctx, cancel := ctxSesi()
		defer cancel()
		if err := s.simpan.HapusKedaluwarsa(ctx, now.Add(-s.idle)); err != nil {
			log.Printf("hapus sesi kedaluwarsa: %v", err)
		}
	}
}
