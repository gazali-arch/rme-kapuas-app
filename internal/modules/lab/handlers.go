package lab

import (
	"errors"
	"fmt"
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

// PeranLab adalah peran cadangan untuk jejak bila tidak ada sesi (uji unit).
const PeranLab = "lab_analyst"

// Status worklist.
const (
	StatusBelum     = "belum"
	StatusSebagian  = "sebagian"
	StatusLengkap   = "lengkap"
	StatusValidasi  = "tervalidasi"
	maksFormulirLab = 16 << 10
)

// Handler melayani layar Laboratorium Puskesmas.
type Handler struct {
	cfg config.Config
	r   *web.Renderer
	s   *Store
	// PIN memeriksa PIN tanda tangan saat hasil divalidasi. nil: tanpa tanda tangan (uji unit).
	PIN rajal.PemeriksaPIN
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, s *Store) *Handler {
	return &Handler{cfg: cfg, r: r, s: s}
}

// Routes mendaftarkan rute Laboratorium.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/lab", h.worklist)
	mux.HandleFunc("GET /rme/lab/{vid}", h.hasil)
	mux.HandleFunc("POST /rme/lab/{vid}/simpan", h.simpan)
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

func (h *Handler) base(r *http.Request, title string) pageBase {
	lk := h.s.rj.Lk
	pb := pageBase{
		Base: web.Base{Version: h.cfg.Version, Title: title, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog, Unit: lk.UnitByID(auth.UnitID(r)), Units: lk.Units, Tab: "worklist", Now: lk.Now(),
	}
	auth.IsiBase(r.Context(), &pb.Base)
	return pb
}

func (h *Handler) oleh(r *http.Request) audit.Pelaku { return auth.PelakuDari(r, PeranLab) }

func (h *Handler) olehNama(r *http.Request) string {
	if sess, ok := auth.FromContext(r.Context()); ok {
		return sess.Nama
	}
	return PeranLab
}

func (h *Handler) render(w http.ResponseWriter, status int, page string, data any) {
	if err := h.r.Render(w, status, page, "layout", data); err != nil {
		log.Printf("render %s: %v", page, err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

// BarisWorklist adalah satu permintaan laboratorium.
type BarisWorklist struct {
	B       loket.Baris
	Order   []rajal.LabDef
	Terisi  int
	Status  string
	Kritis  bool
	Peminta string
}

type worklistPage struct {
	pageBase
	Baris                 []BarisWorklist
	Menunggu, Tervalidasi int
}

// status menghitung status satu permintaan.
func (s *Store) status(vid string, order []rajal.LabDef) (st string, terisi int, kritis bool) {
	h, ada := s.Hasil(vid)
	for _, d := range order {
		if x, ok := h.Nilai(d.Kode); ok {
			terisi++
			kritis = kritis || rajal.Kritis(x.Tanda)
		}
	}
	switch {
	case ada && h.Valid:
		return StatusValidasi, terisi, kritis
	case terisi == 0:
		return StatusBelum, 0, false
	case terisi < len(order):
		return StatusSebagian, terisi, kritis
	}
	return StatusLengkap, terisi, kritis
}

func (h *Handler) worklist(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Laboratorium")
	d := worklistPage{pageBase: b}
	for _, x := range h.s.rj.Lk.HariIni(b.Unit, "") {
		order := h.s.Order(x.K.ID)
		if len(order) == 0 {
			continue
		}
		row := BarisWorklist{B: x, Order: order, Peminta: x.K.Nakes}
		row.Status, row.Terisi, row.Kritis = h.s.status(x.K.ID, order)
		if row.Status == StatusValidasi {
			d.Tervalidasi++
		} else {
			d.Menunggu++
		}
		d.Baris = append(d.Baris, row)
	}
	sort.SliceStable(d.Baris, func(i, j int) bool {
		return d.Baris[i].Status != StatusValidasi && d.Baris[j].Status == StatusValidasi
	})
	h.render(w, http.StatusOK, "lab", d)
}

// Isian adalah satu baris formulir hasil.
type Isian struct {
	D       rajal.LabDef
	Nilai   string
	Tanda   string
	Kritis  bool
	Rujukan string
}

type hasilPage struct {
	pageBase
	B       loket.Baris
	Isian   []Isian
	H       Hasil
	Ada     bool
	Catatan string
	Kritis  bool
	Status  string
	Sukses  string
	PDF     string // hasil percobaan unduh PDF: "tidak" (Typst belum terpasang) atau "gagal"
	NoDok   string // nomor dokumen hasil (tercetak pada PDF)
}

func (h *Handler) muat(w http.ResponseWriter, r *http.Request) (hasilPage, bool) {
	b := h.base(r, "Hasil laboratorium")
	vid := r.PathValue("vid")
	row, ok := h.s.rj.Lk.KunjunganByID(vid)
	order := h.s.Order(vid)
	if !ok || h.s.rj.Lk.UnitKunjungan(vid) != b.Unit.ID || len(order) == 0 {
		b.Pesan = "Permintaan laboratorium tidak ditemukan pada Puskesmas ini."
		h.render(w, http.StatusNotFound, "lab", worklistPage{pageBase: b})
		return hasilPage{}, false
	}
	d := hasilPage{pageBase: b, B: row}
	d.NoDok = NomorDokumen(b.Unit, row)
	d.H, d.Ada = h.s.Hasil(vid)
	d.Catatan = d.H.Catatan
	d.Status, _, d.Kritis = h.s.status(vid, order)
	for _, o := range order {
		x, _ := d.H.Nilai(o.Kode)
		d.Isian = append(d.Isian, Isian{D: o, Nilai: x.Nilai, Tanda: x.Tanda, Kritis: rajal.Kritis(x.Tanda), Rujukan: o.TeksRujukan(row.P.JK)})
	}
	return d, true
}

func (h *Handler) hasil(w http.ResponseWriter, r *http.Request) {
	d, ok := h.muat(w, r)
	if !ok {
		return
	}
	if v := r.URL.Query().Get("pdf"); v == "tidak" || v == "gagal" {
		d.PDF = v
	}
	switch r.URL.Query().Get("ok") {
	case "simpan":
		d.Sukses = "Hasil tersimpan. Validasi bila semua hasil sudah diperiksa ulang."
	}
	h.render(w, http.StatusOK, "lab_hasil", d)
}

// simpan menyimpan hasil; bila aksi=validasi, hasil sekaligus divalidasi dengan PIN tanda tangan analis dan terkunci.
func (h *Handler) simpan(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maksFormulirLab)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	d, ok := h.muat(w, r)
	if !ok {
		return
	}
	nilai := map[string]string{}
	for i := range d.Isian {
		k := d.Isian[i].D.Kode
		nilai[k] = r.PostFormValue("n_" + k)
		d.Isian[i].Nilai = strings.TrimSpace(nilai[k])
	}
	d.Catatan = r.PostFormValue("catatan")
	gagal := func(err error) {
		d.Pesan = pesan(err)
		h.render(w, http.StatusUnprocessableEntity, "lab_hasil", d)
	}
	validasi := r.PostFormValue("aksi") == "validasi"
	if validasi && h.PIN != nil {
		sess, ok := auth.FromContext(r.Context())
		if !ok {
			gagal(rajal.ErrTanpaSesi)
			return
		}
		if err := h.PIN.CekPIN(sess, h.oleh(r), r.PostFormValue("pin")); err != nil {
			gagal(fmt.Errorf("validasi hasil lab: %w", err))
			return
		}
	}
	if _, err := h.s.Isi(r.Context(), d.B, d.Unit.ID, nilai, d.Catatan, h.olehNama(r), h.oleh(r)); err != nil {
		gagal(err)
		return
	}
	if validasi {
		if _, err := h.s.Validasi(r.Context(), d.B, h.olehNama(r), h.oleh(r)); err != nil {
			d, _ = h.muat(w, r) // hasil sudah tersimpan; tampilkan tanda terbaru
			d.Pesan = pesan(err)
			h.render(w, http.StatusUnprocessableEntity, "lab_hasil", d)
			return
		}
		http.Redirect(w, r, "/rme/lab/"+d.B.K.ID, http.StatusSeeOther) // #nosec G710 -- ID dari data kunjungan unit ini
		return
	}
	http.Redirect(w, r, "/rme/lab/"+d.B.K.ID+"?ok=simpan", http.StatusSeeOther) // #nosec G710 -- ID dari data kunjungan unit ini
}

func pesan(err error) string {
	var en ErrNilai
	if errors.As(err, &en) {
		return strings.ToUpper(en.Error()[:1]) + en.Error()[1:] + "."
	}
	if errors.Is(err, auth.ErrPINKosong) {
		return "Isi PIN tanda tangan."
	}
	for _, aman := range []error{ErrTervalidasi, ErrTanpaOrder, ErrBelumLengkap, auth.ErrPINBelumAda, auth.ErrPINSalah, auth.ErrPINDiblokir, rajal.ErrTanpaSesi} {
		if errors.Is(err, aman) {
			m := aman.Error()
			return strings.ToUpper(m[:1]) + m[1:] + "."
		}
	}
	log.Printf("hasil lab: %v", err)
	return "Hasil belum tersimpan karena gangguan. Coba lagi."
}
