package kinerja

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/lab"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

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

type page struct {
	pageBase
	Bulan   string
	Pilihan []PilihanBulan
	Periode string
	Rekap   Rekap
	Nama    string
	Peran   string
}

type PilihanBulan struct {
	Nilai string
	Label string
}

// Handler melayani halaman dan workbook Jejak Layanan Saya.
type Handler struct {
	// Audit adalah pencatat jejak yang dipakai gagal-tertutup untuk ekspor dan bacaan data per orang.
	// nil (uji unit) memakai Lk.Catat yang hanya menulis log bila gagal.
	Audit   audit.Pencatat
	cfg     config.Config
	r       *web.Renderer
	rj      *rajal.Store
	farmasi *apotek.Store
	labor   *lab.Store
	// Tambahan mengembalikan layanan UGD, Rawat Inap, dan PONED milik userID pada unit dalam rentang (boleh nil).
	Tambahan func(unitID, userID string, dari, sampai time.Time) []Butir
}

// New membuat handler e-Kinerja.
func New(cfg config.Config, r *web.Renderer, rj *rajal.Store, farmasi *apotek.Store, labor *lab.Store) *Handler {
	return &Handler{cfg: cfg, r: r, rj: rj, farmasi: farmasi, labor: labor}
}

// Routes mendaftarkan halaman dan unduhan Excel.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/kinerja", h.halaman)
	mux.HandleFunc("GET /rme/kinerja.xlsx", h.xlsx)
}

func (h *Handler) base(r *http.Request) pageBase {
	unit := h.rj.Lk.UnitByID(auth.UnitID(r))
	pb := pageBase{
		Base: web.Base{Version: h.cfg.Version, Title: "Jejak Layanan Saya", Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog, Unit: unit, Units: h.rj.Lk.Units,
		Tab: "kinerja", Now: h.rj.Lk.Now(),
	}
	auth.IsiBase(r.Context(), &pb.Base)
	return pb
}

func pilihan(now time.Time) []PilihanBulan {
	now = now.In(loket.WIB)
	awal := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	out := make([]PilihanBulan, 0, JendelaBulan)
	for i := 0; i < JendelaBulan; i++ {
		t := awal.AddDate(0, -i, 0)
		out = append(out, PilihanBulan{Nilai: t.Format("2006-01"), Label: BulanLabel(t)})
	}
	return out
}

func (h *Handler) session(r *http.Request) (auth.Session, loket.Unit, bool) {
	sess, ok := auth.FromContext(r.Context())
	if !ok {
		return auth.Session{}, loket.Unit{}, false
	}
	unit := h.rj.Lk.UnitByID(auth.UnitID(r))
	return sess, unit, true
}

func (h *Handler) rekap(unit loket.Unit, userID string, awal, akhir time.Time) Rekap {
	var tambahan []Butir
	if h.Tambahan != nil {
		tambahan = h.Tambahan(unit.ID, userID, awal, akhir)
	}
	return AgregasiLengkap(h.rj, h.farmasi, h.labor, unit, userID, awal, akhir, tambahan)
}

func (h *Handler) ambilBulan(r *http.Request) (time.Time, bool) {
	now := h.rj.Lk.Now()
	awal, ok := ValidAwalBulan(now, r.URL.Query().Get("bulan"))
	return awal, ok
}

func (h *Handler) halaman(w http.ResponseWriter, r *http.Request) {
	awal, ok := h.ambilBulan(r)
	if !ok {
		http.Error(w, "Bulan harus satu dari 12 bulan terakhir.", http.StatusBadRequest)
		return
	}
	sess, unit, ada := h.session(r)
	if !ada {
		http.Error(w, "Sesi tidak ditemukan", http.StatusUnauthorized)
		return
	}
	akhir := awal.AddDate(0, 1, 0)
	d := page{pageBase: h.base(r), Bulan: awal.Format("2006-01"), Pilihan: pilihan(h.rj.Lk.Now()), Periode: BulanLabel(awal),
		Rekap: h.rekap(unit, sess.UserID, awal, akhir), Nama: sess.Nama, Peran: sess.Aktif.Peran}
	w.Header().Set("Cache-Control", "no-store")
	if err := h.r.Render(w, http.StatusOK, "kinerja", "layout", d); err != nil {
		log.Printf("render e-Kinerja: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func (h *Handler) xlsx(w http.ResponseWriter, r *http.Request) {
	awal, ok := h.ambilBulan(r)
	if !ok {
		http.Error(w, "Bulan harus satu dari 12 bulan terakhir.", http.StatusBadRequest)
		return
	}
	sess, unit, ada := h.session(r)
	if !ada {
		http.Error(w, "Sesi tidak ditemukan", http.StatusUnauthorized)
		return
	}
	akhir := awal.AddDate(0, 1, 0)
	rekap := h.rekap(unit, sess.UserID, awal, akhir)
	data, err := BuatXLSX(unit.Nama, sess.Nama, sess.Aktif.Peran, awal, rekap)
	if err != nil {
		log.Printf("buat XLSX e-Kinerja: %v", err)
		http.Error(w, "Rekap e-Kinerja belum dapat disusun. Coba lagi.", http.StatusInternalServerError)
		return
	}
	if !h.catatKeras(w, r, sess.Pelaku(unit.ID), "EXPORT_DATA jejak layanan", fmt.Sprintf("%s %s", sess.UserID, awal.Format("2006-01"))) {
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="jejak-layanan-`+awal.Format("2006-01")+`.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil { // #nosec G705 -- arsip XLSX biner, bukan HTML
		log.Printf("tulis XLSX e-Kinerja: %v", err)
	}
}

func aman(s string) string {
	// Awalan pemicu rumus: = + - @ serta tab, CR, dan LF. Hanya spasi ASCII di depan yang dilewati (agar " =1+1" tetap ditangani); spasi Unicode seperti NBSP tidak, karena
	// spreadsheet tidak menafsirkannya sebagai awal rumus.
	t := strings.TrimLeft(s, " ")
	if t != "" && strings.ContainsRune("=+-@\t\r\n", rune(t[0])) {
		return "'" + s
	}
	return s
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
