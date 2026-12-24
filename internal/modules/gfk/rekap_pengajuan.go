package gfk

import (
	"bytes"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/xuri/excelize/v2"
)

// BarisAgregatObat adalah ringkasan kebutuhan satu jenis obat di seluruh Puskesmas (Zero Patient Data).
type BarisAgregatObat struct {
	KFA            string
	Nama           string
	JmlPuskesmas   int
	TotalDiminta   int
	TotalDisetujui int
	StokGFK        int
	Kebutuhan      int
	KurangGFK      int
}

// BarisStatusUnit merangkum status pengajuan LPLPO satu Puskesmas pada bulan tertentu.
type BarisStatusUnit struct {
	Unit           loket.Unit
	Status         string
	JmlItem        int
	TotalDiminta   int
	TotalDisetujui int
}

// RekapPengajuanObat adalah ringkasan agregat pengajuan obat kabupaten sebagai dasar pengajuan Dinkes dan GFK.
type RekapPengajuanObat struct {
	Bulan          string
	JmlDiajukan    int
	JmlDisetujui   int
	JmlBelum       int
	TotalJenisObat int
	TotalJenisNol  int
	TotalDiminta   int
	TotalDisetujui int
	TotalKurangGFK int
	Obat           []BarisAgregatObat
	TopKurang      []BarisAgregatObat
	Unit           []BarisStatusUnit
}

// amanSel menetralkan awalan rumus spreadsheet pada ekspor Excel (selaras dengan apotek/laporan PR #274).
func amanSel(s string) string {
	t := strings.TrimLeft(s, " ")
	if t != "" && strings.ContainsRune("=+-@\t\r\n", rune(t[0])) {
		return "'" + s
	}
	return s
}

func (h *Handler) hitungRekapPengajuan(bulan string, now time.Time, tampilSemua bool) RekapPengajuanObat {
	rekap := RekapPengajuanObat{Bulan: bulan}
	perObat := map[string]*BarisAgregatObat{}

	for _, o := range h.obatGFK(now) {
		perObat[o.KFA] = &BarisAgregatObat{
			KFA:     o.KFA,
			Nama:    o.Nama,
			StokGFK: o.Total,
		}
	}

	for _, u := range h.lk.Units {
		bu := BarisStatusUnit{Unit: u}
		pg, ok := h.s.PengajuanLPLPO(u.ID, bulan)
		if ok {
			bu.Status = pg.Status
			bu.JmlItem = len(pg.Item)
			bu.TotalDiminta = pg.TotalDiminta()
			switch pg.Status {
			case apotek.StatusLPLPODisetujui:
				rekap.JmlDisetujui++
				bu.TotalDisetujui = pg.TotalDisetujui()
			case apotek.StatusLPLPODiajukan:
				rekap.JmlDiajukan++
			default:
				rekap.JmlBelum++
			}
			for _, it := range pg.Item {
				kfa := strings.TrimSpace(it.KFA)
				if kfa == "" {
					continue
				}
				b := perObat[kfa]
				if b == nil {
					b = &BarisAgregatObat{KFA: kfa, Nama: it.Nama}
					perObat[kfa] = b
				} else if b.Nama == "" && it.Nama != "" {
					b.Nama = it.Nama
				}
				if it.Diminta > 0 || it.Disetujui > 0 {
					b.JmlPuskesmas++
				}
				b.TotalDiminta += it.Diminta
				switch pg.Status {
				case apotek.StatusLPLPODisetujui:
					b.TotalDisetujui += it.Disetujui
					b.Kebutuhan += it.Disetujui
				case apotek.StatusLPLPODiajukan:
					b.Kebutuhan += it.Diminta
				}
			}
		} else {
			rekap.JmlBelum++
		}
		rekap.TotalDiminta += bu.TotalDiminta
		rekap.TotalDisetujui += bu.TotalDisetujui
		rekap.Unit = append(rekap.Unit, bu)
	}

	var semuaObat []BarisAgregatObat
	for _, b := range perObat {
		if b.Kebutuhan > b.StokGFK {
			b.KurangGFK = b.Kebutuhan - b.StokGFK
		}
		if b.TotalDiminta == 0 && b.TotalDisetujui == 0 {
			rekap.TotalJenisNol++
			if !tampilSemua {
				continue
			}
		} else {
			rekap.TotalJenisObat++
		}
		rekap.TotalKurangGFK += b.KurangGFK
		semuaObat = append(semuaObat, *b)
	}

	sort.Slice(semuaObat, func(i, j int) bool {
		if semuaObat[i].KurangGFK != semuaObat[j].KurangGFK {
			return semuaObat[i].KurangGFK > semuaObat[j].KurangGFK
		}
		if semuaObat[i].Kebutuhan != semuaObat[j].Kebutuhan {
			return semuaObat[i].Kebutuhan > semuaObat[j].Kebutuhan
		}
		if semuaObat[i].Nama != semuaObat[j].Nama {
			return semuaObat[i].Nama < semuaObat[j].Nama
		}
		return semuaObat[i].KFA < semuaObat[j].KFA
	})
	rekap.Obat = semuaObat

	for _, b := range semuaObat {
		if b.KurangGFK <= 0 || len(rekap.TopKurang) >= 5 {
			break
		}
		rekap.TopKurang = append(rekap.TopKurang, b)
	}

	peringkat := func(st string) int {
		switch st {
		case apotek.StatusLPLPODisetujui:
			return 2
		case apotek.StatusLPLPODiajukan:
			return 1
		default:
			return 0
		}
	}
	sort.SliceStable(rekap.Unit, func(i, j int) bool {
		pi, pj := peringkat(rekap.Unit[i].Status), peringkat(rekap.Unit[j].Status)
		if pi != pj {
			return pi > pj
		}
		return rekap.Unit[i].Unit.Nama < rekap.Unit[j].Unit.Nama
	})

	return rekap
}

func (h *Handler) rekapPengajuan(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "Rekap pengajuan obat", "rekap-pengajuan")
	awal, pil := bulanDipilih(r.URL.Query().Get("bulan"), p.Now)
	p.Bulan, p.Pilihan = awal.Format("2006-01"), pil
	h.lihat(r, "rekap pengajuan obat GFK", p.Bulan)
	p.TampilSemua = r.URL.Query().Get("tampil") == "semua"
	buka := r.URL.Query().Get("buka")
	p.BukaObat = buka == "obat" || buka == "semua"
	p.BukaUnit = buka == "unit" || buka == "semua"
	rekap := h.hitungRekapPengajuan(p.Bulan, p.Now, p.TampilSemua)
	p.RekapObat = &rekap
	h.render(w, http.StatusOK, "gfk_rekap_pengajuan", p)
}

func buatRekapPengajuanXLSX(rekap RekapPengajuanObat) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	const sheetObat = "Ringkasan Obat"
	if err := f.SetSheetName("Sheet1", sheetObat); err != nil {
		return nil, fmt.Errorf("nama lembar obat: %w", err)
	}
	headerObat := []string{"No", "Kode KFA", "Nama Obat", "Jml Puskesmas", "Total Diminta", "Total Disetujui", "Kebutuhan Dasar", "Stok GFK Layak", "Estimasi Kurang Pengadaan"}
	for i, hdr := range headerObat {
		sel, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return nil, fmt.Errorf("sel header obat: %w", err)
		}
		if err := f.SetCellStr(sheetObat, sel, hdr); err != nil {
			return nil, fmt.Errorf("tulis header obat: %w", err)
		}
	}
	for idx, b := range rekap.Obat {
		row := idx + 2
		teks := []struct {
			col int
			val string
		}{
			{2, amanSel(b.KFA)},
			{3, amanSel(b.Nama)},
		}
		angka := []struct {
			col int
			val int
		}{
			{1, idx + 1},
			{4, b.JmlPuskesmas},
			{5, b.TotalDiminta},
			{6, b.TotalDisetujui},
			{7, b.Kebutuhan},
			{8, b.StokGFK},
			{9, b.KurangGFK},
		}
		for _, t := range teks {
			sel, err := excelize.CoordinatesToCellName(t.col, row)
			if err != nil {
				return nil, fmt.Errorf("sel teks obat: %w", err)
			}
			if err := f.SetCellStr(sheetObat, sel, t.val); err != nil {
				return nil, fmt.Errorf("tulis teks obat: %w", err)
			}
		}
		for _, a := range angka {
			sel, err := excelize.CoordinatesToCellName(a.col, row)
			if err != nil {
				return nil, fmt.Errorf("sel angka obat: %w", err)
			}
			if err := f.SetCellInt(sheetObat, sel, int64(a.val)); err != nil {
				return nil, fmt.Errorf("tulis angka obat: %w", err)
			}
		}
	}

	const sheetUnit = "Status Puskesmas"
	if _, err := f.NewSheet(sheetUnit); err != nil {
		return nil, fmt.Errorf("lembar status puskesmas: %w", err)
	}
	headerUnit := []string{"No", "ID Unit", "Nama Puskesmas", "Status Pengajuan", "Jenis Obat Diajukan", "Total Diminta", "Total Disetujui"}
	for i, hdr := range headerUnit {
		sel, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return nil, fmt.Errorf("sel header unit: %w", err)
		}
		if err := f.SetCellStr(sheetUnit, sel, hdr); err != nil {
			return nil, fmt.Errorf("tulis header unit: %w", err)
		}
	}
	for idx, u := range rekap.Unit {
		row := idx + 2
		statusLabel := "Belum diajukan"
		switch u.Status {
		case apotek.StatusLPLPODisetujui:
			statusLabel = "Disetujui"
		case apotek.StatusLPLPODiajukan:
			statusLabel = "Diajukan"
		}
		for _, t := range []struct {
			col int
			val string
		}{
			{2, amanSel(u.Unit.ID)},
			{3, amanSel(u.Unit.Nama)},
			{4, amanSel(statusLabel)},
		} {
			sel, err := excelize.CoordinatesToCellName(t.col, row)
			if err != nil {
				return nil, fmt.Errorf("sel teks unit: %w", err)
			}
			if err := f.SetCellStr(sheetUnit, sel, t.val); err != nil {
				return nil, fmt.Errorf("tulis teks unit: %w", err)
			}
		}
		for _, a := range []struct {
			col int
			val int
		}{
			{1, idx + 1},
			{5, u.JmlItem},
			{6, u.TotalDiminta},
			{7, u.TotalDisetujui},
		} {
			sel, err := excelize.CoordinatesToCellName(a.col, row)
			if err != nil {
				return nil, fmt.Errorf("sel angka unit: %w", err)
			}
			if err := f.SetCellInt(sheetUnit, sel, int64(a.val)); err != nil {
				return nil, fmt.Errorf("tulis angka unit: %w", err)
			}
		}
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, fmt.Errorf("tulis excel rekap pengajuan: %w", err)
	}
	return buf.Bytes(), nil
}

func (h *Handler) rekapPengajuanXLSX(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "Rekap pengajuan obat", "rekap-pengajuan")
	awal, _ := bulanDipilih(r.URL.Query().Get("bulan"), p.Now)
	bulan := awal.Format("2006-01")
	// Ekspor resmi selalu memakai standar zero reporting (sertakan baris bernilai 0).
	rekap := h.hitungRekapPengajuan(bulan, p.Now, true)
	data, err := buatRekapPengajuanXLSX(rekap)
	if err != nil {
		log.Printf("gfk: ekspor excel rekap pengajuan %s: %v", bulan, err)
		http.Error(w, "Berkas Excel belum dapat dibuat. Coba lagi.", http.StatusInternalServerError)
		return
	}
	h.lk.Catat(h.oleh(r), "EXPORT_DATA rekap pengajuan obat", bulan)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="rekap-pengajuan-obat-`+bulan+`.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil {
		log.Printf("gfk: tulis respons excel rekap pengajuan: %v", err)
	}
}
