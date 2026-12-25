package rajal

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Addendum rekam medis (AGENTS 3.3 dan 7.4). Pemeriksaan yang sudah selesai dan ditandatangani terkunci; koreksi dan
// catatan tambahan ditulis sebagai addendum baru. Isi pemeriksaan asli dan tanda tangannya tidak berubah, jadi sidik
// SHA-256 pemeriksaan tetap sah. Addendum bersifat append-only: tidak ada jalan mengubah atau menghapusnya (di memori
// tidak ada metodenya, di database trigger menolak UPDATE, DELETE, dan TRUNCATE).
//
// Addendum adalah catatan. Ia tidak mengubah diagnosis yang dihitung Laporan (LB-1 dan lainnya); lihat
// docs/catatan-addendum.md untuk butir keputusan.

const (
	// MaksAlasanAddendum dan MaksIsiAddendum adalah batas karakter (rune), sama dengan CHECK tabel.
	MaksAlasanAddendum = 500
	MaksIsiAddendum    = 4000
	// MetodeTanpaPIN dicatat bila pemeriksa PIN tidak dipasang (uji unit tanpa layanan akun).
	MetodeTanpaPIN = "TANPA_PIN"
)

// BagianAddendum adalah satu pilihan bagian pemeriksaan yang dikoreksi.
type BagianAddendum struct{ Kode, Label string }

// DaftarBagianAddendum adalah daftar baku bagian addendum. Kode kosong berarti tanpa bagian.
var DaftarBagianAddendum = []BagianAddendum{
	{"anamnesis", "Anamnesis"},
	{"diagnosis", "Diagnosis"},
	{"resep", "Resep"},
	{"rencana", "Rencana tindak lanjut"},
	{"lain", "Lainnya"},
}

// LabelBagianAddendum mengembalikan nama bagian, atau kosong untuk kode yang tidak baku atau kosong.
func LabelBagianAddendum(kode string) string {
	for _, b := range DaftarBagianAddendum {
		if b.Kode == kode {
			return b.Label
		}
	}
	return ""
}

// Addendum adalah satu catatan koreksi atau tambahan pada pemeriksaan yang sudah selesai.
type Addendum struct {
	ID       int64
	VID      string
	Unit     string
	PasienID string
	UserID   string
	Nama     string
	Peran    string
	Waktu    time.Time
	Alasan   string
	Bagian   string // kode baku, boleh kosong
	Isi      string
	Metode   string // "PIN" bila PIN penulis diperiksa saat dibuat
	Sidik    string
	// Token adalah nonce formulir sekali pakai: kiriman ulang dengan token sama tidak menambah addendum.
	Token string
}

// BagianLabel dipakai template.
func (a Addendum) BagianLabel() string { return LabelBagianAddendum(a.Bagian) }

// SidikPendek menampilkan 12 karakter awal sidik untuk layar.
func (a Addendum) SidikPendek() string {
	if len(a.Sidik) < 12 {
		return a.Sidik
	}
	return a.Sidik[:12]
}

// Sah menyatakan sidik tersimpan masih cocok dengan isi addendum. Sidik tidak berkunci (SHA-256 biasa): ia mendeteksi
// salah ketik atau perubahan tidak sengaja, bukan pemalsuan oleh pemegang akses tulis database yang dapat menghitung
// ulang sidik. HMAC berkunci menjadi butir keputusan (docs/catatan-addendum.md).
func (a Addendum) Sah() bool { return a.Sidik != "" && a.Sidik == SidikAddendum(a) }

// SidikAddendum menghitung SHA-256 dari identitas kunjungan, pasien, unit, penulis (id, nama, peran), metode tanda tangan,
// waktu (presisi mikrodetik, sama dengan kolom database), bagian, alasan, dan isi.
func SidikAddendum(a Addendum) string {
	b, _ := json.Marshal(struct {
		VID, Pasien, Unit, User, Nama, Peran, Metode, Waktu, Bagian, Alasan, Isi string
	}{a.VID, a.PasienID, a.Unit, a.UserID, a.Nama, a.Peran, a.Metode, a.Waktu.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano),
		a.Bagian, a.Alasan, a.Isi})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// BaruTokenAddendum membuat nonce formulir acak (128 bit, heksadesimal).
func BaruTokenAddendum() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("token addendum: " + err.Error()) // crypto/rand tidak gagal pada platform yang didukung
	}
	return hex.EncodeToString(b[:])
}

// tokenSah menyatakan token berbentuk keluaran BaruTokenAddendum (32 heksadesimal).
func tokenSah(t string) bool {
	if len(t) != 32 {
		return false
	}
	_, err := hex.DecodeString(t)
	return err == nil
}

// FormAddendum adalah isian formulir addendum.
type FormAddendum struct{ Alasan, Bagian, Isi string }

// Bersih memangkas spasi tepi.
func (f FormAddendum) Bersih() FormAddendum {
	return FormAddendum{Alasan: strings.TrimSpace(f.Alasan), Bagian: strings.TrimSpace(f.Bagian), Isi: strings.TrimSpace(f.Isi)}
}

// teksAman menyatakan teks UTF-8 sah tanpa karakter kendali selain baris baru dan tab (NUL ditolak PostgreSQL).
func teksAman(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return false
		}
	}
	return true
}

// tersembunyi menyatakan karakter format yang dapat menyamarkan teks: pengatur arah dua arah (U+202A-U+202E,
// U+2066-U+2069) dan lebar nol (U+200B-U+200F, U+FEFF).
func tersembunyi(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || (r >= 0x200B && r <= 0x200F) || r == 0xFEFF
}

func memuatTersembunyi(s string) bool { return strings.ContainsFunc(s, tersembunyi) }

// ValidasiAddendum mengembalikan galat per kolom (kunci: alasan, bagian, isi) berbahasa Indonesia. Kosong bila sah.
// Isian dinilai setelah dipangkas.
func ValidasiAddendum(f FormAddendum) map[string]string {
	f = f.Bersih()
	err := map[string]string{}
	switch n := utf8.RuneCountInString(f.Alasan); {
	case n == 0:
		err["alasan"] = "Alasan addendum wajib diisi."
	case n > MaksAlasanAddendum:
		err["alasan"] = fmt.Sprintf("Alasan terlalu panjang (%d karakter); maksimal %d.", n, MaksAlasanAddendum)
	case memuatTersembunyi(f.Alasan):
		err["alasan"] = pesanTersembunyi("Alasan")
	case !teksAman(f.Alasan):
		err["alasan"] = "Alasan memuat karakter yang tidak diizinkan."
	}
	switch n := utf8.RuneCountInString(f.Isi); {
	case n == 0:
		err["isi"] = "Isi koreksi wajib diisi."
	case n > MaksIsiAddendum:
		err["isi"] = fmt.Sprintf("Isi koreksi terlalu panjang (%d karakter); maksimal %d.", n, MaksIsiAddendum)
	case memuatTersembunyi(f.Isi):
		err["isi"] = pesanTersembunyi("Isi koreksi")
	case !teksAman(f.Isi):
		err["isi"] = "Isi koreksi memuat karakter yang tidak diizinkan."
	}
	if f.Bagian != "" && LabelBagianAddendum(f.Bagian) == "" {
		err["bagian"] = "Pilih bagian dari daftar."
	}
	return err
}

func pesanTersembunyi(kolom string) string {
	return kolom + " memuat karakter pengatur arah teks atau karakter tak terlihat (mis. U+202E, U+200B) yang tidak diizinkan."
}

// Galat Store untuk addendum.
var (
	// ErrAddendumBelumSelesai: pemeriksaan masih terbuka; isiannya diubah langsung, bukan lewat addendum.
	ErrAddendumBelumSelesai = errors.New("pemeriksaan belum diselesaikan; ubah langsung di formulir, addendum hanya untuk pemeriksaan yang sudah selesai")
	// ErrAddendumTidakBerhak: kunjungan memuat data terbatas dan pemanggil tidak berhak. Pesannya netral.
	ErrAddendumTidakBerhak = errors.New("tidak berwenang menambah addendum pada kunjungan ini")
	// ErrAddendumTanpaKunjungan: ID kunjungan tidak dikenal.
	ErrAddendumTanpaKunjungan = errors.New("kunjungan tidak ditemukan")
)

// pesanAddendumArsip menjawab POST addendum untuk kunjungan di luar jendela memori (JendelaMuat, 90 hari).
const pesanAddendumArsip = "Kunjungan lebih dari 90 hari: addendum belum didukung untuk kunjungan arsip."

// pesanAddendumTidakBerhak netral: tidak menyebut jenis data yang membuat kunjungan terbatas.
const pesanAddendumTidakBerhak = "Anda tidak berwenang menambah addendum pada kunjungan ini."

// PenyimpanAddendum menyimpan addendum secara permanen. Hanya ada operasi tambah dan baca: tidak ada ubah atau hapus.
// Penyimpan yang juga mengimplementasikannya (rajal.Postgres) dipasang otomatis oleh PakaiPenyimpan.
type PenyimpanAddendum interface {
	// TambahAddendum menulis satu addendum dan mengembalikan ID-nya. visitedAt adalah waktu kunjungan (filter tanggal).
	// a.Token adalah nonce formulir: bila token itu sudah tersimpan untuk kunjungan yang sama, tidak ada baris baru;
	// yang dikembalikan adalah baris yang sudah ada dengan baru=false.
	TambahAddendum(ctx context.Context, a Addendum, visitedAt time.Time) (tersimpan Addendum, baru bool, err error)
	MuatAddendum(ctx context.Context, sejak time.Time) ([]Addendum, error)
}

// muatAddendum membaca addendum dari penyimpan, tanpa mengubah Store. Nil bila penyimpan tidak mendukung addendum.
func (s *Store) muatAddendum(ctx context.Context, p any) ([]Addendum, error) {
	pa, ok := p.(PenyimpanAddendum)
	if !ok {
		return nil, nil
	}
	daftar, err := pa.MuatAddendum(ctx, s.Nowf().Add(-loket.JendelaMuat))
	if err != nil {
		return nil, fmt.Errorf("muat addendum: %w", err)
	}
	return daftar, nil
}

// pasangAddendumLocked memasang hasil muatAddendum (pemanggil memegang s.mu).
func (s *Store) pasangAddendumLocked(p any, daftar []Addendum) {
	pa, ok := p.(PenyimpanAddendum)
	if !ok {
		return
	}
	s.add = map[string][]Addendum{}
	for _, a := range daftar {
		a.Waktu = a.Waktu.In(loket.WIB)
		s.sisipLocked(a)
	}
	s.simpanAdd = pa
}

// sisipLocked menambah addendum ke memori menurut urutan ID (urutan DB), dan mengabaikannya bila ID sudah ada.
// sisipLocked menyisipkan a berurutan ID dan melaporkan apakah a baru bagi memori (belum ada sebelumnya).
func (s *Store) sisipLocked(a Addendum) bool {
	if s.add == nil {
		s.add = map[string][]Addendum{}
	}
	d := s.add[a.VID]
	i := sort.Search(len(d), func(i int) bool { return d[i].ID >= a.ID })
	if i < len(d) && d[i].ID == a.ID {
		return false
	}
	d = append(d, Addendum{})
	copy(d[i+1:], d[i:])
	d[i] = a
	s.add[a.VID] = d
	s.addSeq = max(s.addSeq, a.ID)
	return true
}

// Addenda mengembalikan salinan addendum satu kunjungan, berurutan waktu (terlama dulu).
func (s *Store) Addenda(vid string) []Addendum {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Addendum(nil), s.add[vid]...)
}

// TambahAddendum menambah addendum pada pemeriksaan yang sudah selesai. Dari a dipakai VID, Alasan, Bagian, Isi, Token, dan
// identitas penulis (UserID, Nama, Peran, Metode); Unit, PasienID, Waktu, dan Sidik diisi di sini. Token kosong dibuatkan
// (tanpa perlindungan kirim ulang). izin (boleh nil) menilai hak atas data terbatas kunjungan itu. Pemeriksaan asli tidak
// disentuh. Jejak audit: CREATE addendum dengan target ID kunjungan, tanpa alasan dan isi; kiriman ulang dengan token
// yang sudah tersimpan mengembalikan addendum yang ada tanpa baris dan jejak baru.
//
// Kunci s.mu tidak dipegang selama penulisan database (bisa lambat sampai timeout). Urutannya: periksa di bawah kunci
// (pemeriksaan selesai, hak atas data terbatas, token sudah ada), lepas, tulis ke database, lalu ambil kunci lagi hanya
// untuk menambah ke memori. Pemeriksaan selesai terkunci permanen (trigger pemeriksaan_kunci) dan addendum append-only,
// jadi keadaan yang diperiksa tidak dapat berbalik di antara kedua langkah; penilaian hak tidak diulang sesudah
// penulisan karena baris yang sudah tersimpan tidak dapat ditarik.
func (s *Store) TambahAddendum(a Addendum, oleh audit.Pelaku, izin IzinHIV) (Addendum, error) {
	f := FormAddendum{Alasan: a.Alasan, Bagian: a.Bagian, Isi: a.Isi}.Bersih()
	if err := ValidasiAddendum(f); len(err) > 0 {
		return Addendum{}, &GalatBagian{Pesan: "Addendum belum lengkap", Err: err, Bagian: "addendum"}
	}
	row, ok := s.Lk.KunjunganByID(a.VID)
	if !ok {
		return Addendum{}, ErrAddendumTanpaKunjungan
	}
	unit := s.Lk.UnitKunjungan(a.VID)
	if a.Token == "" {
		a.Token = BaruTokenAddendum()
	}
	s.mu.Lock()
	e, ok := s.enc[a.VID]
	if !ok || !e.Selesai {
		s.mu.Unlock()
		return Addendum{}, ErrAddendumBelumSelesai
	}
	if izin != nil && KunjunganHIV(*e) && !izin(*e) {
		s.mu.Unlock()
		return Addendum{}, ErrAddendumTidakBerhak
	}
	for _, x := range s.add[a.VID] {
		if x.Token == a.Token { // kiriman ulang: sudah tersimpan
			s.mu.Unlock()
			return x, nil
		}
	}
	a.Alasan, a.Bagian, a.Isi = f.Alasan, f.Bagian, f.Isi
	a.Unit, a.PasienID = unit, row.P.ID
	a.Waktu = s.Nowf().In(loket.WIB).Truncate(time.Microsecond)
	if a.Metode == "" {
		a.Metode = MetodeTanpaPIN
	}
	a.Sidik = SidikAddendum(a)
	pa := s.simpanAdd
	if pa == nil { // tanpa database: hanya memori, tanpa I/O di bawah kunci
		a.ID = s.addSeq + 1
		s.sisipLocked(a)
		s.mu.Unlock()
		s.Lk.Catat(oleh, "CREATE addendum", a.VID)
		return a, nil
	}
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tersimpan, baru, err := pa.TambahAddendum(ctx, a, row.K.Daftar)
	if err != nil {
		return Addendum{}, fmt.Errorf("addendum belum tersimpan, coba lagi: %w", err)
	}
	tersimpan.Waktu = tersimpan.Waktu.In(loket.WIB)
	s.mu.Lock()
	baruDiMemori := s.sisipLocked(tersimpan)
	s.mu.Unlock()
	// Dicatat juga bila baris sudah ada di DB tetapi belum di memori: kiriman pertama tersimpan lalu batas waktu habis
	// (pengguna menerima 503), sehingga jejak CREATE belum pernah ditulis. Kiriman ulang yang sudah tampil tidak dicatat lagi.
	if baru || baruDiMemori {
		s.Lk.Catat(oleh, "CREATE addendum", a.VID)
	}
	return tersimpan, nil
}

// ---------- Layar ----------

// addendumView adalah data bagian Addendum pada layar periksa.
type addendumView struct {
	Daftar   []Addendum // addendum yang boleh dibaca pemakai ini
	Terbatas int        // addendum yang disembunyikan (kunjungan memuat data terbatas dan pemakai tak berhak)
	Bisa     bool       // pemakai boleh menambah addendum: tombol dan formulir tampil
	Terbuka  bool       // formulir dibuka (setelah galat)
	Bagian   []BagianAddendum
	Form     FormAddendum
	Token    string // nonce formulir sekali pakai (kolom tersembunyi)
	Err      map[string]string
	Pesan    string
	// MaksAlasan dan MaksIsi: batas karakter untuk atribut maxlength dan keterangan formulir.
	MaksAlasan, MaksIsi int
}

// bolehAddendum: sesi pemegang IzinPeriksa. Tanpa sesi (uji unit tanpa auth) diizinkan, seperti penjagaan lain di sini.
func bolehAddendum(r *http.Request) bool {
	sess, ok := auth.FromContext(r.Context())
	return !ok || auth.Boleh(sess.Aktif.Peran, auth.IzinPeriksa)
}

// viewAddendum menyusun bagian Addendum untuk pemeriksaan yang sudah selesai. boleh adalah hasil bolehHIV: pada
// kunjungan yang memuat data HIV, pemakai tak berhak hanya melihat jumlahnya (isi koreksi bisa menyebut data HIV).
func (h *Handler) viewAddendum(r *http.Request, row loket.Baris, e Encounter, boleh bool) addendumView {
	v := addendumView{Bagian: DaftarBagianAddendum, MaksAlasan: MaksAlasanAddendum, MaksIsi: MaksIsiAddendum}
	if !e.Selesai {
		return v
	}
	daftar := h.s.Addenda(row.K.ID)
	if KunjunganHIV(e) && !boleh {
		v.Terbatas = len(daftar)
		daftar = nil
	}
	v.Daftar = daftar
	v.Token = BaruTokenAddendum()
	v.Bisa = bolehAddendum(r) && (boleh || !KunjunganHIV(e)) && !ModeSehat(row.K) && !ModeCKG(row.K)
	return v
}

// addendumTolak menjawab penolakan awal dengan halaman pesan dan, untuk 403, mencatat DENIED tanpa isi.
func (h *Handler) addendumTolak(w http.ResponseWriter, r *http.Request, row loket.Baris, status int, pesan string) {
	if status == http.StatusForbidden {
		pelaku := h.oleh(r)
		id := pelaku.UserID
		if id == "" {
			id = pelaku.Username
		}
		const aksi = "tambah addendum"
		if h.redamView.perlu("DENIED|" + id + "|" + row.K.ID + "|" + aksi) {
			h.s.Lk.Catat(pelaku, "DENIED "+aksi, row.K.ID)
		}
	}
	h.kosong(w, r, status, pesan)
}

// addendumUlang menampilkan layar periksa lagi dengan galat formulir addendum. token adalah nonce kiriman tadi dan dipakai
// lagi di formulir: kiriman ulang setelah 503 (yang mungkin sudah tersimpan) tidak menambah baris. Kosong: token baru.
func (h *Handler) addendumUlang(w http.ResponseWriter, r *http.Request, row loket.Baris, b pageBase, status int, f FormAddendum, token string, err map[string]string, pesan string) {
	d := h.halaman(r, row, b)
	d.Add.Form, d.Add.Err, d.Add.Pesan, d.Add.Terbuka = f, err, pesan, true
	if tokenSah(token) {
		d.Add.Token = token
	}
	h.render(w, status, "rajal_periksa", "layout", d)
}

// addendumTambah melayani POST /rme/poli/{vid}/addendum: alasan, bagian, isi, dan PIN.
func (h *Handler) addendumTambah(w http.ResponseWriter, r *http.Request) {
	row, b, ok := h.muat(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, batasBadanSimpan)
	if err := r.ParseForm(); err != nil {
		h.kosong(w, r, http.StatusBadRequest, "Formulir tidak dapat dibaca.")
		return
	}
	if !bolehAddendum(r) {
		h.addendumTolak(w, r, row, http.StatusForbidden, pesanAddendumTidakBerhak)
		return
	}
	if ModeSehat(row.K) || ModeCKG(row.K) {
		h.kosong(w, r, http.StatusUnprocessableEntity, "Addendum untuk kunjungan Sehat dan CKG belum tersedia di prototipe.")
		return
	}
	e := h.s.Get(row.K.ID)
	if !e.Selesai {
		h.kosong(w, r, http.StatusConflict, ErrAddendumBelumSelesai.Error()+".")
		return
	}
	if KunjunganHIV(e) && !h.bolehHIVReq(r, row, e) {
		h.addendumTolak(w, r, row, http.StatusForbidden, pesanAddendumTidakBerhak)
		return
	}
	f := FormAddendum{Alasan: r.PostFormValue("alasan"), Bagian: r.PostFormValue("bagian"), Isi: r.PostFormValue("isi")}.Bersih()
	token := r.PostFormValue("token")
	if !tokenSah(token) {
		h.addendumUlang(w, r, row, b, http.StatusUnprocessableEntity, f, "", nil, "Formulir sudah kedaluwarsa. Periksa isiannya, lalu simpan lagi.")
		return
	}
	if err := ValidasiAddendum(f); len(err) > 0 {
		h.addendumUlang(w, r, row, b, http.StatusUnprocessableEntity, f, token, err, "Addendum belum lengkap. Periksa kolom yang ditandai.")
		return
	}
	ttd, err := h.tandaTangan(r, b.Unit.ID, row.P.ID)
	if err != nil {
		h.addendumUlang(w, r, row, b, http.StatusUnprocessableEntity, f, token, map[string]string{"pin": pesanTTD(err)}, "")
		return
	}
	a := Addendum{VID: row.K.ID, Alasan: f.Alasan, Bagian: f.Bagian, Isi: f.Isi, Metode: MetodeTanpaPIN, Token: token}
	pelaku := h.oleh(r)
	a.UserID, a.Peran, a.Nama = pelaku.UserID, pelaku.Peran, pelaku.Username
	if ttd != nil {
		a.UserID, a.Nama, a.Peran, a.Metode = ttd.UserID, ttd.Nama, ttd.Peran, ttd.Metode
	}
	if a.Nama == "" {
		a.Nama = a.Peran
	}
	_, err = h.s.TambahAddendum(a, pelaku, h.izinHIVReq(r, row))
	var galat *GalatBagian
	switch {
	case err == nil:
		http.Redirect(w, r, "/rme/poli/periksa/"+row.K.ID+"#addendum", http.StatusSeeOther)
	case errors.As(err, &galat):
		h.addendumUlang(w, r, row, b, http.StatusUnprocessableEntity, f, token, galat.Err, "Addendum belum lengkap. Periksa kolom yang ditandai.")
	case errors.Is(err, ErrAddendumTidakBerhak):
		h.addendumTolak(w, r, row, http.StatusForbidden, pesanAddendumTidakBerhak)
	case errors.Is(err, ErrAddendumBelumSelesai):
		h.kosong(w, r, http.StatusConflict, ErrAddendumBelumSelesai.Error()+".")
	default:
		h.addendumUlang(w, r, row, b, http.StatusServiceUnavailable, f, token, nil, "Addendum belum tersimpan karena gangguan. Coba lagi.")
	}
}

// CekArsipKunjungan dipenuhi penyimpan (rajal.Postgres) yang dapat menyebut unit kunjungan di luar jendela memori.
type CekArsipKunjungan interface {
	UnitKunjunganArsip(ctx context.Context, vid string, sebelum time.Time) (unit string, ada bool, err error)
}

// addendumRute melayani POST addendum. Kunjungan yang tidak ada di memori dan ternyata tersimpan di arsip database (lebih
// dari JendelaMuat) pada unit aktif dijawab dengan pesan yang jelas, bukan "tidak ditemukan". Selebihnya lewat jaga.
func (h *Handler) addendumRute(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	// Keberadaan kunjungan arsip hanya diungkap kepada peran pemeriksa (tanpa sesi: uji unit, peran cadangan).
	peran := peranCadangan
	if sess, ok := auth.FromContext(r.Context()); ok {
		peran = sess.Aktif.Peran
	}
	bolehPeriksa := auth.Boleh(peran, auth.IzinPeriksa)
	if _, ada := h.s.Lk.KunjunganByID(vid); !ada && bolehPeriksa && h.diArsipUnit(r, vid) {
		h.kosong(w, r, http.StatusUnprocessableEntity, pesanAddendumArsip)
		return
	}
	h.jaga(h.addendumTambah)(w, r)
}

// diArsipUnit: kunjungan vid ada di arsip database dan milik unit aktif (unit lain tetap "tidak ditemukan").
func (h *Handler) diArsipUnit(r *http.Request, vid string) bool {
	c, ok := h.Arsip.(CekArsipKunjungan)
	if !ok {
		return false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	unit, ada, err := c.UnitKunjunganArsip(ctx, vid, h.s.Nowf().Add(-loket.JendelaMuat))
	return err == nil && ada && unit == h.base(r, "Pemeriksaan").Unit.ID
}
