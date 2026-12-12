package apotek

import (
	"errors"
	"log"
	"net/http"
	"sort"
	"strconv"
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
	mux.HandleFunc("GET /rme/apotek/terima", h.terimaForm)
	mux.HandleFunc("POST /rme/apotek/terima", h.terima)
	mux.HandleFunc("POST /rme/apotek/stok/{id}/koreksi", h.koreksi)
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
	Stok     []Batch
	Mutasi   []Mutasi
	Berhasil string
	ErrID    int64 // batch yang koreksinya gagal (formulirnya dibuka)
}

func (h *Handler) stokHalaman(w http.ResponseWriter, r *http.Request, status int, d stokPage) {
	d.Stok = h.s.Stok(d.Unit.ID)
	m, err := h.s.Mutasi(r.Context(), d.Unit.ID, 30)
	if err != nil {
		log.Printf("mutasi stok: %v", err)
	}
	d.Mutasi = m
	h.render(w, status, "apotek_stok", d)
}

func (h *Handler) stok(w http.ResponseWriter, r *http.Request) {
	d := stokPage{pageBase: h.base(r, "Stok obat", "stok")}
	switch r.URL.Query().Get("ok") {
	case "terima":
		d.Berhasil = "Penerimaan obat tersimpan."
	case "koreksi":
		d.Berhasil = "Koreksi stok tersimpan."
	}
	h.stokHalaman(w, r, http.StatusOK, d)
}

func (h *Handler) olehNama(r *http.Request) string {
	if sess, ok := auth.FromContext(r.Context()); ok {
		return sess.Nama
	}
	return PeranApotek
}

func (h *Handler) koreksi(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	d := stokPage{pageBase: h.base(r, "Stok obat", "stok")}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	fisik, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("fisik")))
	jenis := r.PostFormValue("jenis")
	if jenis == JenisKeluarED {
		fisik, err = 0, nil
	}
	if err != nil {
		err = ErrJumlahFisik
	} else {
		err = h.s.Koreksi(r.Context(), d.Unit.ID, id, fisik, jenis, r.PostFormValue("alasan"), h.olehNama(r), h.oleh(r))
	}
	if err != nil {
		d.Pesan, d.ErrID = pesanStok(err), id
		h.stokHalaman(w, r, http.StatusUnprocessableEntity, d)
		return
	}
	http.Redirect(w, r, "/rme/apotek/stok?ok=koreksi", http.StatusSeeOther)
}

type terimaPage struct {
	pageBase
	Q      string
	Hasil  []rajal.Obat
	Obat   *rajal.Obat
	Sumber []string
	F      map[string]string
	MinED  string
}

func (h *Handler) terimaForm(w http.ResponseWriter, r *http.Request) {
	h.terimaHalaman(w, r, http.StatusOK, map[string]string{"kfa": r.URL.Query().Get("kfa")}, "")
}

func (h *Handler) terimaHalaman(w http.ResponseWriter, r *http.Request, status int, f map[string]string, pesan string) {
	d := terimaPage{pageBase: h.base(r, "Terima obat", "terima"), Q: strings.TrimSpace(r.URL.Query().Get("q")), Sumber: SumberPenerimaan, F: f}
	d.Pesan = pesan
	d.MinED = d.Now.Format("2006-01-02")
	if o, ok := h.s.rj.Cat.Obat(f["kfa"]); ok {
		d.Obat = &o
	} else if d.Q != "" {
		d.Hasil = h.s.rj.Cat.CariObat(d.Q, 15)
	}
	h.render(w, status, "apotek_terima", d)
}

func (h *Handler) terima(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	f := map[string]string{}
	for _, k := range []string{"kfa", "batch", "ed", "jumlah", "sumber", "dokumen"} {
		f[k] = strings.TrimSpace(r.PostFormValue(k))
	}
	b := h.base(r, "Terima obat", "terima")
	q := PenerimaanStok{Unit: b.Unit.ID, KFA: f["kfa"], Batch: f["batch"], Sumber: f["sumber"], Dokumen: f["dokumen"], OlehNama: h.olehNama(r)}
	if o, ok := h.s.rj.Cat.Obat(f["kfa"]); ok {
		q.Nama = o.Nama
	}
	var err error
	if q.ED, err = time.Parse("2006-01-02", f["ed"]); err != nil {
		err = ErrEDLewat
	} else if q.Jumlah, err = strconv.Atoi(f["jumlah"]); err != nil {
		err = ErrJumlahTerima
	} else {
		_, err = h.s.Terima(r.Context(), q, h.oleh(r))
	}
	if err != nil {
		h.terimaHalaman(w, r, http.StatusUnprocessableEntity, f, pesanStok(err))
		return
	}
	http.Redirect(w, r, "/rme/apotek/stok?ok=terima", http.StatusSeeOther)
}

func pesanStok(err error) string {
	for _, aman := range []error{ErrBatchFormat, ErrEDLewat, ErrEDBeda, ErrJumlahTerima, ErrSumber, ErrObat, ErrAlasan, ErrJumlahFisik,
		ErrTanpaUbah, ErrBatchTidak, ErrBelumED, ErrStokBerubah} {
		if errors.Is(err, aman) {
			m := aman.Error()
			return strings.ToUpper(m[:1]) + m[1:] + "."
		}
	}
	log.Printf("stok obat: %v", err)
	return "Perubahan stok belum tersimpan karena gangguan. Coba lagi."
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
