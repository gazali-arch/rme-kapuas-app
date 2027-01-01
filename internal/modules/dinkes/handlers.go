// Package dinkes melayani ruang kerja A-Dinkes (PRD Workspace 6, AGENTS 7.1 dan 9.3) di alamat /dinkes.
// Tahap 1 hanya membaca: pantauan tutup buku 26 Puskesmas dan pantauan antrean sinkronisasi SATUSEHAT. Layar ini tidak
// memuat identitas pasien dan tidak mengubah data apa pun. Izin (IzinDinkes) diperiksa middleware auth menurut awalan
// /dinkes; hanya peran dinkes_bidang yang memegangnya.
package dinkes

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/integrations/kredensial"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/brankas"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pws"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/housekeeping"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/konfigurasi"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// Awalan adalah awalan alamat seluruh layar A-Dinkes. main.go memasangnya pada middleware auth.
const Awalan = "/dinkes"

// SumberTutup menyediakan status tutup buku satu Puskesmas pada satu periode (dipenuhi *laporan.Handler).
type SumberTutup interface {
	StatusPeriode(ctx context.Context, u loket.Unit, awal, now time.Time) laporan.Kunci
}

// SumberAntrean menyediakan jumlah pekerjaan antrean SATUSEHAT per status untuk satu Puskesmas (dipenuhi
// *satusehat.Store). Hanya jumlah; isi payload tidak pernah diminta.
type SumberAntrean interface {
	Ringkas(unit string) map[string]int
}

// Handler melayani layar A-Dinkes.
// SumberKredensial memberi status kredensial bridging per Puskesmas tanpa isi rahasia (AGENTS 14). A-Dinkes tidak
// membaca dan tidak mengubah isi kredensial; pengisian oleh Admin Puskesmas masing-masing.
type SumberKredensial interface {
	Status(unit string, now time.Time) []kredensial.Status
}

type Handler struct {
	cfg config.Config
	r   *web.Renderer
	lk  *loket.Store
	// Tutup dan Antrean boleh nil (uji unit): bagian terkait tampil kosong.
	Tutup   SumberTutup
	Antrean SumberAntrean
	// Kredensial nil: tabel status kredensial tidak ditampilkan.
	Kredensial SumberKredensial
	// PengirimTerpasang menyatakan apakah pengirim HTTP SATUSEHAT sudah dipasang (hanya untuk keterangan di layar).
	PengirimTerpasang func() bool
	// Sistem menyediakan catatan uji restore dan query lambat; Housekeeping menyediakan status pekerja latar (nil bila
	// database belum tersambung). Disk dan DiskPath dapat diganti untuk uji; bawaan membaca volume "/".
	// Konfig menyimpan konfigurasi berversi (nil: layar konfigurasi hanya menampilkan katalog jenis).
	Konfig *konfigurasi.Store
	// Jejak membaca jejak aksi peran dinkes_bidang untuk layar /dinkes/jejak (nil: layar menampilkan pesan tersambung belum).
	Jejak SumberJejak
	// Brankas menyimpan arsip administrasi (nil: layar brankas tidak tersedia).
	Brankas *brankas.Store
	// Pantauan menyediakan agregat W2 dan SPM per Puskesmas; Peta menyediakan bentuk 17 kecamatan (nil: tanpa peta).
	Pantauan PantauanLaporan
	// Buka menyimpan pembukaan sementara laporan terkunci oleh Admin A-Dinkes (nil: tanpa fitur buka kunci).
	Buka SumberPembukaan
	Peta *publicportal.Wilayah
	// Radar menghitung batch obat kedaluwarsa per Puskesmas (apotek.Store.RadarED); nil: kartu radar tidak tampil.
	Radar func(units []string, now time.Time) ([]apotek.RadarUnit, error)
	// PWSHitung menghitung ringkasan PWS desa untuk satu Puskesmas dan bulan (pws.Hitung); nil: tema PWS tanpa data.
	PWSHitung func(u loket.Unit, desa []loket.DesaOpsi, awal time.Time) pws.Hasil
	// Aturan adalah aturan peringatan SKDR (naik atau satu kasus) dari data/klinis/skdr-aturan.csv; kosong: hanya ambang tetap.
	Aturan       []AturanSKDR
	Sistem       SumberSistem
	Housekeeping func() housekeeping.StatusSnapshot
	Disk         func(path string) (DiskInfo, error)
	DiskPath     string
	// Memori dapat diganti untuk uji; bawaan membaca runtime.ReadMemStats. EntriStore mengembalikan jumlah entri per store.
	Memori     func() MemoriInfo
	EntriStore func() []EntriMemori
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, lk *loket.Store) *Handler {
	return &Handler{cfg: cfg, r: r, lk: lk}
}

// Routes mendaftarkan rute A-Dinkes.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+Awalan, h.beranda)
	mux.HandleFunc("GET "+Awalan+"/tutup-buku", h.tutupBuku)
	mux.HandleFunc("GET "+Awalan+"/sinkron", h.sinkron)
	mux.HandleFunc("POST "+Awalan+"/tutup-buku/buka", h.bukaKunci)
	mux.HandleFunc("POST "+Awalan+"/tutup-buku/tutup-kembali", h.tutupKembali)
	mux.HandleFunc("GET "+Awalan+"/peringatan", h.peringatanDini)
	mux.HandleFunc("GET "+Awalan+"/peta-desa", h.petaDesa)
	mux.HandleFunc("GET "+Awalan+"/brankas", h.brankasDaftar)
	mux.HandleFunc("POST "+Awalan+"/brankas", h.brankasUnggah)
	mux.HandleFunc("GET "+Awalan+"/brankas/{id}/unduh", h.brankasUnduh)
	mux.HandleFunc("POST "+Awalan+"/brankas/{id}/batal", h.brankasBatal)
	mux.HandleFunc("GET "+Awalan+"/konfigurasi", h.konfigurasi)
	mux.HandleFunc("POST "+Awalan+"/konfigurasi", h.konfigurasiUbah)
	mux.HandleFunc("GET "+Awalan+"/jejak", h.jejak)
	mux.HandleFunc("GET "+Awalan+"/sistem", h.sistem)
	mux.HandleFunc("POST "+Awalan+"/sistem/uji-restore", h.ujiRestore)
}

// render422 menampilkan halaman dengan status 422 (isian tidak sah).
func (h *Handler) render422(w http.ResponseWriter, nama string, p page) {
	if err := h.r.Render(w, http.StatusUnprocessableEntity, nama, "layout", p); err != nil {
		log.Printf("render %s: %v", nama, err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

type page struct {
	web.Base
	WS  *workspace.Workspace
	Tab string
	Now time.Time

	// Tutup buku.
	Bulan     string
	BulanNama string
	Pilihan   []PilihanBulan
	Tutup     []BarisTutup
	RingkasTb RingkasTutup
	// Sinkronisasi.
	Sinkron   []BarisSinkron
	Jumlah    BarisSinkron
	Pengirim  bool
	TotalUnit int
	Kred      []BarisKredensial

	// Kesehatan sistem.
	Pesan, Berhasil         string
	Temuan                  []Temuan
	Baik, Perhatian, Kritis int
	Disk                    *DiskInfo
	Uji                     []UjiRestore
	Lambat                  []QueryLambat
	HK                      housekeeping.StatusSnapshot
	DB                      bool
	AmbangLambat            float64
	Hari                    string
	Memori                  *MemoriInfo
	EntriStore              []EntriMemori

	// Jejak A-Dinkes.
	Jejak         []BarisJejak
	AksiFilter    string
	FilterDitolak bool

	// Konfigurasi berversi.
	Konf     *halamanKonfigurasi
	Brk      *halamanBrankas
	Dini     *halamanDini
	PetaDesa *halamanPetaDesa
	Radar    RingkasRadar

	// Buka kunci.
	AdminBuka bool

	// Hak ubah menurut bidang sesi (tampilan saja; pemeriksaan sebenarnya di handler POST).
	UbahKonf, UbahUji bool
	Pembukaan         []laporan.Pembukaan
}

func (h *Handler) base(r *http.Request, judul, tab string) page {
	p := page{
		Base: web.Base{Version: h.cfg.Version, Title: judul, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS},
		WS:   workspace.BySlug("dinkes"), Tab: tab, Now: h.lk.Now(), TotalUnit: len(h.lk.Units),
	}
	auth.IsiBase(r.Context(), &p.Base)
	p.UbahKonf, p.UbahUji = bidangBolehKonfigurasi(bidangSesi(r)), bidangBolehUjiRestore(bidangSesi(r))
	return p
}

func (h *Handler) render(w http.ResponseWriter, nama string, p page) {
	if err := h.r.Render(w, http.StatusOK, nama, "layout", p); err != nil {
		log.Printf("render %s: %v", nama, err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

// catat mencatat pembukaan layar ke jejak aktivitas dengan peran aktif (AGENTS 3.5).
// Target dipotong ke 200 rune karena dapat memuat input pengguna.
//
// FacilityID dikosongkan secara eksplisit (lingkup kabupaten): aksi /dinkes tidak membaca data satu Puskesmas, dan
// cookie rme-unit tidak boleh menentukan unit jejak. Aksi untuk satu unit memakai catatUnit.
func (h *Handler) catat(r *http.Request, aksi, target string) { h.catatUnit(r, "", aksi, target) }

// catatUnit mencatat jejak untuk satu Puskesmas (unitID, bukan cookie); unitID kosong berarti lingkup kabupaten.
func (h *Handler) catatUnit(r *http.Request, unitID, aksi, target string) {
	target = potongRune(target, MaksTargetAudit)
	oleh := auth.PelakuDari(r, "dinkes_bidang")
	oleh.FacilityID = unitID
	h.lk.Catat(oleh, aksi, target)
}

func (h *Handler) beranda(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "Beranda A-Dinkes", "beranda")
	awal := bulanDipilih("", p.Now)
	p.Bulan, p.BulanNama = awal.Format("2006-01"), namaPeriode(awal)
	p.Tutup, p.RingkasTb = h.susunTutup(r.Context(), awal, p.Now)
	p.Sinkron, p.Jumlah = h.susunSinkron()
	p.Pengirim = h.PengirimTerpasang != nil && h.PengirimTerpasang()
	_, p.Temuan = h.kumpulkan(r.Context())
	p.Baik, p.Perhatian, p.Kritis = Ringkasan(p.Temuan)
	p.Radar = h.susunRadar(p.Now)
	h.catat(r, "VIEW A-Dinkes beranda", "")
	h.render(w, "dinkes_beranda", p)
}

func (h *Handler) tutupBuku(w http.ResponseWriter, r *http.Request) {
	p := h.halamanTutup(r, bulanDipilih(r.URL.Query().Get("bulan"), h.lk.Now()))
	if r.URL.Query().Get("ok") != "" {
		p.Berhasil = "Perubahan kunci laporan tersimpan dan tercatat di jejak aktivitas."
	}
	h.catat(r, "VIEW A-Dinkes tutup buku", p.Bulan)
	h.render(w, "dinkes_tutupbuku", p)
}

func (h *Handler) sinkron(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "Sync Monitoring", "sinkron")
	p.Sinkron, p.Jumlah = h.susunSinkron()
	p.Pengirim = h.PengirimTerpasang != nil && h.PengirimTerpasang()
	p.Kred = h.susunKredensial(p.Now)
	h.catat(r, "VIEW A-Dinkes sinkronisasi", "")
	h.render(w, "dinkes_sinkron", p)
}

// BarisKredensial adalah status kredensial bridging satu Puskesmas, tanpa isi rahasia.
type BarisKredensial struct {
	Unit   loket.Unit
	Status []kredensial.Status
}

func (h *Handler) susunKredensial(now time.Time) []BarisKredensial {
	if h.Kredensial == nil {
		return nil
	}
	out := make([]BarisKredensial, 0, len(h.lk.Units))
	for _, u := range h.lk.Units {
		out = append(out, BarisKredensial{Unit: u, Status: h.Kredensial.Status(u.ID, now)})
	}
	return out
}

// BarisRadar adalah radar kedaluwarsa satu Puskesmas.
type BarisRadar struct {
	Unit loket.Unit
	apotek.RadarUnit
}

// RingkasRadar meringkas obat kedaluwarsa dan mendekati kedaluwarsa di seluruh Puskesmas. Hanya angka obat, tanpa data pasien.
type RingkasRadar struct {
	Ada                 bool
	Pesan               string
	UnitBerisiko        int // Puskesmas dengan batch sudah kedaluwarsa
	Kedaluwarsa, Kritis int
	Teratas             []BarisRadar
	TotalUnit           int
}

func (h *Handler) susunRadar(now time.Time) RingkasRadar {
	if h.Radar == nil {
		return RingkasRadar{}
	}
	ids := make([]string, 0, len(h.lk.Units))
	nama := map[string]loket.Unit{}
	for _, u := range h.lk.Units {
		ids = append(ids, u.ID)
		nama[u.ID] = u
	}
	hasil, err := h.Radar(ids, now)
	if err != nil {
		if errors.Is(err, apotek.ErrParameterLPLPO) {
			return RingkasRadar{Ada: true, Pesan: "Ambang kedaluwarsa belum berlaku untuk bulan ini (parameter LPLPO berversi)."}
		}
		log.Printf("dinkes: radar kedaluwarsa: %v", err)
		return RingkasRadar{Ada: true, Pesan: "Radar belum dapat dimuat."}
	}
	r := RingkasRadar{Ada: true, TotalUnit: len(hasil)}
	for _, x := range hasil { // sudah terurut: kedaluwarsa terbanyak dulu
		r.Kedaluwarsa += x.Kedaluwarsa
		r.Kritis += x.Kritis
		if x.Kedaluwarsa > 0 {
			r.UnitBerisiko++
		}
		if x.Kedaluwarsa+x.Kritis > 0 && len(r.Teratas) < 5 {
			r.Teratas = append(r.Teratas, BarisRadar{Unit: nama[x.Unit], RadarUnit: x})
		}
	}
	return r
}

// MaksTargetAudit adalah panjang maksimum (rune) target yang dicatat di jejak aktivitas.
const MaksTargetAudit = 200

// potongRune memotong teks ke n rune tanpa memutus karakter.
func potongRune(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// Bidang yang berwenang mengubah data sensitif. Bidang kosong (belum ditetapkan Tim IT) tidak berwenang atas apa pun.
// Konfigurasi memuat data perencanaan (rasio sasaran, CBR, ambang SKDR, target PWS); uji restore adalah bukti
// operasional sistem sehingga hanya Admin A-Dinkes.
func bidangBolehKonfigurasi(b string) bool { return b == BidangPerencanaan || b == BidangAdmin }
func bidangBolehUjiRestore(b string) bool  { return b == BidangAdmin }

// tolakBidang menjawab 403 dan mencatat DENIED (pola sama dengan buka kunci) bila bidang sesi tidak berwenang.
// Mengembalikan true bila permintaan ditolak.
func (h *Handler) tolakBidang(w http.ResponseWriter, r *http.Request, boleh func(string) bool, aksi, target, pesan string) bool {
	if boleh(bidangSesi(r)) {
		return false
	}
	h.catat(r, "DENIED "+aksi, target)
	http.Error(w, pesan, http.StatusForbidden)
	return true
}
