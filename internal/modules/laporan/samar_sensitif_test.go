package laporan

import (
	"bytes"
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/xuri/excelize/v2"
)

const (
	nikSens   = "3103123456789012"
	namaSens  = "Sarifah Aminah"
	alSens    = "Jl. Mawar No. 5"
	nikBiasa  = "3103129876543210"
	namaBiasa = "Budi Santoso"
	alBiasa   = "Jl. Melati No. 7"
)

// meninggalDenganDx mendaftarkan pasien baru, mengisi diagnosis, lalu menyelesaikan pemeriksaan dengan cara keluar Meninggal.
func meninggalDenganDx(t *testing.T, lk *loket.Store, rj *rajal.Store, p loket.Pasien, kodeDx string) {
	t.Helper()
	u := lk.UnitByID("pkm-mantangai")
	p.Desa = h0Desa(lk, u)
	p.JK = "P"
	p.TglLahir = time.Date(1980, 1, 2, 0, 0, 0, 0, time.UTC)
	p, err := lk.TambahPasien(p, audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	k, err := lk.DaftarKunjungan(u, p.ID, "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	oleh := audit.Sebagai("dokter")
	if err := rj.TambahDx(k.ID, kodeDx, "", oleh); err != nil {
		t.Fatal(err)
	}
	if err := rj.Simpan(k.ID, "akhir", map[string]string{"cara_keluar": "Meninggal"}, nil, oleh); err != nil {
		t.Fatal(err)
	}
	if err := lk.UbahStatus(k.ID, "DIPERIKSA", oleh); err != nil {
		t.Fatal(err)
	}
	if err := rj.Selesai(k.ID, []string{"*"}, oleh); err != nil {
		t.Fatal(err)
	}
}

func h0Desa(lk *loket.Store, u loket.Unit) string {
	for _, d := range lk.Desa {
		if d.Puskesmas == u.Nama {
			return d.Nama
		}
	}
	return ""
}

func siapkanF15(t *testing.T) (*Handler, Lingkup, time.Time) {
	t.Helper()
	h, lk, rj := siapkanHandler(t)
	meninggalDenganDx(t, lk, rj, loket.Pasien{NIK: nikSens, Nama: namaSens, Alamat: alSens}, "B20.0")
	meninggalDenganDx(t, lk, rj, loket.Pasien{NIK: nikBiasa, Nama: namaBiasa, Alamat: alBiasa}, "J06.9")
	now := lk.Now().In(loket.WIB)
	awal := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	return h, SatuUnit(lk.UnitByID("pkm-mantangai")), awal
}

func cari(t *testing.T, baris []BarisF15, awalan string) BarisF15 {
	t.Helper()
	for _, b := range baris {
		if strings.HasPrefix(b.Nama, awalan) {
			return b
		}
	}
	t.Fatalf("baris %q tidak ada di %+v", awalan, baris)
	return BarisF15{}
}

func TestF15BarisSensitifTersamarUntukNonKlinis(t *testing.T) {
	h, l, awal := siapkanF15(t)
	baris := h.HitungF15(l, awal, true, true) // Kapus: izin identitas penuh, non-klinis
	if len(baris) != 2 {
		t.Fatalf("jumlah baris = %d, want 2", len(baris))
	}
	s := cari(t, baris, "Sar")
	if s.Nama != "Sar***********" || s.NIK != "31**************" {
		t.Fatalf("nama/NIK sensitif = %q / %q", s.Nama, s.NIK)
	}
	if !strings.HasPrefix(s.Alamat, "Jl.") || strings.Contains(s.Alamat, "Mawar") || strings.Contains(s.Alamat, "Desa") {
		t.Fatalf("alamat sensitif = %q", s.Alamat)
	}
	if s.Diagnosa != teksDiagnosisSensitif || strings.Contains(s.ICD, "B20") {
		t.Fatalf("diagnosis sensitif = %q / %q", s.Diagnosa, s.ICD)
	}
	// Baris biasa tetap lengkap untuk Kapus.
	b := cari(t, baris, "Budi")
	if b.Nama != namaBiasa || b.NIK != nikBiasa || !strings.HasPrefix(b.Alamat, alBiasa) || b.ICD != "J06.9" {
		t.Fatalf("baris biasa berubah: %+v", b)
	}
}

func TestF15PeranKlinisTetapLengkap(t *testing.T) {
	h, l, awal := siapkanF15(t)
	s := cari(t, h.HitungF15(l, awal, true, false), "Sarifah")
	if s.NIK != nikSens || s.Nama != namaSens || !strings.HasPrefix(s.ICD, "B20") || !strings.HasPrefix(s.Alamat, alSens) {
		t.Fatalf("peran klinis harus lengkap: %+v", s)
	}
}

func TestF15AdminDinkesBarisBiasaSamaSepertiSemula(t *testing.T) {
	h, l, awal := siapkanF15(t)
	baris := h.HitungF15(l, awal, false, true)
	b := cari(t, baris, "B*")
	if b.NIK != "310312********10" || b.Nama != "B*** S***" || strings.Contains(b.Alamat, "Melati") {
		t.Fatalf("baris biasa non-penuh berubah: %+v", b)
	}
	s := cari(t, baris, "Sar")
	if s.NIK != "31**************" || s.Diagnosa != teksDiagnosisSensitif {
		t.Fatalf("baris sensitif non-penuh: %+v", s)
	}
}

func TestF15XLSXTidakMemuatIdentitasAsliSensitif(t *testing.T) {
	h, l, awal := siapkanF15(t)
	data, err := BuatXLSXF15(l.Label, "uji", h.HitungF15(l, awal, true, true))
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows, err := f.GetRows("Formulir 15")
	if err != nil {
		t.Fatal(err)
	}
	semua := strings.Join(flatten(rows), "|")
	for _, terlarang := range []string{nikSens, namaSens, "Mawar", "B20", "Human immunodeficiency"} {
		if strings.Contains(semua, terlarang) {
			t.Fatalf("xlsx memuat %q: %s", terlarang, semua)
		}
	}
	for _, wajib := range []string{namaBiasa, nikBiasa, "J06.9", teksDiagnosisSensitif} {
		if !strings.Contains(semua, wajib) {
			t.Fatalf("xlsx kehilangan %q: %s", wajib, semua)
		}
	}
}

func flatten(rows [][]string) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r...)
	}
	return out
}

func TestSamarkanSensitifMenurutPeran(t *testing.T) {
	uji := func(peran string) bool {
		r := httptest.NewRequest("GET", "/", nil)
		r = r.WithContext(auth.WithSession(context.Background(), auth.Session{Aktif: auth.Penugasan{Peran: peran}}))
		return samarkanSensitif(r)
	}
	for peran, want := range map[string]bool{"kapus": true, "admin_puskesmas": true, "dinkes_bidang": true, "dokter": false, "perawat": false, "bidan": false} {
		if got := uji(peran); got != want {
			t.Errorf("samarkanSensitif(%s) = %v, want %v", peran, got, want)
		}
	}
	if !samarkanSensitif(httptest.NewRequest("GET", "/", nil)) {
		t.Error("tanpa sesi harus tersamar")
	}
}

func TestDxSensitif(t *testing.T) {
	ya := []string{"A15.0", "A19.9", "B20", "B20.0", "B24", "Z21"}
	tidak := []string{"J06.9", "A09", "B19.9", "Z20.1", "A14"}
	for _, k := range ya {
		if !DxSensitif([]rajal.Dx{{Kode: k}}) {
			t.Errorf("%s harus sensitif", k)
		}
	}
	for _, k := range tidak {
		if DxSensitif([]rajal.Dx{{Kode: k}}) {
			t.Errorf("%s tidak sensitif", k)
		}
	}
	if DxSensitif(nil) {
		t.Error("tanpa diagnosis tidak sensitif")
	}
}

func TestF19IbuSensitifTersamar(t *testing.T) {
	h, lk, rj := siapkanHandler(t)
	u := lk.UnitByID("pkm-mantangai")
	desa := h0Desa(lk, u)
	tambah := func(nik, nama, kode string) loket.Pasien {
		p, err := lk.TambahPasien(loket.Pasien{NIK: nik, Nama: nama, Alamat: "Jl. Kenanga 9", Desa: desa, JK: "P",
			TglLahir: time.Date(1995, 1, 2, 0, 0, 0, 0, time.UTC)}, audit.Sebagai("loket_kasir"))
		if err != nil {
			t.Fatal(err)
		}
		k, err := lk.DaftarKunjungan(u, p.ID, "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
		if err != nil {
			t.Fatal(err)
		}
		if err := rj.TambahDx(k.ID, kode, "", audit.Sebagai("dokter")); err != nil {
			t.Fatal(err)
		}
		return p
	}
	ibuS := tambah(nikSens, "Ratna Dewi", "B20.0")
	ibuB := tambah(nikBiasa, "Wulan Sari", "J06.9")
	now := lk.Now().In(loket.WIB)
	awal := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	lahir := awal.Add(48 * time.Hour)
	h.DataKelahiran = func(string, time.Time, time.Time) []KelahiranF19 {
		return []KelahiranF19{{IbuID: ibuS.ID, NamaBayi: "Bayi Ratna", NamaAyah: "Agus Salim", JK: "L", Lahir: lahir},
			{IbuID: ibuB.ID, NamaBayi: "Bayi Wulan", NamaAyah: "Joko Widodo", JK: "P", Lahir: lahir.Add(time.Hour)}}
	}
	baris := h.HitungF19(SatuUnit(u), awal, true, true)
	if len(baris) != 2 {
		t.Fatalf("baris = %d", len(baris))
	}
	s, b := baris[0], baris[1]
	if s.Nama != "Bay*******" || s.Orangtua != "Rat******* dan Agu*******" || strings.Contains(s.Alamat, "Kenanga") {
		t.Fatalf("baris sensitif: %+v", s)
	}
	if b.Nama != "Bayi Wulan" || b.Orangtua != "Wulan Sari dan Joko Widodo" || !strings.HasPrefix(b.Alamat, "Jl. Kenanga 9") {
		t.Fatalf("baris biasa berubah: %+v", b)
	}
	data, err := BuatXLSXF19("uji", "uji", baris)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows, err := f.GetRows("Formulir 19")
	if err != nil {
		t.Fatal(err)
	}
	semua := strings.Join(flatten(rows), "|")
	for _, terlarang := range []string{"Ratna", "Agus", "Bayi Ratna"} {
		if strings.Contains(semua, terlarang) {
			t.Fatalf("xlsx F19 memuat %q", terlarang)
		}
	}
	// Peran klinis: lengkap.
	if lengkap := h.HitungF19(SatuUnit(u), awal, true, false); lengkap[0].Nama != "Bayi Ratna" {
		t.Fatalf("peran klinis harus lengkap: %+v", lengkap[0])
	}
}
