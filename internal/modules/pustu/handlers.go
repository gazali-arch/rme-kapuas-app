// Package pustu melayani ruang kerja nakes Pustu/UPKDK (PRD 3.2, tahap 1: daring). Satu akun per nakes, ditugaskan
// Admin Puskesmas ke satu desa. Nakes mendaftarkan pasien sendiri di titik layanan desanya (Pustu, Polindes,
// Poskesdes), lalu memeriksa lewat layar pemeriksaan Rawat Jalan yang sama. Kunjungan langsung masuk RME Puskesmas
// induk. Sub-stok obat desa (tahap 2) dan mode tanpa sinyal (tahap 3) belum ada.
package pustu

import (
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
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/posyandu"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pws"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// Handler melayani halaman Pustu.
type Handler struct {
	cfg config.Config
	r   *web.Renderer
	lk  *loket.Store
	// Rj dan Farmasi menyediakan resep dan sub-stok obat desa. nil: bagian obat tidak ditampilkan (uji unit).
	Rj      *rajal.Store
	Farmasi *apotek.Store
	// Inap menyimpan catatan persalinan di titik layanan (formulir PONED yang sama). nil: tombol persalinan tidak tampil.
	Inap *ranap.Store
	// Aset adalah berkas statis tersemat (service worker mode tanpa sinyal). nil: service worker tidak dilayani.
	Aset fs.FS
	// sinkronMu menyerialkan kiriman antrean tanpa sinyal.
	sinkronMu sync.Mutex
	// Posyandu menyimpan laporan mingguan kader. nil: rekap kader tidak tersedia.
	Posyandu *posyandu.Store
	// Sasaran memberi sasaran tahunan desa untuk PWS desa. nil: kolom sasaran kosong.
	Sasaran pws.SasaranFn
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
	mux.HandleFunc("GET /rme/pustu/obat/{vid}", h.obat)
	mux.HandleFunc("POST /rme/pustu/obat/{vid}", h.serahkan)
	mux.HandleFunc("POST /rme/pustu/kiriman/{id}/terima", h.terimaKiriman)
	mux.HandleFunc("POST /rme/pustu/persalinan/{vid}", h.persalinan)
	mux.HandleFunc("GET /rme/pustu/mingguan", h.mingguan)
	mux.HandleFunc("GET /rme/pustu/pws", h.pwsDesa)
	mux.HandleFunc("GET /rme/pustu/luring", h.luring)
	mux.HandleFunc("GET /rme/pustu/luring/data.json", h.dataLuring)
	mux.HandleFunc("POST /rme/pustu/sinkron", h.sinkron)
	mux.HandleFunc("GET /rme/pustu/sw.js", h.sw)
	mux.HandleFunc("GET /rme/pustu/rekap-kader", h.rekapKader)
	// Rekap per titik layanan untuk Puskesmas induk (izin laporan, awalan /rme/laporan).
	mux.HandleFunc("GET /rme/laporan/jejaring", h.rekapUnit)
}

type page struct {
	web.Base
	WS    *workspace.Workspace
	All   []*workspace.Workspace
	Unit  loket.Unit
	Units []loket.Unit
	Now   time.Time

	Desa    loket.DesaOpsi
	AdaDesa bool   // akun sudah ditugaskan ke desa wilayah kerja Puskesmas ini
	Alasan  string // penjelasan bila belum bisa melayani
	Titik   []loket.TitikLayanan
	NamaTtk map[string]string
	Layanan []loket.LayananJejaring // layanan siklus hidup Pustu untuk formulir pendaftaran
	// Bersalin: vid kunjungan KIA dan KB ke ID catatan persalinan (R-...) yang sudah dibuka; BisaBersalin: Inap terpasang.
	Bersalin     map[string]string
	BisaBersalin bool
	Baris        []loket.Baris
	Q            loket.Query
	Hasil        []loket.Pasien
	Dicari       bool
	Pesan        string
	Berhasil     string
	// Formulir pasien baru.
	F       map[string]string
	Err     map[string]string
	DesaPil []loket.DesaOpsi
	// Retribusi dan setoran ke Puskesmas.
	Retribusi loket.SetoranPustu
	B         loket.Baris // kuitansi
	// Obat: sub-stok desa, kiriman dari Apotek, dan status penyerahan obat per kunjungan.
	Stok     []apotek.Batch
	Kiriman  []apotek.Distribusi
	ObatKun  map[string]string // vid: "serahkan" (resep siap diserahkan) atau "diserahkan"
	Rencana  []apotek.BarisSerah
	Serah    *apotek.Penyerahan
	Selesai  bool
	Penerima string
	// Rekap per titik layanan (AGENTS 2: kolom pertama "Titik Layanan" di e-Pustu).
	Rekap      []loket.BarisJejaring
	Periode    string
	Bulan      string
	Pilihan    []pilihanBulan
	PenggunaID string // akun yang masuk: antrean tanpa sinyal hanya dikirim atas nama pemiliknya
	// Laporan mingguan kader.
	Kader    *RekapKader
	PilKader []pilihanBulan
	// Ringkasan PWS desa.
	PWS      *pws.Desa
	PWSTahun int
	// Rekap mingguan kunjungan rumah.
	Minggu    *pws.RekapMinggu
	Mgg       string
	PilMinggu []pws.Pilihan
}

type pilihanBulan struct{ Nilai, Label string }

var namaBulan = [...]string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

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

func labelBulan(t time.Time) string { return fmt.Sprintf("%s %d", namaBulan[t.Month()], t.Year()) }

// rekapUnit menampilkan rekap kunjungan dan retribusi per titik layanan seluruh desa wilayah kerja Puskesmas.
func (h *Handler) rekapUnit(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "Rekap Pustu / UPKDK")
	awal, akhir, pil := bulan(r.URL.Query().Get("bulan"), d.Now)
	d.Rekap, d.Periode, d.Bulan, d.Pilihan = h.lk.RekapJejaring(d.Unit, "", awal, akhir), labelBulan(awal), awal.Format("2006-01"), pil
	h.render(w, http.StatusOK, "pustu_rekap", d)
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
	d.Layanan = loket.LayananPustu
	if h.Inap != nil {
		d.BisaBersalin, d.Bersalin = true, map[string]string{}
		for _, b := range d.Baris {
			if id, ada := h.Inap.DariKunjungan(b.K.ID); ada {
				d.Bersalin[b.K.ID] = id
			}
		}
	}
	d.Retribusi = h.lk.RetribusiPustu(d.Unit, d.Desa.Kode)
	awal, akhir, _ := bulan("", d.Now)
	d.Rekap, d.Periode = h.lk.RekapJejaring(d.Unit, d.Desa.Kode, awal, akhir), labelBulan(awal)
	if h.Farmasi != nil && h.Rj != nil {
		d.Stok = h.Farmasi.StokLokasi(d.Unit.ID, apotek.LokasiDesa(d.Desa.Kode))
		d.Kiriman = h.Farmasi.DistribusiUnit(d.Unit.ID, d.Desa.Kode)
		d.ObatKun = map[string]string{}
		for _, b := range d.Baris {
			if _, ok := h.Farmasi.Penyerahan(b.K.ID); ok {
				d.ObatKun[b.K.ID] = "diserahkan"
			} else if e := h.Rj.Get(b.K.ID); e.Selesai && len(e.Resep) > 0 {
				d.ObatKun[b.K.ID] = "serahkan"
			}
		}
	}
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
	case "terima":
		d.Berhasil = "Kiriman obat diterima dan masuk sub-stok desa."
	case "obat":
		d.Berhasil = "Obat diserahkan dan sub-stok desa sudah dipotong."
	}
	if g := q.Get("galat"); g != "" && len(g) < 200 {
		d.Pesan = g
	}
	h.render(w, http.StatusOK, "pustu", d)
}

// pesanAman adalah galat pendaftaran yang boleh ditampilkan apa adanya.
// jenisAtauSakit: formulir lama tanpa pilihan jenis dianggap kunjungan sakit.
func jenisAtauSakit(j string) string {
	if j == "" {
		return "Sakit"
	}
	return j
}

var pesanAman = []error{loket.ErrJenisJejaring, loket.ErrLayananJejaring, loket.ErrTitikTidakAda, loket.ErrTitikLuarDesa, loket.ErrDesaLuarUnit, loket.ErrSudahTerdaftar,
	loket.ErrNakesKosong, loket.ErrPenjaminTakSah, loket.ErrBPJSTidakAktif, loket.ErrPasienTidakAda, loket.ErrBukanPustu,
	loket.ErrTanpaSetoran, apotek.ErrDistribusiTidak, apotek.ErrStokBerubah, apotek.ErrSudahDiserahkan, apotek.ErrBelumSelesai,
	apotek.ErrTanpaResep, apotek.ErrPenerima}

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
	d.B = h.lk.Tampilkan(b)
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
	var err error
	if layanan := r.PostFormValue("layanan"); layanan != "" {
		_, err = h.lk.DaftarLayananJejaring(d.Unit, d.Desa.Kode, r.PostFormValue("pasien"), titik, sess.Nama,
			r.PostFormValue("penjamin"), layanan, sess.Pelaku(d.Unit.ID))
	} else {
		_, err = h.lk.DaftarKunjunganJejaring(d.Unit, d.Desa.Kode, r.PostFormValue("pasien"), titik, sess.Nama,
			r.PostFormValue("penjamin"), jenisAtauSakit(r.PostFormValue("jenis")), sess.Pelaku(d.Unit.ID))
	}
	if err != nil {
		pesan := ""
		var ue loket.UmurLayananError
		if errors.As(err, &ue) {
			m := ue.Error()
			pesan = strings.ToUpper(m[:1]) + m[1:] + "."
		}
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

// persalinan membuka catatan persalinan di titik layanan dari kunjungan KIA dan KB, lalu membuka formulir PONED.
func (h *Handler) persalinan(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "Pustu / UPKDK")
	vid := r.PathValue("vid")
	b, ok := h.lk.KunjunganByID(vid)
	if h.Inap == nil || !d.AdaDesa || !ok || h.lk.UnitKunjungan(vid) != d.Unit.ID {
		http.NotFound(w, r)
		return
	}
	if t, ada := h.lk.TitikByID(b.K.TitikLayanan); !ada || t.KodeDesa != d.Desa.Kode {
		http.NotFound(w, r) // bukan kunjungan di desa penugasan
		return
	}
	x, err := h.Inap.MasukPustu(r.Context(), d.Unit, vid, sess.Nama, sess.Pelaku(d.Unit.ID))
	switch {
	case errors.Is(err, ranap.ErrSudahMasuk):
		id, _ := h.Inap.DariKunjungan(vid)
		http.Redirect(w, r, "/rme/ranap/"+id+"?tab=persalinan", http.StatusSeeOther) // #nosec G710 -- jalur lokal; ID catatan dari penyimpanan
		return
	case err != nil:
		pesan := "Catatan persalinan belum dapat dibuka. Coba lagi."
		for _, aman := range []error{ranap.ErrBukanPustu, ranap.ErrBukanKIAKB, ranap.ErrKunjunganBatal, ranap.ErrWajib} {
			if errors.Is(err, aman) {
				m := aman.Error()
				pesan = strings.ToUpper(m[:1]) + m[1:] + "."
			}
		}
		if pesan == "Catatan persalinan belum dapat dibuka. Coba lagi." {
			log.Printf("buka persalinan Pustu: %v", err)
		}
		http.Redirect(w, r, "/rme/pustu?galat="+urlQuery(pesan), http.StatusSeeOther) // #nosec G710 -- jalur lokal, pesan disandikan
		return
	}
	http.Redirect(w, r, "/rme/ranap/"+x.ID+"?tab=persalinan", http.StatusSeeOther) // #nosec G710 -- jalur lokal; ID catatan dibuat server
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

// kunjunganDesa memuat kunjungan Pustu di desa penugasan untuk layar obat.
func (h *Handler) kunjunganDesa(r *http.Request, d *page) (loket.Baris, bool) {
	b, ok := h.lk.KunjunganByID(r.PathValue("vid"))
	if !ok || !d.AdaDesa || h.Farmasi == nil || h.Rj == nil || h.lk.UnitKunjungan(b.K.ID) != d.Unit.ID {
		return loket.Baris{}, false
	}
	t, ada := h.lk.TitikByID(b.K.TitikLayanan)
	return b, ada && t.KodeDesa == d.Desa.Kode
}

// obat menampilkan resep kunjungan Pustu dan rencana pengambilan dari sub-stok desa (FEFO).
func (h *Handler) obat(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "Serahkan obat · Pustu")
	b, ok := h.kunjunganDesa(r, &d)
	if !ok {
		kembali(w, r, loket.ErrBukanPustu, "obat Pustu")
		return
	}
	h.isiObat(&d, b)
	h.render(w, http.StatusOK, "pustu_obat", d)
}

func (h *Handler) isiObat(d *page, b loket.Baris) {
	d.B = b
	e := h.Rj.Get(b.K.ID)
	d.Selesai = e.Selesai
	if p, ok := h.Farmasi.Penyerahan(b.K.ID); ok {
		d.Serah = &p
		return
	}
	d.Rencana = h.Farmasi.RencanaLokasi(d.Unit.ID, apotek.LokasiDesa(d.Desa.Kode), e.Resep)
}

// serahkan memotong sub-stok desa untuk resep kunjungan Pustu. Telaah resep tidak diwajibkan (kewenangan apoteker).
func (h *Handler) serahkan(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	d, sess := h.konteks(r, "Serahkan obat · Pustu")
	b, ok := h.kunjunganDesa(r, &d)
	if !ok || r.ParseForm() != nil {
		kembali(w, r, loket.ErrBukanPustu, "obat Pustu")
		return
	}
	e := h.Rj.Get(b.K.ID)
	var err error
	if !e.Selesai {
		err = apotek.ErrBelumSelesai
	} else {
		_, err = h.Farmasi.Serahkan(r.Context(), apotek.Permintaan{Lokasi: apotek.LokasiDesa(d.Desa.Kode), Jejaring: true, Unit: d.Unit.ID,
			VID: b.K.ID, VisitedAt: b.K.Daftar, Resep: e.Resep, Penerima: r.PostFormValue("penerima"),
			Catatan: "Diserahkan di " + h.namaTitik(b.K.TitikLayanan), OlehID: sess.UserID, Nama: sess.Nama, Peran: sess.Aktif.Peran},
			sess.Pelaku(d.Unit.ID))
	}
	if err != nil {
		h.isiObat(&d, b)
		d.Penerima = r.PostFormValue("penerima")
		d.Pesan = ""
		for _, aman := range pesanAman {
			if errors.Is(err, aman) {
				d.Pesan = strings.ToUpper(aman.Error()[:1]) + aman.Error()[1:] + "."
			}
		}
		if d.Pesan == "" {
			log.Printf("serahkan obat Pustu: %v", err)
			d.Pesan = "Obat belum diserahkan karena gangguan. Coba lagi."
		}
		h.render(w, http.StatusUnprocessableEntity, "pustu_obat", d)
		return
	}
	http.Redirect(w, r, "/rme/pustu?ok=obat", http.StatusSeeOther)
}

func (h *Handler) namaTitik(id string) string {
	if t, ok := h.lk.TitikByID(id); ok {
		return t.Nama
	}
	return "Pustu"
}

// terimaKiriman: nakes Pustu menerima obat kiriman Apotek ke sub-stok desa (serah terima).
func (h *Handler) terimaKiriman(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "Pustu / UPKDK")
	if !d.AdaDesa || h.Farmasi == nil {
		http.Redirect(w, r, "/rme/pustu", http.StatusSeeOther)
		return
	}
	if err := h.Farmasi.TerimaKiriman(r.Context(), d.Unit.ID, d.Desa.Kode, r.PathValue("id"), sess.Nama, sess.Pelaku(d.Unit.ID)); err != nil {
		kembali(w, r, err, "terima kiriman obat")
		return
	}
	http.Redirect(w, r, "/rme/pustu?ok=terima", http.StatusSeeOther)
}
