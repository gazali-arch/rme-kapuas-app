// Package sinkron menampilkan antrean pengiriman SATUSEHAT untuk Admin Puskesmas: status, percobaan, galat, dan
// peringatan pra-kirim. Isi payload (identitas dan diagnosis pasien) tidak ditampilkan di layar ini.
package sinkron

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/integrations/satusehat"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// Handler melayani layar Sinkronisasi SATUSEHAT.
type Handler struct {
	cfg config.Config
	r   *web.Renderer
	lk  *loket.Store
	st  *satusehat.Store
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, lk *loket.Store, st *satusehat.Store) *Handler {
	return &Handler{cfg: cfg, r: r, lk: lk, st: st}
}

// Routes mendaftarkan rute sinkronisasi (awalan /rme/admin, izin admin Puskesmas).
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/admin/bridging", h.daftar)
	mux.HandleFunc("POST /rme/admin/bridging/{id}/ulang", h.ulang)
}

type page struct {
	web.Base
	WS      *workspace.Workspace
	All     []*workspace.Workspace
	Unit    loket.Unit
	Units   []loket.Unit
	Tab     string
	Now     time.Time
	Pesan   string
	Sukses  string
	Baris   []satusehat.Pekerjaan
	Ringkas map[string]int
	Aktif   bool // pengirim terpasang
}

func (h *Handler) base(r *http.Request) page {
	p := page{
		Base: web.Base{Version: h.cfg.Version, Title: "Sinkronisasi SATUSEHAT", Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog, Unit: h.lk.UnitByID(auth.UnitID(r)), Units: h.lk.Units, Tab: "sinkron", Now: h.lk.Now(),
		Aktif: h.st.Pengirim != nil,
	}
	auth.IsiBase(r.Context(), &p.Base)
	return p
}

func (h *Handler) isi(p *page) {
	p.Baris = h.st.Daftar(p.Unit.ID)
	p.Ringkas = h.st.Ringkas(p.Unit.ID)
}

func (h *Handler) render(w http.ResponseWriter, status int, p page) {
	if err := h.r.Render(w, status, "sinkron", "layout", p); err != nil {
		log.Printf("render sinkron: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func (h *Handler) daftar(w http.ResponseWriter, r *http.Request) {
	p := h.base(r)
	h.isi(&p)
	if r.URL.Query().Get("ok") != "" {
		p.Sukses = "Pekerjaan dikembalikan ke antrean."
	}
	h.render(w, http.StatusOK, p)
}

func (h *Handler) ulang(w http.ResponseWriter, r *http.Request) {
	p := h.base(r)
	err := h.st.Ulang(r.Context(), r.PathValue("id"), p.Unit.ID)
	if err != nil {
		h.isi(&p)
		p.Pesan = "Pekerjaan belum dapat dikirim ulang."
		if errors.Is(err, satusehat.ErrTidakAda) || errors.Is(err, satusehat.ErrBukanDeadLetter) {
			m := err.Error()
			p.Pesan = strings.ToUpper(m[:1]) + m[1:] + "."
		} else {
			log.Printf("kirim ulang antrean: %v", err)
		}
		h.render(w, http.StatusUnprocessableEntity, p)
		return
	}
	h.lk.Catat(auth.PelakuDari(r, "admin_puskesmas"), "UPDATE antrean SATUSEHAT kirim ulang", r.PathValue("id"))
	http.Redirect(w, r, "/rme/admin/bridging?ok=1", http.StatusSeeOther)
}
