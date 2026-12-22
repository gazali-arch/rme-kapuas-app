package manajemen

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/konfigurasi"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// PemeriksaPIN memeriksa PIN tanda tangan pemilik sesi (dipenuhi *auth.Service).
type PemeriksaPIN interface {
	CekPIN(sess auth.Session, oleh audit.Pelaku, pin string) error
}

// Handler melayani halaman P1 Perencanaan.
type Handler struct {
	cfg config.Config
	r   *web.Renderer
	s   *Store
	lk  *loket.Store
	// PIN memeriksa PIN Kepala Puskesmas saat menetapkan dokumen. nil: tanpa PIN (uji unit).
	PIN PemeriksaPIN
	// Lokmin menyimpan notulen P2 Lokakarya Mini. nil: menu P2 tidak dipasang.
	Lokmin *StoreLokmin
	// Konfig menyediakan target resmi (jenis target_mutu) sebagai acuan identifikasi masalah. nil: tanpa daftar acuan.
	Konfig *konfigurasi.Store
}

// TargetRujukan adalah satu target resmi yang dapat dipakai sebagai acuan pengisian identifikasi masalah.
type TargetRujukan struct {
	Kunci, Nama, Kelompok, Target, Satuan, Arah, Sumber string
}

// Pakai menyatakan target dapat mengisi kolom Target (%) otomatis: hanya satuan persen.
func (t TargetRujukan) Pakai() bool { return t.Satuan == "persen" }

// targetRujukan membaca target resmi yang berlaku pada tanggal tertentu, urut kelompok lalu kunci.
func (h *Handler) targetRujukan(now time.Time) []TargetRujukan {
	if h.Konfig == nil {
		return nil
	}
	var out []TargetRujukan
	for _, b := range h.Konfig.Daftar("target_mutu", now) {
		if !b.AdaAktif {
			continue
		}
		n := b.Aktif.Nilai
		out = append(out, TargetRujukan{Kunci: b.Kunci, Nama: n["nama"], Kelompok: n["kelompok"], Target: n["target"], Satuan: n["satuan"], Arah: n["arah"], Sumber: n["sumber"]})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Kelompok < out[j].Kelompok })
	return out
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, s *Store, lk *loket.Store) *Handler {
	return &Handler{cfg: cfg, r: r, s: s, lk: lk}
}

// Routes mendaftarkan rute. Izin manajemen diperiksa middleware auth menurut awalan /rme/manajemen.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/manajemen", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/rme/manajemen/p1", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /rme/manajemen/p1", h.halaman)
	mux.HandleFunc("GET /rme/manajemen/p1/{tahun}/ruk", h.cetakRUK)
	mux.HandleFunc("POST /rme/manajemen/p1/{tahun}/{aksi}", h.aksi)
	if h.Lokmin != nil {
		mux.HandleFunc("GET /rme/manajemen/p2", h.p2Daftar)
		mux.HandleFunc("POST /rme/manajemen/p2", h.p2Buat)
		mux.HandleFunc("GET /rme/manajemen/p2/{id}", h.p2Detail)
		mux.HandleFunc("GET /rme/manajemen/p2/{id}/notulen", h.p2Notulen)
		mux.HandleFunc("POST /rme/manajemen/p2/{id}/{aksi}", h.p2Aksi)
	}
}

type page struct {
	web.Base
	WS    *workspace.Workspace
	All   []*workspace.Workspace
	Unit  loket.Unit
	Units []loket.Unit
	Now   time.Time

	Tahun     int
	Pilihan   []int
	R         Rencana
	M         *Master
	Pesan     string
	Berhasil  string
	BolehUbah bool
	BolehSah  bool
	Fokus     string // id masalah yang sedang dibuka
	Rujukan   []TargetRujukan
	Pakai     TargetRujukan // target resmi yang dipilih untuk mengisi formulir identifikasi masalah

	// P2 Lokakarya Mini.
	Daftar []Lokmin
	L      Lokmin
	JenisL JenisLokmin
	Status []Pilihan
}

func (h *Handler) base(r *http.Request, title string) page {
	u := h.lk.UnitByID(auth.UnitID(r))
	d := page{
		Base: web.Base{Version: h.cfg.Version, Title: title, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog, Unit: u, Units: h.lk.Units, Now: h.s.Now(), M: h.s.M,
	}
	auth.IsiBase(r.Context(), &d.Base)
	d.BolehUbah = auth.Boleh(d.PeranAktif, auth.IzinManajemen)
	d.BolehSah = auth.Boleh(d.PeranAktif, auth.IzinSahkanLaporan)
	return d
}

// tahunSah: tahun berjalan dan tahun rencana berikutnya (RUK disusun tahun N-1), serta satu tahun lalu untuk dilihat.
func (h *Handler) tahunSah(now time.Time) []int {
	y := now.In(loket.WIB).Year()
	return []int{y + 1, y, y - 1}
}

func (h *Handler) bacaTahun(s string, now time.Time) (int, bool) {
	pil := h.tahunSah(now)
	if s == "" {
		return pil[0], true
	}
	t, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	for _, x := range pil {
		if x == t {
			return t, true
		}
	}
	return 0, false
}

func (h *Handler) render(w http.ResponseWriter, status int, name string, d page) {
	w.Header().Set("Cache-Control", "no-store")
	if err := h.r.Render(w, status, name, "layout", d); err != nil {
		log.Printf("render %s: %v", name, err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func (h *Handler) halaman(w http.ResponseWriter, r *http.Request) {
	d := h.base(r, "P1 Perencanaan")
	t, ok := h.bacaTahun(r.URL.Query().Get("tahun"), d.Now)
	if !ok {
		http.Redirect(w, r, "/rme/manajemen/p1", http.StatusSeeOther)
		return
	}
	d.Tahun, d.Pilihan, d.R = t, h.tahunSah(d.Now), h.s.Get(d.Unit.ID, t)
	q := r.URL.Query()
	if q.Get("ok") != "" {
		d.Berhasil = "Perubahan tersimpan sebagai revisi baru."
	}
	if g := q.Get("galat"); g != "" && len(g) < 200 {
		d.Pesan = g
	}
	if f := q.Get("m"); f != "" && d.R.MasalahByID(f) >= 0 {
		d.Fokus = f
	}
	d.Rujukan = h.targetRujukan(d.Now)
	if k := q.Get("pakai"); k != "" {
		for _, t := range d.Rujukan {
			if t.Kunci == k && t.Pakai() {
				d.Pakai = t
			}
		}
	}
	h.render(w, http.StatusOK, "manajemen_p1", d)
}

func (h *Handler) cetakRUK(w http.ResponseWriter, r *http.Request) {
	d := h.base(r, "Rencana Usulan Kegiatan")
	t, ok := h.bacaTahun(r.PathValue("tahun"), d.Now)
	if !ok {
		http.NotFound(w, r)
		return
	}
	d.Tahun, d.R = t, h.s.Get(d.Unit.ID, t)
	h.render(w, http.StatusOK, "manajemen_ruk", d)
}

// angka membaca bilangan bulat tanpa pemisah ribuan ("1.500.000" atau "1500000").
func angka(s string) (int, error) {
	s = strings.NewReplacer(".", "", " ", "", "Rp", "", "rp", "").Replace(strings.TrimSpace(s))
	if s == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("bukan bilangan bulat: %w", err)
	}
	return n, nil
}

// Galat penetapan yang aman ditampilkan.
var (
	ErrBukanKapus = errors.New("hanya Kepala Puskesmas yang dapat menetapkan dokumen perencanaan")
	ErrPIN        = errors.New("PIN tanda tangan tidak sesuai")
)

var pesanAman = []error{ErrTerkunci, ErrTidakAda, ErrIsian, ErrSkor, ErrTanpaRUK, ErrBukanKapus, ErrPIN}

func (h *Handler) aksi(w http.ResponseWriter, r *http.Request) {
	d := h.base(r, "P1 Perencanaan")
	t, ok := h.bacaTahun(r.PathValue("tahun"), d.Now)
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if !ok || r.ParseForm() != nil {
		http.Redirect(w, r, "/rme/manajemen/p1", http.StatusSeeOther)
		return
	}
	sess, _ := auth.FromContext(r.Context())
	oleh, nama, unit := sess.Pelaku(d.Unit.ID), sess.Nama, d.Unit.ID
	f := func(k string) string { return r.PostFormValue(k) }
	ctx := r.Context()
	fokus := f("id")
	var err error
	switch r.PathValue("aksi") {
	case "masalah":
		tg, e1 := ParsePersen(f("target"))
		cp, e2 := ParsePersen(f("capaian"))
		if e1 != nil || e2 != nil {
			err = ErrIsian
			break
		}
		err = h.s.TambahMasalah(ctx, unit, t, Masalah{Klaster: f("klaster"), Indikator: f("indikator"), Target: tg, Capaian: cp, Uraian: f("uraian")}, nama, oleh)
	case "prioritas":
		metode := f("metode")
		skor := map[string]int{}
		for _, k := range h.s.M.KriteriaMetode(metode) {
			if v, e := strconv.Atoi(f("skor_" + k.Kode)); e == nil {
				skor[k.Kode] = v
			}
		}
		err = h.s.NilaiPrioritas(ctx, unit, t, fokus, metode, skor, nama, oleh)
	case "why":
		err = h.s.SimpanWhy(ctx, unit, t, fokus, r.PostForm["why"], nama, oleh)
	case "solusi":
		err = h.s.TambahSolusi(ctx, unit, t, fokus, Solusi{Penyebab: f("penyebab"), Alternatif: f("alternatif"), Terpilih: f("terpilih"),
			Inovasi: f("inovasi"), Kegiatan: f("kegiatan"), Output: f("output"), Outcome: f("outcome")}, nama, oleh)
	case "ruk":
		sas, e1 := angka(f("sasaran"))
		tgt, e2 := angka(f("target"))
		if e1 != nil || e2 != nil {
			err = ErrIsian
			break
		}
		err = h.s.TambahRUK(ctx, unit, t, BarisRUK{Klaster: f("klaster"), Upaya: f("upaya"), Kegiatan: f("kegiatan"), Tujuan: f("tujuan"),
			Sasaran: sas, Target: tgt, PJ: f("pj"), Kebutuhan: f("kebutuhan"), Sumber: f("sumber"), Mitra: f("mitra"),
			Indikator: f("indikator"), IndKlaster: f("ind_klaster"), MasalahID: f("masalah")}, nama, oleh)
		fokus = ""
	case "rincian":
		vol, e1 := angka(f("volume"))
		hrg, e2 := angka(f("harga"))
		if e1 != nil || e2 != nil {
			err = ErrIsian
			break
		}
		err = h.s.TambahRincian(ctx, unit, t, fokus, Rincian{Uraian: f("uraian"), Volume: vol, Satuan: f("satuan"), Harga: hrg}, nama, oleh)
		fokus = ""
	case "batal":
		err = h.s.Batalkan(ctx, unit, t, fokus, nama, oleh)
		fokus = ""
	case "tetapkan":
		if !d.BolehSah {
			err = ErrBukanKapus
			break
		}
		if h.PIN != nil {
			if e := h.PIN.CekPIN(sess, oleh, f("pin")); e != nil {
				err = fmt.Errorf("%w: %w", ErrPIN, e)
				break
			}
		}
		err = h.s.Tetapkan(ctx, unit, t, Penetapan{UserID: sess.UserID, Nama: nama}, oleh)
	default:
		http.NotFound(w, r)
		return
	}
	tujuan := "/rme/manajemen/p1?tahun=" + strconv.Itoa(t)
	if fokus != "" {
		tujuan += "&m=" + url.QueryEscape(fokus)
	}
	if err != nil {
		pesan := ""
		for _, a := range pesanAman {
			if errors.Is(err, a) {
				pesan = a.Error()
			}
		}
		if errors.Is(err, auth.ErrPINKosong) {
			pesan = "isi PIN tanda tangan"
		}
		if pesan == "" {
			log.Printf("perencanaan P1: %v", err)
			pesan = "perubahan belum tersimpan karena gangguan; coba lagi"
		}
		http.Redirect(w, r, tujuan+"&galat="+url.QueryEscape(strings.ToUpper(pesan[:1])+pesan[1:]+"."), http.StatusSeeOther) // #nosec G710 -- jalur lokal, pesan disandikan
		return
	}
	http.Redirect(w, r, tujuan+"&ok=1#"+r.PathValue("aksi"), http.StatusSeeOther) // #nosec G710 -- jalur lokal; aksi sudah dicocokkan dengan daftar
}
