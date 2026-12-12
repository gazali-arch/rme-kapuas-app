// Package impor menyediakan pratinjau dry-run untuk berkas impor Excel.
package impor

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"
)

const (
	// BatasUkuranBerkas adalah batas ukuran berkas unggahan: 5 MiB.
	BatasUkuranBerkas int64 = 5 << 20
	// BatasUkuranEkstrak mencegah berkas ZIP terkompresi menghabiskan memori.
	batasUkuranEkstrak int64 = 50 << 20
	batasUkuranLembar  int64 = 8 << 20
)

var (
	// ErrEkstensiTidakDidukung menandai nama berkas yang bukan .xlsx.
	ErrEkstensiTidakDidukung = errors.New("ekstensi berkas bukan .xlsx")
	// ErrBerkasTerlaluBesar menandai unggahan yang melampaui batas.
	ErrBerkasTerlaluBesar = errors.New("ukuran berkas melebihi 5 MiB")
	// ErrBukanXLSX menandai berkas yang bukan paket OOXML workbook yang valid.
	ErrBukanXLSX = errors.New("berkas bukan workbook XLSX yang valid")
	// ErrTanpaBarisData menandai workbook tanpa baris data.
	ErrTanpaBarisData = errors.New("workbook tidak memiliki baris data")
)

// Status menunjukkan hasil validasi satu baris.
type Status string

const (
	// StatusHijau berarti baris siap diimpor.
	StatusHijau Status = "hijau"
	// StatusKuning berarti baris memiliki peringatan tetapi boleh diimpor.
	StatusKuning Status = "kuning"
	// StatusMerah berarti baris ditolak dan tidak boleh diimpor.
	StatusMerah Status = "merah"
)

// Tingkat menunjukkan tingkat keparahan pesan validasi per sel.
type Tingkat string

const (
	// TingkatPeringatan menghasilkan status kuning.
	TingkatPeringatan Tingkat = "peringatan"
	// TingkatGalat menghasilkan status merah.
	TingkatGalat Tingkat = "galat"
)

// Templat mendefinisikan nama kolom yang harus tersedia pada baris pertama.
// Daftar kolom diberikan oleh pemanggil agar paket ini tidak menebak format
// template klinis yang belum ditetapkan.
type Templat struct {
	KolomWajib []string
}

// Baris berisi nomor baris Excel dan nilai sel berdasarkan judul kolom.
type Baris struct {
	Nomor int
	Sel   map[string]string
}

// PesanSel menunjukkan masalah atau peringatan pada satu kolom.
type PesanSel struct {
	Kolom   string
	Tingkat Tingkat
	Pesan   string
}

// HasilBaris berisi hasil dry-run untuk satu baris data.
type HasilBaris struct {
	Nomor        int
	Sel          map[string]string
	Status       Status
	PesanPerSel  []PesanSel
	BolehDiimpor bool
}

// KunciDuplikat adalah identitas anti-duplikasi yang dibentuk pemanggil.
// Tanggal disimpan sebagai string agar format dan interpretasinya tetap milik
// pemanggil (misalnya YYYY-MM-DD).
type KunciDuplikat struct {
	PatientID    string
	Tanggal      string
	FacilityID   string
	ActivityType string
}

// PencariDuplikat memeriksa kunci yang persis diberikan pemanggil.
type PencariDuplikat interface {
	Ada(ctx context.Context, kunci KunciDuplikat) (bool, error)
}

// PencatatImpor menerima jejak impor tanpa data baris atau identitas pasien.
type PencatatImpor interface {
	CatatImpor(ctx context.Context, entri EntriAudit) error
}

// EntriAudit berisi metadata minimum untuk audit IMPORT_EXCEL.
type EntriAudit struct {
	Aksi         string
	NamaBerkas   string
	JumlahHijau  int
	JumlahKuning int
	JumlahMerah  int
}

// ValidasiBaris memvalidasi isi satu baris dan mengembalikan pesan per sel.
type ValidasiBaris func(Baris) []PesanSel

// EkstrakKunci menghasilkan kunci anti-duplikasi dari nilai satu baris.
type EkstrakKunci func(Baris) KunciDuplikat

// Opsi mengonfigurasi dry-run tanpa mengikat paket ke database atau UI.
type Opsi struct {
	Templat         Templat
	ValidasiBaris   ValidasiBaris
	EkstrakKunci    EkstrakKunci
	PencariDuplikat PencariDuplikat
	Pencatat        PencatatImpor
	KolomDuplikat   string
	// DirektoriSementara dapat diisi untuk mengarahkan berkas sementara.
	// Direktori harus sudah ada dan dapat ditulis.
	DirektoriSementara string
}

// HasilPratinjau berisi hasil dry-run dan ringkasan status per baris.
type HasilPratinjau struct {
	NamaBerkas   string
	Baris        []HasilBaris
	JumlahHijau  int
	JumlahKuning int
	JumlahMerah  int
}

// KekuranganKolomError menjelaskan kolom wajib yang tidak ditemukan.
type KekuranganKolomError struct {
	Kolom []string
}

func (e *KekuranganKolomError) Error() string {
	return fmt.Sprintf("kolom wajib tidak ditemukan: %s", strings.Join(e.Kolom, ", "))
}

// Pratinjau memvalidasi workbook dan menghasilkan dry-run per baris.
// Berkas masukan selalu ditampung sementara dengan batas ukuran, lalu direktori
// sementara beserta berkas yang dibuat Excelize dihapus sebelum audit dicatat.
func Pratinjau(ctx context.Context, sumber io.Reader, namaBerkas string, opsi Opsi) (hasil HasilPratinjau, err error) {
	if ctx == nil {
		return hasil, fmt.Errorf("konteks impor tidak tersedia")
	}
	if err := ctx.Err(); err != nil {
		return hasil, fmt.Errorf("impor dibatalkan: %w", err)
	}
	if sumber == nil {
		return hasil, fmt.Errorf("sumber berkas tidak tersedia")
	}
	nama := namaBerkasAman(namaBerkas)
	if strings.TrimSpace(nama) == "" {
		return hasil, fmt.Errorf("nama berkas kosong")
	}
	if !strings.EqualFold(filepath.Ext(nama), ".xlsx") {
		return hasil, fmt.Errorf("validasi nama berkas: %w", ErrEkstensiTidakDidukung)
	}
	kolomWajib, err := validasiTemplat(opsi.Templat)
	if err != nil {
		return hasil, fmt.Errorf("validasi template impor: %w", err)
	}
	if (opsi.EkstrakKunci == nil) != (opsi.PencariDuplikat == nil) {
		return hasil, fmt.Errorf("ekstraksi kunci dan pencari duplikat harus dipasok bersamaan")
	}
	if opsi.Pencatat == nil {
		return hasil, fmt.Errorf("pencatat audit IMPORT_EXCEL wajib dipasok")
	}
	if opsi.EkstrakKunci != nil && strings.TrimSpace(opsi.KolomDuplikat) == "" {
		return hasil, fmt.Errorf("kolom pesan duplikat wajib dipasok")
	}

	direktori, err := os.MkdirTemp(opsi.DirektoriSementara, "rme-impor-")
	if err != nil {
		return hasil, fmt.Errorf("buat direktori sementara impor: %w", err)
	}
	direktoriAda := true
	defer func() {
		if !direktoriAda {
			return
		}
		if hapusErr := os.RemoveAll(direktori); hapusErr != nil {
			errHapus := fmt.Errorf("hapus berkas sementara impor: %w", hapusErr)
			if err == nil {
				err = errHapus
			} else {
				err = errors.Join(err, errHapus)
			}
		}
	}()

	data, err := tampungBerkas(sumber, direktori)
	if err != nil {
		return hasil, err
	}
	namaLembar, err := lembarKerjaPertama(data)
	if err != nil {
		return hasil, fmt.Errorf("periksa struktur XLSX: %w", err)
	}
	hasil, err = pratinjauWorkbook(ctx, data, direktori, nama, namaLembar, kolomWajib, opsi)
	if err != nil {
		return HasilPratinjau{}, err
	}

	if hapusErr := os.RemoveAll(direktori); hapusErr != nil {
		return HasilPratinjau{}, fmt.Errorf("hapus berkas sementara impor: %w", hapusErr)
	}
	direktoriAda = false

	entri := EntriAudit{
		Aksi:         "IMPORT_EXCEL",
		NamaBerkas:   nama,
		JumlahHijau:  hasil.JumlahHijau,
		JumlahKuning: hasil.JumlahKuning,
		JumlahMerah:  hasil.JumlahMerah,
	}
	if err := opsi.Pencatat.CatatImpor(ctx, entri); err != nil {
		return HasilPratinjau{}, fmt.Errorf("catat audit IMPORT_EXCEL: %w", err)
	}
	return hasil, nil
}

func namaBerkasAman(nama string) string {
	return filepath.Base(strings.ReplaceAll(nama, `\`, `/`))
}

func validasiTemplat(templat Templat) ([]string, error) {
	if len(templat.KolomWajib) == 0 {
		return nil, fmt.Errorf("templat harus memiliki setidaknya satu kolom wajib")
	}
	kolom := make([]string, 0, len(templat.KolomWajib))
	terlihat := make(map[string]struct{}, len(templat.KolomWajib))
	for _, nama := range templat.KolomWajib {
		normal := strings.TrimSpace(nama)
		if normal == "" {
			return nil, fmt.Errorf("nama kolom wajib kosong")
		}
		if _, ada := terlihat[normal]; ada {
			return nil, fmt.Errorf("nama kolom wajib %q berulang", normal)
		}
		terlihat[normal] = struct{}{}
		kolom = append(kolom, normal)
	}
	return kolom, nil
}

func tampungBerkas(sumber io.Reader, direktori string) (data []byte, err error) {
	berkas, err := os.CreateTemp(direktori, "unggahan-*.xlsx")
	if err != nil {
		return nil, fmt.Errorf("buat berkas sementara unggahan: %w", err)
	}
	defer func() {
		if tutupErr := berkas.Close(); tutupErr != nil {
			errTutup := fmt.Errorf("tutup berkas sementara unggahan: %w", tutupErr)
			if err == nil {
				err = errTutup
			} else {
				err = errors.Join(err, errTutup)
			}
		}
	}()

	n, err := io.Copy(berkas, io.LimitReader(sumber, BatasUkuranBerkas+1))
	if err != nil {
		return nil, fmt.Errorf("simpan unggahan sementara: %w", err)
	}
	if n > BatasUkuranBerkas {
		return nil, fmt.Errorf("validasi ukuran berkas: %w", ErrBerkasTerlaluBesar)
	}
	if n < 4 {
		return nil, fmt.Errorf("validasi format berkas: %w", ErrBukanXLSX)
	}
	if _, err := berkas.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("posisikan ulang berkas sementara: %w", err)
	}
	data, err = io.ReadAll(berkas)
	if err != nil {
		return nil, fmt.Errorf("baca berkas sementara: %w", err)
	}
	if !bytes.HasPrefix(data, []byte{'P', 'K', 3, 4}) {
		return nil, fmt.Errorf("validasi magic bytes OOXML: %w", ErrBukanXLSX)
	}
	return data, nil
}

type workbookXML struct {
	Sheets []struct {
		Name  string `xml:"name,attr"`
		RelID string `xml:"id,attr"`
	} `xml:"sheets>sheet"`
}

type relationshipsXML struct {
	Items []struct {
		ID   string `xml:"Id,attr"`
		Type string `xml:"Type,attr"`
	} `xml:"Relationship"`
}

func lembarKerjaPertama(data []byte) (string, error) {
	arsip, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("baca kontainer ZIP: %w", errors.Join(ErrBukanXLSX, err))
	}
	berkas := make(map[string]*zip.File, len(arsip.File))
	var total uint64
	for _, anggota := range arsip.File {
		if anggota.UncompressedSize64 > uint64(batasUkuranEkstrak)-total {
			return "", fmt.Errorf("ukuran konten ekstrak melebihi batas: %w", ErrBukanXLSX)
		}
		total += anggota.UncompressedSize64
		berkas[anggota.Name] = anggota
	}
	for _, wajib := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels"} {
		if _, ada := berkas[wajib]; !ada {
			return "", fmt.Errorf("bagian OOXML %q tidak ditemukan: %w", wajib, ErrBukanXLSX)
		}
	}

	var workbook workbookXML
	if err := bacaXML(berkas["xl/workbook.xml"], &workbook); err != nil {
		return "", fmt.Errorf("baca metadata workbook: %w", errors.Join(ErrBukanXLSX, err))
	}
	var hubungan relationshipsXML
	if err := bacaXML(berkas["xl/_rels/workbook.xml.rels"], &hubungan); err != nil {
		return "", fmt.Errorf("baca relasi workbook: %w", errors.Join(ErrBukanXLSX, err))
	}
	tipeRelasi := make(map[string]string, len(hubungan.Items))
	for _, relasi := range hubungan.Items {
		tipeRelasi[relasi.ID] = relasi.Type
	}
	for _, lembar := range workbook.Sheets {
		if strings.HasSuffix(tipeRelasi[lembar.RelID], "/worksheet") && strings.TrimSpace(lembar.Name) != "" {
			return lembar.Name, nil
		}
	}
	return "", fmt.Errorf("lembar kerja tidak ditemukan: %w", ErrBukanXLSX)
}

func bacaXML(berkas *zip.File, tujuan any) (err error) {
	pembaca, err := berkas.Open()
	if err != nil {
		return fmt.Errorf("buka bagian OOXML: %w", err)
	}
	defer func() {
		if tutupErr := pembaca.Close(); tutupErr != nil {
			errTutup := fmt.Errorf("tutup bagian OOXML: %w", tutupErr)
			if err == nil {
				err = errTutup
			} else {
				err = errors.Join(err, errTutup)
			}
		}
	}()
	if err := xml.NewDecoder(io.LimitReader(pembaca, batasUkuranLembar)).Decode(tujuan); err != nil {
		return fmt.Errorf("urai bagian OOXML: %w", err)
	}
	return nil
}

func pratinjauWorkbook(ctx context.Context, data []byte, direktori, namaBerkas, namaLembar string, kolomWajib []string, opsi Opsi) (hasil HasilPratinjau, err error) {
	workbook, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{
		TmpDir:            direktori,
		UnzipSizeLimit:    batasUkuranEkstrak,
		UnzipXMLSizeLimit: batasUkuranLembar,
	})
	if err != nil {
		return hasil, fmt.Errorf("buka workbook XLSX: %w", err)
	}
	defer func() {
		if tutupErr := workbook.Close(); tutupErr != nil {
			errTutup := fmt.Errorf("tutup workbook XLSX: %w", tutupErr)
			if err == nil {
				err = errTutup
			} else {
				err = errors.Join(err, errTutup)
			}
		}
	}()

	baris, err := workbook.GetRows(namaLembar)
	if err != nil {
		return hasil, fmt.Errorf("baca lembar kerja pertama: %w", err)
	}
	if len(baris) == 0 {
		return hasil, fmt.Errorf("baca header lembar kerja: %w", ErrTanpaBarisData)
	}
	header, err := validasiHeader(baris[0], kolomWajib)
	if err != nil {
		return hasil, fmt.Errorf("validasi header lembar kerja: %w", err)
	}
	if opsi.EkstrakKunci != nil && !contains(header, strings.TrimSpace(opsi.KolomDuplikat)) {
		return hasil, fmt.Errorf("kolom pesan duplikat %q tidak ada di header", opsi.KolomDuplikat)
	}
	hasil = HasilPratinjau{
		NamaBerkas: namaBerkas,
		Baris:      make([]HasilBaris, 0, len(baris)-1),
	}
	for index, nilai := range baris[1:] {
		if err := ctx.Err(); err != nil {
			return HasilPratinjau{}, fmt.Errorf("impor dibatalkan pada baris %d: %w", index+2, err)
		}
		if barisKosong(nilai) {
			continue
		}
		dataBaris := make(map[string]string, len(header))
		for posisi, namaKolom := range header {
			if namaKolom == "" {
				continue
			}
			if posisi < len(nilai) {
				dataBaris[namaKolom] = nilai[posisi]
			} else {
				dataBaris[namaKolom] = ""
			}
		}
		item := HasilBaris{
			Nomor:  index + 2,
			Sel:    dataBaris,
			Status: StatusHijau,
		}
		if opsi.ValidasiBaris != nil {
			item.PesanPerSel = append(item.PesanPerSel, opsi.ValidasiBaris(Baris{Nomor: item.Nomor, Sel: dataBaris})...)
		}
		if err := validasiPesan(item.PesanPerSel, header); err != nil {
			return HasilPratinjau{}, fmt.Errorf("validasi pesan pada baris %d: %w", item.Nomor, err)
		}
		if hasErrorMessage(item.PesanPerSel) {
			item.Status = StatusMerah
		} else if len(item.PesanPerSel) > 0 {
			item.Status = StatusKuning
		}
		if opsi.EkstrakKunci != nil && item.Status != StatusMerah {
			duplikat, err := opsi.PencariDuplikat.Ada(ctx, opsi.EkstrakKunci(Baris{Nomor: item.Nomor, Sel: dataBaris}))
			if err != nil {
				return HasilPratinjau{}, fmt.Errorf("periksa duplikasi baris %d: %w", item.Nomor, err)
			}
			if duplikat {
				item.Status = StatusMerah
				item.PesanPerSel = append(item.PesanPerSel, PesanSel{
					Kolom:   strings.TrimSpace(opsi.KolomDuplikat),
					Tingkat: TingkatGalat,
					Pesan:   "kombinasi pasien, tanggal, fasilitas, dan jenis kegiatan sudah ada",
				})
			}
		}
		item.BolehDiimpor = item.Status == StatusHijau || item.Status == StatusKuning
		switch item.Status {
		case StatusHijau:
			hasil.JumlahHijau++
		case StatusKuning:
			hasil.JumlahKuning++
		case StatusMerah:
			hasil.JumlahMerah++
		}
		hasil.Baris = append(hasil.Baris, item)
	}
	if len(hasil.Baris) == 0 {
		return HasilPratinjau{}, fmt.Errorf("baca baris data: %w", ErrTanpaBarisData)
	}
	return hasil, nil
}

func validasiHeader(baris, kolomWajib []string) ([]string, error) {
	header := make([]string, len(baris))
	terlihat := make(map[string]struct{}, len(baris))
	for posisi, nama := range baris {
		nama = strings.TrimSpace(nama)
		if nama == "" {
			return nil, fmt.Errorf("judul kolom pada posisi %d kosong", posisi+1)
		}
		if _, ada := terlihat[nama]; ada {
			return nil, fmt.Errorf("judul kolom %q berulang", nama)
		}
		terlihat[nama] = struct{}{}
		header[posisi] = nama
	}
	var kurang []string
	for _, wajib := range kolomWajib {
		if _, ada := terlihat[wajib]; !ada {
			kurang = append(kurang, wajib)
		}
	}
	if len(kurang) > 0 {
		return nil, &KekuranganKolomError{Kolom: kurang}
	}
	return header, nil
}

func barisKosong(nilai []string) bool {
	for _, sel := range nilai {
		if strings.TrimSpace(sel) != "" {
			return false
		}
	}
	return true
}

func contains(nilai []string, cari string) bool {
	for _, item := range nilai {
		if item == cari {
			return true
		}
	}
	return false
}

func validasiPesan(pesan []PesanSel, header []string) error {
	kolomTersedia := make(map[string]struct{}, len(header))
	for _, kolom := range header {
		kolomTersedia[kolom] = struct{}{}
	}
	for _, item := range pesan {
		if strings.TrimSpace(item.Pesan) == "" {
			return fmt.Errorf("pesan untuk kolom %q kosong", item.Kolom)
		}
		if _, ada := kolomTersedia[item.Kolom]; !ada {
			return fmt.Errorf("kolom pesan %q tidak ada di header", item.Kolom)
		}
		if item.Tingkat != TingkatPeringatan && item.Tingkat != TingkatGalat {
			return fmt.Errorf("tingkat pesan untuk kolom %q tidak dikenal", item.Kolom)
		}
	}
	return nil
}

func hasErrorMessage(pesan []PesanSel) bool {
	for _, item := range pesan {
		if item.Tingkat == TingkatGalat {
			return true
		}
	}
	return false
}
