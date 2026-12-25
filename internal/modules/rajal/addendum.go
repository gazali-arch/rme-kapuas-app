package rajal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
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

// Sah menyatakan sidik tersimpan masih cocok dengan isi addendum.
func (a Addendum) Sah() bool { return a.Sidik != "" && a.Sidik == SidikAddendum(a) }

// SidikAddendum menghitung SHA-256 dari identitas kunjungan, pasien, penulis, waktu (presisi mikrodetik, sama dengan
// kolom database), bagian, alasan, dan isi.
func SidikAddendum(a Addendum) string {
	b, _ := json.Marshal(struct {
		VID, Pasien, User, Waktu, Bagian, Alasan, Isi string
	}{a.VID, a.PasienID, a.UserID, a.Waktu.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano), a.Bagian, a.Alasan, a.Isi})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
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
	case !teksAman(f.Alasan):
		err["alasan"] = "Alasan memuat karakter yang tidak diizinkan."
	}
	switch n := utf8.RuneCountInString(f.Isi); {
	case n == 0:
		err["isi"] = "Isi koreksi wajib diisi."
	case n > MaksIsiAddendum:
		err["isi"] = fmt.Sprintf("Isi koreksi terlalu panjang (%d karakter); maksimal %d.", n, MaksIsiAddendum)
	case !teksAman(f.Isi):
		err["isi"] = "Isi koreksi memuat karakter yang tidak diizinkan."
	}
	if f.Bagian != "" && LabelBagianAddendum(f.Bagian) == "" {
		err["bagian"] = "Pilih bagian dari daftar."
	}
	return err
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

// pesanAddendumTidakBerhak netral: tidak menyebut jenis data yang membuat kunjungan terbatas.
const pesanAddendumTidakBerhak = "Anda tidak berwenang menambah addendum pada kunjungan ini."

// PenyimpanAddendum menyimpan addendum secara permanen. Hanya ada operasi tambah dan baca: tidak ada ubah atau hapus.
// Penyimpan yang juga mengimplementasikannya (rajal.Postgres) dipasang otomatis oleh PakaiPenyimpan.
type PenyimpanAddendum interface {
	// TambahAddendum menulis satu addendum dan mengembalikan ID-nya. visitedAt adalah waktu kunjungan (filter tanggal).
	TambahAddendum(ctx context.Context, a Addendum, visitedAt time.Time) (int64, error)
	MuatAddendum(ctx context.Context, sejak time.Time) ([]Addendum, error)
}

// muatAddendumLocked memuat addendum dari penyimpan (pemanggil memegang s.mu).
func (s *Store) muatAddendumLocked(ctx context.Context, p any) error {
	pa, ok := p.(PenyimpanAddendum)
	if !ok {
		return nil
	}
	daftar, err := pa.MuatAddendum(ctx, s.Nowf().Add(-loket.JendelaMuat))
	if err != nil {
		return fmt.Errorf("muat addendum: %w", err)
	}
	s.add = map[string][]Addendum{}
	for _, a := range daftar {
		a.Waktu = a.Waktu.In(loket.WIB)
		s.add[a.VID] = append(s.add[a.VID], a)
		s.addSeq = max(s.addSeq, a.ID)
	}
	s.simpanAdd = pa
	return nil
}

// Addenda mengembalikan salinan addendum satu kunjungan, berurutan waktu (terlama dulu).
func (s *Store) Addenda(vid string) []Addendum {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Addendum(nil), s.add[vid]...)
}

// TambahAddendum menambah addendum pada pemeriksaan yang sudah selesai. Dari a dipakai VID, Alasan, Bagian, Isi, dan
// identitas penulis (UserID, Nama, Peran, Metode); Unit, PasienID, Waktu, dan Sidik diisi di sini. izin (boleh nil)
// menilai hak atas data terbatas kunjungan itu, di bawah kunci yang sama dengan penulisan. Pemeriksaan asli tidak
// disentuh. Jejak audit: CREATE addendum dengan target ID kunjungan, tanpa alasan dan isi.
func (s *Store) TambahAddendum(a Addendum, oleh audit.Pelaku, izin IzinHIV) (Addendum, error) {
	f := FormAddendum{Alasan: a.Alasan, Bagian: a.Bagian, Isi: a.Isi}.Bersih()
	if err := ValidasiAddendum(f); len(err) > 0 {
		return Addendum{}, &GalatBagian{Pesan: "Addendum belum lengkap", Err: err, Bagian: "addendum"}
	}
	row, ok := s.Lk.KunjunganByID(a.VID)
	if !ok {
		return Addendum{}, ErrAddendumTanpaKunjungan
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.enc[a.VID]
	if !ok || !e.Selesai {
		return Addendum{}, ErrAddendumBelumSelesai
	}
	if izin != nil && KunjunganHIV(*e) && !izin(*e) {
		return Addendum{}, ErrAddendumTidakBerhak
	}
	a.Alasan, a.Bagian, a.Isi = f.Alasan, f.Bagian, f.Isi
	a.Unit, a.PasienID = s.Lk.UnitKunjungan(a.VID), row.P.ID
	a.Waktu = s.Nowf().In(loket.WIB).Truncate(time.Microsecond)
	if a.Metode == "" {
		a.Metode = MetodeTanpaPIN
	}
	a.Sidik = SidikAddendum(a)
	if s.simpanAdd != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		id, err := s.simpanAdd.TambahAddendum(ctx, a, row.K.Daftar)
		if err != nil {
			return Addendum{}, fmt.Errorf("addendum belum tersimpan, coba lagi: %w", err)
		}
		a.ID = id
		s.addSeq = max(s.addSeq, id)
	} else {
		s.addSeq++
		a.ID = s.addSeq
	}
	if s.add == nil {
		s.add = map[string][]Addendum{}
	}
	s.add[a.VID] = append(s.add[a.VID], a)
	s.Lk.Catat(oleh, "CREATE addendum", a.VID)
	return a, nil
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

// addendumUlang menampilkan layar periksa lagi dengan galat formulir addendum.
func (h *Handler) addendumUlang(w http.ResponseWriter, r *http.Request, row loket.Baris, b pageBase, status int, f FormAddendum, err map[string]string, pesan string) {
	d := h.halaman(r, row, b)
	d.Add.Form, d.Add.Err, d.Add.Pesan, d.Add.Terbuka = f, err, pesan, true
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
	if err := ValidasiAddendum(f); len(err) > 0 {
		h.addendumUlang(w, r, row, b, http.StatusUnprocessableEntity, f, err, "Addendum belum lengkap. Periksa kolom yang ditandai.")
		return
	}
	ttd, err := h.tandaTangan(r, b.Unit.ID, row.P.ID)
	if err != nil {
		h.addendumUlang(w, r, row, b, http.StatusUnprocessableEntity, f, map[string]string{"pin": pesanTTD(err)}, "")
		return
	}
	a := Addendum{VID: row.K.ID, Alasan: f.Alasan, Bagian: f.Bagian, Isi: f.Isi, Metode: MetodeTanpaPIN}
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
		h.addendumUlang(w, r, row, b, http.StatusUnprocessableEntity, f, galat.Err, "Addendum belum lengkap. Periksa kolom yang ditandai.")
	case errors.Is(err, ErrAddendumTidakBerhak):
		h.addendumTolak(w, r, row, http.StatusForbidden, pesanAddendumTidakBerhak)
	case errors.Is(err, ErrAddendumBelumSelesai):
		h.kosong(w, r, http.StatusConflict, ErrAddendumBelumSelesai.Error()+".")
	default:
		h.addendumUlang(w, r, row, b, http.StatusServiceUnavailable, f, nil, "Addendum belum tersimpan karena gangguan. Coba lagi.")
	}
}
