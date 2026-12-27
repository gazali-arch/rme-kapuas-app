package auth

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Galat masuk. Pesan ke pengguna selalu netral agar tidak membocorkan keberadaan akun (AGENTS 3.7).
var (
	ErrKredensial = errors.New("kombinasi pengguna dan kata sandi tidak sesuai")
	ErrDiblokir   = errors.New("terlalu banyak percobaan; coba lagi 15 menit lagi")
	// ErrCaptcha: setelah 3 kali gagal, kode Captcha wajib diisi benar sebelum kata sandi diperiksa.
	ErrCaptcha = errors.New("kode pada gambar belum diisi atau tidak sesuai")
)

// UserStore mencari akun menurut nama pengguna, NIP, atau email (nama pengguna didahulukan). ok bernilai false bila akun tidak ada; err untuk gangguan
// penyimpanan (mis. database tidak terhubung), yang tidak boleh dianggap sebagai kata sandi salah.
type UserStore interface {
	Cari(username string) (u User, ok bool, err error)
}

// MemUsers adalah UserStore di memori (akun contoh pada prototipe).
type MemUsers struct {
	mu      sync.RWMutex
	m       map[string]User
	totp    map[string][]byte   // ID akun -> rahasia terenkripsi
	pemulih map[string][]string // ID akun -> hash kode pemulihan yang belum dipakai
	pin     map[string]string   // ID akun -> hash PIN tanda tangan
}

// NewMemUsers membuat penyimpan akun.
func NewMemUsers(users ...User) *MemUsers {
	m := &MemUsers{m: map[string]User{}, totp: map[string][]byte{}, pemulih: map[string][]string{}, pin: map[string]string{}}
	for _, u := range users {
		m.m[strings.ToLower(u.Username)] = u
		if u.PINHash != "" {
			m.pin[u.ID] = u.PINHash
		}
	}
	return m
}

// Cari mengembalikan akun menurut nama pengguna, NIP, atau email; tidak peka huruf besar. Nama pengguna didahulukan.
func (m *MemUsers) Cari(username string) (User, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	k := strings.ToLower(strings.TrimSpace(username))
	if u, ok := m.m[k]; ok {
		return u, true, nil
	}
	for _, u := range m.m {
		if k != "" && (u.NIP == k || strings.ToLower(u.Email) == k) {
			return u, true, nil
		}
	}
	return User{}, false, nil
}

// Semua mengembalikan seluruh akun (dipakai untuk menyalin akun contoh ke database).
func (m *MemUsers) Semua() []User {
	m.mu.RLock()
	defer m.mu.RUnlock()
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
	perPIN   *Limiter // kunci: ID akun; salah PIN tanda tangan
	dummy    string   // hash pembanding agar waktu proses akun tidak ada sama dengan akun ada
	Captcha  *Captcha
	// TOTP nil berarti TOTP tidak diwajibkan (lingkungan uji tanpa database).
	TOTP *TOTP
	// Audit mencatat LOGIN, FAILED_LOGIN, dan perubahan peran. Boleh nil.
	Audit func(oleh audit.Pelaku, aksi, target string)
}

// NewService membuat layanan. Memanggil Hasher sekali untuk hash pembanding.
func NewService(users UserStore, h Hasher, idle time.Duration) (*Service, error) {
	d, err := h.Hash("bukan-kata-sandi-sungguhan")
	if err != nil {
		return nil, fmt.Errorf("hash pembanding: %w", err)
	}
	return &Service{Users: users, Hasher: h, Sessions: NewSessions(idle), perUser: NewLimiter(5, 15*time.Minute), perIP: NewLimiter(30, 15*time.Minute), perPIN: NewLimiter(5, 15*time.Minute), dummy: d, Captcha: NewCaptcha()}, nil
}

// PakaiPenyimpanPercobaan memindahkan hitungan gagal masuk (per pengguna dan IP, per IP) dan salah PIN ke penyimpan
// bersama (PostgreSQL) agar tahan restart dan dibagi antar instance. Panggil sekali saat server mulai.
func (s *Service) PakaiPenyimpanPercobaan(p PenyimpanPercobaan) {
	s.perUser.PakaiPenyimpan("masuk_user", p)
	s.perIP.PakaiPenyimpan("masuk_ip", p)
	s.perPIN.PakaiPenyimpan("pin", p)
}

func (s *Service) audit(oleh audit.Pelaku, aksi, target string) {
	if s.Audit != nil {
		s.Audit(oleh, aksi, target)
	}
}

// AmbangCaptcha adalah jumlah gagal masuk sebelum Captcha wajib diisi (AGENTS 3.7).
const AmbangCaptcha = 3

// Permintaan adalah isian layar masuk.
type Permintaan struct {
	Username, Password, IP string
	UnitID                 string // Puskesmas yang dipilih (untuk jejak); boleh kosong
	CaptchaID, Captcha     string
}

func kunciMasuk(ip, username string) string {
	return ip + "|" + strings.ToLower(strings.TrimSpace(username))
}

// kanonik mengembalikan nama pengguna akun yang ditunjuk identitas masuk (nama pengguna, NIP, atau email), atau
// identitas itu sendiri bila akun tidak ada. Penghitung gagal masuk memakai nilai ini, sehingga berganti antara
// nama pengguna, NIP, dan email tidak menambah jatah percobaan.
func (s *Service) kanonik(id string) string {
	if u, ok, err := s.Users.Cari(id); err == nil && ok {
		return u.Username
	}
	return id
}

// TargetTakDikenal adalah penanda tetap target audit FAILED_LOGIN untuk identitas yang tidak ada di daftar akun
// atau saat penyimpanan akun gagal dibaca. Sengaja tanpa sidik atau hash: tanpa kunci khusus, hash dari teks yang
// diketik memungkinkan pembaca audit mengonfirmasi tebakan kata sandi terhadap himpunan kandidat kecil.
const TargetTakDikenal = "username-tidak-dikenal"

// targetGagal menentukan target audit FAILED_LOGIN dari hasil Cari yang sudah ada, tanpa menyimpan teks bebas dari
// kolom username. Akun yang dikenal dicatat dengan nama penggunanya (sudah publik di sistem; NIP atau email yang
// diketik dipetakan ke nama pengguna).
func targetGagal(u User, ok bool, errCari error) string {
	if errCari == nil && ok {
		return u.Username
	}
	return TargetTakDikenal
}

// PerluCaptcha menyatakan apakah percobaan berikutnya untuk pengguna ini dari alamat ini wajib memakai Captcha.
func (s *Service) PerluCaptcha(ip, username string) bool {
	return s.perUser.Jumlah(kunciMasuk(ip, s.kanonik(username))) >= AmbangCaptcha
}

// perluCaptchaKunci sama dengan PerluCaptcha untuk kunci limiter yang sudah dihitung (tanpa kueri akun).
func (s *Service) perluCaptchaKunci(kunci string) bool {
	return s.perUser.Jumlah(kunci) >= AmbangCaptcha
}

// Masuk memeriksa kredensial. Akun tidak ada, tidak aktif, dan kata sandi salah menghasilkan galat yang sama.
func (s *Service) Masuk(p Permintaan) (Session, error) {
	// Satu kali Cari untuk seluruh Masuk: dipakai untuk kunci limiter (nama kanonik), verifikasi, dan target audit.
	u, ok, errCari := s.Users.Cari(p.Username)
	id := p.Username
	if errCari == nil && ok {
		id = u.Username
	}
	kunci := kunciMasuk(p.IP, id)
	gagalOleh := audit.Pelaku{Peran: "-", FacilityID: p.UnitID}
	if s.perUser.Terblokir(kunci) || s.perIP.Terblokir(p.IP) {
		s.audit(gagalOleh, "FAILED_LOGIN", "diblokir "+targetGagal(u, ok, errCari))
		return Session{}, ErrDiblokir
	}
	if s.perluCaptchaKunci(kunci) && !s.Captcha.Cocok(p.CaptchaID, p.Captcha) {
		s.perUser.Gagal(kunci)
		s.perIP.Gagal(p.IP)
		s.audit(gagalOleh, "FAILED_LOGIN", "captcha "+targetGagal(u, ok, errCari))
		return Session{}, ErrCaptcha
	}
	if errCari != nil {
		return Session{}, fmt.Errorf("cari akun: %w", errCari)
	}
	hash := s.dummy
	if ok {
		hash = u.PasswordHash
	}
	benar, err := s.Hasher.Verify(p.Password, hash)
	if err != nil || !ok || !benar || !u.Aktif || len(u.Penugasan) == 0 {
		s.perUser.Gagal(kunci)
		s.perIP.Gagal(p.IP)
		s.audit(gagalOleh, "FAILED_LOGIN", targetGagal(u, ok, errCari))
		return Session{}, ErrKredensial
	}
	sess, err := s.Sessions.Create(u)
	if err != nil {
		return Session{}, fmt.Errorf("buat sesi: %w", err)
	}
	s.perUser.Reset(kunci)
	if p.UnitID != "" && !sess.BolehUnit(p.UnitID) {
		p.UnitID = sess.unitUtama() // pilihan di luar penugasan diabaikan; jejak mencatat Puskesmas yang benar
	}
	if s.TOTP != nil && perluTOTP(u) {
		sess.Tahap = TahapDaftarTOTP
		if u.PunyaTOTP {
			sess.Tahap = TahapKodeTOTP
		}
		s.Sessions.SetTahap(sess.ID, sess.Tahap)
	}
	s.audit(sess.Pelaku(p.UnitID), "LOGIN", u.Username)
	return sess, nil
}

// PenyimpanSandi dipenuhi UserStore yang dapat menyimpan kata sandi baru (dan mencabut kewajiban ganti sandi).
type PenyimpanSandi interface {
	SimpanSandi(userID, hash string) error
}

// GantiSandiSendiri dipakai petugas untuk mengganti kata sandinya sendiri (wajib saat masuk pertama).
func (s *Service) GantiSandiSendiri(sess Session, oleh audit.Pelaku, lama, baru string) error {
	ps, ok := s.Users.(PenyimpanSandi)
	if !ok {
		return errors.New("penyimpanan akun ini tidak mendukung ganti kata sandi")
	}
	u, ada, err := s.Users.Cari(sess.Username)
	if err != nil {
		return fmt.Errorf("cari akun: %w", err)
	}
	benar, err := s.Hasher.Verify(lama, u.PasswordHash)
	if err != nil || !ada || !benar {
		return errors.New("kata sandi lama tidak sesuai")
	}
	if err := SandiLayak(sess.Username, lama, baru); err != nil {
		return err
	}
	hash, err := s.Hasher.Hash(baru)
	if err != nil {
		return fmt.Errorf("hash kata sandi: %w", err)
	}
	if err := ps.SimpanSandi(u.ID, hash); err != nil {
		return fmt.Errorf("simpan kata sandi: %w", err)
	}
	s.Sessions.SelesaiGantiSandi(sess.ID)
	s.audit(oleh, "UPDATE sandi", sess.Username)
	return nil
}

// SandiLayak memeriksa kata sandi baru: minimal 10 karakter, beda dari yang lama, dan tidak memuat nama pengguna.
func SandiLayak(username, lama, baru string) error {
	switch {
	case len([]rune(baru)) < 10:
		return errors.New("kata sandi baru minimal 10 karakter")
	case baru == lama:
		return errors.New("kata sandi baru harus berbeda dari kata sandi lama")
	case strings.Contains(strings.ToLower(baru), strings.ToLower(strings.TrimSpace(username))):
		return errors.New("kata sandi baru tidak boleh memuat nama pengguna")
	}
	return nil
}

// SimpanSandi menyimpan kata sandi baru akun di memori.
func (m *MemUsers) SimpanSandi(userID, hash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, u := range m.m {
		if u.ID == userID {
			u.PasswordHash, u.WajibGantiSandi = hash, false
			m.m[k] = u
			return nil
		}
	}
	return errors.New("akun tidak ditemukan")
}

// Keluar menghapus sesi.
func (s *Service) Keluar(id string) {
	s.Sessions.Delete(id)
	if s.TOTP != nil {
		s.TOTP.HapusCalon(id)
	}
}

// CookieSesi adalah nama cookie sesi.
const CookieSesi = "rme-sesi"

// paksaSecure memaksa atribut Secure pada semua cookie yang memakai Aman. Diisi sekali saat server mulai
// (PaksaSecure); di luar staging nilainya true.
var paksaSecure atomic.Bool

// PaksaSecure menetapkan apakah cookie wajib Secure walau permintaan tampak bukan HTTPS (mis. proxy tidak
// meneruskan X-Forwarded-Proto). Panggil dengan !cfg.Staging() sebelum server menerima permintaan.
func PaksaSecure(v bool) { paksaSecure.Store(v) }

// Aman menyatakan apakah cookie harus Secure: selalu bila PaksaSecure(true) (di luar staging), selain itu bila
// permintaan datang lewat HTTPS, langsung atau melalui proxy (Caddy) yang memasang X-Forwarded-Proto. Di staging
// atribut Secure tidak dipasang pada http://127.0.0.1 karena peramban dan klien uji tidak mengirim cookie Secure
// lewat HTTP.
func Aman(r *http.Request) bool {
	return paksaSecure.Load() || r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

// Pasang menulis cookie sesi: HttpOnly dan SameSite=Strict (AGENTS 3.7); Secure bila lewat HTTPS.
func Pasang(w http.ResponseWriter, r *http.Request, sess Session) {
	http.SetCookie(w, &http.Cookie{Name: CookieSesi, Value: sess.ID, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: Aman(r)}) // #nosec G124 -- Secure mengikuti HTTPS, lihat Aman
}

// Hapus menghapus cookie sesi di peramban.
func Hapus(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: CookieSesi, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: Aman(r)}) // #nosec G124 -- Secure mengikuti HTTPS, lihat Aman
}

// Penugasan akun contoh nakes Pustu (pustu1).
const (
	DemoPustuUnit = "pkm-mantangai"
	DemoPustuDesa = "62.03.09.2005"
	DemoPosyandu  = "pos-6203092005-01"
)

// DemoPIN adalah PIN tanda tangan akun contoh (hanya lingkungan uji, ditampilkan di layar masuk uji).
const DemoPIN = "246810"

// DemoUsers membuat akun contoh untuk prototipe dengan satu kata sandi bersama. Hanya untuk lingkungan uji.
func DemoUsers(h Hasher, password string) (*MemUsers, error) {
	hash, err := h.Hash(password)
	if err != nil {
		return nil, fmt.Errorf("hash kata sandi contoh: %w", err)
	}
	pinHash, err := h.Hash(DemoPIN)
	if err != nil {
		return nil, fmt.Errorf("hash PIN contoh: %w", err)
	}
	mk := func(username, nama string, peran ...string) User {
		u := User{ID: "demo-" + username, Username: username, Nama: nama, PasswordHash: hash, PINHash: pinHash, Aktif: true}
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
		mk("apoteker1", "Apt. Contoh J", "apoteker_unit"),
		mk("lab1", "ATLM Contoh I", "lab_analyst"),
		mk("kapus1", "dr. Kepala Contoh", "kapus", "dokter"),
		mk("admin1", "Admin Puskesmas Contoh", "admin_puskesmas"),
		// Petugas Dinkes contoh dengan ruang lingkup berbeda (Brankas Arsip): perencanaan/BOK dan kepegawaian.
		User{ID: "demo-dinkes1", Username: "dinkes1", Nama: "Pengelola Data Dinkes Contoh", PasswordHash: hash, PINHash: pinHash, Aktif: true,
			Penugasan: []Penugasan{{Peran: "dinkes_bidang", Bidang: "perencanaan"}}},
		// Admin A-Dinkes contoh: satu-satunya yang dapat membuka kunci laporan terkunci (bidang admin); tanpa akses berkas bidang lain.
		User{ID: "demo-admindinkes1", Username: "admindinkes1", Nama: "Admin A-Dinkes Contoh", PasswordHash: hash, PINHash: pinHash, Aktif: true,
			Penugasan: []Penugasan{{Peran: "dinkes_bidang", Bidang: "admin"}}},
		User{ID: "demo-dinkes2", Username: "dinkes2", Nama: "Petugas Kepegawaian Dinkes Contoh", PasswordHash: hash, PINHash: pinHash, Aktif: true,
			Penugasan: []Penugasan{{Peran: "dinkes_bidang", Bidang: "kepegawaian"}}},
		// Petugas Dinkes contoh yang BELUM punya bidang (Tim IT belum menjalankan `akun bidang`): ditolak di /dinkes dan laporan.
		User{ID: "demo-dinkes0", Username: "dinkes0", Nama: "Petugas Dinkes Tanpa Bidang Contoh", PasswordHash: hash, PINHash: pinHash, Aktif: true,
			Penugasan: []Penugasan{{Peran: "dinkes_bidang"}}},
		mk("gfk1", "Petugas GFK Contoh", "gfk"),
		// Analis Labkesda contoh: peran lab_analyst yang ditugaskan di Labkesda Kabupaten, bukan di Puskesmas.
		User{ID: "demo-labkesda1", Username: "labkesda1", Nama: "ATLM Labkesda Contoh", PasswordHash: hash, PINHash: pinHash, Aktif: true,
			Penugasan: []Penugasan{{Peran: "lab_analyst", FacilityID: "labkesda-kapuas"}}},
		// Nakes Pustu contoh: satu akun per nakes, ditugaskan ke satu desa (Pulau Kaladan, wilayah Puskesmas Mantangai).
		User{ID: "demo-pustu1", Username: "pustu1", Nama: "Bd. Pustu Contoh", PasswordHash: hash, PINHash: pinHash, Aktif: true,
			Penugasan: []Penugasan{{Peran: "nakes_pustu", FacilityID: DemoPustuUnit, Desa: DemoPustuDesa}}},
		// Kader Posyandu contoh: ditugaskan di satu Posyandu (Posyandu Anggrek, Desa Pulau Kaladan).
		User{ID: "demo-kader1", Username: "kader1", Nama: "Kader Posyandu Contoh", PasswordHash: hash, PINHash: pinHash, Aktif: true,
			Penugasan: []Penugasan{{Peran: "kader_posyandu", FacilityID: DemoPustuUnit, Posyandu: DemoPosyandu}}},
		User{ID: "demo-nonaktif1", Username: "nonaktif1", Nama: "Pegawai Mutasi Contoh", PasswordHash: hash, Aktif: false, Penugasan: []Penugasan{{Peran: "dokter"}}},
	), nil
}

// RahasiaTOTP membaca rahasia TOTP akun di memori.
func (m *MemUsers) RahasiaTOTP(userID string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	b, ok := m.totp[userID]
	if !ok {
		return nil, errors.New("TOTP belum dipasang")
	}
	return b, nil
}

// SimpanTOTP menyimpan rahasia dan kode pemulihan di memori.
func (m *MemUsers) SimpanTOTP(userID string, rahasia []byte, hash []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.totp[userID], m.pemulih[userID] = rahasia, append([]string(nil), hash...)
	for k, u := range m.m {
		if u.ID == userID {
			u.PunyaTOTP = true
			m.m[k] = u
		}
	}
	return nil
}

// PakaiKodePemulihan memakai satu kode pemulihan di memori.
func (m *MemUsers) PakaiKodePemulihan(userID string, cocok func(string) bool) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, h := range m.pemulih[userID] {
		if cocok(h) {
			m.pemulih[userID] = append(m.pemulih[userID][:i], m.pemulih[userID][i+1:]...)
			return true, nil
		}
	}
	return false, nil
}
