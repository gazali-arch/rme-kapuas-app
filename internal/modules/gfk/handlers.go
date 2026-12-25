// Package gfk melayani ruang kerja GFK Kabupaten (PRD 3.4, tahap 1): stok pusat per batch dengan radar kedaluwarsa
// dan stok kritis, penerimaan dan koreksi stok opname, rekap LPLPO 26 Puskesmas, dan SBBK yang langsung menambah stok
// Apotek Puskesmas. ZERO PATIENT DATA (AGENTS 3.2): tidak ada layar, kueri, atau berkas di paket ini yang membaca data
// pasien, kunjungan, atau resep. Izin IzinGFK diperiksa middleware auth menurut awalan /gfk.
package gfk

import (
	"context"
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
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// Awalan adalah awalan alamat seluruh layar GFK. main.go memasangnya pada middleware auth.
const Awalan = "/gfk"

// PeranGFK adalah kode peran pencatat jejak bila tidak ada sesi (uji unit).
const PeranGFK = "gfk"

// Handler melayani layar GFK.
type Handler struct {
	cfg   config.Config
	r     *web.Renderer
	s     *apotek.Store
	lk    *loket.Store
	impMu sync.Mutex
	imp   map[string]*sesiImporGFK
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, s *apotek.Store, lk *loket.Store) *Handler {
	return &Handler{cfg: cfg, r: r, s: s, lk: lk}
}

// Routes mendaftarkan rute GFK.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+Awalan, h.beranda)
	mux.HandleFunc("GET "+Awalan+"/stok", h.stok)
	mux.HandleFunc("GET "+Awalan+"/stok/terima", h.terimaForm)
	mux.HandleFunc("POST "+Awalan+"/stok/terima", h.terima)
	mux.HandleFunc("GET "+Awalan+"/stok/template.xlsx", h.imporTemplat)
	mux.HandleFunc("GET "+Awalan+"/stok/impor", h.imporHalaman)
	mux.HandleFunc("POST "+Awalan+"/stok/impor/pratinjau", h.imporPratinjau)
	mux.HandleFunc("POST "+Awalan+"/stok/impor/simpan", h.imporSimpan)
	mux.HandleFunc("POST "+Awalan+"/stok/{id}/koreksi", h.koreksi)
	mux.HandleFunc("POST "+Awalan+"/stok/{id}/edit-cepat", h.editCepat)
	mux.HandleFunc("GET "+Awalan+"/radar", h.radar)
	mux.HandleFunc("GET "+Awalan+"/lplpo", h.lplpo)
	mux.HandleFunc("GET "+Awalan+"/lplpo/{unit}", h.lplpoUnit)
	mux.HandleFunc("POST "+Awalan+"/lplpo/{unit}/setujui", h.lplpoSetujui)
	mux.HandleFunc("GET "+Awalan+"/rekap-pengajuan", h.rekapPengajuan)
	mux.HandleFunc("GET "+Awalan+"/rekap-pengajuan/ekspor.xlsx", h.rekapPengajuanXLSX)
	mux.HandleFunc("GET "+Awalan+"/sbbk", h.sbbkDaftar)
	mux.HandleFunc("POST "+Awalan+"/sbbk", h.sbbkBuat)
	mux.HandleFunc("POST "+Awalan+"/sbbk/koreksi", h.sbbkKoreksi)
	mux.HandleFunc("GET "+Awalan+"/sbbk/cetak", h.sbbkCetak)
}

type page struct {
	web.Base
	WS  *workspace.Workspace
	Tab string
	Now time.Time

	Pesan, Berhasil string
	Peringatan      apotek.Peringatan
	PeringatanGagal bool
	JmlBatch        int
	JmlObat         int

	Stok        []apotek.Batch
	Mutasi      []apotek.Mutasi
	ErrID       int64
	Impor       *apotek.HasilImporStok
	ImporToken  string
	Filter      string
	TotalBatch  int
	JmlPerluKFA int
	JmlEDDekat  int
	JmlEDLewat  int

	// Penerimaan.
	Q      string
	Hasil  []rajal.Obat
	Obat   *rajal.Obat
	Sumber []string
	F      map[string]string
	MinED  string

	// LPLPO.
	Bulan          string
	Pilihan        []pilihan
	Rekap          []BarisRekap
	Detail         apotek.LPLPO
	Unit           loket.Unit
	Tersedia       bool
	Pengajuan      apotek.PengajuanLPLPO
	AdaPengajuan   bool
	FilterStatus   string
	TotalUnitLPLPO int
	JmlLPLPODiaju  int
	JmlLPLPOSetuju int
	JmlLPLPOBelum  int
	StokGFKPerKFA  map[string]int
	NilaiSetuju    map[string]string
	CatatanGFK     string

	// Ringkasan agregat pengajuan obat (GFK & Dinkes, Zero Patient Data).
	RekapObat   *RekapPengajuanObat
	TampilSemua bool
	BukaObat    bool
	BukaUnit    bool

	// SBBK.
	Obatan        []ObatGFK
	Units         []loket.Unit
	NamaUnit      map[string]string
	Tujuan        string
	Jumlah        map[string]string
	PrefillBulan  string
	PrefillKosong []PrefillPeringatan
	PrefillKurang []PrefillPeringatan
	SBBKBulanIni  []apotek.SBBK
	FilterTujuan  string
	Daftar        []apotek.SBBK
	Dikoreksi     map[string]bool
	Surat         apotek.SBBK
	KoreksiSBBK   apotek.SBBKKoreksi
	AdaKoreksi    bool
	NamaTj        string
	AlasanKoreksi string
	KoreksiGagal  bool

	// Radar kedaluwarsa Puskesmas.
	Radar []BarisRadar
}

type pilihan struct{ Nilai, Label string }

// PrefillPeringatan mencatat obat dari LPLPO disetujui yang stok GFK-nya kosong atau kurang dari jumlah disetujui.
type PrefillPeringatan struct {
	KFA, Nama string
	Disetujui int
	StokGFK   int
}

// ObatGFK adalah ringkasan stok satu obat di GFK (batch yang belum kedaluwarsa).
type ObatGFK struct {
	KFA, Nama  string
	Total      int
	EDTerdekat time.Time
}

// BarisRekap adalah ringkasan LPLPO satu Puskesmas.
type BarisRekap struct {
	Unit            loket.Unit
	Item            int // obat yang tercatat
	Diminta         int // obat dengan permintaan lebih dari 0
	Permintaan      int // jumlah satuan permintaan
	StatusPengajuan string
	Galat           string
}

var namaBulan = [...]string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

func (h *Handler) base(r *http.Request, judul, tab string) page {
	p := page{
		Base: web.Base{Version: h.cfg.Version, Title: judul, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS},
		WS:   workspace.BySlug("gfk"), Tab: tab, Now: h.lk.Now(),
	}
	auth.IsiBase(r.Context(), &p.Base)
	return p
}

func (h *Handler) render(w http.ResponseWriter, status int, nama string, p page) {
	if err := h.r.Render(w, status, nama, "layout", p); err != nil {
		log.Printf("render %s: %v", nama, err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func (h *Handler) oleh(r *http.Request) audit.Pelaku { return auth.PelakuDari(r, PeranGFK) }

// lihat mencatat pembukaan halaman GFK di jejak aktivitas (AGENTS 3.5: tindakan baca ikut diaudit).
func (h *Handler) lihat(r *http.Request, halaman, target string) {
	h.lk.Catat(h.oleh(r), "VIEW "+halaman, target)
}

func (h *Handler) olehNama(r *http.Request) string {
	if sess, ok := auth.FromContext(r.Context()); ok {
		return sess.Nama
	}
	return PeranGFK
}

var (
	errEDFormat     = errors.New("isi tanggal kedaluwarsa dengan format YYYY-MM-DD")
	errJenisKoreksi = errors.New("pilih jenis koreksi stok yang sah")
)

// pesan mengubah galat stok menjadi kalimat aman untuk layar; galat lain dicatat dan diganti kalimat umum.
func pesan(err error) string {
	for _, aman := range []error{errEDFormat, errJenisKoreksi, apotek.ErrBatchFormat, apotek.ErrEDLewat, apotek.ErrEDBeda, apotek.ErrJumlahTerima, apotek.ErrSumber, apotek.ErrObat,
		apotek.ErrAlasan, apotek.ErrJumlahFisik, apotek.ErrTanpaUbah, apotek.ErrBatchTidak, apotek.ErrBelumED, apotek.ErrStokBerubah,
		apotek.ErrSBBKTujuan, apotek.ErrSBBKKosong, apotek.ErrSBBKJumlah, apotek.ErrBatasJumlah,
		apotek.ErrBatchNamaBeda, apotek.ErrNamaObat, apotek.ErrKFAFormat, apotek.ErrBatchBentrok, apotek.ErrEditKosong} {
		if errors.Is(err, aman) {
			return kapital(aman.Error()) + "."
		}
	}
	if errors.Is(err, apotek.ErrSBBKStok) {
		return kapital(err.Error()) + "."
	}
	log.Printf("gfk: %v", err)
	return "Perubahan belum tersimpan karena gangguan. Coba lagi."
}

func kapital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ringkasStok mengisi ringkasan stok GFK: jumlah batch dan obat berstok, serta radar kedaluwarsa dan stok kritis.
func (h *Handler) ringkasStok(ctx context.Context, p *page) {
	stok := h.s.Stok(apotek.UnitGFK)
	obat := map[string]bool{}
	for _, b := range stok {
		if b.Jumlah > 0 {
			p.JmlBatch++
			kunci := b.KFA
			if kunci == "" {
				kunci = "tanpa-kfa:" + strings.ToLower(b.Nama)
			}
			obat[kunci] = true
		}
	}
	p.JmlObat = len(obat)
	pr, err := h.s.RingkasanPeringatan(ctx, apotek.UnitGFK, p.Now)
	if err != nil {
		log.Printf("gfk: ringkasan peringatan: %v", err)
		p.PeringatanGagal = true
		return
	}
	p.Peringatan = pr
}

func (h *Handler) petaNamaUnit() map[string]string {
	out := make(map[string]string, len(h.lk.Units))
	for _, u := range h.lk.Units {
		out[u.ID] = u.Nama
	}
	return out
}

func (h *Handler) beranda(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "Beranda GFK", "beranda")
	h.lihat(r, "beranda GFK", "gfk")
	h.ringkasStok(r.Context(), &p)
	p.NamaUnit = h.petaNamaUnit()
	p.Daftar = h.s.SBBKTerbaru("", 5)
	p.Dikoreksi = make(map[string]bool, len(p.Daftar))
	for _, sb := range p.Daftar {
		if h.s.SBBKKoreksiDiMemori(sb.Nomor) {
			p.Dikoreksi[sb.Nomor] = true
		}
	}
	h.render(w, http.StatusOK, "gfk_beranda", p)
}

func (h *Handler) stokHalaman(w http.ResponseWriter, r *http.Request, status int, p page) {
	h.ringkasStok(r.Context(), &p)
	semua := h.s.Stok(apotek.UnitGFK)
	p.TotalBatch = len(semua)
	qLow := strings.ToLower(strings.TrimSpace(p.Q))
	switch p.Filter {
	case "perlu-kfa", "ed-dekat", "ed-lewat":
	default:
		p.Filter = ""
	}
	p.Stok = make([]apotek.Batch, 0, len(semua))
	for _, b := range semua {
		sisa := b.SisaHari(p.Now)
		if b.KFA == "" {
			p.JmlPerluKFA++
		}
		if sisa < 0 {
			p.JmlEDLewat++
		} else if sisa <= 90 {
			p.JmlEDDekat++
		}
		if qLow != "" &&
			!strings.Contains(strings.ToLower(b.Nama), qLow) &&
			!strings.Contains(strings.ToLower(b.Batch), qLow) &&
			!strings.Contains(strings.ToLower(b.KFA), qLow) {
			continue
		}
		switch p.Filter {
		case "perlu-kfa":
			if b.KFA != "" {
				continue
			}
		case "ed-dekat":
			if sisa < 0 || sisa > 90 {
				continue
			}
		case "ed-lewat":
			if sisa >= 0 {
				continue
			}
		}
		p.Stok = append(p.Stok, b)
	}
	m, err := h.s.Mutasi(r.Context(), apotek.UnitGFK, 30)
	if err != nil {
		log.Printf("gfk: mutasi stok: %v", err)
	}
	p.Mutasi = m
	h.render(w, status, "gfk_stok", p)
}

func (h *Handler) stok(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "Stok pusat", "stok")
	h.lihat(r, "stok pusat GFK", "gfk")
	p.Q = strings.TrimSpace(r.URL.Query().Get("q"))
	p.Filter = strings.TrimSpace(r.URL.Query().Get("filter"))
	switch r.URL.Query().Get("ok") {
	case "terima":
		p.Berhasil = "Penerimaan obat tersimpan."
	case "koreksi":
		p.Berhasil = "Koreksi stok tersimpan."
	case "edit":
		p.Berhasil = "Perubahan cepat stok tersimpan."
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
			p.Berhasil = fmt.Sprintf("Impor Excel selesai: %d baris tersimpan, %d baris gagal disimpan.", n, gagal)
		} else {
			p.Berhasil = fmt.Sprintf("Impor Excel selesai: %d baris tersimpan.", n)
		}
	}
	h.stokHalaman(w, r, http.StatusOK, p)
}

func (h *Handler) koreksi(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	p := h.base(r, "Stok pusat", "stok")
	id, idErr := strconv.ParseInt(r.PathValue("id"), 10, 64)
	jenis := r.PostFormValue("jenis")
	var err error
	switch {
	case idErr != nil || id <= 0:
		err = apotek.ErrBatchTidak
	case jenis == apotek.JenisKeluarED:
		err = h.s.Koreksi(r.Context(), apotek.UnitGFK, id, 0, jenis, r.PostFormValue("alasan"), h.olehNama(r), h.oleh(r))
	case jenis == apotek.JenisKoreksi:
		fisik, perr := strconv.Atoi(strings.TrimSpace(r.PostFormValue("fisik")))
		if perr != nil {
			err = apotek.ErrJumlahFisik
		} else {
			err = h.s.Koreksi(r.Context(), apotek.UnitGFK, id, fisik, jenis, r.PostFormValue("alasan"), h.olehNama(r), h.oleh(r))
		}
	default:
		err = errJenisKoreksi
	}
	if err != nil {
		p.Pesan, p.ErrID = pesan(err), id
		h.stokHalaman(w, r, http.StatusUnprocessableEntity, p)
		return
	}
	http.Redirect(w, r, Awalan+"/stok?ok=koreksi", http.StatusSeeOther)
}

func (h *Handler) terimaHalaman(w http.ResponseWriter, r *http.Request, status int, f map[string]string, msg string) {
	p := h.base(r, "Terima obat", "stok")
	p.Q, p.Sumber, p.F, p.Pesan = strings.TrimSpace(r.URL.Query().Get("q")), apotek.SumberPenerimaan, f, msg
	p.MinED = p.Now.Format("2006-01-02")
	cat := h.s.Katalog()
	if o, ok := cat.Obat(f["kfa"]); ok {
		p.Obat = &o
	} else if p.Q != "" {
		p.Hasil = cat.CariObat(p.Q, 15)
	}
	h.render(w, status, "gfk_terima", p)
}

func (h *Handler) terimaForm(w http.ResponseWriter, r *http.Request) {
	h.lihat(r, "formulir terima obat GFK", "gfk")
	h.terimaHalaman(w, r, http.StatusOK, map[string]string{"kfa": r.URL.Query().Get("kfa")}, "")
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
	q := apotek.PenerimaanStok{Unit: apotek.UnitGFK, KFA: f["kfa"], Batch: f["batch"], Sumber: f["sumber"], Dokumen: f["dokumen"], OlehNama: h.olehNama(r)}
	if o, ok := h.s.Katalog().Obat(f["kfa"]); ok {
		q.Nama = o.Nama
	}
	var err error
	if q.Nama == "" {
		err = apotek.ErrObat
	} else if q.ED, err = time.Parse("2006-01-02", f["ed"]); err != nil {
		err = errEDFormat
	} else if q.Jumlah, err = strconv.Atoi(f["jumlah"]); err != nil {
		err = apotek.ErrJumlahTerima
	} else {
		_, err = h.s.Terima(r.Context(), q, h.oleh(r))
	}
	if err != nil {
		h.terimaHalaman(w, r, http.StatusUnprocessableEntity, f, pesan(err))
		return
	}
	http.Redirect(w, r, Awalan+"/stok?ok=terima", http.StatusSeeOther)
}

// bulanDipilih membaca ?bulan=YYYY-MM dalam 6 bulan terakhir (bawaan: bulan berjalan).
func bulanDipilih(q string, now time.Time) (time.Time, []pilihan) {
	ini := apotek.AwalBulan(now)
	pil := make([]pilihan, 0, 6)
	pilih := ini
	for i := 0; i < 6; i++ {
		t := ini.AddDate(0, -i, 0)
		pil = append(pil, pilihan{Nilai: t.Format("2006-01"), Label: namaBulan[t.Month()] + " " + strconv.Itoa(t.Year())})
		if t.Format("2006-01") == q {
			pilih = t
		}
	}
	return pilih, pil
}

func (h *Handler) petaStokGFK(now time.Time) map[string]int {
	out := map[string]int{}
	for _, o := range h.obatGFK(now) {
		out[o.KFA] = o.Total
	}
	return out
}

func (h *Handler) isiRiwayatSBBKUnit(p *page, unitID string) {
	p.Daftar = h.s.SBBKTerbaru(unitID, 10)
	p.Dikoreksi = make(map[string]bool, len(p.Daftar))
	for _, sb := range p.Daftar {
		if h.s.SBBKKoreksiDiMemori(sb.Nomor) {
			p.Dikoreksi[sb.Nomor] = true
		}
	}
}

func (h *Handler) lplpo(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "LPLPO 26 Puskesmas", "lplpo")
	h.lihat(r, "rekap LPLPO GFK", "gfk")
	awal, pil := bulanDipilih(r.URL.Query().Get("bulan"), p.Now)
	p.Bulan, p.Pilihan = awal.Format("2006-01"), pil
	p.Q = strings.TrimSpace(r.URL.Query().Get("q"))
	p.FilterStatus = strings.TrimSpace(r.URL.Query().Get("status"))
	switch p.FilterStatus {
	case "diajukan", "disetujui", "belum":
	default:
		p.FilterStatus = ""
	}
	qLow := strings.ToLower(p.Q)
	for _, u := range h.lk.Units {
		b := BarisRekap{Unit: u}
		if pg, ok := h.s.PengajuanLPLPO(u.ID, p.Bulan); ok {
			b.StatusPengajuan = pg.Status
		}
		p.TotalUnitLPLPO++
		switch b.StatusPengajuan {
		case apotek.StatusLPLPODiajukan:
			p.JmlLPLPODiaju++
		case apotek.StatusLPLPODisetujui:
			p.JmlLPLPOSetuju++
		default:
			p.JmlLPLPOBelum++
		}
		if qLow != "" &&
			!strings.Contains(strings.ToLower(u.Nama), qLow) &&
			!strings.Contains(strings.ToLower(u.ID), qLow) {
			continue
		}
		switch p.FilterStatus {
		case "diajukan":
			if b.StatusPengajuan != apotek.StatusLPLPODiajukan {
				continue
			}
		case "disetujui":
			if b.StatusPengajuan != apotek.StatusLPLPODisetujui {
				continue
			}
		case "belum":
			if b.StatusPengajuan != "" {
				continue
			}
		}
		l, err := h.s.LPLPO(r.Context(), u.ID, awal)
		switch {
		case errors.Is(err, apotek.ErrParameterLPLPO):
			b.Galat = "Parameter LPLPO belum berlaku untuk bulan ini"
		case err != nil:
			log.Printf("gfk: LPLPO %q: %v", u.ID, err) // #nosec G706 -- nilai dikutip (%q), ID dari daftar tetap
			b.Galat = "Belum dapat dimuat"
		default:
			b.Item = len(l.Baris)
			for _, x := range l.Baris {
				if x.Permintaan > 0 {
					b.Diminta++
					b.Permintaan += x.Permintaan
				}
			}
		}
		p.Rekap = append(p.Rekap, b)
	}
	peringkat := func(st string) int {
		switch st {
		case apotek.StatusLPLPODiajukan:
			return 2
		case apotek.StatusLPLPODisetujui:
			return 1
		default:
			return 0
		}
	}
	sort.SliceStable(p.Rekap, func(i, j int) bool {
		pi, pj := peringkat(p.Rekap[i].StatusPengajuan), peringkat(p.Rekap[j].StatusPengajuan)
		if pi != pj {
			return pi > pj
		}
		return p.Rekap[i].Permintaan > p.Rekap[j].Permintaan
	})
	h.render(w, http.StatusOK, "gfk_lplpo", p)
}

func (h *Handler) lplpoUnit(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "LPLPO Puskesmas", "lplpo")
	id := r.PathValue("unit")
	for _, u := range h.lk.Units {
		if u.ID == id {
			p.Unit = u
		}
	}
	if p.Unit.ID == "" {
		http.NotFound(w, r)
		return
	}
	h.lihat(r, "LPLPO satu Puskesmas GFK", p.Unit.ID)
	awal, pil := bulanDipilih(r.URL.Query().Get("bulan"), p.Now)
	p.Bulan, p.Pilihan = awal.Format("2006-01"), pil
	if r.URL.Query().Get("ok") == "setuju" {
		p.Berhasil = "Persetujuan LPLPO tersimpan. Anda dapat langsung membuat SBBK sesuai persetujuan."
	}
	if pg, ok := h.s.PengajuanLPLPO(id, p.Bulan); ok {
		p.Pengajuan, p.AdaPengajuan = pg, true
	}
	p.StokGFKPerKFA = h.petaStokGFK(p.Now)
	h.isiRiwayatSBBKUnit(&p, id)
	l, err := h.s.LPLPO(r.Context(), id, awal)
	switch {
	case errors.Is(err, apotek.ErrParameterLPLPO):
		p.Pesan = "Parameter LPLPO belum berlaku untuk bulan ini."
	case err != nil:
		log.Printf("gfk: LPLPO %q: %v", id, err) // #nosec G706 -- nilai dikutip (%q) sehingga baris baru tidak dapat disisipkan
		p.Pesan = "LPLPO belum dapat dimuat. Coba lagi."
	default:
		p.Detail, p.Tersedia = l, true
	}
	h.render(w, http.StatusOK, "gfk_lplpo_unit", p)
}

// obatGFK merangkum stok GFK per obat dari batch yang belum kedaluwarsa dan sudah memiliki kode KFA resmi.
func (h *Handler) obatGFK(now time.Time) []ObatGFK {
	per := map[string]*ObatGFK{}
	for _, b := range h.s.Stok(apotek.UnitGFK) {
		if b.Jumlah <= 0 || b.Kedaluwarsa(now) || b.KFA == "" {
			continue
		}
		o := per[b.KFA]
		if o == nil {
			o = &ObatGFK{KFA: b.KFA, Nama: b.Nama, EDTerdekat: b.ED}
			per[b.KFA] = o
		}
		o.Total += b.Jumlah
		if b.ED.Before(o.EDTerdekat) {
			o.EDTerdekat = b.ED
		}
	}
	out := make([]ObatGFK, 0, len(per))
	for _, o := range per {
		out = append(out, *o)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Nama != out[j].Nama {
			return out[i].Nama < out[j].Nama
		}
		return out[i].KFA < out[j].KFA
	})
	return out
}

func (h *Handler) sbbkHalaman(w http.ResponseWriter, r *http.Request, status int, p page) {
	p.Obatan, p.Units = h.obatGFK(p.Now), h.lk.Units
	p.NamaUnit = h.petaNamaUnit()
	p.Daftar = h.s.SBBKTerbaru(p.FilterTujuan, 20)
	p.Dikoreksi = make(map[string]bool, len(p.Daftar))
	for _, sb := range p.Daftar {
		if h.s.SBBKKoreksiDiMemori(sb.Nomor) {
			p.Dikoreksi[sb.Nomor] = true
		}
	}
	h.render(w, status, "gfk_sbbk", p)
}

func (h *Handler) sbbkDaftar(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "SBBK dan distribusi", "sbbk")
	h.lihat(r, "daftar SBBK GFK", "gfk")
	if n := r.URL.Query().Get("nomor"); n != "" && r.URL.Query().Get("ok") == "1" {
		if sb, ok := h.s.SBBKByNomor(n); ok {
			p.Berhasil = "SBBK " + sb.Nomor + " tersimpan. Stok Apotek Puskesmas tujuan sudah bertambah."
		}
	}
	tujuan := strings.TrimSpace(r.URL.Query().Get("tujuan"))
	filterTujuan := strings.TrimSpace(r.URL.Query().Get("filter_tujuan"))
	for _, u := range h.lk.Units {
		if u.ID == tujuan {
			p.Tujuan = u.ID
		}
		if u.ID == filterTujuan {
			p.FilterTujuan = u.ID
		}
	}
	if bulan := strings.TrimSpace(r.URL.Query().Get("bulan")); p.Tujuan != "" && bulan != "" {
		if pg, ok := h.s.PengajuanLPLPO(p.Tujuan, bulan); ok && pg.Status == apotek.StatusLPLPODisetujui {
			p.PrefillBulan = pg.Bulan
			p.Jumlah = map[string]string{}
			stokGFK := map[string]int{}
			for _, o := range h.obatGFK(p.Now) {
				stokGFK[o.KFA] = o.Total
			}
			for _, it := range pg.Item {
				if it.Disetujui <= 0 {
					continue
				}
				p.Jumlah[it.KFA] = strconv.Itoa(it.Disetujui)
				tersedia := stokGFK[it.KFA]
				if tersedia == 0 {
					p.PrefillKosong = append(p.PrefillKosong, PrefillPeringatan{KFA: it.KFA, Nama: it.Nama, Disetujui: it.Disetujui, StokGFK: 0})
				} else if it.Disetujui > tersedia {
					p.PrefillKurang = append(p.PrefillKurang, PrefillPeringatan{KFA: it.KFA, Nama: it.Nama, Disetujui: it.Disetujui, StokGFK: tersedia})
				}
			}
			for _, sb := range h.s.SBBKTerbaru(p.Tujuan, 20) {
				if sb.Waktu.In(loket.WIB).Format("2006-01") == pg.Bulan && !h.s.SBBKKoreksiDiMemori(sb.Nomor) {
					p.SBBKBulanIni = append(p.SBBKBulanIni, sb)
				}
			}
		}
	}
	h.sbbkHalaman(w, r, http.StatusOK, p)
}

func (h *Handler) sbbkBuat(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	p := h.base(r, "SBBK dan distribusi", "sbbk")
	p.Tujuan, p.Jumlah = r.PostFormValue("tujuan"), map[string]string{}
	q := apotek.PermintaanSBBK{Asal: apotek.UnitGFK, Tujuan: p.Tujuan, Jumlah: map[string]int{}, OlehNama: h.olehNama(r)}
	var err error
	for k, v := range r.PostForm {
		kfa, ok := strings.CutPrefix(k, "j_")
		if !ok || len(v) == 0 || strings.TrimSpace(v[0]) == "" {
			continue
		}
		if _, ada := h.s.Katalog().Obat(kfa); strings.TrimSpace(kfa) == "" || !ada {
			err = apotek.ErrObat
			continue
		}
		p.Jumlah[kfa] = strings.TrimSpace(v[0])
		n, aerr := strconv.Atoi(p.Jumlah[kfa])
		if aerr != nil {
			err = apotek.ErrSBBKJumlah
			continue
		}
		q.Jumlah[kfa] = n
	}
	var sb apotek.SBBK
	if err == nil {
		sb, err = h.s.KirimSBBK(r.Context(), q, h.oleh(r))
	}
	if err != nil {
		p.Pesan = pesan(err)
		h.sbbkHalaman(w, r, http.StatusUnprocessableEntity, p)
		return
	}
	http.Redirect(w, r, Awalan+"/sbbk/cetak?nomor="+url.QueryEscape(sb.Nomor)+"&baru=1", http.StatusSeeOther)
}

func (h *Handler) sbbkCetak(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "SBBK", "sbbk")
	sb, ok := h.s.SBBKByNomor(r.URL.Query().Get("nomor"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	p.Surat = sb
	if kor, ada := h.s.SBBKKoreksiBySBBK(sb.Nomor); ada {
		p.KoreksiSBBK, p.AdaKoreksi = kor, true
	}
	for _, u := range h.lk.Units {
		if u.ID == sb.Tujuan {
			p.NamaTj = u.Nama
		}
	}
	if p.NamaTj == "" {
		p.NamaTj = sb.Tujuan
	}
	h.lk.Catat(h.oleh(r), "PRINT SBBK", sb.Nomor)
	p.Berhasil = ""
	switch r.URL.Query().Get("pdf") {
	case "tidak":
		p.Pesan = "PDF ber-QR belum dapat dibuat karena Typst belum terpasang di server ini."
	case "gagal":
		p.Pesan = "PDF belum dapat dibuat. Coba lagi."
	}
	if r.URL.Query().Get("baru") == "1" {
		p.Berhasil = "SBBK tersimpan. Stok Apotek Puskesmas tujuan sudah bertambah."
	} else if r.URL.Query().Get("ok") == "koreksi" && p.AdaKoreksi {
		p.Berhasil = "SBBK koreksi " + p.KoreksiSBBK.Nomor + " tersimpan. Stok GFK dan Puskesmas sudah dikembalikan."
	}
	h.render(w, http.StatusOK, "gfk_sbbk_cetak", p)
}

// BarisRadar adalah radar kedaluwarsa satu Puskesmas.
type BarisRadar struct {
	Unit loket.Unit
	apotek.RadarUnit
}

// radar menampilkan batch kedaluwarsa, kritis, dan mendekati ED di Apotek 26 Puskesmas (agregat obat saja).
func (h *Handler) radar(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "Radar kedaluwarsa Puskesmas", "radar")
	h.lihat(r, "radar kedaluwarsa Puskesmas GFK", "gfk")
	ids := make([]string, 0, len(h.lk.Units))
	for _, u := range h.lk.Units {
		ids = append(ids, u.ID)
	}
	hasil, err := h.s.RadarED(ids, p.Now)
	if err != nil {
		if errors.Is(err, apotek.ErrParameterLPLPO) {
			p.Pesan = "Ambang kedaluwarsa belum berlaku untuk bulan ini (parameter LPLPO berversi)."
		} else {
			log.Printf("gfk: radar kedaluwarsa: %v", err)
			p.Pesan = "Radar belum dapat dimuat. Coba lagi."
		}
		h.render(w, http.StatusOK, "gfk_radar", p)
		return
	}
	nama := map[string]loket.Unit{}
	for _, u := range h.lk.Units {
		nama[u.ID] = u
	}
	for _, x := range hasil {
		p.Radar = append(p.Radar, BarisRadar{Unit: nama[x.Unit], RadarUnit: x})
	}
	h.render(w, http.StatusOK, "gfk_radar", p)
}
