package apotek

import (
	"errors"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// PeranApotek adalah peran cadangan untuk jejak bila tidak ada sesi (uji unit).
const PeranApotek = "apoteker_unit"

// Handler melayani layar Farmasi Puskesmas.
type Handler struct {
	cfg config.Config
	r   *web.Renderer
	s   *Store
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, s *Store) *Handler {
	return &Handler{cfg: cfg, r: r, s: s}
}

// Routes mendaftarkan rute Apotek.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/apotek", h.antrean)
	mux.HandleFunc("GET /rme/apotek/stok", h.stok)
	mux.HandleFunc("GET /rme/apotek/resep/{vid}", h.resep)
	mux.HandleFunc("POST /rme/apotek/resep/{vid}/serahkan", h.serahkan)
}

type pageBase struct {
	web.Base
	WS    *workspace.Workspace
	All   []*workspace.Workspace
	Unit  loket.Unit
	Units []loket.Unit
	Tab   string
	Now   time.Time
	Pesan string
}

func (h *Handler) base(r *http.Request, title, tab string) pageBase {
	lk := h.s.rj.Lk
	pb := pageBase{
		Base: web.Base{Version: h.cfg.Version, Title: title, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog, Unit: lk.UnitByID(auth.UnitID(r)), Units: lk.Units, Tab: tab, Now: lk.Now(),
	}
	auth.IsiBase(r.Context(), &pb.Base)
	return pb
}

func (h *Handler) oleh(r *http.Request) audit.Pelaku { return auth.PelakuDari(r, PeranApotek) }

func (h *Handler) render(w http.ResponseWriter, status int, page string, data any) {
	if err := h.r.Render(w, status, page, "layout", data); err != nil {
		log.Printf("render %s: %v", page, err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

// BarisAntrean adalah satu resep di antrean Apotek.
type BarisAntrean struct {
	B          loket.Baris
	JumlahObat int
	Penulis    string
	Serah      *Penyerahan
}

type antreanPage struct {
	pageBase
	Baris           []BarisAntrean
	Menunggu, Sudah int
}

func (h *Handler) antrean(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Apotek", "antrean")
	d := antreanPage{pageBase: b}
	for _, x := range h.s.rj.Lk.HariIni(b.Unit, "") {
		e := h.s.rj.Get(x.K.ID)
		if !e.Selesai || len(e.Resep) == 0 {
			continue
		}
		row := BarisAntrean{B: x, JumlahObat: len(e.Resep), Penulis: x.K.Nakes}
		if e.TTD != nil {
			row.Penulis = e.TTD.Nama
		}
		if p, ok := h.s.Penyerahan(x.K.ID); ok {
			row.Serah = &p
			d.Sudah++
		} else {
			d.Menunggu++
		}
		d.Baris = append(d.Baris, row)
	}
	sort.SliceStable(d.Baris, func(i, j int) bool { return d.Baris[i].Serah == nil && d.Baris[j].Serah != nil })
	h.render(w, http.StatusOK, "apotek", d)
}

type stokPage struct {
	pageBase
	Stok []Batch
}

func (h *Handler) stok(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Stok obat", "stok")
	h.render(w, http.StatusOK, "apotek_stok", stokPage{pageBase: b, Stok: h.s.Stok(b.Unit.ID)})
}

type resepPage struct {
	pageBase
	B        loket.Baris
	E        rajal.Encounter
	Alergi   string
	Rencana  []BarisSerah
	Kurang   bool
	Serah    *Penyerahan
	Telaah   []struct{ Kode, Nama, Ket string }
	Dipilih  map[string]bool
	Penerima string
	Catatan  string
}

func (h *Handler) muat(w http.ResponseWriter, r *http.Request) (resepPage, bool) {
	b := h.base(r, "Telaah resep", "antrean")
	vid := r.PathValue("vid")
	row, ok := h.s.rj.Lk.KunjunganByID(vid)
	if !ok || h.s.rj.Lk.UnitKunjungan(vid) != b.Unit.ID {
		b.Pesan = "Resep tidak ditemukan pada Puskesmas ini."
		h.render(w, http.StatusNotFound, "apotek", antreanPage{pageBase: b})
		return resepPage{}, false
	}
	e := h.s.rj.Get(vid)
	d := resepPage{pageBase: b, B: row, E: e, Telaah: TelaahResep, Dipilih: map[string]bool{}}
	d.Alergi = strings.TrimSpace(strings.Trim(e.Fields["alergi_jenis"]+" "+e.Fields["alergi_ket"], " "))
	if p, ok := h.s.Penyerahan(vid); ok {
		d.Serah = &p
	} else {
		d.Rencana = h.s.Rencana(b.Unit.ID, e.Resep)
		for _, x := range d.Rencana {
			d.Kurang = d.Kurang || x.Kurang() > 0
		}
	}
	return d, true
}

func (h *Handler) resep(w http.ResponseWriter, r *http.Request) {
	d, ok := h.muat(w, r)
	if !ok {
		return
	}
	if !d.E.Selesai {
		d.Pesan = ErrBelumSelesai.Error() + "."
	}
	h.render(w, http.StatusOK, "apotek_resep", d)
}

func (h *Handler) serahkan(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	d, ok := h.muat(w, r)
	if !ok {
		return
	}
	q := Permintaan{Unit: d.Unit.ID, VID: d.B.K.ID, VisitedAt: d.B.K.Daftar, Resep: d.E.Resep, Telaah: r.PostForm["telaah"],
		Penerima: r.PostFormValue("penerima"), Catatan: r.PostFormValue("catatan")}
	if sess, ok := auth.FromContext(r.Context()); ok {
		q.OlehID, q.Nama, q.Peran = sess.UserID, sess.Nama, sess.Aktif.Peran
	}
	var err error
	if !d.E.Selesai {
		err = ErrBelumSelesai
	} else {
		_, err = h.s.Serahkan(r.Context(), q, h.oleh(r))
	}
	if err != nil {
		for _, t := range q.Telaah {
			d.Dipilih[t] = true
		}
		d.Penerima, d.Catatan = q.Penerima, q.Catatan
		d.Pesan = pesan(err)
		h.render(w, http.StatusUnprocessableEntity, "apotek_resep", d)
		return
	}
	http.Redirect(w, r, "/rme/apotek/resep/"+d.B.K.ID, http.StatusSeeOther) // #nosec G710 -- ID dari data kunjungan unit ini
}

func pesan(err error) string {
	for _, aman := range []error{ErrSudahDiserahkan, ErrBelumSelesai, ErrTanpaResep, ErrTelaah, ErrPenerima, ErrStokBerubah} {
		if errors.Is(err, aman) {
			m := aman.Error()
			return strings.ToUpper(m[:1]) + m[1:] + "."
		}
	}
	log.Printf("serahkan obat: %v", err)
	return "Penyerahan belum tersimpan karena gangguan. Coba lagi."
}
