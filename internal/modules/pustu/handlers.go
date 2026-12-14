// Package pustu melayani ruang kerja nakes Pustu/UPKDK (PRD 3.2, tahap 1: daring). Satu akun per nakes, ditugaskan
// Admin Puskesmas ke satu desa. Nakes mendaftarkan pasien sendiri di titik layanan desanya (Pustu, Polindes,
// Poskesdes), lalu memeriksa lewat layar pemeriksaan Rawat Jalan yang sama. Kunjungan langsung masuk RME Puskesmas
// induk. Sub-stok obat desa (tahap 2) dan mode tanpa sinyal (tahap 3) belum ada.
package pustu

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// Handler melayani halaman Pustu.
type Handler struct {
	cfg config.Config
	r   *web.Renderer
	lk  *loket.Store
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, lk *loket.Store) *Handler {
	return &Handler{cfg: cfg, r: r, lk: lk}
}

// Routes mendaftarkan rute Pustu. Izin (IzinPustu) diperiksa middleware auth menurut awalan /rme/pustu.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/pustu", h.beranda)
	mux.HandleFunc("POST /rme/pustu/daftar", h.daftar)
	mux.HandleFunc("GET /rme/pustu/baru", h.baruForm)
	mux.HandleFunc("POST /rme/pustu/baru", h.baruSimpan)
	mux.HandleFunc("POST /rme/pustu/bayar/{vid}", h.bayar)
	mux.HandleFunc("GET /rme/pustu/kuitansi/{vid}", h.kuitansi)
	mux.HandleFunc("POST /rme/pustu/setor", h.setor)
}

type page struct {
	web.Base
	WS    *workspace.Workspace
	All   []*workspace.Workspace
	Unit  loket.Unit
	Units []loket.Unit
	Now   time.Time

	Desa     loket.DesaOpsi
	AdaDesa  bool   // akun sudah ditugaskan ke desa wilayah kerja Puskesmas ini
	Alasan   string // penjelasan bila belum bisa melayani
	Titik    []loket.TitikLayanan
	NamaTtk  map[string]string
	Baris    []loket.Baris
	Q        loket.Query
	Hasil    []loket.Pasien
	Dicari   bool
	Pesan    string
	Berhasil string
	// Formulir pasien baru.
	F       map[string]string
	Err     map[string]string
	DesaPil []loket.DesaOpsi
	// Retribusi dan setoran ke Puskesmas.
	Retribusi loket.SetoranPustu
	B         loket.Baris // kuitansi
}

// konteks membaca sesi dan menyusun data dasar halaman. AdaDesa false bila akun belum dapat melayani di desa mana pun.
func (h *Handler) konteks(r *http.Request, title string) (page, auth.Session) {
	sess, _ := auth.FromContext(r.Context())
	u := h.lk.UnitByID(auth.UnitID(r))
	d := page{
		Base: web.Base{Version: h.cfg.Version, Title: title, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog, Unit: u, Units: h.lk.Units, Now: h.lk.Now(), NamaTtk: map[string]string{},
	}
	auth.IsiBase(r.Context(), &d.Base)
	kode := sess.Aktif.Desa
	desa, ada := h.lk.DesaByKode(kode)
	switch {
	case kode == "":
		d.Alasan = "Akun ini belum ditugaskan ke desa. Minta Admin Puskesmas menetapkan desa penugasan Anda di menu Admin, Akun dan peran."
	case !ada || !h.lk.DesaDiUnit(kode, u):
		d.Alasan = "Desa penugasan akun ini bukan wilayah kerja " + u.Nama + ". Minta Admin Puskesmas memeriksa penugasan Anda."
	default:
		d.Desa, d.AdaDesa = desa, true
		d.Titik = h.lk.TitikDesa(kode)
		for _, t := range d.Titik {
			d.NamaTtk[t.ID] = t.Nama
		}
		if len(d.Titik) == 0 {
			d.AdaDesa = false
			d.Alasan = "Desa " + desa.Nama + " belum punya titik layanan (Pustu, Polindes, Poskesdes) di data UPKDK."
		}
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

func (h *Handler) beranda(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "Pustu / UPKDK")
	if !d.AdaDesa {
		h.render(w, http.StatusOK, "pustu", d)
		return
	}
	d.Baris = h.lk.JejaringHariIni(d.Unit, d.Desa.Kode)
	d.Retribusi = h.lk.RetribusiPustu(d.Unit, d.Desa.Kode)
	q := r.URL.Query()
	d.Q = loket.Query{Q: strings.TrimSpace(q.Get("q")), Nama: strings.TrimSpace(q.Get("nama")), Tgl: q.Get("tgl"), Desa: d.Desa.Nama}
	if d.Q.Q != "" || d.Q.Nama != "" || d.Q.Tgl != "" {
		d.Dicari = true
		d.Hasil, d.Pesan = h.lk.Cari(d.Q)
	}
	switch q.Get("ok") {
	case "daftar":
		d.Berhasil = "Pasien didaftarkan. Tekan Periksa pada daftar di bawah untuk mulai memeriksa."
	case "bayar":
		d.Berhasil = "Retribusi diterima. Cetak kuitansi untuk pasien."
	case "setor":
		d.Berhasil = "Setoran dicatat. Serahkan uang ke kasir Puskesmas; kasir akan menandai setoran diterima."
	}
	if g := q.Get("galat"); g != "" && len(g) < 200 {
		d.Pesan = g
	}
	h.render(w, http.StatusOK, "pustu", d)
}

// pesanAman adalah galat pendaftaran yang boleh ditampilkan apa adanya.
var pesanAman = []error{loket.ErrTitikTidakAda, loket.ErrTitikLuarDesa, loket.ErrDesaLuarUnit, loket.ErrSudahTerdaftar,
	loket.ErrNakesKosong, loket.ErrPenjaminTakSah, loket.ErrBPJSTidakAktif, loket.ErrPasienTidakAda, loket.ErrBukanPustu,
	loket.ErrTanpaSetoran}

// kembali mengarahkan ke beranda Pustu dengan pesan galat yang aman, atau pesan umum (galat dicatat di log).
func kembali(w http.ResponseWriter, r *http.Request, err error, konteks string) {
	pesan := ""
	for _, aman := range pesanAman {
		if errors.Is(err, aman) {
			m := aman.Error()
			pesan = strings.ToUpper(m[:1]) + m[1:] + "."
		}
	}
	if pesan == "" {
		log.Printf("%s: %v", konteks, err)
		pesan = "Perubahan belum tersimpan karena gangguan. Coba lagi."
	}
	http.Redirect(w, r, "/rme/pustu?galat="+urlQuery(pesan), http.StatusSeeOther) // #nosec G710 -- jalur lokal, pesan disandikan
}

// bayar: nakes Pustu menerima retribusi tunai pasien umum.
func (h *Handler) bayar(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "Pustu / UPKDK")
	if !d.AdaDesa {
		http.Redirect(w, r, "/rme/pustu", http.StatusSeeOther)
		return
	}
	if err := h.lk.BayarJejaring(d.Unit, d.Desa.Kode, r.PathValue("vid"), sess.Nama, sess.Pelaku(d.Unit.ID)); err != nil {
		kembali(w, r, err, "retribusi Pustu")
		return
	}
	http.Redirect(w, r, "/rme/pustu?ok=bayar", http.StatusSeeOther)
}

// kuitansi menampilkan kuitansi retribusi kunjungan Pustu di desa sendiri.
func (h *Handler) kuitansi(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "Kuitansi · Pustu")
	b, ok := h.lk.KunjunganByID(r.PathValue("vid"))
	t, ada := h.lk.TitikByID(b.K.TitikLayanan)
	if !d.AdaDesa || !ok || !ada || t.KodeDesa != d.Desa.Kode || h.lk.UnitKunjungan(b.K.ID) != d.Unit.ID || b.K.Bayar.NoKuitansi == "" {
		http.Redirect(w, r, "/rme/pustu?galat="+urlQuery("Kuitansi belum tersedia untuk kunjungan ini."), http.StatusSeeOther)
		return
	}
	d.B = b
	h.render(w, http.StatusOK, "pustu_kuitansi", d)
}

// setor mencatat penyetoran seluruh retribusi desa yang belum disetor ke Puskesmas.
func (h *Handler) setor(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "Pustu / UPKDK")
	if !d.AdaDesa {
		http.Redirect(w, r, "/rme/pustu", http.StatusSeeOther)
		return
	}
	if _, err := h.lk.SetorPustu(d.Unit, d.Desa.Kode, sess.Nama, sess.Pelaku(d.Unit.ID)); err != nil {
		kembali(w, r, err, "setoran Pustu")
		return
	}
	http.Redirect(w, r, "/rme/pustu?ok=setor", http.StatusSeeOther)
}

func (h *Handler) daftar(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "Pustu / UPKDK")
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil || !d.AdaDesa {
		http.Redirect(w, r, "/rme/pustu", http.StatusSeeOther)
		return
	}
	titik := r.PostFormValue("titik")
	if titik == "" && len(d.Titik) == 1 {
		titik = d.Titik[0].ID
	}
	_, err := h.lk.DaftarKunjunganJejaring(d.Unit, d.Desa.Kode, r.PostFormValue("pasien"), titik, sess.Nama,
		r.PostFormValue("penjamin"), sess.Pelaku(d.Unit.ID))
	if err != nil {
		pesan := ""
		for _, aman := range pesanAman {
			if errors.Is(err, aman) {
				m := aman.Error()
				pesan = strings.ToUpper(m[:1]) + m[1:] + "."
			}
		}
		if pesan == "" {
			log.Printf("daftar kunjungan Pustu: %v", err)
			pesan = "Pendaftaran belum tersimpan karena gangguan. Coba lagi."
		}
		http.Redirect(w, r, "/rme/pustu?galat="+urlQuery(pesan), http.StatusSeeOther) // #nosec G710 -- jalur lokal, pesan disandikan
		return
	}
	http.Redirect(w, r, "/rme/pustu?ok=daftar", http.StatusSeeOther)
}

func (h *Handler) baruForm(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "Pasien baru · Pustu")
	if !d.AdaDesa {
		http.Redirect(w, r, "/rme/pustu", http.StatusSeeOther)
		return
	}
	d.F = map[string]string{"desa": d.Desa.Nama}
	for _, k := range []string{"nama", "nik", "tgl_lahir"} {
		if v := strings.TrimSpace(r.URL.Query().Get(k)); v != "" {
			d.F[k] = v
		}
	}
	d.Err, d.DesaPil = map[string]string{}, h.desaUnit(d.Unit)
	h.render(w, http.StatusOK, "pustu_baru", d)
}

func (h *Handler) baruSimpan(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "Pasien baru · Pustu")
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil || !d.AdaDesa {
		http.Redirect(w, r, "/rme/pustu", http.StatusSeeOther)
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
		h.render(w, http.StatusUnprocessableEntity, "pustu_baru", d)
		return
	}
	p, err := h.lk.TambahPasien(calon, sess.Pelaku(d.Unit.ID))
	if errors.Is(err, loket.ErrNIKGanda) {
		d.Err["nik"] = "NIK ini sudah terdaftar atas nama " + p.Nama + ". Cari pasien itu di halaman Pustu, jangan buat data ganda."
		h.render(w, http.StatusConflict, "pustu_baru", d)
		return
	}
	if err != nil {
		log.Printf("tambah pasien Pustu: %v", err)
		d.Pesan = "Data belum tersimpan. Coba lagi."
		h.render(w, http.StatusInternalServerError, "pustu_baru", d)
		return
	}
	http.Redirect(w, r, "/rme/pustu?q="+urlQuery(p.NoRM), http.StatusSeeOther) // #nosec G710 -- jalur lokal, nomor RM dari sistem
}

// desaUnit mengembalikan desa wilayah kerja Puskesmas untuk pilihan alamat pasien baru.
func (h *Handler) desaUnit(u loket.Unit) []loket.DesaOpsi {
	var out []loket.DesaOpsi
	for _, x := range h.lk.Desa {
		if x.Puskesmas == u.Nama {
			out = append(out, x)
		}
	}
	return out
}

func urlQuery(s string) string { return url.QueryEscape(s) }
