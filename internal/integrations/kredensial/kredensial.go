// Package kredensial menyimpan kredensial bridging milik masing-masing Puskesmas (AGENTS 14): BPJS PCare/Antrean FKTP,
// SATUSEHAT, dan SISRUTE. Kredensial diisi Admin Puskesmas untuk Puskesmasnya sendiri, disimpan terenkripsi
// AES-256-GCM yang terikat ke Puskesmas dan jenis, dan tidak pernah ditampilkan ulang. A-Dinkes hanya membaca Status.
package kredensial

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Jenis kredensial.
const (
	PCare     = "pcare"
	SatuSehat = "satusehat"
	Sisrute   = "sisrute"
)

// Isian adalah satu kolom formulir kredensial.
type Isian struct {
	Nama, Label, Petunjuk string
	Rahasia               bool     // ditampilkan sebagai kolom kata sandi
	Pilihan               []string // kosong berarti teks bebas
	Wajib                 bool
}

// Definisi adalah satu jenis kredensial beserta kolomnya. Nama kolom mengikuti header/variabel resmi di koleksi
// Postman SATUSEHAT dan VCLAIM (repo referensi); kolom SISRUTE perlu konfirmasi (docs/catatan-kredensial.md).
type Definisi struct {
	Jenis, Nama, Fungsi string
	Isian               []Isian
	// URLAPI adalah alamat API tetap yang hanya ditampilkan (bukan isian). TautanDaftar dan TeksDaftar adalah tautan
	// ke platform tempat Puskesmas mendaftar atau mengambil kunci.
	URLAPI, TautanDaftar, TeksDaftar string
}

// Daftar adalah jenis kredensial yang dapat diisi Admin Puskesmas, berurutan seperti di layar.
var Daftar = []Definisi{
	{PCare, "BPJS PCare dan Antrean FKTP", "Kunjungan, rujukan FKRTL, antrean online", []Isian{
		{"cons_id", "Cons ID", "Dari BPJS Kesehatan untuk Puskesmas ini", false, nil, true},
		{"secret_key", "Secret key", "Pasangan Cons ID, untuk tanda tangan X-Signature", true, nil, true},
		{"user_key", "User key", "User key layanan PCare", true, nil, true},
		{"username", "Username PCare", "Akun PCare Puskesmas", false, nil, true},
		{"password", "Kata sandi PCare", "", true, nil, true},
		{"kode_aplikasi", "Kode aplikasi", "Kosongkan untuk 095 (PCare)", false, nil, false},
	}, "", "", ""},
	{SatuSehat, "SATUSEHAT", "Rawat jalan, UGD, farmasi, lab, imunisasi, rujukan", []Isian{
		{"organization_id", "Organization ID", "ID Organization Puskesmas di SATUSEHAT", false, nil, true},
		{"client_id", "Client ID", "", false, nil, true},
		{"client_secret", "Client secret", "", true, nil, true},
		{"lingkungan", "Lingkungan", "Sandbox untuk uji coba, Produksi untuk data sungguhan", false, []string{"Sandbox", "Produksi"}, true},
	}, "", "https://dfo.kemkes.go.id/", "Untuk mendapatkan Client ID dan Client secret, daftarkan Puskesmas ke platform SATUSEHAT melalui tautan ini."},
	{Sisrute, "SISRUTE", "Rujukan antar fasilitas", []Isian{
		{"cons_id", "Kode Faskes", "Kode fasilitas kesehatan Puskesmas di SISRUTE", false, nil, true},
		{"password", "Kata sandi", "Ketik ulang di kolom konfirmasi", true, nil, true},
	}, "https://sisrute.kemkes.go.id/api", "", ""},
}

// Cari mengembalikan definisi satu jenis.
func Cari(jenis string) (Definisi, bool) {
	for _, d := range Daftar {
		if d.Jenis == jenis {
			return d, true
		}
	}
	return Definisi{}, false
}

// Galat yang aman ditampilkan.
var (
	ErrJenis      = errors.New("jenis kredensial tidak dikenal")
	ErrTanpaKunci = errors.New("kunci enkripsi kredensial belum dipasang di server (APP_BRIDGING_KEY); hubungi Tim IT Dinkes")
	ErrBerlaku    = errors.New("tanggal berlaku sampai tidak valid (format tanggal-bulan-tahun)")
)

// IsianError menandai satu kolom yang kosong atau tidak valid.
type IsianError struct{ Label, Alasan string }

func (e IsianError) Error() string { return e.Label + " " + e.Alasan }

// Batas panjang satu isian.
const maksIsian = 512

// HariPeringatan: status "segera habis" bila masa berlaku tinggal sekian hari.
const HariPeringatan = 30

// Catatan adalah satu kredensial tersimpan (sandi berisi nonce || ciphertext).
type Catatan struct {
	Unit, Jenis   string
	Sandi         []byte
	Diubah        time.Time
	Oleh          string
	BerlakuSampai *time.Time
}

// Status adalah ringkasan tanpa isi rahasia, untuk layar Admin Puskesmas dan A-Dinkes.
type Status struct {
	Jenis, Nama   string
	Terisi        bool
	Diubah        time.Time
	Oleh          string
	BerlakuSampai *time.Time
	Kedaluwarsa   bool
	SegeraHabis   bool
	// Uji koneksi terakhir setelah kredensial terakhir diubah (tidak disimpan di basis data; hilang saat server dimulai ulang).
	UjiAda, UjiBerhasil bool
	UjiWaktu            time.Time
}

// HasilUji adalah hasil satu uji koneksi.
type HasilUji struct {
	Waktu    time.Time
	Berhasil bool
}

// Penyimpan menyimpan catatan ke basis data.
type Penyimpan interface {
	Simpan(ctx context.Context, c Catatan) error
	Muat(ctx context.Context) ([]Catatan, error)
}

// Store menyimpan catatan di memori, dengan tulis-terus ke Penyimpan bila dipasang.
type Store struct {
	mu     sync.RWMutex
	data   map[string]Catatan
	kunci  *auth.Kunci
	simpan Penyimpan
	// KunciUji: kunci enkripsi adalah kunci uji tetap (lingkungan uji tanpa APP_BRIDGING_KEY/APP_TOTP_KEY).
	KunciUji bool
	uji      map[string]HasilUji
}

// CatatUji menyimpan hasil uji koneksi terakhir satu jenis kredensial satu Puskesmas (hanya berhasil atau gagal).
func (s *Store) CatatUji(unit, jenis string, berhasil bool, waktu time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.uji == nil {
		s.uji = map[string]HasilUji{}
	}
	s.uji[kunciData(unit, jenis)] = HasilUji{Waktu: waktu, Berhasil: berhasil}
}

// NewStore membuat Store. Kunci nil berarti penyimpanan ditolak (ErrTanpaKunci).
func NewStore(k *auth.Kunci) *Store { return &Store{data: map[string]Catatan{}, kunci: k} }

// SiapEnkripsi menyatakan kunci enkripsi tersedia.
func (s *Store) SiapEnkripsi() bool { return s.kunci != nil }

// PakaiPenyimpan memuat catatan dari basis data lalu menyalakan tulis-terus.
func (s *Store) PakaiPenyimpan(ctx context.Context, p Penyimpan) error {
	rows, err := p.Muat(ctx)
	if err != nil {
		return fmt.Errorf("muat kredensial bridging: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range rows {
		s.data[kunciData(c.Unit, c.Jenis)] = c
	}
	s.simpan = p
	return nil
}

func kunciData(unit, jenis string) string { return unit + "|" + jenis }

// ikatan mengikat sandi ke Puskesmas dan jenis (data tambahan AES-GCM): sandi tidak dapat dipindah ke Puskesmas lain.
func ikatan(unit, jenis string) string { return "kredensial/v1:" + unit + ":" + jenis }

// Simpan mengenkripsi dan menyimpan kredensial satu Puskesmas. Kolom yang dikosongkan memakai nilai lama bila sudah
// pernah tersimpan (petugas cukup mengisi kolom yang berubah). Isi rahasia tidak pernah dikembalikan atau dicatat.
func (s *Store) Simpan(ctx context.Context, unit, jenis string, isian map[string]string, oleh string, berlaku *time.Time, now time.Time) error {
	def, ok := Cari(jenis)
	if !ok || unit == "" {
		return ErrJenis
	}
	if s.kunci == nil {
		return ErrTanpaKunci
	}
	lama, err := s.Baca(unit, jenis)
	if err != nil {
		return err
	}
	nilai := map[string]string{}
	for _, f := range def.Isian {
		v := strings.TrimSpace(isian[f.Nama])
		if v == "" {
			v = lama[f.Nama]
		}
		if err := periksaIsian(f, v); err != nil {
			return err
		}
		if v != "" {
			nilai[f.Nama] = v
		}
	}
	teks, err := json.Marshal(nilai)
	if err != nil {
		return fmt.Errorf("susun kredensial: %w", err)
	}
	sandi, err := s.kunci.Enkripsi(teks, ikatan(unit, jenis))
	if err != nil {
		return fmt.Errorf("enkripsi kredensial: %w", err)
	}
	c := Catatan{Unit: unit, Jenis: jenis, Sandi: sandi, Diubah: now, Oleh: oleh, BerlakuSampai: berlaku}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.simpan != nil {
		if err := s.simpan.Simpan(ctx, c); err != nil {
			return fmt.Errorf("simpan kredensial bridging: %w", err)
		}
	}
	s.data[kunciData(unit, jenis)] = c
	return nil
}

func periksaIsian(f Isian, v string) error {
	if v == "" {
		if f.Wajib {
			return IsianError{f.Label, "wajib diisi"}
		}
		return nil
	}
	if len(v) > maksIsian {
		return IsianError{f.Label, "terlalu panjang"}
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return IsianError{f.Label, "memuat karakter yang tidak diizinkan"}
		}
	}
	if len(f.Pilihan) > 0 {
		for _, p := range f.Pilihan {
			if v == p {
				return nil
			}
		}
		return IsianError{f.Label, "harus dipilih dari daftar"}
	}
	return nil
}

// Baca mendekripsi kredensial satu Puskesmas untuk pengirim bridging. Belum tersimpan: peta kosong tanpa galat.
func (s *Store) Baca(unit, jenis string) (map[string]string, error) {
	s.mu.RLock()
	c, ada := s.data[kunciData(unit, jenis)]
	s.mu.RUnlock()
	if !ada {
		return map[string]string{}, nil
	}
	if s.kunci == nil {
		return nil, ErrTanpaKunci
	}
	teks, err := s.kunci.Dekripsi(c.Sandi, ikatan(unit, jenis))
	if err != nil {
		return nil, fmt.Errorf("buka kredensial %s: %w", jenis, err)
	}
	out := map[string]string{}
	if err := json.Unmarshal(teks, &out); err != nil {
		return nil, fmt.Errorf("baca kredensial %s: %w", jenis, err)
	}
	return out, nil
}

// Status meringkas semua jenis kredensial satu Puskesmas tanpa isi rahasia.
func (s *Store) Status(unit string, now time.Time) []Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Status, 0, len(Daftar))
	for _, d := range Daftar {
		st := Status{Jenis: d.Jenis, Nama: d.Nama}
		if c, ada := s.data[kunciData(unit, d.Jenis)]; ada {
			st.Terisi, st.Diubah, st.Oleh, st.BerlakuSampai = true, c.Diubah.In(wib), c.Oleh, c.BerlakuSampai
			if b := c.BerlakuSampai; b != nil {
				akhir := time.Date(b.Year(), b.Month(), b.Day(), 23, 59, 59, 0, wib)
				st.Kedaluwarsa = now.After(akhir)
				st.SegeraHabis = !st.Kedaluwarsa && akhir.Sub(now) <= HariPeringatan*24*time.Hour
			}
			if u, ada := s.uji[kunciData(unit, d.Jenis)]; ada && u.Waktu.After(c.Diubah) {
				st.UjiAda, st.UjiBerhasil, st.UjiWaktu = true, u.Berhasil, u.Waktu.In(wib)
			}
		}
		out = append(out, st)
	}
	return out
}

// Jumlah menghitung Puskesmas yang sudah mengisi tiap jenis (untuk ringkasan A-Dinkes).
func (s *Store) Jumlah() map[string]int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := map[string]int{}
	for _, c := range s.data {
		out[c.Jenis]++
	}
	return out
}

var wib = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return l
	}
	return time.FixedZone("WIB", 7*3600)
}()

// ParseBerlaku membaca tanggal "berlaku sampai" dari formulir (YYYY-MM-DD dari input date). Kosong: tanpa batas.
func ParseBerlaku(s string) (*time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	t, err := time.ParseInLocation("2006-01-02", s, wib)
	if err != nil || t.Year() < 2000 || t.Year() > 2100 {
		return nil, ErrBerlaku
	}
	return &t, nil
}

// kunciUji dipakai hanya di lingkungan uji tanpa kunci (data dummy). Jangan isi kredensial asli di lingkungan uji.
const kunciUji = "kunci-uji-kredensial-bridging-rme-kapuas-bukan-produksi"

// KunciDari menyusun kunci enkripsi: APP_BRIDGING_KEY (32 byte base64); bila kosong diturunkan dari APP_TOTP_KEY
// dengan label terpisah; bila keduanya kosong di lingkungan uji memakai kunci uji tetap (uji=true). Produksi tanpa
// kunci: nil, sehingga penyimpanan ditolak (bukan kunci acak yang membuat sandi tak terbaca setelah mulai ulang).
func KunciDari(cfg config.Config) (k *auth.Kunci, uji bool, err error) {
	switch {
	case cfg.BridgingKey != "":
		k, err = auth.KunciDariBase64(cfg.BridgingKey)
		if err != nil {
			return nil, false, fmt.Errorf("APP_BRIDGING_KEY: %w", err)
		}
		return k, false, nil
	case cfg.TOTPKey != "":
		m := hmac.New(sha256.New, []byte(cfg.TOTPKey))
		_, _ = m.Write([]byte("rme-kapuas/kredensial-bridging/v1"))
		k, err = auth.KunciDariBase64(base64.StdEncoding.EncodeToString(m.Sum(nil)))
		if err != nil {
			return nil, false, fmt.Errorf("turunkan kunci kredensial: %w", err)
		}
		return k, false, nil
	case cfg.Staging():
		h := sha256.Sum256([]byte(kunciUji))
		k, err = auth.KunciDariBase64(base64.StdEncoding.EncodeToString(h[:]))
		if err != nil {
			return nil, false, fmt.Errorf("kunci uji kredensial: %w", err)
		}
		return k, true, nil
	}
	return nil, false, nil
}
