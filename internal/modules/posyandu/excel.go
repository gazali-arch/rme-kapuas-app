package posyandu

// Impor Excel hasil kegiatan Posyandu (tahap 4, AGENTS 3.10): template resmi aplikasi per kelompok, batas 5 MB, cek
// magic bytes OOXML, pratinjau dry-run Hijau/Kuning/Merah, anti-duplikasi (sasaran, tanggal, Puskesmas, kegiatan),
// berkas sementara dihapus setelah diproses, dan sumber excel_import + nama berkas dicatat di audit log. Validasi dan
// penyimpanan memakai aturan yang sama dengan formulir (Master.Validasi, Store.Simpan).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/impor"
	"github.com/xuri/excelize/v2"
)

// Kolom tetap template impor.
const (
	KolomSasaran = "NIK atau No. RM"
	KolomTanggal = "Tanggal kegiatan (DD/MM/YYYY)"
	KolomNama    = "Nama (untuk pengecekan)"
	SumberImpor  = "excel_import"
	// MaksMundurImpor: kegiatan paling lama 92 hari sebelum diimpor (perlu konfirmasi, docs/catatan-posyandu.md).
	MaksMundurImpor = 92 * 24 * time.Hour
)

// KolomIsian mengembalikan judul kolom template untuk satu isian.
func KolomIsian(x Isian) string {
	if x.Satuan != "" {
		return x.Label + " (" + x.Satuan + ")"
	}
	return x.Label
}

// KolomTemplat mengembalikan seluruh judul kolom template kelompok dan kolom yang wajib ada.
func (m *Master) KolomTemplat(kelompok string) (semua, wajib []string) {
	semua = []string{KolomSasaran, KolomNama, KolomTanggal}
	wajib = []string{KolomSasaran, KolomTanggal}
	for _, x := range m.Isian[kelompok] {
		semua = append(semua, KolomIsian(x))
		if x.Wajib && x.JK == "semua" {
			wajib = append(wajib, KolomIsian(x))
		}
	}
	return semua, wajib
}

// BuatTemplat menyusun berkas template impor satu kelompok. Lembar pertama berisi judul kolom saja (bertipe teks
// agar tanggal dan NIK tidak diubah Excel); lembar kedua berisi petunjuk.
func (m *Master) BuatTemplat(kelompok string) ([]byte, error) {
	k, ok := m.KelompokByKode(kelompok)
	if !ok {
		return nil, ErrTidakCocok
	}
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	const lembar = "Data"
	if err := f.SetSheetName("Sheet1", lembar); err != nil {
		return nil, fmt.Errorf("nama lembar template: %w", err)
	}
	kolom, wajib := m.KolomTemplat(kelompok)
	tebal, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, NumFmt: 49})
	if err != nil {
		return nil, fmt.Errorf("gaya judul template: %w", err)
	}
	teks, err := f.NewStyle(&excelize.Style{NumFmt: 49}) // format "@" (teks)
	if err != nil {
		return nil, fmt.Errorf("gaya teks template: %w", err)
	}
	for i, j := range kolom {
		sel, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return nil, fmt.Errorf("sel template: %w", err)
		}
		if err := f.SetCellStr(lembar, sel, j); err != nil {
			return nil, fmt.Errorf("tulis judul template: %w", err)
		}
		nama, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return nil, fmt.Errorf("kolom template: %w", err)
		}
		if err := f.SetColStyle(lembar, nama, teks); err != nil {
			return nil, fmt.Errorf("format kolom template: %w", err)
		}
		if err := f.SetColWidth(lembar, nama, nama, 22); err != nil {
			return nil, fmt.Errorf("lebar kolom template: %w", err)
		}
		if err := f.SetCellStyle(lembar, sel, sel, tebal); err != nil {
			return nil, fmt.Errorf("gaya judul template: %w", err)
		}
	}
	if _, err := f.NewSheet("Petunjuk"); err != nil {
		return nil, fmt.Errorf("lembar petunjuk: %w", err)
	}
	petunjuk := []string{
		"Template resmi e-Posyandu SIKDA-RME Kab. Kapuas, kelompok " + k.Nama + " (versi data " + k.Versi + ").",
		"Isi lembar Data mulai baris 2, satu baris satu sasaran. Jangan mengubah atau memindahkan judul kolom.",
		"Kolom wajib: " + strings.Join(wajib, "; ") + ".",
		"NIK 16 angka atau No. RM (mis. RM-100011). Sasaran harus sudah terdaftar di Puskesmas.",
		"Tanggal ditulis DD/MM/YYYY (mis. 14/12/2026; format Juknis Peningkatan Kualitas Data Pusdatin), paling lama 92 hari sebelum diunggah dan tidak sebelum tanggal lahir.",
		"Angka desimal memakai koma atau titik, satu angka di belakang koma (mis. 8,4).",
	}
	for _, x := range m.Isian[kelompok] {
		if x.Jenis == "pilihan" {
			petunjuk = append(petunjuk, KolomIsian(x)+": isi salah satu dari "+strings.Join(x.Pilihan, " / ")+".")
		} else {
			petunjuk = append(petunjuk, KolomIsian(x)+": "+rajal.TeksPersepuluhan(x.Min)+" sampai "+rajal.TeksPersepuluhan(x.Maks)+".")
		}
	}
	petunjuk = append(petunjuk, "Berkas paling besar 5 MB. Sebelum disimpan, aplikasi menampilkan pratinjau Hijau/Kuning/Merah.")
	for i, p := range petunjuk {
		if err := f.SetCellStr("Petunjuk", fmt.Sprintf("A%d", i+1), p); err != nil {
			return nil, fmt.Errorf("tulis petunjuk template: %w", err)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, fmt.Errorf("tulis template: %w", err)
	}
	return buf.Bytes(), nil
}

// MutasiImpor membentuk client_mutation_id tetap dari (Puskesmas, sasaran, kelompok, tanggal): berkas yang sama
// diunggah ulang tidak menggandakan catatan.
func MutasiImpor(unit, pasien, kelompok, tanggal string) string {
	h := sha256.Sum256([]byte("excel_import|" + unit + "|" + pasien + "|" + kelompok + "|" + tanggal))
	return hex.EncodeToString(h[:16])
}

// BacaTanggal menerima DD/MM/YYYY (format Juknis Peningkatan Kualitas Data Pusdatin), DD-MM-YYYY, atau YYYY-MM-DD
// (tanggal WIB). Format bulan/hari (mm/dd/yyyy) ditolak karena tanggal 1–12 tidak dapat dibedakan.
func BacaTanggal(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, f := range []string{"2006-01-02", "02/01/2006", "2/1/2006", "02-01-2006"} {
		if t, err := time.ParseInLocation(f, s, loket.WIB); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// AdaPadaTanggal menyatakan sudah ada catatan sasaran pada kelompok dan tanggal (WIB) yang sama di Puskesmas itu,
// dari formulir, mode tanpa sinyal, maupun impor (kunci anti-duplikasi AGENTS 3.10).
func (s *Store) AdaPadaTanggal(unit, pasien, kelompok string, tanggal time.Time) bool {
	awal := awalHari(tanggal)
	akhir := awal.AddDate(0, 0, 1)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.urut {
		if x.Unit == unit && x.PasienID == pasien && x.Kelompok == kelompok && !x.Waktu.Before(awal) && x.Waktu.Before(akhir) {
			return true
		}
	}
	return false
}

// pencariDuplikat menghubungkan pemeriksa duplikat impor ke Store.
type pencariDuplikat struct{ s *Store }

func (p pencariDuplikat) Ada(_ context.Context, k impor.KunciDuplikat) (bool, error) {
	t, ok := BacaTanggal(k.Tanggal)
	if !ok || k.PatientID == "" {
		return false, nil
	}
	return p.s.AdaPadaTanggal(k.FacilityID, k.PatientID, strings.TrimPrefix(k.ActivityType, "posyandu-"), t), nil
}
