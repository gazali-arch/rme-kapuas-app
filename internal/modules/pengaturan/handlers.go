// Package pengaturan berisi halaman Pengaturan pribadi (tema, kepadatan, panduan) dan Administrasi Puskesmas
// (jadwal, fitur, pegawai, status koneksi). Pada prototipe seluruhnya hanya-baca atau tersimpan di perambah.
// Kredensial koneksi BPJS, SATUSEHAT, SISRUTE, dan CKG TIDAK dikelola di sini (AGENTS Bagian 7.1): hanya di A-Dinkes.
package pengaturan

import (
	"log"
	"net/http"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

const unitCookie = "rme-unit"

// Handler melayani halaman pengaturan.
type Handler struct {
	cfg   config.Config
	r     *web.Renderer
	store *loket.Store
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, s *loket.Store) *Handler {
	return &Handler{cfg: cfg, r: r, store: s}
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
}

// Sub adalah satu submenu.
type Sub struct{ Slug, Nama, Ikon, Ringkas string }

var subPengaturan = []Sub{
	{"preferensi", "Preferensi", "sliders-horizontal", "Tema, kepadatan, dan tampilan pemeriksaan"},
	{"panduan", "Panduan", "book-open", "Pintasan papan ketik dan alur kerja"},
}

var subAdmin = []Sub{
	{"jadwal", "Jadwal dan poli", "clock", "Jam pelayanan dan poli yang aktif"},
	{"fitur", "Fitur Puskesmas", "toggle-right", "Saklar modul sesuai kemampuan pelayanan"},
	{"pegawai", "Pegawai dan peran", "users", "Akun, penugasan peran, dan delegasi"},
	{"ruang", "Ruang dan bed", "building-2", "Ruang perawatan dan tempat tidur"},
	{"bridging", "Monitoring bridging", "activity", "Pengiriman yang gagal dan perlu perbaikan"},
	{"koneksi", "Status koneksi", "plug", "Status SATUSEHAT, BPJS, SISRUTE, CKG (hanya lihat)"},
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
}

type poliRow struct {
	Poli  loket.Poli
	Aktif bool
}

type fiturRow struct {
	Nama, Status, Alasan string
	Aktif                bool
}

func (h *Handler) base(r *http.Request, title string) page {
	u := h.store.UnitByID("")
	if c, err := r.Cookie(unitCookie); err == nil {
		u = h.store.UnitByID(c.Value)
	}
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
