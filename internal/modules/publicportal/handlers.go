package publicportal

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/dokumen"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// Portal adalah satu pintu masuk petugas.
type Portal struct {
	Slug      string
	Nama      string
	Ikon      string
	Ringkas   string
	PerluUnit bool // aplikasi tingkat Puskesmas (logo Puskesmas tampil; Puskesmas ditentukan dari penugasan akun)
	Catatan   string
	Sapaan    string // "Selamat Datang, ..." di layar masuk
}

// Ekosistem adalah satu aplikasi Dinkes yang berdiri sendiri (PRD 2: e-PKP, e-BLUD, SIMUTU, SatuData).
// URL kosong berarti alamatnya belum diatur; tombol tampil nonaktif.
type Ekosistem struct{ Nama, Ikon, Ringkas, URL string }

func (h *Handler) ekosistem() []Ekosistem {
	return []Ekosistem{
		{"e-PKP", "chart-column", "Penilaian Kinerja Puskesmas", aman(h.cfg.URLEPKP)},
		{"e-BLUD", "receipt", "Keuangan BLUD Puskesmas", aman(h.cfg.URLEBLUD)},
		{"SIMUTU", "badge-check", "Indikator mutu pelayanan", aman(h.cfg.URLSIMUTU)},
		{"SatuData", "database", "Data kesehatan terpadu", aman(h.cfg.URLSatuData)},
	}
}

// aman hanya menerima alamat https yang valid agar dock tidak menjadi tautan javascript: atau http.
func aman(u string) string {
	v, err := url.Parse(strings.TrimSpace(u))
	if err != nil || v.Scheme != "https" || v.Host == "" {
		return ""
	}
	return v.String()
}

var portals = []Portal{
	{"rme", "RME Puskesmas", "hospital", "Rekam medis 5 klaster", true, "", "Puskesmas"},
	{"pustu", "Pustu / UPKDK", "house", "Jejaring desa, offline-first", true, "", "Pustu dan Poskesdes"},
	{"posyandu", "e-Posyandu", "baby", "Kader balita, lansia, remaja", true, "", "Kader Posyandu"},
	{"gfk", "GFK Kabupaten", "pill", "Gudang farmasi kabupaten", false, "Perlu TOTP.", "GFK Kapuas"},
	{"labkesda", "Labkesda", "microscope", "Laboratorium kesehatan daerah", false, "", "Labkesda Kab. Kapuas"},
	{"dinkes", "A-Dinkes", "shield-check", "Admin dan pimpinan Dinas", false, "Hanya dari jaringan kantor/VPN dan wajib TOTP.", "Dinas Kesehatan Kab. Kapuas"},
}

// akunNyata menyatakan portal yang masuk dengan akun dan sesi sungguhan (layanan auth). RME Puskesmas dan Pustu/UPKDK
// memakai akun yang sama; nakes Pustu langsung diarahkan ke halaman desanya. Portal lain masih simulasi.
func akunNyata(slug string) bool {
	return slug == "rme" || slug == "pustu" || slug == "posyandu" || slug == "dinkes" || slug == "gfk" || slug == "labkesda"
}

func portalBySlug(slug string) (Portal, bool) {
	for _, p := range portals {
		if p.Slug == slug {
			return p, true
		}
	}
	return Portal{}, false
}

// Handler menyimpan dependensi modul portal publik.
type Handler struct {
	cfg  config.Config
	r    *web.Renderer
	w    *Wilayah
	pkm  []*Puskesmas
	lim  *limiter
	demo struct{ user, pass string }
	auth *auth.Service // bila terisi, portal "rme" dan "pustu" memakai akun dan sesi sungguhan
	// sandiDemo ditampilkan pada layar masuk lingkungan uji.
	sandiDemo string
	// dok memeriksa kode QR dokumen resmi; nil: hanya kode contoh.
	dok *dokumen.Pemeriksa
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, w *Wilayah, pkm []*Puskesmas) *Handler {
	h := &Handler{cfg: cfg, r: r, w: w, pkm: pkm, lim: newLimiter(5, 15*time.Minute)}
	h.demo.user, h.demo.pass = "demo", "demo"
	return h
}

// Routes mendaftarkan rute pada mux.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", h.home)
	mux.HandleFunc("GET /public/kecamatan/{kode}", h.kecamatan)
	mux.HandleFunc("GET /public/wilker/{id}", h.wilayahKerja)
	mux.HandleFunc("GET /public/puskesmas/{id}", h.puskesmas)
	mux.HandleFunc("GET /public/cek-qr", h.cekQR)
	mux.HandleFunc("GET /public/verify-qr/{kode}", h.verifikasi)
	mux.HandleFunc("POST /public/verify-qr/{kode}", h.verifikasiPIN)
	mux.HandleFunc("GET /public/peta/pulau", h.petaPulau)
	mux.HandleFunc("GET /login/{portal}", h.loginPage)
	mux.HandleFunc("GET /login/{portal}/lupa-sandi", h.lupaSandi)
	mux.HandleFunc("POST /login/{portal}", h.loginSubmit)
	mux.HandleFunc("GET /demo/{portal}", h.demoDashboard)
	mux.HandleFunc("GET /rencana", h.rencanaIndex)
	mux.HandleFunc("GET /rencana/{ws}", h.rencana)
	mux.HandleFunc("GET /rencana/{ws}/bantuan", h.bantuan)
}

// ---------- model tampilan ----------

type page struct {
	Version   string
	Title     string
	Staging   bool
	TimeoutMS int
	Fokus     bool // tidak dipakai di portal publik; diperlukan oleh layout rme
	// Keterangan pengguna (diperlukan oleh layout rme; kosong di portal publik).
	Pengguna      string
	PeranAktif    string
	PeranTersedia []string
	Portals       []Portal
	Ekosistem     []Ekosistem
}

type shape struct{ Kode, Nama, D, Href, Tip, Class string }

type pin struct {
	ID, Nama, X, Y, Href string
	Ranap                bool
	Frag                 bool // true: klik memuat peta wilayah kerja; false: klik membuka profil
}

type ctxGroup struct {
	Nama  string
	Class string
	Paths []string
}

type ctxLabel struct{ Nama, X, Y string }

type mapView struct {
	ViewBox string
	PinR    string
	Label   string
	Shapes  []shape
	Pins    []pin
	// Latar peta dan tingkat zoom (hanya peta kabupaten).
	Zoomable   bool
	Levels     string // viewBox tiap tingkat dipisah "|"
	LevelNames string // nama tiap tingkat dipisah "|"
	LevelName0 string
	Pulau      []ctxGroup
	Konteks    []ctxGroup
	Labels     []ctxLabel
	LabelSize  string
	PulauLabel []ctxLabel
	PulauSize  string
	PulauURL   string
}

type kecRow struct {
	Kode, Nama, Href string
	JmlDesa, JmlPKM  int
}

type pkmRow struct {
	ID, Nama, Jenis, Href, Gmaps, Lokasi string
	Ranap, Placed                        bool
	Kode, Alamat, Karakteristik          string
	Class                                string   // kelas warna wilayah kerja pada peta kecamatan
	Desa                                 []string // nama desa/kelurahan wilayah kerja
	Penduduk                             string   // total penduduk wilayah kerja, mis. "21.845 jiwa (2027)"
}

type kecDetail struct {
	Nama                    string
	JmlDesa, JmlKel, JmlPKM int
	PKM                     []pkmRow
	Fas                     *Fasyankes // fasilitas dan tenaga kesehatan kecamatan (data Dinas Kesehatan)
}

// wilDetail adalah tampilan peta satu Puskesmas beserta wilayah kerjanya saja.
type wilDetail struct {
	Pkm     pkmRow
	KecNama string
	KecHref string
	JmlDesa int
	Class   string
	Kec     string   // kecamatan lokasi Puskesmas
	Jam     []string // jam rawat jalan, satu baris per kelompok hari
	Jam24   bool     // IGD/Rawat Inap 24 jam
}

type homeData struct {
	page
	Map      mapView
	Kecs     []kecRow
	Kec      *kecDetail
	Wil      *wilDetail
	Unplaced []pkmRow
	Stats    []stat
}

type stat struct {
	Label, Value string
	Contoh       bool
}

func (h *Handler) base(title string) page {
	return page{Version: h.cfg.Version, Title: title, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Portals: portals, Ekosistem: h.ekosistem()}
}

func (h *Handler) countPKM(kode string) int {
	n := 0
	for _, p := range h.pkm {
		if p.KecKode == kode {
			n++
		}
	}
	return n
}

func (h *Handler) pkmRows(kode string) []pkmRow {
	var rows []pkmRow
	for _, p := range h.pkm {
		if kode != "" && p.KecKode != kode {
			continue
		}
		rows = append(rows, h.toRow(p))
	}
	return rows
}

// KoordinatTeks menulis lintang dan bujur, mis. "2,84444° LS, 114,51916° BT".
func KoordinatTeks(lat, lon float64) string {
	ns, ew := "LU", "BT"
	if lat < 0 {
		ns, lat = "LS", -lat
	}
	if lon < 0 {
		ew, lon = "BB", -lon
	}
	f := func(v float64) string { return strings.Replace(fmt.Sprintf("%.5f", v), ".", ",", 1) }
	return f(lat) + "° " + ns + ", " + f(lon) + "° " + ew
}

func (h *Handler) toRow(p *Puskesmas) pkmRow {
	r := pkmRow{ID: p.ID, Nama: p.Nama, Jenis: p.Jenis(), Ranap: p.Ranap, Href: "/public/puskesmas/" + p.ID, Kode: p.Kode, Alamat: p.Alamat, Karakteristik: p.Karakteristik}
	jiwa, tahun := 0, 0
	for _, d := range p.Wilker {
		r.Desa = append(r.Desa, d.Nama)
		if tahun == 0 {
			tahun = TahunPenduduk(d.Penduduk, time.Now().In(wib).Year())
		}
		if pd, ok := d.Penduduk[tahun]; ok {
			jiwa += pd.Jumlah()
		}
	}
	if tahun > 0 {
		r.Penduduk = fmt.Sprintf("%s jiwa (proyeksi %d)", Ribuan(jiwa), tahun)
	}
	sort.Strings(r.Desa)
	if p.Loc != nil {
		r.Placed = true
		r.Gmaps = fmt.Sprintf("https://maps.google.com/?q=%.5f,%.5f", p.Loc.Lat, p.Loc.Lon)
		r.Lokasi = KoordinatTeks(p.Loc.Lat, p.Loc.Lon)
		if p.Perkiraan {
			r.Lokasi += " (perkiraan: " + p.Anchor + ")"
		}
	}
	return r
}

func (h *Handler) kabupatenMap(withPulau bool) mapView {
	mv := mapView{ViewBox: h.w.Proj.BoxFor(h.w.Levels[0]), Label: "Peta 17 kecamatan Kabupaten Kapuas dan wilayah sekitarnya"}
	if len(h.w.Levels) > 1 {
		var vbs []string
		for _, l := range h.w.Levels {
			vbs = append(vbs, h.w.Proj.BoxFor(l))
		}
		mv.Zoomable = true
		mv.Levels = strings.Join(vbs, "|")
		mv.LevelNames = strings.Join(h.w.LevelNames, "|")
		mv.LevelName0 = h.w.LevelNames[0]
		// Ukuran huruf label mengikuti lebar cakupan provinsi (tingkat 1).
		mv.LabelSize = fmt.Sprintf("%.1f", (h.w.Levels[1].MaxLon-h.w.Levels[1].MinLon)*h.w.Proj.cosLat*h.w.Proj.Scale*0.016)
	}
	if len(h.w.Levels) > 2 && !withPulau {
		mv.PulauURL = "/public/peta/pulau" // lapisan pulau dimuat saat dibutuhkan (hemat kuota)
	}
	nProv := 0
	for _, s := range h.w.Pulau {
		if !withPulau {
			break
		}
		cls := "latar"
		if !s.Latar {
			cls = fmt.Sprintf("k%d", nProv%2)
			nProv++
			x, y := h.w.Proj.XY(s.Label)
			mv.PulauLabel = append(mv.PulauLabel, ctxLabel{Nama: s.Nama, X: fmt.Sprintf("%.1f", x), Y: fmt.Sprintf("%.1f", y)})
		}
		mv.Pulau = append(mv.Pulau, ctxGroup{Nama: s.Nama, Class: cls, Paths: []string{h.w.Proj.PathD(s.Polys)}})
	}
	if len(h.w.Levels) > 2 {
		mv.PulauSize = fmt.Sprintf("%.1f", (h.w.Levels[2].MaxLon-h.w.Levels[2].MinLon)*h.w.Proj.cosLat*h.w.Proj.Scale*0.022)
	}
	for i, k := range h.w.Konteks {
		mv.Konteks = append(mv.Konteks, ctxGroup{Nama: k.Nama, Class: fmt.Sprintf("k%d", i%3), Paths: []string{h.w.Proj.PathD(k.Polys)}})
		x, y := h.w.Proj.XY(k.Label)
		mv.Labels = append(mv.Labels, ctxLabel{Nama: k.Nama, X: fmt.Sprintf("%.1f", x), Y: fmt.Sprintf("%.1f", y)})
	}
	for _, k := range h.w.Kecamatan {
		mv.Shapes = append(mv.Shapes, shape{
			Kode: k.Kode, Nama: k.Nama, D: h.w.Proj.PathD(k.Polys),
			Href: "/public/kecamatan/" + k.Kode,
			Tip:  tambahBaris(fmt.Sprintf("Kec. %s · %d desa/kelurahan", k.Nama, len(k.Desa)), h.w.TipFasyankes(k.Kode)),
		})
	}
	return mv
}

func (h *Handler) kecamatanMap(k *Kecamatan) mapView {
	var polys [][][]Pt
	polys = append(polys, k.Polys...)
	proj := NewProjection(boundsOf(polys))
	mv := mapView{ViewBox: proj.ViewBox(), PinR: fmt.Sprintf("%.1f", math.Max(proj.W, proj.H)*0.014), Label: "Peta desa dan kelurahan Kecamatan " + k.Nama}
	cls := h.wilkerClasses(k)
	names := map[string]string{}
	for _, p := range h.pkm {
		names[p.ID] = p.Nama
	}
	for _, d := range k.Desa {
		tip := h.tipDesa(d, names[d.PkmID])
		mv.Shapes = append(mv.Shapes, shape{Kode: d.Kode, Nama: d.Nama, D: proj.PathD(d.Polys), Tip: tip, Class: cls[d.PkmID]})
	}
	for _, p := range h.pkm {
		if p.KecKode != k.Kode || p.Loc == nil {
			continue
		}
		x, y := proj.XY(*p.Loc)
		mv.Pins = append(mv.Pins, pin{ID: p.ID, Nama: p.Nama, X: fmt.Sprintf("%.1f", x), Y: fmt.Sprintf("%.1f", y), Href: "/public/wilker/" + p.ID, Ranap: p.Ranap, Frag: true})
	}
	return mv
}

// wilayahKerjaMap hanya menampilkan desa/kelurahan wilayah kerja satu Puskesmas dan titik Puskesmasnya.
func (h *Handler) wilayahKerjaMap(p *Puskesmas, class string) mapView {
	var polys [][][]Pt
	for _, d := range p.Wilker {
		polys = append(polys, d.Polys...)
	}
	proj := NewProjection(boundsOf(polys))
	mv := mapView{ViewBox: proj.ViewBox(), PinR: fmt.Sprintf("%.1f", math.Max(proj.W, proj.H)*0.014), Label: "Peta wilayah kerja " + p.Nama}
	for _, d := range p.Wilker {
		mv.Shapes = append(mv.Shapes, shape{Kode: d.Kode, Nama: d.Nama, D: proj.PathD(d.Polys), Tip: h.tipDesa(d, p.Nama), Class: class})
	}
	if p.Loc != nil {
		x, y := proj.XY(*p.Loc)
		mv.Pins = append(mv.Pins, pin{ID: p.ID, Nama: p.Nama, X: fmt.Sprintf("%.1f", x), Y: fmt.Sprintf("%.1f", y), Href: "/public/puskesmas/" + p.ID, Ranap: p.Ranap})
	}
	return mv
}

// wilkerClasses memberi tiap Puskesmas di kecamatan k satu kelas warna (w0..w5), urut menurut nama.
func (h *Handler) wilkerClasses(k *Kecamatan) map[string]string {
	ids := map[string]string{}
	for _, d := range k.Desa {
		if d.PkmID != "" {
			ids[d.PkmID] = d.PkmID
		}
	}
	order := make([]string, 0, len(ids))
	for id := range ids {
		order = append(order, id)
	}
	sort.Strings(order)
	out := make(map[string]string, len(order))
	for i, id := range order {
		out[id] = fmt.Sprintf("w%d", i%6)
	}
	return out
}

func (h *Handler) homeData() homeData {
	d := homeData{page: h.base("Beranda")}
	d.Map = h.kabupatenMap(false)
	for _, k := range h.w.Kecamatan {
		d.Kecs = append(d.Kecs, kecRow{Kode: k.Kode, Nama: k.Nama, Href: "/public/kecamatan/" + k.Kode, JmlDesa: len(k.Desa), JmlPKM: h.countPKM(k.Kode)})
	}
	for _, p := range h.pkm {
		if p.Loc == nil {
			d.Unplaced = append(d.Unplaced, h.toRow(p))
		}
	}
	d.Stats = []stat{
		{"Puskesmas", fmt.Sprintf("%d unit", len(h.pkm)), false},
		{"Kecamatan", fmt.Sprintf("%d", len(h.w.Kecamatan)), false},
		{"Desa/Kelurahan aktif", fmt.Sprintf("%d", h.w.JumlahDesa()), false},
		{"Capaian SPM kabupaten", "89,4%", true},
	}
	return d
}

func (h *Handler) render(w http.ResponseWriter, status int, pg, tmpl string, data any) {
	if err := h.r.Render(w, status, pg, tmpl, data); err != nil {
		log.Printf("render gagal: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Silakan coba lagi.", http.StatusInternalServerError)
	}
}

func isFragment(r *http.Request) bool { return r.Header.Get("X-Fragment") == "1" }

// ---------- handler ----------

func (h *Handler) home(w http.ResponseWriter, r *http.Request) {
	d := h.homeData()
	if isFragment(r) {
		h.render(w, http.StatusOK, "home", "peta_area", d)
		return
	}
	h.render(w, http.StatusOK, "home", "layout", d)
}

func (h *Handler) kecamatan(w http.ResponseWriter, r *http.Request) {
	k := h.w.Kec(r.PathValue("kode"))
	if k == nil {
		h.notFound(w)
		return
	}
	d := h.homeData()
	d.Title = "Kecamatan " + k.Nama
	d.Map = h.kecamatanMap(k)
	kd := &kecDetail{Nama: k.Nama, JmlDesa: len(k.Desa), JmlPKM: h.countPKM(k.Kode), PKM: h.pkmRows(k.Kode)}
	cls := h.wilkerClasses(k)
	for i := range kd.PKM {
		kd.PKM[i].Class = cls[kd.PKM[i].ID]
	}
	for _, x := range k.Desa {
		if x.Jenis == "Kelurahan" {
			kd.JmlKel++
		}
	}
	if f, ok := h.w.FasyankesKecamatan(k.Kode); ok {
		kd.Fas = &f
	}
	d.Kec = kd
	if isFragment(r) {
		h.render(w, http.StatusOK, "home", "peta_area", d)
		return
	}
	h.render(w, http.StatusOK, "home", "layout", d)
}

func (h *Handler) wilayahKerja(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	for _, p := range h.pkm {
		if p.ID != id {
			continue
		}
		k := h.w.Kec(p.KecKode)
		d := h.homeData()
		d.Title = "Wilayah kerja " + p.Nama
		cls := "w0"
		if k != nil {
			cls = h.wilkerClasses(k)[p.ID]
			d.Wil = &wilDetail{KecHref: "/public/kecamatan/" + k.Kode}
		} else {
			d.Wil = &wilDetail{KecHref: "/"}
		}
		d.Wil.Pkm = h.toRow(p)
		d.Wil.KecNama = p.KecNama
		d.Wil.JmlDesa = len(p.Wilker)
		d.Wil.Jam = loket.JamRingkas()
		d.Wil.Jam24 = p.Ranap
		d.Wil.Class = cls
		d.Map = h.wilayahKerjaMap(p, cls)
		if len(p.Wilker) == 0 {
			d.Map.ViewBox = h.w.Proj.BoxFor(h.w.Levels[0])
		}
		if isFragment(r) {
			h.render(w, http.StatusOK, "home", "peta_area", d)
			return
		}
		h.render(w, http.StatusOK, "home", "layout", d)
		return
	}
	h.notFound(w)
}

type drawerData struct {
	page
	P      pkmRow
	Kec    string
	SPM    []string
	Contoh string
}

func (h *Handler) puskesmas(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	for _, p := range h.pkm {
		if p.ID != id {
			continue
		}
		d := drawerData{page: h.base(p.Nama), P: h.toRow(p), Kec: p.KecNama}
		d.SPM = []string{
			"Pelayanan kesehatan ibu hamil", "Pelayanan kesehatan ibu bersalin", "Pelayanan kesehatan bayi baru lahir",
			"Pelayanan kesehatan balita", "Pelayanan kesehatan pada usia pendidikan dasar", "Pelayanan kesehatan pada usia produktif",
			"Pelayanan kesehatan pada usia lanjut", "Pelayanan kesehatan penderita hipertensi", "Pelayanan kesehatan penderita diabetes melitus",
			"Pelayanan kesehatan orang dengan gangguan jiwa berat", "Pelayanan kesehatan orang dengan TB", "Pelayanan kesehatan orang dengan risiko terinfeksi HIV",
		}
		h.render(w, http.StatusOK, "drawer", "drawer", d)
		return
	}
	h.notFound(w)
}

func (h *Handler) notFound(w http.ResponseWriter) {
	h.render(w, http.StatusNotFound, "notfound", "layout", struct{ page }{h.base("Halaman tidak ditemukan")})
}

type qrData struct {
	Kode   string
	Valid  bool
	Kosong bool
	Doc    *dokumen.Info // dokumen resmi yang ditemukan (selain kode contoh)
	// Gangguan benar bila registri verifikasi tidak dapat dibaca (bukan "kode tidak ditemukan").
	Gangguan bool
}

type verifikasiData struct {
	page
	Kode    string
	Ada     bool
	I       dokumen.Info
	Terbuka bool   // PIN cocok: rincian tampil
	Pesan   string // galat PIN
	// Gangguan benar bila registri verifikasi tidak dapat dibaca: layar menyebut gangguan sementara, bukan "tidak ditemukan".
	Gangguan bool
}

// SetDokumen mengaktifkan verifikasi QR dokumen resmi (AGENTS 8B.E.3).
func (h *Handler) SetDokumen(p *dokumen.Pemeriksa) { h.dok = p }

// verifikasi menampilkan lapis pertama: status, nomor, faskes, penandatangan, dan nama tersamar.
func (h *Handler) verifikasi(w http.ResponseWriter, r *http.Request) {
	d := verifikasiData{page: h.base("Verifikasi dokumen"), Kode: r.PathValue("kode")}
	if h.dok != nil {
		var err error
		d.I, d.Ada, err = h.dok.Periksa(d.Kode)
		d.Gangguan = errors.Is(err, dokumen.ErrRegistri)
	}
	w.Header().Set("Cache-Control", "no-store")
	status := http.StatusOK
	switch {
	case d.Gangguan:
		status = http.StatusServiceUnavailable
	case !d.Ada:
		status = http.StatusNotFound
	}
	h.render(w, status, "verifikasi", "layout", d)
}

// verifikasiPIN membuka lapis kedua (rincian isi) bila PIN verifikasi fisik pada surat cocok.
func (h *Handler) verifikasiPIN(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)
	d := verifikasiData{page: h.base("Verifikasi dokumen"), Kode: r.PathValue("kode")}
	if h.dok == nil {
		h.render(w, http.StatusNotFound, "verifikasi", "layout", d)
		return
	}
	var err error
	d.I, d.Ada, err = h.dok.Periksa(d.Kode)
	if errors.Is(err, dokumen.ErrRegistri) {
		d.Gangguan = true
		w.Header().Set("Cache-Control", "no-store")
		h.render(w, http.StatusServiceUnavailable, "verifikasi", "layout", d)
		return
	}
	if !d.Ada {
		h.render(w, http.StatusNotFound, "verifikasi", "layout", d)
		return
	}
	pin := strings.TrimSpace(r.PostFormValue("pin"))
	in, err := h.dok.BukaRincian(d.Kode, pin)
	switch {
	case errors.Is(err, dokumen.ErrRegistri):
		d.Gangguan = true
	case errors.Is(err, dokumen.ErrRincianLuarJendela):
		d.Pesan = "Rincian tidak tersedia daring, hubungi Puskesmas penerbit."
	case errors.Is(err, dokumen.ErrTerblokir):
		d.Pesan = "Terlalu banyak percobaan PIN untuk dokumen ini. Coba lagi 15 menit lagi."
	case err != nil:
		d.Pesan = "PIN tidak sesuai. Periksa PIN verifikasi yang tercetak pada surat."
	default:
		d.I, d.Terbuka = in, true
	}
	w.Header().Set("Cache-Control", "no-store")
	status := http.StatusOK
	if d.Gangguan {
		status = http.StatusServiceUnavailable
	}
	h.render(w, status, "verifikasi", "layout", d)
}

func (h *Handler) cekQR(w http.ResponseWriter, r *http.Request) {
	kode := strings.TrimSpace(r.URL.Query().Get("kode"))
	if len(kode) > 40 {
		kode = kode[:40]
	}
	d := qrData{Kode: kode, Kosong: kode == "", Valid: h.cfg.Staging() && strings.EqualFold(kode, "DEMO-123456")}
	if h.dok != nil && !d.Kosong && !d.Valid {
		in, ok, err := h.dok.Periksa(kode)
		d.Gangguan = errors.Is(err, dokumen.ErrRegistri)
		if ok {
			d.Doc = &in
		}
	}
	h.render(w, http.StatusOK, "home", "qr_result", d)
}

type loginData struct {
	page
	Portal    Portal
	UnitID    string // Puskesmas dari tautan profil Puskesmas (?unit=); tidak ada pilihan di layar
	Next      string
	AkunDemo  []string
	SandiDemo string
	PINDemo   string
}

// SetAuth mengaktifkan akun dan sesi sungguhan untuk portal RME. sandiDemo hanya ditampilkan di lingkungan uji.
func (h *Handler) SetAuth(a *auth.Service, sandiDemo string) {
	h.auth, h.sandiDemo = a, sandiDemo
}

// loginRME memeriksa akun melalui layanan auth, membuat sesi, dan mengarahkan ke halaman awal peran.
func (h *Handler) loginRME(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, loginResp{Msg: "Permintaan tidak valid"})
		return
	}
	if r.PostFormValue("website") != "" { // honeypot
		writeJSON(w, http.StatusUnauthorized, loginResp{Msg: auth.ErrKredensial.Error()})
		return
	}
	unitID := ""
	for _, x := range h.pkm {
		if v := r.PostFormValue("unit"); v != "" && (x.ID == v || x.Nama == v) {
			unitID = x.ID
		}
	}
	ip, username := h.clientIP(r), r.PostFormValue("username")
	sess, err := h.auth.Masuk(auth.Permintaan{Username: username, Password: r.PostFormValue("password"), IP: ip, UnitID: unitID,
		CaptchaID: r.PostFormValue("captcha_id"), Captcha: r.PostFormValue("captcha")})
	// Setelah 3 kali gagal, jawaban gagal menyertakan Captcha baru untuk percobaan berikutnya.
	gagal := func(status int, pesan string) {
		resp := loginResp{Msg: pesan}
		if h.auth.PerluCaptcha(ip, username) {
			id, gambar, cerr := h.auth.Captcha.Buat()
			if cerr != nil {
				log.Printf("buat captcha: %v", cerr)
			} else {
				resp.CaptchaID, resp.Captcha = id, gambar
			}
		}
		writeJSON(w, status, resp)
	}
	switch {
	case errors.Is(err, auth.ErrDiblokir):
		writeJSON(w, http.StatusTooManyRequests, loginResp{Msg: "Terlalu banyak percobaan. Coba lagi 15 menit lagi."})
		return
	case errors.Is(err, auth.ErrCaptcha):
		gagal(http.StatusUnauthorized, "Ketik kode pada gambar dengan benar, lalu masukkan kata sandi lagi.")
		return
	case errors.Is(err, auth.ErrKredensial):
		gagal(http.StatusUnauthorized, "Kombinasi pengguna dan kata sandi tidak sesuai")
		return
	case err != nil:
		log.Printf("masuk: %v", err)
		writeJSON(w, http.StatusInternalServerError, loginResp{Msg: "Terjadi gangguan. Coba lagi."})
		return
	}
	// Layar masuk tidak lagi memuat pilihan Puskesmas: Puskesmas ditentukan dari penugasan akun. Tautan "Masuk" dari
	// profil Puskesmas membawa ?unit= sebagai preferensi. Bila akun tidak ditugaskan di sana, preferensi diabaikan dan
	// akun bekerja di Puskesmas penugasannya. Sengaja tidak ada jawaban berbeda, karena jawaban "tidak ditugaskan"
	// setelah kata sandi benar akan membocorkan bahwa kata sandinya benar kepada penebak kata sandi.
	if unitID != "" && !sess.BolehUnit(unitID) {
		unitID = ""
	}
	auth.Pasang(w, r, sess)
	for _, x := range h.pkm {
		if unitID != "" && x.ID == unitID {
			auth.PasangUnit(w, r, x.ID)
		}
	}
	next := auth.TujuanAman(r.PostFormValue("next"), auth.Landing(sess.Aktif.Peran))
	if sess.WajibGantiSandi {
		next = auth.JalurSandi
	}
	if sess.Tahap != "" {
		next = auth.JalurTOTP
	}
	writeJSON(w, http.StatusOK, loginResp{OK: true, Next: next})
}

func (h *Handler) loginPage(w http.ResponseWriter, r *http.Request) {
	p, ok := portalBySlug(r.PathValue("portal"))
	if !ok {
		h.notFound(w)
		return
	}
	d := loginData{page: h.base("Masuk " + p.Nama), Portal: p, Next: auth.TujuanAman(r.URL.Query().Get("next"), "")}
	if akunNyata(p.Slug) && h.auth != nil && h.cfg.TampilkanSandiDemo() {
		d.AkunDemo, d.SandiDemo, d.PINDemo = []string{"loket1", "dokter1", "perawat1", "bidan1", "pustu1", "apoteker1", "lab1", "kapus1", "admin1", "dinkes1"}, h.sandiDemo, auth.DemoPIN
		switch p.Slug {
		case "pustu":
			d.AkunDemo = []string{"pustu1"}
		case "posyandu":
			d.AkunDemo = []string{"kader1"}
		}
		if p.Slug == "dinkes" {
			d.AkunDemo = []string{"dinkes1"}
		}
		if p.Slug == "labkesda" {
			d.AkunDemo = []string{"labkesda1"}
		}
		if p.Slug == "gfk" {
			d.AkunDemo = []string{"gfk1"}
		}
	}
	if p.PerluUnit {
		for _, x := range h.pkm {
			if x.ID == r.URL.Query().Get("unit") {
				d.UnitID = x.ID
			}
		}
	}
	h.render(w, http.StatusOK, "login", "layout", d)
}

// lupaSandi menjelaskan cara memulihkan akses. Reset dilakukan tatap muka oleh Admin Puskesmas atau Tim IT
// (AGENTS 3.7), karena banyak Puskesmas tanpa sinyal dan email belum menjadi saluran resmi.
func (h *Handler) lupaSandi(w http.ResponseWriter, r *http.Request) {
	p, ok := portalBySlug(r.PathValue("portal"))
	if !ok {
		h.notFound(w)
		return
	}
	h.render(w, http.StatusOK, "login_lupa", "layout", loginData{page: h.base("Lupa kata sandi"), Portal: p})
}

type loginResp struct {
	OK        bool   `json:"ok"`
	Next      string `json:"next,omitempty"`
	Msg       string `json:"msg,omitempty"`
	CaptchaID string `json:"captcha_id,omitempty"`
	Captcha   string `json:"captcha,omitempty"` // gambar SVG sebagai data URI
}

func writeJSON(w http.ResponseWriter, status int, v loginResp) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("tulis json: %v", err)
	}
}

// loginSubmit hanyalah simulasi prototipe: BUKAN autentikasi sungguhan.
func (h *Handler) loginSubmit(w http.ResponseWriter, r *http.Request) {
	p, ok := portalBySlug(r.PathValue("portal"))
	if !ok {
		writeJSON(w, http.StatusNotFound, loginResp{Msg: "Portal tidak ditemukan"})
		return
	}
	if akunNyata(p.Slug) && h.auth != nil {
		h.loginRME(w, r)
		return
	}
	ip := h.clientIP(r)
	if h.lim.blocked(ip) {
		writeJSON(w, http.StatusTooManyRequests, loginResp{Msg: "Terlalu banyak percobaan. Coba lagi 15 menit lagi."})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, loginResp{Msg: "Permintaan tidak valid"})
		return
	}
	if r.PostFormValue("website") != "" { // honeypot
		writeJSON(w, http.StatusUnauthorized, loginResp{Msg: "Kombinasi pengguna dan kata sandi tidak sesuai"})
		return
	}
	userOK := subtle.ConstantTimeCompare([]byte(r.PostFormValue("username")), []byte(h.demo.user)) == 1
	passOK := subtle.ConstantTimeCompare([]byte(r.PostFormValue("password")), []byte(h.demo.pass)) == 1
	if userOK && passOK {
		h.lim.reset(ip)
		writeJSON(w, http.StatusOK, loginResp{OK: true, Next: "/demo/" + p.Slug})
		return
	}
	h.lim.fail(ip)
	writeJSON(w, http.StatusUnauthorized, loginResp{Msg: "Kombinasi pengguna dan kata sandi tidak sesuai"})
}

type wsPage struct {
	page
	WS       *workspace.Workspace
	All      []*workspace.Workspace
	Demo     bool
	Chips    []string
	NFase    map[string]int
	NMenu    int
	Prototip int
	IdleMS   int64 // halaman rencana tanpa sesi: tanpa peringatan sesi
}

func (h *Handler) wsData(ws *workspace.Workspace, demo bool) wsPage {
	d := wsPage{page: h.base(ws.Nama), WS: ws, All: workspace.Catalog, Demo: demo, NFase: map[string]int{}, NMenu: len(ws.Menu)}
	for _, m := range ws.Menu {
		d.NFase[m.FaseLabel()]++
		if m.Status == "prototipe" {
			d.Prototip++
		}
	}
	return d
}

func (h *Handler) rencanaIndex(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/rencana/rme", http.StatusFound)
}

func (h *Handler) rencana(w http.ResponseWriter, r *http.Request) {
	ws := workspace.BySlug(r.PathValue("ws"))
	if ws == nil {
		h.notFound(w)
		return
	}
	h.render(w, http.StatusOK, "workspace", "layout", h.wsData(ws, false))
}

func (h *Handler) bantuan(w http.ResponseWriter, r *http.Request) {
	ws := workspace.BySlug(r.PathValue("ws"))
	if ws == nil {
		h.notFound(w)
		return
	}
	h.render(w, http.StatusOK, "bantuan", "bantuan", h.wsData(ws, false))
}

// demoDashboard menampilkan ruang kerja contoh setelah "masuk" simulasi.
func (h *Handler) demoDashboard(w http.ResponseWriter, r *http.Request) {
	ws := workspace.BySlug(r.PathValue("portal"))
	if ws == nil {
		h.notFound(w)
		return
	}
	h.render(w, http.StatusOK, "workspace", "layout", h.wsData(ws, true))
}

// ---------- pembatas percobaan login (memori, hanya untuk prototipe) ----------

type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	m      map[string]*attempt
}

type attempt struct {
	n     int
	until time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, m: make(map[string]*attempt)}
}

func (l *limiter) blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.m[ip]
	return a != nil && a.n >= l.max && time.Now().Before(a.until)
}

func (l *limiter) fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.m[ip]
	if a == nil || time.Now().After(a.until) {
		a = &attempt{}
		l.m[ip] = a
	}
	a.n++
	a.until = time.Now().Add(l.window)
}

func (l *limiter) reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.m, ip)
}

// clientIP mengembalikan alamat pengguna. Di balik proxy tepercaya dipakai entri paling kanan X-Forwarded-For,
// yaitu alamat yang dilihat proxy itu sendiri (entri di kirinya bisa dipalsukan pengguna).
func (h *Handler) clientIP(r *http.Request) string {
	if h.cfg.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); ip != nil {
				return ip.String()
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// petaPulau melayani lapisan Pulau Kalimantan secara terpisah agar halaman awal tetap ringan.
func (h *Handler) petaPulau(w http.ResponseWriter, _ *http.Request) {
	h.render(w, http.StatusOK, "home", "peta_pulau", h.kabupatenMap(true))
}

// tipDesa melengkapi tooltip desa dengan fasilitas kesehatan kecamatannya (data fasilitas hanya ada per kecamatan).
func (h *Handler) tipDesa(d *Desa, pkmNama string) string {
	return tambahBaris(TipDesa(d, pkmNama), h.w.TipFasyankes(d.KecKode))
}

// tambahBaris menyambung dua teks tooltip dengan satu baris kosong; teks kosong dilewati.
func tambahBaris(a, b string) string {
	if b == "" {
		return a
	}
	return a + "\n\n" + b
}
