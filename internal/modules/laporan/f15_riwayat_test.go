package laporan

import (
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

const (
	nikRiwayat  = "6212010101900099"
	namaRiwayat = "Hermansyah Pratama"
	alRiwayat   = "Jl. Kenanga No. 9"
)

// Pasien yang pernah berobat dengan F20.0 lalu meninggal dengan diagnosis J18.9 tetap pasien sensitif:
// Formulir 15 untuk peran non-klinis menyamarkan identitas dan diagnosisnya, sama seperti rekap kunjungan rumah.
func TestF15RiwayatSensitifTersamarMeskipDiagnosisMeninggalBiasa(t *testing.T) {
	h, lk, rj := siapkanHandler(t)
	u := lk.UnitByID("pkm-mantangai")
	p, err := lk.TambahPasien(loket.Pasien{NIK: nikRiwayat, Nama: namaRiwayat, Alamat: alRiwayat, Desa: h0Desa(lk, u), JK: "L",
		TglLahir: time.Date(1975, 3, 4, 0, 0, 0, 0, time.UTC)}, audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	oleh := audit.Sebagai("dokter")
	lama, err := lk.DaftarKunjungan(u, p.ID, "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if err := rj.TambahDx(lama.ID, "F20.0", "", oleh); err != nil {
		t.Fatal(err)
	}
	if err := lk.UbahStatus(lama.ID, "DIPERIKSA", oleh); err != nil {
		t.Fatal(err)
	}
	if err := rj.Selesai(lama.ID, []string{"*"}, oleh); err != nil {
		t.Fatal(err)
	}
	baru, err := lk.DaftarKunjungan(u, p.ID, "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if err := rj.TambahDx(baru.ID, "J18.9", "", oleh); err != nil {
		t.Fatal(err)
	}
	if err := rj.Simpan(baru.ID, "akhir", map[string]string{"cara_keluar": "Meninggal"}, nil, oleh); err != nil {
		t.Fatal(err)
	}
	if err := lk.UbahStatus(baru.ID, "DIPERIKSA", oleh); err != nil {
		t.Fatal(err)
	}
	if err := rj.Selesai(baru.ID, []string{"*"}, oleh); err != nil {
		t.Fatal(err)
	}
	now := lk.Now().In(loket.WIB)
	awal := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	l := SatuUnit(u)

	baris := h.HitungF15(l, awal, true, true)
	if len(baris) != 1 {
		t.Fatalf("jumlah baris = %d, want 1", len(baris))
	}
	s := baris[0]
	if strings.Contains(s.Nama, "Pratama") || s.NIK != "62**************" || s.Diagnosa != teksDiagnosisSensitif || strings.Contains(s.ICD, "J18") {
		t.Fatalf("riwayat sensitif tidak tersamar: %+v", s)
	}
	if strings.Contains(s.Alamat, "Kenanga") {
		t.Fatalf("alamat tidak tersamar: %q", s.Alamat)
	}

	// Peran klinis tetap melihat lengkap.
	k := h.HitungF15(l, awal, true, false)[0]
	if k.Nama != namaRiwayat || k.NIK != nikRiwayat || k.ICD != "J18.9" {
		t.Fatalf("peran klinis harus lengkap: %+v", k)
	}
}
