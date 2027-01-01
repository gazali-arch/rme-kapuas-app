package tagihan

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// PeranKasir adalah peran cadangan untuk jejak bila tidak ada sesi (uji unit).
const PeranKasir = "loket_kasir"

const (
	maksFormulir = 8 << 10
	waktuBaca    = 10 * time.Second
	// Jalur halaman. Izin (IzinKasir) dipasang di cmd/server lewat awalan /rme/loket/kasir.
	jalur = "/rme/loket/kasir/ranap"
)

// Handler melayani halaman Kasir rawat inap di /rme/loket/kasir/ranap.
type Handler struct {
	cfg config.Config
	r   *web.Renderer
	l   *Layanan
}

// NewHandler membuat Handler.
func NewHandler(cfg config.Config, r *web.Renderer, l *Layanan) *Handler {
	return &Handler{cfg: cfg, r: r, l: l}
}

// Routes mendaftarkan rute. Literal "ranap" lebih spesifik daripada {vid} milik Kasir rawat jalan.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+jalur, h.daftar)
	mux.HandleFunc("GET "+jalur+"/{rid}", h.detail)
	mux.HandleFunc("POST "+jalur+"/{rid}/buka", h.buka)
	mux.HandleFunc("POST "+jalur+"/{rid}/sinkron", h.sinkron)
	mux.HandleFunc("POST "+jalur+"/{rid}/item", h.itemTambah)
	mux.HandleFunc("POST "+jalur+"/{rid}/item/{idx}/hapus", h.itemHapus)
	mux.HandleFunc("POST "+jalur+"/{rid}/bayar", h.bayar)
	mux.HandleFunc("POST "+jalur+"/{rid}/batal", h.batal)
}

type pageBase struct {
	web.Base
	WS       *workspace.Workspace
	All      []*workspace.Workspace
	Unit     loket.Unit
	Units    []loket.Unit
	Tab      string
	Now      time.Time
	Pesan    string
	Berhasil string
}

func (h *Handler) base(r *http.Request, judul string) pageBase {
	u := h.l.Lk.UnitByID(auth.UnitID(r))
	pb := pageBase{
		Base: web.Base{Version: h.cfg.Version, Title: judul, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog, Unit: u, Units: h.l.Lk.Units, Tab: "kasir", Now: h.l.Lk.Now(),
	}
	auth.IsiBase(r.Context(), &pb.Base)
	return pb
}

func (h *Handler) oleh(r *http.Request) audit.Pelaku { return auth.PelakuDari(r, PeranKasir) }

func (h *Handler) render(w http.ResponseWriter, status int, page string, data any) {
	if err := h.r.Render(w, status, page, "layout", data); err != nil {
		log.Printf("render %s: %v", page, err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func (h *Handler) ctx(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), waktuBaca)
}

func (h *Handler) redirect(w http.ResponseWriter, r *http.Request, to string) {
	http.Redirect(w, r, to, http.StatusSeeOther) // #nosec G710 -- tujuan disusun dari ID rawat inap yang sudah divalidasi dan konstanta
}

// ---------- Daftar kerja ----------

type daftarPage struct {
	pageBase
	D         Daftar
	BolehUnit bool
	Mulai     time.Time // rawatan yang dipulangkan sebelum tanggal ini tidak ditagih lewat halaman ini
}

func (h *Handler) daftar(w http.ResponseWriter, r *http.Request) {
	d := daftarPage{pageBase: h.base(r, "Kasir rawat inap")}
	d.BolehUnit, d.Mulai = d.Unit.Ranap(), h.l.Aturan.MulaiBerlaku
	if r.URL.Query().Get("ok") == "buka" {
		d.Berhasil = "Tagihan dibuka."
	}
	if d.BolehUnit {
		ctx, cancel := h.ctx(r)
		defer cancel()
		var err error
		if d.D, err = h.l.Antrean(ctx, d.Unit.ID); err != nil {
			log.Printf("daftar tagihan rawat inap: %v", err)
			http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
			return
		}
	}
	h.render(w, http.StatusOK, "tagihan_ranap", d)
}

// ---------- Detail ----------

type detailPage struct {
	pageBase
	RID    string
	R      RawatRingkas
	P      loket.Pasien
	T      *Tagihan
	Items  []Item
	Batal  []Batal
	Manual []PilihanManual
	// ObatUsang: penyerahan obat berubah sejak rincian disusun; Kasir memperbarui rincian obat lebih dulu.
	ObatUsang bool
	Perlu     int  // jumlah baris yang perlu dikonfirmasi sebelum dibayar
	BisaBatal bool // LUNAS dan masih hari pembayaran (WIB)
}

// halaman menyusun data halaman detail. Galat ErrTidakAda berarti rawatan bukan milik Puskesmas sesi.
func (h *Handler) halaman(ctx context.Context, r *http.Request, rid string) (detailPage, error) {
	d := detailPage{pageBase: h.base(r, "Tagihan rawat inap"), RID: rid}
	var err error
	if d.R, d.P, err = h.l.Rawatan(d.Unit.ID, rid); err != nil {
		return d, err
	}
	t, ada, err := h.l.Ambil(ctx, d.Unit.ID, rid)
	if err != nil {
		return d, err
	}
	if !ada {
		return d, nil
	}
	d.T = &t
	d.BisaBatal = h.l.BisaBatal(t)
	d.Items = h.l.Tampil(t.Items)
	for _, b := range t.Batal {
		b.Items = h.l.Tampil(b.Items)
		d.Batal = append(d.Batal, b)
	}
	for _, it := range t.Items {
		if it.Perlu {
			d.Perlu++
		}
	}
	if t.Status == StatusBelum {
		d.Manual = h.l.Manual()
		if rw, e := h.l.rawatUnit(d.Unit.ID, rid); e == nil {
			if obat, e := h.l.obat(rw); e == nil {
				_, d.ObatUsang = SinkronObat(t.Items, obat)
			}
		}
	}
	return d, nil
}

func (h *Handler) tidakAda(w http.ResponseWriter, r *http.Request, apa string) {
	b := h.base(r, "Tidak ditemukan")
	b.Pesan = apa
	h.render(w, http.StatusNotFound, "loket_kosong", b)
}

func (h *Handler) detail(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := h.ctx(r)
	defer cancel()
	d, err := h.halaman(ctx, r, r.PathValue("rid"))
	if h.galatDasar(w, r, err) {
		return
	}
	switch r.URL.Query().Get("ok") {
	case "buka":
		d.Berhasil = "Tagihan dibuka. Periksa rincian sebelum menerima pembayaran."
	case "item":
		d.Berhasil = "Rincian diperbarui."
	case "sinkron":
		d.Berhasil = "Rincian obat diperbarui sesuai penyerahan Apotek."
	case "bayar":
		d.Berhasil = "Pembayaran diterima."
	case "batal":
		d.Berhasil = "Kuitansi dibatalkan dan tersimpan di riwayat. Revisi rincian bila perlu, lalu tagih ulang dengan nomor kuitansi baru."
	}
	h.render(w, http.StatusOK, "tagihan_ranap_detail", d)
}

// galatDasar menjawab galat yang berlaku untuk semua rute (rawatan tidak ada atau belum pulang, galat server). True bila
// jawaban sudah dikirim.
func (h *Handler) galatDasar(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrTidakAda):
		h.tidakAda(w, r, ErrTidakAda.Error())
	case errors.Is(err, ErrBelumPulang):
		h.tidakAda(w, r, ErrBelumPulang.Error())
	case errors.Is(err, ErrSebelumBerlaku):
		h.tidakAda(w, r, ErrSebelumBerlaku.Error())
	default:
		log.Printf("tagihan rawat inap: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
	return true
}

// aksi menjalankan satu aksi tulis. Galat validasi ditampilkan pada halaman detail (422); rincian usang 409.
func (h *Handler) aksi(w http.ResponseWriter, r *http.Request, ok string, fn func(ctx context.Context, unit, rid string) error) {
	r.Body = http.MaxBytesReader(w, r.Body, maksFormulir)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Isian terlalu besar atau tidak terbaca.", http.StatusRequestEntityTooLarge)
		return
	}
	rid := r.PathValue("rid")
	ctx, cancel := h.ctx(r)
	defer cancel()
	unit := h.base(r, "").Unit.ID
	err := fn(ctx, unit, rid)
	if err == nil {
		h.redirect(w, r, jalur+"/"+rid+"?ok="+ok)
		return
	}
	if errors.Is(err, ErrTidakAda) || errors.Is(err, ErrBelumPulang) || errors.Is(err, ErrSebelumBerlaku) {
		h.galatDasar(w, r, err)
		return
	}
	pesan := pesanPemakai(err)
	if errors.Is(err, ErrRegistri) {
		log.Printf("tagihan rawat inap: %v", err)
		d, e := h.halaman(ctx, r, rid)
		if h.galatDasar(w, r, e) {
			return
		}
		d.Pesan = ErrRegistri.Error()
		h.render(w, http.StatusServiceUnavailable, "tagihan_ranap_detail", d)
		return
	}
	if pesan == "" {
		log.Printf("tagihan rawat inap: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
		return
	}
	status := http.StatusUnprocessableEntity
	if errors.Is(err, ErrBasi) {
		status = http.StatusConflict
	}
	d, e := h.halaman(ctx, r, rid)
	if h.galatDasar(w, r, e) {
		return
	}
	d.Pesan = pesan
	h.render(w, status, "tagihan_ranap_detail", d)
}

// galatPemakai adalah galat yang aman ditampilkan apa adanya kepada Kasir.
var galatPemakai = []error{ErrSudahFinal, ErrTarifTakDikenal, ErrQty, ErrBarisTakAda, ErrBarisTerkunci, ErrKembar, ErrMetode, ErrTotalNol, ErrBukanUmum, ErrBanyakBaris, ErrBasi, ErrAsalTakAda, ErrAlasanBatal, ErrBukanLunas, ErrBukanHariBayar, ErrDitolakDatabase, ErrKonfirmasiBatal}

// pesanPemakai mengembalikan teks galat pemakai yang cocok, atau "" bila galat bukan kesalahan masukan.
func pesanPemakai(err error) string {
	for _, e := range galatPemakai {
		if errors.Is(err, e) {
			return e.Error()
		}
	}
	return ""
}

func versiForm(r *http.Request) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("versi")))
	if err != nil || n < 1 {
		return 0, ErrBasi
	}
	return n, nil
}

func (h *Handler) buka(w http.ResponseWriter, r *http.Request) {
	h.aksi(w, r, "buka", func(ctx context.Context, unit, rid string) error {
		_, err := h.l.Buka(ctx, unit, rid, h.oleh(r))
		return err
	})
}

func (h *Handler) sinkron(w http.ResponseWriter, r *http.Request) {
	h.aksi(w, r, "sinkron", func(ctx context.Context, unit, rid string) error {
		_, _, err := h.l.Sinkron(ctx, unit, rid, h.oleh(r))
		return err
	})
}

func (h *Handler) itemTambah(w http.ResponseWriter, r *http.Request) {
	h.aksi(w, r, "item", func(ctx context.Context, unit, rid string) error {
		versi, err := versiForm(r)
		if err != nil {
			return err
		}
		qty, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("qty")))
		if err != nil {
			return ErrQty
		}
		_, err = h.l.TambahManual(ctx, unit, rid, versi, strings.TrimSpace(r.PostFormValue("kode")), qty, h.oleh(r))
		return err
	})
}

func (h *Handler) itemHapus(w http.ResponseWriter, r *http.Request) {
	h.aksi(w, r, "item", func(ctx context.Context, unit, rid string) error {
		versi, err := versiForm(r)
		if err != nil {
			return err
		}
		idx, err := strconv.Atoi(r.PathValue("idx"))
		if err != nil {
			return ErrBarisTakAda
		}
		_, err = h.l.Hapus(ctx, unit, rid, versi, idx, h.oleh(r))
		return err
	})
}

func (h *Handler) bayar(w http.ResponseWriter, r *http.Request) {
	h.aksi(w, r, "bayar", func(ctx context.Context, unit, rid string) error {
		versi, err := versiForm(r)
		if err != nil {
			return err
		}
		_, err = h.l.Bayar(ctx, unit, rid, versi, r.PostFormValue("metode"), h.oleh(r))
		return err
	})
}

func (h *Handler) batal(w http.ResponseWriter, r *http.Request) {
	h.aksi(w, r, "batal", func(ctx context.Context, unit, rid string) error {
		versi, err := versiForm(r)
		if err != nil {
			return err
		}
		if r.PostFormValue("konfirmasi") != "ya" {
			return ErrKonfirmasiBatal
		}
		_, err = h.l.Batalkan(ctx, unit, rid, versi, r.PostFormValue("alasan"), h.oleh(r))
		return err
	})
}
