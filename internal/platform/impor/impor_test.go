package impor

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"testing"

	"github.com/xuri/excelize/v2"
)

var kolomUji = []string{"patient_id", "tanggal", "facility_id", "activity_type", "catatan"}

func TestPratinjauMenolakEkstensiDanBerkasBukanXLSX(t *testing.T) {
	opsi := Opsi{Templat: Templat{KolomWajib: kolomUji}}
	_, err := Pratinjau(context.Background(), bytes.NewReader([]byte("not an xlsx")), "kegiatan.csv", opsi)
	if !errors.Is(err, ErrEkstensiTidakDidukung) {
		t.Fatalf("Pratinjau ekstensi: err = %v, want ErrEkstensiTidakDidukung", err)
	}

	_, err = Pratinjau(context.Background(), bytes.NewReader([]byte("not an xlsx")), "kegiatan.xlsx", Opsi{
		Templat:  opsi.Templat,
		Pencatat: &pencatatUji{},
	})
	if !errors.Is(err, ErrBukanXLSX) {
		t.Fatalf("Pratinjau magic bytes: err = %v, want ErrBukanXLSX", err)
	}
}

func TestPratinjauMenolakZIPBukanWorkbook(t *testing.T) {
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	berkas, err := writer.Create("not-a-workbook.txt")
	if err != nil {
		t.Fatalf("buat entri ZIP: %v", err)
	}
	if _, err := berkas.Write([]byte("dummy")); err != nil {
		t.Fatalf("tulis entri ZIP: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("tutup ZIP: %v", err)
	}

	_, err = Pratinjau(context.Background(), bytes.NewReader(buffer.Bytes()), "kegiatan.xlsx", Opsi{
		Templat:  Templat{KolomWajib: kolomUji},
		Pencatat: &pencatatUji{},
	})
	if !errors.Is(err, ErrBukanXLSX) {
		t.Fatalf("Pratinjau ZIP biasa: err = %v, want ErrBukanXLSX", err)
	}
}

func TestPratinjauMenolakBerkasLebihDariLimaMiBDanMembersihkanSementara(t *testing.T) {
	direktori := t.TempDir()
	data := bytes.Repeat([]byte{'x'}, int(BatasUkuranBerkas+1))
	_, err := Pratinjau(context.Background(), bytes.NewReader(data), "kegiatan.xlsx", Opsi{
		Templat:            Templat{KolomWajib: kolomUji},
		DirektoriSementara: direktori,
		Pencatat:           &pencatatUji{},
	})
	if !errors.Is(err, ErrBerkasTerlaluBesar) {
		t.Fatalf("Pratinjau ukuran: err = %v, want ErrBerkasTerlaluBesar", err)
	}
	assertDirektoriKosong(t, direktori)
}

func TestPratinjauKolomKurangMembersihkanSementara(t *testing.T) {
	direktori := t.TempDir()
	workbook := workbookUji(t, [][]any{
		{"patient_id", "tanggal", "facility_id", "catatan"},
		{"PAT-01", "2026-01-02", "FAC-01", "ok"},
	})

	_, err := Pratinjau(context.Background(), bytes.NewReader(workbook), "kegiatan.xlsx", Opsi{
		Templat:            Templat{KolomWajib: kolomUji},
		DirektoriSementara: direktori,
		Pencatat:           &pencatatUji{},
	})
	var kurang *KekuranganKolomError
	if !errors.As(err, &kurang) {
		t.Fatalf("Pratinjau header: err = %v, want KekuranganKolomError", err)
	}
	if len(kurang.Kolom) != 1 || kurang.Kolom[0] != "activity_type" {
		t.Errorf("kolom kurang = %v, want [activity_type]", kurang.Kolom)
	}
	assertDirektoriKosong(t, direktori)
}

func TestPratinjauStatusBarisDuplikatDanAudit(t *testing.T) {
	direktori := t.TempDir()
	workbook := workbookUji(t, [][]any{
		{"patient_id", "tanggal", "facility_id", "activity_type", "catatan"},
		{"PAT-01", "2026-01-02", "FAC-01", "normal", "siap"},
		{"PAT-02", "2026-01-02", "FAC-01", "peringatan", "cek"},
		{"PAT-03", "2026-01-02", "FAC-01", "tolak", "cek"},
		{"PAT-04", "2026-01-02", "FAC-01", "normal", "duplikat"},
	})
	lookup := &pencariUji{
		duplikat: KunciDuplikat{
			PatientID:    "PAT-04",
			Tanggal:      "2026-01-02",
			FacilityID:   "FAC-01",
			ActivityType: "normal",
		},
	}
	audit := &pencatatUji{}
	hasil, err := Pratinjau(context.Background(), bytes.NewReader(workbook), `C:\uploads\kegiatan.xlsx`, Opsi{
		Templat:            Templat{KolomWajib: kolomUji},
		DirektoriSementara: direktori,
		ValidasiBaris: func(baris Baris) []PesanSel {
			switch baris.Sel["activity_type"] {
			case "peringatan":
				return []PesanSel{{Kolom: "catatan", Tingkat: TingkatPeringatan, Pesan: "perlu ditinjau"}}
			case "tolak":
				return []PesanSel{{Kolom: "activity_type", Tingkat: TingkatGalat, Pesan: "jenis kegiatan tidak dikenali"}}
			default:
				return nil
			}
		},
		EkstrakKunci: func(baris Baris) KunciDuplikat {
			return KunciDuplikat{
				PatientID:    baris.Sel["patient_id"],
				Tanggal:      baris.Sel["tanggal"],
				FacilityID:   baris.Sel["facility_id"],
				ActivityType: baris.Sel["activity_type"],
			}
		},
		PencariDuplikat: lookup,
		Pencatat:        audit,
		KolomDuplikat:   "patient_id",
	})
	if err != nil {
		t.Fatalf("Pratinjau: %v", err)
	}
	if hasil.NamaBerkas != "kegiatan.xlsx" {
		t.Errorf("nama berkas = %q, want kegiatan.xlsx", hasil.NamaBerkas)
	}
	if hasil.JumlahHijau != 1 || hasil.JumlahKuning != 1 || hasil.JumlahMerah != 2 {
		t.Errorf("jumlah status = hijau:%d kuning:%d merah:%d, want 1/1/2", hasil.JumlahHijau, hasil.JumlahKuning, hasil.JumlahMerah)
	}
	if len(hasil.Baris) != 4 {
		t.Fatalf("jumlah baris = %d, want 4", len(hasil.Baris))
	}
	if hasil.Baris[0].Status != StatusHijau || !hasil.Baris[0].BolehDiimpor {
		t.Errorf("baris hijau = %+v", hasil.Baris[0])
	}
	if hasil.Baris[1].Status != StatusKuning || !hasil.Baris[1].BolehDiimpor || len(hasil.Baris[1].PesanPerSel) != 1 {
		t.Errorf("baris kuning = %+v", hasil.Baris[1])
	}
	if hasil.Baris[2].Status != StatusMerah || hasil.Baris[2].BolehDiimpor {
		t.Errorf("baris merah = %+v", hasil.Baris[2])
	}
	if hasil.Baris[3].Status != StatusMerah || hasil.Baris[3].BolehDiimpor || len(hasil.Baris[3].PesanPerSel) != 1 {
		t.Errorf("baris duplikat = %+v", hasil.Baris[3])
	}
	if lookup.dilihat != 3 {
		t.Errorf("jumlah pemeriksaan duplikat = %d, want 3 (baris yang sudah ditolak dilewati)", lookup.dilihat)
	}
	if audit.entri.Aksi != "IMPORT_EXCEL" || audit.entri.NamaBerkas != "kegiatan.xlsx" ||
		audit.entri.JumlahHijau != 1 || audit.entri.JumlahKuning != 1 || audit.entri.JumlahMerah != 2 {
		t.Errorf("entri audit = %+v", audit.entri)
	}
	assertDirektoriKosong(t, direktori)
}

func TestPratinjauMeneruskanGalatAudit(t *testing.T) {
	workbook := workbookUji(t, [][]any{
		{"patient_id", "tanggal", "facility_id", "activity_type", "catatan"},
		{"PAT-01", "2026-01-02", "FAC-01", "normal", "siap"},
	})
	audit := &pencatatUji{err: errors.New("audit unavailable")}
	_, err := Pratinjau(context.Background(), bytes.NewReader(workbook), "kegiatan.xlsx", Opsi{
		Templat:       Templat{KolomWajib: kolomUji},
		Pencatat:      audit,
		KolomDuplikat: "patient_id",
	})
	if err == nil || !bytes.Contains([]byte(err.Error()), []byte("audit unavailable")) {
		t.Fatalf("Pratinjau audit: err = %v, want audit failure", err)
	}
}

type pencariUji struct {
	duplikat KunciDuplikat
	dilihat  int
}

func (p *pencariUji) Ada(_ context.Context, kunci KunciDuplikat) (bool, error) {
	p.dilihat++
	return kunci == p.duplikat, nil
}

type pencatatUji struct {
	entri EntriAudit
	err   error
}

func (p *pencatatUji) CatatImpor(_ context.Context, entri EntriAudit) error {
	p.entri = entri
	return p.err
}

func workbookUji(t *testing.T, rows [][]any) []byte {
	t.Helper()
	workbook := excelize.NewFile()
	for index, row := range rows {
		cell, err := excelize.CoordinatesToCellName(1, index+1)
		if err != nil {
			t.Fatalf("buat koordinat sel: %v", err)
		}
		if err := workbook.SetSheetRow("Sheet1", cell, &row); err != nil {
			t.Fatalf("tulis baris workbook: %v", err)
		}
	}
	buffer, err := workbook.WriteToBuffer()
	if err != nil {
		t.Fatalf("serialisasi workbook: %v", err)
	}
	if err := workbook.Close(); err != nil {
		t.Fatalf("tutup workbook uji: %v", err)
	}
	return bytes.Clone(buffer.Bytes())
}

func assertDirektoriKosong(t *testing.T, direktori string) {
	t.Helper()
	entries, err := os.ReadDir(direktori)
	if err != nil {
		t.Fatalf("baca direktori sementara: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("berkas sementara tertinggal: %v", entries)
	}
}
