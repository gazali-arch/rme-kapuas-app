package laporan

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/xuri/excelize/v2"
)

const (
	nikRiwayat  = "6212010101900099"
	namaRiwayat = "Hermansyah Pratama"
	alRiwayat   = "Jl. Kenanga No. 9"
)

// siapkanRiwayat membuat pasien dengan satu kunjungan selesai berdiagnosis dxLama di unit unitLama, lalu satu
// kunjungan di Puskesmas Mantangai berdiagnosis J18.9 yang berakhir "Meninggal".
func siapkanRiwayat(t *testing.T, unitLama, dxLama string) (*Handler, Lingkup, time.Time) {
	t.Helper()
	h, lk, rj := siapkanHandler(t)
	mantangai := lk.UnitByID("pkm-mantangai")
	lama := lk.UnitByID(unitLama)
	p, err := lk.TambahPasien(loket.Pasien{NIK: nikRiwayat, Nama: namaRiwayat, Alamat: alRiwayat, Desa: h0Desa(lk, mantangai), JK: "L",
		TglLahir: time.Date(1975, 3, 4, 0, 0, 0, 0, time.UTC)}, audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	oleh := audit.Sebagai("dokter")
	k1, err := lk.DaftarKunjungan(lama, p.ID, "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if err := rj.TambahDx(k1.ID, dxLama, "", oleh); err != nil {
		t.Fatal(err)
	}
	if err := lk.UbahStatus(k1.ID, "DIPERIKSA", oleh); err != nil {
		t.Fatal(err)
	}
	if err := rj.Selesai(k1.ID, []string{"*"}, oleh); err != nil {
		t.Fatal(err)
	}
	k2, err := lk.DaftarKunjungan(mantangai, p.ID, "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if err := rj.TambahDx(k2.ID, "J18.9", "", oleh); err != nil {
		t.Fatal(err)
	}
	if err := rj.Simpan(k2.ID, "akhir", map[string]string{"cara_keluar": "Meninggal"}, nil, oleh); err != nil {
		t.Fatal(err)
	}
	if err := lk.UbahStatus(k2.ID, "DIPERIKSA", oleh); err != nil {
		t.Fatal(err)
	}
	if err := rj.Selesai(k2.ID, []string{"*"}, oleh); err != nil {
		t.Fatal(err)
	}
	now := lk.Now().In(loket.WIB)
	return h, SatuUnit(mantangai), time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
}

func unitLain(t *testing.T) string {
	t.Helper()
	_, lk, _ := siapkanHandler(t)
	for _, u := range lk.Units {
		if u.ID != "pkm-mantangai" {
			return u.ID
		}
	}
	t.Fatal("tidak ada unit selain Mantangai")
	return ""
}

func periksaTersamar(t *testing.T, s BarisF15) {
	t.Helper()
	if strings.Contains(s.Nama, "Pratama") || s.NIK != "62**************" || s.Diagnosa != teksDiagnosisSensitif || strings.Contains(s.ICD, "J18") {
		t.Fatalf("riwayat sensitif tidak tersamar: %+v", s)
	}
	if strings.Contains(s.Alamat, "Kenanga") {
		t.Fatalf("alamat tidak tersamar: %q", s.Alamat)
	}
}

// Pasien yang pernah berobat dengan F20.0 lalu meninggal dengan J18.9 tetap pasien sensitif: Formulir 15 untuk peran
// non-klinis menyamarkan identitas dan diagnosisnya, sama seperti rekap kunjungan rumah.
func TestF15RiwayatSensitifTersamarMeskipDiagnosisMeninggalBiasa(t *testing.T) {
	h, l, awal := siapkanRiwayat(t, "pkm-mantangai", "F20.0")
	baris := h.HitungF15(l, awal, true, true)
	if len(baris) != 1 {
		t.Fatalf("jumlah baris = %d, want 1", len(baris))
	}
	periksaTersamar(t, baris[0])
	periksaTersamar(t, h.HitungF15(l, awal, false, true)[0]) // peran tanpa izin identitas penuh (mis. Dinkes)

	// Peran klinis tetap melihat lengkap.
	k := h.HitungF15(l, awal, true, false)[0]
	if k.Nama != namaRiwayat || k.NIK != nikRiwayat || k.ICD != "J18.9" {
		t.Fatalf("peran klinis harus lengkap: %+v", k)
	}
}

// Riwayat di Puskesmas lain (HIV) ikut dihitung.
func TestF15RiwayatSensitifLintasPuskesmas(t *testing.T) {
	h, l, awal := siapkanRiwayat(t, unitLain(t), "B20.0")
	periksaTersamar(t, h.HitungF15(l, awal, true, true)[0])
}

// Kontrol: tanpa riwayat sensitif baris tetap lengkap bagi Kapus, jadi penyamaran tidak berlebihan.
func TestF15TanpaRiwayatSensitifTetapLengkap(t *testing.T) {
	h, l, awal := siapkanRiwayat(t, unitLain(t), "J06.9")
	b := h.HitungF15(l, awal, true, true)[0]
	if b.Nama != namaRiwayat || b.NIK != nikRiwayat || b.ICD != "J18.9" || !strings.HasPrefix(b.Alamat, alRiwayat) {
		t.Fatalf("baris tanpa riwayat sensitif berubah: %+v", b)
	}
}

// Berkas XLSX memakai baris yang sama, jadi identitas asli tidak ada di dalamnya.
func TestF15RiwayatSensitifXLSXTersamar(t *testing.T) {
	h, l, awal := siapkanRiwayat(t, "pkm-mantangai", "F20.0")
	data, err := BuatXLSXF15(l.Label, "uji", h.HitungF15(l, awal, true, true))
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	for _, sh := range f.GetSheetList() {
		rows, err := f.GetRows(sh)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			for _, c := range r {
				if strings.Contains(c, namaRiwayat) || strings.Contains(c, nikRiwayat) || strings.Contains(c, "Kenanga") || strings.Contains(c, "J18") {
					t.Fatalf("XLSX memuat data asli: %q", c)
				}
			}
		}
	}
}
