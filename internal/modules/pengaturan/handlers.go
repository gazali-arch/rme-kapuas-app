// Package pengaturan berisi halaman Pengaturan pribadi (tema, kepadatan, panduan) dan Administrasi Puskesmas
// (jadwal, fitur, pegawai, status koneksi). Pada prototipe seluruhnya hanya-baca atau tersimpan di perambah.
// Kredensial koneksi BPJS, SATUSEHAT, SISRUTE, dan CKG TIDAK dikelola di sini (AGENTS Bagian 7.1): hanya di A-Dinkes.
package pengaturan

import (
	"errors"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// Handler melayani halaman pengaturan.
type Handler struct {
	cfg   config.Config
	r     *web.Renderer
	store *loket.Store
	cat   *rajal.Catalog
	wil   *publicportal.Wilayah
	auth  *auth.Service
}

// SetAuth menyambungkan layanan akun untuk halaman ganti kata sandi.
func (h *Handler) SetAuth(a *auth.Service) { h.auth = a }

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, s *loket.Store, cat *rajal.Catalog, wil *publicportal.Wilayah) *Handler {
	return &Handler{cfg: cfg, r: r, store: s, cat: cat, wil: wil}
}

// Routes mendaftarkan rute.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/pengaturan", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/rme/pengaturan/preferensi", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /rme/pengaturan/{sub}", h.pengaturan)
	mux.HandleFunc("GET /rme/admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/rme/admin/jadwal", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /rme/admin/{sub}", h.admin)
	mux.HandleFunc("GET /rme/keluar", h.keluar)
	mux.HandleFunc("GET "+auth.JalurSandi, h.sandiForm)
	mux.HandleFunc("POST "+auth.JalurSandi, h.sandiSimpan)
	mux.HandleFunc("GET "+auth.JalurTOTP, h.totpForm)
	mux.HandleFunc("POST "+auth.JalurTOTP, h.totpKirim)
}

// Sub adalah satu submenu.
// Grup diisi hanya pada submenu pertama tiap kelompok, sebagai judul kelompok.
type Sub struct{ Slug, Nama, Ikon, Ringkas, Grup string }

var subPengaturan = []Sub{
	{"preferensi", "Preferensi", "sliders-horizontal", "Tema, kepadatan, dan tampilan pemeriksaan", ""},
	{"panduan", "Panduan", "book-open", "Pintasan papan ketik dan alur kerja", ""},
}

var subAdmin = []Sub{
	{"jadwal", "Jadwal dan poli", "clock", "Jam pelayanan dan poli yang aktif", "Organisasi"},
	{"fitur", "Fitur Puskesmas", "toggle-right", "Saklar modul sesuai kemampuan pelayanan", ""},
	{"pegawai", "Pegawai dan pengguna", "users", "Akun, penugasan peran, dan delegasi", ""},
	{"ruang", "Ruang dan bed", "building-2", "Ruang perawatan dan tempat tidur", ""},
	{"diagnosa", "Diagnosa", "database", "ICD-10 dan 144 diagnosis FKTP (lihat saja)", "Master data"},
	{"tindakan", "Tindakan dan tarif", "receipt", "Tarif retribusi Perda 1/2024 (lihat saja)", ""},
	{"obat", "Obat", "pill", "Obat Fornas dengan kode KFA (lihat saja)", ""},
	{"wilayah", "Wilayah kerja dan sarana", "map-pin", "Desa, Posyandu, sekolah, UPKDK (lihat saja)", ""},
	{"puskesmas", "Profil Puskesmas", "hospital", "Profil Puskesmas ini (lihat saja)", ""},
	{"lainnya", "Master lain", "archive", "Laboratorium, imunisasi, asuransi, dan lainnya", ""},
	{"bridging", "Monitoring bridging", "activity", "Pengiriman yang gagal dan perlu perbaikan", "Monitoring"},
	{"koneksi", "Status koneksi", "plug", "Status SATUSEHAT, BPJS, SISRUTE, CKG (hanya lihat)", ""},
	{"jejak", "Jejak aktivitas", "history", "Cuplikan audit log masuk, keluar, dan akses ditolak", ""},
}

// Koneksi adalah satu baris status koneksi eksternal (contoh).
type Koneksi struct{ Nama, Fungsi, Fase, Status string }

// Bridging adalah satu baris contoh antrean gagal kirim.
type Bridging struct{ Waktu, Jenis, Penyebab, Tindakan string }

type page struct {
	web.Base
	WS    *workspace.Workspace
	All   []*workspace.Workspace
	Unit  loket.Unit
	Units []loket.Unit
	Now   time.Time
	Judul string
	Sub   string
	Menu  []Sub
	Dasar string // awalan tautan submenu

	Poli    []poliRow
	Jam     [][2]string
	Fitur   []fiturRow
	Koneksi []Koneksi
	Gagal   []Bridging

	Q             string
	Icd           []rajal.HasilICD
	Obat          []rajal.Obat
	Dicari        bool
	JmlICD        int
	JmlObat       int
	Tarif         []tarifGrup
	Desa          []desaRow
	Kec           string
	TahunPenduduk int
	Puskes        []loket.Unit
	Jejak         []loket.Aksi
	Lain          []masterLain
	Kembali       string
	Pesan         string // galat formulir ganti kata sandi
	Wajib         bool   // kata sandi sementara wajib diganti

	Tahap     string       // tahap TOTP sesi
	Rahasia   string       // rahasia TOTP untuk diketik manual
	QR        template.URL // gambar QR PNG buatan server (data URI); aman karena bukan masukan pengguna
	KodePulih []string     // kode pemulihan, tampil sekali

	Pegawai   []PegawaiBaris
	TanpaIHS  int
	Kelompok  []string
	FStatus   string
	FKelompok string
}

type tarifGrup struct {
	Label string
	Item  []loket.Tarif
}

type desaRow struct {
	Kec, Nama, Jenis, Penduduk                         string
	Ada                                                bool
	Pustu, Poskesdes, Polindes, Posyandu, SD, SMP, SMA string
}

// angkaSarana menampilkan "–" bila datanya belum ada (nilai negatif).
func angkaSarana(n int) string {
	if n < 0 {
		return "–"
	}
	return strconv.Itoa(n)
}

type masterLain struct{ Nama, Sumber, Status string }

type poliRow struct {
	Poli  loket.Poli
	Aktif bool
}

type fiturRow struct {
	Nama, Status, Alasan string
	Aktif                bool
}

func (h *Handler) base(r *http.Request, title string) page {
	u := h.store.UnitByID(auth.UnitID(r))
	pg := page{
		Base: web.Base{Version: h.cfg.Version, Title: title, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog, Unit: u, Units: h.store.Units, Now: h.store.Now(),
	}
	auth.IsiBase(r.Context(), &pg.Base)
	return pg
}

func (h *Handler) render(w http.ResponseWriter, status int, pg string, d page) {
	if err := h.r.Render(w, status, pg, "layout", d); err != nil {
		log.Printf("render pengaturan: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func cari(daftar []Sub, slug string) (Sub, bool) {
	for _, s := range daftar {
		if s.Slug == slug {
			return s, true
		}
	}
	return Sub{}, false
}

func (h *Handler) pengaturan(w http.ResponseWriter, r *http.Request) {
	s, ok := cari(subPengaturan, r.PathValue("sub"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	d := h.base(r, "Pengaturan")
	d.Judul, d.Sub, d.Menu, d.Dasar = "Pengaturan", s.Slug, subPengaturan, "/rme/pengaturan/"
	h.render(w, http.StatusOK, "pengaturan", d)
}

func (h *Handler) admin(w http.ResponseWriter, r *http.Request) {
	s, ok := cari(subAdmin, r.PathValue("sub"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	d := h.base(r, "Administrasi Puskesmas")
	d.Judul, d.Sub, d.Menu, d.Dasar = "Administrasi Puskesmas", s.Slug, subAdmin, "/rme/admin/"
	switch s.Slug {
	case "jadwal":
		d.Jam = loket.JamPerHari()
		for _, p := range h.store.PoliUntuk(d.Unit) {
			d.Poli = append(d.Poli, poliRow{Poli: p, Aktif: true})
		}
	case "fitur":
		ranap := d.Unit.Ranap()
		d.Fitur = []fiturRow{
			{"Loket dan antrean", "Aktif", "", true},
			{"Rawat Jalan (Kunjungan Sakit)", "Aktif", "", true},
			{"Rawat Jalan (Sehat, CKG, Lainnya)", "Belum dibuat", "Menyusul di prototipe", false},
			{"UGD dan PONED", map[bool]string{true: "Aktif", false: "Tidak tersedia"}[ranap], map[bool]string{true: "Puskesmas Rawat Inap", false: "Hanya untuk Puskesmas Rawat Inap (KMK 1206/2026)"}[ranap], ranap},
			{"Rawat Inap", map[bool]string{true: "Aktif", false: "Tidak tersedia"}[ranap], map[bool]string{true: "Puskesmas Rawat Inap", false: "Hanya untuk Puskesmas Rawat Inap (KMK 1206/2026)"}[ranap], ranap},
			{"Farmasi, Laboratorium, Laporan", "Belum dibuat", "Fase 1A", false},
		}
	case "diagnosa":
		d.Q = strings.TrimSpace(r.URL.Query().Get("q"))
		d.JmlICD = h.cat.JumlahICD()
		if d.Q != "" {
			d.Dicari = true
			d.Icd = h.cat.CariICD(d.Q, 50)
		}
	case "obat":
		d.Q = strings.TrimSpace(r.URL.Query().Get("q"))
		d.JmlObat = h.cat.JumlahObat()
		if d.Q != "" {
			d.Dicari = true
			d.Obat = h.cat.CariObat(d.Q, 50)
			if len(d.Obat) > 50 {
				d.Obat = d.Obat[:50]
			}
		}
	case "tindakan":
		for _, t := range h.store.Tarif {
			if n := len(d.Tarif); n == 0 || d.Tarif[n-1].Label != t.Kelompok {
				d.Tarif = append(d.Tarif, tarifGrup{Label: t.Kelompok})
			}
			d.Tarif[len(d.Tarif)-1].Item = append(d.Tarif[len(d.Tarif)-1].Item, t)
		}
	case "wilayah":
		for _, k := range h.wil.Kecamatan {
			for _, dd := range k.Desa {
				if dd.PkmID == d.Unit.ID {
					row := desaRow{Kec: k.Nama, Nama: dd.Nama, Jenis: dd.Jenis, Penduduk: "–"}
					if th := publicportal.TahunPenduduk(dd.Penduduk, d.Now.Year()); th > 0 {
						row.Penduduk = publicportal.Ribuan(dd.Penduduk[th].Jumlah())
						d.TahunPenduduk = th
					}
					if sa := dd.Sarana; sa != nil {
						row.Ada = true
						row.Pustu, row.Poskesdes, row.Polindes, row.Posyandu = angkaSarana(sa.Pustu), angkaSarana(sa.Poskesdes), angkaSarana(sa.Polindes), angkaSarana(sa.Posyandu)
						row.SD, row.SMP, row.SMA = angkaSarana(sa.SD), angkaSarana(sa.SMP), angkaSarana(sa.SMA)
					}
					d.Desa = append(d.Desa, row)
				}
			}
		}
	case "pegawai":
		qq := r.URL.Query()
		d.Q, d.FStatus, d.FKelompok = strings.TrimSpace(qq.Get("q")), qq.Get("status"), qq.Get("kelompok")
		d.Kelompok = kelompokPegawai
		d.Pegawai = PegawaiFilter(d.FStatus, d.FKelompok, d.Q)
		for _, p := range d.Pegawai {
			if p.IHS == "" {
				d.TanpaIHS++
			}
		}
	case "puskesmas":
		// Admin Puskesmas hanya melihat unitnya sendiri. Daftar seluruh Puskesmas hanya di A-Dinkes.
		d.Puskes = []loket.Unit{d.Unit}
	case "lainnya":
		d.Lain = []masterLain{
			{"Laboratorium dan paket laboratorium", "LOINC (7 tes contoh di referensi)", "Belum dibuat (Fase 1A)"},
			{"Imunisasi", "Program imunisasi nasional", "Belum dibuat"},
			{"Asuransi dan metode pembayaran", "BPJS, umum", "Belum dibuat"},
			{"Komponen tarif", "Perda 1/2024", "Belum dibuat"},
			{"Industri farmasi dan PBF", "Katalog KFA", "Belum dibuat"},
			{"Sasaran program dan proyeksi", "Rasio sasaran dan CBR (Konfigurasi Berversi)", "Belum dibuat"},
			{"Kegiatan dan perlengkapan", "-", "Belum dibuat"},
		}
	case "jejak":
		d.Jejak = h.store.Jejak(d.Unit.ID, 30)
	case "bridging":
		d.Gagal = []Bridging{
			{"09.14", "Encounter SATUSEHAT", "ID IHS pasien belum ada (contoh)", "Perbaiki data pasien lalu Kirim Ulang"},
			{"09.31", "Resep SATUSEHAT", "Kode KFA obat belum dipetakan (contoh)", "Pilih obat dari daftar KFA lalu Kirim Ulang"},
			{"10.02", "Kunjungan P-Care", "Diagnosis tidak ada pada pesan (contoh)", "Lengkapi diagnosis lalu Kirim Ulang"},
		}
	case "koneksi":
		d.Koneksi = []Koneksi{
			{"SATUSEHAT", "Rawat jalan, UGD, farmasi, lab, imunisasi, CKG", "Fase 1A", "Dikelola A-Dinkes"},
			{"BPJS P-Care dan Antrol", "Kunjungan, antrean, rujuk balik", "Fase 1A", "Dikelola A-Dinkes"},
			{"CKG (ASIK/SSI)", "Cek Kesehatan Gratis, entri tunggal", "Fase 1A", "Dikelola A-Dinkes"},
			{"SISRUTE", "Rujukan antar fasilitas", "Belum disebut di PRD", "Perlu dibahas"},
			{"Dukcapil", "Verifikasi NIK saat pendaftaran", "Fase 1A", "Dikelola A-Dinkes"},
		}
	}
	h.render(w, http.StatusOK, "admin", d)
}

// keluar menampilkan halaman konfirmasi. Keluar sebenarnya lewat POST /keluar.
func (h *Handler) keluar(w http.ResponseWriter, r *http.Request) {
	d := h.base(r, "Keluar")
	d.Judul = "Keluar"
	d.Kembali = auth.Landing(d.PeranAktif)
	h.render(w, http.StatusOK, "keluar", d)
}

func (h *Handler) sandiForm(w http.ResponseWriter, r *http.Request) {
	d := h.base(r, "Ganti kata sandi")
	d.Judul = "Ganti kata sandi"
	if sess, ok := auth.FromContext(r.Context()); ok {
		d.Wajib = sess.WajibGantiSandi
		d.Kembali = auth.Landing(sess.Aktif.Peran)
	}
	h.render(w, http.StatusOK, "sandi", d)
}

func (h *Handler) sandiSimpan(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.FromContext(r.Context())
	if !ok || h.auth == nil {
		http.Error(w, "Sesi tidak ditemukan", http.StatusUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca", http.StatusBadRequest)
		return
	}
	baru := r.PostFormValue("baru")
	err := errors.New("ulangi kata sandi baru dengan sama persis")
	if baru == r.PostFormValue("ulangi") {
		err = h.auth.GantiSandiSendiri(sess, auth.PelakuDari(r, ""), r.PostFormValue("lama"), baru)
	}
	if err != nil {
		d := h.base(r, "Ganti kata sandi")
		d.Judul, d.Wajib, d.Kembali, d.Pesan = "Ganti kata sandi", sess.WajibGantiSandi, auth.Landing(sess.Aktif.Peran), pesanSandi(err)
		h.render(w, http.StatusBadRequest, "sandi", d)
		return
	}
	http.Redirect(w, r, auth.Landing(sess.Aktif.Peran), http.StatusSeeOther)
}

// pesanSandi hanya meneruskan pesan validasi ke layar; gangguan teknis diganti pesan umum.
func pesanSandi(err error) string {
	msg := err.Error()
	for _, aman := range []string{"kata sandi lama tidak sesuai", "kata sandi baru", "ulangi kata sandi"} {
		if strings.HasPrefix(msg, aman) {
			return strings.ToUpper(msg[:1]) + msg[1:] + "."
		}
	}
	log.Printf("ganti sandi: %v", err)
	return "Kata sandi belum tersimpan karena gangguan. Coba lagi."
}

func (h *Handler) totpHalaman(w http.ResponseWriter, r *http.Request, sess auth.Session, status int, pesan string) {
	d := h.base(r, "Verifikasi dua langkah")
	d.Judul, d.Tahap, d.Pesan = "Verifikasi dua langkah", sess.Tahap, pesan
	if sess.Tahap == auth.TahapDaftarTOTP && h.auth != nil {
		rahasia, qr, err := h.auth.MulaiDaftarTOTP(sess)
		if err != nil {
			log.Printf("mulai TOTP: %v", err)
			d.Pesan = "Pemasangan belum dapat dimulai. Muat ulang halaman."
		}
		d.Rahasia = rahasia
		if strings.HasPrefix(qr, "data:image/png;base64,") {
			d.QR = template.URL(qr) //nolint:gosec // dibuat server dari pustaka TOTP, bukan masukan pengguna
		}
	}
	h.render(w, status, "totp", d)
}

func (h *Handler) totpForm(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.FromContext(r.Context())
	if !ok {
		http.Error(w, "Sesi tidak ditemukan", http.StatusUnauthorized)
		return
	}
	if sess.Tahap == "" {
		http.Redirect(w, r, auth.Landing(sess.Aktif.Peran), http.StatusSeeOther)
		return
	}
	h.totpHalaman(w, r, sess, http.StatusOK, "")
}

func (h *Handler) totpKirim(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.FromContext(r.Context())
	if !ok || h.auth == nil {
		http.Error(w, "Sesi tidak ditemukan", http.StatusUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca", http.StatusBadRequest)
		return
	}
	kode, oleh := r.PostFormValue("kode"), auth.PelakuDari(r, "")
	switch sess.Tahap {
	case auth.TahapDaftarTOTP:
		pulih, err := h.auth.KonfirmasiDaftarTOTP(sess, oleh, kode)
		if err != nil {
			h.totpHalaman(w, r, sess, http.StatusBadRequest, pesanTOTP(err))
			return
		}
		d := h.base(r, "Kode pemulihan")
		d.Judul, d.KodePulih, d.Kembali = "Kode pemulihan", pulih, auth.Landing(sess.Aktif.Peran)
		h.render(w, http.StatusOK, "totp", d)
	case auth.TahapKodeTOTP:
		if err := h.auth.VerifikasiTOTP(sess, oleh, kode); err != nil {
			if _, masih := h.auth.Sessions.Get(sess.ID); !masih {
				http.Redirect(w, r, "/login/rme", http.StatusSeeOther)
				return
			}
			h.totpHalaman(w, r, sess, http.StatusBadRequest, pesanTOTP(err))
			return
		}
		http.Redirect(w, r, auth.Landing(sess.Aktif.Peran), http.StatusSeeOther)
	default:
		http.Redirect(w, r, auth.Landing(sess.Aktif.Peran), http.StatusSeeOther)
	}
}

func pesanTOTP(err error) string {
	if errors.Is(err, auth.ErrKodeTOTP) {
		return "Kode tidak sesuai. Periksa jam di HP sudah benar, lalu ketik kode yang sedang tampil."
	}
	log.Printf("TOTP: %v", err)
	return "Kode belum dapat diperiksa karena gangguan. Coba lagi."
}
