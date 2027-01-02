// Package pengaturan berisi halaman Pengaturan pribadi (tema, kepadatan, panduan) dan Administrasi Puskesmas
// (jadwal, fitur, pegawai, status koneksi). Akun bridging PCare, SATUSEHAT, dan SISRUTE milik Puskesmas diisi Admin
// Puskesmas di sini (AGENTS 14): terenkripsi, wajib konfirmasi ulang, tidak ditampilkan ulang. Kredensial tingkat
// kabupaten (Dukcapil) tetap di A-Dinkes.
package pengaturan

import (
	"context"
	"errors"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/integrations/kredensial"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/kop"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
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
	akun  *auth.Pengelola
	kred  *kredensial.Store
	kop   *kop.Store
	uji   map[string]func(ctx context.Context, unit string) error
}

// SetKredensial menyambungkan penyimpanan kredensial bridging Puskesmas (AGENTS 14).
func (h *Handler) SetKredensial(k *kredensial.Store) { h.kred = k }

// SetUji memasang fungsi uji koneksi untuk satu jenis kredensial (mis. SATUSEHAT). Jenis tanpa fungsi tidak punya tombol uji.
func (h *Handler) SetUji(jenis string, f func(ctx context.Context, unit string) error) {
	if h.uji == nil {
		h.uji = map[string]func(ctx context.Context, unit string) error{}
	}
	h.uji[jenis] = f
}

// SetPengelola mengaktifkan pengelolaan akun (butuh database).
func (h *Handler) SetPengelola(p *auth.Pengelola) { h.akun = p }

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
	mux.HandleFunc("POST /rme/pengaturan/pin", h.pinSimpan)
	mux.HandleFunc("GET /rme/admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/rme/admin/jadwal", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /rme/admin/{sub}", h.admin)
	mux.HandleFunc("GET /rme/keluar", h.keluar)
	mux.HandleFunc("GET "+auth.JalurSandi, h.sandiForm)
	mux.HandleFunc("POST "+auth.JalurSandi, h.sandiSimpan)
	mux.HandleFunc("POST /rme/admin/akun/{aksi}", h.akunAksi)
	mux.HandleFunc("POST /rme/admin/kop/{unit}", h.kopSimpan)
	mux.HandleFunc("GET /rme/admin/kop-logo/{unit}", h.kopLogo)
	mux.HandleFunc("POST /rme/admin/kredensial/{jenis}", h.kredensialSimpan)
	mux.HandleFunc("POST /rme/admin/kredensial/{jenis}/uji", h.kredensialUji)
	mux.HandleFunc("GET "+auth.JalurTOTP, h.totpForm)
	mux.HandleFunc("POST "+auth.JalurTOTP, h.totpKirim)
}

// Sub adalah satu submenu.
// Grup diisi hanya pada submenu pertama tiap kelompok, sebagai judul kelompok.
type Sub struct{ Slug, Nama, Ikon, Ringkas, Grup string }

var subPengaturan = []Sub{
	{"preferensi", "Preferensi", "sliders-horizontal", "Tema, kepadatan, dan tampilan pemeriksaan", ""},
	{"pin", "PIN tanda tangan", "key-round", "PIN 6 digit untuk menandatangani pemeriksaan", ""},
	{"panduan", "Panduan", "book-open", "Pintasan papan ketik dan alur kerja", ""},
}

var subAdmin = []Sub{
	{"jadwal", "Jadwal dan poli", "clock", "Jam pelayanan dan poli yang aktif", "Organisasi"},
	{"fitur", "Fitur Puskesmas", "toggle-right", "Saklar modul sesuai kemampuan pelayanan", ""},
	{"pegawai", "Data pegawai", "users", "Kelompok tenaga, NIP, dan nomor IHS", ""},
	{"akun", "Akun dan peran", "key-round", "Akun masuk petugas dan penugasan peran", ""},
	{"ruang", "Ruang dan bed", "building-2", "Ruang perawatan dan tempat tidur", ""},
	{"diagnosa", "Diagnosa", "database", "ICD-10 dan 144 diagnosis FKTP (lihat saja)", "Master data"},
	{"tindakan", "Tindakan dan tarif", "receipt", "Tarif retribusi Perda 1/2024 (lihat saja)", ""},
	{"obat", "Obat", "pill", "Obat Fornas dengan kode KFA (lihat saja)", ""},
	{"wilayah", "Wilayah kerja dan sarana", "map-pin", "Desa, Posyandu, sekolah, UPKDK (lihat saja)", ""},
	{"puskesmas", "Profil Puskesmas", "hospital", "Profil Puskesmas ini (lihat saja)", ""},
	{"kop", "Kop surat", "file-text", "Model dan isian kop surat yang dicetak Puskesmas ini", ""},
	{"lainnya", "Master lain", "archive", "Laboratorium, imunisasi, asuransi, dan lainnya", ""},
	{"bridging", "Monitoring bridging", "activity", "Pengiriman yang gagal dan perlu perbaikan", "Monitoring"},
	{"kredensial", "Akun bridging", "key-round", "PCare, SATUSEHAT, dan SISRUTE milik Puskesmas ini", ""},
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

	Akun       []auth.AkunUnit
	DesaUnit   []loket.DesaOpsi     // desa wilayah kerja Puskesmas ini (penugasan nakes Pustu)
	NamaDesa   map[string]string    // kode desa ke nama desa
	PosUnit    []loket.PosyanduOpsi // Posyandu wilayah kerja (penugasan kader)
	NamaPos    map[string]string    // ID Posyandu ke nama
	PeranOpsi  []peranOpsi
	NamaPeran  map[string]string
	BisaKelola bool
	AdaDB      bool
	PunyaPIN   bool   // PIN tanda tangan sudah diatur
	Berhasil   string // pesan berhasil
	SandiBaru  string // kata sandi sementara, tampil sekali
	UntukAkun  string

	Tahap     string       // tahap TOTP sesi
	Rahasia   string       // rahasia TOTP untuk diketik manual
	QR        template.URL // gambar QR PNG buatan server (data URI); aman karena bukan masukan pengguna
	KodePulih []string     // kode pemulihan, tampil sekali
	PerluKode bool         // kode pasang dari Tim IT belum dimasukkan: rahasia dan QR belum dibuat

	Pegawai   []PegawaiBaris
	TanpaIHS  int
	Kelompok  []string
	FStatus   string
	FKelompok string

	Kop KopHalaman

	Kred     []kredBaris // jenis kredensial bridging beserta statusnya (tanpa isi rahasia)
	KredSiap bool        // kunci enkripsi tersedia
	KredUji  bool        // kunci uji tetap (lingkungan uji): jangan isi kredensial asli
	KonfTOTP bool        // konfirmasi ulang memakai kode TOTP (bukan kata sandi)
}

type kredBaris struct {
	Def     kredensial.Definisi
	Status  kredensial.Status
	BisaUji bool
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
	if sess, ok := auth.FromContext(r.Context()); ok && h.auth != nil {
		d.PunyaPIN = h.auth.PunyaPIN(sess)
	}
	h.render(w, http.StatusOK, "pengaturan", d)
}

// pinSimpan mengatur PIN tanda tangan elektronik pemilik sesi (perlu kata sandi akun).
func (h *Handler) pinSimpan(w http.ResponseWriter, r *http.Request) {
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
	d := h.base(r, "Pengaturan")
	d.Judul, d.Sub, d.Menu, d.Dasar = "Pengaturan", "pin", subPengaturan, "/rme/pengaturan/"
	status := http.StatusOK
	err := h.auth.AturPIN(sess, auth.PelakuDari(r, ""), r.PostFormValue("sandi"), r.PostFormValue("pin"), r.PostFormValue("ulangi"))
	switch {
	case err == nil:
		d.Berhasil = "PIN tanda tangan tersimpan."
	case errors.Is(err, auth.ErrPINFormat) || strings.HasPrefix(err.Error(), "kata sandi") || strings.HasPrefix(err.Error(), "ulangi"):
		d.Pesan, status = strings.ToUpper(err.Error()[:1])+err.Error()[1:]+".", http.StatusUnprocessableEntity
	default:
		log.Printf("atur PIN: %v", err)
		d.Pesan, status = "PIN belum tersimpan karena gangguan. Coba lagi.", http.StatusInternalServerError
	}
	d.PunyaPIN = h.auth.PunyaPIN(sess)
	w.Header().Set("Cache-Control", "no-store")
	h.render(w, status, "pengaturan", d)
}

func (h *Handler) admin(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.FromContext(r.Context())
	if !ok || !auth.Boleh(sess.Aktif.Peran, auth.IzinAdmin) {
		http.Error(w, "Halaman administrasi hanya untuk Admin Puskesmas dan Kepala Puskesmas.", http.StatusForbidden)
		return
	}
	s, ok := cari(subAdmin, r.PathValue("sub"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	d := h.base(r, "Administrasi Puskesmas")
	d.Judul, d.Sub, d.Menu, d.Dasar = "Administrasi Puskesmas", s.Slug, menuAdmin(d.PeranAktif), "/rme/admin/"
	if s.Slug == "kredensial" && !auth.Boleh(sess.Aktif.Peran, auth.IzinKredensial) {
		http.Error(w, "Akun bridging hanya untuk Admin Puskesmas.", http.StatusForbidden)
		return
	}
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
	case "akun":
		h.isiAkun(r, &d)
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
		// Entri lama masih memuat kode ICD-10, KFA, dan No. RM pada aksi/target; samarkan saat tampil (entri tersimpan tidak diubah).
		d.Jejak = JejakTampil(h.store, d.Unit.ID, 30)
	case "bridging":
		d.Gagal = []Bridging{
			{"09.14", "Encounter SATUSEHAT", "ID IHS pasien belum ada (contoh)", "Perbaiki data pasien lalu Kirim Ulang"},
			{"09.31", "Resep SATUSEHAT", "Kode KFA obat belum dipetakan (contoh)", "Pilih obat dari daftar KFA lalu Kirim Ulang"},
			{"10.02", "Kunjungan P-Care", "Diagnosis tidak ada pada pesan (contoh)", "Lengkapi diagnosis lalu Kirim Ulang"},
		}
	case "koneksi":
		d.Koneksi = []Koneksi{
			{"SATUSEHAT", "Rawat jalan, UGD, farmasi, lab, imunisasi, CKG", "Fase 1A", "Akun Puskesmas, diisi Admin Puskesmas"},
			{"BPJS P-Care dan Antrol", "Kunjungan, antrean, rujukan", "Fase 1A", "Akun Puskesmas, diisi Admin Puskesmas"},
			{"SISRUTE", "Rujukan antar fasilitas", "Fase 1A", "Akun Puskesmas, diisi Admin Puskesmas"},
			{"CKG (ASIK/SSI)", "Cek Kesehatan Gratis, entri tunggal", "Fase 1A", "Perlu dibahas"},
			{"Dukcapil", "Verifikasi NIK saat pendaftaran", "Fase 1A", "Dikelola A-Dinkes"},
		}
	case "kredensial":
		h.isiKredensial(&d)
	case "kop":
		h.isiKop(&d)
		h.kopBerhasil(r, &d)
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
	if h.auth != nil && h.auth.KodePasangDiperlukan(sess) {
		// Tanpa kode pasang yang benar, rahasia dan QR tidak dibuat dan tidak ada di respons.
		d.PerluKode = true
	} else if (sess.Tahap == auth.TahapDaftarTOTP || sess.Tahap == auth.TahapDaftarTOTPKode) && h.auth != nil {
		rahasia, qr, err := h.auth.MulaiDaftarTOTP(sess)
		if err != nil {
			log.Printf("mulai TOTP: %v", err)
			d.Pesan = "Pemasangan belum dapat dimulai. Muat ulang halaman."
		}
		d.Rahasia = rahasia
		if strings.HasPrefix(qr, "data:image/png;base64,") {
			d.QR = template.URL(qr) // #nosec G203 -- data URI PNG dibuat server dari pustaka TOTP, bukan masukan pengguna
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
	case auth.TahapDaftarTOTP, auth.TahapDaftarTOTPKode:
		if h.auth.KodePasangDiperlukan(sess) {
			if err := h.auth.VerifikasiKodePasang(sess, oleh, kode); err != nil {
				status := http.StatusBadRequest
				if errors.Is(err, auth.ErrKodePasangDiblokir) {
					status = http.StatusTooManyRequests
				}
				h.totpHalaman(w, r, sess, status, pesanTOTP(err))
				return
			}
			// Sesi sudah bertahap "kode pasang terverifikasi"; tampilkan QR lewat GET agar muat ulang aman.
			http.Redirect(w, r, auth.JalurTOTP, http.StatusSeeOther)
			return
		}
		pulih, err := h.auth.KonfirmasiDaftarTOTP(sess, oleh, kode)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, auth.ErrTOTPSementara) {
				status = http.StatusServiceUnavailable
			}
			h.totpHalaman(w, r, sess, status, pesanTOTP(err))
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
			status := http.StatusBadRequest
			switch {
			case errors.Is(err, auth.ErrTOTPDiblokir):
				status = http.StatusTooManyRequests
			case errors.Is(err, auth.ErrTOTPSementara):
				status = http.StatusServiceUnavailable
			}
			h.totpHalaman(w, r, sess, status, pesanTOTP(err))
			return
		}
		http.Redirect(w, r, auth.Landing(sess.Aktif.Peran), http.StatusSeeOther)
	default:
		http.Redirect(w, r, auth.Landing(sess.Aktif.Peran), http.StatusSeeOther)
	}
}

func pesanTOTP(err error) string {
	if errors.Is(err, auth.ErrTOTPDiblokir) {
		return auth.PesanTOTPDiblokir
	}
	if errors.Is(err, auth.ErrKodePasang) || errors.Is(err, auth.ErrKodePasangDiperlukan) {
		return auth.PesanKodePasangTidakBerlaku
	}
	if errors.Is(err, auth.ErrKodeTOTP) {
		return "Kode tidak sesuai. Periksa jam di HP sudah benar, lalu ketik kode yang sedang tampil."
	}
	if errors.Is(err, auth.ErrTOTPSementara) {
		return "Kode belum dapat diperiksa karena gangguan sementara. Coba lagi sebentar lagi."
	}
	log.Printf("TOTP: %v", err)
	return "Kode belum dapat diperiksa karena gangguan. Coba lagi."
}

type peranOpsi struct{ Kode, Nama string }

func (h *Handler) isiAkun(r *http.Request, d *page) {
	d.AdaDB = h.akun != nil
	d.BisaKelola = auth.Boleh(d.PeranAktif, auth.IzinKelolaAkun)
	d.NamaDesa, d.NamaPos = map[string]string{}, map[string]string{}
	for _, x := range h.store.Desa {
		if x.Puskesmas == d.Unit.Nama {
			d.DesaUnit = append(d.DesaUnit, x)
			d.NamaDesa[x.Kode] = x.Nama
		}
	}
	for _, x := range h.store.PosyanduUnit(d.Unit) {
		d.PosUnit = append(d.PosUnit, x)
		d.NamaPos[x.ID] = x.Nama + " (" + d.NamaDesa[x.KodeDesa] + ")"
	}
	if h.akun == nil {
		return
	}
	ctx := r.Context()
	nama, err := auth.NamaPeran(ctx, h.akun.Pool)
	if err != nil {
		log.Printf("katalog peran: %v", err)
	}
	d.NamaPeran = nama
	for _, k := range auth.PeranBolehDitugaskanPuskesmas {
		n := nama[k]
		if n == "" {
			n = k
		}
		d.PeranOpsi = append(d.PeranOpsi, peranOpsi{k, n})
	}
	if d.Akun, err = h.akun.Daftar(ctx, d.Unit.ID); err != nil {
		log.Printf("daftar akun: %v", err)
		d.Pesan = "Daftar akun belum dapat dibaca. Coba muat ulang."
	}
}

func (h *Handler) akunAksi(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.FromContext(r.Context())
	if !ok || !auth.Boleh(sess.Aktif.Peran, auth.IzinKelolaAkun) {
		http.Error(w, "Pengelolaan akun hanya untuk Admin Puskesmas.", http.StatusForbidden)
		return
	}
	d := h.base(r, "Administrasi Puskesmas")
	d.Judul, d.Sub, d.Menu, d.Dasar = "Administrasi Puskesmas", "akun", menuAdmin(d.PeranAktif), "/rme/admin/"
	if h.akun == nil {
		http.Error(w, "Pengelolaan akun membutuhkan database.", http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca", http.StatusBadRequest)
		return
	}
	ctx, oleh := r.Context(), auth.PelakuDari(r, "")
	unit, user, peran := d.Unit.ID, r.PostFormValue("username"), r.PostFormValue("peran")
	var err error
	switch r.PathValue("aksi") {
	case "buat":
		d.SandiBaru, err = h.akun.Buat(ctx, oleh, unit, user, r.PostFormValue("nama"), peran)
		if err == nil && (r.PostFormValue("nip") != "" || r.PostFormValue("email") != "") {
			if e := h.akun.SetIdentitas(ctx, oleh, unit, user, r.PostFormValue("nip"), r.PostFormValue("email")); e != nil {
				d.Pesan = "Akun dibuat, tetapi NIP/email belum tersimpan: " + pesanAkun(e)
			}
		}
		d.Berhasil = "Akun dibuat."
	case "identitas":
		err = h.akun.SetIdentitas(ctx, oleh, unit, user, r.PostFormValue("nip"), r.PostFormValue("email"))
		d.Berhasil = "NIP dan email disimpan."
	case "tugaskan":
		err = h.akun.TugaskanPeran(ctx, oleh, unit, user, peran)
		d.Berhasil = "Peran ditambahkan."
	case "desa":
		desa := r.PostFormValue("desa")
		if !h.store.DesaDiUnit(desa, d.Unit) {
			err = errDesaLuar
		} else {
			err = h.akun.TetapkanDesaPustu(ctx, oleh, unit, user, desa)
		}
		d.Berhasil = "Desa penugasan nakes Pustu disimpan. Akun perlu masuk ulang."
	case "posyandu":
		pos := r.PostFormValue("posyandu")
		if !h.store.PosyanduDiUnit(pos, d.Unit) {
			err = errPosyanduLuar
		} else {
			err = h.akun.TetapkanPosyanduKader(ctx, oleh, unit, user, pos)
		}
		d.Berhasil = "Posyandu tempat kader bertugas disimpan. Akun perlu masuk ulang."
	case "cabut":
		err = h.akun.CabutPeran(ctx, oleh, unit, user, peran)
		d.Berhasil = "Peran dicabut."
	case "lepas":
		err = h.akun.LepasDariUnit(ctx, oleh, unit, user)
		d.Berhasil = "Akun tidak lagi bertugas di Puskesmas ini."
	case "reset":
		d.SandiBaru, err = h.akun.ResetSandi(ctx, oleh, unit, user)
		d.Berhasil = "Kata sandi direset."
	default:
		http.NotFound(w, r)
		return
	}
	status := http.StatusOK
	if err != nil {
		d.Berhasil, d.SandiBaru, d.Pesan, status = "", "", pesanAkun(err), http.StatusUnprocessableEntity
	} else if d.SandiBaru != "" {
		d.UntukAkun = strings.ToLower(strings.TrimSpace(user))
	}
	h.isiAkun(r, &d)
	w.Header().Set("Cache-Control", "no-store")
	h.render(w, status, "admin", d)
}

var (
	errDesaLuar     = errors.New("pilih desa dari wilayah kerja Puskesmas ini")
	errPosyanduLuar = errors.New("pilih Posyandu di wilayah kerja Puskesmas ini")
)

// pesanAkun meneruskan pesan validasi; gangguan teknis diganti pesan umum.
func pesanAkun(err error) string {
	for _, aman := range []error{auth.ErrPeranTidakBoleh, auth.ErrDiriSendiri, auth.ErrAkunLuar, auth.ErrAkunTidakAda,
		auth.ErrIdentitasDipakai, auth.ErrNIP, auth.ErrEmail, auth.ErrBukanNakesPustu, errDesaLuar, auth.ErrBukanKader, errPosyanduLuar} {
		if errors.Is(err, aman) {
			m := aman.Error()
			return strings.ToUpper(m[:1]) + m[1:] + "."
		}
	}
	m := err.Error()
	for _, awal := range []string{"nama pengguna", "nama lengkap", "peran ini"} {
		if strings.HasPrefix(m, awal) {
			return strings.ToUpper(m[:1]) + m[1:] + "."
		}
	}
	log.Printf("kelola akun: %v", err)
	return "Perubahan belum tersimpan karena gangguan. Coba lagi."
}

// menuAdmin menyembunyikan submenu yang tidak boleh dibuka peran aktif (Akun bridging hanya Admin Puskesmas).
func menuAdmin(peran string) []Sub {
	out := make([]Sub, 0, len(subAdmin))
	for _, s := range subAdmin {
		if s.Slug == "kredensial" && !auth.Boleh(peran, auth.IzinKredensial) {
			continue
		}
		out = append(out, s)
	}
	return out
}

func (h *Handler) isiKredensial(d *page) {
	if h.kred == nil {
		return
	}
	d.KredSiap, d.KredUji = h.kred.SiapEnkripsi(), h.kred.KunciUji
	d.KonfTOTP = h.auth != nil && h.auth.KonfirmasiPakaiTOTP()
	d.Kred = d.Kred[:0]
	st := h.kred.Status(d.Unit.ID, h.store.Now())
	for i, def := range kredensial.Daftar {
		d.Kred = append(d.Kred, kredBaris{Def: def, Status: st[i], BisaUji: h.uji[def.Jenis] != nil})
	}
}

// kredensialSimpan menyimpan kredensial bridging Puskesmas sesi (bukan dari isian formulir) setelah konfirmasi ulang.
// Isi rahasia tidak pernah dikembalikan ke halaman maupun dicatat; jejak aktivitas hanya memuat jenis dan Puskesmas.
func (h *Handler) kredensialSimpan(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.FromContext(r.Context())
	if !ok || !auth.Boleh(sess.Aktif.Peran, auth.IzinKredensial) {
		http.Error(w, "Akun bridging hanya untuk Admin Puskesmas.", http.StatusForbidden)
		return
	}
	def, ok := kredensial.Cari(r.PathValue("jenis"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	d := h.base(r, "Administrasi Puskesmas")
	d.Judul, d.Sub, d.Menu, d.Dasar = "Administrasi Puskesmas", "kredensial", menuAdmin(d.PeranAktif), "/rme/admin/"
	if h.kred == nil || h.auth == nil {
		http.Error(w, "Akun bridging belum tersedia di server ini.", http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca", http.StatusBadRequest)
		return
	}
	oleh := auth.PelakuDari(r, "admin_puskesmas")
	target := def.Jenis + " " + d.Unit.ID
	err := h.auth.KonfirmasiUlang(sess, oleh, r.PostFormValue("konfirmasi"), "kredensial_bridging")
	if err == nil {
		var berlaku *time.Time
		if berlaku, err = kredensial.ParseBerlaku(r.PostFormValue("berlaku_sampai")); err == nil {
			isian := make(map[string]string, len(def.Isian))
			for _, f := range def.Isian {
				isian[f.Nama] = r.PostFormValue(f.Nama)
			}
			if def.Jenis == kredensial.Sisrute && isian["password"] != r.PostFormValue("password_konfirmasi") {
				err = kredensial.IsianError{Label: "Konfirmasi kata sandi", Alasan: "tidak sama dengan kata sandi"}
			} else {
				err = h.kred.Simpan(r.Context(), d.Unit.ID, def.Jenis, isian, sess.Nama, berlaku, h.store.Now())
			}
		}
	}
	status := http.StatusOK
	if err != nil {
		d.Pesan, status = pesanKredensial(err), statusKredensial(err)
	} else {
		h.store.Catat(oleh, "UPDATE kredensial_bridging", target)
		d.Berhasil = def.Nama + " tersimpan. Demi keamanan, isinya tidak ditampilkan ulang."
	}
	h.isiKredensial(&d)
	w.Header().Set("Cache-Control", "no-store")
	h.render(w, status, "admin", d)
}

// statusKredensial: gangguan sementara klaim kode TOTP (konfirmasi ulang) 503; selain itu 422.
func statusKredensial(err error) int {
	if errors.Is(err, auth.ErrTOTPSementara) {
		return http.StatusServiceUnavailable
	}
	return http.StatusUnprocessableEntity
}

// pesanKredensial meneruskan pesan validasi; gangguan teknis diganti pesan umum (tanpa isi kredensial).
func pesanKredensial(err error) string {
	var ie kredensial.IsianError
	if errors.As(err, &ie) {
		return ie.Error() + "."
	}
	for _, aman := range []error{auth.ErrKonfirmasi, auth.ErrKonfirmasiDiblokir, kredensial.ErrTanpaKunci, kredensial.ErrBerlaku, kredensial.ErrJenis} {
		if errors.Is(err, aman) {
			m := aman.Error()
			return strings.ToUpper(m[:1]) + m[1:] + "."
		}
	}
	if errors.Is(err, auth.ErrTOTPSementara) {
		return "Kode konfirmasi belum dapat diperiksa karena gangguan sementara. Coba lagi sebentar lagi."
	}
	log.Printf("simpan kredensial bridging: %v", err)
	return "Kredensial belum tersimpan karena gangguan server. Coba lagi; bila tetap gagal, laporkan ke Tim IT Dinkes."
}

func (h *Handler) sudahTerisi(unit, jenis string) bool {
	for _, s := range h.kred.Status(unit, h.store.Now()) {
		if s.Jenis == jenis {
			return s.Terisi
		}
	}
	return false
}

// kredensialUji menguji koneksi satu kredensial Puskesmas sesi (hanya meminta token; tanpa data pasien) setelah konfirmasi
// ulang. Hasilnya hanya berhasil atau gagal; isi galat dari server tujuan tidak ditampilkan.
func (h *Handler) kredensialUji(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.FromContext(r.Context())
	if !ok || !auth.Boleh(sess.Aktif.Peran, auth.IzinKredensial) {
		http.Error(w, "Akun bridging hanya untuk Admin Puskesmas.", http.StatusForbidden)
		return
	}
	def, ok := kredensial.Cari(r.PathValue("jenis"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	d := h.base(r, "Administrasi Puskesmas")
	d.Judul, d.Sub, d.Menu, d.Dasar = "Administrasi Puskesmas", "kredensial", menuAdmin(d.PeranAktif), "/rme/admin/"
	if h.kred == nil || h.auth == nil {
		http.Error(w, "Akun bridging belum tersedia di server ini.", http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca", http.StatusBadRequest)
		return
	}
	oleh := auth.PelakuDari(r, "admin_puskesmas")
	target := def.Jenis + " " + d.Unit.ID
	status := http.StatusOK
	uji := h.uji[def.Jenis]
	err := h.auth.KonfirmasiUlang(sess, oleh, r.PostFormValue("konfirmasi"), "kredensial_bridging")
	switch {
	case err != nil:
		d.Pesan, status = pesanKredensial(err), statusKredensial(err)
	case uji == nil:
		d.Pesan, status = "Uji koneksi untuk "+def.Nama+" belum tersedia.", http.StatusUnprocessableEntity
	case !h.sudahTerisi(d.Unit.ID, def.Jenis):
		d.Pesan, status = "Isi dan simpan "+def.Nama+" lebih dulu sebelum menguji koneksi.", http.StatusUnprocessableEntity
	default:
		ctx, batal := context.WithTimeout(r.Context(), 20*time.Second)
		defer batal()
		galat := uji(ctx, d.Unit.ID)
		h.kred.CatatUji(d.Unit.ID, def.Jenis, galat == nil, h.store.Now())
		h.store.Catat(oleh, "TEST kredensial_bridging", target)
		if galat == nil {
			d.Berhasil = "Koneksi " + def.Nama + " berhasil."
		} else {
			d.Pesan, status = "Koneksi "+def.Nama+" gagal. Periksa isian dan masa berlakunya, lalu coba lagi.", http.StatusUnprocessableEntity
		}
	}
	h.isiKredensial(&d)
	w.Header().Set("Cache-Control", "no-store")
	h.render(w, status, "admin", d)
}

// JejakTampil mengembalikan n entri jejak terakhir unit untuk ditampilkan, dengan isi lama (kode ICD-10, KFA, No. RM)
// disamarkan. Entri tersimpan tidak diubah.
func JejakTampil(s *loket.Store, unitID string, n int) []loket.Aksi {
	return audit.SamarkanDaftar(s.Jejak(unitID, n))
}
