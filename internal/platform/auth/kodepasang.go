package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Kode pasang TOTP: kode 8 digit sekali pakai dari Tim IT. Petugas wajib memasukkannya sebelum rahasia TOTP pertama
// (atau setelah reset) dibuat dan ditampilkan, sehingga pemegang kata sandi sementara saja tidak dapat mengikat
// autentikator miliknya sendiri. Lihat docs/catatan-totp-kode-pasang.md.

// MasaBerlakuKodePasang adalah umur kode pasang sejak diterbitkan.
const MasaBerlakuKodePasang = 24 * time.Hour

// PesanKodePasangTidakBerlaku adalah pesan netral untuk semua penolakan kode pasang (salah, kedaluwarsa, sudah dipakai,
// atau tidak pernah diterbitkan), agar tidak membedakan keadaan akun.
const PesanKodePasangTidakBerlaku = "Kode pemasangan tidak berlaku. Hubungi Tim IT."

var (
	// ErrKodePasang dikembalikan untuk kode pasang yang salah, kedaluwarsa, sudah dipakai, atau tidak ada.
	ErrKodePasang = errors.New("kode pemasangan tidak berlaku")
	// ErrKodePasangDiperlukan dikembalikan bila pemasangan TOTP diminta sebelum kode pasang diverifikasi.
	ErrKodePasangDiperlukan = errors.New("kode pemasangan belum dimasukkan")
	// ErrKodePasangDiblokir dikembalikan selama akun diblokir karena terlalu banyak kode pasang salah. Kode benar pun ditolak.
	ErrKodePasangDiblokir = fmt.Errorf("kode pemasangan: %w", ErrTOTPDiblokir)
)

// KodePasang adalah baris kode pasang aktif. Hash tidak pernah dicatat atau ditampilkan.
type KodePasang struct {
	ID          int64
	Hash        string
	Kedaluwarsa time.Time
}

// PenyimpanKodePasang dipenuhi UserStore yang menyimpan kode pasang (PgUsers). UserStore tanpa antarmuka ini (memori:
// staging dan tes) memakai perilaku lama tanpa kode pasang.
type PenyimpanKodePasang interface {
	// KodePasangAktif mengembalikan kode yang belum dipakai dan belum kedaluwarsa pada waktu sekarang, bila ada.
	KodePasangAktif(userID string, sekarang time.Time) (KodePasang, bool, error)
	// PakaiKodePasang menandai kode terpakai secara atomik. true hanya untuk satu pemanggil.
	PakaiKodePasang(id int64, sekarang time.Time) (bool, error)
	// CatatGagalKodePasang menambah hitungan salah pada kode (informasi untuk Tim IT).
	CatatGagalKodePasang(id int64) error
}

var reKodePasang = regexp.MustCompile(`^[0-9]{8}$`)

// KodePasangAcak membuat kode 8 digit dari crypto/rand. rand.Int memakai penolakan sampel, jadi rentang
// 00000000..99999999 seragam tanpa bias modulo.
func KodePasangAcak() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(100_000_000))
	if err != nil {
		return "", fmt.Errorf("kode pasang acak: %w", err)
	}
	return fmt.Sprintf("%08d", n.Int64()), nil
}

// FormatKodePasang memisahkan kode menjadi dua kelompok empat digit agar mudah dibacakan.
func FormatKodePasang(k string) string {
	if len(k) != 8 {
		return k
	}
	return k[:4] + " " + k[4:]
}

// normalKodePasang membuang spasi dan tanda hubung. Hasil yang bukan tepat 8 digit tidak valid.
func normalKodePasang(k string) string {
	k = strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(k))
	return k
}

// bahanKodePasang menurunkan bahan yang di-hash Argon2id: HMAC-SHA256 dengan kunci turunan dari APP_TOTP_KEY, terikat
// ID akun. Ruang 8 digit hanya 10^8; tanpa kunci aplikasi, hash yang bocor dari database tidak dapat ditebak offline.
func bahanKodePasang(k *Kunci, userID, kode string) string {
	m := hmac.New(sha256.New, k.turunan("totp-kode-pasang/v1"))
	m.Write([]byte(userID + "|" + kode))
	return hex.EncodeToString(m.Sum(nil))
}

// HashKodePasang membuat hash yang disimpan untuk kode pasang akun userID.
func HashKodePasang(h Hasher, k *Kunci, userID, kode string) (string, error) {
	hash, err := h.Hash(bahanKodePasang(k, userID, kode))
	if err != nil {
		return "", fmt.Errorf("hash kode pasang: %w", err)
	}
	return hash, nil
}

func (t *TOTP) waktu() time.Time {
	if t.sekarang != nil {
		return t.sekarang()
	}
	return time.Now()
}

// kodePasang mengembalikan penyimpan kode pasang bila kode wajib untuk layanan ini: TOTP aktif (APP_TOTP=wajib) dan
// penyimpanan akun mendukungnya (Postgres). Selain itu perilaku lama tanpa kode (memori, APP_TOTP=mati).
func (s *Service) kodePasang() PenyimpanKodePasang {
	if s.TOTP == nil || s.TOTP.Kunci == nil {
		return nil
	}
	p, _ := s.Users.(PenyimpanKodePasang)
	return p
}

// ErrKodePasangTidakDidukung dikembalikan PeriksaPenegakanKodePasang bila TOTP aktif di produksi tetapi penyimpanan akun
// tidak dapat menegakkan kode pasang.
var ErrKodePasangTidakDidukung = errors.New("TOTP aktif tetapi penyimpanan akun tidak mendukung kode pasang; pendaftaran TOTP akan berjalan tanpa kode")

// PeriksaPenegakanKodePasang dipanggil saat server start. Bila pengatur TOTP aktif dan ada database (produksi), tetapi
// penyimpanan akun bukan PenyimpanKodePasang, kode pasang diam-diam tidak ditegakkan (fail-open); start harus ditolak.
// Tanpa database (memori: staging, tes, demo) atau TOTP mati, perilaku lama dipertahankan.
func PeriksaPenegakanKodePasang(users UserStore, totp *TOTP, adaDatabase bool) error {
	if totp == nil || totp.Kunci == nil || !adaDatabase {
		return nil
	}
	if _, ok := users.(PenyimpanKodePasang); !ok {
		return ErrKodePasangTidakDidukung
	}
	return nil
}

// KodePasangDiperlukan benar bila sesi ini sedang di tahap pasang TOTP dan kode pasang belum diverifikasi.
func (s *Service) KodePasangDiperlukan(sess Session) bool {
	return sess.Tahap == TahapDaftarTOTP && s.kodePasang() != nil
}

// VerifikasiKodePasang memeriksa kode pasang dari Tim IT. Bila benar, kode ditandai terpakai (atomik, hanya satu
// permintaan serentak yang menang) dan tahap sesi menjadi TahapDaftarTOTPKode. Kode mentah tidak disimpan di sesi,
// log, atau jejak audit. Salah dihitung per akun: 5 kali salah memblokir 15 menit, kode benar pun ditolak.
func (s *Service) VerifikasiKodePasang(sess Session, oleh audit.Pelaku, kode string) error {
	kp := s.kodePasang()
	if kp == nil {
		return errors.New("kode pemasangan tidak dipakai pada penyimpanan akun ini")
	}
	if sess.Tahap == TahapDaftarTOTPKode {
		return nil
	}
	if sess.Tahap != TahapDaftarTOTP {
		return errors.New("pemasangan TOTP tidak diperlukan")
	}
	t := s.TOTP
	// Satu percobaan dicatat sebelum kode diperiksa agar permintaan serentak tidak melewati batas; dihapus bila benar.
	if t.gagalKode.Terblokir(sess.UserID) {
		s.audit(oleh, "FAILED_LOGIN", "totp kode pasang diblokir "+sess.Username)
		return ErrKodePasangDiblokir
	}
	n := t.gagalKode.Gagal(sess.UserID)
	if n > batasKodeSalah {
		s.audit(oleh, "FAILED_LOGIN", "totp kode pasang diblokir "+sess.Username)
		return ErrKodePasangDiblokir
	}
	gagal := func(id int64) error {
		if id != 0 {
			if err := kp.CatatGagalKodePasang(id); err != nil {
				log.Printf("catat kode pasang salah: %v", err)
			}
		}
		s.audit(oleh, "FAILED_LOGIN", "totp kode pasang salah "+sess.Username)
		if n >= batasKodeSalah {
			s.audit(oleh, "FAILED_LOGIN", "totp kode pasang diblokir "+sess.Username)
		}
		return ErrKodePasang
	}
	sekarang := t.waktu()
	aktif, ada, err := kp.KodePasangAktif(sess.UserID, sekarang)
	if err != nil {
		return fmt.Errorf("baca kode pasang: %w", err)
	}
	kode = normalKodePasang(kode)
	bahan := bahanKodePasang(t.Kunci, sess.UserID, kode)
	// Verifikasi selalu dijalankan (terhadap hash pembanding bila tidak ada kode aktif) agar waktu proses tidak
	// membedakan akun yang punya kode dari yang tidak.
	hash := s.dummy
	if ada {
		hash = aktif.Hash
	}
	cocok, err := s.Hasher.Verify(bahan, hash)
	if err != nil && ada {
		return fmt.Errorf("periksa kode pasang: %w", err)
	}
	if !ada || !reKodePasang.MatchString(kode) || !cocok {
		return gagal(aktif.ID)
	}
	menang, err := kp.PakaiKodePasang(aktif.ID, sekarang)
	if err != nil {
		return fmt.Errorf("pakai kode pasang: %w", err)
	}
	if !menang {
		// Kalah balapan dari permintaan serentak, atau kedaluwarsa tepat di antara dua pembacaan.
		return gagal(0)
	}
	t.gagalKode.Reset(sess.UserID)
	s.Sessions.SetTahap(sess.ID, TahapDaftarTOTPKode)
	s.audit(oleh, "USE totp kode pasang", sess.Username)
	return nil
}
