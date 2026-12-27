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
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/ekspor"
	"github.com/xuri/excelize/v2"
)

// Formulir 5 Laporan Bulanan Imunisasi: per desa, hasil imunisasi bayi 0–11 bulan, lanjutan Baduta (18–24 bulan), dan
// Td pada WUS (perempuan 15–39 tahun) menurut antigen dan jenis kelamin. Kolom dari data/laporan/formulir-05.csv.
// Imunisasi Dasar Lengkap (IDL) dihitung saat bayi mendapat Campak/MR dan riwayatnya (yang termuat) sudah memuat HB0,
// BCG, Polio 1–4, dan DPT-HB-Hib 1–3 (Tabel 5 butir 16 Lampiran Permenkes 31/2019: satu kali Hepatitis B, satu kali
// BCG, tiga kali DPT-HB-Hib, empat kali polio, satu kali campak/MR; IPV tidak termasuk syarat IDL). Kolom sasaran
// (bayi, surviving infant, Baduta, WUS) berasal dari tabel sasaran berversi (data/wilayah/sasaran-desa.csv, KMK 920/2025,
// tahun 2027–2030); kosong bila tahunnya belum ada atau KMK tidak memuat kelompoknya (sasaran Baduta 18–24 bulan).

// KolomF5 adalah satu kolom antigen.
type KolomF5 struct {
	Versi, Kode, Judul, Vaksin string
	Dosis                      int    // 0 = dosis berapa pun
	UmurMin, UmurMax           int    // batas umur (dalam UmurSatuan) saat imunisasi, termasuk batas
	UmurSatuan                 string // "hari", "bulan" (bulan penuh), atau "tahun" (tahun penuh)
	JK                         string // "P" bila hanya perempuan (WUS); kosong bila L dan P
	Sasaran                    bool   // kolom sasaran dari tabel sasaran Dinkes: tidak dihitung dari kunjungan
	KelompokSasaran            string // kode kelompok di data/wilayah/sasaran-kelompok.csv; kosong bila KMK belum memuat kelompok ini
	Tunggal                    bool   // satu kolom jumlah (Td pada WUS); selain itu L, P, dan Jml
}

// MuatFormulir5 membaca kolom Formulir 5.
func MuatFormulir5(fsys fs.FS) ([]KolomF5, error) {
	f, err := fsys.Open("data/laporan/formulir-05.csv")
	if err != nil {
		return nil, fmt.Errorf("buka formulir-05.csv: %w", err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca formulir-05.csv: %w", err)
	}
	var out []KolomF5
	for i, r := range rows[1:] {
		if len(r) < 12 {
			return nil, fmt.Errorf("formulir-05.csv baris %d: kolom kurang", i+2)
		}
		k := KolomF5{Versi: r[0], Kode: r[1], Judul: r[2], Vaksin: r[4], UmurSatuan: r[8], JK: r[9], Tunggal: r[10] == "jml", KelompokSasaran: r[11]}
		sah := k.Kode != "" && k.Judul != "" && (r[10] == "jml" || r[10] == "lpj") && (k.JK == "" || k.JK == "P")
		switch r[3] {
		case "sasaran":
			k.Sasaran = true
		case "antigen":
			var e1, e2, e3 error
			if r[5] != "" {
				k.Dosis, e1 = strconv.Atoi(r[5])
			}
			k.UmurMin, e2 = strconv.Atoi(r[6])
			k.UmurMax, e3 = strconv.Atoi(r[7])
			sah = sah && e1 == nil && e2 == nil && e3 == nil && k.Vaksin != "" && k.UmurMin <= k.UmurMax &&
				(k.UmurSatuan == "hari" || k.UmurSatuan == "bulan" || k.UmurSatuan == "tahun")
		default:
			sah = false
		}
		if !sah {
			return nil, fmt.Errorf("formulir-05.csv baris %d tidak valid", i+2)
		}
		out = append(out, k)
	}
	return out, nil
}

// umurPenuh mengembalikan umur dalam satuan penuh ("hari", "bulan", "tahun") pada tanggal tgl; -1 bila tgl sebelum lahir.
func umurPenuh(lahir, tgl time.Time, satuan string) int {
	l := time.Date(lahir.Year(), lahir.Month(), lahir.Day(), 0, 0, 0, 0, loket.WIB)
	t := time.Date(tgl.Year(), tgl.Month(), tgl.Day(), 0, 0, 0, 0, loket.WIB)
	if t.Before(l) {
		return -1
	}
	if satuan == "hari" {
		return int(t.Sub(l).Hours() / 24)
	}
	bulan := (t.Year()-l.Year())*12 + int(t.Month()) - int(l.Month())
	if t.Day() < l.Day() {
		bulan--
	}
	if satuan == "tahun" {
		return bulan / 12
	}
	return bulan
}

// BarisF5 adalah satu desa: Nilai[kolom][0=L, 1=P]. Isi[kolom] false untuk kolom sasaran yang belum ada datanya
// (kelompok tidak ada di KMK, tahun di luar tabel, atau baris luar wilayah kerja).
type BarisF5 struct {
	Desa  string
	Nilai [][2]int
	Isi   []bool
}

// Jml mengembalikan L+P kolom i.
func (b BarisF5) Jml(i int) int { return b.Nilai[i][0] + b.Nilai[i][1] }

// Ada menyatakan kolom i bernilai: kolom antigen selalu (nol tetap dilaporkan), kolom sasaran bila datanya ada.
func (b BarisF5) Ada(i int) bool { return b.Isi[i] }

type imunisasi struct {
	vaksin string
	dosis  int
}

func (h *Handler) imunisasiPasien(pasienID string, sebelum time.Time) []imunisasi {
	var out []imunisasi
	for _, r := range h.rj.Lk.RiwayatPasien(pasienID) {
		if r.K.Daftar.After(sebelum) {
			continue
		}
		e := h.rj.Get(r.K.ID)
		if e.Selesai && e.Fields["imun_vaksin"] != "" {
			n, _ := strconv.Atoi(strings.TrimSpace(e.Fields["imun_dosis"]))
			out = append(out, imunisasi{e.Fields["imun_vaksin"], n})
		}
	}
	return out
}

// lengkapDasar memeriksa riwayat untuk IDL.
func lengkapDasar(riw []imunisasi) bool {
	ada := map[string]bool{}
	for _, x := range riw {
		ada[x.vaksin] = true
		ada[x.vaksin+strconv.Itoa(x.dosis)] = true
	}
	for _, k := range []string{"HB0", "BCG", "OPV1", "OPV2", "OPV3", "OPV4", "DPT-HB-HIB1", "DPT-HB-HIB2", "DPT-HB-HIB3", "MR"} {
		if !ada[k] {
			return false
		}
	}
	return true
}

// HitungF5 menyusun Formulir 5 per desa untuk lingkup. Lingkup kabupaten menampilkan baris per Puskesmas.
func (h *Handler) HitungF5(l Lingkup, awal time.Time) ([]BarisF5, BarisF5) {
	baru := func(nama string) BarisF5 {
		b := BarisF5{Desa: nama, Nilai: make([][2]int, len(h.F5)), Isi: make([]bool, len(h.F5))}
		for i, k := range h.F5 {
			b.Isi[i] = !k.Sasaran
		}
		return b
	}
	var urut []string
	baris := map[string]*BarisF5{}
	kab := l.Kode == "kab"
	if !kab {
		for _, u := range l.Units {
			for _, d := range h.DesaWilayah(u) {
				if l.Desa == "" || l.Desa == d {
					if !l.Luar {
						b := baru(d)
						baris[d], urut = &b, append(urut, d)
					}
				}
			}
		}
	} else {
		for _, u := range l.Units {
			b := baru(u.Nama)
			baris[u.ID], urut = &b, append(urut, u.ID)
		}
	}
	total := baru("JUMLAH")
	for _, b := range h.kunjungan(l, awal, awal.AddDate(0, 1, 0)) {
		e := h.rj.Get(b.K.ID)
		v := e.Fields["imun_vaksin"]
		if !e.Selesai || v == "" || b.P.TglLahir.IsZero() {
			continue
		}
		jk := 0
		if b.P.JK == "P" {
			jk = 1
		} else if b.P.JK != "L" {
			continue
		}
		tgl := b.K.Daftar.In(loket.WIB)
		dosis, _ := strconv.Atoi(strings.TrimSpace(e.Fields["imun_dosis"]))
		kunci := b.P.Desa
		if kab {
			kunci = h.rj.Lk.UnitKunjungan(b.K.ID)
		}
		row := baris[kunci]
		if row == nil {
			nama := "Luar wilayah kerja"
			if b := baris[nama]; b != nil {
				row = b
			} else {
				nb := baru(nama)
				row, baris[nama], urut = &nb, &nb, append(urut, nama)
			}
		}
		for i, k := range h.F5 {
			if k.Sasaran || (k.JK != "" && k.JK != b.P.JK) {
				continue
			}
			if u := umurPenuh(b.P.TglLahir, tgl, k.UmurSatuan); u < k.UmurMin || u > k.UmurMax {
				continue
			}
			cocok := k.Vaksin == v && (k.Dosis == 0 || k.Dosis == dosis)
			if k.Vaksin == "IDL" {
				cocok = v == "MR" && lengkapDasar(h.imunisasiPasien(b.P.ID, b.K.Daftar))
			}
			if cocok {
				row.Nilai[i][jk]++
				total.Nilai[i][jk]++
			}
		}
	}
	h.isiSasaranF5(l, awal.Year(), urut, baris, &total)
	out := make([]BarisF5, 0, len(urut))
	for _, k := range urut {
		out = append(out, *baris[k])
	}
	return out, total
}

// isiSasaranF5 mengisi kolom sasaran dari tabel sasaran berversi menurut tahun laporan: baris desa memakai kode desanya,
// baris Puskesmas (lingkup kabupaten) menjumlahkan desa wilayah kerjanya. Baris luar wilayah kerja tidak punya sasaran.
func (h *Handler) isiSasaranF5(l Lingkup, tahun int, urut []string, baris map[string]*BarisF5, total *BarisF5) {
	if h.Sasaran == nil {
		return
	}
	kodeDesa := map[string]string{} // nama desa -> kode, per Puskesmas pemilik wilayah
	kodeUnit := map[string][]string{}
	for _, u := range l.Units {
		for _, d := range h.rj.Lk.Desa {
			if d.Puskesmas == u.Nama {
				kodeDesa[u.Nama+"|"+d.Nama] = d.Kode
				kodeUnit[u.ID] = append(kodeUnit[u.ID], d.Kode)
			}
		}
	}
	for _, kunci := range urut {
		b := baris[kunci]
		var kode []string
		if l.Kode == "kab" {
			kode = kodeUnit[kunci]
		} else if len(l.Units) > 0 {
			if k, ok := kodeDesa[l.Units[0].Nama+"|"+b.Desa]; ok {
				kode = []string{k}
			}
		}
		for i, k := range h.F5 {
			if !k.Sasaran || k.KelompokSasaran == "" {
				continue
			}
			kel, ok := h.Sasaran.Kelompok(k.KelompokSasaran)
			sl, sp, sj, ada := h.Sasaran.Jumlah(tahun, kode, k.KelompokSasaran)
			if !ok || !ada {
				continue
			}
			if kel.LP {
				b.Nilai[i] = [2]int{sl, sp}
			} else {
				b.Nilai[i] = [2]int{0, sj} // satu kolom jumlah (WUS: perempuan)
			}
			b.Isi[i] = true
			total.Nilai[i][0] += b.Nilai[i][0]
			total.Nilai[i][1] += b.Nilai[i][1]
			total.Isi[i] = true
		}
	}
}

type f5Page struct {
	pageBase
	Lingkup        Lingkup
	Lingkups       []PilihanLingkup
	Kueri          string
	Kolom          []KolomF5
	Baris          []BarisF5
	Total          BarisF5
	Kab            bool
	Bulan, Periode string
	Berjalan       bool
	Pilihan        []struct{ Nilai, Label string }
}

func (h *Handler) formulir5(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Formulir 5 Laporan Bulanan Imunisasi")
	b.Tab = BagianPMK
	awal := bulanLaporan(r.URL.Query().Get("bulan"), b.Now)
	d := f5Page{pageBase: b, Kolom: h.F5, Bulan: awal.Format("2006-01"), Periode: periode(awal), Pilihan: h.pilihanBulan(b.Now),
		Berjalan: awal.Month() == b.Now.Month() && awal.Year() == b.Now.Year()}
	d.Lingkup, d.Lingkups = h.lingkup(r, b.Unit)
	d.Kueri = kueri(d.Bulan, d.Lingkup)
	d.Kab = d.Lingkup.Kode == "kab"
	d.Baris, d.Total = h.HitungF5(d.Lingkup, awal)
	if err := h.r.Render(w, http.StatusOK, "laporan_f5", "layout", d); err != nil {
		log.Printf("render laporan_f5: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func (h *Handler) formulir5XLSX(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Formulir 5")
	awal := bulanLaporan(r.URL.Query().Get("bulan"), b.Now)
	lk, _ := h.lingkup(r, b.Unit)
	baris, total := h.HitungF5(lk, awal)
	data, err := BuatXLSXF5(lk.Label, periode(awal), lk.Kode == "kab", h.F5, baris, total)
	if err != nil {
		log.Printf("Formulir 5 xlsx: %v", err)
		http.Error(w, "Formulir 5 belum dapat disusun. Coba lagi.", http.StatusInternalServerError)
		return
	}
	if !h.catatKeras(w, r, h.olehLingkup(r, b.Unit.ID, lk.Kode), "EXPORT_DATA Formulir 5", b.Unit.ID+" "+awal.Format("2006-01")+" "+lk.Kode) {
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="formulir-5-`+b.Unit.ID+"-"+awal.Format("2006-01")+`.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil { // #nosec G705 -- arsip XLSX biner (Content-Type spreadsheetml, nosniff), bukan HTML
		log.Printf("tulis Formulir 5 xlsx: %v", err)
	}
}

// BuatXLSXF5 menyusun workbook Formulir 5 menurut urutan kolom lampiran: No, Desa, lalu tiap kolom CSV (sasaran dari
// tabel sasaran Dinkes, kosong bila belum ada; antigen L, P, Jml; Td pada WUS dan sasaran WUS satu kolom). Baris desa bernilai nol tetap tercetak.
func BuatXLSXF5(unit, per string, kab bool, kolom []KolomF5, baris []BarisF5, total BarisF5) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	const sheet = "Formulir 5"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, fmt.Errorf("nama lembar: %w", err)
	}
	tulis := func(col, row int, v any) error {
		cell, err := excelize.CoordinatesToCellName(col, row)
		if err != nil {
			return fmt.Errorf("alamat sel: %w", err)
		}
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
	if err := tulis(1, 1, "Formulir 5 Laporan Bulanan Imunisasi · "+unit+" · "+per); err != nil {
		return nil, err
	}
	if err := tulis(1, 2, "Hasil imunisasi bayi 0–11 bulan, lanjutan Baduta 18–24 bulan, dan Td pada WUS 15–39 tahun. Sasaran dari KMK 920/2025 (tabel sasaran Dinkes); kosong bila tahun atau kelompoknya belum ada."); err != nil {
		return nil, err
	}
	nama := "Desa"
	if kab {
		nama = "Puskesmas"
	}
	header := []string{"No", nama}
	for _, k := range kolom {
		if k.Tunggal {
			header = append(header, k.Judul)
		} else {
			header = append(header, k.Judul+" L", k.Judul+" P", k.Judul+" Jml")
		}
	}
	for i, hd := range header {
		if err := tulis(i+1, 3, hd); err != nil {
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
	if err := f.SetPanes(sheet, &excelize.Panes{Freeze: true, XSplit: 2, YSplit: 3, TopLeftCell: "C4", ActivePane: "bottomRight"}); err != nil {
		return nil, fmt.Errorf("bekukan header: %w", err)
	}
	tulisBaris := func(row int, no string, b BarisF5) error {
		if err := tulis(1, row, no); err != nil {
			return err
		}
		if err := tulis(2, row, b.Desa); err != nil {
			return err
		}
		c := 3
		for i, k := range kolom {
			nilai := []int{b.Nilai[i][0], b.Nilai[i][1], b.Jml(i)}
			if k.Tunggal {
				nilai = nilai[2:]
			}
			for _, v := range nilai {
				if b.Ada(i) { // sasaran dibiarkan kosong bila tabel sasaran belum memuatnya
					if err := tulis(c, row, v); err != nil {
						return err
					}
				}
				c++
			}
		}
		return nil
	}
	for i, b := range baris {
		if err := tulisBaris(i+4, strconv.Itoa(i+1), b); err != nil {
			return nil, err
		}
	}
	if err := tulisBaris(len(baris)+4, "", total); err != nil {
		return nil, err
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("tulis workbook: %w", err)
	}
	return buf.Bytes(), nil
}
