package klaimjkn

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/kinerja"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// Handler melayani daftar kerja dan lembar rekap klaim non-kapitasi JKN rawat jalan.
type Handler struct {
	// Audit adalah pencatat jejak yang dipakai gagal-tertutup untuk ekspor dan bacaan data per orang.
	// nil (uji unit) memakai Lk.Catat yang hanya menulis log bila gagal.
	Audit audit.Pencatat
	cfg   config.Config
	r     *web.Renderer
	rj    *rajal.Store
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, rj *rajal.Store) *Handler {
	return &Handler{cfg: cfg, r: r, rj: rj}
}

// Routes mendaftarkan rute. Awalan /rme/klaim dikunci izin auth.IzinKlaimJKN di cmd/server.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/klaim", h.daftar)
	mux.HandleFunc("GET /rme/klaim/cetak", h.cetak)
}

type page struct {
	web.Base
	WS       *workspace.Workspace
	All      []*workspace.Workspace
	Unit     loket.Unit
	Units    []loket.Unit
	Tab      string
	Now      time.Time
	Bulan    string
	Periode  string
	Pilihan  []kinerja.PilihanBulan
	Baris    []Baris
	Ringkas  []Ringkas
	Jenis    Jenis // lembar cetak satu jenis
	Umum     []string
	Dasar    string
	Penyusun string
	Pesan    string
}

func (h *Handler) siapkan(w http.ResponseWriter, r *http.Request, judul string) (page, time.Time, bool) {
	now := h.rj.Lk.Now()
	awal, ok := kinerja.ValidAwalBulan(now, r.URL.Query().Get("bulan"))
	if !ok {
		http.Error(w, "Bulan harus satu dari 12 bulan terakhir.", http.StatusBadRequest)
		return page{}, time.Time{}, false
	}
	u := h.rj.Lk.UnitByID(auth.UnitID(r))
	d := page{
		Base: web.Base{Version: h.cfg.Version, Title: judul, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog, Unit: u, Units: h.rj.Lk.Units, Tab: "klaim", Now: now,
		Bulan: awal.Format("2006-01"), Periode: kinerja.BulanLabel(awal), Pilihan: pilihan(now),
	}
	auth.IsiBase(r.Context(), &d.Base)
	if sess, ok := auth.FromContext(r.Context()); ok {
		d.Penyusun = sess.Nama
	}
	return d, awal, true
}

func pilihan(now time.Time) []kinerja.PilihanBulan {
	now = now.In(loket.WIB)
	awal := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	out := make([]kinerja.PilihanBulan, 0, kinerja.JendelaBulan)
	for i := 0; i < kinerja.JendelaBulan; i++ {
		t := awal.AddDate(0, -i, 0)
		out = append(out, kinerja.PilihanBulan{Nilai: t.Format("2006-01"), Label: kinerja.BulanLabel(t)})
	}
	return out
}

func (h *Handler) daftar(w http.ResponseWriter, r *http.Request) {
	d, awal, ok := h.siapkan(w, r, "Klaim JKN non-kapitasi")
	if !ok {
		return
	}
	d.Baris = Susun(h.rj.Lk, h.rj, d.Unit, awal, awal.AddDate(0, 1, 0))
	d.Ringkas = Ringkasan(d.Baris)
	if !h.catatKeras(w, r, pelakuUnit(r, d.Unit.ID), "VIEW klaim JKN non-kapitasi", d.Unit.ID+" "+d.Bulan) {
		return
	}
	h.render(w, "klaim_jkn", d)
}

func (h *Handler) cetak(w http.ResponseWriter, r *http.Request) {
	d, awal, ok := h.siapkan(w, r, "Rekap klaim JKN non-kapitasi")
	if !ok {
		return
	}
	j, ok := JenisByKode(r.URL.Query().Get("jenis"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	d.Jenis, d.Umum, d.Dasar = j, BerkasUmum, DasarRegulasi
	for _, b := range Susun(h.rj.Lk, h.rj, d.Unit, awal, awal.AddDate(0, 1, 0)) {
		if b.Jenis == j.Kode {
			d.Baris = append(d.Baris, b)
		}
	}
	if !h.catatKeras(w, r, pelakuUnit(r, d.Unit.ID), "EXPORT_DATA klaim JKN non-kapitasi", j.Kode+" "+d.Unit.ID+" "+d.Bulan) {
		return
	}
	h.render(w, "klaim_jkn_cetak", d)
}

func (h *Handler) render(w http.ResponseWriter, nama string, d page) {
	w.Header().Set("Cache-Control", "no-store")
	if err := h.r.Render(w, http.StatusOK, nama, "layout", d); err != nil {
		log.Printf("render %s: %v", nama, err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

// catatKeras mencatat jejak sebelum data apa pun ditulis ke w. Bila jejak tidak tertulis, permintaan dijawab 500
// tanpa data dan false dikembalikan (gagal-tertutup). Tanpa Audit (uji unit) dipakai pencatatan lama yang hanya
// menulis log bila gagal.
func (h *Handler) catatKeras(w http.ResponseWriter, r *http.Request, oleh audit.Pelaku, aksi, target string) bool {
	if h.Audit == nil {
		h.rj.Lk.Catat(oleh, aksi, target)
		return true
	}
	if err := audit.CatatKeras(context.WithoutCancel(r.Context()), h.Audit, oleh, aksi, target, h.rj.Lk.Now()); err != nil {
		log.Printf("jejak aktivitas tidak tercatat, permintaan dibatalkan: %v", err)
		http.Error(w, audit.PesanGagalKeras, http.StatusInternalServerError)
		return false
	}
	return true
}

// pelakuUnit membentuk pelaku jejak dengan FacilityID = unit yang datanya dibaca, bukan cookie mentah.
func pelakuUnit(r *http.Request, unitID string) audit.Pelaku {
	p := auth.PelakuDari(r, "")
	p.FacilityID = unitID
	return p
}
