package apotek

import (
	"encoding/csv"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/ekspor"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
	"github.com/xuri/excelize/v2"
)

// PeranApotek adalah peran cadangan untuk jejak bila tidak ada sesi (uji unit).
const PeranApotek = "apoteker_unit"

// Handler melayani layar Farmasi Puskesmas.
type Handler struct {
	cfg   config.Config
	r     *web.Renderer
	s     *Store
	impMu sync.Mutex
	imp   map[string]*sesiImporApotek
	ranap *ranap.Store // resep rawat inap (ranap.go); nil: tidak aktif
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, s *Store) *Handler {
	return &Handler{cfg: cfg, r: r, s: s}
}

// Routes mendaftarkan rute Apotek.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/apotek", h.antrean)
	mux.HandleFunc("GET /rme/apotek/stok", h.stok)
	mux.HandleFunc("GET /rme/apotek/stok/template.xlsx", h.imporTemplat)
	mux.HandleFunc("GET /rme/apotek/stok/impor", h.imporHalaman)
	mux.HandleFunc("POST /rme/apotek/stok/impor/pratinjau", h.imporPratinjau)
	mux.HandleFunc("POST /rme/apotek/stok/impor/simpan", h.imporSimpan)
	mux.HandleFunc("GET /rme/apotek/peringatan", h.peringatan)
	mux.HandleFunc("GET /rme/apotek/peringatan.xlsx", h.peringatanXLSX)
	mux.HandleFunc("GET /rme/apotek/terima", h.terimaForm)
	mux.HandleFunc("POST /rme/apotek/terima", h.terima)
	mux.HandleFunc("POST /rme/apotek/stok/{id}/koreksi", h.koreksi)
	mux.HandleFunc("POST /rme/apotek/stok/{id}/edit-cepat", h.editCepat)
	mux.HandleFunc("GET /rme/apotek/lplpo", h.lplpo)
	mux.HandleFunc("POST /rme/apotek/lplpo/kirim", h.lplpoKirim)
	mux.HandleFunc("GET /rme/apotek/lplpo.csv", h.lplpoCSV)
	mux.HandleFunc("GET /rme/apotek/lplpo.xlsx", h.lplpoXLSX)
	mux.HandleFunc("GET /rme/apotek/resep/{vid}", h.resep)
	mux.HandleFunc("POST /rme/apotek/resep/{vid}/serahkan", h.serahkan)
	mux.HandleFunc("GET /rme/apotek/resep/{vid}/etiket", h.etiket)
	mux.HandleFunc("GET /rme/apotek/ranap/{rid}/{pid}", h.resepRanap)
	mux.HandleFunc("POST /rme/apotek/ranap/{rid}/{pid}/serahkan", h.serahkanRanap)
	mux.HandleFunc("GET /rme/apotek/distribusi", h.distribusi)
	mux.HandleFunc("POST /rme/apotek/distribusi", h.kirim)
}

// DesaPustu adalah desa wilayah kerja yang punya titik layanan, untuk tujuan distribusi.
type DesaPustu struct{ Kode, Nama string }

type distribusiPage struct {
	pageBase
	Stok     []Batch
	Desa     []DesaPustu
	NamaDesa map[string]string
	Riwayat  []Distribusi
	Berhasil string
	Pilih    string
}

func (h *Handler) desaPustu(u loket.Unit) ([]DesaPustu, map[string]string) {
	lk := h.s.rj.Lk
	var out []DesaPustu
	nama := map[string]string{}
	for _, d := range lk.Desa {
		if d.Puskesmas == u.Nama && len(lk.TitikDesa(d.Kode)) > 0 {
			out = append(out, DesaPustu{Kode: d.Kode, Nama: d.Nama})
			nama[d.Kode] = d.Nama
		}
	}
	return out, nama
}

func (h *Handler) distribusiHalaman(w http.ResponseWriter, r *http.Request, status int, d distribusiPage) {
	d.Stok = h.s.Stok(d.Unit.ID)
	d.Desa, d.NamaDesa = h.desaPustu(d.Unit)
	d.Riwayat = h.s.DistribusiUnit(d.Unit.ID, "")
	h.render(w, status, "apotek_distribusi", d)
}

// distribusi menampilkan formulir kirim obat ke Pustu dan riwayat kiriman.
func (h *Handler) distribusi(w http.ResponseWriter, r *http.Request) {
	d := distribusiPage{pageBase: h.base(r, "Distribusi ke Pustu", "distribusi")}
	if r.URL.Query().Get("ok") == "kirim" {
		d.Berhasil = "Kiriman dicatat. Stok Apotek sudah berkurang; obat masuk sub-stok desa setelah nakes Pustu menekan Terima."
	}
	h.distribusiHalaman(w, r, http.StatusOK, d)
}

// kirim mencatat obat yang dikirim ke Pustu satu desa. Isian jumlah per batch: j_<ID batch>.
func (h *Handler) kirim(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	d := distribusiPage{pageBase: h.base(r, "Distribusi ke Pustu", "distribusi")}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	desa := r.PostFormValue("desa")
	_, nama := h.desaPustu(d.Unit)
	if _, ok := nama[desa]; !ok {
		desa = ""
	}
	ambil := map[int64]int{}
	for k, v := range r.PostForm {
		if !strings.HasPrefix(k, "j_") || len(v) == 0 || strings.TrimSpace(v[0]) == "" {
			continue
		}
		id, e1 := strconv.ParseInt(strings.TrimPrefix(k, "j_"), 10, 64)
		n, e2 := strconv.Atoi(strings.TrimSpace(v[0]))
		if e1 != nil || e2 != nil || n < 0 {
			d.Pesan, d.Pilih = ErrDistribusiJumlah.Error()+".", desa
			h.distribusiHalaman(w, r, http.StatusUnprocessableEntity, d)
			return
		}
		ambil[id] = n
	}
	_, err := h.s.Kirim(r.Context(), d.Unit.ID, desa, ambil, h.olehNama(r), h.oleh(r))
	if err != nil {
		d.Pesan, d.Pilih = pesanDistribusi(err), desa
		h.distribusiHalaman(w, r, http.StatusUnprocessableEntity, d)
		return
	}
	http.Redirect(w, r, "/rme/apotek/distribusi?ok=kirim", http.StatusSeeOther)
}

// pesanDistribusi meneruskan galat yang aman ditampilkan; gangguan teknis diganti pesan umum.
func pesanDistribusi(err error) string {
	for _, aman := range []error{ErrDistribusiKosong, ErrDistribusiJumlah, ErrDesaTujuan, ErrDistribusiTidak, ErrStokBerubah} {
		if errors.Is(err, aman) {
			m := aman.Error()
			return strings.ToUpper(m[:1]) + m[1:] + "."
		}
	}
	log.Printf("distribusi obat: %v", err)
	return "Perubahan belum tersimpan karena gangguan. Coba lagi."
}

type pageBase struct {
	web.Base
	WS              *workspace.Workspace
	All             []*workspace.Workspace
	Unit            loket.Unit
	Units           []loket.Unit
	Tab             string
	Now             time.Time
	Pesan           string
	Peringatan      Peringatan
	BadgePeringatan int
	PeringatanGagal bool
}

func (h *Handler) base(r *http.Request, title, tab string) pageBase {
	lk := h.s.rj.Lk
	pb := pageBase{
		Base: web.Base{Version: h.cfg.Version, Title: title, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog, Unit: lk.UnitByID(auth.UnitID(r)), Units: lk.Units, Tab: tab, Now: lk.Now(),
	}
	auth.IsiBase(r.Context(), &pb.Base)
	p, err := h.s.RingkasanPeringatan(r.Context(), pb.Unit.ID, pb.Now)
	if err != nil {
		log.Printf("ringkasan peringatan stok: %v", err)
		pb.PeringatanGagal = true
	} else {
		pb.Peringatan = p
		pb.BadgePeringatan = p.JumlahBadge()
	}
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
	// Ranap adalah permintaan obat rawat inap (ranap.go) dengan hitungan terpisah.
	Ranap                     []BarisAntreanRanap
	RanapMenunggu, RanapSudah int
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
	d.Ranap, d.RanapMenunggu, d.RanapSudah = h.antreanRanap(b.Unit.ID, b.Now)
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
	case "edit":
		d.Berhasil = "Perubahan cepat stok tersimpan."
	case "impor":
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		gagal, _ := strconv.Atoi(r.URL.Query().Get("gagal"))
		if n < 0 {
			n = 0
		}
		if gagal < 0 {
			gagal = 0
		}
		if gagal > 0 {
			d.Berhasil = fmt.Sprintf("Impor Excel selesai: %d baris tersimpan, %d baris gagal disimpan.", n, gagal)
		} else {
			d.Berhasil = fmt.Sprintf("Impor Excel selesai: %d baris tersimpan.", n)
		}
	}
	h.stokHalaman(w, r, http.StatusOK, d)
}

func (h *Handler) peringatan(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Peringatan stok", "peringatan")
	if b.PeringatanGagal {
		http.Error(w, "Peringatan stok belum dapat dimuat. Coba lagi.", http.StatusInternalServerError)
		return
	}
	h.render(w, http.StatusOK, "apotek_peringatan", b)
}

func (h *Handler) peringatanXLSX(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Peringatan stok", "peringatan")
	if b.PeringatanGagal {
		http.Error(w, "Peringatan stok belum dapat dimuat. Coba lagi.", http.StatusInternalServerError)
		return
	}
	data, err := buatPeringatanXLSX(b.Peringatan)
	if err != nil {
		log.Printf("buat XLSX peringatan stok: %v", err)
		http.Error(w, "Peringatan stok belum dapat diunduh. Coba lagi.", http.StatusInternalServerError)
		return
	}
	h.s.rj.Lk.Catat(h.oleh(r), "EXPORT_DATA peringatan stok", b.Unit.ID)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="peringatan-stok-`+b.Unit.ID+`.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil {
		log.Printf("tulis XLSX peringatan stok: %v", err)
	}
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
	id, idErr := strconv.ParseInt(r.PathValue("id"), 10, 64)
	jenis := r.PostFormValue("jenis")
	var fisik int
	var err error
	switch {
	case idErr != nil || id <= 0:
		err = ErrBatchTidak
	case jenis == JenisKeluarED:
		err = h.s.Koreksi(r.Context(), d.Unit.ID, id, 0, jenis, r.PostFormValue("alasan"), h.olehNama(r), h.oleh(r))
	case jenis == JenisKoreksi:
		fisik, err = strconv.Atoi(strings.TrimSpace(r.PostFormValue("fisik")))
		if err != nil {
			err = ErrJumlahFisik
		} else {
			err = h.s.Koreksi(r.Context(), d.Unit.ID, id, fisik, jenis, r.PostFormValue("alasan"), h.olehNama(r), h.oleh(r))
		}
	default:
		err = ErrJenisKoreksi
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
	if q.Nama == "" {
		err = ErrObat
	} else if q.ED, err = time.Parse("2006-01-02", f["ed"]); err != nil {
		err = ErrEDFormat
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
	for _, aman := range []error{ErrBatchFormat, ErrEDLewat, ErrEDBeda, ErrEDFormat, ErrJumlahTerima, ErrSumber, ErrObat, ErrAlasan, ErrJumlahFisik,
		ErrTanpaUbah, ErrBatchTidak, ErrBelumED, ErrStokBerubah, ErrJenisKoreksi, ErrBatasJumlah,
		ErrBatchNamaBeda, ErrNamaObat, ErrKFAFormat, ErrBatchBentrok, ErrEditKosong} {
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
	if ok && row.K.TitikLayanan != "" {
		b.Pesan = "Resep kunjungan Pustu diserahkan oleh nakes Pustu dari sub-stok desa, bukan dari Apotek."
		h.render(w, http.StatusNotFound, "apotek", antreanPage{pageBase: b})
		return resepPage{}, false
	}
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

type lplpoPage struct {
	pageBase
	L             LPLPO
	Bulan         string
	Pilihan       []struct{ Nilai, Label string }
	Berhasil      string
	Catatan       string
	Pengajuan     PengajuanLPLPO
	AdaPengajuan  bool
	AdaPermintaan bool
	SBBKMasuk     []SBBK
	SBBKDikoreksi map[string]bool
}

// bulanLaporan membaca ?bulan=YYYY-MM; bawaan bulan lalu (laporan bulan yang sudah selesai).
func (h *Handler) bulanLaporan(r *http.Request, now time.Time) time.Time {
	if t, err := time.ParseInLocation("2006-01", r.URL.Query().Get("bulan"), loket.WIB); err == nil && !t.After(now) && t.After(now.AddDate(-2, 0, 0)) {
		return t
	}
	return AwalBulan(now).AddDate(0, -1, 0)
}

func (h *Handler) isiLPLPOPage(r *http.Request, b pageBase, awal time.Time) lplpoPage {
	d := lplpoPage{pageBase: b, Bulan: awal.Format("2006-01")}
	for i := 0; i < 12; i++ {
		t := AwalBulan(b.Now).AddDate(0, -i, 0)
		d.Pilihan = append(d.Pilihan, struct{ Nilai, Label string }{t.Format("2006-01"), namaBulan[t.Month()] + " " + strconv.Itoa(t.Year())})
	}
	var err error
	if d.L, err = h.s.LPLPO(r.Context(), b.Unit.ID, awal); err != nil {
		log.Printf("LPLPO: %v", err)
		d.Pesan = "LPLPO belum dapat disusun. Coba lagi."
	} else {
		for _, x := range d.L.Baris {
			if x.Permintaan > 0 && strings.TrimSpace(x.KFA) != "" {
				d.AdaPermintaan = true
				break
			}
		}
	}
	if pg, ok := h.s.PengajuanLPLPO(b.Unit.ID, d.Bulan); ok {
		d.Pengajuan, d.AdaPengajuan = pg, true
	}
	d.SBBKMasuk = h.s.SBBKTerbaru(b.Unit.ID, 10)
	d.SBBKDikoreksi = make(map[string]bool, len(d.SBBKMasuk))
	for _, sb := range d.SBBKMasuk {
		if h.s.SBBKKoreksiDiMemori(sb.Nomor) {
			d.SBBKDikoreksi[sb.Nomor] = true
		}
	}
	return d
}

func (h *Handler) lplpo(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "LPLPO", "lplpo")
	awal := h.bulanLaporan(r, b.Now)
	d := h.isiLPLPOPage(r, b, awal)
	if r.URL.Query().Get("ok") == "kirim" {
		d.Berhasil = "LPLPO berhasil dikirim ke GFK Kabupaten untuk ditinjau."
	}
	h.render(w, http.StatusOK, "apotek_lplpo", d)
}

func pesanLPLPOApotek(err error) string {
	for _, aman := range []error{ErrLPLPOBulan, ErrLPLPOKosong, ErrLPLPOSudahDisetujui, ErrParameterLPLPO} {
		if errors.Is(err, aman) {
			m := aman.Error()
			return strings.ToUpper(m[:1]) + m[1:] + "."
		}
	}
	log.Printf("kirim LPLPO: %v", err)
	return "Pengajuan LPLPO belum tersimpan karena gangguan. Coba lagi."
}

func (h *Handler) lplpoKirim(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	b := h.base(r, "LPLPO", "lplpo")
	bulan := strings.TrimSpace(r.PostFormValue("bulan"))
	catatan := r.PostFormValue("catatan")
	if _, err := h.s.AjukanLPLPO(r.Context(), b.Unit.ID, bulan, catatan, h.olehNama(r), h.oleh(r)); err != nil {
		awal := h.bulanLaporan(r, b.Now)
		if t, perr := time.ParseInLocation("2006-01", bulan, loket.WIB); perr == nil && !t.After(b.Now) && t.After(b.Now.AddDate(-2, 0, 0)) {
			awal = AwalBulan(t)
		}
		d := h.isiLPLPOPage(r, b, awal)
		d.Catatan = catatan
		d.Pesan = pesanLPLPOApotek(err)
		h.render(w, http.StatusUnprocessableEntity, "apotek_lplpo", d)
		return
	}
	http.Redirect(w, r, "/rme/apotek/lplpo?bulan="+url.QueryEscape(bulan)+"&ok=kirim", http.StatusSeeOther)
}

var namaBulan = [...]string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

var lplpoHeader = []string{"No", "Kode KFA", "Nama obat", "Stok awal", "Penerimaan", "Persediaan", "Pemakaian", "Rusak/kedaluwarsa", "Koreksi", "Sisa stok", "Stok optimum", "Permintaan"}

// lplpoCSV mengunduh LPLPO sebagai CSV (terbuka di Excel). Unduhan dicatat EXPORT_DATA.
func (h *Handler) lplpoCSV(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "LPLPO", "lplpo")
	awal := h.bulanLaporan(r, b.Now)
	l, err := h.s.LPLPO(r.Context(), b.Unit.ID, awal)
	if err != nil {
		log.Printf("LPLPO CSV: %v", err)
		http.Error(w, "LPLPO belum dapat disusun. Coba lagi.", http.StatusInternalServerError)
		return
	}
	h.s.rj.Lk.Catat(h.oleh(r), "EXPORT_DATA LPLPO", b.Unit.ID+" "+awal.Format("2006-01"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="lplpo-`+b.Unit.ID+"-"+awal.Format("2006-01")+`.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte("\ufeff")) // BOM agar Excel membaca UTF-8
	c := csv.NewWriter(w)
	c.Comma = ';' // pemisah yang dikenali Excel berbahasa Indonesia
	periode := namaBulan[awal.Month()] + " " + strconv.Itoa(awal.Year())
	if l.Berjalan {
		periode += " (sementara, bulan berjalan)"
	}
	_ = c.Write([]string{"LPLPO", ekspor.Aman(b.Unit.Nama), ekspor.Aman(periode)})
	_ = c.Write([]string{"Parameter", ekspor.Aman("versi " + l.Parameter.Versi), "waktu tunggu " + strconv.Itoa(l.Parameter.WaktuTunggu) + " bulan", "stok pengaman " + strconv.Itoa(l.Parameter.PengamanPersen) + "%"})
	_ = c.Write(lplpoHeader)
	it := strconv.Itoa
	for i, x := range l.Baris {
		_ = c.Write([]string{it(i + 1), ekspor.Aman(x.KFA), ekspor.Aman(x.Nama), it(x.Awal), it(x.Terima), it(x.Persediaan), it(x.Pakai), it(x.Rusak), it(x.Koreksi), it(x.Sisa), it(x.Optimum), it(x.Permintaan)})
	}
	c.Flush()
	if err := c.Error(); err != nil {
		log.Printf("tulis CSV LPLPO: %v", err)
	}
}

// lplpoXLSX mengunduh LPLPO sebagai workbook Excel. Unduhan dicatat EXPORT_DATA.
func (h *Handler) lplpoXLSX(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "LPLPO", "lplpo")
	awal := h.bulanLaporan(r, b.Now)
	l, err := h.s.LPLPO(r.Context(), b.Unit.ID, awal)
	if err != nil {
		log.Printf("LPLPO XLSX: %v", err)
		http.Error(w, "LPLPO belum dapat disusun. Coba lagi.", http.StatusInternalServerError)
		return
	}
	data, err := buatLPLPOXLSX(l, b.Unit.Nama)
	if err != nil {
		log.Printf("buat XLSX LPLPO: %v", err)
		http.Error(w, "LPLPO belum dapat disusun. Coba lagi.", http.StatusInternalServerError)
		return
	}
	h.s.rj.Lk.Catat(h.oleh(r), "EXPORT_DATA LPLPO", b.Unit.ID+" "+awal.Format("2006-01"))
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="lplpo-`+b.Unit.ID+"-"+awal.Format("2006-01")+`.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil {
		log.Printf("tulis XLSX LPLPO: %v", err)
	}
}

func buatLPLPOXLSX(l LPLPO, namaUnit string) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	const sheet = "LPLPO"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, fmt.Errorf("ubah nama lembar: %w", err)
	}
	periode := namaBulan[l.Bulan.Month()] + " " + strconv.Itoa(l.Bulan.Year())
	if l.Berjalan {
		periode += " (sementara, bulan berjalan)"
	}
	judul := "LPLPO - " + namaUnit + " - " + periode
	if err := f.SetCellStr(sheet, "A1", ekspor.Aman(judul)); err != nil {
		return nil, fmt.Errorf("tulis judul: %w", err)
	}
	parameter := []string{
		"Parameter",
		"versi " + l.Parameter.Versi,
		"waktu tunggu " + strconv.Itoa(l.Parameter.WaktuTunggu) + " bulan",
		"stok pengaman " + strconv.Itoa(l.Parameter.PengamanPersen) + "%",
	}
	for i, v := range parameter {
		cell, err := excelize.CoordinatesToCellName(i+1, 2)
		if err != nil {
			return nil, fmt.Errorf("alamat sel parameter: %w", err)
		}
		if err := f.SetCellStr(sheet, cell, ekspor.Aman(v)); err != nil {
			return nil, fmt.Errorf("tulis parameter: %w", err)
		}
	}
	for i, header := range lplpoHeader {
		cell, err := excelize.CoordinatesToCellName(i+1, 3)
		if err != nil {
			return nil, fmt.Errorf("alamat sel header: %w", err)
		}
		if err := f.SetCellStr(sheet, cell, header); err != nil {
			return nil, fmt.Errorf("tulis header: %w", err)
		}
	}
	headerStyle, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return nil, fmt.Errorf("buat gaya header: %w", err)
	}
	if err := f.SetCellStyle(sheet, "A3", "L3", headerStyle); err != nil {
		return nil, fmt.Errorf("atur gaya header: %w", err)
	}
	widths := []float64{8, 18, 40, 14, 14, 14, 14, 20, 14, 14, 16, 14}
	for i, width := range widths {
		col, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return nil, fmt.Errorf("nama kolom: %w", err)
		}
		if err := f.SetColWidth(sheet, col, col, width); err != nil {
			return nil, fmt.Errorf("atur lebar kolom: %w", err)
		}
	}
	if err := f.SetPanes(sheet, &excelize.Panes{
		Freeze: true, YSplit: 3, TopLeftCell: "A4", ActivePane: "bottomLeft",
		Selection: []excelize.Selection{{SQRef: "A4:L4", ActiveCell: "A4", Pane: "bottomLeft"}},
	}); err != nil {
		return nil, fmt.Errorf("bekukan header: %w", err)
	}
	for i, baris := range l.Baris {
		row := i + 4
		if err := f.SetCellInt(sheet, "A"+strconv.Itoa(row), int64(i+1)); err != nil {
			return nil, fmt.Errorf("tulis nomor baris: %w", err)
		}
		for col, value := range []string{ekspor.Aman(baris.KFA), ekspor.Aman(baris.Nama)} {
			cell, err := excelize.CoordinatesToCellName(col+2, row)
			if err != nil {
				return nil, fmt.Errorf("alamat sel teks: %w", err)
			}
			if err := f.SetCellStr(sheet, cell, value); err != nil {
				return nil, fmt.Errorf("tulis sel teks: %w", err)
			}
		}
		angka := []int{baris.Awal, baris.Terima, baris.Persediaan, baris.Pakai, baris.Rusak, baris.Koreksi, baris.Sisa, baris.Optimum, baris.Permintaan}
		for col, value := range angka {
			cell, err := excelize.CoordinatesToCellName(col+4, row)
			if err != nil {
				return nil, fmt.Errorf("alamat sel angka: %w", err)
			}
			if err := f.SetCellInt(sheet, cell, int64(value)); err != nil {
				return nil, fmt.Errorf("tulis sel angka: %w", err)
			}
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("simpan workbook: %w", err)
	}
	return buf.Bytes(), nil
}

func buatPeringatanXLSX(p Peringatan) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	type lembar struct {
		nama   string
		header []string
		ed     []PeringatanED
		stok   []PeringatanStok
	}
	lembaran := []lembar{
		{nama: "Kedaluwarsa", header: []string{"Kode KFA", "Nama", "Batch", "ED", "Sisa", "Hari sejak ED"}, ed: p.Kedaluwarsa},
		{nama: "Mendekati ED", header: []string{"Kode KFA", "Nama", "Batch", "ED", "Sisa", "Hari tersisa", "Kelompok"}, ed: append(append([]PeringatanED(nil), p.Kritis...), p.Perhatian...)},
		{nama: "Stok menipis", header: []string{"Kode KFA", "Nama", "Batch", "ED", "Sisa", "Rata-rata pemakaian/bulan"}, stok: p.StokMenipis},
	}
	if err := f.SetSheetName("Sheet1", lembaran[0].nama); err != nil {
		return nil, fmt.Errorf("ubah nama lembar: %w", err)
	}
	headerStyle, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return nil, fmt.Errorf("buat gaya header: %w", err)
	}
	for i, sheet := range lembaran {
		if i > 0 {
			if _, err := f.NewSheet(sheet.nama); err != nil {
				return nil, fmt.Errorf("buat lembar %s: %w", sheet.nama, err)
			}
		}
		for col, header := range sheet.header {
			cell, err := excelize.CoordinatesToCellName(col+1, 1)
			if err != nil {
				return nil, fmt.Errorf("alamat sel header: %w", err)
			}
			if err := f.SetCellStr(sheet.nama, cell, header); err != nil {
				return nil, fmt.Errorf("tulis header: %w", err)
			}
		}
		lastColumn, err := excelize.ColumnNumberToName(len(sheet.header))
		if err != nil {
			return nil, fmt.Errorf("nama kolom akhir: %w", err)
		}
		if err := f.SetCellStyle(sheet.nama, "A1", lastColumn+"1", headerStyle); err != nil {
			return nil, fmt.Errorf("atur gaya header: %w", err)
		}
		if err := f.SetPanes(sheet.nama, &excelize.Panes{
			Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft",
			Selection: []excelize.Selection{{SQRef: "A2:" + lastColumn + "2", ActiveCell: "A2", Pane: "bottomLeft"}},
		}); err != nil {
			return nil, fmt.Errorf("bekukan header: %w", err)
		}
		for col := range sheet.header {
			name, err := excelize.ColumnNumberToName(col + 1)
			if err != nil {
				return nil, fmt.Errorf("nama kolom: %w", err)
			}
			width := 18.0
			if col == 1 {
				width = 36
			}
			if err := f.SetColWidth(sheet.nama, name, name, width); err != nil {
				return nil, fmt.Errorf("atur lebar kolom: %w", err)
			}
		}
		for row, item := range sheet.ed {
			values := []string{item.Batch.KFA, item.Batch.Nama, item.Batch.Batch, item.Batch.ED.Format("2006-01-02")}
			for col, value := range values {
				cell, err := excelize.CoordinatesToCellName(col+1, row+2)
				if err != nil {
					return nil, fmt.Errorf("alamat sel teks: %w", err)
				}
				if err := f.SetCellStr(sheet.nama, cell, ekspor.Aman(value)); err != nil {
					return nil, fmt.Errorf("tulis sel teks: %w", err)
				}
			}
			if err := f.SetCellInt(sheet.nama, "E"+strconv.Itoa(row+2), int64(item.Batch.Jumlah)); err != nil {
				return nil, fmt.Errorf("tulis sisa batch: %w", err)
			}
			hariED := item.SisaHari
			if sheet.nama == "Kedaluwarsa" {
				hariED = item.HariSejakED
			}
			if err := f.SetCellInt(sheet.nama, "F"+strconv.Itoa(row+2), int64(hariED)); err != nil {
				return nil, fmt.Errorf("tulis hari ED: %w", err)
			}
			if len(sheet.header) == 7 {
				if err := f.SetCellStr(sheet.nama, "G"+strconv.Itoa(row+2), ekspor.Aman(item.Kelompok)); err != nil {
					return nil, fmt.Errorf("tulis kelompok ED: %w", err)
				}
			}
		}
		for row, item := range sheet.stok {
			values := []string{item.KFA, item.Nama, "Total stok belum ED", "-"}
			for col, value := range values {
				cell, err := excelize.CoordinatesToCellName(col+1, row+2)
				if err != nil {
					return nil, fmt.Errorf("alamat sel teks: %w", err)
				}
				if err := f.SetCellStr(sheet.nama, cell, ekspor.Aman(value)); err != nil {
					return nil, fmt.Errorf("tulis sel teks: %w", err)
				}
			}
			if err := f.SetCellInt(sheet.nama, "E"+strconv.Itoa(row+2), int64(item.Stok)); err != nil {
				return nil, fmt.Errorf("tulis sisa stok: %w", err)
			}
			if err := f.SetCellInt(sheet.nama, "F"+strconv.Itoa(row+2), int64(item.RataRataBulanan)); err != nil {
				return nil, fmt.Errorf("tulis rata-rata pemakaian: %w", err)
			}
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("simpan workbook: %w", err)
	}
	return buf.Bytes(), nil
}
