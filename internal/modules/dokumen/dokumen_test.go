package dokumen

import (
	"bytes"
	"context"
	"regexp"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/lab"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/qrsvg"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/typst"
)

func TestPenandaTetapDanTerpisah(t *testing.T) {
	a := NewPenanda([]byte("kunci-a"))
	b := NewPenanda([]byte("kunci-b"))
	k := a.Kode(JenisSKL, "SKL/1/0001-1/2026")
	if len(k) != 22 || k != a.Kode(JenisSKL, "SKL/1/0001-1/2026") || k == b.Kode(JenisSKL, "SKL/1/0001-1/2026") || k == a.Kode(JenisSKL, "SKL/1/0001-2/2026") {
		t.Errorf("kode verifikasi tidak tetap atau tidak bergantung kunci/nomor: %s", k)
	}
	if !regexp.MustCompile(`^\d{4}$`).MatchString(a.PIN(JenisSKL, "x")) || !a.Cocok(JenisSKL, "x", a.Kode(JenisSKL, "x")) || a.Cocok(JenisSKL, "x", k) {
		t.Error("PIN harus 4 angka dan Cocok harus membedakan kode")
	}
}

func TestKunciDokumen(t *testing.T) {
	uji := config.Config{Env: "staging"}
	if string(Kunci(uji, nil)) != kunciUji {
		t.Error("lingkungan uji tanpa kunci memakai kunci uji tetap")
	}
	prod := config.Config{Env: "production", TOTPKey: "abc"}
	if k := Kunci(prod, nil); len(k) != 32 || string(k) == "abc" {
		t.Error("kunci dokumen diturunkan dari APP_TOTP_KEY dengan label terpisah, bukan kunci TOTP itu sendiri")
	}
	if string(Kunci(config.Config{Env: "production", DokumenKey: "khusus", TOTPKey: "abc"}, nil)) != "khusus" {
		t.Error("APP_DOKUMEN_KEY didahulukan")
	}
	acak := func() []byte { return []byte("acak") }
	if string(Kunci(config.Config{Env: "production"}, acak)) != "acak" {
		t.Error("produksi tanpa kunci memakai kunci acak")
	}
}

func TestSamarkan(t *testing.T) {
	for in, want := range map[string]string{"Budi Santoso": "B*** S******", "Aisyah": "A*****", "Siti A. Dewi": "S*** A. D***", "": ""} {
		if got := Samarkan(in); got != want {
			t.Errorf("Samarkan(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestPDFKeteranganLahir menyusun PDF sungguhan bila Typst terpasang (CI memasangnya).
func TestPDFKeteranganLahir(t *testing.T) {
	m := typst.Baru(rmekapuas.Assets, "", 2)
	if !m.Tersedia() {
		t.Skip("Typst belum terpasang; uji PDF dilewati")
	}
	lahir := time.Date(2026, 12, 14, 1, 30, 0, 0, time.UTC)
	b := ranap.Bayi{Urut: 1, Lahir: lahir, JK: "P", Jenis: "TUNGGAL", AnakKe: 2, Gestasi: 39, BB: 3100, PB: 49, LK: 33, Keadaan: "HIDUP",
		Isian: map[string]string{"nama_bayi": "Aisyah", "nama_ayah": "Budi Contoh", "saksi1": "Saksi \"#1\" [uji]"},
		SKL:   &ranap.SKL{No: "SKL/P6203/0001-1/2026", Terbit: lahir}}
	ibu := loket.Pasien{Nama: "Ibu Contoh", NIK: "9999000000000001", TglLahir: time.Date(1995, 1, 1, 0, 0, 0, 0, time.UTC), Alamat: "Jl. Contoh #2 $x$", Desa: "Mantangai"}
	d := DataSKL(ranap.Rawat{}, b, ibu, loket.Unit{Nama: "Puskesmas Mantangai", Alamat: "Jl. Contoh", Kode: "P6203"}, nil, lahir)
	d.VerifikasiURL, d.PIN = "https://contoh.id/public/verify-qr/AAAA", "1234"
	if d.Ibu.NIK == ibu.NIK {
		t.Error("NIK ibu pada keterangan lahir harus tersamar")
	}
	svg, err := qrsvg.SVG(d.VerifikasiURL)
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := m.Cetak(context.Background(), "keterangan_lahir", d, map[string][]byte{"qr.svg": []byte(svg)})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF")) || len(pdf) < 2000 {
		t.Errorf("hasil bukan PDF (%d byte)", len(pdf))
	}
	if _, err := m.Cetak(context.Background(), "../rahasia", d, nil); err == nil {
		t.Error("nama template dengan jalur harus ditolak")
	}
}

// TestPDFHasilLab menyusun PDF hasil laboratorium sungguhan bila Typst terpasang.
func TestPDFHasilLab(t *testing.T) {
	m := typst.Baru(rmekapuas.Assets, "", 2)
	if !m.Tersedia() {
		t.Skip("Typst belum terpasang; uji PDF dilewati")
	}
	now := time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC)
	b := loket.Baris{K: loket.Kunjungan{ID: "V-0009", Daftar: now, Nakes: "dr. Contoh A"},
		P: loket.Pasien{Nama: "Paulus Dummy", NoRM: "RM-100008", NIK: "9999000000000008", JK: "L", TglLahir: time.Date(1999, 4, 25, 0, 0, 0, 0, time.UTC)}}
	h := lab.Hasil{VID: "V-0009", Valid: true, ValidOleh: "ATLM Contoh", ValidAt: now, Catatan: "sampel #1 [uji] $x$",
		Item: []lab.Item{{Kode: "GDS", Nilai: "45", Tanda: "LL"}, {Kode: "HB", Nilai: "14", Tanda: "N"}}}
	order := []rajal.LabDef{{Kode: "GDS", Nama: "Glukosa sewaktu", LOINC: "2345-7", Satuan: "mg/dL"}, {Kode: "HB", Nama: "Hemoglobin", LOINC: "718-7", Satuan: "g/dL"}}
	d := DataLab(loket.Unit{ID: "pkm-mantangai", Nama: "Puskesmas Mantangai", Kode: "P6203"}, b, h, order, now)
	if d.No != "LAB/P6203/V-0009/2026" || !d.Kritis || d.Baris[0].Tanda != "Kritis rendah" || d.Baris[1].Tanda != "" || d.Pasien.NIK == b.P.NIK {
		t.Fatalf("data hasil lab = %+v", d)
	}
	d.VerifikasiURL, d.PIN = "https://contoh.id/public/verify-qr/AAAA", "1234"
	svg, err := qrsvg.SVG(d.VerifikasiURL)
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := m.Cetak(context.Background(), "hasil_lab", d, map[string][]byte{"qr.svg": []byte(svg)})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Error("hasil bukan PDF")
	}
}

func TestPDFSuratRujukan(t *testing.T) {
	m := typst.Baru(rmekapuas.Assets, "", 2)
	if !m.Tersedia() {
		t.Skip("Typst belum terpasang; uji PDF dilewati")
	}
	now := time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC)
	b := loket.Baris{K: loket.Kunjungan{ID: "V-0010", Daftar: now, Penjamin: "BPJS"},
		P: loket.Pasien{Nama: "Siti Aminah Dummy", JK: "P", NoBPJS: "0009990000001", TglLahir: time.Date(1990, 3, 14, 0, 0, 0, 0, time.UTC)}}
	e := rajal.Encounter{Fields: map[string]string{"rtl": "Rujuk ke FKRTL", "tujuan_rujuk": "Poli Penyakit Dalam RSUD #1"},
		Dx:    []rajal.Dx{{Kode: "E11.8", Display: "Non-insulin-dependent diabetes mellitus with unspecified complications"}},
		Resep: []rajal.Resep{{Nama: "Metformin 500 mg"}}}
	d := DataRujukan(loket.Unit{ID: "pkm-mantangai", Nama: "Puskesmas Mantangai", Kode: "P6203"}, b, e, now)
	if d.BerlakuSampai != tglPanjang(time.Date(2027, 3, 15, 9, 0, 0, 0, loket.WIB)) {
		t.Errorf("berlaku sampai = %q, want 90 hari sejak 15 Desember 2026", d.BerlakuSampai)
	}
	if d.No != "RJK/P6203/V-0010/2026" || d.TglLahir != "14-03-1990" || d.Diberikan != "Metformin 500 mg" || d.NoKartu != "0009990000001" {
		t.Fatalf("data rujukan = %+v", d)
	}
	d.VerifikasiURL, d.PIN = "https://contoh.id/public/verify-qr/AAAA", "1234"
	svg, err := qrsvg.SVG(d.VerifikasiURL)
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := m.Cetak(context.Background(), "surat_rujukan", d, map[string][]byte{"qr.svg": []byte(svg)})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Error("hasil bukan PDF")
	}
}
