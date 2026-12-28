package ranap

import (
	"errors"
	"fmt"
	"log"
	"net/http"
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

// PeranRanap adalah peran cadangan untuk jejak bila tidak ada sesi (uji unit).
const PeranRanap = "perawat"

const maksFormulir = 32 << 10

// Handler melayani layar Rawat Inap.
type Handler struct {
	cfg config.Config
	r   *web.Renderer
	s   *Store
	// PIN memeriksa PIN tanda tangan saat verifikasi instruksi lisan dan resume pulang. nil: tanpa tanda tangan.
	PIN rajal.PemeriksaPIN
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, s *Store) *Handler {
	return &Handler{cfg: cfg, r: r, s: s}
}

// Routes mendaftarkan rute Rawat Inap.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/igd", h.hub)
	mux.HandleFunc("GET /rme/igd/ugd/{vid}", h.triase)
	mux.HandleFunc("POST /rme/igd/ugd/{vid}/triase", h.simpanTriase)
	mux.HandleFunc("GET /rme/ranap", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/rme/igd?tab=ranap", http.StatusSeeOther)
	})
	mux.HandleFunc("POST /rme/ranap/masuk", h.masuk)
	mux.HandleFunc("GET /rme/ranap/{rid}", h.rawat)
	mux.HandleFunc("GET /rme/ranap/{rid}/skl/{idx}", h.skl)
	mux.HandleFunc("GET /rme/ranap/{rid}/klaim", h.klaim)
	mux.HandleFunc("POST /rme/ranap/{rid}/klaim", h.klaimSimpan)
	mux.HandleFunc("POST /rme/ranap/{rid}/klaim/siap", h.klaimSiap)
	mux.HandleFunc("POST /rme/ranap/{rid}/{aksi}", h.aksi)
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
	M     *Master
}

func (h *Handler) base(r *http.Request, title string) pageBase {
	lk := h.s.Lk
	pb := pageBase{
		Base: web.Base{Version: h.cfg.Version, Title: title, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog, Unit: lk.UnitByID(auth.UnitID(r)), Units: lk.Units, Tab: "igd", Now: lk.Now(),
		M: h.s.M,
	}
	auth.IsiBase(r.Context(), &pb.Base)
	return pb
}

func (h *Handler) oleh(r *http.Request) audit.Pelaku { return auth.PelakuDari(r, PeranRanap) }

func (h *Handler) nama(r *http.Request) string {
	if sess, ok := auth.FromContext(r.Context()); ok {
		return sess.Nama
	}
	return PeranRanap
}

func (h *Handler) render(w http.ResponseWriter, status int, page string, data any) {
	if err := h.r.Render(w, status, page, "layout", data); err != nil {
		log.Printf("render %s: %v", page, err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

// BarisBed adalah satu tempat tidur di papan tempat tidur.
type BarisBed struct {
	TT  TempatTidur
	R   *Rawat
	P   loket.Pasien
	Obs Observasi
	Ada bool // ada observasi
}

// Calon adalah satu kunjungan dengan SPR yang menunggu diterima.
type Calon struct {
	B        loket.Baris
	Dx, DPJP string
}

// RawatPasien adalah rawat inap beserta pasiennya.
type RawatPasien struct {
	R Rawat
	P loket.Pasien
}

type daftarPage struct {
	pageBase
	Bed       []BarisBed
	Kosong    []TempatTidur
	Calon     []Calon
	Pulang    []RawatPasien
	Terisi    int
	Merah     int
	Tertunda  int
	BolehUnit bool
}

func (h *Handler) pasien(id string) loket.Pasien {
	p, _ := h.s.Lk.PasienByID(id)
	return p
}

func (h *Handler) daftarData(r *http.Request) daftarPage {
	d := daftarPage{pageBase: h.base(r, "Rawat Inap")}
	d.BolehUnit = d.Unit.Ranap()
	if !d.BolehUnit {
		return d
	}
	aktif := map[string]Rawat{}
	for _, x := range h.s.Aktif(d.Unit.ID) {
		aktif[x.Bed] = x
		d.Tertunda += x.InstruksiTertunda()
	}
	for _, t := range h.s.M.TempatTidurUnit(d.Unit.ID) {
		b := BarisBed{TT: t}
		if x, ok := aktif[t.Kode]; ok {
			b.R, b.P = &x, h.pasien(x.PasienID)
			b.Obs, b.Ada = x.ObsTerakhir()
			d.Terisi++
			if b.Ada && b.Obs.EWS.Alert {
				d.Merah++
			}
		} else {
			d.Kosong = append(d.Kosong, t)
		}
		d.Bed = append(d.Bed, b)
	}
	boleh := h.bolehDx(r)
	for _, b := range h.s.Calon(d.Unit) {
		e := h.s.Rj.Get(b.K.ID)
		d.Calon = append(d.Calon, Calon{B: b, Dx: teksDx(dxTampil(e.Dx, boleh)), DPJP: b.K.Nakes})
	}
	sejak := d.Now.AddDate(0, 0, -30)
	for _, x := range h.s.Daftar(d.Unit.ID, func(r *Rawat) bool { return r.Pulang != nil && r.Pulang.Waktu.After(sejak) }) {
		if len(d.Pulang) == 10 {
			break
		}
		d.Pulang = append(d.Pulang, RawatPasien{R: x, P: h.pasien(x.PasienID)})
	}
	return d
}

func (h *Handler) masuk(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maksFormulir)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	u := h.s.Lk.UnitByID(auth.UnitID(r))
	x, err := h.s.Masuk(r.Context(), u, r.PostFormValue("vid"), r.PostFormValue("bed"), r.PostFormValue("dpjp"), r.PostFormValue("indikasi"),
		r.PostFormValue("kebidanan") == "1", h.nama(r), h.oleh(r))
	if err != nil {
		d := h.hubData(r, "ranap")
		d.Pesan = pesan(err)
		h.render(w, http.StatusUnprocessableEntity, "igd", d)
		return
	}
	http.Redirect(w, r, "/rme/ranap/"+x.ID+"?tab=masuk&ok=masuk", http.StatusSeeOther) // #nosec G710 -- ID dibuat server
}

// Tab adalah satu tab layar rawat inap (PRD 4.C).
type Tab struct{ Kode, Nama, Ikon string }

var tabs = []Tab{
	{"masuk", "1. Masuk dan persetujuan", "clipboard-list"},
	{"asesmen", "2. Asesmen dan risiko", "stethoscope"},
	{"observasi", "3. Observasi dan EWS", "activity"},
	{"cppt", "4. CPPT dan obat", "pill"},
	{"persalinan", "5. Persalinan", "baby"},
	{"pulang", "6. Pulang", "log-out"},
}

func tabSah(k string) string {
	for _, t := range tabs {
		if t.Kode == k {
			return k
		}
	}
	return "masuk"
}

type rawatPage struct {
	pageBase
	R         Rawat
	P         loket.Pasien
	Asal      loket.Baris
	AdaAsal   bool
	Tabs      []Tab
	Aktif     string
	Kosong    []TempatTidur
	Bed       TempatTidur
	Sukses    string
	Instrumen []string
	Profesi   string
	DxPulang  string
	// DxMasukTampil dan DxPulangTampil adalah diagnosis ranap untuk layar: tersamar bagi yang tak berhak.
	DxMasukTampil  []rajal.Dx
	DxPulangTampil []rajal.Dx
	DxTersamar     bool // layar ini menyamarkan diagnosis sensitif
	BolehVerif     bool
	SidikSah       bool
	Bagian         []BagianLayar
	Stat           map[string]Stat
	Lanjut         map[string]BagianLayar
	Saran          map[string]string  // isian awal asesmen dari UGD/Poli, triase, dan diagnosis masuk
	Otomatis       map[string][]Frasa // isian dari catatan pasien per kolom
	PS             Persalinan         // data persalinan (kosong bila belum ada)
	Grafik         Grafik             // partograf
	SaranPS        map[string]string  // isian awal catatan persalinan
	Klaim          []Syarat           // kelengkapan berkas persalinan
	Pendukung      []struct{ Kode, Label string }
	Menit          []string
	Pustu          bool   // persalinan di titik layanan Pustu/UPKDK: tanpa tempat tidur dan tanpa tab rawat inap
	TitikNama      string // nama titik layanan (persalinan Pustu)
}

// izinRawat menyatakan sesi boleh membuka catatan x. Tanpa sesi (uji unit) tidak dibatasi; di server middleware sudah
// mewajibkan masuk.
func (h *Handler) izinRawat(r *http.Request, x Rawat) bool {
	sess, ok := auth.FromContext(r.Context())
	return !ok || h.s.BolehAkses(sess, x)
}

func (h *Handler) muat(w http.ResponseWriter, r *http.Request, tab string) (rawatPage, bool) {
	b := h.base(r, "Rawat inap")
	x, ok := h.s.Get(r.PathValue("rid"))
	if ok && x.Unit == b.Unit.ID && !h.izinRawat(r, x) {
		http.NotFound(w, r) // nakes Pustu: bukan persalinan di titik layanan desanya
		return rawatPage{}, false
	}
	if !ok || x.Unit != b.Unit.ID {
		d := h.hubData(r, "ranap")
		d.Pesan = pesan(ErrTidakAda)
		h.render(w, http.StatusNotFound, "igd", d)
		return rawatPage{}, false
	}
	if x.TitikLayanan != "" {
		tab = "persalinan" // persalinan di Pustu hanya punya tab persalinan
	}
	d := rawatPage{pageBase: b, R: x, P: h.pasien(x.PasienID), Tabs: tabs, Aktif: tabSah(tab), Instrumen: UrutInstrumen, SidikSah: x.SidikSah()}
	if d.Aktif == "persalinan" && !x.Kebidanan {
		d.Aktif = "masuk"
	}
	if x.TitikLayanan != "" {
		d.Pustu = true
		if t, ok := h.s.Lk.TitikByID(x.TitikLayanan); ok {
			d.TitikNama = t.Nama
		}
	}
	d.Title = "Rawat inap · " + d.P.Nama
	d.Asal, d.AdaAsal = h.s.Lk.KunjunganByID(x.AsalVID)
	d.Bed, _ = h.s.M.CariTT(x.Unit, x.Bed)
	terisi := h.s.BedTerisi(x.Unit)
	for _, t := range h.s.M.TempatTidurUnit(x.Unit) {
		if _, ada := terisi[t.Kode]; !ada {
			d.Kosong = append(d.Kosong, t)
		}
	}
	boleh := h.bolehDx(r)
	d.DxTersamar = !boleh
	d.DxMasukTampil = dxTampil(x.DxMasuk, boleh)
	if x.Pulang != nil {
		d.DxPulangTampil = dxTampil(x.Pulang.Dx, boleh)
	}
	dx := kodeNonSensitif(x.DxMasuk)
	if boleh {
		dx = nil
		for _, v := range x.DxMasuk {
			dx = append(dx, v.Kode)
		}
	}
	d.DxPulang = strings.Join(dx, ", ")
	xs := x // salinan untuk isian awal: diagnosis masuk tersamar bagi yang tak berhak
	xs.DxMasuk = d.DxMasukTampil
	d.Bagian = h.s.BagianTab(x, d.Aktif)
	d.Stat = StatBagian(d.Bagian)
	d.Lanjut = LanjutBagian(d.Bagian)
	d.Saran = h.s.saranAsesmen(xs)
	d.Otomatis = h.s.otomatis(xs, x.HariRawat(b.Now))
	if x.Kebidanan {
		if x.Persalinan != nil {
			d.PS = *x.Persalinan
		}
		d.Grafik = h.s.M.GrafikPartograf(x.Persalinan)
		d.Klaim = h.s.KelengkapanKlaim(x)
		d.Pendukung, d.Menit = PendukungSHK, MenitApgar
		peran := ""
		if sess, ok := auth.FromContext(r.Context()); ok {
			peran = sess.Aktif.Peran
		}
		d.SaranPS = h.s.saranCatatan(x, h.nama(r), peran)
	}
	if sess, ok := auth.FromContext(r.Context()); ok {
		d.Profesi = strings.ToUpper(sess.Aktif.Peran)
		d.BolehVerif = sess.Aktif.Peran == "dokter"
	} else {
		d.BolehVerif = true
	}
	return d, true
}

func (h *Handler) rawat(w http.ResponseWriter, r *http.Request) {
	d, ok := h.muat(w, r, r.URL.Query().Get("tab"))
	if !ok {
		return
	}
	if r.URL.Query().Get("ok") != "" {
		d.Sukses = "Tersimpan."
		if r.URL.Query().Get("ok") == "masuk" {
			d.Sukses = "Pasien diterima di rawat inap. Lengkapi persetujuan dirawat dan orientasi 3P."
		}
	}
	h.render(w, http.StatusOK, "ranap_rawat", d)
}

// tabAksi memetakan aksi POST ke tab tujuan.
var tabAksi = map[string]string{
	"persetujuan": "masuk", "pernyataan": "masuk", "serah": "masuk", "pindah": "masuk", "dpjp": "masuk", "dpjp_tambah": "masuk",
	"asesmen": "asesmen", "penilaian": "asesmen", "observasi": "observasi",
	"cppt": "cppt", "verifikasi": "cppt", "obat": "cppt", "minta_obat": "cppt", "batal_obat": "cppt", "mar": "cppt", "henti": "cppt", "pulang": "pulang",
	"catatan": "persalinan", "partograf": "persalinan", "kala4": "persalinan", "bayi": "persalinan", "bayi_isian": "persalinan",
	"apgar": "persalinan", "skl": "persalinan", "shk": "persalinan", "nifas": "persalinan",
}

func (h *Handler) ttd(r *http.Request) (*TTD, error) {
	if h.PIN == nil {
		return nil, nil
	}
	sess, ok := auth.FromContext(r.Context())
	if !ok {
		return nil, fmt.Errorf("tanda tangan rawat inap: %w", rajal.ErrTanpaSesi)
	}
	if err := h.PIN.CekPIN(sess, h.oleh(r), r.PostFormValue("pin")); err != nil {
		return nil, fmt.Errorf("tanda tangan rawat inap: %w", err)
	}
	return &TTD{UserID: sess.UserID, Nama: sess.Nama, Peran: sess.Aktif.Peran, Metode: "PIN"}, nil
}

// awalan mengambil isian formulir berawalan tertentu (awalan dibuang dari kunci).
func awalan(r *http.Request, p string) map[string][]string {
	out := map[string][]string{}
	for k, v := range r.PostForm {
		if kode, ok := strings.CutPrefix(k, p); ok && len(v) > 0 {
			out[kode] = v
		}
	}
	return out
}

func indeks(r *http.Request) int {
	n, err := strconv.Atoi(r.PostFormValue("idx"))
	if err != nil {
		return -1
	}
	return n
}

func (h *Handler) aksi(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maksFormulir)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	aksi := r.PathValue("aksi")
	tab, ok := tabAksi[aksi]
	if !ok {
		http.NotFound(w, r)
		return
	}
	if x, ada := h.s.Get(r.PathValue("rid")); ada && x.TitikLayanan != "" && tab != "persalinan" {
		http.NotFound(w, r) // persalinan di Pustu: hanya aksi formulir persalinan
		return
	}
	d, ok := h.muat(w, r, tab)
	if !ok {
		return
	}
	ctx, id, unit, nama, oleh := r.Context(), d.R.ID, d.Unit.ID, h.nama(r), h.oleh(r)
	f := r.PostFormValue
	var err error
	switch aksi {
	case "persetujuan":
		err = h.s.Setujui(ctx, id, unit, f("penanggung"), f("hubungan"), r.PostForm["orientasi"], f("sentralisasi") == "1", nama, oleh)
	case "pernyataan":
		err = h.s.Nyatakan(ctx, id, unit, f("jenis"), f("isi"), f("penanggung"), f("hubungan"), nama, oleh)
	case "serah":
		err = h.s.SerahTerimakan(ctx, id, unit, SerahTerima{Ke: f("ke"), Situasi: f("s"), Latar: f("b"), Asesmen: f("a"), Rekomendasi: f("r")}, nama, oleh)
	case "pindah":
		err = h.s.PindahBed(ctx, id, unit, f("bed"), nama, oleh)
	case "dpjp":
		err = h.s.GantiDPJP(ctx, id, unit, f("dpjp"), nama, oleh)
	case "dpjp_tambah":
		err = h.s.TambahDPJP(ctx, id, unit, f("dpjp"), nama, oleh)
	case "asesmen":
		isi := map[string]string{}
		for k, v := range r.PostForm {
			if kode, ok := strings.CutPrefix(k, "a_"); ok && len(v) > 0 {
				isi[kode] = v[0]
			}
		}
		err = h.s.SimpanAsesmen(ctx, id, unit, isi, nama, oleh)
	case "penilaian":
		jawab := map[string]int{}
		for k, v := range r.PostForm {
			if kode, ok := strings.CutPrefix(k, "j_"); ok && len(v) > 0 {
				if n, e := strconv.Atoi(v[0]); e == nil {
					jawab[kode] = n
				}
			}
		}
		_, err = h.s.Nilai(ctx, id, unit, f("instr"), jawab, nama, oleh)
	case "observasi":
		_, err = h.s.Observasi(ctx, id, unit, IsianObservasi{RR: f("rr"), SpO2: f("spo2"), O2: f("o2"), O2Lpm: f("o2_lpm"), Sistolik: f("sistolik"),
			Diastolik: f("diastolik"), Nadi: f("nadi"), Suhu: f("suhu"), Kesadaran: f("kesadaran"), Nyeri: f("nyeri"), Intake: f("intake"), Output: f("output")}, nama, oleh)
	case "cppt":
		c := CPPT{Profesi: f("profesi"), Oleh: nama, OlehID: oleh.UserID, S: f("s"), O: f("o"), A: f("a"), P: f("p"), Instruksi: f("instruksi"), Jenis: f("jenis"), Pemberi: f("pemberi")}
		err = h.s.TambahCPPT(ctx, id, unit, c, oleh)
	case "verifikasi":
		if !d.BolehVerif {
			err = errBukanDokter
			break
		}
		var t *TTD
		if t, err = h.ttd(r); err == nil {
			if t == nil {
				t = &TTD{Nama: nama, Peran: oleh.Peran, Metode: "tanpa PIN"}
			}
			err = h.s.Verifikasi(ctx, id, unit, indeks(r), *t, oleh)
		}
	case "obat":
		err = h.s.TambahObat(ctx, id, unit, Obat{Nama: f("nama"), Dosis: f("dosis"), Rute: f("rute"), Frekuensi: f("frekuensi"), Oleh: nama}, oleh)
	case "minta_obat":
		if !d.BolehVerif {
			err = errBukanDokterObat
			break
		}
		var baris []IsianObat
		for n := 1; n <= MaksItemPermintaan; n++ {
			p := "o" + strconv.Itoa(n) + "_"
			baris = append(baris, IsianObat{Obat: f(p + "obat"), Dosis: f(p + "dosis"), Aturan: f(p + "aturan"), Jumlah: f(p + "jumlah")})
		}
		_, err = h.s.BuatPermintaanObat(ctx, id, unit, baris, f("catatan_obat"), nama, oleh.Peran, oleh)
	case "batal_obat":
		err = h.s.BatalkanPermintaanObat(ctx, id, unit, f("pid"), f("alasan"), nama, oleh)
	case "mar":
		err = h.s.CatatMAR(ctx, id, unit, indeks(r), f("kode"), f("catatan"), nama, oleh)
	case "henti":
		err = h.s.HentikanObat(ctx, id, unit, indeks(r), oleh)
	case "catatan":
		err = h.s.SimpanCatatan(ctx, id, unit, awalan(r, "c_"), oleh)
	case "partograf":
		err = h.s.TambahPartograf(ctx, id, unit, IsianPartograf{Waktu: f("waktu"), DJJ: f("djj"), Ketuban: f("ketuban"), Molase: f("molase"),
			Pembukaan: f("pembukaan"), Penurunan: f("penurunan"), Kontraksi: f("kontraksi"), Durasi: f("durasi"), Oksitosin: f("oksitosin"),
			Obat: f("obat"), Nadi: f("nadi"), Sistolik: f("sistolik"), Diastolik: f("diastolik"), Suhu: f("suhu"), Protein: f("protein"),
			Aseton: f("aseton"), Volume: f("volume")}, nama, oleh)
	case "kala4":
		err = h.s.TambahKalaIV(ctx, id, unit, IsianKalaIV{JamKe: f("jam_ke"), Waktu: f("waktu"), Sistolik: f("sistolik"), Diastolik: f("diastolik"),
			Nadi: f("nadi"), Suhu: f("suhu"), TFU: f("tfu"), Kontraksi: f("kontraksi"), KandungKemih: f("kandung_kemih"), Perdarahan: f("perdarahan")}, nama, oleh)
	case "bayi":
		err = h.s.TambahBayi(ctx, id, unit, IsianBayi{Lahir: f("lahir"), JK: f("jk"), Jenis: f("jenis"), AnakKe: f("anak_ke"), Gestasi: f("gestasi"),
			BB: f("bb"), PB: f("pb"), LK: f("lk"), Keadaan: f("keadaan")}, nama, oleh)
	case "bayi_isian":
		err = h.s.SimpanBayi(ctx, id, unit, indeks(r), awalan(r, "b_"), oleh)
	case "apgar":
		jawab := map[string]int{}
		for k, v := range awalan(r, "j_") {
			if n, e := strconv.Atoi(v[0]); e == nil {
				jawab[k] = n
			}
		}
		err = h.s.NilaiApgar(ctx, id, unit, indeks(r), f("menit"), jawab, oleh)
	case "skl":
		var t *TTD
		if t, err = h.ttd(r); err == nil {
			err = h.s.TerbitkanSKL(ctx, id, unit, indeks(r), t, oleh)
		}
	case "shk":
		pend := map[string]string{}
		for _, p := range PendukungSHK {
			pend[p.Kode] = f("p_" + p.Kode)
		}
		err = h.s.SimpanSHK(ctx, id, unit, indeks(r), IsianSHK{Diambil: f("diambil"), Lokasi: f("lokasi"), Urutan: f("urutan"), NoSpesimen: f("no_spesimen"),
			Lab: f("lab"), Status: f("status"), Hasil: f("hasil"), Pendukung: pend}, nama, oleh)
	case "nifas":
		err = h.s.TambahNifas(ctx, id, unit, IsianNifas{Waktu: f("waktu"), Ke: f("ke"), Sistolik: f("sistolik"), Diastolik: f("diastolik"), Nadi: f("nadi"),
			Suhu: f("suhu"), RR: f("rr"), Perdarahan: f("perdarahan"), Lokhia: f("lokhia"), Catatan: f("catatan"), Layanan: r.PostForm["layanan"], Isian: awalan(r, "n_")}, nama, oleh)
	case "pulang":
		var t *TTD
		if t, err = h.ttd(r); err == nil {
			kode := strings.FieldsFunc(f("dx"), func(c rune) bool { return c == ',' || c == ';' || c == ' ' })
			if !h.bolehDx(r) {
				kode = tambahKodeSensitif(kode, d.R.DxMasuk)
			}
			err = h.s.Pulangkan(ctx, id, unit, IsianPulang{Cara: f("cara"), Kondisi: f("kondisi"), Resume: f("resume"), Kontrol: f("kontrol"),
				DxKode: kode}, nama, t, oleh)
		}
	}
	if err != nil {
		d.Pesan = pesan(err)
		h.render(w, http.StatusUnprocessableEntity, "ranap_rawat", d)
		return
	}
	http.Redirect(w, r, "/rme/ranap/"+id+"?tab="+tab+"&ok=1", http.StatusSeeOther) // #nosec G710 -- ID dan tab dari daftar server
}

var errBukanDokter = errors.New("verifikasi instruksi lisan hanya oleh dokter (DPJP)")

var errBukanDokterObat = errors.New("permintaan obat hanya oleh dokter")

func pesan(err error) string {
	if errors.Is(err, auth.ErrPINKosong) {
		return "Isi PIN tanda tangan."
	}
	aman := []error{ErrTidakAda, ErrTerkunci, ErrBukanSPR, ErrSudahMasuk, ErrBedTerpakai, ErrBedTidakAda, ErrWajib, ErrPilihan, ErrTTV,
		ErrIndeks, ErrSudahVerif, ErrBukanLisan, ErrObatHenti, ErrPerluAPS, ErrDxPulang, ErrBukanRanap, ErrPasienTakAda, ErrBukanUnitAsal,
		ErrJawaban, errBukanDokter, errBukanDokterObat, ErrPermintaanKosong, ErrPermintaanTidak, ErrPermintaanSelesai, ErrPermintaanBanyak, ErrAngka, ErrWaktu, ErrBukanKebidanan, ErrKlaimSiap, ErrKlaimBelumPulang, ErrKlaimTarif, ErrKlaimBelumLengkap, ErrKlaimNilai, ErrBayi, ErrSKLTerbit, ErrSKLData, ErrBayiMati, ErrSHKWaktu, ErrNamaBayiDraf, ErrNIKKelahiran, ErrNomorTRX, ErrKosong, ErrBukanUGD, ErrUGDSelesai, ErrKategoriTriase, ErrKeluhan, auth.ErrPINBelumAda, auth.ErrPINSalah, auth.ErrPINDiblokir, rajal.ErrTanpaSesi}
	for _, a := range []error{ErrNIKKelahiran, ErrNomorTRX, ErrObatTidakDikenal, ErrObatKembar, ErrJumlahObat, ErrIsianObat} { // galat per kolom: sertakan nama isian
		if errors.Is(err, a) {
			return err.Error() + "."
		}
	}
	for _, a := range aman {
		if errors.Is(err, a) {
			m := a.Error()
			return strings.ToUpper(m[:1]) + m[1:] + "."
		}
	}
	log.Printf("rawat inap: %v", err)
	return "Catatan belum tersimpan karena gangguan. Coba lagi."
}
