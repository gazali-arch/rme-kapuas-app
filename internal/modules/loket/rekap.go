package loket

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

var statusRekap = []string{"LUNAS", "DITANGGUNG_JKN", "TANPA_RETRIBUSI", "BELUM"}

// RekapHarian hanya berisi agregat penerimaan dan referensi kuitansi, tanpa data pasien.
type RekapHarian struct {
	Tanggal    string
	Kunjungan  []StatusRekap
	TotalLunas int
	Metode     []MetodeRekap
	Kelompok   []KelompokRekap
	Tarif      []TarifRekap
	Kuitansi   []KuitansiRekap
	Batal      []KuitansiBatalRekap
	// TanpaUsulan menghitung pembayaran hari itu yang sengaja melewati usulan layanan, per kode alasan baku.
	TanpaUsulan []TanpaUsulanRekap
}

// TanpaUsulanRekap adalah jumlah pembayaran tanpa usulan dan total rupiahnya untuk satu alasan baku.
type TanpaUsulanRekap struct {
	Kode   string
	Label  string
	Jumlah int
	Total  int
}

type StatusRekap struct {
	Status string
	Jumlah int
}

type MetodeRekap struct {
	Metode string
	Total  int
}

type KelompokRekap struct {
	Nama  string
	Total int
}

type TarifRekap struct {
	Kelompok   string
	Kode       string
	Uraian     string
	JumlahItem int
	Total      int
}

type KuitansiRekap struct {
	Nomor string
	Jam   string
	Waktu time.Time
	Total int
}

type KuitansiBatalRekap struct {
	Nomor  string
	Jam    string
	Waktu  time.Time
	Total  int
	Alasan string
}

// Rekap menghitung status kunjungan menurut tanggal daftar dan penerimaan menurut tanggal pembayaran.
func (s *Store) Rekap(u Unit, tanggal time.Time) RekapHarian {
	tanggal = time.Date(tanggal.In(WIB).Year(), tanggal.In(WIB).Month(), tanggal.In(WIB).Day(), 0, 0, 0, 0, WIB)
	tgl := tanggal.Format("2006-01-02")
	r := RekapHarian{
		Tanggal:   tgl,
		Kunjungan: make([]StatusRekap, 0, len(statusRekap)),
		Metode:    []MetodeRekap{{Metode: "Tunai"}, {Metode: "QRIS (simulasi)"}},
	}
	tanpaIndex := make(map[string]int, len(DaftarAlasanTanpaUsulan))
	for i, a := range DaftarAlasanTanpaUsulan {
		r.TanpaUsulan = append(r.TanpaUsulan, TanpaUsulanRekap{Kode: a.Kode, Label: a.Label})
		tanpaIndex[a.Kode] = i
	}
	statusIndex := make(map[string]int, len(statusRekap))
	for i, status := range statusRekap {
		r.Kunjungan = append(r.Kunjungan, StatusRekap{Status: status})
		statusIndex[status] = i
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tarifIndex := make(map[string]int, len(s.Tarif))
	kelompokIndex := make(map[string]int)
	for _, tarif := range s.Tarif {
		if _, ok := tarifIndex[tarif.Kode]; ok {
			continue
		}
		tarifIndex[tarif.Kode] = len(r.Tarif)
		r.Tarif = append(r.Tarif, TarifRekap{
			Kelompok: tarif.Kelompok,
			Kode:     tarif.Kode,
			Uraian:   s.UraianTampil(tarif.Kode, tarif.Uraian),
		})
		if _, ok := kelompokIndex[tarif.Kelompok]; !ok {
			kelompokIndex[tarif.Kelompok] = len(r.Kelompok)
			r.Kelompok = append(r.Kelompok, KelompokRekap{Nama: tarif.Kelompok})
		}
	}

	metodeIndex := map[string]int{"Tunai": 0, "QRIS (simulasi)": 1}
	for _, id := range s.urutan {
		k := s.kunjungan[id]
		if s.unitOf[id] != u.ID {
			continue
		}
		if k.Tanggal == tgl {
			if i, ok := statusIndex[k.Bayar.Status]; ok {
				r.Kunjungan[i].Jumlah++
			}
		}
		for _, batal := range k.Bayar.Batal {
			waktu := batal.Waktu.In(WIB)
			if !batal.Waktu.IsZero() && waktu.Format("2006-01-02") == tgl {
				r.Batal = append(r.Batal, KuitansiBatalRekap{
					Nomor: batal.NoKuitansi, Jam: waktu.Format("15.04"), Waktu: waktu, Total: batal.Total, Alasan: batal.Alasan,
				})
			}
		}
		bayar := k.Bayar
		if i, ok := tanpaIndex[bayar.TanpaUsulan]; ok && (bayar.Status == "LUNAS" || bayar.Status == "TANPA_RETRIBUSI") &&
			!bayar.Dibayar.IsZero() && bayar.Dibayar.In(WIB).Format("2006-01-02") == tgl {
			r.TanpaUsulan[i].Jumlah++
			r.TanpaUsulan[i].Total += bayar.Total
		}
		if bayar.Status != "LUNAS" || bayar.Dibayar.IsZero() || bayar.Dibayar.In(WIB).Format("2006-01-02") != tgl {
			continue
		}
		r.TotalLunas += bayar.Total
		if i, ok := metodeIndex[bayar.Metode]; ok {
			r.Metode[i].Total += bayar.Total
		}
		if bayar.NoKuitansi != "" {
			waktu := bayar.Dibayar.In(WIB)
			r.Kuitansi = append(r.Kuitansi, KuitansiRekap{
				Nomor: bayar.NoKuitansi,
				Jam:   waktu.Format("15.04"),
				Waktu: waktu,
				Total: bayar.Total,
			})
		}
		for _, item := range bayar.Items {
			i, ok := tarifIndex[item.Kode]
			if !ok {
				continue
			}
			r.Tarif[i].JumlahItem += item.Qty
			r.Tarif[i].Total += item.Jumlah
			if j, ok := kelompokIndex[r.Tarif[i].Kelompok]; ok {
				r.Kelompok[j].Total += item.Jumlah
			}
		}
	}
	sort.SliceStable(r.Kuitansi, func(i, j int) bool {
		if r.Kuitansi[i].Waktu.Equal(r.Kuitansi[j].Waktu) {
			return r.Kuitansi[i].Nomor < r.Kuitansi[j].Nomor
		}
		return r.Kuitansi[i].Waktu.Before(r.Kuitansi[j].Waktu)
	})
	sort.SliceStable(r.Batal, func(i, j int) bool {
		if r.Batal[i].Waktu.Equal(r.Batal[j].Waktu) {
			return r.Batal[i].Nomor < r.Batal[j].Nomor
		}
		return r.Batal[i].Waktu.Before(r.Batal[j].Waktu)
	})
	return r
}

func rekapTanggal(raw string, sekarang time.Time) (time.Time, string) {
	today := sekarang.In(WIB)
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, WIB)
	if raw == "" {
		return today, ""
	}
	tanggal, err := time.ParseInLocation("2006-01-02", raw, WIB)
	if err != nil || tanggal.Format("2006-01-02") != raw {
		return time.Time{}, "Format tanggal tidak sesuai. Pilih tanggal dalam format tahun-bulan-hari."
	}
	if tanggal.After(today) {
		return time.Time{}, "Tanggal masa depan belum dapat direkap. Pilih hari ini atau tanggal sebelumnya."
	}
	if tanggal.Before(today.AddDate(0, 0, -31)) {
		return time.Time{}, "Rekap hanya tersedia untuk 31 hari terakhir. Pilih tanggal yang lebih baru."
	}
	return tanggal, ""
}

var rekapXLSXHeaders = map[string][]string{
	"Ringkasan": {"Bagian", "Uraian", "Jumlah", "Total rupiah"},
	"Per tarif": {"Jenis", "Kelompok", "Kode tarif", "Uraian", "Jumlah item", "Total rupiah"},
	"Kuitansi":  {"Nomor kuitansi", "Jam WIB", "Total rupiah"},
	"Batal":     {"Nomor kuitansi", "Jam WIB", "Total rupiah", "Alasan"},
}

// buatRekapXLSX menyusun seluruh workbook di memori dan hanya menulis data agregat.
func buatRekapXLSX(r RekapHarian) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	for _, sheet := range []string{"Ringkasan", "Per tarif", "Kuitansi", "Batal"} {
		if sheet == "Ringkasan" {
			if err := f.SetSheetName("Sheet1", sheet); err != nil {
				return nil, fmt.Errorf("ubah nama lembar ringkasan: %w", err)
			}
		} else if _, err := f.NewSheet(sheet); err != nil {
			return nil, fmt.Errorf("buat lembar %s: %w", sheet, err)
		}
		if err := tulisHeaderRekap(f, sheet, rekapXLSXHeaders[sheet]); err != nil {
			return nil, err
		}
	}

	row := 2
	if err := tulisBarisRekap(f, "Ringkasan", row, []string{"Tanggal rekap", r.Tanggal}, []int{0, 0}); err != nil {
		return nil, err
	}
	row++
	for _, status := range r.Kunjungan {
		if err := tulisBarisRekap(f, "Ringkasan", row, []string{"Status kunjungan", status.Status}, []int{status.Jumlah, 0}); err != nil {
			return nil, err
		}
		row++
	}
	for _, metode := range r.Metode {
		if err := tulisBarisRekap(f, "Ringkasan", row, []string{"Penerimaan per metode", metode.Metode}, []int{0, metode.Total}); err != nil {
			return nil, err
		}
		row++
	}
	if err := tulisBarisRekap(f, "Ringkasan", row, []string{"Total penerimaan", "LUNAS"}, []int{0, r.TotalLunas}); err != nil {
		return nil, err
	}
	row++
	for _, t := range r.TanpaUsulan {
		if err := tulisBarisRekap(f, "Ringkasan", row, []string{"Bayar tanpa usulan", t.Kode}, []int{t.Jumlah, t.Total}); err != nil {
			return nil, err
		}
		row++
	}
	if err := tulisBarisRekap(f, "Ringkasan", row, []string{"Dasar tanggal", "Status kunjungan: tanggal daftar; penerimaan dan kuitansi: tanggal pembayaran"}, []int{0, 0}); err != nil {
		return nil, err
	}

	row = 2
	for _, kelompok := range r.Kelompok {
		if err := tulisBarisRekap(f, "Per tarif", row, []string{"Kelompok", kelompok.Nama, "", ""}, []int{0, kelompok.Total}); err != nil {
			return nil, err
		}
		row++
		for _, tarif := range r.Tarif {
			if tarif.Kelompok != kelompok.Nama {
				continue
			}
			if err := tulisBarisRekap(f, "Per tarif", row, []string{"Tarif", tarif.Kelompok, tarif.Kode, tarif.Uraian}, []int{tarif.JumlahItem, tarif.Total}); err != nil {
				return nil, err
			}
			row++
		}
	}

	for i, kuitansi := range r.Kuitansi {
		row := i + 2
		if err := setTeksAman(f, "Kuitansi", "A"+strconv.Itoa(row), kuitansi.Nomor); err != nil {
			return nil, err
		}
		if err := setTeksAman(f, "Kuitansi", "B"+strconv.Itoa(row), kuitansi.Jam); err != nil {
			return nil, err
		}
		if err := f.SetCellInt("Kuitansi", "C"+strconv.Itoa(row), int64(kuitansi.Total)); err != nil {
			return nil, fmt.Errorf("tulis total kuitansi: %w", err)
		}
	}

	for i, kuitansi := range r.Batal {
		row := i + 2
		if err := setTeksAman(f, "Batal", "A"+strconv.Itoa(row), kuitansi.Nomor); err != nil {
			return nil, err
		}
		if err := setTeksAman(f, "Batal", "B"+strconv.Itoa(row), kuitansi.Jam); err != nil {
			return nil, err
		}
		if err := f.SetCellInt("Batal", "C"+strconv.Itoa(row), int64(kuitansi.Total)); err != nil {
			return nil, fmt.Errorf("tulis total kuitansi batal: %w", err)
		}
		if err := setTeksAman(f, "Batal", "D"+strconv.Itoa(row), kuitansi.Alasan); err != nil {
			return nil, err
		}
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("simpan workbook rekap: %w", err)
	}
	return bytes.Clone(buf.Bytes()), nil
}

func tulisHeaderRekap(f *excelize.File, sheet string, headers []string) error {
	last, err := excelize.ColumnNumberToName(len(headers))
	if err != nil {
		return fmt.Errorf("nama kolom header %s: %w", sheet, err)
	}
	style, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return fmt.Errorf("gaya header %s: %w", sheet, err)
	}
	for i, header := range headers {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return fmt.Errorf("alamat header %s: %w", sheet, err)
		}
		if err := f.SetCellStr(sheet, cell, header); err != nil {
			return fmt.Errorf("tulis header %s: %w", sheet, err)
		}
	}
	if err := f.SetCellStyle(sheet, "A1", last+"1", style); err != nil {
		return fmt.Errorf("atur header %s: %w", sheet, err)
	}
	if err := f.SetPanes(sheet, &excelize.Panes{
		Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft",
		Selection: []excelize.Selection{{SQRef: "A2", ActiveCell: "A2", Pane: "bottomLeft"}},
	}); err != nil {
		return fmt.Errorf("bekukan header %s: %w", sheet, err)
	}
	return nil
}

func tulisBarisRekap(f *excelize.File, sheet string, row int, teks []string, angka []int) error {
	for i, value := range teks {
		cell, err := excelize.CoordinatesToCellName(i+1, row)
		if err != nil {
			return fmt.Errorf("alamat sel teks %s: %w", sheet, err)
		}
		if err := setTeksAman(f, sheet, cell, value); err != nil {
			return err
		}
	}
	start := len(teks) + 1
	if sheet == "Per tarif" {
		start = 5
	}
	for i, value := range angka {
		cell, err := excelize.CoordinatesToCellName(start+i, row)
		if err != nil {
			return fmt.Errorf("alamat sel angka %s: %w", sheet, err)
		}
		if err := f.SetCellInt(sheet, cell, int64(value)); err != nil {
			return fmt.Errorf("tulis sel angka %s: %w", sheet, err)
		}
	}
	return nil
}

func setTeksAman(f *excelize.File, sheet, cell, value string) error {
	if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		value = "'" + value
	}
	if err := f.SetCellStr(sheet, cell, value); err != nil {
		return fmt.Errorf("tulis teks %s!%s: %w", sheet, cell, err)
	}
	return nil
}
