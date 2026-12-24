package apotek

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/impor"
	"github.com/xuri/excelize/v2"
)

// Judul kolom template Excel impor stok obat (dipakai GFK dan Apotek Puskesmas).
const (
	KolomNamaObat = "Nama obat"
	KolomKFAObat  = "Kode KFA (opsional)"
	KolomBatch    = "Nomor batch"
	KolomED       = "Tanggal kedaluwarsa (YYYY-MM-DD)"
	KolomJumlah   = "Jumlah"
	KolomSumber   = "Sumber"
	KolomDokumen  = "Nomor dokumen (opsional)"
)

var kolomTemplatStok = []string{
	KolomNamaObat, KolomKFAObat, KolomBatch, KolomED, KolomJumlah, KolomSumber, KolomDokumen,
}

var kolomWajibImporStok = []string{
	KolomNamaObat, KolomBatch, KolomED, KolomJumlah,
}

// BuatTemplatStok menyusun berkas template Excel (.xlsx) untuk impor stok obat GFK atau Apotek Puskesmas.
// Seluruh kolom memakai format teks ("@") agar Excel tidak mengubah kode KFA atau tanggal menjadi angka.
func BuatTemplatStok(judulUnit string) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	const lembar = "Data"
	if err := f.SetSheetName("Sheet1", lembar); err != nil {
		return nil, fmt.Errorf("nama lembar template stok: %w", err)
	}
	tebal, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, NumFmt: 49})
	if err != nil {
		return nil, fmt.Errorf("gaya judul template stok: %w", err)
	}
	teks, err := f.NewStyle(&excelize.Style{NumFmt: 49})
	if err != nil {
		return nil, fmt.Errorf("gaya teks template stok: %w", err)
	}
	for i, j := range kolomTemplatStok {
		sel, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return nil, fmt.Errorf("sel template stok: %w", err)
		}
		if err := f.SetCellStr(lembar, sel, j); err != nil {
			return nil, fmt.Errorf("tulis judul template stok: %w", err)
		}
		col, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return nil, fmt.Errorf("kolom template stok: %w", err)
		}
		if err := f.SetColStyle(lembar, col, teks); err != nil {
			return nil, fmt.Errorf("format kolom template stok: %w", err)
		}
		lebar := 22.0
		if i == 0 {
			lebar = 34.0
		}
		if err := f.SetColWidth(lembar, col, col, lebar); err != nil {
			return nil, fmt.Errorf("lebar kolom template stok: %w", err)
		}
		if err := f.SetCellStyle(lembar, sel, sel, tebal); err != nil {
			return nil, fmt.Errorf("gaya sel judul template stok: %w", err)
		}
	}
	// Satu baris contoh yang aman dihapus/ditimpa oleh petugas.
	contoh := []string{"Paracetamol 500 mg tablet", "", "CONTOH-01", "2027-12-31", "100", "GFK Kabupaten", "FKT-001"}
	for i, v := range contoh {
		sel, err := excelize.CoordinatesToCellName(i+1, 2)
		if err != nil {
			return nil, fmt.Errorf("sel contoh template stok: %w", err)
		}
		if err := f.SetCellStr(lembar, sel, v); err != nil {
			return nil, fmt.Errorf("tulis contoh template stok: %w", err)
		}
	}
	if _, err := f.NewSheet("Petunjuk"); err != nil {
		return nil, fmt.Errorf("lembar petunjuk template stok: %w", err)
	}
	petunjuk := []string{
		"Template impor stok obat SIKDA-RME Kab. Kapuas — " + judulUnit + ".",
		"Isi lembar Data mulai baris 2 (hapus atau ganti baris contoh). Jangan mengubah judul kolom.",
		"Pengisian longgar: Kode KFA boleh dikosongkan. Jika kosong atau tidak ditemukan di katalog resmi, obat tetap diimpor dan ditandai 'Perlu konfirmasi' agar bisa dilengkapi lewat edit cepat klik 2x.",
		"Nomor batch: 1–30 karakter (huruf, angka, titik, garis miring, atau tanda hubung).",
		"Tanggal kedaluwarsa: YYYY-MM-DD (mis. 2027-12-31), atau DD/MM/YYYY. Obat yang sudah lewat ED ditolak.",
		"Jumlah: bilangan bulat 1 sampai 100.000.",
		"Sumber: " + strings.Join(SumberPenerimaan, " / ") + ". Jika kosong, otomatis diisi 'Lainnya' dengan peringatan kuning.",
		"Ukuran berkas maksimal 5 MB (.xlsx). Tanpa data pasien.",
	}
	for i, p := range petunjuk {
		if err := f.SetCellStr("Petunjuk", fmt.Sprintf("A%d", i+1), p); err != nil {
			return nil, fmt.Errorf("tulis petunjuk template stok: %w", err)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, fmt.Errorf("tulis template stok: %w", err)
	}
	return buf.Bytes(), nil
}

// BacaTanggalStok membaca tanggal YYYY-MM-DD, DD/MM/YYYY, 2/1/2006, atau DD-MM-YYYY (WIB).
func BacaTanggalStok(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, f := range []string{"2006-01-02", "02/01/2006", "2/1/2006", "02-01-2006"} {
		if t, err := time.ParseInLocation(f, s, loket.WIB); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// BarisImporStok adalah satu baris pratinjau hasil pembacaan berkas Excel stok.
type BarisImporStok struct {
	Nomor        int
	Nama         string
	KFA          string
	Batch        string
	ED           string
	Jumlah       int
	JumlahTeks   string
	Sumber       string
	Status       string // "hijau", "kuning", "merah"
	BolehDiimpor bool
	Pesan        []string
	Data         PenerimaanStok
}

// HasilImporStok merangkum hasil dry-run impor Excel stok obat.
type HasilImporStok struct {
	NamaBerkas   string
	Baris        []BarisImporStok
	JumlahHijau  int
	JumlahKuning int
	JumlahMerah  int
	JumlahSiap   int
}

type pencatatImporStok struct {
	s    *Store
	oleh audit.Pelaku
	unit string
}

func (p pencatatImporStok) CatatImpor(_ context.Context, e impor.EntriAudit) error {
	p.s.rj.Lk.Catat(p.oleh, fmt.Sprintf("%s pratinjau stok berkas=%q hijau=%d kuning=%d merah=%d",
		e.Aksi, e.NamaBerkas, e.JumlahHijau, e.JumlahKuning, e.JumlahMerah), p.unit)
	return nil
}

// PesanGalatImpor menerjemahkan galat pembacaan berkas Excel ke kalimat bahasa Indonesia yang aman.
func PesanGalatImpor(err error) string {
	var kurang *impor.KekuranganKolomError
	switch {
	case errors.As(err, &kurang):
		return "Kolom wajib tidak ada: " + strings.Join(kurang.Kolom, "; ") + ". Pakai template resmi dari halaman ini."
	case errors.Is(err, impor.ErrEkstensiTidakDidukung):
		return "Berkas harus berekstensi .xlsx (template resmi dari halaman ini)."
	case errors.Is(err, impor.ErrBerkasTerlaluBesar):
		return "Ukuran berkas lebih dari 5 MB. Bagi menjadi beberapa berkas."
	case errors.Is(err, impor.ErrBukanXLSX):
		return "Berkas bukan Excel .xlsx yang sah."
	case errors.Is(err, impor.ErrTanpaBarisData):
		return "Berkas belum berisi data (mulai isi dari baris 2)."
	case strings.Contains(err.Error(), "judul kolom"):
		return "Judul kolom kosong atau berulang. Pakai template resmi tanpa mengubah judul kolom."
	}
	return ""
}

// PratinjauImporStok memvalidasi workbook Excel secara longgar (dry-run Hijau/Kuning/Merah) tanpa menyimpan stok.
func (s *Store) PratinjauImporStok(ctx context.Context, r io.Reader, namaBerkas, unit, olehNama string, now time.Time, oleh audit.Pelaku) (HasilImporStok, error) {
	siap := map[int]PenerimaanStok{}
	terlihat := map[string]PenerimaanStok{}
	hariIni := hariKe(now)
	sumberSah := map[string]bool{}
	for _, x := range SumberPenerimaan {
		sumberSah[x] = true
	}

	validasi := func(b impor.Baris) []impor.PesanSel {
		var out []impor.PesanSel
		galat := func(kolom, pesan string) {
			if _, ok := b.Sel[kolom]; !ok {
				kolom = KolomNamaObat
			}
			out = append(out, impor.PesanSel{Kolom: kolom, Tingkat: impor.TingkatGalat, Pesan: pesan})
		}
		peringatan := func(kolom, pesan string) {
			if _, ok := b.Sel[kolom]; !ok {
				kolom = KolomNamaObat
			}
			out = append(out, impor.PesanSel{Kolom: kolom, Tingkat: impor.TingkatPeringatan, Pesan: pesan})
		}

		nama := strings.Join(strings.Fields(b.Sel[KolomNamaObat]), " ")
		kfa := strings.TrimSpace(b.Sel[KolomKFAObat])
		batch := strings.ToUpper(strings.TrimSpace(b.Sel[KolomBatch]))
		edRaw := strings.TrimSpace(b.Sel[KolomED])
		jmlRaw := strings.TrimSpace(b.Sel[KolomJumlah])
		sumber := strings.TrimSpace(b.Sel[KolomSumber])
		dok := strings.TrimSpace(b.Sel[KolomDokumen])

		if nama == "" {
			galat(KolomNamaObat, "Nama obat wajib diisi.")
		} else if utf8.RuneCountInString(nama) > 150 {
			nama = string([]rune(nama)[:150])
			peringatan(KolomNamaObat, "Nama obat dipotong menjadi 150 karakter.")
		}

		// Aturan Zali: kode KFA hanya dari katalog resmi; jika kosong atau tidak ada di katalog,
		// biarkan kosong dan tandai "perlu konfirmasi" (peringatan kuning, tetap boleh diimpor).
		if kfa != "" {
			if _, ok := s.rj.Cat.Obat(kfa); !ok {
				kfa = ""
				peringatan(KolomKFAObat, "Kode KFA tidak ada di katalog resmi; disimpan kosong (perlu konfirmasi).")
			}
		} else if nama != "" {
			ketemu := false
			for _, o := range s.rj.Cat.CariObat(nama, 5) {
				if strings.EqualFold(strings.Join(strings.Fields(o.Nama), " "), nama) {
					kfa = o.Kode
					ketemu = true
					break
				}
			}
			if !ketemu {
				peringatan(KolomKFAObat, "Kode KFA kosong; ditandai perlu konfirmasi dan dapat dilengkapi lewat edit cepat klik 2x.")
			}
		}

		if !reBatch.MatchString(batch) {
			galat(KolomBatch, "Nomor batch harus 1–30 karakter (huruf, angka, titik, garis miring, atau tanda hubung).")
		}

		ed, okED := BacaTanggalStok(edRaw)
		if !okED {
			galat(KolomED, "Tanggal kedaluwarsa harus YYYY-MM-DD atau DD/MM/YYYY.")
		} else if hariKe(ed) < hariIni {
			galat(KolomED, "Tanggal kedaluwarsa sudah lewat; obat kedaluwarsa tidak boleh diimpor.")
		}

		jumlah, errJml := strconv.Atoi(jmlRaw)
		if errJml != nil || jumlah < 1 || jumlah > 100_000 {
			galat(KolomJumlah, "Jumlah harus bilangan bulat 1 sampai 100.000.")
		}

		if sumber == "" || !sumberSah[sumber] {
			if sumber != "" {
				peringatan(KolomSumber, "Sumber tidak dikenal; otomatis diganti 'Lainnya'.")
			} else {
				peringatan(KolomSumber, "Sumber kosong; otomatis diisi 'Lainnya'.")
			}
			sumber = "Lainnya"
		}
		if utf8.RuneCountInString(dok) > 40 {
			dok = string([]rune(dok)[:40])
			peringatan(KolomDokumen, "Nomor dokumen dipotong menjadi 40 karakter.")
		}

		kunci := kfa + "|" + batch
		if prev, ada := terlihat[kunci]; ada && batch != "" && okED {
			if kfa == "" && !strings.EqualFold(prev.Nama, nama) {
				galat(KolomBatch, "Nomor batch sudah dipakai obat lain tanpa kode KFA di berkas ini.")
			} else if hariKe(prev.ED) != hariKe(ed) {
				galat(KolomED, "Tanggal kedaluwarsa berbeda untuk batch yang sama di berkas ini.")
			}
		}

		adaGalat := false
		for _, p := range out {
			if p.Tingkat == impor.TingkatGalat {
				adaGalat = true
				break
			}
		}
		if !adaGalat {
			y, m, d := ed.Date()
			q := PenerimaanStok{
				Unit: unit, KFA: kfa, Nama: nama, Batch: batch,
				ED: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Jumlah: jumlah,
				Sumber: sumber, Dokumen: dok, OlehNama: olehNama, IzinkanTanpaKFA: true,
			}
			siap[b.Nomor] = q
			terlihat[kunci] = q
		}
		return out
	}

	hasil, err := impor.Pratinjau(ctx, r, namaBerkas, impor.Opsi{
		Templat:       impor.Templat{KolomWajib: kolomWajibImporStok},
		ValidasiBaris: validasi,
		Pencatat:      pencatatImporStok{s: s, oleh: oleh, unit: unit},
	})
	if err != nil {
		return HasilImporStok{}, fmt.Errorf("pratinjau impor stok: %w", err)
	}

	out := HasilImporStok{
		NamaBerkas:   hasil.NamaBerkas,
		JumlahHijau:  hasil.JumlahHijau,
		JumlahKuning: hasil.JumlahKuning,
		JumlahMerah:  hasil.JumlahMerah,
		Baris:        make([]BarisImporStok, 0, len(hasil.Baris)),
	}
	for _, hb := range hasil.Baris {
		bi := BarisImporStok{
			Nomor:        hb.Nomor,
			Nama:         strings.TrimSpace(hb.Sel[KolomNamaObat]),
			KFA:          strings.TrimSpace(hb.Sel[KolomKFAObat]),
			Batch:        strings.ToUpper(strings.TrimSpace(hb.Sel[KolomBatch])),
			ED:           strings.TrimSpace(hb.Sel[KolomED]),
			JumlahTeks:   strings.TrimSpace(hb.Sel[KolomJumlah]),
			Sumber:       strings.TrimSpace(hb.Sel[KolomSumber]),
			Status:       string(hb.Status),
			BolehDiimpor: hb.BolehDiimpor,
		}
		for _, p := range hb.PesanPerSel {
			bi.Pesan = append(bi.Pesan, p.Pesan)
		}
		if q, ok := siap[hb.Nomor]; ok && hb.BolehDiimpor {
			bi.Data = q
			bi.Nama, bi.KFA, bi.Batch, bi.Jumlah, bi.Sumber = q.Nama, q.KFA, q.Batch, q.Jumlah, q.Sumber
			bi.JumlahTeks = strconv.Itoa(q.Jumlah)
			bi.ED = q.ED.Format("2006-01-02")
			out.JumlahSiap++
		}
		out.Baris = append(out.Baris, bi)
	}
	return out, nil
}
