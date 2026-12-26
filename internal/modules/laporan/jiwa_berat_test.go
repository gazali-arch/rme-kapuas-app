package laporan

import (
	"context"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func TestMuatKodeJiwaBeratHanyaStatusSumber(t *testing.T) {
	kode, err := MuatKodeJiwaBerat(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split("F20,F20.0,F20.1,F20.2,F20.3,F20.4,F20.5,F20.6,F20.8,F20.9,F21,F22,F22.0,F22.8,F22.9,F23,F23.0,F23.1,F23.2,F23.3,F23.8,F23.9,F24,F25,F25.0,F25.1,F25.2,F25.8,F25.9,F28,F29,F30.2,F31,F31.0,F31.1,F31.2,F31.3,F31.4,F31.5,F31.6,F31.7,F31.8,F31.9,F32.3,F33.3", ",")
	if strings.Join(kode, ",") != strings.Join(want, ",") {
		t.Errorf("kode = %v, want %v", kode, want)
	}
}

func TestDxJiwaBeratKode(t *testing.T) {
	for _, k := range append(strings.Split("F20,F20.0,F20.1,F20.2,F20.3,F20.4,F20.5,F20.6,F20.8,F20.9,F21,F22,F22.0,F22.8,F22.9,F23,F23.0,F23.1,F23.2,F23.3,F23.8,F23.9,F24,F25,F25.0,F25.1,F25.2,F25.8,F25.9,F28,F29,F30.2,F31,F31.0,F31.1,F31.2,F31.3,F31.4,F31.5,F31.6,F31.7,F31.8,F31.9,F32.3,F33.3", ","), "f23.0", " F23.2 ", "f20.0", " F21 ", "F23.4", "F25.3", "F22.1") {
		if !DxJiwaBerat([]rajal.Dx{{Kode: k}}) || !DxSensitif([]rajal.Dx{{Kode: k}}) {
			t.Errorf("%q harus jiwa berat dan sensitif", k)
		}
	}
	// Kontrol negatif: ODGJ berat = kelompok psikotik F20-F29 (PMK 31/2019 Formulir 11 no. 7; tanpa F26/F27 yang tidak ada
	// di PPDGJ-III dan ICD-10 2010) ditambah keputusan pemilik: bipolar F31, mania psikotik F30.2, depresi berat
	// psikotik F32.3 dan F33.3. Depresi tanpa gejala psikotik (F32.0-F32.2, F33.0-F33.2), hipomania, cemas, napza, dst. tidak.
	for _, k := range []string{"F10.2", "F30.0", "F30.1", "F30.8", "F32.0", "F32.1", "F32.2", "F32.8", "F33.0", "F33.2", "F34.0", "F41.1", "F45.0", "F60.3", "F90.0", "F26", "F27", "F2", "F200", "F201", "F210", "F230", "F232", "F250", "F310", "F323", "F", "", "J06.9"} {
		if DxJiwaBerat([]rajal.Dx{{Kode: k}}) {
			t.Errorf("%q tidak boleh tercakup jiwa berat", k)
		}
	}
	// Turunan yang tidak ditulis sendiri di berkas (mis. karakter kelima F20.x0, atau F23.4 yang tidak ada di PPDGJ-III)
	// tetap ikut lewat induknya; ini perilaku awalan, aman karena menyamarkan lebih banyak.
	if !DxJiwaBerat([]rajal.Dx{{Kode: "F23.4"}}) {
		t.Error("F23.4 turunan F23, harus ikut tersamar")
	}
	if DxJiwaBerat(nil) {
		t.Error("tanpa diagnosis bukan jiwa berat")
	}
	if !DxJiwaBerat([]rajal.Dx{{Kode: "J06.9"}, {Kode: "F20.0"}}) {
		t.Error("diagnosis kedua harus terbaca")
	}
	// HIV dan TB tidak hilang.
	for _, k := range []string{"B20.0", "Z21", "A15.0"} {
		if !DxSensitif([]rajal.Dx{{Kode: k}}) {
			t.Errorf("%s harus tetap sensitif", k)
		}
	}
}

func TestF15JiwaBeratTersamarMenurutPeran(t *testing.T) {
	h, lk, rj := siapkanHandler(t)
	meninggalDenganDx(t, lk, rj, loket.Pasien{NIK: nikSens, Nama: namaSens, Alamat: alSens}, "F20.0")
	meninggalDenganDx(t, lk, rj, loket.Pasien{NIK: nikBiasa, Nama: namaBiasa, Alamat: alBiasa}, "F32.0")
	now := lk.Now().In(loket.WIB)
	awal := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	l := SatuUnit(lk.UnitByID("pkm-mantangai"))
	for _, tc := range []struct {
		peran string
		samar bool
	}{{"dinkes_bidang", true}, {"kapus", true}, {"admin_puskesmas", true}, {"dokter", false}, {"perawat", false}, {"bidan", false}} {
		r := httptest.NewRequest("GET", "/", nil)
		r = r.WithContext(auth.WithSession(context.Background(), auth.Session{Aktif: auth.Penugasan{Peran: tc.peran}}))
		samar := samarkanSensitif(r)
		if samar != tc.samar {
			t.Fatalf("samarkanSensitif(%s) = %v, want %v", tc.peran, samar, tc.samar)
		}
		baris := h.HitungF15(l, awal, true, samar)
		if len(baris) != 2 {
			t.Fatalf("%s: baris = %d", tc.peran, len(baris))
		}
		if samar {
			s := cari(t, baris, "Sar")
			if s.Nama != "Sar***********" || s.NIK != "31**************" || s.Diagnosa != teksDiagnosisSensitif || strings.Contains(s.ICD, "F20") {
				t.Errorf("%s: baris jiwa berat tidak tersamar: %+v", tc.peran, s)
			}
			// Kontrol negatif: F32.0 tetap lengkap untuk Kapus.
			if tc.peran == "kapus" {
				b := cari(t, baris, "Budi")
				if b.Nama != namaBiasa || b.ICD != "F32.0" {
					t.Errorf("baris F32.0 berubah: %+v", b)
				}
			}
		} else {
			s := cari(t, baris, "Sarifah")
			if s.NIK != nikSens || !strings.HasPrefix(s.ICD, "F20") {
				t.Errorf("%s: peran klinis harus lengkap: %+v", tc.peran, s)
			}
		}
	}
}

func TestF19IbuJiwaBeratTersamar(t *testing.T) {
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
	ibuS := tambah(nikSens, "Ratna Dewi", "F20.3")
	ibuB := tambah(nikBiasa, "Wulan Sari", "F41.1")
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
	if baris[0].Nama != "Bay*******" || strings.Contains(baris[0].Alamat, "Kenanga") {
		t.Errorf("baris jiwa berat tidak tersamar: %+v", baris[0])
	}
	if baris[1].Nama != "Bayi Wulan" {
		t.Errorf("kontrol F41.1 berubah: %+v", baris[1])
	}
	if lengkap := h.HitungF19(SatuUnit(u), awal, true, false); lengkap[0].Nama != "Bayi Ratna" {
		t.Errorf("peran klinis harus lengkap: %+v", lengkap[0])
	}
}

func TestKunjunganRumahRiwayatJiwaBerat(t *testing.T) {
	h, lk, rj := siapkanHandler(t)
	const unit = "pkm-mantangai"
	jiwa := pasienRiwayat(t, lk, rj, unit, "3103000000000011", "Pasien Jiwa", "UMUM", "dr. Contoh A", "F20.1")
	kontrol := pasienRiwayat(t, lk, rj, unit, "3103000000000012", "Pasien Cemas", "UMUM", "dr. Contoh A", "F41.1")
	out := h.tandaiRiwayatSensitif(rekapDari(jiwa, kontrol))
	if !out.Baris[0].Sensitif || out.Baris[1].Sensitif {
		t.Errorf("Sensitif = %v, %v; want true, false", out.Baris[0].Sensitif, out.Baris[1].Sensitif)
	}
}

// Psikotik akut (F23) dan skizoafektif (F25) termasuk ODGJ berat menurut PMK 31/2019 Formulir 11 no. 7: tersamar di
// F15 untuk peran non-klinis, lengkap untuk dokter.
func TestF15PsikotikAkutDanSkizoafektifTersamar(t *testing.T) {
	h, lk, rj := siapkanHandler(t)
	meninggalDenganDx(t, lk, rj, loket.Pasien{NIK: "9999000000000071", Nama: "Hasan Basri", Alamat: "Jl. Melati 3"}, "F23.0")
	meninggalDenganDx(t, lk, rj, loket.Pasien{NIK: "9999000000000072", Nama: "Mawar Indah", Alamat: "Jl. Kenanga 4"}, "F25.9")
	now := lk.Now().In(loket.WIB)
	awal := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	l := SatuUnit(lk.UnitByID("pkm-mantangai"))
	baris := h.HitungF15(l, awal, true, true)
	if len(baris) != 2 {
		t.Fatalf("baris = %d, want 2", len(baris))
	}
	for _, awalan := range []string{"Has", "Maw"} {
		s := cari(t, baris, awalan)
		if s.Diagnosa != teksDiagnosisSensitif || strings.Contains(s.ICD, "F2") || strings.Contains(s.NIK, "9999000000000") {
			t.Errorf("baris %s tidak tersamar: %+v", awalan, s)
		}
	}
	lengkap := h.HitungF15(l, awal, true, false)
	if s := cari(t, lengkap, "Hasan"); s.NIK != "9999000000000071" || !strings.HasPrefix(s.ICD, "F23") {
		t.Errorf("peran klinis harus lengkap: %+v", s)
	}
}

// Cadangan dipakai bila berkas tertanam gagal dibaca: tiap kodenya harus ada di CSV, supaya keduanya tidak melenceng.
func TestKodeJiwaBeratCadanganSelarasCSV(t *testing.T) {
	kode, err := MuatKodeJiwaBerat(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	ada := map[string]bool{}
	for _, k := range kode {
		ada[k] = true
	}
	for _, c := range kodeJiwaBeratCadangan {
		if !ada[c] {
			t.Errorf("cadangan %q tidak ada di CSV", c)
		}
	}
	for _, k := range kode {
		if !strings.Contains(k, ".") && !slices.Contains(kodeJiwaBeratCadangan, k) {
			t.Errorf("kode induk %q ada di CSV tetapi tidak di cadangan", k)
		}
	}
}
