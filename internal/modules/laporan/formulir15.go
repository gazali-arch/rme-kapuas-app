package laporan

import (
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/ekspor"
	"github.com/xuri/excelize/v2"
)

// Formulir 15 Laporan Bulanan Data Kematian di Puskesmas. Formulir ini berisi data per orang (by name by address)
// sesuai lampiran. Identitas lengkap hanya untuk peran yang memegang izin identitas pasien pada lingkup Puskesmas;
// selain itu (Admin Puskesmas, Dinkes, lingkup kabupaten) nama, NIK, dan alamat disamarkan (AGENTS 3.2). Setiap
// tampilan dan unduhan dicatat di jejak aktivitas.

// BarisF15 adalah satu kematian.
type BarisF15 struct {
	NIK, Nama, Alamat, Umur, JK, Tempat, Diagnosa, ICD string
	Tanggal                                            time.Time
}

// boleh menampilkan identitas lengkap.
func identitasPenuh(r *http.Request, l Lingkup) bool {
	sess, ok := auth.FromContext(r.Context())
	return ok && auth.Boleh(sess.Aktif.Peran, auth.IzinIdentitas) && l.Kode != "kab"
}

func (h *Handler) kecamatan(desa string) string {
	for _, d := range h.rj.Lk.Desa {
		if d.Nama == desa {
			return d.Kecamatan
		}
	}
	return ""
}

// umurTahunF15 menulis umur menurut ulang tahun terakhir (Tabel 15 butir 1), jadi bayi di bawah 1 tahun tertulis
// "0 th". Pasien tanpa tanggal lahir memakai umur perkiraan.
func umurTahunF15(p loket.Pasien, tgl time.Time) string {
	if p.TglLahir.IsZero() {
		return p.Umur(tgl)
	}
	return strconv.Itoa(umurPenuh(p.TglLahir, tgl.In(loket.WIB), "tahun")) + " th"
}

// HitungF15 menyusun daftar kematian lingkup pada bulan: pemeriksaan selesai dengan cara keluar "Meninggal".
// samarSensitif menyamarkan baris sensitif (TB, HIV, jiwa berat, poli sensitif) hanya dengan karakter awal, termasuk
// diagnosisnya, untuk peran non-klinis; baris biasa tidak berubah. Baris dianggap sensitif juga bila pasiennya pernah
// punya kunjungan sensitif di Puskesmas mana pun (sama seperti rekap kunjungan rumah), sebab diagnosis kunjungan
// meninggal bisa berbeda dari penyakit sensitif yang dideritanya.
func (h *Handler) HitungF15(l Lingkup, awal time.Time, penuh, samarSensitif bool) []BarisF15 {
	var out []BarisF15
	riwayat := map[string]bool{} // cache per pasien: pernah punya kunjungan sensitif di Puskesmas mana pun
	for _, b := range h.kunjungan(l, awal, awal.AddDate(0, 1, 0)) {
		e := h.rj.Get(b.K.ID)
		if !e.Selesai || e.Fields["cara_keluar"] != "Meninggal" {
			continue
		}
		x := BarisF15{Umur: umurTahunF15(b.P, b.K.Daftar), JK: b.P.JK, Tanggal: e.SelesaiAt.In(loket.WIB),
			Tempat: h.rj.Lk.UnitByID(h.rj.Lk.UnitKunjungan(b.K.ID)).Nama + " (" + b.Poli.Nama + ")"}
		desa := "Desa " + b.P.Desa + ", Kec. " + h.kecamatan(b.P.Desa) + ", Kab. Kapuas, Kalimantan Tengah"
		sensitif := samarSensitif && (b.Poli.Sensitif || DxSensitif(e.Dx) || h.riwayatSensitif(b.K.PasienID, riwayat))
		switch {
		case sensitif:
			x.NIK, x.Nama = loket.SamarkanNIKAwal(b.P.NIK), loket.SamarkanNamaAwal(b.P.Nama)
			x.Alamat = loket.SamarkanAlamatAwal(b.P.Alamat + ", " + desa)
			x.Tempat = h.rj.Lk.UnitByID(h.rj.Lk.UnitKunjungan(b.K.ID)).Nama + " (" + b.Poli.NamaPublik() + ")"
			x.Diagnosa, x.ICD = teksDiagnosisSensitif, "—"
			out = append(out, x)
			continue
		case penuh:
			x.NIK, x.Nama, x.Alamat = b.P.NIK, b.P.Nama, b.P.Alamat+", "+desa
		default:
			x.NIK, x.Nama, x.Alamat = b.P.NIKMask(), b.P.NamaSamar(), desa
		}
		if len(e.Dx) > 0 {
			x.Diagnosa, x.ICD = e.Dx[0].Display, e.Dx[0].Kode
		}
		out = append(out, x)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Tanggal.Before(out[j].Tanggal) })
	return out
}

type f15Page struct {
	pageBase
	Lingkup        Lingkup
	Lingkups       []PilihanLingkup
	Kueri          string
	Baris          []BarisF15
	Penuh          bool
	Bulan, Periode string
	Berjalan       bool
	Pilihan        []struct{ Nilai, Label string }
}

func (h *Handler) formulir15(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Formulir 15 Laporan Bulanan Data Kematian di Puskesmas")
	b.Tab = BagianPMK
	awal := bulanLaporan(r.URL.Query().Get("bulan"), b.Now)
	d := f15Page{pageBase: b, Bulan: awal.Format("2006-01"), Periode: periode(awal), Pilihan: h.pilihanBulan(b.Now),
		Berjalan: awal.Month() == b.Now.Month() && awal.Year() == b.Now.Year()}
	d.Lingkup, d.Lingkups = h.lingkup(r, b.Unit)
	d.Kueri = kueri(d.Bulan, d.Lingkup)
	d.Penuh = identitasPenuh(r, d.Lingkup)
	d.Baris = h.HitungF15(d.Lingkup, awal, d.Penuh, samarkanSensitif(r))
	jenis := "samar"
	if d.Penuh {
		jenis = "lengkap"
	}
	if !h.catatKeras(w, r, h.olehLingkup(r, b.Unit.ID, d.Lingkup.Kode), "VIEW Formulir 15 data kematian ("+jenis+")", b.Unit.ID+" "+d.Bulan+" "+d.Lingkup.Kode) {
		return
	}
	if err := h.r.Render(w, http.StatusOK, "laporan_f15", "layout", d); err != nil {
		log.Printf("render laporan_f15: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func (h *Handler) formulir15XLSX(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Formulir 15")
	awal := bulanLaporan(r.URL.Query().Get("bulan"), b.Now)
	lk, _ := h.lingkup(r, b.Unit)
	penuh := identitasPenuh(r, lk)
	data, err := BuatXLSXF15(lk.Label, periode(awal), h.HitungF15(lk, awal, penuh, samarkanSensitif(r)))
	if err != nil {
		log.Printf("Formulir 15 xlsx: %v", err)
		http.Error(w, "Formulir 15 belum dapat disusun. Coba lagi.", http.StatusInternalServerError)
		return
	}
	jenis := "samar"
	if penuh {
		jenis = "lengkap"
	}
	if !h.catatKeras(w, r, h.olehLingkup(r, b.Unit.ID, lk.Kode), "EXPORT_DATA Formulir 15 data kematian ("+jenis+")", b.Unit.ID+" "+awal.Format("2006-01")+" "+lk.Kode) {
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="formulir-15-`+b.Unit.ID+"-"+awal.Format("2006-01")+`.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil { // #nosec G705 -- arsip XLSX biner (Content-Type spreadsheetml, nosniff), bukan HTML
		log.Printf("tulis Formulir 15 xlsx: %v", err)
	}
}

// BuatXLSXF15 menyusun workbook Formulir 15 dengan kolom sesuai lampiran.
func BuatXLSXF15(unit, per string, baris []BarisF15) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	const sheet = "Formulir 15"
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
	if err := tulis(1, 1, "Formulir 15 Laporan Bulanan Data Kematian di Puskesmas · "+unit+" · "+per); err != nil {
		return nil, err
	}
	header := []string{"No.", "NIK", "Nama", "Alamat lengkap", "Umur", "L/P", "Tanggal meninggal", "Tempat meninggal", "Sebab dasar kematian: diagnosa", "Kode ICD 10"}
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
		for c, v := range []string{strconv.Itoa(i + 1), x.NIK, x.Nama, x.Alamat, x.Umur, x.JK, x.Tanggal.Format("02-01-2006"), x.Tempat, x.Diagnosa, x.ICD} {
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
