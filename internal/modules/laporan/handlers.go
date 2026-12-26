// Package laporan menampilkan laporan wajib Puskesmas dari mesin agregasi internal/reporting. Tahap 1: LB-1
// (Formulir 11, data kesakitan umum) bulanan, layar dan unduhan Excel. Hanya angka agregat tanpa identitas pasien.
package laporan

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pws"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
	"github.com/gazali-arch/rme-kapuas-app/internal/reporting"
	"github.com/xuri/excelize/v2"
)

// PeranLaporan adalah peran cadangan untuk jejak bila tidak ada sesi (uji unit).
const PeranLaporan = "kapus"

// Handler melayani layar laporan.
type Handler struct {
	// Audit adalah pencatat jejak yang dipakai gagal-tertutup untuk ekspor dan bacaan data per orang.
	// nil (uji unit) memakai Lk.Catat yang hanya menulis log bila gagal.
	Audit audit.Pencatat
	cfg   config.Config
	r     *web.Renderer
	rj    *rajal.Store
	// F11 adalah daftar baris Formulir 11 (Permenkes 31/2019) dari data/laporan/formulir-11.csv.
	F11 []reporting.DefF11
	// F13 adalah daftar penyakit Formulir 13 (gigi dan mulut) dari data/laporan/formulir-13.csv.
	F13 []reporting.DefF11
	// F10 adalah baris Formulir 10 (pelayanan Puskesmas) dari data/laporan/formulir-10.csv.
	F10 []BarisF10Def
	// F5 adalah kolom antigen Formulir 5 dari data/laporan/formulir-05.csv.
	F5 []KolomF5
	// Sasaran adalah tabel sasaran program per desa dan tahun (KMK 920/2025). nil: kolom sasaran kosong.
	Sasaran *Sasaran
	// PWS memberi sasaran tahunan desa untuk ringkasan PWS per desa. nil: kolom sasaran kosong.
	PWS pws.SasaranFn
	// Sarana adalah master UPKDK, Posyandu, dan sekolah per desa. nil: kolom dan baris dari master kosong.
	Sarana *Sarana
	// HitungLab menghitung pemeriksaan laboratorium tervalidasi per kelompok Formulir 10 (dipasok modul Lab).
	HitungLab func(vids []string) map[string]int
	// DataRanap mengembalikan rawat inap unit yang masuk sebelum sampai dan belum pulang atau pulang sejak dari
	// (dipasok modul Rawat Inap). nil: baris Formulir 10 bagian II bernilai 0.
	DataRanap func(unitID string, dari, sampai time.Time) []RanapF10
	// DataKelahiran mengembalikan bayi lahir hidup unit dengan waktu lahir dalam [dari, sampai) (dipasok modul Rawat
	// Inap). nil: Formulir 19 kosong.
	DataKelahiran func(unitID string, dari, sampai time.Time) []KelahiranF19
	// Isian menyimpan isian manual Puskesmas. nil: tanpa isian (baris isian kosong).
	Isian *StoreIsian
	// Tutup menyimpan tutup buku bulanan. nil: tanpa tutup buku (semua LIVE_DRAFT).
	Tutup *StoreTutup
	// Buka menyimpan pembukaan sementara laporan terkunci oleh Admin A-Dinkes (nil: tidak ada pembukaan).
	Buka *StorePembukaan
	// FormIsian adalah formulir yang seluruhnya diisi Puskesmas (Formulir 1, 2, 3, 4, 6, 7, 8, 9, 20).
	FormIsian []FormIsian
	// Katalog adalah daftar laporan per tema dari data/laporan/katalog.csv.
	Katalog []Tema
	// Stok dan Retribusi mengisi bagian dasbor dari modul Apotek dan Loket. nil: bagian itu "belum tersedia".
	Stok      RingkasStok
	Retribusi RingkasRetribusi
}

// New membuat Handler.
func New(cfg config.Config, r *web.Renderer, rj *rajal.Store) *Handler {
	return &Handler{cfg: cfg, r: r, rj: rj}
}

// Routes mendaftarkan rute laporan.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/dasbor", h.dasbor)
	mux.HandleFunc("GET /rme/laporan", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/rme/laporan/pmk", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /rme/laporan/pmk", h.daftar(BagianPMK, "Laporan PMK 31/2019"))
	mux.HandleFunc("GET /rme/laporan/klaster", h.daftar(BagianKlaster, "Laporan Klaster"))
	mux.HandleFunc("GET /rme/laporan/formulir-11", h.kesakitan(h.f11))
	mux.HandleFunc("GET /rme/laporan/formulir-11.xlsx", h.kesakitanXLSX(h.f11))
	mux.HandleFunc("GET /rme/laporan/formulir-13", h.kesakitan(h.f13))
	mux.HandleFunc("GET /rme/laporan/formulir-13.xlsx", h.kesakitanXLSX(h.f13))
	mux.HandleFunc("GET /rme/laporan/wilayah", h.wilayah)
	mux.HandleFunc("GET /rme/laporan/pws", h.pwsDesa)
	mux.HandleFunc("GET /rme/laporan/kunjungan-rumah", h.kunjunganRumah)
	mux.HandleFunc("GET /rme/laporan/sarana", h.sarana)
	for _, fi := range h.FormIsian { // rute formulir isian (PMK dan Laporan Klaster) dari daftar berversi
		f := strings.TrimPrefix(fi.Rute, "/rme/laporan/")
		mux.HandleFunc("GET /rme/laporan/"+f, func(w http.ResponseWriter, r *http.Request) { r.SetPathValue("form", f); h.formIsian(w, r) })
		mux.HandleFunc("POST /rme/laporan/"+f, func(w http.ResponseWriter, r *http.Request) { r.SetPathValue("form", f); h.simpanFormIsian(w, r) })
		mux.HandleFunc("GET /rme/laporan/"+f+".xlsx", func(w http.ResponseWriter, r *http.Request) { r.SetPathValue("form", f); h.formIsianXLSX(w, r) })
	}
	mux.HandleFunc("GET /rme/laporan/formulir-5", h.formulir5)
	mux.HandleFunc("GET /rme/laporan/formulir-5.xlsx", h.formulir5XLSX)
	mux.HandleFunc("GET /rme/laporan/formulir-15", h.formulir15)
	mux.HandleFunc("GET /rme/laporan/formulir-15.xlsx", h.formulir15XLSX)
	mux.HandleFunc("GET /rme/laporan/formulir-19", h.formulir19)
	mux.HandleFunc("GET /rme/laporan/formulir-19.xlsx", h.formulir19XLSX)
	mux.HandleFunc("POST /rme/laporan/sahkan", h.sahkan)
	mux.HandleFunc("GET /rme/laporan/formulir-10", h.formulir10)
	mux.HandleFunc("POST /rme/laporan/formulir-10/isian", h.isiF10)
	mux.HandleFunc("GET /rme/laporan/formulir-10.xlsx", h.formulir10XLSX)
	mux.HandleFunc("GET /rme/laporan/formulir-14", h.sepuluhBesar)
	mux.HandleFunc("GET /rme/laporan/formulir-14.xlsx", h.sepuluhBesarXLSX)
}

type pageBase struct {
	web.Base
	WS    *workspace.Workspace
	All   []*workspace.Workspace
	Unit  loket.Unit
	Units []loket.Unit
	Now   time.Time
	Pesan string
	Tab   string
}

func (h *Handler) base(r *http.Request, title string) pageBase {
	lk := h.rj.Lk
	pb := pageBase{
		Base: web.Base{Version: h.cfg.Version, Title: title, Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog, Unit: lk.UnitByID(auth.UnitID(r)), Units: lk.Units, Now: lk.Now(),
	}
	auth.IsiBase(r.Context(), &pb.Base)
	return pb
}

// olehUnit membentuk pelaku jejak dengan FacilityID = unit yang datanya dibaca handler (bukan cookie mentah),
// sehingga jejak Dinkes tanpa cookie rme-unit tetap menunjuk unit yang benar.
func (h *Handler) olehUnit(r *http.Request, unitID string) audit.Pelaku {
	p := auth.PelakuDari(r, PeranLaporan)
	p.FacilityID = unitID
	return p
}

// olehLingkup seperti olehUnit, tetapi untuk lingkup kabupaten ("kab") FacilityID dikosongkan: itu aksi tingkat
// kabupaten yang membaca semua unit, bukan milik satu unit tampilan. Lingkup lain tetap memakai unit tampilan.
func (h *Handler) olehLingkup(r *http.Request, unitID, kodeLingkup string) audit.Pelaku {
	p := h.olehUnit(r, unitID)
	if kodeLingkup == "kab" {
		p.FacilityID = ""
	}
	return p
}

var namaBulan = [...]string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

// JendelaBulan adalah jumlah bulan terakhir yang dapat dipilih. Data kunjungan di memori mencakup 90 hari.
const JendelaBulan = 3

// bulanLaporan membaca ?bulan=YYYY-MM; bawaan bulan lalu (laporan bulan yang sudah selesai).
func bulanLaporan(q string, now time.Time) time.Time {
	awalIni := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	if t, err := time.ParseInLocation("2006-01", q, loket.WIB); err == nil && !t.After(awalIni) && !t.Before(awalIni.AddDate(0, -(JendelaBulan-1), 0)) {
		return t
	}
	return awalIni.AddDate(0, -1, 0)
}

// FormKesakitan adalah satu formulir kesakitan per daftar penyakit (Formulir 11 dan 13).
type FormKesakitan struct {
	Kode, Judul, Rute, Berkas string // Kode "Formulir 11"; Rute "/rme/laporan/formulir-11"; Berkas "formulir-11"
	Daftar                    []reporting.DefF11
	Kelompok                  []string
	Opsi                      reporting.Opsi
	Gigi                      bool // hanya kunjungan Poli Gigi dengan diagnosis daftar Formulir 13 atau kategori K00–K14
}

// FormulirKesakitan mengembalikan definisi Formulir 11 dan 13 dari daftar berversi.
func FormulirKesakitan(f11, f13 []reporting.DefF11) (FormKesakitan, FormKesakitan) {
	return FormKesakitan{Kode: "Formulir 11", Judul: "Laporan Bulanan Kesakitan Umum", Rute: "/rme/laporan/formulir-11", Berkas: "formulir-11",
			Daftar: f11, Kelompok: reporting.KelompokUmur, Opsi: reporting.Opsi{Umur: reporting.IndeksUmur}},
		FormKesakitan{Kode: "Formulir 13", Judul: "Laporan Bulanan Kesakitan Gigi dan Mulut", Rute: "/rme/laporan/formulir-13", Berkas: "formulir-13",
			Daftar: f13, Kelompok: reporting.KelompokUmurGigi, Gigi: true,
			Opsi: reporting.Opsi{Umur: reporting.IndeksUmurGigi, Lainnya: func(kode string) bool { k := reporting.Kategori(kode); return k >= "K00" && k <= "K14" }}}
}

// Hitung menyusun Formulir 11 unit untuk satu bulan.
func (h *Handler) Hitung(u loket.Unit, awal time.Time) reporting.LB1 {
	return h.HitungForm(h.f11(), SatuUnit(u), awal)
}

func (h *Handler) f11() FormKesakitan { f, _ := FormulirKesakitan(h.F11, h.F13); return f }
func (h *Handler) f13() FormKesakitan { _, f := FormulirKesakitan(h.F11, h.F13); return f }

// HitungForm menyusun formulir kesakitan unit untuk satu bulan dari kunjungan yang pemeriksaannya sudah selesai.
// Kasus baru/lama mengikuti status yang dicatat pemeriksa pada diagnosis (Tabel 14 Lampiran Permenkes 31/2019).
// Formulir 13 hanya memuat kunjungan Poli Gigi (sumber data Tabel 13: Register Rawat Jalan Gigi dan Mulut) dengan
// diagnosis gigi dan mulut (daftar Formulir 13 atau kategori K00–K14).
func (h *Handler) HitungForm(f FormKesakitan, l Lingkup, awal time.Time) reporting.LB1 {
	var kasus []reporting.Kasus
	for _, b := range h.kunjungan(l, awal, awal.AddDate(0, 1, 0)) {
		if f.Gigi && b.K.PoliKode != "GIGI" {
			continue
		}
		e := h.rj.Get(b.K.ID)
		if !e.Selesai {
			continue
		}
		for _, d := range e.Dx {
			if f.Gigi && reporting.CariBaris(f.Daftar, d.Kode) < 0 && !f.Opsi.Lainnya(d.Kode) {
				continue
			}
			st := d.Kasus
			if st == "" { // data sebelum status kasus dicatat pemeriksa
				st = h.rj.KasusBawaan(b.K.ID, d.Kode)
			}
			kasus = append(kasus, reporting.Kasus{Pasien: b.P.ID, Kode: d.Kode, Lahir: b.P.TglLahir, JK: b.P.JK, Kunjungan: b.K.Daftar.In(loket.WIB), Lama: st == rajal.KasusLama})
		}
	}
	return reporting.HitungFormulir(kasus, f.Daftar, h.rj.Cat.NamaKategori, f.Opsi)
}

type lb1Page struct {
	pageBase
	Kunci     Kunci
	Addendum  int // selisih total kasus saat ini dengan snapshot resmi (Formulir 11)
	Lingkup   Lingkup
	Lingkups  []PilihanLingkup
	Kueri     string
	F         FormKesakitan
	L         reporting.LB1
	Tampil    []reporting.BarisLB1
	Grup      []KelompokLB1
	Kelompok  []string
	Bulan     string
	Periode   string
	Berjalan  bool
	Sembunyi  bool
	TotalBaru [2]int
	TotalLama [2]int
	Pilihan   []struct{ Nilai, Label string }
	Nav       NavBulan
	Resmi     *ResmiF11 // Formulir 11 dari snapshot tutup buku (bulan di luar jendela memori)
}

// kesakitan menampilkan formulir kesakitan (Formulir 11 atau 13).
func (h *Handler) kesakitan(pilih func() FormKesakitan) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f := pilih()
		b := h.base(r, f.Kode+" "+f.Judul)
		b.Tab = BagianPMK
		lk, lks := h.lingkup(r, b.Unit)
		p := h.pilihPeriode(r.URL.Query().Get("bulan"), b.Now, BawaanLalu, f.Kode == "Formulir 11", b.Unit, lk)
		awal := p.Awal
		d := lb1Page{pageBase: b, F: f, Kelompok: f.Kelompok, Bulan: awal.Format("2006-01"), Periode: periode(awal),
			Berjalan: awal.Month() == b.Now.Month() && awal.Year() == b.Now.Year(), Sembunyi: r.URL.Query().Get("sembunyi") == "1"}
		d.Lingkup, d.Lingkups = lk, lks
		d.Pilihan = h.pilihanBulanPeriode(b.Now, b.Unit, lk, p, f.Kode == "Formulir 11")
		d.Kueri = kueri(d.Bulan, d.Lingkup)
		d.Nav = navBulan(p, b.Now)
		switch p.Sumber {
		case SumberTiada:
			h.renderLB1(w, d)
			return
		case SumberSnapshot:
			rs := ResmiDariSnapshot(p.Kunci.Isi, f.Daftar)
			d.Resmi, d.Kunci = &rs, p.Kunci
			h.renderLB1(w, d)
			return
		}
		d.L = h.HitungForm(f, d.Lingkup, awal)
		d.Nav.DataDiBerjalan = h.dataDiBulanBerjalan(lk, awal, b.Now)
		if d.Lingkup.Kode == "" {
			d.Kunci = h.StatusPeriode(r.Context(), b.Unit, awal, b.Now)
			if d.Kunci.Status != StatusDraft && f.Kode == "Formulir 11" {
				d.Addendum = reporting.TotalKasus(d.L) - d.Kunci.Isi.KasusBaru - d.Kunci.Isi.KasusLama
			}
		}
		for _, x := range d.L.Baris {
			jb := x.JumlahBaru()
			d.TotalBaru[0], d.TotalBaru[1] = d.TotalBaru[0]+jb[0], d.TotalBaru[1]+jb[1]
			d.TotalLama[0], d.TotalLama[1] = d.TotalLama[0]+x.Lama[0], d.TotalLama[1]+x.Lama[1]
		}
		d.Tampil = d.L.Baris
		if d.Sembunyi {
			d.Tampil = tanpaNol(d.L.Baris)
		}
		d.Grup = SusunKelompokLB1(d.Tampil)
		h.renderLB1(w, d)
	}
}

func (h *Handler) renderLB1(w http.ResponseWriter, d lb1Page) {
	if err := h.r.Render(w, http.StatusOK, "laporan_lb1", "layout", d); err != nil {
		log.Printf("render laporan_lb1: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func periode(t time.Time) string { return namaBulan[t.Month()] + " " + strconv.Itoa(t.Year()) }

// aman mencegah injeksi rumus spreadsheet.
func aman(s string) string {
	// Awalan pemicu rumus: = + - @ serta tab, CR, dan LF. Hanya spasi ASCII di depan yang dilewati (agar " =1+1" tetap ditangani); spasi Unicode seperti NBSP tidak, karena
	// spreadsheet tidak menafsirkannya sebagai awal rumus.
	t := strings.TrimLeft(s, " ")
	if t != "" && strings.ContainsRune("=+-@\t\r\n", rune(t[0])) {
		return "'" + s
	}
	return s
}

// kesakitanXLSX mengunduh formulir kesakitan lengkap (semua baris daftar, termasuk nol). Dicatat EXPORT_DATA.
func (h *Handler) kesakitanXLSX(pilih func() FormKesakitan) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f := pilih()
		b := h.base(r, f.Kode)
		lk, _ := h.lingkup(r, b.Unit)
		p := h.pilihPeriode(r.URL.Query().Get("bulan"), b.Now, BawaanLalu, f.Kode == "Formulir 11", b.Unit, lk)
		if tolakUnduh(w, p) {
			return
		}
		awal := p.Awal
		data, err := BuatXLSXForm(f, lk.Label, periode(awal), awal.Month() == b.Now.Month() && awal.Year() == b.Now.Year(), h.HitungForm(f, lk, awal))
		if err != nil {
			log.Printf("%s xlsx: %v", f.Kode, err)
			http.Error(w, f.Kode+" belum dapat disusun. Coba lagi.", http.StatusInternalServerError)
			return
		}
		if !h.catatKeras(w, r, h.olehLingkup(r, b.Unit.ID, lk.Kode), "EXPORT_DATA "+f.Kode, b.Unit.ID+" "+awal.Format("2006-01")+" "+lk.Kode) {
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", `attachment; filename="`+f.Berkas+"-"+b.Unit.ID+"-"+awal.Format("2006-01")+`.xlsx"`)
		w.Header().Set("Cache-Control", "no-store")
		if _, err := w.Write(data); err != nil { // #nosec G705 -- arsip XLSX biner (Content-Type spreadsheetml, nosniff), bukan HTML
			log.Printf("tulis %s xlsx: %v", f.Kode, err)
		}
	}
}

// BuatXLSX menyusun workbook Formulir 11.
func BuatXLSX(unit, per string, berjalan bool, l reporting.LB1) ([]byte, error) {
	f, _ := FormulirKesakitan(nil, nil)
	return BuatXLSXForm(f, unit, per, berjalan, l)
}

// BuatXLSXForm menyusun workbook formulir kesakitan: baris sesuai daftar, kolom kasus baru per 10 kelompok umur,
// jumlah kasus baru L/P/JML dan kasus lama L/P/JML. Seluruh baris tetap ada walau nol (Zero Reporting).
func BuatXLSXForm(fk FormKesakitan, unit, per string, berjalan bool, l reporting.LB1) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	sheet := fk.Kode
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, fmt.Errorf("nama lembar: %w", err)
	}
	judul := fk.Kode + " " + fk.Judul + " · " + unit + " · " + per
	if berjalan {
		judul += " (sementara, bulan berjalan)"
	}
	if err := f.SetCellStr(sheet, "A1", aman(judul)); err != nil {
		return nil, fmt.Errorf("judul: %w", err)
	}
	ket := fmt.Sprintf("Blok Z00–Z99 tidak dihitung (%d diagnosis). Tanpa umur: %d. Tanpa jenis kelamin: %d.", l.BlokZ, l.TanpaUmur, l.TanpaJK)
	if err := f.SetCellStr(sheet, "A2", ket); err != nil {
		return nil, fmt.Errorf("keterangan: %w", err)
	}
	// Kolom mengikuti Formulir 11 Permenkes 31/2019: kasus baru per 10 kelompok umur (L+P), jumlah kasus baru L, P,
	// JML, lalu kasus lama L, P, JML.
	header := []string{"No.", "Jenis penyakit", "ICD 10"}
	for _, k := range fk.Kelompok {
		header = append(header, "Baru "+k)
	}
	header = append(header, "Baru L", "Baru P", "Baru JML", "Lama L", "Lama P", "Lama JML")
	tulis := func(row, col int, v any) error {
		cell, err := excelize.CoordinatesToCellName(col, row)
		if err != nil {
			return fmt.Errorf("alamat sel: %w", err)
		}
		switch x := v.(type) {
		case int:
			err = f.SetCellInt(sheet, cell, int64(x))
		case string:
			err = f.SetCellStr(sheet, cell, aman(x))
		}
		if err != nil {
			return fmt.Errorf("tulis sel %s: %w", cell, err)
		}
		return nil
	}
	for i, hd := range header {
		if err := tulis(3, i+1, hd); err != nil {
			return nil, err
		}
	}
	gaya, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return nil, fmt.Errorf("gaya header: %w", err)
	}
	akhir, err := excelize.CoordinatesToCellName(len(header), 3)
	if err != nil {
		return nil, fmt.Errorf("alamat header: %w", err)
	}
	if err := f.SetCellStyle(sheet, "A3", akhir, gaya); err != nil {
		return nil, fmt.Errorf("atur gaya header: %w", err)
	}
	if err := f.SetColWidth(sheet, "B", "B", 48); err != nil {
		return nil, fmt.Errorf("lebar kolom: %w", err)
	}
	if err := f.SetPanes(sheet, &excelize.Panes{Freeze: true, XSplit: 3, YSplit: 3, TopLeftCell: "D4", ActivePane: "bottomRight"}); err != nil {
		return nil, fmt.Errorf("bekukan header: %w", err)
	}
	tot := make([]int, len(header)-3)
	row := 4
	for _, x := range l.Baris {
		no := x.No
		if x.Jenis == "sub" {
			no = ""
		}
		nama := x.Nama
		if x.Jenis == "sub" {
			nama = x.No + ". " + x.Nama
		}
		nilai := []any{no, nama, x.Kode}
		if x.Berkode() {
			for u := range fk.Kelompok {
				nilai = append(nilai, x.BaruUmur(u))
			}
			jb := x.JumlahBaru()
			nilai = append(nilai, jb[0], jb[1], jb[0]+jb[1], x.Lama[0], x.Lama[1], x.Lama[0]+x.Lama[1])
		}
		for c, v := range nilai {
			if err := tulis(row, c+1, v); err != nil {
				return nil, err
			}
			if n, ok := v.(int); ok && c >= 3 && c-3 < len(tot) {
				tot[c-3] += n
			}
		}
		row++
	}
	if err := tulis(row, 2, "JUMLAH"); err != nil {
		return nil, err
	}
	for c, n := range tot {
		if err := tulis(row, c+4, n); err != nil {
			return nil, err
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("tulis workbook: %w", err)
	}
	return buf.Bytes(), nil
}

// BarisPeringkat adalah satu baris Formulir 14.
type BarisPeringkat struct {
	reporting.BarisLB1
	Peringkat int
	Baru      int
	Persen    int // persepuluhan persen dari seluruh kasus (blok Z tidak dihitung)
}

type sepuluhPage struct {
	pageBase
	Lingkup  Lingkup
	Lingkups []PilihanLingkup
	Kueri    string
	Baris    []BarisPeringkat
	Total    int
	BlokZ    int
	Bulan    string
	Periode  string
	Berjalan bool
	Pilihan  []struct{ Nilai, Label string }
	Nav      NavBulan
}

func (h *Handler) peringkat(lk Lingkup, awal time.Time) ([]BarisPeringkat, reporting.LB1) {
	l := h.HitungForm(h.f11(), lk, awal)
	total := reporting.TotalKasus(l)
	var out []BarisPeringkat
	for i, b := range reporting.SepuluhBesar(l, 10) {
		jb := b.JumlahBaru()
		out = append(out, BarisPeringkat{BarisLB1: b, Peringkat: i + 1, Baru: jb[0] + jb[1], Persen: reporting.Persepuluhan(b.Total, total)})
	}
	return out, l
}

// pilihanBulan menyusun JendelaBulan bulan terakhir. Bulan berjalan diberi label "sementara" dan bulan lalu diberi
// label "bulan lalu" agar petugas tahu mana angka final dan mana yang masih bergerak.
func (h *Handler) pilihanBulan(now time.Time) []PilihanBulan {
	awalIni := awalBulanIni(now)
	var out []PilihanBulan
	for i := 0; i < JendelaBulan; i++ {
		t := awalIni.AddDate(0, -i, 0)
		out = append(out, PilihanBulan{t.Format("2006-01"), labelBulan(t, now)})
	}
	return out
}

// sepuluhBesar menampilkan Formulir 14 (10 penyakit terbanyak). Hanya peringkat kasus aktif (tanpa baris nol).
func (h *Handler) sepuluhBesar(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Formulir 14 Laporan Bulanan Kesakitan Terbanyak")
	b.Tab = BagianPMK
	lk, lks := h.lingkup(r, b.Unit)
	p := h.pilihPeriode(r.URL.Query().Get("bulan"), b.Now, BawaanLalu, false, b.Unit, lk)
	awal := p.Awal
	d := sepuluhPage{pageBase: b, Bulan: awal.Format("2006-01"), Periode: periode(awal), Pilihan: h.pilihanBulanPeriode(b.Now, b.Unit, lk, p, false),
		Berjalan: awal.Month() == b.Now.Month() && awal.Year() == b.Now.Year()}
	d.Lingkup, d.Lingkups = lk, lks
	d.Kueri = kueri(d.Bulan, d.Lingkup)
	d.Nav = navBulan(p, b.Now)
	if p.Sumber == SumberMemori {
		var l reporting.LB1
		d.Baris, l = h.peringkat(d.Lingkup, awal)
		d.Total, d.BlokZ = reporting.TotalKasus(l), l.BlokZ
		d.Nav.DataDiBerjalan = h.dataDiBulanBerjalan(lk, awal, b.Now)
	}
	if err := h.r.Render(w, http.StatusOK, "laporan_sepuluh", "layout", d); err != nil {
		log.Printf("render laporan_sepuluh: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func (h *Handler) sepuluhBesarXLSX(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Formulir 14")
	lk, _ := h.lingkup(r, b.Unit)
	p := h.pilihPeriode(r.URL.Query().Get("bulan"), b.Now, BawaanLalu, false, b.Unit, lk)
	if tolakUnduh(w, p) {
		return
	}
	awal := p.Awal
	baris, l := h.peringkat(lk, awal)
	data, err := BuatXLSXSepuluh(lk.Label, periode(awal), awal.Month() == b.Now.Month() && awal.Year() == b.Now.Year(), baris, reporting.TotalKasus(l))
	if err != nil {
		log.Printf("10 besar xlsx: %v", err)
		http.Error(w, "Laporan belum dapat disusun. Coba lagi.", http.StatusInternalServerError)
		return
	}
	if !h.catatKeras(w, r, h.olehUnit(r, b.Unit.ID), "EXPORT_DATA Formulir 14", b.Unit.ID+" "+awal.Format("2006-01")) {
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="formulir-14-`+b.Unit.ID+"-"+awal.Format("2006-01")+`.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil { // #nosec G705 -- arsip XLSX biner (Content-Type spreadsheetml, nosniff), bukan HTML
		log.Printf("tulis 10 besar xlsx: %v", err)
	}
}

// TeksPersen menulis persepuluhan persen dengan koma desimal (333 menjadi "33,3").
func TeksPersen(p int) string { return strconv.Itoa(p/10) + "," + strconv.Itoa(p%10) }

// BuatXLSXSepuluh menyusun workbook Formulir 14.
func BuatXLSXSepuluh(unit, per string, berjalan bool, baris []BarisPeringkat, total int) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	const sheet = "Formulir 14"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, fmt.Errorf("nama lembar: %w", err)
	}
	judul := "Formulir 14 Laporan Bulanan Kesakitan Terbanyak · " + unit + " · " + per
	if berjalan {
		judul += " (sementara, bulan berjalan)"
	}
	tulis := func(cell string, v any) error {
		var err error
		switch x := v.(type) {
		case int:
			err = f.SetCellInt(sheet, cell, int64(x))
		case string:
			err = f.SetCellStr(sheet, cell, aman(x))
		}
		if err != nil {
			return fmt.Errorf("tulis sel %s: %w", cell, err)
		}
		return nil
	}
	if err := tulis("A1", judul); err != nil {
		return nil, err
	}
	if err := tulis("A2", "Blok Z00–Z99 tidak dihitung. Total kasus: "+strconv.Itoa(total)); err != nil {
		return nil, err
	}
	header := []string{"Peringkat", "Kode ICD-10", "Jenis penyakit", "Kasus baru", "Kasus lama", "Total", "Persen (%)"}
	for i, hd := range header {
		cell, err := excelize.CoordinatesToCellName(i+1, 3)
		if err != nil {
			return nil, fmt.Errorf("alamat header: %w", err)
		}
		if err := tulis(cell, hd); err != nil {
			return nil, err
		}
	}
	gaya, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return nil, fmt.Errorf("gaya header: %w", err)
	}
	if err := f.SetCellStyle(sheet, "A3", "G3", gaya); err != nil {
		return nil, fmt.Errorf("atur gaya header: %w", err)
	}
	if err := f.SetColWidth(sheet, "C", "C", 48); err != nil {
		return nil, fmt.Errorf("lebar kolom: %w", err)
	}
	for i, b := range baris {
		row := strconv.Itoa(i + 4)
		for col, v := range []any{b.Peringkat, b.Kode, b.Nama, b.Baru, b.Lama[0] + b.Lama[1], b.Total, TeksPersen(b.Persen)} {
			cell, err := excelize.CoordinatesToCellName(col+1, i+4)
			if err != nil {
				return nil, fmt.Errorf("alamat sel baris %s: %w", row, err)
			}
			if err := tulis(cell, v); err != nil {
				return nil, err
			}
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("tulis workbook: %w", err)
	}
	return buf.Bytes(), nil
}

// tanpaNol menyaring baris bernilai nol untuk tampilan layar. Judul kelompok dan induk tetap tampil bila ada baris
// berkasus di bawahnya.
func tanpaNol(baris []reporting.BarisLB1) []reporting.BarisLB1 {
	var out []reporting.BarisLB1
	induk, indukMasuk := -1, false
	for i, x := range baris {
		if x.Jenis != "sub" {
			induk, indukMasuk = i, false
		}
		switch {
		case x.Jenis == "sub" && x.Total > 0:
			if induk >= 0 && !indukMasuk && baris[induk].Jenis == "penyakit" {
				out = append(out, baris[induk]) // penyakit induk berkode (mis. Dermatofitosis) tampil sebagai konteks
				indukMasuk = true
			}
			out = append(out, x)
		case x.Berkode() && x.Total > 0:
			out = append(out, x)
			indukMasuk = true
		case x.Jenis == "kelompok" || x.Jenis == "induk":
			for _, y := range baris[i+1:] {
				if y.Jenis == "kelompok" || (x.Jenis == "induk" && y.Jenis != "sub") {
					break
				}
				if y.Berkode() && y.Total > 0 {
					out = append(out, x)
					break
				}
			}
		}
	}
	return out
}

// KelompokLB1 adalah satu kelompok penyakit formulir kesakitan (mis. A. KELOMPOK UMUM) yang dapat dilipat.
type KelompokLB1 struct {
	ID       string
	Judul    reporting.BarisLB1
	AdaJudul bool
	Baris    []reporting.BarisLB1
	Kasus    int // jumlah kasus baru dan lama pada kelompok
}

// SusunKelompokLB1 membagi baris formulir kesakitan menurut baris kelompok. Formulir tanpa kelompok (Formulir 13)
// menjadi satu kelompok tanpa judul.
func SusunKelompokLB1(baris []reporting.BarisLB1) []KelompokLB1 {
	var out []KelompokLB1
	for _, x := range baris {
		if x.Jenis == "kelompok" {
			out = append(out, KelompokLB1{ID: "kel-" + x.No, Judul: x, AdaJudul: true})
			continue
		}
		if len(out) == 0 {
			out = append(out, KelompokLB1{ID: "kel-0"})
		}
		k := &out[len(out)-1]
		k.Baris = append(k.Baris, x)
		if x.Berkode() {
			k.Kasus += x.Total
		}
	}
	return out
}

// catatKeras mencatat jejak sebelum data apa pun ditulis ke w. Bila jejak tidak tertulis, permintaan dijawab 500
// tanpa data dan false dikembalikan (gagal-tertutup). Tanpa Audit (uji unit) dipakai pencatatan lama yang hanya
// menulis log bila gagal.
func (h *Handler) catatKeras(w http.ResponseWriter, r *http.Request, oleh audit.Pelaku, aksi, target string) bool {
	if h.Audit == nil {
		h.rj.Lk.Catat(oleh, aksi, target)
		return true
	}
	if err := audit.CatatKeras(context.WithoutCancel(r.Context()), h.Audit, oleh, aksi, target, h.rj.Lk.Now()); err != nil {
		log.Printf("jejak aktivitas tidak tercatat, permintaan dibatalkan: %v", err)
		http.Error(w, audit.PesanGagalKeras, http.StatusInternalServerError)
		return false
	}
	return true
}
