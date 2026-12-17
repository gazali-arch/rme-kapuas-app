package publicportal_test

import (
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
)

func muat(t *testing.T) (*publicportal.Wilayah, []*publicportal.Puskesmas) {
	t.Helper()
	w, err := publicportal.LoadWilayah(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("LoadWilayah: %v", err)
	}
	db, err := publicportal.LoadPuskesmasDB(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("LoadPuskesmasDB: %v", err)
	}
	return w, publicportal.BuildPuskesmas(w, db)
}

func TestJumlahWilayah(t *testing.T) {
	w, pkm := muat(t)
	if len(w.Kecamatan) != 17 {
		t.Errorf("kecamatan = %d, want 17", len(w.Kecamatan))
	}
	if n := w.JumlahDesa(); n != 231 {
		t.Errorf("desa/kelurahan = %d, want 231", n)
	}
	if len(pkm) != 26 {
		t.Errorf("Puskesmas = %d, want 26", len(pkm))
	}
}

func TestSetiapDesaPunyaSatuPuskesmas(t *testing.T) {
	w, pkm := muat(t)
	pemilik := map[string]string{}
	for _, p := range pkm {
		if len(p.Wilker) == 0 {
			t.Errorf("%s tidak punya wilayah kerja", p.Nama)
		}
		for _, d := range p.Wilker {
			if lama, ada := pemilik[d.Kode]; ada {
				t.Errorf("desa %s dimiliki dua Puskesmas: %s dan %s", d.Nama, lama, p.Nama)
			}
			pemilik[d.Kode] = p.Nama
		}
	}
	for _, k := range w.Kecamatan {
		for _, d := range k.Desa {
			if _, ok := pemilik[d.Kode]; !ok {
				t.Errorf("desa %s (%s) tidak masuk wilayah kerja Puskesmas mana pun", d.Nama, k.Nama)
			}
			if len(d.Polys) == 0 {
				t.Errorf("desa %s tanpa bentuk peta", d.Nama)
			}
		}
	}
	if len(pemilik) != 231 {
		t.Errorf("desa terpetakan ke Puskesmas = %d, want 231", len(pemilik))
	}
}

func TestSaranaDesa(t *testing.T) {
	w, _ := muat(t)
	desa, pustu, pos, lin, posyandu, sekolah := 0, 0, 0, 0, 0, 0
	for _, k := range w.Kecamatan {
		for _, d := range k.Desa {
			if d.Sarana == nil {
				continue
			}
			desa++
			if d.Sarana.Status == "" {
				t.Errorf("desa %s: sumber data sarana kosong", d.Nama)
			}
			pustu += d.Sarana.Pustu
			pos += d.Sarana.Poskesdes
			lin += d.Sarana.Polindes
			if d.Sarana.Posyandu > 0 {
				posyandu += d.Sarana.Posyandu
			}
			if d.Sarana.SD >= 0 {
				sekolah++
			}
		}
	}
	if desa != 231 {
		t.Errorf("desa dengan data sarana = %d, want 231", desa)
	}
	// Total menurut Keputusan Bupati Kapuas 22/DINKES/000/XII.2026: 295 UPKDK.
	if pustu != 123 || pos != 128 || lin != 44 || pustu+pos+lin != 295 {
		t.Errorf("UPKDK: pustu %d, poskesdes %d, polindes %d (total %d), want 123/128/44 (295)", pustu, pos, lin, pustu+pos+lin)
	}
	// Posyandu: 398 dari 402 baris sumber cocok dengan desa. Sekolah: seluruh 231 desa terisi (SD sampai SMA/SMK).
	if posyandu != 398 {
		t.Errorf("total posyandu = %d, want 398", posyandu)
	}
	if sekolah != 231 {
		t.Errorf("desa dengan data sekolah = %d, want 231", sekolah)
	}
}

func TestTipDesa(t *testing.T) {
	d := &publicportal.Desa{Jenis: "Desa", Nama: "Contoh", Sarana: &publicportal.Sarana{Pustu: 1, Poskesdes: 2, Polindes: 0, Posyandu: -1, SD: -1, SMP: -1, SMA: -1, Status: "Kepbup 22/2026"}}
	got := publicportal.TipDesa(d, "Puskesmas Uji")
	for _, want := range []string{"Desa Contoh", "Wilayah kerja Puskesmas Uji", "Pustu 1", "Poskesdes 2", "Polindes 0", "belum ada data"} {
		if !strings.Contains(got, want) {
			t.Errorf("tooltip tidak memuat %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Sumber") || strings.Contains(got, "Kepbup") {
		t.Errorf("tooltip tidak boleh menyebut sumber: %q", got)
	}
	d.Sarana.Posyandu, d.Sarana.SD, d.Sarana.SMP, d.Sarana.SMA, d.Sarana.Status = 5, 3, 1, 0, "contoh"
	got = publicportal.TipDesa(d, "")
	for _, want := range []string{"Posyandu 5", "SD/MI 3", "SMP/MTs 1", "SMA/MA/SMK 0", "data sarana contoh"} {
		if !strings.Contains(got, want) {
			t.Errorf("tooltip lengkap tidak memuat %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Wilayah kerja") {
		t.Errorf("tanpa nama Puskesmas tidak boleh ada baris wilayah kerja: %q", got)
	}
	d.Sarana = nil
	if got := publicportal.TipDesa(d, ""); got != "Desa Contoh" {
		t.Errorf("tanpa data sarana: %q", got)
	}
}

func TestKoordinatTeks(t *testing.T) {
	if got := publicportal.KoordinatTeks(-2.844443, 114.519157); got != "2,84444° LS, 114,51916° BT" {
		t.Errorf("KoordinatTeks = %q", got)
	}
}

func TestPendudukKMK920(t *testing.T) {
	w, _ := muat(t)
	total, desa := 0, 0
	for _, k := range w.Kecamatan {
		for _, d := range k.Desa {
			if p, ok := d.Penduduk[2027]; ok {
				total += p.Jumlah()
				desa++
			}
		}
	}
	// KMK HK.01.07/MENKES/920/2025, proyeksi 2027.
	if desa != 231 || total != 443276 {
		t.Errorf("penduduk 2027: %d desa, %d jiwa; want 231 dan 443276", desa, total)
	}
	data := map[int]publicportal.Penduduk{2027: {}, 2028: {}, 2030: {}}
	for sekarang, want := range map[int]int{2026: 2027, 2027: 2027, 2029: 2030, 2031: 2030} {
		if got := publicportal.TahunPenduduk(data, sekarang); got != want {
			t.Errorf("TahunPenduduk(%d) = %d, want %d", sekarang, got, want)
		}
	}
	if publicportal.TahunPenduduk(nil, 2026) != 0 {
		t.Error("tanpa data harus 0")
	}
	if got := publicportal.Ribuan(443276); got != "443.276" {
		t.Errorf("Ribuan = %q", got)
	}
}

func TestFasyankesKecamatan(t *testing.T) {
	w, err := publicportal.LoadWilayah(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("LoadWilayah: %v", err)
	}
	selat, ok := w.FasyankesKecamatan("62.03.01")
	if !ok || selat.Nama != "Selat" || selat.RumahBersalin != 51 || selat.Apotek != 29 || selat.Dokter != 16 || selat.Tahun != 2026 {
		t.Errorf("Selat = %+v %v", selat, ok)
	}
	kab, rsud, ok := w.FasyankesKabupaten()
	if !ok || kab.Pkm != 26 || kab.RumahSakit != 2 || kab.Apotek != 43 || rsud.Dokter != 16 || rsud.Paramedis != 263 || rsud.Apoteker != 10 {
		t.Errorf("kabupaten = %+v RSUD = %+v %v", kab, rsud, ok)
	}
	if _, ada := w.FasyankesKecamatan("62.03.99"); ada {
		t.Error("kecamatan tidak dikenal tidak boleh punya data")
	}
}
