package rajal

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"mime"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/lansia"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

const (
	batasBadanSimpan = 1 << 20  // 1 MiB: batas badan kiriman simpan bagian
	batasIsianSimpan = 4000     // karakter per isian tunggal
	peranCadangan    = "dokter" // dipakai hanya bila tidak ada sesi (uji unit)
)

// Handler melayani layar Rawat Jalan pada ruang kerja RME Puskesmas.
type Handler struct {
	cfg config.Config
	r   *web.Renderer
	s   *Store
	// PIN memeriksa PIN tanda tangan saat pemeriksaan diselesaikan. nil: tanpa tanda tangan (uji unit).
	PIN PemeriksaPIN
	// Arsip membaca riwayat rekam medis lama dari database. nil: hanya kunjungan yang termuat di memori.
	Arsip ArsipRM
	// Lab membaca hasil laboratorium tervalidasi. nil: hasil lab tidak ditampilkan (uji unit).
	Lab PembacaLab
	// PoCT menyimpan hasil PoCT yang dikerjakan nakes Pustu. nil: kolom hasil PoCT tidak tampil (uji unit).
	PoCT PengisiPoCT

	// redamView mencegah entri audit VIEW sensitif yang sama dicatat berulang (lihat JendelaAuditView).
	redamView peredamAudit
}

// oleh mengembalikan pelaku aksi untuk jejak aktivitas: akun, peran aktif, dan Puskesmas.
func (h *Handler) oleh(r *http.Request) audit.Pelaku { return auth.PelakuDari(r, peranCadangan) }

// Funcs mengembalikan fungsi template khusus Rawat Jalan.
func Funcs() template.FuncMap {
	return template.FuncMap{"antibiotik": Antibiotik, "split": strings.Split, "askepPilih": PilihAskep,
		"list2": func(d any, k, l string) []any { return []any{d, k, l} }}
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, s *Store) *Handler {
	return &Handler{cfg: cfg, r: r, s: s}
}

// Routes mendaftarkan rute Rawat Jalan.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/poli", h.antrean)
	mux.HandleFunc("POST /rme/poli/{vid}/mulai", h.jaga(h.mulai))
	mux.HandleFunc("POST /rme/poli/{vid}/pemeriksa", h.jaga(h.jadiPemeriksa))
	mux.HandleFunc("GET /rme/poli/periksa/{vid}", h.jaga(h.periksa))
	mux.HandleFunc("POST /rme/poli/{vid}/simpan/{bagian}", h.jaga(h.simpan))
	mux.HandleFunc("POST /rme/poli/{vid}/poct", h.jaga(h.poctSimpan))
	mux.HandleFunc("GET /rme/poli/saran/icd", h.saranICD)
	mux.HandleFunc("GET /rme/poli/saran/obat", h.saranObat)
	mux.HandleFunc("POST /rme/poli/{vid}/dx", h.jaga(h.dxTambah))
	mux.HandleFunc("POST /rme/poli/{vid}/dx/{idx}/hapus", h.jaga(h.dxHapus))
	mux.HandleFunc("POST /rme/poli/{vid}/dx/{idx}/utama", h.jaga(h.dxUtama))
	mux.HandleFunc("POST /rme/poli/{vid}/dx/{idx}/kasus", h.jaga(h.dxKasus))
	mux.HandleFunc("POST /rme/poli/{vid}/resep", h.jaga(h.resepTambah))
	mux.HandleFunc("POST /rme/poli/{vid}/resep-racikan", h.jaga(h.resepRacikan))
	mux.HandleFunc("POST /rme/poli/{vid}/resep/{idx}/ubah", h.jaga(h.resepUbah))
	mux.HandleFunc("POST /rme/poli/{vid}/resep/{idx}/hapus", h.jaga(h.resepHapus))
	mux.HandleFunc("POST /rme/poli/{vid}/resep/{idx}/tebus", h.jaga(h.resepTebus))
	mux.HandleFunc("POST /rme/poli/{vid}/tindakan", h.jaga(h.tindakanTambah))
	mux.HandleFunc("POST /rme/poli/{vid}/tindakan/{idx}/hapus", h.jaga(h.tindakanHapus))
	mux.HandleFunc("POST /rme/poli/{vid}/template", h.jaga(h.template))
	mux.HandleFunc("POST /rme/poli/{vid}/selesai", h.jaga(h.selesai))
	mux.HandleFunc("POST /rme/poli/{vid}/addendum", h.addendumRute)
	mux.HandleFunc("POST /rme/poli/{vid}/alihkan", h.jaga(h.alihkan))
	mux.HandleFunc("GET /rme/poli/rm/{pid}", h.rekamMedis)
	mux.HandleFunc("GET /rme/poli/tb", h.daftarTB)
	// POST tiga segmen agar tidak bertabrakan dengan pola POST /rme/poli/{vid}/... (ID pasien di formulir).
	mux.HandleFunc("POST /rme/poli/rm-lintas", h.rekamMedisLintas)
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

func (h *Handler) base(r *http.Request, title string) pageBase {
	u := h.s.Lk.UnitByID(auth.UnitID(r))
	pb := pageBase{
		Base: web.Base{Version: h.cfg.Version, Title: title, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog, Unit: u, Units: h.s.Lk.Units, Now: h.s.Lk.Now(),
	}
	auth.IsiBase(r.Context(), &pb.Base)
	return pb
}

func (h *Handler) render(w http.ResponseWriter, status int, page, tmpl string, data any) {
	if err := h.r.Render(w, status, page, tmpl, data); err != nil {
		log.Printf("render %s: %v", page, err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func (h *Handler) kosong(w http.ResponseWriter, r *http.Request, status int, pesan string) {
	b := h.base(r, "Rawat Jalan")
	b.Pesan = pesan
	h.render(w, status, "rajal_kosong", "layout", b)
}

// ---------- Antrean poli ----------

type antreanPage struct {
	pageBase
	Poli   string
	Polis  []loket.Poli
	Baris  []loket.Baris
	Enc    map[string]bool   // ID kunjungan yang sudah punya diagnosis
	Lab    map[string]string // status lab per kunjungan: "tunggu", "siap", atau "kritis" (tanpa order: tidak ada)
	Jumlah map[string]int    // pasien aktif hari ini per kode poli
}

// StatusLab mengembalikan status laboratorium satu kunjungan untuk antrean dokter: "tunggu" (order belum divalidasi),
// "kritis" (tervalidasi dengan nilai kritis), "siap" (tervalidasi), atau "" (tanpa order lab).
func StatusLab(hasil []HasilLabRingkas, tunggu bool, adaOrder bool) string {
	switch {
	case !adaOrder:
		return ""
	case tunggu:
		return "tunggu"
	}
	for _, x := range hasil {
		if x.Kritis {
			return "kritis"
		}
	}
	return "siap"
}

// cookiePoli menyimpan poli terakhir yang dipilih di antrean (bukan data pasien).
const cookiePoli = "rme_poli"

func namaNakes(r *http.Request) string {
	if sess, ok := auth.FromContext(r.Context()); ok {
		return sess.Nama
	}
	return ""
}

// poliAwal memilih poli yang dibuka bila belum pernah dipilih: poli tempat nakes yang masuk punya pasien aktif hari ini
// (mis. perawat Layanan Sehat dan CKG langsung melihat antreannya), selain itu Poli Umum.
func poliAwal(hariIni []loket.Baris, nakes string) string {
	if nakes != "" {
		for _, b := range hariIni {
			if b.K.Nakes == nakes && b.K.Aktif() {
				return b.K.PoliKode
			}
		}
	}
	return "UMUM"
}

func (h *Handler) antrean(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Rawat Jalan")
	// UGD dan PONED berdiri sendiri di hub /rme/igd: bukan lagi pilihan poli Rawat Jalan.
	var polis []loket.Poli
	for _, p := range h.s.Lk.PoliUntuk(b.Unit) {
		if !p.HanyaRanap {
			polis = append(polis, p)
		}
	}
	sah := func(kode string) bool {
		p, ok := loket.PoliByKode(kode)
		return ok && !p.HanyaRanap
	}
	poli := r.URL.Query().Get("poli")
	if p, ok := loket.PoliByKode(poli); ok && p.HanyaRanap {
		http.Redirect(w, r, "/rme/igd?tab=ugd", http.StatusSeeOther)
		return
	}
	switch {
	case sah(poli):
		http.SetCookie(w, &http.Cookie{Name: cookiePoli, Value: poli, Path: "/rme/poli", HttpOnly: true, SameSite: http.SameSiteStrictMode, // #nosec G124 -- Secure mengikuti HTTPS, lihat auth.Aman
			Secure: auth.Aman(r), MaxAge: 12 * 3600})
	default:
		poli = poliAwal(h.s.Lk.HariIni(b.Unit, ""), namaNakes(r))
		if c, err := r.Cookie(cookiePoli); err == nil && sah(c.Value) {
			poli = c.Value
		}
	}
	d := antreanPage{pageBase: b, Poli: poli, Polis: polis, Baris: h.s.Lk.HariIni(b.Unit, poli), Enc: map[string]bool{},
		Lab: map[string]string{}, Jumlah: h.s.Lk.Ringkas(b.Unit)}
	for _, x := range d.Baris {
		e := h.s.Get(x.K.ID)
		if len(e.Dx) > 0 {
			d.Enc[x.K.ID] = true
		}
		if h.Lab != nil && len(e.Multi["lab"]) > 0 {
			hasil, _, tunggu := h.hasilLab(x.K.ID, e)
			d.Lab[x.K.ID] = StatusLab(hasil, tunggu, true)
		}
	}
	h.render(w, http.StatusOK, "rajal", "layout", d)
}

// muat mengambil kunjungan dan memastikan milik unit yang sedang dipilih dan berjenis Sakit.
func (h *Handler) muat(w http.ResponseWriter, r *http.Request) (loket.Baris, pageBase, bool) {
	b := h.base(r, "Pemeriksaan")
	vid := r.PathValue("vid")
	row, ok := h.s.Lk.KunjunganByID(vid)
	if !ok || h.s.Lk.UnitKunjungan(vid) != b.Unit.ID || !h.bolehKunjungan(r, row.K) {
		h.kosong(w, r, http.StatusNotFound, "Kunjungan tidak ditemukan pada unit ini.")
		return loket.Baris{}, b, false
	}
	return row, b, true
}

// jaga memastikan kunjungan {vid} milik Puskesmas yang sedang dipakai (dan, bagi nakes Pustu, di desa
// penugasannya) sebelum handler mengubah atau menampilkan isinya.
func (h *Handler) jaga(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := h.muat(w, r); !ok {
			return
		}
		next(w, r)
	}
}

// bolehKunjungan: peran nakes Pustu hanya membuka kunjungan di titik layanan desa penugasannya. Peran lain tidak
// dibatasi desa (Puskesmas induk membina seluruh jejaringnya).
func (h *Handler) bolehKunjungan(r *http.Request, k loket.Kunjungan) bool {
	sess, ok := auth.FromContext(r.Context())
	if !ok || !auth.Boleh(sess.Aktif.Peran, auth.IzinPustu) {
		return true
	}
	t, ada := h.s.Lk.TitikByID(k.TitikLayanan)
	return ada && sess.Aktif.Desa != "" && t.KodeDesa == sess.Aktif.Desa
}

func (h *Handler) mulai(w http.ResponseWriter, r *http.Request) {
	row, _, ok := h.muat(w, r)
	if !ok {
		return
	}
	// Pemeriksa ditetapkan lebih dulu: bila gagal, status kunjungan tidak berubah dan Mulai dapat diulang.
	if st := row.K.Status; st == "MENUNGGU" || st == "DIPANGGIL" || st == "DIPERIKSA" {
		if err := h.s.TetapkanPemeriksa(row.K.ID, h.oleh(r)); err != nil && !errors.Is(err, ErrTerkunci) {
			h.kosong(w, r, http.StatusInternalServerError, "Pemeriksa belum tercatat, coba lagi.")
			return
		}
	}
	if row.K.Status == "MENUNGGU" || row.K.Status == "DIPANGGIL" {
		if err := h.s.Lk.UbahStatus(row.K.ID, "DIPERIKSA", h.oleh(r)); err != nil {
			h.kosong(w, r, http.StatusConflict, err.Error())
			return
		}
	}
	http.Redirect(w, r, "/rme/poli/periksa/"+row.K.ID, http.StatusSeeOther)
}

// bisaJadiPemeriksa menyatakan sesi adalah dokter (IzinPeriksa), kunjungan sedang diperiksa, belum selesai, dan belum
// punya pemeriksa. Dipakai untuk menampilkan tombol dan menjaga handler jadiPemeriksa.
func (h *Handler) bisaJadiPemeriksa(r *http.Request, row loket.Baris, e Encounter) bool {
	sess, ok := auth.FromContext(r.Context())
	return ok && auth.Boleh(sess.Aktif.Peran, auth.IzinPeriksa) && sess.Aktif.Peran == peranPemeriksaHIV && sess.UserID != "" &&
		row.K.Status == "DIPERIKSA" && !e.Selesai && e.PemeriksaID == ""
}

// jadiPemeriksa: dokter menetapkan dirinya sebagai pemeriksa pada kunjungan yang sudah dimulai perawat. Hanya
// memanggil TetapkanPemeriksa (tercatat di audit "UPDATE pemeriksa"); tidak bisa merebut dari pemeriksa yang ada.
func (h *Handler) jadiPemeriksa(w http.ResponseWriter, r *http.Request) {
	row, _, ok := h.muat(w, r)
	if !ok {
		return
	}
	sess, ada := auth.FromContext(r.Context())
	if !ada || !auth.Boleh(sess.Aktif.Peran, auth.IzinPeriksa) || sess.Aktif.Peran != peranPemeriksaHIV || sess.UserID == "" {
		h.kosong(w, r, http.StatusForbidden, "Hanya dokter yang dapat menjadi pemeriksa kunjungan.")
		return
	}
	e := h.s.Get(row.K.ID)
	if row.K.Status != "DIPERIKSA" || e.Selesai {
		h.kosong(w, r, http.StatusConflict, "Pemeriksa hanya dapat ditetapkan pada kunjungan yang sedang diperiksa.")
		return
	}
	if e.PemeriksaID != "" && e.PemeriksaID != sess.UserID {
		h.kosong(w, r, http.StatusConflict, "Kunjungan ini sudah memiliki dokter pemeriksa.")
		return
	}
	if err := h.s.TetapkanPemeriksa(row.K.ID, h.oleh(r)); err != nil {
		h.kosong(w, r, http.StatusInternalServerError, "Pemeriksa belum tercatat, coba lagi.")
		return
	}
	// Balapan: dokter lain bisa menetapkan di antara pemeriksaan dan penulisan; nilai akhir yang menentukan.
	if h.s.Get(row.K.ID).PemeriksaID != sess.UserID {
		h.kosong(w, r, http.StatusConflict, "Kunjungan ini sudah memiliki dokter pemeriksa.")
		return
	}
	http.Redirect(w, r, "/rme/poli/periksa/"+row.K.ID, http.StatusSeeOther)
}

// ---------- Layar pemeriksaan ----------

// Rencana tindak lanjut khusus kunjungan Pustu.
const (
	RTLRujukPuskesmas     = "Rujuk ke Puskesmas"
	RTLPemantauanLanjutan = "Pemantauan lanjutan di Posyandu/kunjungan rumah"
)

// Opsi pilihan tetap pada formulir.
var (
	OpsiKesadaran = []string{"Compos mentis", "Apatis", "Delirium", "Somnolen", "Sopor", "Koma"}
	OpsiPsikologi = []string{"Tenang", "Cemas", "Takut", "Marah", "Sedih", "Ada kecenderungan menyakiti diri"}
	OpsiAlergi    = []string{"Tidak ada", "Obat", "Makanan", "Lingkungan"}
	OpsiPrognosis = []string{"Ad bonam (baik)", "Dubia ad bonam", "Dubia ad malam", "Ad malam (buruk)"}
	OpsiRTL       = []string{"Pulang dengan obat", "Kontrol kembali", "Rujuk ke FKRTL", "Rujuk ke rawat inap"}
	// OpsiRTLPustu: akhir kunjungan di Pustu (Pedoman Kerja Pustu 2024, alur hal. 38): pulang, rujuk ke Puskesmas,
	// atau pemantauan lanjutan di Posyandu/kunjungan rumah.
	OpsiRTLPustu = []string{"Pulang dengan obat", "Kontrol kembali", RTLRujukPuskesmas, RTLPemantauanLanjutan}
	OpsiCara     = []string{"Pulang", "Rujuk", "Atas permintaan sendiri", "Meninggal"}
	OpsiKondisi  = []string{"Stabil", "Membaik", "Tidak membaik", "Memburuk"}
	OpsiEdukasi  = []string{"Pola makan sehat", "Aktivitas fisik", "Berhenti merokok", "Pembatasan garam", "Kepatuhan minum obat", "Perawatan kaki",
		"Istirahat cukup", "Cuci tangan dan etika batuk", "Tanda bahaya dan kapan kembali", "Kontrol rutin"}
)

// Pilihan adalah satu pilihan kotak centang dengan status terpilih.
type Pilihan struct {
	Nilai, Label string
	On           bool
}

type periksaPage struct {
	pageBase
	B          loket.Baris
	E          Encounter
	F          map[string]string
	Err        map[string]string
	IMT        string
	Edukasi    []Pilihan
	Lab        []Pilihan
	Tindakan   []TindakanDef     // katalog tindakan untuk pilihan
	LabHasil   []HasilLabRingkas // hasil laboratorium tervalidasi
	DxTampil   []Dx              // diagnosis untuk tampilan: diagnosis HIV disamarkan bagi yang tak berhak (indeks sama dengan E.Dx)
	ResepSamar bool              // daftar obat disembunyikan: kunjungan memuat data HIV dan sesi tak berhak
	LabSamar   bool              // ada order lab sensitif yang tersimpan tetapi tidak ditampilkan (sesi tak berhak)
	// SyaratTerbatas: syarat Selesaikan menyangkut obat yang disembunyikan; teksnya netral dan tanpa tautan ke resep.
	SyaratTerbatas bool
	LabOleh        string             // analis yang memvalidasi
	LabTunggu      bool               // ada order lab yang hasilnya belum divalidasi
	PoCTIsi        []PoCTIsi          // kolom hasil PoCT yang harus diisi nakes Pustu
	MTBS           *halamanMTBS       // bagian MTBS pada layanan Balita sakit di Pustu
	Gigi           *halamanGigi       // rekam medis gigi dan odontogram pada Poli Gigi
	Konsil         []SistemKonsil     // pilihan penyakit menurut sistem tubuh (Konsil)
	Gizi           *halamanGizi       // asuhan gizi
	Askep          *halamanAskep      // asuhan keperawatan (contoh)
	TB             *halamanTB         // skrining dan pencatatan terduga TB atau kasus TB
	SMPK           *halamanSMPK       // Sertifikat Medis Penyebab Kematian bila cara keluar Meninggal
	GHPR           *halamanGHPR       // gigitan hewan penular rabies
	Anthrax        *halamanAnthrax    // antraks (zoonosis)
	Indera         *halamanIndera     // registrasi mata dan telinga
	Geriatri       *halamanGeriLanjut // skrining geriatri lanjutan (hanya lansia, atau bila sudah terisi)
	// KhususTertutup: ada bagian khusus yang tidak ditampilkan bagi pemakai ini; layar hanya memberi keterangan netral.
	KhususTertutup bool
	// BisaJadiPemeriksa: dokter yang belum menjadi pemeriksa melihat tombol "Saya dokter pemeriksa kunjungan ini".
	BisaJadiPemeriksa bool
	HIV               *halamanHIV // konseling dan tes HIV serta skrining IMS (data sensitif)
	Templates         []Template
	Warn              []Peringatan
	Syarat            []string // syarat wajib yang belum dipenuhi (mis. resep tanpa dosis atau jumlah)
	Kunci             bool
	PORISPA           bool
	// AlergiObat: catatan alergi obat pasien (kosong bila tidak ada). AlergiCocok: KFA resep -> kata alergi yang cocok.
	AlergiObat  string
	AlergiCocok map[string]string
	Stat        map[string]Stat    // ringkasan status tiap bagian
	Jump        []JumpItem         // pintasan ke bagian
	Dipakai     []Template         // template contoh yang sudah diterapkan
	Frasa       map[string][]Frasa // isian cepat per kolom
	Normal      map[string]string  // teks normal per temuan fisik

	AlergiOpsi, KesadaranOpsi, PsikoOpsi, PrognosisOpsi, RTLOpsi, CaraOpsi, KondisiOpsi []string
	RujukJenis, RujukPrioritas, RujukKelompok, RujukTransport                           []string // pilihan rujukan terstruktur (kode SATUSEHAT)
	RujukErr                                                                            map[string]string

	ObatPustu   []GrupObatPustu // daftar pelimpahan wewenang (kunjungan Pustu)
	Dilimpahkan map[string]bool // KFA resep yang termasuk daftar pelimpahan
	KetatPustu  map[string]bool // KFA resep yang termasuk obat ketat

	// RacikIsi: isian formulir resep racikan yang dikirim ulang saat ditolak (kunci formulir -> nilai), supaya tidak hilang.
	RacikIsi map[string]string

	NoRujukan string // nomor Surat Rujukan bila dapat diterbitkan
	PDF       string // hasil unduh Surat Rujukan: "tidak", "gagal", atau "syarat"

	Add addendumView // addendum pada pemeriksaan yang sudah selesai
}

func pilihan(daftar []string, terpilih []string) []Pilihan {
	out := make([]Pilihan, 0, len(daftar))
	for _, d := range daftar {
		out = append(out, Pilihan{Nilai: d, Label: d, On: contains(terpilih, d)})
	}
	return out
}

func (h *Handler) halaman(r *http.Request, row loket.Baris, b pageBase) periksaPage {
	e := h.s.Get(row.K.ID)
	d := periksaPage{pageBase: b, B: row, E: e, F: e.Fields, Err: Validasi(e.Fields), IMT: IMT(e.Fields), Templates: h.s.Cat.Templates, Kunci: e.Selesai}
	d.Tab = "periksa"
	d.Edukasi = pilihan(OpsiEdukasi, e.Multi["edukasi"])
	boleh := h.bolehHIVReq(r, row, e)
	bolehLab := boleh || h.bolehLabSensitifReq(r, row, e)
	for _, l := range h.s.Cat.Lab {
		if row.K.TitikLayanan != "" && !l.PoCT {
			continue // Pustu hanya mengerjakan pemeriksaan PoCT; selain itu spesimen dirujuk ke Puskesmas
		}
		if l.Sensitif && !bolehLab { // order sensitif tidak ditampilkan (tercentang atau tidak) bagi yang tak berhak
			if contains(e.Multi["lab"], l.Kode) {
				d.LabSamar = true
			}
			continue
		}
		label := l.Nama
		if l.LOINC != "" {
			label += " (LOINC " + l.LOINC + ")"
		}
		d.Lab = append(d.Lab, Pilihan{Nilai: l.Kode, Label: label, On: contains(e.Multi["lab"], l.Kode)})
	}
	d.LabHasil, d.LabOleh, d.LabTunggu = h.hasilLab(row.K.ID, e)
	if kel, ok := PakaiMTBS(row.K, UmurBulan(row.P, b.Now)); ok {
		d.MTBS = &halamanMTBS{Kelompok: kel, Domain: h.s.Cat.DomainKelompok(kel), Warna: WarnaMTBS, Pustu: row.K.TitikLayanan != ""}
	}
	if PakaiGigi(row.K) {
		d.Gigi = h.s.Cat.halamanGigi(e, UmurBulan(row.P, b.Now))
	}
	if !boleh { // hanya tampilan: data tersimpan tidak berubah
		d.LabHasil = SamarkanLabSensitif(d.LabHasil)
		d.DxTampil = SamarkanDxHIV(e.Dx)
		d.ResepSamar = KunjunganHIV(e)
	} else {
		d.DxTampil = e.Dx
	}
	d.TB = halamanTBDari(e, boleh)
	d.KhususTertutup = !boleh
	d.BisaJadiPemeriksa = h.bisaJadiPemeriksa(r, row, e)
	d.Konsil = h.s.Cat.Konsil
	d.Gizi = &halamanGizi{Bagian: h.s.Cat.Gizi, Aktif: GiziTerisi(e.Fields)}
	d.Askep = h.s.Cat.halamanAskep(e)
	d.SMPK = h.s.Cat.halamanSMPKDari(e, row.P, b.Now)
	if boleh {
		d.HIV = h.s.Cat.halamanHIVDari(e, row.P)
	}
	d.GHPR = h.s.Cat.halamanGHPRDari(e)
	d.Anthrax = h.s.Cat.halamanAnthraxDari(e)
	d.Indera = h.s.Cat.halamanInderaDari(e)
	if UmurTahun(row.P, b.Now) >= 60 || GeriLanjutTerisi(e) {
		d.Geriatri = h.s.Cat.halamanGeriLanjutDari(e, "/rme/poli/"+row.K.ID+"/simpan/"+BagianGeriLanjut, e.Selesai)
	}
	if row.K.TitikLayanan != "" && h.PoCT != nil && d.LabHasil == nil {
		sementara := h.PoCT.NilaiPoCT(row.K.ID)
		for _, k := range e.Multi["lab"] {
			if l, ok := h.s.Cat.LabByKode(k); ok && l.PoCT && (bolehLab || !l.Sensitif) {
				d.PoCTIsi = append(d.PoCTIsi, PoCTIsi{Def: l, Nilai: sementara[k]})
			}
		}
	}
	d.Tindakan = h.s.Cat.Tindakan
	d.PORISPA = ISPANonPneumonia(e.Dx)
	if !d.ResepSamar { // resep yang disembunyikan tidak disertai peringatan yang menyebut obat atau adanya resep
		d.AlergiObat, d.AlergiCocok = h.s.AlergiObatPasien(row.K.ID, e), map[string]string{}
		for _, r := range e.Resep {
			if k := KataAlergiCocok(d.AlergiObat, r.Nama); len(k) > 0 {
				d.AlergiCocok[r.Kfa] = strings.Join(k, ", ")
			}
		}
	}
	d.Stat = h.statusTampil(e, boleh, bolehLab, d.Err, d.PORISPA)
	if pen := d.Stat["penunjang"]; d.LabTunggu || d.LabHasil != nil {
		pen.Catatan = "Menunggu hasil lab"
		if d.LabHasil != nil {
			pen.Catatan = "Hasil lab tervalidasi"
		}
		d.Stat["penunjang"] = pen
	}
	for _, k := range urutanBagian {
		d.Jump = append(d.Jump, JumpItem{ID: k.id, Nama: k.nama, Kelas: d.Stat[k.id].Kelas, Teks: d.Stat[k.id].Teks})
	}
	d.Frasa, d.Normal = h.s.Cat.Frasa, h.s.Cat.Normal
	for _, k := range e.Templates {
		if t, ok := h.s.Cat.Template(k); ok {
			d.Dipakai = append(d.Dipakai, t)
		}
	}
	d.AlergiOpsi, d.KesadaranOpsi, d.PsikoOpsi = OpsiAlergi, OpsiKesadaran, OpsiPsikologi
	d.PrognosisOpsi, d.RTLOpsi, d.CaraOpsi, d.KondisiOpsi = OpsiPrognosis, OpsiRTL, OpsiCara, OpsiKondisi
	d.RujukJenis, d.RujukPrioritas = h.s.Cat.OpsiRujukan(FRujukJenis), h.s.Cat.OpsiRujukan(FRujukPrioritas)
	d.RujukKelompok, d.RujukTransport = h.s.Cat.OpsiRujukan(FRujukKelompok), h.s.Cat.OpsiRujukan(FRujukTransport)
	d.RujukErr = h.s.Cat.ValidasiRujukan(e.Fields)
	d.Add = h.viewAddendum(r, row, e, boleh)
	d.RacikIsi = isianRacikan(r)
	if row.K.TitikLayanan != "" {
		d.RTLOpsi = OpsiRTLPustu
		d.ObatPustu, d.Dilimpahkan, d.KetatPustu = h.s.Cat.KelompokObatPustu(), map[string]bool{}, map[string]bool{}
		for _, r := range e.Resep {
			if p, ok := h.s.Cat.PelimpahanPustu(r.Nama, r.Bentuk); ok {
				d.Dilimpahkan[r.Kfa], d.KetatPustu[r.Kfa] = true, p.Ketat
			}
		}
	}
	return d
}

func (h *Handler) periksa(w http.ResponseWriter, r *http.Request) {
	row, b, ok := h.muat(w, r)
	if !ok {
		return
	}
	if ModeSehat(row.K) {
		d := h.halamanSehat(row, b)
		h.catatAksesSensitifKunjungan(r, row.K.ID, d.E)
		h.render(w, http.StatusOK, "rajal_sehat", "layout", d)
		return
	}
	if ModeCKG(row.K) {
		d := h.halamanCKG(row, b)
		h.catatAksesSensitifKunjungan(r, row.K.ID, d.E)
		if v := r.URL.Query().Get("pdf"); v == "tidak" || v == "gagal" || v == "syarat" {
			d.PDF = v
		}
		h.render(w, http.StatusOK, "rajal_ckg", "layout", d)
		return
	}
	d := h.halaman(r, row, b)
	h.catatAksesSensitif(r, row.K.ID, d.E, d.LabHasil, d.HIV != nil)
	if d.E.BolehRujukan() {
		d.NoRujukan = NomorRujukan(b.Unit, row)
	}
	if v := r.URL.Query().Get("pdf"); v == "tidak" || v == "gagal" || v == "syarat" {
		d.PDF = v
	}
	h.render(w, http.StatusOK, "rajal_periksa", "layout", d)
}

// sehatPage adalah data layar Kunjungan Sehat.
type sehatPage struct {
	pageBase
	B       loket.Baris
	E       Encounter
	F       map[string]string
	Err     map[string]string
	IMT     string
	Kunci   bool
	Layanan []Pilihan
	Vaksin  []Vaksin
	KB      []string
	Syarat  []string // alasan belum boleh diselesaikan

	ButirANC, ButirNifas                                         []Pilihan
	KunjANC, KunjNifas, Presentasi, StatusT, Rekomendasi, KunjKB []string
	ButirNeonatal                                                []Pilihan
	KunjNeo                                                      []string
	NeoSaran                                                     string // saran KN menurut umur hari, kosong di luar 0–28 hari
	Lokhia                                                       []string
	K1Pustu                                                      bool               // ANC K1 dicatat di Pustu: pengingat rujuk dokter
	PTM                                                          *halamanPTM        // layanan PTM dewasa atau Lansia di Pustu
	Geriatri                                                     *halamanGeriLanjut // skrining geriatri lanjutan untuk lansia
	KR                                                           *halamanKR         // layanan Kunjungan rumah di Pustu
	PMT                                                          []HasilCKG         // penapisan sasaran PMT lokal ibu hamil (layanan ANC)
	InfoANC                                                      InfoANC            // HPL, IMT sebelum hamil, dan target kenaikan berat badan
	ANCOpsi                                                      ancOpsi
	NifasKIA, NeoKIA                                             blokKIA      // isian terstruktur nifas dan neonatus
	Tinjau                                                       []Peringatan // peringatan lunak; tidak menghalangi penyelesaian
	OpsiKIPI                                                     []string
	UBM                                                          *halamanUBM // layanan upaya berhenti merokok
	GejalaKIPI                                                   []Pilihan
}

// halamanKR adalah data bagian kunjungan rumah pada layar Kunjungan Sehat.
type halamanKR struct {
	Cat      KatalogKR
	Kelompok []Pilihan
	Kegiatan []Pilihan
	Bahaya   bool // hasil "menunjukkan tanda bahaya": pedoman meminta rujuk segera
}

// halamanPTM adalah data bagian skrining PTM dewasa dan lansia pada layar Kunjungan Sehat.
type halamanPTM struct {
	Lansia             bool
	Ukur, Catat        []SkriningPTM
	Opsi               []string
	Hasil              []HasilCKG
	PerluTD2, PerluGDS bool
	WajibGDS           bool
	Ins                *lansia.Instrumen
	Faktor             []FaktorRisikoPTM // riwayat dan faktor risiko PTM (Playbook SATUSEHAT Skrining PTM)
	Mata               []FaktorRisikoPTM // pemeriksaan mata dan telinga
	Pinhole            []HasilPinhole
	Geri               GeriatriCKG
	Err                map[string]string
}

func (h *Handler) halamanSehat(row loket.Baris, b pageBase) sehatPage {
	e := h.s.Get(row.K.ID)
	d := sehatPage{pageBase: b, B: row, E: e, F: e.Fields, IMT: IMT(e.Fields), Kunci: e.Selesai, Vaksin: h.s.Cat.Vaksin, KB: MetodeKB}
	d.Tab = "periksa"
	d.Err = h.s.Cat.ValidasiSehat(e.Fields, e.Multi["layanan"], b.Now)
	if len(e.Multi["layanan"]) == 0 {
		// Belum memilih layanan: belum perlu menampilkan galat isian wajib.
		d.Err = Validasi(e.Fields)
	}
	for _, l := range LayananSehat {
		l.On = contains(e.Multi["layanan"], l.Nilai)
		d.Layanan = append(d.Layanan, l)
	}
	for _, x := range h.s.Cat.ButirANC {
		d.ButirANC = append(d.ButirANC, Pilihan{Nilai: x.Kode, Label: x.Label, On: contains(e.Multi["anc_butir"], x.Kode)})
	}
	for _, x := range h.s.Cat.ButirNifas {
		d.ButirNifas = append(d.ButirNifas, Pilihan{Nilai: x.Kode, Label: x.Label, On: contains(e.Multi["nifas_butir"], x.Kode)})
	}
	d.KunjANC, d.KunjNifas, d.Presentasi, d.StatusT, d.Rekomendasi, d.KunjKB = KunjunganANC, KunjunganNifas, PresentasiJanin, StatusT, RekomendasiANC, KunjunganKB
	d.Lokhia = LokhiaNifas
	for _, x := range h.s.Cat.ButirNeonatal {
		d.ButirNeonatal = append(d.ButirNeonatal, Pilihan{Nilai: x.Kode, Label: x.Label, On: contains(e.Multi["neo_butir"], x.Kode)})
	}
	d.KunjNeo, d.NeoSaran = KunjunganNeonatal, SaranKN(UmurHari(row.P, b.Now))
	d.K1Pustu = RisikoK1Pustu(row.K, e.Fields)
	d.NifasKIA = h.s.Cat.susunBlokKIA(KIANifas, e.Fields, d.Err)
	d.NeoKIA = h.s.Cat.susunBlokKIA(KIANeonatus, e.Fields, d.Err)
	d.Tinjau = h.s.Cat.PeringatanKIA(e)
	d.Tinjau = append(d.Tinjau, h.s.Cat.PeringatanKIPI(e)...)
	d.Tinjau = append(d.Tinjau, h.s.Cat.PeringatanUBM(e)...)
	if contains(e.Multi["layanan"], SubLayananUBM) {
		d.UBM = &halamanUBM{Bagian: h.s.Cat.UBM.Bagian, F: e.Fields, Multi: e.Multi, Err: d.Err, Hasil: h.s.Cat.InterpretasiUBM(e.Fields)}
	}
	d.OpsiKIPI, d.GejalaKIPI = OpsiKIPI, h.s.Cat.pilihanKIPI(e.Multi[FKIPIGejala])
	if PTMAktif(row.K, e) {
		d.Tinjau = append(d.Tinjau, h.s.Cat.PeringatanFaktorPTM(e.Fields)...)
	}
	if contains(e.Multi["layanan"], "anc") {
		d.PMT = PenapisanPMTIbuHamil(e.Fields)
		d.InfoANC = h.s.Cat.InfoANCDari(e.Fields, b.Now)
		d.ANCOpsi = h.s.Cat.opsiANC()
	}
	if KRAktif(row.K, e) {
		k := &halamanKR{Cat: h.s.Cat.KR, Bahaya: e.Fields["kr_hasil"] == KRHasilTandaBahaya}
		for _, x := range k.Cat.Kelompok {
			k.Kelompok = append(k.Kelompok, Pilihan{Nilai: x.Kode, Label: x.Teks, On: contains(e.Multi["kr_kelompok"], x.Kode)})
		}
		for _, x := range k.Cat.Kegiatan {
			k.Kegiatan = append(k.Kegiatan, Pilihan{Nilai: x.Kode, Label: x.Teks, On: contains(e.Multi["kr_kegiatan"], x.Kode)})
		}
		d.KR = k
	}
	if PTMAktif(row.K, e) {
		umur := UmurTahun(row.P, b.Now)
		p := &halamanPTM{Lansia: umur >= 60, Opsi: OpsiPTM, Err: ValidasiCKG(e.Fields)}
		for k, v := range h.s.Cat.ValidasiFaktorPTM(e.Fields) {
			p.Err[k] = v
		}
		p.Faktor = h.s.Cat.PTMFaktor
		for k, v := range h.s.Cat.ValidasiMataTelinga(e.Fields) {
			p.Err[k] = v
		}
		p.Mata, p.Pinhole = h.s.Cat.PTMMata, h.s.Cat.InterpretasiPinhole(e.Fields)
		for _, x := range h.s.Cat.PTM {
			if x.Jenis == PTMUkur {
				p.Ukur = append(p.Ukur, x)
			} else {
				p.Catat = append(p.Catat, x)
			}
		}
		p.Hasil = h.s.Cat.HasilPTM(e.Fields, row.P.JK)
		_, _, p.PerluTD2, _ = TDDipakai(e.Fields)
		_, p.PerluGDS, _ = GDSDipakai(e.Fields)
		p.WajibGDS = h.s.Cat.perluGDS(e.Fields, row.P.JK, umur)
		if p.Lansia {
			p.Ins = h.s.Cat.Lansia
			p.Geri = h.s.Cat.Geriatri(e.Fields)
			d.Geriatri = h.s.Cat.halamanGeriLanjutDari(e, "/rme/poli/"+row.K.ID+"/simpan/"+BagianGeriLanjut, e.Selesai)
		}
		d.PTM = p
		for k, v := range p.Err {
			if d.Err[k] == "" {
				d.Err[k] = v
			}
		}
	}
	// Bagian geriatri lanjutan hanya dirender pada layanan PTM lansia. Tanpa bagian itu di halaman, peringatannya tetap
	// tampil tetapi tanpa tautan "Lihat", supaya tidak menaut ke anchor yang tidak ada.
	for _, w := range h.s.Cat.PeringatanGeriLanjut(e) {
		if d.Geriatri == nil {
			w.Bagian = ""
		}
		d.Tinjau = append(d.Tinjau, w)
	}
	return d
}

// autosaveResp adalah jawaban JSON untuk simpan otomatis dari JavaScript (header X-Autosave: 1).
type autosaveResp struct {
	OK    bool              `json:"ok"`
	Pesan string            `json:"pesan,omitempty"`
	Waktu string            `json:"waktu,omitempty"`
	Stat  map[string]Stat   `json:"stat,omitempty"`
	Err   map[string]string `json:"err,omitempty"`
}

func (h *Handler) tulisJSON(w http.ResponseWriter, status int, v autosaveResp) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("tulis json: %v", err)
	}
}

func (h *Handler) ulang(w http.ResponseWriter, r *http.Request, err error, anchor string) {
	row, b, ok := h.muat(w, r)
	if !ok {
		return
	}
	if r.Header.Get("X-Autosave") == "1" {
		if err != nil {
			status := http.StatusUnprocessableEntity
			if errors.Is(err, ErrTerkunci) {
				status = http.StatusConflict
			}
			var galat *GalatBagian
			var perIsian map[string]string
			if errors.As(err, &galat) {
				perIsian = galat.Err
			}
			h.tulisJSON(w, status, autosaveResp{Pesan: strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + ".", Err: perIsian})
			return
		}
		e := h.s.Get(row.K.ID)
		errs := Validasi(e.Fields)
		if !ModeSehat(row.K) && !ModeCKG(row.K) {
			for _, bag := range []string{"ghpr", "indera", "anthrax"} {
				for k, v := range h.s.Cat.GalatIsian(bag, e.Fields, e.Multi) {
					errs[k] = v
				}
			}
		}
		if ModeSehat(row.K) {
			errs = h.s.Cat.ValidasiSehat(e.Fields, e.Multi["layanan"], b.Now)
			if PTMAktif(row.K, e) {
				for k, v := range ValidasiCKG(e.Fields) {
					errs[k] = v
				}
				for k, v := range h.s.Cat.ValidasiFaktorPTM(e.Fields) {
					errs[k] = v
				}
				for k, v := range h.s.Cat.ValidasiMataTelinga(e.Fields) {
					errs[k] = v
				}
			}
		}
		if ModeCKG(row.K) {
			umur := UmurTahun(row.P, b.Now)
			switch {
			case ModeBalita(umur):
				errs = ValidasiBalita(e.Fields)
			case ModeSekolah(umur):
				errs = ValidasiSekolah(e.Fields)
			default:
				errs = ValidasiCKG(e.Fields)
			}
		}
		// Galat geriatri lanjutan (gl_) ditampilkan di bawah kolomnya, tetapi tidak dihitung pada lencana Fisik: bagian ini
		// punya tombol simpan dan tinjauan sendiri. (ghpr, indera, dan anthrax di atas memang ikut menentukan lencana.)
		statErrs := make(map[string]string, len(errs))
		for k, v := range errs {
			statErrs[k] = v
		}
		if !ModeCKG(row.K) {
			for k, v := range h.s.Cat.GalatIsian(BagianGeriLanjut, e.Fields, e.Multi) {
				errs[k] = v
			}
		}
		h.tulisJSON(w, http.StatusOK, autosaveResp{OK: true, Waktu: h.s.Lk.Now().Format("15.04"), Stat: h.statusTampil(e, h.bolehHIVReq(r, row, e), h.bolehLabSensitifReq(r, row, e), statErrs, ISPANonPneumonia(e.Dx)), Err: errs})
		return
	}
	if err != nil && ModeCKG(row.K) {
		d := h.halamanCKG(row, b)
		d.Pesan = strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + "."
		status := http.StatusUnprocessableEntity
		if errors.Is(err, ErrTerkunci) {
			status = http.StatusConflict
		}
		h.render(w, status, "rajal_ckg", "layout", d)
		return
	}
	if err != nil && ModeSehat(row.K) {
		d := h.halamanSehat(row, b)
		d.Pesan = strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + "."
		status := http.StatusUnprocessableEntity
		if errors.Is(err, ErrTerkunci) {
			status = http.StatusConflict
		}
		h.render(w, status, "rajal_sehat", "layout", d)
		return
	}
	if err != nil {
		d := h.halaman(r, row, b)
		var galat *GalatBagian
		if errors.As(err, &galat) {
			h.timpaIsian(&d, galat)
		}
		d.Pesan = strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + "."
		status := http.StatusUnprocessableEntity
		if errors.Is(err, ErrTerkunci) {
			status = http.StatusConflict
		}
		h.render(w, status, "rajal_periksa", "layout", d)
		return
	}
	http.Redirect(w, r, "/rme/poli/periksa/"+row.K.ID+"#"+jangkar(anchor), http.StatusSeeOther) // #nosec G710 -- jalur lokal; ID dari data, jangkar disaring
}

// jangkar menyaring nama bagian untuk fragmen URL: hanya huruf kecil, angka, dan garis bawah.
func jangkar(s string) string {
	for _, c := range s {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
			return ""
		}
	}
	return s
}

// tolakSimpan menjawab penolakan awal simpan bagian: JSON untuk simpan otomatis (JS membaca JSON), halaman biasa untuk
// tombol Simpan.
func (h *Handler) tolakSimpan(w http.ResponseWriter, r *http.Request, status int, pesan string) {
	if r.Header.Get("X-Autosave") == "1" {
		h.tulisJSON(w, status, autosaveResp{Pesan: pesan})
		return
	}
	h.kosong(w, r, status, pesan)
}

func (h *Handler) simpan(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("bagian") == "hiv" && !h.izinSimpanHIV(w, r) {
		return
	}
	// Hanya urlencoded yang dikenal (semua formulir bagian dan simpan otomatis memakainya). Jenis lain, termasuk JSON
	// dan multipart, membuat PostForm kosong dan akan mengosongkan bagian.
	if jenis, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || jenis != "application/x-www-form-urlencoded" {
		h.tolakSimpan(w, r, http.StatusUnsupportedMediaType, "Jenis isi formulir tidak didukung.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, batasBadanSimpan)
	if err := r.ParseForm(); err != nil {
		var terlalu *http.MaxBytesError
		if errors.As(err, &terlalu) {
			h.tolakSimpan(w, r, http.StatusRequestEntityTooLarge, "Kiriman terlalu besar, belum disimpan.")
			return
		}
		h.tolakSimpan(w, r, http.StatusBadRequest, "Formulir tidak dapat dibaca.")
		return
	}
	kunci := make([]string, 0, len(r.PostForm))
	for k := range r.PostForm {
		kunci = append(kunci, k)
	}
	sort.Strings(kunci)
	single := map[string]string{}
	for _, k := range kunci {
		v := r.PostForm[k]
		for _, nilai := range v {
			if utf8.RuneCountInString(nilai) > batasIsianSimpan && !h.s.Get(r.PathValue("vid")).Selesai {
				// Jangan membuang diam-diam: nilai lama akan tertimpa kosong tanpa pemberitahuan.
				nama := []rune(k)
				if len(nama) > 60 {
					nama = nama[:60]
				}
				h.ulang(w, r, fmt.Errorf("isian %q terlalu panjang (paling banyak %d karakter), belum disimpan", string(nama), batasIsianSimpan), r.PathValue("bagian"))
				return
			}
		}
		if len(v) > 0 {
			single[k] = v[0]
		}
	}
	nama := r.PathValue("bagian")
	// Pustu hanya mengerjakan pemeriksaan PoCT (Pedoman Kerja Pustu 2024 hlm. 346): order lab selain PoCT diabaikan.
	if row, ok := h.s.Lk.KunjunganByID(r.PathValue("vid")); ok && row.K.TitikLayanan != "" {
		var poct []string
		for _, k := range r.PostForm["lab"] {
			if l, ada := h.s.Cat.LabByKode(k); ada && l.PoCT {
				poct = append(poct, k)
			}
		}
		r.PostForm["lab"] = poct
	}
	// Pemeriksaan terkunci dijawab ErrTerkunci oleh Simpan, jadi pemeriksaan isian hanya untuk yang masih terbuka.
	if row, ok := h.s.Lk.KunjunganByID(r.PathValue("vid")); ok && !h.s.Get(row.K.ID).Selesai {
		var g *GalatBagian
		if r.Header.Get("X-Autosave") == "1" {
			g = TolakJenisKunjungan(row.K, nama) // simpan otomatis tetap menyimpan isian setengah jadi; galat tampil di bawah kolom
		} else {
			g = h.s.Cat.PeriksaSimpan(row.K, nama, single, r.PostForm)
		}
		if g != nil {
			h.ulang(w, r, g, nama)
			return
		}
	}
	// Bagi yang tidak berhak atas data HIV, isian status HIV di bagian TB tidak dikirim formulir dan, bila dikirim
	// juga, diabaikan: nilai tersimpan dipertahankan.
	var tahan []string
	if nama == "tb" {
		if row, ok := h.s.Lk.KunjunganByID(r.PathValue("vid")); !ok || !h.bolehHIVReq(r, row, h.s.Get(row.K.ID)) {
			tahan = isianTBHIV
		}
	}
	// Bagi yang tidak berhak, order lab sensitif tidak terlihat di formulir: yang sudah tersimpan dipertahankan dan
	// kode sensitif yang dikirim diabaikan.
	var tahanLab func(string) bool
	if nama == "penunjang" {
		if row, ok := h.s.Lk.KunjunganByID(r.PathValue("vid")); !ok || !h.bolehLabSensitifReq(r, row, h.s.Get(row.K.ID)) {
			tahanLab = h.labSensitif
		}
	}
	err := h.s.SimpanTahanLab(r.PathValue("vid"), nama, single, r.PostForm, h.oleh(r), tahan, tahanLab)
	h.ulang(w, r, err, nama)
}

// izinSimpanHIV memastikan sesi berhak menyimpan bagian HIV. Bila tidak, dijawab 403 (JSON untuk simpan otomatis) dan
// DENIED dicatat di audit tanpa isi. Nilai false berarti jawaban sudah ditulis.
func (h *Handler) izinSimpanHIV(w http.ResponseWriter, r *http.Request) bool {
	row, _, ok := h.muat(w, r)
	if !ok {
		return false
	}
	if h.bolehHIVReq(r, row, h.s.Get(row.K.ID)) {
		return true
	}
	h.tolakHIV(w, r, row, "simpan bagian HIV", "Bagian HIV hanya untuk dokter pemeriksa kunjungan ini atau petugas Poli TB.")
	return false
}

// tolakHIV menjawab 403 dengan pesan netral dan mencatat DENIED tanpa isi. Penolakan berulang diredam dengan jendela
// yang sama seperti VIEW (satu entri per pelaku, kunjungan, dan aksi).
func (h *Handler) tolakHIV(w http.ResponseWriter, r *http.Request, row loket.Baris, aksi, pesan string) {
	pelaku := h.oleh(r)
	id := pelaku.UserID
	if id == "" {
		id = pelaku.Username
	}
	if h.redamView.perlu("DENIED|" + id + "|" + row.K.ID + "|" + aksi) {
		h.s.Lk.Catat(pelaku, "DENIED "+aksi, row.K.ID)
	}
	h.tolakSimpan(w, r, http.StatusForbidden, pesan)
}

// labSensitif menyatakan kode lab bertanda sensitif di katalog.
func (h *Handler) labSensitif(kode string) bool {
	l, ok := h.s.Cat.LabByKode(kode)
	return ok && l.Sensitif
}

// statusTampil menyusun status bagian untuk tampilan. Bagi yang tak berhak atas data HIV, order lab sensitif tidak
// dihitung dan resep yang disembunyikan tidak disebut jumlah atau statusnya (netral "Terbatas").
func (h *Handler) statusTampil(e Encounter, boleh, bolehLab bool, errs map[string]string, porISPA bool) map[string]Stat {
	if boleh {
		return statusBagian(e, errs, porISPA)
	}
	v := e
	v.Multi = make(map[string][]string, len(e.Multi))
	for k, x := range e.Multi {
		v.Multi[k] = x
	}
	if !bolehLab {
		var lab []string
		for _, k := range e.Multi["lab"] {
			if !h.labSensitif(k) {
				lab = append(lab, k)
			}
		}
		v.Multi["lab"] = lab
	}
	samar := KunjunganHIV(e)
	if samar {
		v.Resep = nil
	}
	st := statusBagian(v, errs, porISPA && !samar)
	if samar {
		st["resep"] = Stat{Teks: "Terbatas", Kelas: "netral"}
	}
	return st
}

// halamanMTBS adalah data bagian MTBS pada layar pemeriksaan.
type halamanMTBS struct {
	Kelompok string // mtbm (0–<2 bulan) atau mtbs (2–59 bulan); kosong bila umur tidak diketahui
	Domain   []DomainMTBS
	Warna    []string
	Pustu    bool // dikerjakan di Pustu (rujuk ke Puskesmas) atau di Puskesmas (rujuk ke FKRTL)
}

// Muda menyatakan bayi muda (0–<2 bulan, bagan MTBM).
func (m halamanMTBS) Muda() bool { return m.Kelompok == KelompokMTBM }

// PoCTIsi adalah satu kolom hasil PoCT pada layar pemeriksaan Pustu.
type PoCTIsi struct {
	Def   LabDef
	Nilai string
}

// poctSimpan menyimpan hasil PoCT kunjungan Pustu. Setelah semua pemeriksaan yang diminta terisi, hasil tervalidasi atas
// nama pemeriksa dan terkunci.
func (h *Handler) poctSimpan(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.kosong(w, r, http.StatusBadRequest, "Formulir tidak dapat dibaca.")
		return
	}
	vid := r.PathValue("vid")
	row, ok := h.s.Lk.KunjunganByID(vid)
	if !ok || row.K.TitikLayanan == "" || h.PoCT == nil {
		http.NotFound(w, r)
		return
	}
	e := h.s.Get(vid)
	if e.Selesai {
		h.ulang(w, r, ErrTerkunci, "penunjang")
		return
	}
	nilai := map[string]string{}
	for _, k := range e.Multi["lab"] {
		nilai[k] = r.PostFormValue("poct_" + k)
	}
	nama := ""
	if sess, ada := auth.FromContext(r.Context()); ada {
		nama = sess.Nama
	}
	_, err := h.PoCT.IsiPoCT(r.Context(), row, h.s.Lk.UnitKunjungan(vid), nilai, nama, h.oleh(r))
	h.ulang(w, r, err, "penunjang")
}

// ---------- Saran (fragmen untuk kotak pencarian) ----------

type saranICD struct {
	VID   string
	Q     string
	Hasil []HasilICD
}

type saranObat struct {
	VID   string
	Q     string
	Hasil []obatSaran
	Pustu bool // kunjungan Pustu: tandai obat pelimpahan wewenang
}

type obatSaran struct {
	Obat
	Dilimpahkan bool
	Ketat       bool
	Kelompok    string
}

func (h *Handler) saranICD(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	h.render(w, http.StatusOK, "rajal_saran", "saran_icd", saranICD{VID: r.URL.Query().Get("v"), Q: q, Hasil: h.s.Cat.CariICD(q, 15)})
}

func (h *Handler) saranObat(w http.ResponseWriter, r *http.Request) {
	q, vid := r.URL.Query().Get("q"), r.URL.Query().Get("v")
	d := saranObat{VID: vid, Q: q}
	if row, ok := h.s.Lk.KunjunganByID(vid); ok && row.K.TitikLayanan != "" {
		d.Pustu = true
	}
	var luar []obatSaran
	for _, o := range h.s.Cat.CariObat(q, 12) {
		x := obatSaran{Obat: o}
		if p, ok := h.s.Cat.PelimpahanPustu(o.Nama, o.Bentuk); ok {
			x.Dilimpahkan, x.Ketat, x.Kelompok = true, p.Ketat, p.Kelompok
		}
		if d.Pustu && !x.Dilimpahkan {
			luar = append(luar, x)
			continue
		}
		d.Hasil = append(d.Hasil, x)
	}
	d.Hasil = append(d.Hasil, luar...) // di Pustu: obat pelimpahan lebih dulu
	h.render(w, http.StatusOK, "rajal_saran", "saran_obat", d)
}

// ---------- Diagnosis, resep, template ----------

func (h *Handler) dxTambah(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.kosong(w, r, http.StatusBadRequest, "Formulir tidak dapat dibaca.")
		return
	}
	kode, alias := r.PostFormValue("kode"), r.PostFormValue("alias")
	if no := r.PostFormValue("pilih"); no != "" {
		// Pilihan dari daftar Konsil menurut sistem tubuh: kode ICD-10 dan nama diambil dari katalog, bukan dari isian peramban.
		p, ok := h.s.Cat.PenyakitKonsilNomor(no)
		if !ok {
			h.kosong(w, r, http.StatusBadRequest, "Pilihan penyakit tidak dikenal.")
			return
		}
		kode, alias = p.ICD, p.Nama
	}
	if h.dxHIVTertutup(w, r, kode) {
		return
	}
	h.ulangDx(w, r, h.s.TambahDxJaga(r.PathValue("vid"), kode, alias, h.oleh(r), h.izinVid(r)), "tambah diagnosis HIV", pesanDxHIVTambah)
}

func idx(r *http.Request) int {
	n, err := strconv.Atoi(r.PathValue("idx"))
	if err != nil {
		return -1
	}
	return n
}

// pesanDxHIVUbah dan pesanDxHIVTambah netral: tidak menyebut kode dan sama untuk kode yang sudah ada maupun belum.
const (
	pesanDxHIVTambah = "Diagnosis ini hanya dapat dicatat oleh dokter pemeriksa atau petugas Poli TB."
	pesanDxHIVUbah   = "Diagnosis ini hanya dapat diubah oleh dokter pemeriksa atau petugas Poli TB."
)

// dxHIVTertutup menolak (403) penambahan diagnosis HIV oleh yang tak berhak. Penolakan dilakukan sebelum kode dicari di
// diagnosis yang ada, jadi jawabannya sama untuk kode yang sudah ada maupun belum. Nilai true berarti sudah dijawab.
func (h *Handler) dxHIVTertutup(w http.ResponseWriter, r *http.Request, kode string) bool {
	kode = strings.TrimSpace(kode)
	cek := []Dx{{Kode: kode}}
	if i, ok := h.s.Cat.ICD(kode); ok {
		cek = append(cek, Dx{Kode: i.Kode}) // kode baku dari katalog, bila penulisannya berbeda dari yang dikirim
	}
	if !DxHIV(cek) {
		return false
	}
	row, ok := h.s.Lk.KunjunganByID(r.PathValue("vid"))
	if !ok || h.bolehHIVReq(r, row, h.s.Get(row.K.ID)) {
		return false
	}
	h.tolakHIV(w, r, row, "tambah diagnosis HIV", pesanDxHIVTambah)
	return true
}

// dxIdxHIVTertutup menolak (403) hapus, utamakan, dan ubah kasus pada diagnosis HIV oleh yang tak berhak.
func (h *Handler) dxIdxHIVTertutup(w http.ResponseWriter, r *http.Request) bool {
	row, ok := h.s.Lk.KunjunganByID(r.PathValue("vid"))
	if !ok {
		return false
	}
	e := h.s.Get(row.K.ID)
	n := idx(r)
	if n < 0 || n >= len(e.Dx) || !DxHIV(e.Dx[n:n+1]) || h.bolehHIVReq(r, row, e) {
		return false
	}
	h.tolakHIV(w, r, row, "ubah diagnosis HIV", pesanDxHIVUbah)
	return true
}

func (h *Handler) dxHapus(w http.ResponseWriter, r *http.Request) {
	if h.dxIdxHIVTertutup(w, r) {
		return
	}
	h.ulangDx(w, r, h.s.HapusDxJaga(r.PathValue("vid"), idx(r), h.oleh(r), h.izinVid(r)), "ubah diagnosis HIV", pesanDxHIVUbah)
}

func (h *Handler) dxUtama(w http.ResponseWriter, r *http.Request) {
	if h.dxIdxHIVTertutup(w, r) {
		return
	}
	h.ulangDx(w, r, h.s.UtamakanDxJaga(r.PathValue("vid"), idx(r), h.oleh(r), h.izinVid(r)), "ubah diagnosis HIV", pesanDxHIVUbah)
}

// pesanResepHIV netral dan identik untuk tambah, ubah, dan hapus resep: tidak menyebut obat, HIV, atau jumlah baris.
const pesanResepHIV = "Resep kunjungan ini hanya dapat diubah oleh dokter pemeriksa atau petugas Poli TB."

// izinVid membentuk penjagaan HIV untuk kunjungan di jalur permintaan. Kunjungan tak dikenal: tanpa penjagaan (Store
// menjawab seperti biasa).
func (h *Handler) izinVid(r *http.Request) IzinHIV {
	row, ok := h.s.Lk.KunjunganByID(r.PathValue("vid"))
	if !ok {
		return nil
	}
	return h.izinHIVReq(r, row)
}

// ulangDx menjawab hasil perubahan diagnosis; penolakan penjagaan HIV (ErrHIVTertutup) menjadi 403 netral.
func (h *Handler) ulangDx(w http.ResponseWriter, r *http.Request, err error, aksi, pesan string) {
	h.ulangHIV(w, r, err, "diagnosis", aksi, pesan)
}

// ulangHIV seperti ulang, tetapi ErrHIVTertutup dijawab 403 dengan pesan netral dan audit DENIED teredam tanpa isi.
func (h *Handler) ulangHIV(w http.ResponseWriter, r *http.Request, err error, anchor, aksi, pesan string) {
	if errors.Is(err, ErrHIVTertutup) {
		if row, ok := h.s.Lk.KunjunganByID(r.PathValue("vid")); ok {
			h.tolakHIV(w, r, row, aksi, pesan)
			return
		}
	}
	h.ulang(w, r, err, anchor)
}

// resepTertutupAwal menolak (403) perubahan resep pada kunjungan HIV oleh yang tak berhak sebelum apa pun dinilai
// (duplikat, indeks), supaya jawabannya identik dan tidak membocorkan isi atau jumlah baris. Penjagaan yang sama juga
// dijalankan Store di bawah kunci penulisan. Nilai true berarti sudah dijawab.
func (h *Handler) resepTertutupAwal(w http.ResponseWriter, r *http.Request) bool {
	row, ok := h.s.Lk.KunjunganByID(r.PathValue("vid"))
	if !ok {
		return false
	}
	e := h.s.Get(row.K.ID)
	if !KunjunganHIV(e) || h.bolehHIVReq(r, row, e) {
		return false
	}
	h.tolakHIV(w, r, row, "ubah resep HIV", pesanResepHIV)
	return true
}

func (h *Handler) resepTambah(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.kosong(w, r, http.StatusBadRequest, "Formulir tidak dapat dibaca.")
		return
	}
	if h.resepTertutupAwal(w, r) {
		return
	}
	vid := r.PathValue("vid")
	izin := h.izinVid(r)
	if row, ok := h.s.Lk.KunjunganByID(vid); ok && row.K.TitikLayanan != "" {
		h.ulangHIV(w, r, h.s.TambahResepPustuJaga(vid, r.PostFormValue("kfa"), r.PostFormValue("lanjutan") == "ya", h.oleh(r), izin), "resep", "ubah resep HIV", pesanResepHIV)
		return
	}
	h.ulangHIV(w, r, h.s.TambahResepJaga(vid, r.PostFormValue("kfa"), h.oleh(r), izin), "resep", "ubah resep HIV", pesanResepHIV)
}

// resepRacikan menambah satu resep racikan. Formulir memuat enam baris bahan (b1_ sampai b6_); baris tanpa obat
// diabaikan. Racikan tidak tersedia di Pustu: obat Pustu dibatasi daftar pelimpahan wewenang.
func (h *Handler) resepRacikan(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.kosong(w, r, http.StatusBadRequest, "Formulir tidak dapat dibaca.")
		return
	}
	if h.resepTertutupAwal(w, r) {
		return
	}
	vid := r.PathValue("vid")
	if row, ok := h.s.Lk.KunjunganByID(vid); ok && row.K.TitikLayanan != "" {
		h.ulang(w, r, errors.New("resep racikan tidak tersedia di Pustu"), "resep")
		return
	}
	jml, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("racik_jumlah")))
	if err != nil {
		h.ulang(w, r, errors.New("jumlah satuan jadi racikan harus berupa angka"), "resep")
		return
	}
	m := MasukanRacikan{Jenis: r.PostFormValue("racik_jenis"), Bentuk: r.PostFormValue("racik_bentuk"), Jumlah: jml,
		Dosis: r.PostFormValue("racik_dosis"), Aturan: r.PostFormValue("racik_aturan")}
	for i := 1; i <= MaksBahanRacikan; i++ {
		p := "b" + strconv.Itoa(i) + "_"
		obat := strings.TrimSpace(r.PostFormValue(p + "obat"))
		if obat == "" {
			// Baris tanpa obat tetapi berisi angka atau centang: jangan dibuang diam-diam.
			for _, k := range []string{"dosis", "kuat", "jumlah"} {
				if strings.TrimSpace(r.PostFormValue(p+k)) != "" {
					h.ulang(w, r, fmt.Errorf("bahan %d: obat belum diisi, tetapi kolom lain pada baris ini terisi. Isi obatnya atau kosongkan barisnya", i), "resep")
					return
				}
			}
			if r.PostFormValue(p+"nar") == "ya" {
				h.ulang(w, r, fmt.Errorf("bahan %d: obat belum diisi, tetapi kotak narkotika dicentang. Isi obatnya atau kosongkan barisnya", i), "resep")
				return
			}
			continue
		}
		m.Bahan = append(m.Bahan, MasukanBahan{Obat: obat, Narkotika: r.PostFormValue(p+"nar") == "ya",
			DosisPerJadi: r.PostFormValue(p + "dosis"), SatuanDosis: r.PostFormValue(p + "satuand"),
			KekuatanSediaan: r.PostFormValue(p + "kuat"), SatuanKekuatan: r.PostFormValue(p + "satuan"), JumlahSediaan: r.PostFormValue(p + "jumlah")})
	}
	h.ulangHIV(w, r, h.s.TambahRacikanJaga(vid, m, h.oleh(r), h.izinVid(r)), "resep", "ubah resep HIV", pesanResepHIV)
}

func (h *Handler) resepUbah(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.kosong(w, r, http.StatusBadRequest, "Formulir tidak dapat dibaca.")
		return
	}
	if h.resepTertutupAwal(w, r) {
		return
	}
	n, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("jumlah")))
	if err != nil {
		h.ulang(w, r, errors.New("jumlah obat harus berupa angka"), "resep")
		return
	}
	h.ulangHIV(w, r, h.s.UbahResepJaga(r.PathValue("vid"), idx(r), r.PostFormValue("dosis"), r.PostFormValue("aturan"), n, h.oleh(r), h.izinVid(r)), "resep", "ubah resep HIV", pesanResepHIV)
}

func (h *Handler) resepHapus(w http.ResponseWriter, r *http.Request) {
	if h.resepTertutupAwal(w, r) {
		return
	}
	h.ulangHIV(w, r, h.s.HapusResepJaga(r.PathValue("vid"), idx(r), h.oleh(r), h.izinVid(r)), "resep", "ubah resep HIV", pesanResepHIV)
}

// resepTebus menandai atau membatalkan tanda "tebus di luar (stok kosong)" satu baris resep (nilai "ya" menandai).
func (h *Handler) resepTebus(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.kosong(w, r, http.StatusBadRequest, "Formulir tidak dapat dibaca.")
		return
	}
	if h.resepTertutupAwal(w, r) {
		return
	}
	h.ulangHIV(w, r, h.s.TebusLuarJaga(r.PathValue("vid"), idx(r), r.PostFormValue("tebus") == "ya", h.oleh(r), h.izinVid(r)), "resep", "ubah resep HIV", pesanResepHIV)
}

func (h *Handler) dxKasus(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.kosong(w, r, http.StatusBadRequest, "Formulir tidak dapat dibaca.")
		return
	}
	if h.dxIdxHIVTertutup(w, r) {
		return
	}
	h.ulangDx(w, r, h.s.UbahKasusDxJaga(r.PathValue("vid"), idx(r), r.PostFormValue("kasus"), h.oleh(r), h.izinVid(r)), "ubah diagnosis HIV", pesanDxHIVUbah)
}

func (h *Handler) tindakanTambah(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.kosong(w, r, http.StatusBadRequest, "Formulir tidak dapat dibaca.")
		return
	}
	n, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("qty")))
	if err != nil {
		h.ulang(w, r, errors.New("jumlah tindakan harus berupa angka"), "tatalaksana")
		return
	}
	h.ulang(w, r, h.s.TambahTindakan(r.PathValue("vid"), r.PostFormValue("kode"), n, h.oleh(r)), "tatalaksana")
}

func (h *Handler) tindakanHapus(w http.ResponseWriter, r *http.Request) {
	h.ulang(w, r, h.s.HapusTindakan(r.PathValue("vid"), idx(r), h.oleh(r)), "tatalaksana")
}

func (h *Handler) template(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.kosong(w, r, http.StatusBadRequest, "Formulir tidak dapat dibaca.")
		return
	}
	h.ulang(w, r, h.s.TerapkanTemplate(r.PathValue("vid"), r.PostFormValue("kode"), h.oleh(r)), "soap")
}

// ---------- Selesaikan (pengecekan kesiapan lunak) ----------

func (h *Handler) selesai(w http.ResponseWriter, r *http.Request) {
	row, b, ok := h.muat(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		h.kosong(w, r, http.StatusBadRequest, "Formulir tidak dapat dibaca.")
		return
	}
	e := h.s.Get(row.K.ID)
	if e.Selesai {
		h.ulang(w, r, ErrTerkunci, "")
		return
	}
	if ModeCKG(row.K) {
		umur := UmurTahun(row.P, b.Now)
		var syarat []string
		switch {
		case ModeBalita(umur):
			syarat = h.s.Cat.SyaratSelesaiBalita(e.Fields, UmurBulan(row.P, b.Now))
		case ModeSekolah(umur):
			syarat = h.s.Cat.SyaratSelesaiSekolah(e.Fields, row.P.JK, UmurBulan(row.P, b.Now))
		case umur >= 0 && umur < UsiaMinCKGDewasa:
			syarat = []string{"Paket CKG untuk umur ini belum tersedia di RME."}
		default:
			syarat = SyaratSelesaiCKG(e.Fields)
		}
		if umur >= 60 {
			g := h.s.Cat.Geriatri(e.Fields)
			if !g.SKILASLengkap {
				syarat = append(syarat, "Skrining geriatri SKILAS belum dijawab lengkap.")
			}
			if !g.AKSLengkap {
				syarat = append(syarat, "Skrining aktivitas sehari-hari (AKS) belum dinilai lengkap.")
			}
		}
		if len(syarat) > 0 {
			d := h.halamanCKG(row, b)
			d.Syarat = syarat
			h.render(w, http.StatusUnprocessableEntity, "rajal_ckg", "layout", d)
			return
		}
		ttd, err := h.tandaTangan(r, b.Unit.ID, row.P.ID)
		if err != nil {
			d := h.halamanCKG(row, b)
			d.Pesan = pesanTTD(err)
			h.render(w, http.StatusUnprocessableEntity, "rajal_ckg", "layout", d)
			return
		}
		if err := h.s.SelesaiTTD(row.K.ID, nil, h.oleh(r), ttd); err != nil {
			h.ulang(w, r, err, "")
			return
		}
		http.Redirect(w, r, "/rme/poli/periksa/"+row.K.ID, http.StatusSeeOther)
		return
	}
	if ModeSehat(row.K) {
		syarat := h.s.Cat.SyaratSelesaiSehat(e, b.Now)
		if PTMAktif(row.K, e) {
			// Layanan Pustu PTM dan Lansia tidak memakai pilihan sub-layanan. Di Puskesmas, skrining PTM dipilih sebagai
			// sub-layanan. Syaratnya pengukuran dasar dan, untuk lansia, skrining geriatri.
			if LayananPTMLansia(row.K) {
				syarat = removeStr(syarat, syaratPilihLayanan)
			}
			umur := UmurTahun(row.P, b.Now)
			if umur >= 0 && umur < UsiaMinCKGDewasa {
				syarat = append(syarat, "Skrining PTM untuk usia 18 tahun ke atas; pasien ini belum 18 tahun.")
			} else {
				syarat = append(syarat, h.s.Cat.SyaratSelesaiPTM(e.Fields, row.P.JK, umur)...)
			}
		}
		if KRAktif(row.K, e) {
			if LayananKunjunganRumah(row.K) {
				syarat = removeStr(syarat, syaratPilihLayanan)
			}
			syarat = append(syarat, h.s.Cat.SyaratSelesaiKR(e)...)
		}
		if contains(e.Multi["layanan"], "neonatal") {
			if hari := UmurHari(row.P, b.Now); hari > 28 {
				syarat = append(syarat, "Layanan neonatal hanya untuk bayi usia 0–28 hari; gunakan layanan bayi dan balita lain.")
			}
		}
		if len(syarat) > 0 {
			d := h.halamanSehat(row, b)
			d.Syarat = syarat
			h.render(w, http.StatusUnprocessableEntity, "rajal_sehat", "layout", d)
			return
		}
		ttd, err := h.tandaTangan(r, b.Unit.ID, row.P.ID)
		if err != nil {
			d := h.halamanSehat(row, b)
			d.Pesan = pesanTTD(err)
			h.render(w, http.StatusUnprocessableEntity, "rajal_sehat", "layout", d)
			return
		}
		if err := h.s.SelesaiTTD(row.K.ID, nil, h.oleh(r), ttd); err != nil {
			h.ulang(w, r, err, "")
			return
		}
		http.Redirect(w, r, "/rme/poli/periksa/"+row.K.ID, http.StatusSeeOther)
		return
	}
	if syarat := ResepBelumLengkap(e); len(syarat) > 0 {
		d := h.halaman(r, row, b)
		d.Syarat = syarat
		if d.ResepSamar { // obat disembunyikan: syarat tetap berlaku, tetapi tanpa nama obat dan tanpa tautan ke resep
			d.Syarat = []string{SyaratResepTerbatas}
			d.SyaratTerbatas = true
		}
		h.render(w, http.StatusUnprocessableEntity, "rajal_periksa", "layout", d)
		return
	}
	warn := Kesiapan(e, row.P, row.K.Penjamin)
	warn = append(warn, PeringatanAlergiObat(e.Resep, h.s.AlergiObatPasien(row.K.ID, e))...)
	if !h.bolehHIVReq(r, row, e) && KunjunganHIV(e) { // peringatan resep menyebut nama obat yang disembunyikan
		warn = slices.DeleteFunc(warn, func(p Peringatan) bool { return p.Bagian == "resep" })
	}
	if row.K.TitikLayanan != "" {
		warn = append(warn, h.s.Cat.PeringatanPustu(e)...)
	}
	if kel, ok := PakaiMTBS(row.K, UmurBulan(row.P, b.Now)); ok {
		warn = append(warn, h.s.Cat.PeringatanMTBS(e, kel, row.K.TitikLayanan != "")...)
	}
	if PakaiGigi(row.K) {
		warn = append(warn, h.s.Cat.PeringatanGigi(e)...)
	}
	warn = append(warn, PeringatanTBAkses(e, h.bolehHIVReq(r, row, e))...)
	warn = append(warn, h.s.Cat.PeringatanRujukan(e)...)
	warn = append(warn, h.s.Cat.PeringatanKIA(e)...)
	warn = append(warn, h.s.Cat.PeringatanGizi(e)...)
	warn = append(warn, h.s.Cat.PeringatanAskep(e)...)
	warn = append(warn, h.s.Cat.PeringatanSMPK(e, row.P, b.Now)...)
	if h.bolehHIVReq(r, row, e) {
		warn = append(warn, h.s.Cat.PeringatanHIV(e, row.P)...)
	}
	warn = append(warn, h.s.Cat.PeringatanGHPR(e)...)
	warn = append(warn, h.s.Cat.PeringatanAnthrax(e)...)
	warn = append(warn, h.s.Cat.PeringatanIndera(e)...)
	warn = append(warn, h.s.Cat.PeringatanGeriLanjut(e)...)
	if _, _, tunggu := h.hasilLab(row.K.ID, e); tunggu {
		warn = append(warn, Peringatan{"lab", "Order laboratorium belum ada hasil tervalidasi. Selesaikan sekarang bila hasil akan dibaca pada kunjungan kontrol.", "penunjang"})
	}
	if len(warn) > 0 && r.PostFormValue("tetap") != "1" {
		d := h.halaman(r, row, b)
		d.Warn = warn
		h.render(w, http.StatusOK, "rajal_periksa", "layout", d)
		return
	}
	var abai []string
	for _, p := range warn {
		abai = append(abai, p.Kode)
	}
	ttd, err := h.tandaTangan(r, b.Unit.ID, row.P.ID)
	if err != nil {
		d := h.halaman(r, row, b)
		d.Warn = warn
		d.Pesan = pesanTTD(err)
		h.render(w, http.StatusUnprocessableEntity, "rajal_periksa", "layout", d)
		return
	}
	if err := h.s.SelesaiTTD(row.K.ID, abai, h.oleh(r), ttd); err != nil {
		h.ulang(w, r, err, "")
		return
	}
	http.Redirect(w, r, "/rme/poli/periksa/"+row.K.ID, http.StatusSeeOther)
}

// Stat adalah ringkasan status satu bagian formulir untuk ditampilkan di samping judulnya.
type Stat struct {
	Teks, Kelas, Catatan string
}

// JumpItem adalah satu pintasan pada bilah bagian.
type JumpItem struct{ ID, Nama, Kelas, Teks string }

var urutanBagian = []struct{ id, nama string }{
	{"anamnesis", "Anamnesis"}, {"fisik", "Fisik"}, {"penunjang", "Penunjang"}, {"diagnosis", "Diagnosis"},
	{"soap", "SOAP"}, {"tatalaksana", "Tatalaksana"}, {"resep", "Resep"}, {"akhir", "Akhir"},
}

func statusBagian(e Encounter, errs map[string]string, porISPA bool) map[string]Stat {
	f := e.Fields
	st := map[string]Stat{}
	st["anamnesis"] = Stat{Teks: "Belum diisi", Kelas: "wait"}
	if f["keluhan_utama"] != "" {
		st["anamnesis"] = Stat{Teks: "Terisi", Kelas: "ok"}
	}
	ttv := f["td_sis"] != "" || f["suhu"] != "" || f["nadi"] != "" || f["napas"] != ""
	fisik := Stat{Teks: "Belum diisi", Kelas: "wait", Catatan: "Versi ringkas: 8 dari 26 bagian"}
	switch {
	case len(errs) > 0:
		fisik.Teks, fisik.Kelas = "Periksa isian", "warn"
	case ttv:
		fisik.Teks, fisik.Kelas = "Terisi", "ok"
	}
	st["fisik"] = fisik
	pen := Stat{Teks: "Opsional", Kelas: "netral"}
	if len(e.Multi["lab"]) > 0 || f["penunjang_ket"] != "" {
		pen.Teks, pen.Kelas = "Ada order", "ok"
	}
	st["penunjang"] = pen
	dx := Stat{Teks: "Belum diisi", Kelas: "wait"}
	if len(e.Dx) > 0 {
		dx = Stat{Teks: strconv.Itoa(len(e.Dx)) + " diagnosis", Kelas: "ok"}
	}
	st["diagnosis"] = dx
	st["soap"] = Stat{Teks: "Belum diisi", Kelas: "wait"}
	if f["soap_s"] != "" || f["soap_o"] != "" || f["soap_a"] != "" || f["soap_p"] != "" {
		st["soap"] = Stat{Teks: "Terisi", Kelas: "ok"}
	}
	tl := Stat{Teks: "Opsional", Kelas: "netral"}
	if len(e.Multi["edukasi"]) > 0 || f["tindakan"] != "" || len(e.Tindakan) > 0 {
		tl.Teks, tl.Kelas = "Terisi", "ok"
	}
	if len(e.Tindakan) > 0 {
		tl.Teks = strconv.Itoa(len(e.Tindakan)) + " tindakan"
	}
	st["tatalaksana"] = tl
	rs := Stat{Teks: "Opsional", Kelas: "netral"}
	if len(e.Resep) > 0 {
		rs = Stat{Teks: strconv.Itoa(len(e.Resep)) + " obat", Kelas: "ok"}
		for _, r := range e.Resep {
			if r.Dosis == "" || r.Jumlah == 0 {
				rs = Stat{Teks: "Dosis belum lengkap", Kelas: "warn"}
				break
			}
			if porISPA && Antibiotik(r.Nama) {
				rs = Stat{Teks: "Perlu ditinjau", Kelas: "warn"}
				break
			}
		}
	}
	st["resep"] = rs
	ak := Stat{Teks: "Belum diisi", Kelas: "wait"}
	if f["prognosis"] != "" && f["cara_keluar"] != "" {
		ak = Stat{Teks: "Terisi", Kelas: "ok"}
	}
	st["akhir"] = ak
	return st
}

// ckgPage adalah data layar Kunjungan CKG.
type ckgPage struct {
	pageBase
	PDF            string // hasil unduh Surat Keterangan Sehat: "tidak", "gagal", atau "syarat"
	BolehSKS       bool   // CKG ditandatangani dokter tanpa hasil tidak normal: Surat Keterangan Sehat dapat diunduh
	NoSKS          string // nomor Surat Keterangan Sehat
	B              loket.Baris
	E              Encounter
	F              map[string]string
	Err            map[string]string
	Kunci          bool
	Umur           int
	BukanPaket     bool // peserta bayi (<1 tahun)
	Lansia         bool
	Balita         bool // paket balita dan anak prasekolah (1–6 tahun)
	Sekolah        bool // paket anak usia sekolah dan remaja (7–17 tahun)
	JenjangSekolah string
	WajibHb        bool
	WajibGDS       bool
	Bulan          int // umur dalam bulan penuh; -1 bila tanggal lahir tidak diketahui
	ItemBalita     []ItemBalita
	ItemSekolah    []ItemSekolah
	Hasil          []HasilCKG
	Abnormal       bool
	PerluTD2       bool
	PerluGDS2      bool
	Fisik          []struct{ Kode, Nama, TindakLanjut string }
	Syarat         []string
	VersiAmbang    string
	Ins            *lansia.Instrumen
	Geri           GeriatriCKG
}

func (h *Handler) halamanCKG(row loket.Baris, b pageBase) ckgPage {
	e := h.s.Get(row.K.ID)
	d := ckgPage{pageBase: b, B: row, E: e, F: e.Fields, Err: ValidasiCKG(e.Fields), Kunci: e.Selesai, Fisik: pemeriksaanFisikCKG}
	d.Tab = "periksa"
	d.Umur = UmurTahun(row.P, b.Now)
	d.Balita = ModeBalita(d.Umur)
	d.Sekolah = ModeSekolah(d.Umur)
	d.BukanPaket = d.Umur >= 0 && d.Umur < UsiaMinCKGDewasa && !d.Balita && !d.Sekolah
	d.Lansia = d.Umur >= 60
	d.Hasil, d.Abnormal = h.hasilCKG(row, b.Now, e)
	d.BolehSKS = e.Selesai && e.TTD != nil && e.TTD.Peran == "dokter" && !d.Abnormal && !d.BukanPaket
	if d.BolehSKS {
		d.NoSKS = NomorSKS(b.Unit, row)
	}
	if d.Balita {
		d.Bulan = UmurBulan(row.P, b.Now)
		d.ItemBalita = h.s.Cat.ItemBalitaUmur(d.Umur)
		d.Err = ValidasiBalita(e.Fields)
	}
	if d.Sekolah {
		d.Bulan = UmurBulan(row.P, b.Now)
		d.JenjangSekolah = JenjangSekolah(d.Umur)
		d.ItemSekolah = h.s.Cat.ItemSekolahUntuk(d.Umur, row.P.JK)
		d.WajibHb = WajibHbSekolah(d.Umur, row.P.JK)
		d.WajibGDS = WajibGDSSekolah(d.Umur, e.Fields)
		d.Err = ValidasiSekolah(e.Fields)
	}
	if d.Lansia {
		d.Ins = h.s.Cat.Lansia
		d.Geri = h.s.Cat.Geriatri(e.Fields)
	}
	_, _, d.PerluTD2, _ = TDDipakai(e.Fields)
	_, d.PerluGDS2, _ = GDSDipakai(e.Fields)
	if d.Sekolah {
		d.VersiAmbang = h.s.Cat.VersiAmbangSekolah()
	} else if a := h.s.Cat.Ambang["imt"]; len(a) > 0 {
		d.VersiAmbang = a[0].Versi
	}
	return d
}

// alihkan mendaftarkan peserta CKG dengan hasil tidak normal ke Poli Umum (kunjungan Sakit) dalam satu klik.
func (h *Handler) alihkan(w http.ResponseWriter, r *http.Request) {
	row, b, ok := h.muat(w, r)
	if !ok {
		return
	}
	e := h.s.Get(row.K.ID)
	_, abn := h.hasilCKG(row, b.Now, e)
	if !ModeCKG(row.K) || !abn {
		h.kosong(w, r, http.StatusUnprocessableEntity, "Pengalihan ke dokter hanya untuk hasil CKG yang tidak normal.")
		return
	}
	if e.Fields["dialihkan_ke"] != "" {
		http.Redirect(w, r, "/rme/poli/periksa/"+row.K.ID, http.StatusSeeOther)
		return
	}
	poli, _ := loket.PoliByKode("UMUM")
	k, err := h.s.Lk.DaftarKunjungan(b.Unit, row.P.ID, poli.Kode, poli.Nakes[0], row.K.Penjamin, "Sakit", h.oleh(r))
	if err == nil {
		err = h.s.Simpan(row.K.ID, "ckg_alih", map[string]string{"dialihkan_ke": k.ID + " " + k.Nomor}, nil, h.oleh(r))
	}
	if err != nil {
		d := h.halamanCKG(row, b)
		d.Pesan = "Belum dapat dialihkan: " + err.Error() + "."
		h.render(w, http.StatusUnprocessableEntity, "rajal_ckg", "layout", d)
		return
	}
	http.Redirect(w, r, "/rme/poli/periksa/"+row.K.ID, http.StatusSeeOther)
}

// hasilCKG mengklasifikasikan isian CKG sesuai paket umur peserta dan menyatakan apakah ada hasil tidak normal.
func (h *Handler) hasilCKG(row loket.Baris, now time.Time, e Encounter) ([]HasilCKG, bool) {
	umur := UmurTahun(row.P, now)
	if ModeBalita(umur) {
		hs := h.s.Cat.KlasifikasiBalita(e.Fields, row.P.JK, UmurBulan(row.P, now))
		return hs, AdaAbnormal(hs)
	}
	if ModeSekolah(umur) {
		hs := h.s.Cat.KlasifikasiSekolah(e.Fields, row.P.JK, UmurBulan(row.P, now))
		return hs, AdaAbnormal(hs)
	}
	if umur >= 0 && umur < UsiaMinCKGDewasa {
		return nil, false
	}
	hs := h.s.Cat.KlasifikasiCKG(e.Fields, row.P.JK)
	abn := AdaAbnormal(hs)
	if umur >= 60 {
		abn = abn || h.s.Cat.Geriatri(e.Fields).Abnormal()
	}
	return hs, abn
}

// catatAksesSensitif mencatat satu entri audit VIEW bila layar pemeriksaan memuat bagian sensitif (HIV, TB, atau
// hasil lab tervalidasi yang sensitif). Target hanya menyebut kunjungan dan jenis bagian, tanpa isi atau nilai.
// Entri yang sama dari pelaku yang sama tidak dicatat ulang selama JendelaAuditView.
func (h *Handler) catatAksesSensitif(r *http.Request, vid string, e Encounter, hasil []HasilLabRingkas, hivTampil bool) {
	var jenis []string
	if hivTampil { // setiap pembukaan bagian HIV yang diizinkan dicatat, juga bila masih kosong
		jenis = append(jenis, "HIV")
	}
	if TBTerisiAkses(e.Fields, hivTampil) { // bagi yang tak berhak atas HIV, isian status HIV bukan penanda bagian TB
		jenis = append(jenis, "TB")
	}
	if AdaSensitifTampil(hasil) { // hasil yang disamarkan tidak ditampilkan, jadi tidak dicatat sebagai dibuka
		jenis = append(jenis, "lab sensitif")
	}
	if len(jenis) > 0 {
		pelaku := h.oleh(r)
		id := pelaku.UserID
		if id == "" {
			id = pelaku.Username
		}
		bagian := strings.Join(jenis, ", ")
		if !h.redamView.perlu(id + "|" + vid + "|" + bagian) {
			return
		}
		h.s.Lk.Catat(pelaku, "VIEW layar periksa", vid+" bagian sensitif: "+bagian)
	}
}

// catatAksesSensitifKunjungan mencatat audit VIEW untuk layar Kunjungan Sehat dan CKG dengan aturan yang sama
// seperti layar periksa biasa.
func (h *Handler) catatAksesSensitifKunjungan(r *http.Request, vid string, e Encounter) {
	// Layar Sehat dan CKG tidak memuat bagian HIV dan tidak menampilkan hasil lab, jadi tidak ada hasil sensitif tampil.
	h.catatAksesSensitif(r, vid, e, nil, false)
}

// hasilLab mengembalikan hasil laboratorium tervalidasi, nama analis, dan apakah ada order yang belum divalidasi.
func (h *Handler) hasilLab(vid string, e Encounter) ([]HasilLabRingkas, string, bool) {
	if h.Lab == nil || len(e.Multi["lab"]) == 0 {
		return nil, "", false
	}
	hasil, oleh, ok := h.Lab.HasilTervalidasi(vid)
	return hasil, oleh, !ok
}

// removeStr membuang semua kemunculan x dari xs.
func removeStr(xs []string, x string) []string {
	out := xs[:0:0]
	for _, v := range xs {
		if v != x {
			out = append(out, v)
		}
	}
	return out
}

// timpaIsian menampilkan isian yang ditolak (bukan data tersimpan) pada bagian terkait, lengkap dengan galat per
// kolom, supaya yang sudah diketik petugas tidak hilang.
func (h *Handler) timpaIsian(d *periksaPage, g *GalatBagian) {
	if g.Err == nil {
		return
	}
	e := d.E
	f := make(map[string]string, len(e.Fields)+len(g.Single))
	for k, v := range e.Fields {
		f[k] = v
	}
	for k, v := range g.Single {
		f[k] = v
	}
	m := make(map[string][]string, len(e.Multi)+len(g.Multi))
	for k, v := range e.Multi {
		m[k] = v
	}
	for k, v := range g.Multi {
		m[k] = v
	}
	e.Fields, e.Multi = f, m
	switch g.Bagian {
	case "ghpr":
		d.GHPR = h.s.Cat.halamanGHPRDari(e)
	case "indera":
		d.Indera = h.s.Cat.halamanInderaDari(e)
	case BagianGeriLanjut:
		d.Geriatri = h.s.Cat.halamanGeriLanjutDari(e, "/rme/poli/"+d.B.K.ID+"/simpan/"+BagianGeriLanjut, d.Kunci)
	case "anthrax":
		d.Anthrax = h.s.Cat.halamanAnthraxDari(e)
	}
}

// isianRacikan mengambil isian formulir racikan dari permintaan POST yang baru ditolak (kosong pada tampilan biasa).
func isianRacikan(r *http.Request) map[string]string {
	if r == nil || r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/resep-racikan") {
		return nil
	}
	out := map[string]string{}
	for k, v := range r.PostForm {
		if len(v) > 0 && (strings.HasPrefix(k, "racik_") || (len(k) > 3 && k[0] == 'b' && k[2] == '_')) && len(v[0]) <= 400 {
			out[k] = v[0]
		}
	}
	return out
}
