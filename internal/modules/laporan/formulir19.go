package laporan

import (
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/ekspor"
	"github.com/xuri/excelize/v2"
)

// Formulir 19 Laporan Bulanan Data Kelahiran di Puskesmas. Seperti Formulir 15, formulir ini berisi data per orang
// (bayi dan orang tuanya). Sumber data (Tabel 19 PMK 31/2019) adalah formulir bayi baru lahir; di aplikasi berasal
// dari modul Rawat Inap tab Persalinan (bayi lahir hidup). Identitas lengkap hanya untuk peran yang memegang izin
// identitas pasien pada lingkup Puskesmas; selain itu nama dan alamat disamarkan (AGENTS 3.2). Setiap tampilan dan
// unduhan dicatat di jejak aktivitas.

// KelahiranF19 adalah satu bayi lahir hidup yang dipasok modul Rawat Inap.
type KelahiranF19 struct {
	IbuID    string
	NamaBayi string // nama yang diberikan; kosong bila belum diberi nama
	NamaAyah string
	JK       string
	Lahir    time.Time
	Gestasi  int // minggu; 0 bila tidak dicatat
	BB, PB   int // gram dan cm; 0 bila tidak dicatat
	Dirujuk  bool
}

// BarisF19 adalah satu baris Formulir 19.
type BarisF19 struct {
	Nama, JK, Orangtua, NKK, Alamat, Gestasi, BBTB, Hasil string
	Lahir                                                 time.Time
}

func (h *Handler) kelahiran(l Lingkup, awal, akhir time.Time) []KelahiranF19 {
	if h.DataKelahiran == nil {
		return nil
	}
	var out []KelahiranF19
	for _, u := range l.Units {
		wil := map[string]bool{}
		if l.Luar {
			for _, d := range h.DesaWilayah(u) {
				wil[d] = true
			}
		}
		for _, x := range h.DataKelahiran(u.ID, awal, akhir) {
			ibu, _ := h.rj.Lk.PasienByID(x.IbuID)
			if (l.Desa != "" && ibu.Desa != l.Desa) || (l.Luar && wil[ibu.Desa]) {
				continue
			}
			out = append(out, x)
		}
	}
	return out
}

// HitungF19 menyusun daftar kelahiran lingkup pada bulan. penuh menentukan identitas ditampilkan lengkap atau
// disamarkan. samarSensitif menyamarkan baris yang ibunya punya riwayat kunjungan sensitif (TB, HIV, poli sensitif)
// hanya dengan karakter awal, untuk peran non-klinis.
func (h *Handler) HitungF19(l Lingkup, awal time.Time, penuh, samarSensitif bool) []BarisF19 {
	var out []BarisF19
	var sens map[string]bool
	if samarSensitif {
		sens = h.pasienSensitif(l, awal.AddDate(0, 1, 0))
	}
	for _, x := range h.kelahiran(l, awal, awal.AddDate(0, 1, 0)) {
		ibu, _ := h.rj.Lk.PasienByID(x.IbuID)
		nama := strings.TrimSpace(x.NamaBayi)
		if nama == "" {
			nama = "By. Ny. " + ibu.Nama
		}
		wilayah := "Desa " + ibu.Desa + ", Kec. " + h.kecamatan(ibu.Desa) + ", Kab. Kapuas, Kalimantan Tengah"
		b := BarisF19{JK: x.JK, NKK: "–", Lahir: x.Lahir.In(loket.WIB), Gestasi: "–", BBTB: "–", Hasil: "Normal"}
		switch {
		case sens[x.IbuID]:
			b.Nama, b.Orangtua = loket.SamarkanNamaAwal(nama), loket.SamarkanNamaAwal(ibu.Nama)
			if a := strings.TrimSpace(x.NamaAyah); a != "" {
				b.Orangtua += " dan " + loket.SamarkanNamaAwal(a)
			}
			b.Alamat = loket.SamarkanAlamatAwal(ibu.Alamat + ", " + wilayah)
		case penuh:
			b.Nama, b.Orangtua, b.Alamat = nama, ibu.Nama, ibu.Alamat+", "+wilayah
			if a := strings.TrimSpace(x.NamaAyah); a != "" {
				b.Orangtua += " dan " + a
			}
		default:
			b.Nama, b.Orangtua, b.Alamat = loket.Pasien{Nama: nama}.NamaSamar(), ibu.NamaSamar(), wilayah
			if a := strings.TrimSpace(x.NamaAyah); a != "" {
				b.Orangtua += " dan " + loket.Pasien{Nama: a}.NamaSamar()
			}
		}
		if x.Gestasi > 0 {
			b.Gestasi = strconv.Itoa(x.Gestasi) + " minggu"
		}
		switch {
		case x.BB > 0 && x.PB > 0:
			b.BBTB = strconv.Itoa(x.BB) + " g / " + strconv.Itoa(x.PB) + " cm"
		case x.BB > 0:
			b.BBTB = strconv.Itoa(x.BB) + " g / –"
		}
		if x.Dirujuk {
			b.Hasil = "Dirujuk"
		}
		out = append(out, b)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Lahir.Before(out[j].Lahir) })
	return out
}

type f19Page struct {
	pageBase
	Lingkup        Lingkup
	Lingkups       []PilihanLingkup
	Kueri          string
	Baris          []BarisF19
	Penuh          bool
	Bulan, Periode string
	Berjalan       bool
	Pilihan        []struct{ Nilai, Label string }
}

func jenisIdentitas(penuh bool) string {
	if penuh {
		return "lengkap"
	}
	return "samar"
}

func (h *Handler) formulir19(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Formulir 19 Laporan Bulanan Data Kelahiran di Puskesmas")
	b.Tab = BagianPMK
	awal := bulanLaporan(r.URL.Query().Get("bulan"), b.Now)
	d := f19Page{pageBase: b, Bulan: awal.Format("2006-01"), Periode: periode(awal), Pilihan: h.pilihanBulan(b.Now),
		Berjalan: awal.Month() == b.Now.Month() && awal.Year() == b.Now.Year()}
	d.Lingkup, d.Lingkups = h.lingkup(r, b.Unit)
	d.Kueri = kueri(d.Bulan, d.Lingkup)
	d.Penuh = identitasPenuh(r, d.Lingkup)
	d.Baris = h.HitungF19(d.Lingkup, awal, d.Penuh, samarkanSensitif(r))
	if !h.catatKeras(w, r, h.olehLingkup(r, b.Unit.ID, d.Lingkup.Kode), "VIEW Formulir 19 data kelahiran ("+jenisIdentitas(d.Penuh)+")", b.Unit.ID+" "+d.Bulan+" "+d.Lingkup.Kode) {
		return
	}
	if err := h.r.Render(w, http.StatusOK, "laporan_f19", "layout", d); err != nil {
		log.Printf("render laporan_f19: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func (h *Handler) formulir19XLSX(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Formulir 19")
	awal := bulanLaporan(r.URL.Query().Get("bulan"), b.Now)
	lk, _ := h.lingkup(r, b.Unit)
	penuh := identitasPenuh(r, lk)
	data, err := BuatXLSXF19(lk.Label, periode(awal), h.HitungF19(lk, awal, penuh, samarkanSensitif(r)))
	if err != nil {
		log.Printf("Formulir 19 xlsx: %v", err)
		http.Error(w, "Formulir 19 belum dapat disusun. Coba lagi.", http.StatusInternalServerError)
		return
	}
	if !h.catatKeras(w, r, h.olehLingkup(r, b.Unit.ID, lk.Kode), "EXPORT_DATA Formulir 19 data kelahiran ("+jenisIdentitas(penuh)+")", b.Unit.ID+" "+awal.Format("2006-01")+" "+lk.Kode) {
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="formulir-19-`+b.Unit.ID+"-"+awal.Format("2006-01")+`.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil { // #nosec G705 -- arsip XLSX biner (Content-Type spreadsheetml, nosniff), bukan HTML
		log.Printf("tulis Formulir 19 xlsx: %v", err)
	}
}

// BuatXLSXF19 menyusun workbook Formulir 19 dengan kolom sesuai lampiran.
func BuatXLSXF19(unit, per string, baris []BarisF19) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	const sheet = "Formulir 19"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, fmt.Errorf("nama lembar: %w", err)
	}
	tulis := func(col, row int, v string) error {
		cell, err := excelize.CoordinatesToCellName(col, row)
		if err != nil {
			return fmt.Errorf("alamat sel: %w", err)
		}
		if err := f.SetCellStr(sheet, cell, ekspor.Aman(v)); err != nil {
			return fmt.Errorf("tulis sel %s: %w", cell, err)
		}
		return nil
	}
	if err := tulis(1, 1, "Formulir 19 Laporan Bulanan Data Kelahiran di Puskesmas · "+unit+" · "+per); err != nil {
		return nil, err
	}
	header := []string{"No.", "Nama Bayi", "L/P", "Nama orangtua", "NKK", "Alamat lengkap", "Tgl dan jam lahir", "Umur kehamilan saat lahir", "BB/TB", "Normal/dirujuk"}
	for i, hd := range header {
		if err := tulis(i+1, 3, hd); err != nil {
			return nil, err
		}
	}
	gaya, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return nil, fmt.Errorf("gaya header: %w", err)
	}
	if err := f.SetCellStyle(sheet, "A3", "J3", gaya); err != nil {
		return nil, fmt.Errorf("atur gaya header: %w", err)
	}
	if err := f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 3, TopLeftCell: "A4", ActivePane: "bottomLeft"}); err != nil {
		return nil, fmt.Errorf("bekukan header: %w", err)
	}
	for i, x := range baris {
		lahir := x.Lahir.Format("02-01-2006 15.04") + " WIB"
		for c, v := range []string{strconv.Itoa(i + 1), x.Nama, x.JK, x.Orangtua, x.NKK, x.Alamat, lahir, x.Gestasi, x.BBTB, x.Hasil} {
			if err := tulis(c+1, i+4, v); err != nil {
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
