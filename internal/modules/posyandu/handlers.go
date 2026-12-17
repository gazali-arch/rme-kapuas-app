package posyandu

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// Handler melayani halaman e-Posyandu.
type Handler struct {
	// Aset berisi static/js/posyandu-sw.js (service worker mode tanpa sinyal). nil: service worker tidak dilayani.
	Aset fs.FS
	cfg  config.Config
	r    *web.Renderer
	lk   *loket.Store
	s    *Store
	// Pratinjau impor Excel yang menunggu disimpan (excel_handlers.go).
	impMu sync.Mutex
	imp   map[string]*sesiImpor
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, lk *loket.Store, s *Store) *Handler {
	return &Handler{cfg: cfg, r: r, lk: lk, s: s}
}

// Routes mendaftarkan rute. Izin diperiksa middleware auth menurut awalan: /rme/posyandu (IzinPosyandu, hanya kader)
// dan /rme/laporan (IzinLaporan, Puskesmas induk).
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/posyandu", h.beranda)
	mux.HandleFunc("GET /rme/posyandu/catat/{kelompok}/{pid}", h.catatForm)
	mux.HandleFunc("POST /rme/posyandu/catat/{kelompok}/{pid}", h.catatSimpan)
	mux.HandleFunc("GET /rme/posyandu/hasil/{id}", h.hasil)
	mux.HandleFunc("GET /rme/posyandu/baru", h.baruForm)
	mux.HandleFunc("POST /rme/posyandu/baru", h.baruSimpan)
	mux.HandleFunc("GET /rme/posyandu/cadangan.json", h.cadangan)
	mux.HandleFunc("GET /rme/posyandu/kunjungan", h.kunjungan)
	mux.HandleFunc("POST /rme/posyandu/kunjungan/{pid}", h.kunjunganSimpan)
	mux.HandleFunc("GET /rme/posyandu/rekap-mingguan", h.rekapMingguan)
	mux.HandleFunc("POST /rme/posyandu/rekap-mingguan", h.rekapMingguanSimpan)
	mux.HandleFunc("GET /rme/posyandu/impor", h.imporHalaman)
	mux.HandleFunc("GET /rme/posyandu/impor/templat/{berkas}", h.imporTemplat)
	mux.HandleFunc("POST /rme/posyandu/impor", h.imporPratinjau)
	mux.HandleFunc("POST /rme/posyandu/impor/simpan", h.imporSimpan)
	mux.HandleFunc("GET /rme/posyandu/luring", h.luring)
	mux.HandleFunc("GET /rme/posyandu/luring/data.json", h.dataLuring)
	mux.HandleFunc("POST /rme/posyandu/sinkron", h.sinkron)
	mux.HandleFunc("GET /rme/posyandu/sw.js", h.sw)
	mux.HandleFunc("GET /rme/laporan/posyandu", h.rekap)
}

// Sasaran adalah satu hasil pencarian beserta kelompok yang cocok dengan umur dan jenis kelaminnya.
type Sasaran struct {
	P        loket.Pasien
	Kelompok []Kelompok
}

// BarisHari adalah satu catatan hari ini di daftar beranda.
type BarisHari struct {
	C    Catatan
	Nama string
}

type page struct {
	web.Base
	WS   *workspace.Workspace // layout rme (halaman rekap Puskesmas)
	All  []*workspace.Workspace
	Unit loket.Unit
	Now  time.Time
	M    *Master

	Pos    loket.PosyanduOpsi
	Desa   loket.DesaOpsi
	Ada    bool   // akun sudah ditugaskan ke Posyandu wilayah kerja Puskesmas ini
	Alasan string // penjelasan bila belum bisa mencatat

	Pilih    string // kelompok yang dipilih dari tombol besar
	Q        loket.Query
	Hasil    []Sasaran
	Dicari   bool
	Pesan    string
	Berhasil string
	HariIni  []BarisHari

	// Formulir pencatatan dan hasil.
	K       Kelompok
	P       loket.Pasien
	Isian   []Isian
	F       map[string]string
	Err     map[string]string
	Mutasi  string
	Riwayat []Catatan
	C       Catatan
	Ulang   bool // formulir yang sama terkirim ulang; catatan lama ditampilkan

	PenggunaID string // akun yang masuk: antrean luring hanya dikirim atas nama pemiliknya

	// Daftar kunjungan rumah.
	TL       []BarisTL
	JumlahTL int

	// Rekap mingguan ke Pustu.
	RM          *RekapMingguan
	MingguRM    string
	PilMingguRM []PilihanMinggu

	// Impor Excel: pratinjau dry-run.
	ImpKelompok                            Kelompok
	NamaBerkas, Token                      string
	Pratinjau                              []BarisPratinjau
	JmlHijau, JmlKuning, JmlMerah, JmlSiap int

	DesaPil []loket.DesaOpsi

	// Rekap per Posyandu (Puskesmas induk).
	Rekap   []BarisRekapUnit
	Jumlah  BarisRekap
	Periode string
	Bulan   string
	Pilihan []pilihanBulan
}

// BarisRekapUnit adalah satu baris rekap Puskesmas: Posyandu, desa, dan angkanya (nol tetap tampil).
type BarisRekapUnit struct {
	Pos  loket.PosyanduOpsi
	Desa string
	R    BarisRekap
}

func (h *Handler) konteks(r *http.Request, title string) (page, auth.Session) {
	sess, _ := auth.FromContext(r.Context())
	u := h.lk.UnitByID(auth.UnitID(r))
	d := page{
		Base: web.Base{Version: h.cfg.Version, Title: title, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog, Unit: u, Now: h.lk.Now(), M: h.s.M,
	}
	auth.IsiBase(r.Context(), &d.Base)
	id := sess.Aktif.Posyandu
	pos, ada := h.lk.PosyanduByID(id)
	switch {
	case id == "":
		d.Alasan = "Akun ini belum ditugaskan ke Posyandu. Minta Admin Puskesmas menetapkan Posyandu Anda di menu Admin, Akun dan peran."
	case !ada || !h.lk.PosyanduDiUnit(id, u):
		d.Alasan = "Posyandu penugasan akun ini bukan wilayah kerja " + u.Nama + ". Minta Admin Puskesmas memeriksa penugasan Anda."
	default:
		d.Pos, d.Ada = pos, true
		d.Desa, _ = h.lk.DesaByKode(pos.KodeDesa)
	}
	return d, sess
}

func (h *Handler) render(w http.ResponseWriter, status int, name string, d page) {
	w.Header().Set("Cache-Control", "no-store")
	if err := h.r.Render(w, status, name, "layout", d); err != nil {
		log.Printf("render %s: %v", name, err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func urlQuery(s string) string { return url.QueryEscape(s) }

// desaUnit mengembalikan desa wilayah kerja Puskesmas.
func (h *Handler) desaUnit(u loket.Unit) []loket.DesaOpsi {
	var out []loket.DesaOpsi
	for _, x := range h.lk.Desa {
		if x.Puskesmas == u.Nama {
			out = append(out, x)
		}
	}
	return out
}

// diWilayah: kader hanya melihat dan mencatat sasaran yang tinggal di wilayah kerja Puskesmasnya.
func (h *Handler) diWilayah(u loket.Unit, p loket.Pasien) bool {
	for _, x := range h.desaUnit(u) {
		if x.Nama == p.Desa {
			return true
		}
	}
	return false
}

func (h *Handler) kelompokCocok(p loket.Pasien, now time.Time) []Kelompok {
	bulan := rajal.UmurBulan(p, now)
	var out []Kelompok
	for _, k := range h.s.M.Kelompok {
		if k.Cocok(bulan, p.JK) {
			out = append(out, k)
		}
	}
	return out
}

func awalHari(t time.Time) time.Time {
	t = t.In(loket.WIB)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loket.WIB)
}

func (h *Handler) hariIni(d page) []BarisHari {
	awal := awalHari(d.Now)
	var out []BarisHari
	for _, c := range h.s.Antara(d.Unit.ID, d.Pos.ID, awal, awal.AddDate(0, 0, 1)) {
		p, _ := h.lk.PasienByID(c.PasienID)
		out = append(out, BarisHari{C: c, Nama: p.Nama})
	}
	return out
}

func (h *Handler) beranda(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "e-Posyandu")
	if !d.Ada {
		h.render(w, http.StatusOK, "posyandu", d)
		return
	}
	q := r.URL.Query()
	if _, ok := h.s.M.KelompokByKode(q.Get("kelompok")); ok {
		d.Pilih = q.Get("kelompok")
	}
	d.Q = loket.Query{Q: strings.TrimSpace(q.Get("q")), Nama: strings.TrimSpace(q.Get("nama")), Tgl: q.Get("tgl"), Desa: d.Desa.Nama}
	if d.Q.Q != "" || d.Q.Nama != "" || d.Q.Tgl != "" {
		d.Dicari = true
		hasil, pesan := h.lk.Cari(d.Q)
		d.Pesan = pesan
		for _, p := range hasil {
			if h.diWilayah(d.Unit, p) {
				d.Hasil = append(d.Hasil, Sasaran{P: p, Kelompok: h.kelompokCocok(p, d.Now)})
			}
		}
	}
	d.HariIni = h.hariIni(d)
	d.JumlahTL = len(h.s.DaftarTindakLanjut(d.Unit.ID, d.Pos.ID, d.Now, h.terlayani(d.Unit)))
	if g := q.Get("galat"); g != "" && len(g) < 200 {
		d.Pesan = g
	}
	if q.Get("ok") == "baru" {
		d.Berhasil = "Sasaran baru tersimpan. Pilih kelompok untuk mulai mencatat."
	}
	h.render(w, http.StatusOK, "posyandu", d)
}

func idMutasi() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("buat client_mutation_id: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// sasaran memeriksa Posyandu, kelompok, dan sasaran pada jalur catat. ok false: sudah dialihkan.
func (h *Handler) sasaran(w http.ResponseWriter, r *http.Request, d *page) bool {
	k, ok := h.s.M.KelompokByKode(r.PathValue("kelompok"))
	p, ada := h.lk.PasienByID(r.PathValue("pid"))
	switch {
	case !d.Ada:
		http.Redirect(w, r, "/rme/posyandu", http.StatusSeeOther)
		return false
	case !ok || !ada || !h.diWilayah(d.Unit, p):
		http.Redirect(w, r, "/rme/posyandu?galat="+urlQuery("Sasaran tidak ditemukan di wilayah kerja Puskesmas."), http.StatusSeeOther)
		return false
	}
	bulan := rajal.UmurBulan(p, d.Now)
	if bulan < 0 || !k.Cocok(bulan, p.JK) {
		pesan := "Sasaran ini tidak termasuk kelompok " + k.Nama + " (periksa umur dan jenis kelamin)."
		if bulan < 0 {
			pesan = "Tanggal lahir sasaran belum tercatat. Minta nakes Puskesmas melengkapinya."
		}
		http.Redirect(w, r, "/rme/posyandu?galat="+urlQuery(pesan), http.StatusSeeOther) // #nosec G710 -- jalur lokal, pesan disandikan
		return false
	}
	d.K, d.P, d.Isian = k, p, h.s.M.IsianUntuk(k.Kode, p.JK)
	d.Riwayat = h.s.Riwayat(p.ID, k.Kode, 3)
	return true
}

func (h *Handler) catatForm(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "Catat · e-Posyandu")
	if !h.sasaran(w, r, &d) {
		return
	}
	id, err := idMutasi()
	if err != nil {
		log.Printf("posyandu: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
		return
	}
	d.Mutasi, d.F, d.Err = id, map[string]string{}, map[string]string{}
	if d.K.Kode == Balita {
		d.F["cara_ukur"] = "Telentang"
		if rajal.UmurBulan(d.P, d.Now) >= 24 {
			d.F["cara_ukur"] = "Berdiri"
		}
	}
	h.render(w, http.StatusOK, "posyandu_catat", d)
}

func (h *Handler) catatSimpan(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "Catat · e-Posyandu")
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/rme/posyandu", http.StatusSeeOther)
		return
	}
	if !h.sasaran(w, r, &d) {
		return
	}
	d.F = map[string]string{}
	for _, x := range d.Isian {
		d.F[x.Kode] = strings.TrimSpace(r.PostFormValue(x.Kode))
	}
	d.Mutasi = r.PostFormValue("client_mutation_id")
	bersih, errs := h.s.M.Validasi(d.K.Kode, d.P.JK, d.F)
	d.Err = errs
	if len(errs) > 0 {
		h.render(w, http.StatusUnprocessableEntity, "posyandu_catat", d)
		return
	}
	c := Catatan{MutasiID: d.Mutasi, Unit: d.Unit.ID, Posyandu: d.Pos.ID, PasienID: d.P.ID, Kelompok: d.K.Kode, Isian: bersih,
		Oleh: sess.Nama, OlehID: sess.UserID}
	c, baru, err := h.s.Simpan(r.Context(), c, d.P.JK, rajal.UmurBulan(d.P, d.Now), sess.Pelaku(d.Unit.ID))
	if err != nil {
		pesan := ""
		for _, aman := range []error{ErrMutasi, ErrTidakCocok, ErrTanpaTglLhr} {
			if errors.Is(err, aman) {
				m := aman.Error()
				pesan = strings.ToUpper(m[:1]) + m[1:] + "."
			}
		}
		if pesan == "" {
			log.Printf("simpan catatan Posyandu: %v", err)
			pesan = "Catatan belum tersimpan karena gangguan. Isian masih di layar; coba simpan lagi."
		}
		d.Pesan = pesan
		h.render(w, http.StatusUnprocessableEntity, "posyandu_catat", d)
		return
	}
	tujuan := "/rme/posyandu/hasil/" + url.PathEscape(c.ID)
	if !baru {
		tujuan += "?ulang=1"
	}
	http.Redirect(w, r, tujuan, http.StatusSeeOther) // #nosec G710 -- jalur lokal, ID dari sistem
}

func (h *Handler) hasil(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "Hasil · e-Posyandu")
	c, ok := h.s.ByID(r.PathValue("id"))
	if !d.Ada || !ok || c.Unit != d.Unit.ID || c.Posyandu != d.Pos.ID {
		http.Redirect(w, r, "/rme/posyandu?galat="+urlQuery("Catatan tidak ditemukan di Posyandu ini."), http.StatusSeeOther)
		return
	}
	d.C, d.Ulang = c, r.URL.Query().Get("ulang") == "1"
	d.P, _ = h.lk.PasienByID(c.PasienID)
	d.K, _ = h.s.M.KelompokByKode(c.Kelompok)
	for _, x := range h.s.M.IsianUntuk(c.Kelompok, d.P.JK) {
		if c.Isian[x.Kode] != "" {
			d.Isian = append(d.Isian, x)
		}
	}
	h.render(w, http.StatusOK, "posyandu_hasil", d)
}

func (h *Handler) baruForm(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "Sasaran baru · e-Posyandu")
	if !d.Ada {
		http.Redirect(w, r, "/rme/posyandu", http.StatusSeeOther)
		return
	}
	d.F = map[string]string{"desa": d.Desa.Nama, "alamat": ""}
	for _, k := range []string{"nama", "nik", "tgl_lahir"} {
		if v := strings.TrimSpace(r.URL.Query().Get(k)); v != "" && len(v) < 100 {
			d.F[k] = v
		}
	}
	d.Err, d.DesaPil = map[string]string{}, h.desaUnit(d.Unit)
	h.render(w, http.StatusOK, "posyandu_baru", d)
}

func (h *Handler) baruSimpan(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "Sasaran baru · e-Posyandu")
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil || !d.Ada {
		http.Redirect(w, r, "/rme/posyandu", http.StatusSeeOther)
		return
	}
	d.DesaPil = h.desaUnit(d.Unit)
	d.F = loket.IsianPasienBaru(r)
	calon, errs := loket.ValidasiPasienBaru(d.F, d.Now, func(nama string) bool {
		for _, x := range d.DesaPil {
			if x.Nama == nama {
				return true
			}
		}
		return false
	})
	d.Err = errs
	if len(errs) > 0 {
		h.render(w, http.StatusUnprocessableEntity, "posyandu_baru", d)
		return
	}
	p, err := h.lk.TambahPasien(calon, sess.Pelaku(d.Unit.ID))
	if errors.Is(err, loket.ErrNIKGanda) {
		// Nama pemilik NIK tidak ditampilkan kepada kader: cukup arahkan ke pencarian.
		d.Err["nik"] = "NIK ini sudah terdaftar. Cari sasaran dengan NIK tersebut di beranda, jangan buat data ganda."
		h.render(w, http.StatusConflict, "posyandu_baru", d)
		return
	}
	if err != nil {
		log.Printf("tambah sasaran Posyandu: %v", err)
		d.Pesan = "Data belum tersimpan. Coba lagi."
		h.render(w, http.StatusInternalServerError, "posyandu_baru", d)
		return
	}
	http.Redirect(w, r, "/rme/posyandu?ok=baru&q="+urlQuery(p.NoRM), http.StatusSeeOther) // #nosec G710 -- jalur lokal, nomor RM dari sistem
}

// Cadangan adalah isi unduhan cadangan catatan hari ini (kolom minimum, tanpa NIK; AGENTS 11.8).
type Cadangan struct {
	Aplikasi string         `json:"aplikasi"`
	Posyandu string         `json:"posyandu"`
	Desa     string         `json:"desa"`
	Tanggal  string         `json:"tanggal"`
	Dibuat   time.Time      `json:"dibuat"`
	Catatan  []CadanganItem `json:"catatan"`
}

// CadanganItem adalah satu catatan pada berkas cadangan.
type CadanganItem struct {
	ID       string            `json:"id"`
	Waktu    time.Time         `json:"waktu"`
	Nama     string            `json:"nama"`
	Kelompok string            `json:"kelompok"`
	Isian    map[string]string `json:"isian"`
	Temuan   []Temuan          `json:"hasil"`
	Selisih  string            `json:"selisih_bb,omitempty"`
}

func (h *Handler) cadangan(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "e-Posyandu")
	if !d.Ada {
		http.Redirect(w, r, "/rme/posyandu", http.StatusSeeOther)
		return
	}
	out := Cadangan{Aplikasi: "e-Posyandu SIKDA-RME Kab. Kapuas", Posyandu: d.Pos.Nama, Desa: d.Desa.Nama,
		Tanggal: awalHari(d.Now).Format("2006-01-02"), Dibuat: d.Now, Catatan: []CadanganItem{}}
	for _, b := range h.hariIni(d) {
		out.Catatan = append(out.Catatan, CadanganItem{ID: b.C.ID, Waktu: b.C.Waktu, Nama: b.Nama, Kelompok: b.C.Kelompok,
			Isian: b.C.Isian, Temuan: b.C.Temuan, Selisih: b.C.Selisih})
	}
	body, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		log.Printf("cadangan Posyandu: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
		return
	}
	if h.s.Audit != nil {
		h.s.Audit(sess.Pelaku(d.Unit.ID), "EXPORT_DATA cadangan posyandu "+out.Tanggal, d.Pos.ID)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="cadangan-posyandu-`+out.Tanggal+`.json"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(body); err != nil {
		log.Printf("tulis cadangan Posyandu: %v", err)
	}
}

type pilihanBulan struct{ Nilai, Label string }

var namaBulanPanjang = [...]string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

func labelBulan(t time.Time) string {
	return fmt.Sprintf("%s %d", namaBulanPanjang[t.Month()], t.Year())
}

// bulan membaca ?bulan=YYYY-MM dalam 12 bulan terakhir (bawaan: bulan berjalan) dan mengembalikan rentangnya.
func bulan(q string, now time.Time) (awal, akhir time.Time, pil []pilihanBulan) {
	now = now.In(loket.WIB)
	ini := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	awal = ini
	for i := 0; i < 12; i++ {
		t := ini.AddDate(0, -i, 0)
		pil = append(pil, pilihanBulan{t.Format("2006-01"), labelBulan(t)})
		if t.Format("2006-01") == q {
			awal = t
		}
	}
	return awal, awal.AddDate(0, 1, 0), pil
}

// rekap menampilkan jumlah catatan per Posyandu wilayah kerja untuk Puskesmas induk. Posyandu tanpa catatan tetap
// tampil dengan angka 0 (zero reporting).
func (h *Handler) rekap(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "Rekap Posyandu")
	awal, akhir, pil := bulan(r.URL.Query().Get("bulan"), d.Now)
	d.Periode, d.Bulan, d.Pilihan = labelBulan(awal), awal.Format("2006-01"), pil
	m := h.s.Rekap(d.Unit.ID, awal, akhir)
	d.Jumlah = BarisRekap{Jumlah: map[string]int{}}
	for _, p := range h.lk.PosyanduUnit(d.Unit) {
		b := BarisRekap{Posyandu: p.ID, Jumlah: map[string]int{}}
		if x, ok := m[p.ID]; ok {
			b = *x
		}
		desa, _ := h.lk.DesaByKode(p.KodeDesa)
		d.Rekap = append(d.Rekap, BarisRekapUnit{Pos: p, Desa: desa.Nama, R: b})
		for k, n := range b.Jumlah {
			d.Jumlah.Jumlah[k] += n
		}
		d.Jumlah.Total += b.Total
		d.Jumlah.Sasaran += b.Sasaran
		d.Jumlah.Rujuk += b.Rujuk
		d.Jumlah.Naik += b.Naik
		d.Jumlah.TidakNaik += b.TidakNaik
	}
	h.render(w, http.StatusOK, "posyandu_rekap", d)
}
