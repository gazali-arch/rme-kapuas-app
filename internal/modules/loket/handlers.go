package loket

import (
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// Handler melayani layar Loket pada ruang kerja RME Puskesmas.
type Handler struct {
	cfg   config.Config
	r     *web.Renderer
	store *Store
	// Usulan menyediakan usulan tagihan dari layanan klinis. nil: tanpa usulan (uji unit).
	Usulan SumberUsulan
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, s *Store) *Handler {
	return &Handler{cfg: cfg, r: r, store: s}
}

// Routes mendaftarkan rute Loket. Prototipe ini belum memakai autentikasi, sesi, atau CSRF.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/unit", h.gantiUnit)
	mux.HandleFunc("GET /rme/loket", h.cari)
	mux.HandleFunc("GET /rme/loket/pasien-baru", h.baruForm)
	mux.HandleFunc("POST /rme/loket/pasien-baru", h.baruSubmit)
	mux.HandleFunc("POST /rme/loket/darurat", h.darurat)
	mux.HandleFunc("GET /rme/loket/pasien", h.master)
	mux.HandleFunc("GET /rme/loket/pasien/{pid}", h.pasienDetail)
	mux.HandleFunc("GET /rme/loket/daftar/{pid}", h.daftarForm)
	mux.HandleFunc("POST /rme/loket/daftar/{pid}", h.daftarSubmit)
	mux.HandleFunc("GET /rme/loket/tiket/{vid}", h.tiket)
	mux.HandleFunc("GET /rme/loket/antrean", h.antrean)
	mux.HandleFunc("GET /rme/loket/tv", h.tv)
	mux.HandleFunc("GET /rme/loket/tv/isi", h.tvIsi)
	mux.HandleFunc("POST /rme/loket/antrean/{vid}/status", h.ubahStatus)
	mux.HandleFunc("GET /rme/loket/kasir", h.kasir)
	mux.HandleFunc("GET /rme/loket/kasir/rekap", h.rekap)
	mux.HandleFunc("GET /rme/loket/kasir/rekap.xlsx", h.rekapXLSX)
	mux.HandleFunc("GET /rme/loket/kasir/{vid}", h.kasirDetail)
	mux.HandleFunc("POST /rme/loket/kasir/{vid}/item", h.itemTambah)
	mux.HandleFunc("POST /rme/loket/kasir/{vid}/item/{idx}/hapus", h.itemHapus)
	mux.HandleFunc("POST /rme/loket/kasir/{vid}/bayar", h.bayar)
	mux.HandleFunc("POST /rme/loket/kasir/{vid}/batal", h.batalKuitansi)
	mux.HandleFunc("POST /rme/loket/kasir/{vid}/usulan", h.terapkanUsulan)
	mux.HandleFunc("POST /rme/loket/kasir/setoran-pustu", h.terimaSetoranPustu)
	mux.HandleFunc("GET /rme/loket/kuitansi/{vid}", h.kuitansi)
}

// Funcs mengembalikan fungsi template khusus Loket.
func Funcs() template.FuncMap {
	bulan := []string{"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	return template.FuncMap{
		"rupiah": func(n int) string {
			s := strconv.Itoa(n)
			var parts []string
			for len(s) > 3 {
				parts = append([]string{s[len(s)-3:]}, parts...)
				s = s[:len(s)-3]
			}
			parts = append([]string{s}, parts...)
			return "Rp " + strings.Join(parts, ".")
		},
		"tgl":   func(t time.Time) string { return fmt.Sprintf("%d %s %d", t.Day(), bulan[t.Month()], t.Year()) },
		"jam":   func(t time.Time) string { return t.In(WIB).Format("15.04") + " WIB" },
		"iso":   func(t time.Time) string { return t.Format("2006-01-02") },
		"list":  func(v ...string) []string { return v },
		"dict2": func(g []desaGrup, sel string) map[string]any { return map[string]any{"Grup": g, "Sel": sel} },
	}
}

type pageBase struct {
	web.Base
	WS    *workspace.Workspace
	All   []*workspace.Workspace
	Unit  Unit
	Units []Unit
	Tab   string
	Now   time.Time
	Pesan string
}

// peran mengembalikan peran aktif dari sesi; PeranLoket hanya dipakai bila tidak ada sesi (uji unit).
// oleh mengembalikan pelaku aksi untuk jejak aktivitas: akun, peran aktif, dan Puskesmas.
func (h *Handler) oleh(r *http.Request) audit.Pelaku { return auth.PelakuDari(r, PeranLoket) }

func (h *Handler) base(r *http.Request, title, tab string) pageBase {
	u := h.store.UnitByID(auth.UnitID(r))
	pb := pageBase{
		Base: web.Base{Version: h.cfg.Version, Title: title, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog,
		Unit: u, Units: h.store.Units, Tab: tab, Now: h.store.Now(),
	}
	auth.IsiBase(r.Context(), &pb.Base)
	return pb
}

func (h *Handler) render(w http.ResponseWriter, status int, page string, data any) {
	if err := h.r.Render(w, status, page, "layout", data); err != nil {
		log.Printf("render %s: %v", page, err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func (h *Handler) notFound(w http.ResponseWriter, r *http.Request, apa string) {
	b := h.base(r, "Tidak ditemukan", "")
	b.Pesan = apa
	h.render(w, http.StatusNotFound, "loket_kosong", b)
}

func (h *Handler) redirect(w http.ResponseWriter, r *http.Request, to string) {
	http.Redirect(w, r, to, http.StatusSeeOther) // #nosec G710 -- tujuan dari kode atau auth.TujuanAman (hanya jalur lokal)
}

func (h *Handler) gantiUnit(w http.ResponseWriter, r *http.Request) {
	u := h.store.UnitByID(r.URL.Query().Get("u"))
	if sess, ok := auth.FromContext(r.Context()); ok && !sess.BolehUnit(u.ID) {
		http.Error(w, "Akun ini tidak ditugaskan di "+u.Nama+".", http.StatusForbidden)
		return
	}
	auth.PasangUnit(w, r, u.ID)
	h.redirect(w, r, auth.TujuanAman(r.URL.Query().Get("ke"), "/rme/loket"))
}

// ---------- Pencarian pasien ----------

type desaGrup struct {
	Label string
	Desa  []DesaOpsi
}

func (h *Handler) desaGrup(u Unit) []desaGrup {
	var a, b []DesaOpsi
	for _, d := range h.store.Desa {
		if d.Puskesmas == u.Nama {
			a = append(a, d)
		} else {
			b = append(b, d)
		}
	}
	return []desaGrup{{"Wilayah kerja " + u.Nama, a}, {"Wilayah lain", b}}
}

type cariPage struct {
	pageBase
	Q      Query
	Hasil  []Pasien
	Dicari bool
	Desa   []desaGrup
	Ringk  []poliRingkas
}

type poliRingkas struct {
	Poli  Poli
	Aktif int
	Jam   string
	Buka  bool
}

func (h *Handler) ringkas(u Unit, now time.Time) []poliRingkas {
	m := h.store.Ringkas(u)
	var out []poliRingkas
	for _, p := range h.store.PoliUntuk(u) {
		jam, buka := Jadwal(p, now)
		out = append(out, poliRingkas{Poli: p, Aktif: m[p.Kode], Jam: jam, Buka: buka})
	}
	return out
}

func (h *Handler) cari(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Pendaftaran", "daftar")
	q := r.URL.Query()
	qq := Query{Q: strings.TrimSpace(q.Get("q")), Nama: strings.TrimSpace(q.Get("nama")), Tgl: q.Get("tgl"), Desa: q.Get("desa")}
	p := cariPage{pageBase: b, Q: qq, Desa: h.desaGrup(b.Unit), Ringk: h.ringkas(b.Unit, b.Now)}
	if qq.Q != "" || qq.Nama != "" || qq.Tgl != "" || qq.Desa != "" {
		p.Dicari = true
		p.Hasil, p.Pesan = h.store.Cari(qq)
	}
	h.render(w, http.StatusOK, "loket", p)
}

// ---------- Pasien baru ----------

type baruPage struct {
	pageBase
	F    map[string]string
	Err  map[string]string
	Desa []desaGrup
	Dup  *Pasien
}

var (
	reDigits16 = regexp.MustCompile(`^\d{16}$`)
	reDigits13 = regexp.MustCompile(`^\d{13}$`)
	rePhone    = regexp.MustCompile(`^\+?\d{9,15}$`)
)

func (h *Handler) baruForm(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Pasien baru", "daftar")
	f := map[string]string{}
	for _, k := range []string{"nama", "nik", "tgl_lahir"} {
		f[k] = strings.TrimSpace(r.URL.Query().Get(k))
	}
	h.render(w, http.StatusOK, "loket_baru", baruPage{pageBase: b, F: f, Err: map[string]string{}, Desa: h.desaGrup(b.Unit)})
}

func (h *Handler) baruSubmit(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Pasien baru", "daftar")
	if err := r.ParseForm(); err != nil {
		h.notFound(w, r, "Formulir tidak dapat dibaca.")
		return
	}
	f := IsianPasienBaru(r)
	calon, errs := ValidasiPasienBaru(f, b.Now, h.desaAda)
	page := baruPage{pageBase: b, F: f, Err: errs, Desa: h.desaGrup(b.Unit)}
	if len(errs) > 0 {
		h.render(w, http.StatusUnprocessableEntity, "loket_baru", page)
		return
	}
	p, err := h.store.TambahPasien(calon, h.oleh(r))
	if errors.Is(err, ErrNIKGanda) {
		page.Err["nik"] = "NIK ini sudah terdaftar. Gunakan data pasien yang ada, jangan buat ganda."
		page.Dup = &p
		h.render(w, http.StatusConflict, "loket_baru", page)
		return
	}
	if err != nil {
		log.Printf("tambah pasien: %v", err)
		page.Pesan = "Data belum tersimpan. Coba lagi."
		h.render(w, http.StatusInternalServerError, "loket_baru", page)
		return
	}
	h.redirect(w, r, "/rme/loket/daftar/"+p.ID)
}

func (h *Handler) desaAda(nama string) bool {
	for _, d := range h.store.Desa {
		if d.Nama == nama {
			return true
		}
	}
	return false
}

// ---------- Pasien darurat ----------

func (h *Handler) darurat(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Pasien darurat", "daftar")
	if !b.Unit.Ranap() {
		h.notFound(w, r, "Pasien darurat (Mr. X) hanya tersedia pada Puskesmas Rawat Inap.")
		return
	}
	if err := r.ParseForm(); err != nil {
		h.notFound(w, r, "Formulir tidak dapat dibaca.")
		return
	}
	jk := r.PostFormValue("jk")
	if jk != "L" && jk != "P" {
		jk = ""
	}
	umur, _ := strconv.Atoi(r.PostFormValue("umur"))
	if umur < 0 || umur > 120 {
		umur = 0
	}
	n := h.store.SeqDarurat()
	p, err := h.store.TambahPasien(Pasien{
		Nama: fmt.Sprintf("Mr. X %03d", n), JK: jk, UmurPerkiraan: umur, Darurat: true, StatusBPJS: "-",
		Desa: "-", Alamat: "-", Verifikasi: "Identitas belum diketahui; digabung (soft-merge) setelah pasien dikenali",
	}, h.oleh(r))
	if err != nil {
		log.Printf("pasien darurat: %v", err)
		h.notFound(w, r, "Pasien darurat belum tersimpan. Coba lagi.")
		return
	}
	ugd, _ := PoliByKode("UGD")
	k, err := h.store.DaftarKunjungan(b.Unit, p.ID, "UGD", ugd.Nakes[0], "UMUM", "Sakit", h.oleh(r))
	if err != nil {
		log.Printf("daftar darurat: %v", err)
		h.notFound(w, r, "Kunjungan darurat belum tersimpan. Coba lagi.")
		return
	}
	h.redirect(w, r, "/rme/loket/tiket/"+k.ID)
}

// ---------- Registrasi kunjungan ----------

type opsiPoli struct {
	Poli   Poli
	Nakes  string
	Nilai  string
	Jumlah int
	Penuh  bool
	Jam    string
	Buka   bool
}

type daftarPage struct {
	pageBase
	P        Pasien
	Opsi     []opsiPoli
	Pilih    string
	Penjamin string
	Jenis    string
	Err      map[string]string
	Peringat string
	Jenisnya []string
	// Isian persetujuan administrasi/asuransi (wajib untuk penjamin BPJS).
	Setuju    string // PASIEN_TERTULIS, PASIEN_ELEKTRONIK, atau KELUARGA
	Media     string // TERTULIS atau ELEKTRONIK (untuk KELUARGA)
	Hubungan  string
	Hubungans []PilihanSetuju
}

func (h *Handler) opsi(u Unit, now time.Time) []opsiPoli {
	var out []opsiPoli
	for _, p := range h.store.PoliUntuk(u) {
		jam, buka := Jadwal(p, now)
		for _, n := range p.Nakes {
			o := opsiPoli{Poli: p, Nakes: n, Nilai: p.Kode + "|" + n, Jam: jam, Buka: buka}
			if p.Dokter && strings.Contains(n, "dr") {
				o.Jumlah = h.store.KunjunganNakes(u, n)
				o.Penuh = o.Jumlah >= KuotaDokter
			}
			out = append(out, o)
		}
	}
	return out
}

func (h *Handler) daftarForm(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Daftarkan kunjungan", "daftar")
	p, ok := h.store.PasienByID(r.PathValue("pid"))
	if !ok {
		h.notFound(w, r, "Pasien tidak ditemukan.")
		return
	}
	// Formulir menampilkan identitas yang sama dengan detail pasien, jadi pembukaannya diaudit dengan aturan sama.
	h.store.CatatBukaPasienLuar(h.oleh(r), b.Unit, p, AksiBukaDaftarLuar)
	pen := "UMUM"
	if p.StatusBPJS == "AKTIF" {
		pen = "BPJS"
	}
	h.render(w, http.StatusOK, "loket_daftar", daftarPage{pageBase: b, P: p, Opsi: h.opsi(b.Unit, b.Now), Penjamin: pen, Jenis: "Sakit", Err: map[string]string{}, Hubungans: HubunganKeluarga()})
}

func (h *Handler) daftarSubmit(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Daftarkan kunjungan", "daftar")
	p, ok := h.store.PasienByID(r.PathValue("pid"))
	if !ok {
		h.notFound(w, r, "Pasien tidak ditemukan.")
		return
	}
	if err := r.ParseForm(); err != nil {
		h.notFound(w, r, "Formulir tidak dapat dibaca.")
		return
	}
	page := daftarPage{pageBase: b, P: p, Opsi: h.opsi(b.Unit, b.Now), Pilih: r.PostFormValue("poli"), Penjamin: r.PostFormValue("penjamin"), Jenis: r.PostFormValue("jenis"), Err: map[string]string{},
		Setuju: r.PostFormValue("setuju"), Media: r.PostFormValue("setuju_media"), Hubungan: r.PostFormValue("setuju_hubungan"), Hubungans: HubunganKeluarga()}
	poli, nakes, _ := strings.Cut(page.Pilih, "|")
	fail := func(field, msg string) {
		page.Err[field] = msg
		h.render(w, http.StatusUnprocessableEntity, "loket_daftar", page)
	}
	setuju, errSetuju := page.persetujuan()
	for k, v := range errSetuju {
		page.Err[k] = v
	}
	if page.Pilih == "" || nakes == "" {
		fail("poli", "Pilih poli dan tenaga kesehatan.")
		return
	}
	if h.store.AdaAktif(b.Unit, p.ID, poli) {
		fail("poli", "Pasien ini sudah terdaftar di poli tersebut dan belum selesai. Gunakan nomor antrean yang ada.")
		return
	}
	if len(page.Err) > 0 {
		h.render(w, http.StatusUnprocessableEntity, "loket_daftar", page)
		return
	}
	if r.PostFormValue("lanjut") != "1" {
		for _, o := range page.Opsi {
			if o.Nilai == page.Pilih && o.Penuh {
				page.Peringat = fmt.Sprintf("%s sudah menangani %d pasien hari ini (batas contoh %d). Tetap daftarkan bila perlu.", nakes, o.Jumlah, KuotaDokter)
				h.render(w, http.StatusOK, "loket_daftar", page)
				return
			}
		}
	}
	k, err := h.store.DaftarKunjunganBerpersetujuan(b.Unit, p.ID, poli, nakes, page.Penjamin, page.Jenis, setuju, h.oleh(r))
	if err != nil {
		field := "poli"
		switch {
		case strings.Contains(err.Error(), "persetujuan"):
			field = "setuju"
		case strings.Contains(err.Error(), "BPJS"), strings.Contains(err.Error(), "penjamin"):
			field = "penjamin"
		case strings.Contains(err.Error(), "jenis"):
			field = "jenis"
		}
		fail(field, capital(err.Error())+".")
		return
	}
	h.redirect(w, r, "/rme/loket/tiket/"+k.ID)
}

// persetujuan menyusun Persetujuan dari isian formulir. Untuk penjamin selain BPJS isian diabaikan dan tidak disimpan.
// Galat dikembalikan per kolom (setuju, setuju_media, setuju_hubungan).
func (pg daftarPage) persetujuan() (Persetujuan, map[string]string) {
	if pg.Penjamin != "BPJS" {
		return Persetujuan{}, nil
	}
	errs := map[string]string{}
	var ps Persetujuan
	switch pg.Setuju {
	case SetujuPasienTertulis, SetujuPasienElektronik:
		ps.Dasar = pg.Setuju
	case "KELUARGA":
		switch pg.Media {
		case "TERTULIS":
			ps.Dasar = SetujuKeluargaTertulis
		case "ELEKTRONIK":
			ps.Dasar = SetujuKeluargaElektronik
		default:
			errs["setuju_media"] = "Pilih bentuk persetujuan keluarga: tertulis atau elektronik."
		}
		if _, ok := hubunganLabel(pg.Hubungan); !ok {
			errs["setuju_hubungan"] = "Pilih hubungan keluarga dengan pasien."
		} else {
			ps.Hubungan = pg.Hubungan
		}
	case "":
		errs["setuju"] = "Pilih dasar persetujuan administrasi/asuransi pasien JKN."
	default:
		errs["setuju"] = "Dasar persetujuan tidak dikenal. Pilih salah satu pilihan yang tersedia."
	}
	if len(errs) > 0 {
		return Persetujuan{}, errs
	}
	return ps, nil
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ---------- Tiket ----------

type barisPage struct {
	pageBase
	B Baris
}

func (h *Handler) tiket(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Tiket antrean", "daftar")
	vid := r.PathValue("vid")
	// Kunjungan unit lain dijawab sama dengan kunjungan yang tidak ada, agar nomor antrean dan poli tidak bocor.
	if h.store.UnitKunjungan(vid) != b.Unit.ID {
		h.notFound(w, r, "Kunjungan tidak ditemukan pada unit ini.")
		return
	}
	row, ok := h.store.KunjunganByID(vid)
	if !ok {
		h.notFound(w, r, "Kunjungan tidak ditemukan pada unit ini.")
		return
	}
	h.render(w, http.StatusOK, "loket_tiket", barisPage{pageBase: b, B: row})
}

type tvAntrian struct {
	Nomor string
	Nama  string
}

type tvPoli struct {
	Nama       string
	Dipanggil  *tvAntrian
	Berikutnya []tvAntrian
}

type tvPage struct {
	web.Base
	Unit  Unit
	Polis []tvPoli
}

func (h *Handler) tvData(r *http.Request) tvPage {
	unit := h.store.UnitByID(auth.UnitID(r))
	page := tvPage{
		Base: web.Base{Version: h.cfg.Version, Staging: h.cfg.Staging()},
		Unit: unit,
	}
	for _, poli := range h.store.PoliUntuk(unit) {
		if poli.HanyaRanap {
			continue
		}
		var dipanggil, diperiksa *tvAntrian
		var berikutnya []tvAntrian
		for _, row := range h.store.HariIni(unit, poli.Kode) {
			if row.K.Prioritas == "MERAH" {
				continue
			}
			item := tvAntrian{Nomor: row.K.Nomor, Nama: SamarkanNama(row.P.Nama)}
			switch row.K.Status {
			case "DIPANGGIL":
				if dipanggil == nil {
					dipanggil = &item
				}
			case "DIPERIKSA":
				diperiksa = &item
			case "MENUNGGU":
				if len(berikutnya) < 3 {
					berikutnya = append(berikutnya, item)
				}
			}
		}
		if dipanggil == nil {
			dipanggil = diperiksa
		}
		page.Polis = append(page.Polis, tvPoli{
			Nama: poli.NamaPublik(), Dipanggil: dipanggil, Berikutnya: berikutnya,
		})
	}
	return page
}

func (h *Handler) tv(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.render(w, http.StatusOK, "loket_tv", h.tvData(r))
}

func (h *Handler) tvIsi(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if err := h.r.Render(w, http.StatusOK, "loket_tv_isi", "isi", h.tvData(r)); err != nil {
		log.Printf("render loket_tv_isi: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

// ---------- Antrean ----------

type antreanPage struct {
	pageBase
	Poli  string
	Baris []Baris
	Ringk []poliRingkas
}

func (h *Handler) antrean(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Antrean", "antrean")
	poli := r.URL.Query().Get("poli")
	if p, ok := PoliByKode(poli); !ok || (p.HanyaRanap && !b.Unit.Ranap()) {
		poli = ""
	}
	h.render(w, http.StatusOK, "loket_antrean", antreanPage{pageBase: b, Poli: poli, Baris: h.store.HariIni(b.Unit, poli), Ringk: h.ringkas(b.Unit, b.Now)})
}

func (h *Handler) ubahStatus(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Antrean", "antrean")
	vid := r.PathValue("vid")
	if h.store.UnitKunjungan(vid) != b.Unit.ID {
		h.notFound(w, r, "Kunjungan tidak ditemukan pada unit ini.")
		return
	}
	if err := r.ParseForm(); err != nil {
		h.notFound(w, r, "Formulir tidak dapat dibaca.")
		return
	}
	// Loket hanya boleh memanggil, mengembalikan ke antrean, atau membatalkan; mulai periksa ada di poli.
	st := r.PostFormValue("status")
	if st != "DIPANGGIL" && st != "MENUNGGU" && st != "BATAL" {
		h.notFound(w, r, "Aksi tidak dikenal.")
		return
	}
	if err := h.store.UbahStatus(vid, st, h.oleh(r)); err != nil {
		ap := antreanPage{pageBase: b, Baris: h.store.HariIni(b.Unit, ""), Ringk: h.ringkas(b.Unit, b.Now)}
		ap.Pesan = capital(err.Error()) + "."
		h.render(w, http.StatusConflict, "loket_antrean", ap)
		return
	}
	to := "/rme/loket/antrean"
	if p := r.PostFormValue("poli"); p != "" {
		if _, ok := PoliByKode(p); ok {
			to += "?poli=" + p
		}
	}
	h.redirect(w, r, to)
}

// ---------- Kasir ----------

type kasirPage struct {
	pageBase
	Baris    []Baris
	Setoran  []RingkasSetor // setoran retribusi Pustu
	Berhasil string
}

func (h *Handler) kasir(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Kasir", "kasir")
	d := kasirPage{pageBase: b, Baris: h.store.HariIni(b.Unit, ""), Setoran: h.store.RetribusiPustu(b.Unit, "").Menunggu}
	if r.URL.Query().Get("ok") == "setoran" {
		d.Berhasil = "Setoran retribusi Pustu diterima dan tercatat."
	}
	if g := r.URL.Query().Get("galat"); g != "" && len(g) < 200 {
		d.Pesan = g
	}
	h.render(w, http.StatusOK, "loket_kasir", d)
}

// terimaSetoranPustu: kasir Puskesmas mencatat uang setoran retribusi Pustu sudah diterima (serah terima).
func (h *Handler) terimaSetoranPustu(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Kasir", "kasir")
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		h.redirect(w, r, "/rme/loket/kasir")
		return
	}
	nama := ""
	if sess, ok := auth.FromContext(r.Context()); ok {
		nama = sess.Nama
	}
	if err := h.store.TerimaSetoranPustu(b.Unit, r.PostFormValue("no"), nama, h.oleh(r)); err != nil {
		pesan := "Setoran belum tercatat karena gangguan. Coba lagi."
		if errors.Is(err, ErrSetoranTakAda) {
			pesan = "Setoran tidak ditemukan atau sudah diterima."
		} else {
			log.Printf("terima setoran Pustu: %v", err)
		}
		h.redirect(w, r, "/rme/loket/kasir?galat="+url.QueryEscape(pesan))
		return
	}
	h.redirect(w, r, "/rme/loket/kasir?ok=setoran")
}

type rekapPage struct {
	pageBase
	Tanggal string
	Rekap   RekapHarian
}

func (h *Handler) rekap(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Rekap harian", "kasir")
	tanggal, pesan := rekapTanggal(r.URL.Query().Get("tanggal"), b.Now)
	if pesan != "" {
		b.Pesan = pesan
		h.render(w, http.StatusBadRequest, "loket_rekap", rekapPage{pageBase: b, Tanggal: b.Now.In(WIB).Format("2006-01-02")})
		return
	}
	rekap, err := h.store.RekapLengkap(r.Context(), b.Unit, tanggal)
	if err != nil {
		b.Pesan = err.Error()
		h.render(w, http.StatusServiceUnavailable, "loket_rekap", rekapPage{pageBase: b, Tanggal: tanggal.Format("2006-01-02")})
		return
	}
	h.render(w, http.StatusOK, "loket_rekap", rekapPage{
		pageBase: b,
		Tanggal:  tanggal.Format("2006-01-02"),
		Rekap:    rekap,
	})
}

func (h *Handler) rekapXLSX(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Rekap harian", "kasir")
	tanggal, pesan := rekapTanggal(r.URL.Query().Get("tanggal"), b.Now)
	if pesan != "" {
		http.Error(w, pesan, http.StatusBadRequest)
		return
	}
	rekap, err := h.store.RekapLengkap(r.Context(), b.Unit, tanggal)
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	data, err := buatRekapXLSX(rekap)
	if err != nil {
		log.Printf("buat XLSX rekap retribusi: %v", err)
		http.Error(w, "Rekap belum dapat disusun. Coba lagi.", http.StatusInternalServerError)
		return
	}
	tgl := tanggal.Format("2006-01-02")
	h.store.Catat(h.oleh(r), "EXPORT_DATA rekap retribusi", b.Unit.ID+" "+tgl)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="rekap-retribusi-`+b.Unit.ID+"-"+tgl+`.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil { // #nosec G705 -- data is the fully-built XLSX archive, not HTML
		log.Printf("tulis XLSX rekap retribusi: %v", err)
	}
}

type tarifGrup struct {
	Label  string
	Tarifs []Tarif
}

type kasirDetailPage struct {
	pageBase
	B           Baris
	Grup        []tarifGrup
	Final       bool
	BisaBatal   bool
	Usulan      []BarisUsulan
	UsulanSiap  bool // pemeriksaan sudah selesai sehingga usulan final
	UsulanBaru  int  // jumlah usulan yang belum masuk rincian
	PakaiUsulan bool // sumber usulan terpasang
	Berhasil    string
	// Konfirmasi menampilkan panel konfirmasi usulan belum masuk pada halaman yang sama (bukan modal).
	Konfirmasi  bool
	UsulanNilai int    // nilai rupiah usulan yang belum masuk rincian
	Metode      string // metode bayar yang dipilih kasir, dibawa ke panel konfirmasi
	Alasan      []AlasanTanpaUsulan
}

// BarisUsulan adalah satu usulan beserta status di rincian.
type BarisUsulan struct {
	Usulan
	Uraian string
	Tarif  int
	Masuk  bool // sudah ada di rincian dengan jumlah sekurangnya sama
	Kurang int  // jumlah yang belum masuk rincian
	Nilai  int  // Kurang x Tarif, rupiah
}

func (h *Handler) tarifGrup() []tarifGrup {
	var out []tarifGrup
	for _, t := range h.store.Tarif {
		if len(out) == 0 || out[len(out)-1].Label != t.Kelompok {
			out = append(out, tarifGrup{Label: t.Kelompok})
		}
		out[len(out)-1].Tarifs = append(out[len(out)-1].Tarifs, h.store.TarifTampil(t))
	}
	return out
}

func (h *Handler) detailPage(r *http.Request, vid string) (kasirDetailPage, bool) {
	b := h.base(r, "Kasir", "kasir")
	row, ok := h.store.KunjunganByID(vid)
	if !ok || h.store.UnitKunjungan(vid) != b.Unit.ID {
		return kasirDetailPage{pageBase: b}, false
	}
	row = h.store.Tampilkan(row)
	now := b.Now.In(WIB)
	d := kasirDetailPage{
		pageBase: b, B: row, Grup: h.tarifGrup(), Final: row.K.Bayar.Status != "BELUM",
		BisaBatal: row.K.Bayar.Status == "LUNAS" && !row.K.Bayar.Dibayar.IsZero() &&
			row.K.Bayar.Dibayar.In(WIB).Format("2006-01-02") == now.Format("2006-01-02"),
	}
	if h.Usulan != nil && row.K.Bayar.Status == "BELUM" {
		d.PakaiUsulan = true
		us, siap := h.Usulan.UsulanTagihan(vid)
		d.UsulanSiap = siap
		for _, u := range us {
			t, ok := h.store.tarif(u.Kode)
			if !ok {
				continue
			}
			bu := BarisUsulan{Usulan: u, Uraian: h.store.UraianTampil(t.Kode, t.Uraian), Tarif: t.Tarif}
			ada := 0
			for _, it := range row.K.Bayar.Items {
				if it.Kode == u.Kode {
					ada += it.Qty
				}
			}
			bu.Masuk = ada >= u.Qty
			if !bu.Masuk {
				bu.Kurang = u.Qty - ada
				bu.Nilai = bu.Kurang * t.Tarif
				d.UsulanBaru++
				d.UsulanNilai += bu.Nilai
			}
			d.Usulan = append(d.Usulan, bu)
		}
	}
	return d, true
}

func (h *Handler) kasirDetail(w http.ResponseWriter, r *http.Request) {
	d, ok := h.detailPage(r, r.PathValue("vid"))
	if !ok {
		h.notFound(w, r, "Kunjungan tidak ditemukan pada unit ini.")
		return
	}
	if r.URL.Query().Get("ok") == "usulan" {
		d.Berhasil = "Usulan dimasukkan ke rincian. Periksa kembali sebelum menerima pembayaran."
	}
	h.render(w, http.StatusOK, "loket_kasir_detail", d)
}

func (h *Handler) kasirAksi(w http.ResponseWriter, r *http.Request, fn func(vid string, d kasirDetailPage) error) {
	vid := r.PathValue("vid")
	d, ok := h.detailPage(r, vid)
	if !ok {
		h.notFound(w, r, "Kunjungan tidak ditemukan pada unit ini.")
		return
	}
	if err := r.ParseForm(); err != nil {
		h.notFound(w, r, "Formulir tidak dapat dibaca.")
		return
	}
	if err := fn(vid, d); err != nil {
		d2, _ := h.detailPage(r, vid)
		d2.Pesan = capital(err.Error()) + "."
		h.render(w, http.StatusUnprocessableEntity, "loket_kasir_detail", d2)
		return
	}
	h.redirect(w, r, "/rme/loket/kasir/"+vid)
}

func (h *Handler) itemTambah(w http.ResponseWriter, r *http.Request) {
	h.kasirAksi(w, r, func(vid string, _ kasirDetailPage) error {
		qty, err := strconv.Atoi(r.PostFormValue("qty"))
		if err != nil {
			return errors.New("jumlah harus berupa angka")
		}
		return h.store.TambahItem(vid, r.PostFormValue("kode"), qty, h.oleh(r))
	})
}

func (h *Handler) itemHapus(w http.ResponseWriter, r *http.Request) {
	h.kasirAksi(w, r, func(vid string, _ kasirDetailPage) error {
		idx, err := strconv.Atoi(r.PathValue("idx"))
		if err != nil {
			return errors.New("baris tidak valid")
		}
		return h.store.HapusItem(vid, idx, h.oleh(r))
	})
}

// bayar menerima pembayaran. Pada kunjungan berbayar yang masih punya usulan layanan belum masuk rincian, server
// menolak (422) dan menampilkan konfirmasi kecuali kasir memilih "masukkan" (usulan diterapkan lalu dibayar atomik)
// atau "tanpa" dengan kode alasan baku. Pemeriksaan ini tidak bergantung pada JavaScript.
func (h *Handler) bayar(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	d, ok := h.detailPage(r, vid)
	if !ok {
		h.notFound(w, r, "Kunjungan tidak ditemukan pada unit ini.")
		return
	}
	if err := r.ParseForm(); err != nil {
		h.notFound(w, r, "Formulir tidak dapat dibaca.")
		return
	}
	metode := r.PostFormValue("metode")
	opsi := OpsiBayar{}
	if d.B.K.Penjamin != "BPJS" && d.B.K.Bayar.Status == "BELUM" && d.UsulanBaru > 0 {
		pesan := ""
		switch r.PostFormValue("usulan") {
		case "masukkan":
			for _, u := range d.Usulan {
				opsi.Usulan = append(opsi.Usulan, u.Usulan)
			}
		case "tanpa":
			kode := r.PostFormValue("alasan")
			if _, sah := LabelAlasanTanpaUsulan(kode); sah {
				opsi.TanpaUsulan = kode
			} else {
				pesan = "Pilih alasan baku untuk membayar tanpa usulan."
			}
		default:
			pesan = "Ada usulan dari layanan yang belum masuk rincian. Masukkan usulan atau bayar tanpa usulan dengan alasan."
		}
		if pesan != "" {
			d.Pesan, d.Konfirmasi, d.Metode, d.Alasan = pesan, true, metode, DaftarAlasanTanpaUsulan
			h.render(w, http.StatusUnprocessableEntity, "loket_kasir_detail", d)
			return
		}
	}
	if err := h.store.BayarOpsi(d.Unit, vid, metode, opsi, h.oleh(r)); err != nil {
		d2, _ := h.detailPage(r, vid)
		d2.Pesan = capital(err.Error()) + "."
		h.render(w, http.StatusUnprocessableEntity, "loket_kasir_detail", d2)
		return
	}
	h.redirect(w, r, "/rme/loket/kasir/"+vid)
}

func (h *Handler) batalKuitansi(w http.ResponseWriter, r *http.Request) {
	h.kasirAksi(w, r, func(vid string, d kasirDetailPage) error {
		if r.PostFormValue("konfirmasi") != "ya" {
			return errors.New("konfirmasikan pembatalan kuitansi")
		}
		return h.store.BatalkanKuitansi(d.Unit, vid, r.PostFormValue("alasan"), h.oleh(r))
	})
}

func (h *Handler) terapkanUsulan(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	d, ok := h.detailPage(r, vid)
	if !ok {
		h.notFound(w, r, "Kunjungan tidak ditemukan pada unit ini.")
		return
	}
	if !d.UsulanSiap {
		d.Pesan = "Usulan baru tersedia setelah pemeriksaan selesai."
		h.render(w, http.StatusUnprocessableEntity, "loket_kasir_detail", d)
		return
	}
	us := make([]Usulan, 0, len(d.Usulan))
	for _, u := range d.Usulan {
		us = append(us, u.Usulan)
	}
	if _, err := h.store.TerapkanUsulan(vid, us, h.oleh(r)); err != nil {
		d.Pesan = capital(err.Error()) + "."
		h.render(w, http.StatusUnprocessableEntity, "loket_kasir_detail", d)
		return
	}
	h.redirect(w, r, "/rme/loket/kasir/"+vid+"?ok=usulan")
}

func (h *Handler) kuitansi(w http.ResponseWriter, r *http.Request) {
	d, ok := h.detailPage(r, r.PathValue("vid"))
	if !ok || d.B.K.Bayar.NoKuitansi == "" {
		h.notFound(w, r, "Kuitansi belum tersedia untuk kunjungan ini.")
		return
	}
	if r.URL.Query().Get("pdf") == "gagal" {
		d.Pesan = "PDF resmi belum berhasil dibuat. Coba lagi; bila tetap gagal, laporkan ke Admin."
	}
	h.render(w, http.StatusOK, "loket_kuitansi", d)
}

// ---------- Detail pasien (drawer, dibuka dengan klik dua kali pada nama) ----------

type pasienDetailPage struct {
	pageBase
	P         Pasien
	Kunjungan []Baris
}

// pasienDetail mengembalikan fragmen HTML untuk drawer. Hanya data identitas dan kunjungan hari ini;
// Loket tidak boleh melihat isi pemeriksaan.
func (h *Handler) pasienDetail(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Detail pasien", "daftar")
	p, ok := h.store.PasienByID(r.PathValue("pid"))
	if !ok {
		http.Error(w, "Pasien tidak ditemukan.", http.StatusNotFound)
		return
	}
	// Perilaku pembukaan tidak berubah (keputusan kebijakan master pasien); hanya pembukaan di luar wilayah
	// kerja dan tanpa riwayat kunjungan ke unit ini yang dicatat, dengan target ID pasien saja.
	h.store.CatatBukaPasienLuar(h.oleh(r), b.Unit, p, AksiBukaPasienLuar)
	d := pasienDetailPage{pageBase: b, P: p, Kunjungan: h.store.KunjunganPasien(b.Unit, p.ID)}
	if err := h.r.Render(w, http.StatusOK, "loket_pasien", "loket_pasien", d); err != nil {
		log.Printf("render detail pasien: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

// ---------- Master pasien ----------

type masterPage struct {
	pageBase
	F      FilterPasien
	H      HasilMaster
	Desa   []DesaOpsi // desa wilayah kerja untuk saringan
	Hal    []halLink
	Saring bool
}

type halLink struct {
	No    int
	URL   string
	Aktif bool
	Celah bool // penanda "…"
}

func (h *Handler) master(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Master pasien", "master")
	q := r.URL.Query()
	hal, _ := strconv.Atoi(q.Get("hal"))
	f := FilterPasien{Nama: strings.TrimSpace(q.Get("nama")), Q: strings.TrimSpace(q.Get("q")), Desa: q.Get("desa"),
		JK: q.Get("jk"), Status: q.Get("status"), Hal: hal}
	if f.JK != "L" && f.JK != "P" {
		f.JK = ""
	}
	switch f.Status {
	case "", "tanpa_nik", "bpjs_aktif", "belum_verifikasi", "perlu_dilengkapi", "darurat":
	default:
		f.Status = ""
	}
	d := masterPage{pageBase: b, F: f, H: h.store.MasterPasien(b.Unit, f, h.oleh(r))}
	d.Saring = f.Nama != "" || f.Q != "" || f.Desa != "" || f.JK != "" || f.Status != ""
	d.Pesan = d.H.Pesan
	for _, x := range h.store.Desa {
		if x.Puskesmas == b.Unit.Nama {
			d.Desa = append(d.Desa, x)
		}
	}
	d.Hal = halaman(d.H.Hal, d.H.JumlahHal, func(n int) string {
		v := url.Values{}
		for k, x := range map[string]string{"nama": f.Nama, "q": f.Q, "desa": f.Desa, "jk": f.JK, "status": f.Status} {
			if x != "" {
				v.Set(k, x)
			}
		}
		v.Set("hal", strconv.Itoa(n))
		return "/rme/loket/pasien?" + v.Encode()
	})
	h.render(w, http.StatusOK, "loket_master", d)
}

// halaman menyusun tautan halaman: pertama, terakhir, dan dua halaman di sekitar halaman aktif.
func halaman(aktif, jumlah int, link func(int) string) []halLink {
	if jumlah <= 1 {
		return nil
	}
	var out []halLink
	for n := 1; n <= jumlah; n++ {
		if n == 1 || n == jumlah || (n >= aktif-2 && n <= aktif+2) {
			out = append(out, halLink{No: n, URL: link(n), Aktif: n == aktif})
		} else if len(out) > 0 && !out[len(out)-1].Celah {
			out = append(out, halLink{Celah: true})
		}
	}
	return out
}

// IsianPasienBaru membaca isian formulir pasien baru (Loket, Pustu, dan e-Posyandu memakai formulir yang sama).
func IsianPasienBaru(r *http.Request) map[string]string {
	f := map[string]string{}
	for _, k := range []string{"nama", "jk", "tempat_lahir", "tgl_lahir", "nik", "alamat", "desa", "telepon", "wa", "no_bpjs", "nik_ibu", "nama_ibu", "nama_wali"} {
		f[k] = strings.TrimSpace(r.PostFormValue(k))
	}
	f["nik"] = strings.ReplaceAll(f["nik"], " ", "")
	f["nik_ibu"] = strings.ReplaceAll(f["nik_ibu"], " ", "")
	f["no_bpjs"] = strings.ReplaceAll(f["no_bpjs"], " ", "")
	return f
}

// ValidasiPasienBaru memeriksa isian pasien baru dan menyusun data pasien. Galat per kolom dikembalikan untuk
// ditampilkan tepat di bawah kolomnya. desaAda memeriksa nama desa terhadap daftar desa yang boleh dipilih.
func ValidasiPasienBaru(f map[string]string, now time.Time, desaAda func(string) bool) (Pasien, map[string]string) {
	errs := map[string]string{}
	if len([]rune(f["nama"])) < 3 {
		errs["nama"] = "Nama lengkap wajib diisi (minimal 3 huruf)."
	}
	if f["jk"] != "L" && f["jk"] != "P" {
		errs["jk"] = "Pilih jenis kelamin."
	}
	if f["tempat_lahir"] == "" {
		errs["tempat_lahir"] = "Tempat lahir wajib diisi."
	}
	tgl, terr := time.Parse("2006-01-02", f["tgl_lahir"])
	switch {
	case terr != nil:
		errs["tgl_lahir"] = "Tanggal lahir wajib diisi dengan benar."
	case tgl.After(now):
		errs["tgl_lahir"] = "Tanggal lahir tidak boleh di masa depan."
	}
	switch {
	case f["nik"] == "":
		if terr == nil && now.Sub(tgl) > 5*365*24*time.Hour {
			errs["nik"] = "NIK wajib untuk pasien di atas 5 tahun."
		}
	case !reDigits16.MatchString(f["nik"]):
		errs["nik"] = "NIK harus 16 angka."
	}
	if f["alamat"] == "" {
		errs["alamat"] = "Alamat wajib diisi."
	}
	// ASIK 3.5.0: sasaran tanpa NIK wajib mengisi salah satu data orang tua/wali.
	if f["nik"] == "" && f["nama_ibu"] == "" && f["nama_wali"] == "" {
		errs["nama_ibu"] = "Tanpa NIK, isi nama ibu kandung atau nama wali."
	}
	if f["nik_ibu"] != "" && !reDigits16.MatchString(f["nik_ibu"]) {
		errs["nik_ibu"] = "NIK ibu kandung harus 16 angka."
	}
	if !desaAda(f["desa"]) {
		errs["desa"] = "Pilih desa atau kelurahan dari daftar."
	}
	if f["telepon"] != "" && !rePhone.MatchString(strings.ReplaceAll(f["telepon"], "-", "")) {
		errs["telepon"] = "Nomor telepon tidak valid."
	}
	statusBPJS := "-"
	if f["no_bpjs"] != "" {
		if !reDigits13.MatchString(f["no_bpjs"]) {
			errs["no_bpjs"] = "Nomor BPJS harus 13 angka."
		} else {
			statusBPJS = "AKTIF"
			if strings.HasSuffix(f["no_bpjs"], "0") { // simulasi: nomor berakhiran 0 dianggap nonaktif
				statusBPJS = "NONAKTIF"
			}
		}
	}
	verif := "Terverifikasi Dukcapil/IHS (simulasi)"
	if f["nik"] == "" {
		verif = "Tanpa NIK, verifikasi menyusul"
	}
	return Pasien{
		NIK: f["nik"], Nama: f["nama"], JK: f["jk"], TempatLahir: f["tempat_lahir"], TglLahir: tgl,
		Alamat: f["alamat"], Desa: f["desa"], Telepon: f["telepon"], WAOptIn: f["wa"] == "1" && f["telepon"] != "",
		NoBPJS: f["no_bpjs"], StatusBPJS: statusBPJS, Verifikasi: verif,
		NIKIbu: f["nik_ibu"], NamaIbu: f["nama_ibu"], NamaWali: f["nama_wali"],
	}, errs
}
