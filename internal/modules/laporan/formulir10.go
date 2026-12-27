package laporan

import (
	"encoding/csv"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/ekspor"
	"github.com/gazali-arch/rme-kapuas-app/internal/reporting"
	"github.com/xuri/excelize/v2"
)

// Formulir 10 Laporan Bulanan Pelayanan Puskesmas. Baris dan urutan dari data/laporan/formulir-10.csv; kolom
// `sumber` menunjuk perhitungan di sini, atau "isian" bila data belum tercatat di RME (diisi Puskesmas).

// BarisF10Def adalah satu baris Formulir 10.
type BarisF10Def struct {
	Versi, Bagian, No, Kegiatan, Satuan, Kolom, Sumber string
	Definisi                                           string // definisi operasional Tabel 10 PMK 31/2019; kosong bila "Cukup jelas"
}

// sumberF10 adalah kunci perhitungan otomatis yang dikenal.
var sumberF10 = map[string]bool{"kunjungan": true, "kunjungan_jkn": true, "kunjungan_asuransi_lain": true, "rujuk_ranap": true,
	"rujuk_fkrtl": true, "rujuk_ptm": true, "rujuk_gigi": true, "resep_rajal": true, "ab_ispa": true, "kasus_ispa": true,
	"ab_diare": true, "kasus_diare": true, "injeksi_myalgia": true, "kasus_myalgia": true, "item_obat": true}

// MuatFormulir10 membaca dan memeriksa baris Formulir 10.
func MuatFormulir10(fsys fs.FS) ([]BarisF10Def, error) {
	f, err := fsys.Open("data/laporan/formulir-10.csv")
	if err != nil {
		return nil, fmt.Errorf("buka formulir-10.csv: %w", err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca formulir-10.csv: %w", err)
	}
	var out []BarisF10Def
	for i, r := range rows[1:] {
		if len(r) < 7 {
			return nil, fmt.Errorf("formulir-10.csv baris %d: kolom kurang", i+2)
		}
		d := BarisF10Def{Versi: r[0], Bagian: r[1], No: r[2], Kegiatan: r[3], Satuan: r[4], Kolom: r[5], Sumber: r[6]}
		if len(r) > 7 {
			d.Definisi = r[7]
		}
		ok := d.Kolom == "judul" && d.Sumber == "" ||
			(d.Kolom == "jumlah" || d.Kolom == "baru_lama") && (d.Sumber == "isian" || sumberF10[d.Sumber] ||
				strings.HasPrefix(d.Sumber, "lab:") || strings.HasPrefix(d.Sumber, "tindakan:"))
		if !ok || d.Kegiatan == "" {
			return nil, fmt.Errorf("formulir-10.csv baris %d tidak valid", i+2)
		}
		out = append(out, d)
	}
	return out, nil
}

// NilaiF10 adalah hasil satu baris: Baru dan Lama (atau hanya Baru untuk kolom jumlah). Isian true bila diisi
// Puskesmas (belum ada di RME).
type NilaiF10 struct {
	BarisF10Def
	Baru, Lama       int
	Isian            bool
	AdaBaru, AdaLama bool // baris isian: nilai sudah diisi Puskesmas
}

// Kunci mengembalikan kunci baris untuk isian (mis. "II.1").
func (n NilaiF10) Kunci() string { return n.Bagian + "." + n.No }

// Judul menyatakan baris judul bagian.
func (n NilaiF10) Judul() bool { return n.Kolom == "judul" }

// kategori PTM untuk baris I.5 (rujukan PTM): hipertensi, DM, jantung koroner, stroke, PPOK, asma, kanker.
func penyakitTidakMenular(kode string) bool {
	k := reporting.Kategori(kode)
	switch {
	case k >= "I10" && k <= "I15", k >= "E10" && k <= "E14", k >= "I20" && k <= "I25", k >= "I60" && k <= "I69",
		k == "J44", k == "J45", k >= "C00" && k <= "C97":
		return true
	}
	return false
}

func adaKategori(dx []rajal.Dx, f func(kat string) bool) bool {
	for _, d := range dx {
		if f(reporting.Kategori(d.Kode)) {
			return true
		}
	}
	return false
}

func adaAntibiotik(e rajal.Encounter) bool {
	for _, r := range e.Resep {
		if rajal.Antibiotik(r.Nama) {
			return true
		}
	}
	return false
}

func adaInjeksi(e rajal.Encounter) bool {
	for _, t := range e.Tindakan {
		if t.Kode == "INJEKSI" {
			return true
		}
	}
	for _, r := range e.Resep {
		if strings.Contains(strings.ToLower(r.Bentuk), "injeksi") {
			return true
		}
	}
	return false
}

// HitungF10 menghitung Formulir 10 unit untuk satu bulan. Kunjungan baru: kunjungan pertama pasien di unit pada
// tahun berjalan (menurut data yang termuat); berikutnya kunjungan lama. Pemeriksaan klinis (rujukan, resep, lab,
// tindakan) hanya dari kunjungan yang pemeriksaannya sudah selesai.
func (h *Handler) HitungF10(lk Lingkup, awal time.Time) []NilaiF10 {
	hit := map[string][2]int{}
	tambah := func(k string, baru, lama int) { v := hit[k]; hit[k] = [2]int{v[0] + baru, v[1] + lama} }
	var selesai []string
	tahun := time.Date(awal.Year(), 1, 1, 0, 0, 0, 0, loket.WIB)
	lamaTindakan := map[string]bool{}
	lamaRujukGigi := map[string]bool{} // pasien yang sudah terhitung rujukan gigi bulan ini (aturan sama dengan tindakan gigi)
	for _, b := range h.kunjungan(lk, awal, awal.AddDate(0, 1, 0)) {
		unit := h.rj.Lk.UnitKunjungan(b.K.ID)
		baru := true
		for _, r := range h.rj.Lk.RiwayatPasien(b.P.ID) {
			if r.UnitID == unit && r.K.ID != b.K.ID && !r.K.Daftar.Before(tahun) && r.K.Daftar.Before(b.K.Daftar) {
				baru = false
				break
			}
		}
		if baru {
			tambah("kunjungan", 1, 0)
		} else {
			tambah("kunjungan", 0, 1)
		}
		switch b.K.Penjamin {
		case "BPJS":
			tambah("kunjungan_jkn", 1, 0)
		case "UMUM", "":
		default:
			tambah("kunjungan_asuransi_lain", 1, 0)
		}
		e := h.rj.Get(b.K.ID)
		if !e.Selesai {
			continue
		}
		selesai = append(selesai, b.K.ID)
		switch e.Fields["rtl"] {
		case "Rujuk ke rawat inap":
			tambah("rujuk_ranap", 1, 0)
		case "Rujuk ke FKRTL":
			tambah("rujuk_fkrtl", 1, 0)
			if adaKategori(e.Dx, func(k string) bool { return penyakitTidakMenular(k) }) {
				tambah("rujuk_ptm", 1, 0)
			}
			if b.K.PoliKode == "GIGI" {
				if lamaRujukGigi[b.P.ID] {
					tambah("rujuk_gigi", 0, 1)
				} else {
					lamaRujukGigi[b.P.ID] = true
					tambah("rujuk_gigi", 1, 0)
				}
			}
		}
		if len(e.Resep) > 0 {
			tambah("resep_rajal", 1, 0)
			tambah("item_obat", len(e.Resep), 0)
		}
		if rajal.ISPANonPneumonia(e.Dx) {
			tambah("kasus_ispa", 1, 0)
			if adaAntibiotik(e) {
				tambah("ab_ispa", 1, 0)
			}
		}
		if adaKategori(e.Dx, func(k string) bool { return k == "A09" || k == "K52" }) { // diare non-spesifik, Tabel 10 butir V.6
			tambah("kasus_diare", 1, 0)
			if adaAntibiotik(e) {
				tambah("ab_diare", 1, 0)
			}
		}
		myalgia := false
		for _, d := range e.Dx {
			myalgia = myalgia || strings.HasPrefix(d.Kode, "M79.1")
		}
		if myalgia {
			tambah("kasus_myalgia", 1, 0)
			if adaInjeksi(e) {
				tambah("injeksi_myalgia", 1, 0)
			}
		}
		for _, t := range e.Tindakan {
			k := "tindakan:" + t.Kode
			if kunci := b.P.ID + "|" + t.Kode; lamaTindakan[kunci] {
				tambah(k, 0, t.Qty)
			} else {
				lamaTindakan[kunci] = true
				tambah(k, t.Qty, 0)
			}
		}
	}
	if h.HitungLab != nil {
		for k, n := range h.HitungLab(selesai) {
			tambah("lab:"+k, n, 0)
		}
	}
	h.hitungRanapF10(lk, awal, awal.AddDate(0, 1, 0), tambah)
	out := make([]NilaiF10, 0, len(h.F10))
	for _, d := range h.F10 {
		v := NilaiF10{BarisF10Def: d, Isian: d.Sumber == "isian"}
		if v.Isian {
			v.Baru, v.Lama, v.AdaBaru, v.AdaLama = h.isianLingkup(lk, awal.Format("2006-01"), v.Kunci())
		}
		if !v.Judul() && !v.Isian {
			x := hit[d.Sumber]
			v.Baru, v.Lama = x[0], x[1]
		}
		out = append(out, v)
	}
	return out
}

type f10Page struct {
	pageBase
	Lingkup         Lingkup
	Lingkups        []PilihanLingkup
	Kueri           string
	Baris           []NilaiF10
	Bulan, Periode  string
	Berjalan        bool
	Pilihan         []struct{ Nilai, Label string }
	Nav             NavBulan
	Otomatis, Isian int
	BolehIsi        bool
	Kunci           Kunci
	Terisi          int
	Berhasil        string
	Bagian          []BagianF10
}

func (h *Handler) formulir10(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Formulir 10 Laporan Bulanan Pelayanan Puskesmas")
	lk, _ := h.lingkup(r, b.Unit)
	p := h.pilihPeriode(r.URL.Query().Get("bulan"), b.Now, BawaanBerjalan, false, b.Unit, lk)
	pesan := ""
	if r.URL.Query().Get("ok") == "isian" {
		pesan = "ok"
	}
	h.renderF10(w, r, b, p, http.StatusOK, pesan)
}

// renderF10 menampilkan Formulir 10. pesan "ok" menampilkan konfirmasi simpan; selain itu pesan galat.
func (h *Handler) renderF10(w http.ResponseWriter, r *http.Request, b pageBase, p PeriodeDipilih, status int, pesan string) {
	b.Tab = BagianPMK
	awal := p.Awal
	d := f10Page{pageBase: b, Bulan: awal.Format("2006-01"), Periode: periode(awal),
		Berjalan: awal.Month() == b.Now.Month() && awal.Year() == b.Now.Year()}
	if pesan == "ok" {
		d.Berhasil = "Isian Puskesmas tersimpan."
	} else {
		d.Pesan = pesan
	}
	d.Lingkup, d.Lingkups = h.lingkup(r, b.Unit)
	d.Pilihan = h.pilihanBulanPeriode(b.Now, b.Unit, d.Lingkup, p, false)
	d.Kueri = kueri(d.Bulan, d.Lingkup)
	d.Nav = navBulan(p, b.Now)
	if p.Sumber != SumberMemori { // di luar jendela memori Formulir 10 belum tersedia; bukan 0
		if err := h.r.Render(w, status, "laporan_f10", "layout", d); err != nil {
			log.Printf("render laporan_f10: %v", err)
			http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
		}
		return
	}
	d.Baris = h.HitungF10(d.Lingkup, awal)
	d.Nav.DataDiBerjalan = h.dataDiBulanBerjalan(d.Lingkup, awal, b.Now)
	if d.Lingkup.Kode == "" {
		d.Kunci = h.StatusPeriode(r.Context(), b.Unit, awal, b.Now)
	}
	d.BolehIsi = BolehIsi(r) && h.Isian != nil && d.Lingkup.Kode == "" && d.Kunci.Status == StatusDraft
	for _, x := range d.Baris {
		switch {
		case x.Judul():
		case x.Isian:
			d.Isian++
			if x.AdaBaru || x.AdaLama {
				d.Terisi++
			}
		default:
			d.Otomatis++
		}
	}
	d.Bagian = SusunBagianF10(d.Baris)
	if err := h.r.Render(w, status, "laporan_f10", "layout", d); err != nil {
		log.Printf("render laporan_f10: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func (h *Handler) formulir10XLSX(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Formulir 10")
	lk, _ := h.lingkup(r, b.Unit)
	p := h.pilihPeriode(r.URL.Query().Get("bulan"), b.Now, BawaanBerjalan, false, b.Unit, lk)
	if tolakUnduh(w, p) {
		return
	}
	awal := p.Awal
	data, err := BuatXLSXF10(lk.Label, periode(awal), awal.Month() == b.Now.Month() && awal.Year() == b.Now.Year(), h.HitungF10(lk, awal))
	if err != nil {
		log.Printf("Formulir 10 xlsx: %v", err)
		http.Error(w, "Formulir 10 belum dapat disusun. Coba lagi.", http.StatusInternalServerError)
		return
	}
	if !h.catatKeras(w, r, h.olehLingkup(r, b.Unit.ID, lk.Kode), "EXPORT_DATA Formulir 10", b.Unit.ID+" "+awal.Format("2006-01")+" "+lk.Kode) {
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="formulir-10-`+b.Unit.ID+"-"+awal.Format("2006-01")+`.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil { // #nosec G705 -- arsip XLSX biner (Content-Type spreadsheetml, nosniff), bukan HTML
		log.Printf("tulis Formulir 10 xlsx: %v", err)
	}
}

// BuatXLSXF10 menyusun workbook Formulir 10 (kolom No, Kegiatan, Baru, Lama sesuai lampiran). Baris isian dibiarkan
// kosong untuk diisi Puskesmas; baris otomatis bernilai nol tetap ditulis 0 (Zero Reporting).
func BuatXLSXF10(unit, per string, berjalan bool, baris []NilaiF10) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	const sheet = "Formulir 10"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, fmt.Errorf("nama lembar: %w", err)
	}
	judul := "Formulir 10 Laporan Bulanan Pelayanan Puskesmas · " + unit + " · " + per
	if berjalan {
		judul += " (sementara, bulan berjalan)"
	}
	tulis := func(cell string, v any) error {
		var err error
		switch x := v.(type) {
		case int:
			err = f.SetCellInt(sheet, cell, int64(x))
		case string:
			err = f.SetCellStr(sheet, cell, ekspor.Aman(x))
		}
		if err != nil {
			return fmt.Errorf("tulis sel %s: %w", cell, err)
		}
		return nil
	}
	if err := tulis("A1", judul); err != nil {
		return nil, err
	}
	if err := tulis("A2", "Sel kosong: baris isian Puskesmas yang belum diisi."); err != nil {
		return nil, err
	}
	for i, hd := range []string{"No", "Kegiatan", "Baru / Jumlah", "Lama", "Satuan"} {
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
	if err := f.SetCellStyle(sheet, "A3", "E3", gaya); err != nil {
		return nil, fmt.Errorf("atur gaya header: %w", err)
	}
	if err := f.SetColWidth(sheet, "B", "B", 70); err != nil {
		return nil, fmt.Errorf("lebar kolom: %w", err)
	}
	if err := f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 3, TopLeftCell: "A4", ActivePane: "bottomLeft"}); err != nil {
		return nil, fmt.Errorf("bekukan header: %w", err)
	}
	for i, x := range baris {
		row := strconv.Itoa(i + 4)
		no := x.No
		if x.Judul() {
			no = x.Bagian
		}
		if err := tulis("A"+row, no); err != nil {
			return nil, err
		}
		if err := tulis("B"+row, x.Kegiatan); err != nil {
			return nil, err
		}
		if x.Satuan != "" {
			if err := tulis("E"+row, x.Satuan); err != nil {
				return nil, err
			}
		}
		if x.Judul() {
			continue
		}
		if !x.Isian || x.AdaBaru {
			if err := tulis("C"+row, x.Baru); err != nil {
				return nil, err
			}
		}
		if x.Kolom == "baru_lama" && (!x.Isian || x.AdaLama) {
			if err := tulis("D"+row, x.Lama); err != nil {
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

// BagianF10 adalah satu bagian Formulir 10 (I sampai V) yang dapat dilipat.
type BagianF10 struct {
	ID            string
	Judul         NilaiF10
	Baris         []NilaiF10
	Isian, Terisi int // sel isian Puskesmas dan yang sudah terisi (kolom Baru dan Lama dihitung sendiri-sendiri)
}

// Kelas menyatakan kelengkapan isian bagian; kosong bila bagian hanya berisi baris otomatis.
func (b BagianF10) Kelas() string { return kelasLengkap(b.Terisi, b.Isian) }

// Pesan menyatakan kelengkapan dalam kata.
func (b BagianF10) Pesan() string {
	if b.Isian == 0 {
		return "Otomatis dari RME"
	}
	return BagianIsian{Total: b.Isian, Terisi: b.Terisi}.Pesan()
}

// SusunBagianF10 membagi baris Formulir 10 menurut bagian lampiran (judul bagian tanpa nomor).
func SusunBagianF10(baris []NilaiF10) []BagianF10 {
	var out []BagianF10
	for _, x := range baris {
		if x.Judul() && x.No == "" {
			out = append(out, BagianF10{ID: "f10-" + x.Bagian, Judul: x})
			continue
		}
		if len(out) == 0 {
			out = append(out, BagianF10{ID: "f10-0"})
		}
		b := &out[len(out)-1]
		b.Baris = append(b.Baris, x)
		if x.Isian {
			b.Isian++
			if x.AdaBaru {
				b.Terisi++
			}
			if x.Kolom == "baru_lama" {
				b.Isian++
				if x.AdaLama {
					b.Terisi++
				}
			}
		}
	}
	return out
}
