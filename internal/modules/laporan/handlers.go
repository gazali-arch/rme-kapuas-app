// Package laporan menampilkan laporan wajib Puskesmas dari mesin agregasi internal/reporting. Tahap 1: LB-1
// (Formulir 11, data kesakitan umum) bulanan, layar dan unduhan Excel. Hanya angka agregat tanpa identitas pasien.
package laporan

import (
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
	"github.com/gazali-arch/rme-kapuas-app/internal/reporting"
	"github.com/xuri/excelize/v2"
)

// PeranLaporan adalah peran cadangan untuk jejak bila tidak ada sesi (uji unit).
const PeranLaporan = "kapus"

// Handler melayani layar laporan.
type Handler struct {
	cfg config.Config
	r   *web.Renderer
	rj  *rajal.Store
	// F11 adalah daftar baris Formulir 11 (Permenkes 31/2019) dari data/laporan/formulir-11.csv.
	F11 []reporting.DefF11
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
	mux.HandleFunc("GET /rme/laporan/formulir-11", h.lb1)
	mux.HandleFunc("GET /rme/laporan/formulir-11.xlsx", h.lb1XLSX)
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

func (h *Handler) oleh(r *http.Request) audit.Pelaku { return auth.PelakuDari(r, PeranLaporan) }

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

// Hitung menyusun LB-1 unit untuk satu bulan dari kunjungan yang pemeriksaannya sudah selesai.
func (h *Handler) Hitung(u loket.Unit, awal time.Time) reporting.LB1 {
	var kasus []reporting.Kasus
	for _, b := range h.rj.Lk.KunjunganPeriode(u, awal, awal.AddDate(0, 1, 0)) {
		e := h.rj.Get(b.K.ID)
		if !e.Selesai {
			continue
		}
		for _, d := range e.Dx {
			kasus = append(kasus, reporting.Kasus{Pasien: b.P.ID, Kode: d.Kode, Lahir: b.P.TglLahir, JK: b.P.JK, Kunjungan: b.K.Daftar.In(loket.WIB)})
		}
	}
	reporting.TandaiKasusLama(kasus, h.F11)
	return reporting.HitungLB1(kasus, h.F11, h.rj.Cat.NamaKategori)
}

type lb1Page struct {
	pageBase
	L         reporting.LB1
	Tampil    []reporting.BarisLB1
	Kelompok  []string
	Bulan     string
	Periode   string
	Berjalan  bool
	Sembunyi  bool
	TotalBaru [2]int
	TotalLama [2]int
	Pilihan   []struct{ Nilai, Label string }
}

func (h *Handler) lb1(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Formulir 11 Laporan Bulanan Kesakitan Umum")
	b.Tab = BagianPMK
	awal := bulanLaporan(r.URL.Query().Get("bulan"), b.Now)
	d := lb1Page{pageBase: b, Kelompok: reporting.KelompokUmur, Bulan: awal.Format("2006-01"), Periode: periode(awal),
		Berjalan: awal.Month() == b.Now.Month() && awal.Year() == b.Now.Year(), Sembunyi: r.URL.Query().Get("sembunyi") == "1"}
	d.Pilihan = h.pilihanBulan(b.Now)
	d.L = h.Hitung(b.Unit, awal)
	for _, x := range d.L.Baris {
		jb := x.JumlahBaru()
		d.TotalBaru[0], d.TotalBaru[1] = d.TotalBaru[0]+jb[0], d.TotalBaru[1]+jb[1]
		d.TotalLama[0], d.TotalLama[1] = d.TotalLama[0]+x.Lama[0], d.TotalLama[1]+x.Lama[1]
	}
	d.Tampil = d.L.Baris
	if d.Sembunyi {
		d.Tampil = tanpaNol(d.L.Baris)
	}
	if err := h.r.Render(w, http.StatusOK, "laporan_lb1", "layout", d); err != nil {
		log.Printf("render laporan_lb1: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func periode(t time.Time) string { return namaBulan[t.Month()] + " " + strconv.Itoa(t.Year()) }

// aman mencegah injeksi rumus spreadsheet.
func aman(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// lb1XLSX mengunduh LB-1 lengkap (semua baris acuan, termasuk nol). Unduhan dicatat EXPORT_DATA.
func (h *Handler) lb1XLSX(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Formulir 11")
	awal := bulanLaporan(r.URL.Query().Get("bulan"), b.Now)
	data, err := BuatXLSX(b.Unit.Nama, periode(awal), awal.Month() == b.Now.Month() && awal.Year() == b.Now.Year(), h.Hitung(b.Unit, awal))
	if err != nil {
		log.Printf("Formulir 11 xlsx: %v", err)
		http.Error(w, "Formulir 11 belum dapat disusun. Coba lagi.", http.StatusInternalServerError)
		return
	}
	h.rj.Lk.Catat(h.oleh(r), "EXPORT_DATA Formulir 11", b.Unit.ID+" "+awal.Format("2006-01"))
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="formulir-11-`+b.Unit.ID+"-"+awal.Format("2006-01")+`.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil {
		log.Printf("tulis LB-1 xlsx: %v", err)
	}
}

// BuatXLSX menyusun workbook LB-1: satu baris per kategori ICD-10, kolom kasus baru per 10 kelompok umur (L/P),
// jumlah kasus baru, kasus lama (L/P), dan total. Seluruh baris acuan tetap ada walau nol (Zero Reporting).
func BuatXLSX(unit, per string, berjalan bool, l reporting.LB1) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	const sheet = "Formulir 11"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, fmt.Errorf("nama lembar: %w", err)
	}
	judul := "Formulir 11 Laporan Bulanan Kesakitan Umum · " + unit + " · " + per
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
	for _, k := range reporting.KelompokUmur {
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
			for u := range reporting.KelompokUmur {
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
	Baris    []BarisPeringkat
	Total    int
	BlokZ    int
	Bulan    string
	Periode  string
	Berjalan bool
	Pilihan  []struct{ Nilai, Label string }
}

func (h *Handler) peringkat(u loket.Unit, awal time.Time) ([]BarisPeringkat, reporting.LB1) {
	l := h.Hitung(u, awal)
	total := reporting.TotalKasus(l)
	var out []BarisPeringkat
	for i, b := range reporting.SepuluhBesar(l, 10) {
		jb := b.JumlahBaru()
		out = append(out, BarisPeringkat{BarisLB1: b, Peringkat: i + 1, Baru: jb[0] + jb[1], Persen: reporting.Persepuluhan(b.Total, total)})
	}
	return out, l
}

func (h *Handler) pilihanBulan(now time.Time) []struct{ Nilai, Label string } {
	awalIni := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	var out []struct{ Nilai, Label string }
	for i := 0; i < JendelaBulan; i++ {
		t := awalIni.AddDate(0, -i, 0)
		out = append(out, struct{ Nilai, Label string }{t.Format("2006-01"), periode(t)})
	}
	return out
}

// sepuluhBesar menampilkan Formulir 14 (10 penyakit terbanyak). Hanya peringkat kasus aktif (tanpa baris nol).
func (h *Handler) sepuluhBesar(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Formulir 14 Laporan Bulanan Kesakitan Terbanyak")
	b.Tab = BagianPMK
	awal := bulanLaporan(r.URL.Query().Get("bulan"), b.Now)
	d := sepuluhPage{pageBase: b, Bulan: awal.Format("2006-01"), Periode: periode(awal), Pilihan: h.pilihanBulan(b.Now),
		Berjalan: awal.Month() == b.Now.Month() && awal.Year() == b.Now.Year()}
	var l reporting.LB1
	d.Baris, l = h.peringkat(b.Unit, awal)
	d.Total, d.BlokZ = reporting.TotalKasus(l), l.BlokZ
	if err := h.r.Render(w, http.StatusOK, "laporan_sepuluh", "layout", d); err != nil {
		log.Printf("render laporan_sepuluh: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func (h *Handler) sepuluhBesarXLSX(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Formulir 14")
	awal := bulanLaporan(r.URL.Query().Get("bulan"), b.Now)
	baris, l := h.peringkat(b.Unit, awal)
	data, err := BuatXLSXSepuluh(b.Unit.Nama, periode(awal), awal.Month() == b.Now.Month() && awal.Year() == b.Now.Year(), baris, reporting.TotalKasus(l))
	if err != nil {
		log.Printf("10 besar xlsx: %v", err)
		http.Error(w, "Laporan belum dapat disusun. Coba lagi.", http.StatusInternalServerError)
		return
	}
	h.rj.Lk.Catat(h.oleh(r), "EXPORT_DATA Formulir 14", b.Unit.ID+" "+awal.Format("2006-01"))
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
