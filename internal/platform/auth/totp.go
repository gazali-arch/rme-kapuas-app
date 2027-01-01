package auth

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
	"log"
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
	// calon: ID sesi -> kunci yang sedang dipasang (belum dikonfirmasi). Sengaja di memori: isinya rahasia mentah yang tidak
	// boleh masuk database tanpa enkripsi, umurnya pendek (masaCalonTOTP), dan hilang saat restart hanya membuat pemasangan
	// diulang. Berlaku selama aplikasi satu instance; untuk multi-instance (Fase 2) calon perlu dienkripsi ke PostgreSQL.
	calon map[string]calonTOTP
	// klaim menyimpan klaim kode 6 digit sekali pakai di penyimpan bersama (PostgreSQL, atomik, tahan restart). Nil (uji
	// unit tanpa database): klaim memakai terpakai di memori.
	klaim PenyimpanPercobaan
	// terpakai (hanya tanpa klaim): akun + kode -> akhir masa klaim.
	terpakai map[string]time.Time
	// gagal menghitung kode salah per ID akun (bukan per sesi), jadi login sandi ulang tidak mereset hitungan.
	// Dengan PakaiPenyimpanPercobaan hitungan ada di PostgreSQL; tanpa itu (uji unit) di memori proses (docs/catatan-totp-batas-percobaan.md).
	gagal *Limiter
	// gagalKode menghitung kode pasang salah per ID akun (5 gagal, blokir 15 menit). Terpisah dari gagal agar kode
	// TOTP yang benar tidak mereset hitungan kode pasang, dan login sandi tidak menyentuhnya. Juga hanya di memori.
	gagalKode *Limiter
	// sekarang adalah jam; nil berarti time.Now. Disuntik oleh tes.
	sekarang func() time.Time
}

// calonTOTP adalah kunci calon beserta waktu dibuatnya.
type calonTOTP struct {
	url    string
	dibuat time.Time
}

// Masa klaim kode TOTP dan umur kunci calon.
const (
	// masaKlaimKode harus lebih panjang dari masa berlaku satu kode: pustaka menerima kode periode sekarang dan satu periode
	// ke kiri dan kanan (3 x 30 detik = 90 detik). Dijaga TestMasaKlaimKodeLebihPanjangDariMasaBerlakuKode.
	masaKlaimKode = 2 * time.Minute
	masaCalonTOTP = 30 * time.Minute
	// jenisKlaimKode adalah jenis di percobaan_gagal (migrasi 00068).
	jenisKlaimKode = "totp_pakai"
)

// ErrTOTPSementara dikembalikan bila kode benar tetapi klaim kode sekali pakai tidak dapat ditulis ke penyimpan bersama.
// Gagal-tertutup: kode tidak diterima. Aman ditampilkan (gangguan sementara, bukan kode salah).
var ErrTOTPSementara = errors.New("pemeriksaan kode belum dapat dilakukan; coba lagi sebentar")

// NewTOTP membuat pengatur TOTP.
func NewTOTP(k *Kunci, penerbit string) *TOTP {
	return &TOTP{Kunci: k, Penerbit: penerbit, calon: map[string]calonTOTP{}, terpakai: map[string]time.Time{}, gagal: NewLimiter(batasKodeSalah, jendelaBlokirTOTP), gagalKode: NewLimiter(batasKodeSalah, jendelaBlokirTOTP)}
}

// klaimKode menandai kode 6 digit akun sebagai terpakai. true hanya untuk pemakai pertama dalam masaKlaimKode; false bila
// kode sudah diklaim (dipakai ulang). Atomik: dua permintaan serentak dengan kode sama menghasilkan tepat satu true
// (UPSERT satu baris di PostgreSQL; satu kunci di memori). Galat penyimpan mengembalikan ErrTOTPSementara (gagal-tertutup).
// Pemanggil sudah memastikan kode itu benar; kode salah tidak pernah diklaim.
func (t *TOTP) klaimKode(userID, kode string) (bool, error) {
	sekarang := t.waktu()
	kunci := userID + "\x00" + kode
	if t.klaim != nil {
		ctx, cancel := konteksPercobaan()
		defer cancel()
		n, err := t.klaim.Catat(ctx, jenisKlaimKode, kunci, sekarang, sekarang.Add(masaKlaimKode))
		if err != nil {
			log.Printf("klaim kode TOTP: %v", err)
			return false, ErrTOTPSementara
		}
		return n == 1, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.terpakai) > 256 {
		for k, sampai := range t.terpakai {
			if sekarang.After(sampai) {
				delete(t.terpakai, k)
			}
		}
	}
	sampai, ada := t.terpakai[kunci]
	t.terpakai[kunci] = sekarang.Add(masaKlaimKode) // pakai ulang memperpanjang jendela, sama dengan UPSERT di PostgreSQL
	return !ada || sekarang.After(sampai), nil
}

// PakaiPenyimpanPercobaan memindahkan hitungan kode TOTP salah dan kode pasang salah ke penyimpan bersama (PostgreSQL).
// Panggil sekali saat server mulai.
func (t *TOTP) PakaiPenyimpanPercobaan(p PenyimpanPercobaan) {
	t.gagal.PakaiPenyimpan("totp", p)
	t.gagalKode.PakaiPenyimpan("totp_kode", p)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.klaim = p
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
	sekarang := t.waktu()
	if c, ok := t.calon[sess.ID]; ok && sekarang.Sub(c.dibuat) <= masaCalonTOTP {
		key, err = otp.NewKeyFromURL(c.url)
	} else {
		key, err = totp.Generate(totp.GenerateOpts{Issuer: t.Penerbit, AccountName: sess.Username})
	}
	if err != nil {
		return "", "", fmt.Errorf("rahasia TOTP: %w", err)
	}
	dibuat := sekarang
	if c, ok := t.calon[sess.ID]; ok && sekarang.Sub(c.dibuat) <= masaCalonTOTP {
		dibuat = c.dibuat // memuat ulang halaman tidak memperpanjang umur calon
	}
	for id, c := range t.calon { // sesi yang berakhir tanpa konfirmasi meninggalkan calon; buang yang sudah lewat umurnya
		if sekarang.Sub(c.dibuat) > masaCalonTOTP {
			delete(t.calon, id)
		}
	}
	t.calon[sess.ID] = calonTOTP{url: key.URL(), dibuat: dibuat}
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
	c, ok := t.calon[sess.ID]
	t.mu.Unlock()
	if !ok || t.waktu().Sub(c.dibuat) > masaCalonTOTP {
		return nil, ErrKodeTOTP
	}
	key, err := otp.NewKeyFromURL(c.url)
	if err != nil {
		return nil, fmt.Errorf("rahasia TOTP: %w", err)
	}
	rahasia := key.Secret()
	if !totp.Validate(normalKode(kode), rahasia) {
		return nil, ErrKodeTOTP
	}
	// Kode pasang yang benar diklaim sebelum disimpan, jadi tidak dapat dipakai lagi untuk login atau konfirmasi ulang.
	if ok, err := t.klaimKode(sess.UserID, normalKode(kode)); err != nil {
		return nil, err
	} else if !ok {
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
	benar, dipakaiUlang := false, false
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
		benar = totp.Validate(kode, string(rahasia))
		if benar {
			// Klaim atomik: hanya satu dari beberapa permintaan serentak dengan kode yang sama yang lolos.
			klaim, err := t.klaimKode(sess.UserID, kode)
			if err != nil {
				s.audit(oleh, "FAILED_LOGIN", "totp klaim kode gagal "+sess.Username)
				return err
			}
			if !klaim {
				benar, dipakaiUlang = false, true
				s.audit(oleh, "FAILED_LOGIN", "totp kode dipakai ulang "+sess.Username)
			}
		}
	}
	if !benar {
		if !dipakaiUlang {
			s.audit(oleh, "FAILED_LOGIN", "totp kode salah "+sess.Username)
		}
		if n >= batasKodeSalah {
			s.audit(oleh, "FAILED_LOGIN", "totp diblokir "+sess.Username)
			s.Sessions.Delete(sess.ID)
		}
		return ErrKodeTOTP
	}
	t.gagal.Reset(sess.UserID)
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
