package laporan

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/reporting"
)

// TestSasaran: tabel sasaran KMK 920/2025 termuat apa adanya (desa Batanjung, lembar 2027), tahun di luar tabel tidak ada.
func TestSasaran(t *testing.T) {
	s, err := MuatSasaran(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	const batanjung = "62.03.04.2001"
	if l, p, j, ok := s.Nilai(2027, batanjung, "bayi_0_tahun"); !ok || l != 18 || p != 17 || j != 35 {
		t.Errorf("bayi 2027 = %d %d %d %v, want 18 17 35", l, p, j, ok)
	}
	if _, _, j, ok := s.Nilai(2027, batanjung, "ibu_hamil"); !ok || j != 38 {
		t.Errorf("ibu hamil 2027 = %d %v, want 38", j, ok)
	}
	if _, _, j, ok := s.Nilai(2027, batanjung, "wanita_usia_subur_15_49_tahun"); !ok || j != 516 {
		t.Errorf("WUS 2027 = %d %v, want 516", j, ok)
	}
	if _, _, _, ok := s.Nilai(2026, batanjung, "bayi_0_tahun"); ok {
		t.Error("tahun 2026 tidak ada di tabel sasaran")
	}
	if _, ok := s.Kelompok("surviving_infant"); !ok {
		t.Error("kelompok surviving infant tidak ada")
	}
}

// TestSasaranFormulir5: kolom sasaran Formulir 5 menjumlahkan sasaran desa wilayah kerja untuk tahun laporan; tahun di
// luar tabel dan sasaran Baduta (tidak ada di KMK) tampil kosong.
func TestSasaranFormulir5(t *testing.T) {
	h, lk, _ := siapkanHandler(t)
	var err error
	if h.Sasaran, err = MuatSasaran(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	u := lk.UnitByID("pkm-mantangai")
	idx := map[string]int{}
	for i, k := range h.F5 {
		idx[k.Kode] = i
	}
	want := 0
	for _, d := range h.rj.Lk.Desa {
		if d.Puskesmas == u.Nama {
			_, _, j, ok := h.Sasaran.Nilai(2027, d.Kode, "bayi_0_tahun")
			if !ok {
				t.Fatalf("desa %s tanpa sasaran bayi 2027", d.Nama)
			}
			want += j
		}
	}
	_, total := h.HitungF5(SatuUnit(u), time.Date(2027, 1, 1, 0, 0, 0, 0, loket.WIB))
	if i := idx["SASARAN_BAYI"]; !total.Ada(i) || total.Jml(i) != want || want == 0 {
		t.Errorf("sasaran bayi 2027 = %d (ada %v), want %d", total.Jml(i), total.Ada(i), want)
	}
	if total.Ada(idx["SASARAN_BADUTA"]) {
		t.Error("sasaran Baduta tidak ada di KMK, kolom harus kosong")
	}
	if !total.Ada(idx["SASARAN_WUS"]) || !total.Ada(idx["POLIO1"]) {
		t.Error("sasaran WUS dan kolom antigen harus terisi")
	}
	_, total = h.HitungF5(SatuUnit(u), time.Date(2026, 12, 1, 0, 0, 0, 0, loket.WIB))
	if total.Ada(idx["SASARAN_BAYI"]) {
		t.Error("tahun 2026 tidak ada di tabel sasaran")
	}
}

// TestFormulir1: baris otomatis dibaca dari data berversi; formulir memuat bagian klaster Permenkes 19/2024.
func TestFormulir1(t *testing.T) {
	h, lk, _ := siapkanHandler(t)
	var err error
	if h.Sasaran, err = MuatSasaran(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	forms, err := FormIsianBaku(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	h.FormIsian = forms
	f, ok := h.cariFormIsian("formulir-1")
	if !ok {
		t.Fatal("Formulir 1 tidak terdaftar")
	}
	u := lk.UnitByID("pkm-mantangai")
	desa := 0
	jiwa := 0
	for _, d := range h.rj.Lk.Desa {
		if d.Puskesmas == u.Nama {
			desa++
			v := h.Sasaran.penduduk[sasaranKunci{tahun: 2027, desa: d.Kode}]
			jiwa += v[0] + v[1]
		}
	}
	got := map[string]string{}
	klaster := 0
	for _, x := range h.SusunIsian(f, SatuUnit(u), "2027") {
		got[x.Kunci] = x.Teks
		if len(x.Kunci) > 6 && x.Kunci[:6] == "III.B." && x.Jenis == "judul" {
			klaster++
		}
	}
	if got["I.1"] != u.Nama || got["I.2"] != u.Kode || got["I.5"] != u.Karakteristik || got["I.6"] != u.Kemampuan {
		t.Errorf("identitas = %q %q %q %q", got["I.1"], got["I.2"], got["I.5"], got["I.6"])
	}
	if got["II.5"] != strconv.Itoa(desa) || got["II.2"] != strconv.Itoa(jiwa) || jiwa == 0 {
		t.Errorf("wilayah: desa %q (want %d), penduduk %q (want %d)", got["II.5"], desa, got["II.2"], jiwa)
	}
	if got["I.4.d"] != "Kabupaten Kapuas" || got["I.4.e"] != "Kalimantan Tengah" || got["I.4.c"] == "" {
		t.Errorf("alamat: kabupaten %q provinsi %q kecamatan %q", got["I.4.d"], got["I.4.e"], got["I.4.c"])
	}
	if klaster != 7 { // 5 klaster Permenkes 19/2024 + kunjungan keluarga + pelayanan lain lampiran
		t.Errorf("judul bagian III.B = %d, want 7", klaster)
	}
}

// TestSusunBagian: bagian lipat dimulai dari judul sampai dua tingkat; status merah, kuning, hijau menurut sel isian
// (sel rumus tidak dihitung).
func TestSusunBagian(t *testing.T) {
	isi := func(ada ...bool) []Sel {
		var s []Sel
		for _, a := range ada {
			s = append(s, Sel{Ada: a})
		}
		return s
	}
	baris := []TampilIsian{
		{BarisIsian: BarisIsian{Kunci: "A", Jenis: "judul", Label: "A. Satu"}},
		{BarisIsian: BarisIsian{Kunci: "A.1", Jenis: "angka"}, Sel: isi(true, true)},
		{BarisIsian: BarisIsian{Kunci: "A.2", Jenis: "angka"}, Sel: []Sel{{Ada: false}, {Rumus: true}}},
		{BarisIsian: BarisIsian{Kunci: "B", Jenis: "judul", Label: "B. Dua"}},
		{BarisIsian: BarisIsian{Kunci: "B.1.a", Jenis: "judul", Label: "anak judul"}},
		{BarisIsian: BarisIsian{Kunci: "B.1", Jenis: "pilihan"}, Sel: isi(false)},
		{BarisIsian: BarisIsian{Kunci: "C", Jenis: "judul", Label: "C. Tiga"}},
		{BarisIsian: BarisIsian{Kunci: "C.1", Jenis: "catatan"}},
	}
	bag, r := SusunBagian(baris)
	if len(bag) != 3 || bag[0].Kelas() != "kuning" || bag[1].Kelas() != "merah" || bag[2].Kelas() != "" {
		t.Fatalf("kelas = %q %q %q (%d bagian)", bag[0].Kelas(), bag[1].Kelas(), bag[2].Kelas(), len(bag))
	}
	if len(bag[1].Isi) != 2 || bag[1].Judul.Label != "B. Dua" {
		t.Errorf("bagian B = %+v", bag[1])
	}
	if r.Total != 4 || r.Terisi != 2 || r.Persen != 50 || r.Kelas != "kuning" || len(r.Belum) != 2 {
		t.Errorf("ringkas = %+v", r)
	}
}

// TestMingguEpid: minggu dimulai hari Minggu; minggu ke-1 memuat 4 Januari; pergantian tahun.
func TestMingguEpid(t *testing.T) {
	cek := func(y, m, d, wantTh, wantMg int, wantAwal string) {
		t.Helper()
		th, mg, a := MingguEpid(time.Date(y, time.Month(m), d, 10, 0, 0, 0, loket.WIB))
		if th != wantTh || mg != wantMg || a.Format("2006-01-02") != wantAwal {
			t.Errorf("%d-%02d-%02d = %d minggu %d awal %s, want %d minggu %d awal %s", y, m, d, th, mg, a.Format("2006-01-02"), wantTh, wantMg, wantAwal)
		}
	}
	cek(2026, 1, 4, 2026, 1, "2026-01-04")    // 4 Januari 2026 hari Minggu
	cek(2026, 1, 3, 2025, 53, "2025-12-28")   // Sabtu sebelum minggu ke-1 2026
	cek(2026, 12, 13, 2026, 50, "2026-12-13") // Minggu
	cek(2026, 12, 12, 2026, 49, "2026-12-06") // Sabtu
	cek(2027, 1, 1, 2026, 52, "2026-12-27")   // 4 Januari 2027 hari Senin: minggu ke-1 2027 mulai 3 Januari
	if n := JumlahMinggu(2025); n != 53 {
		t.Errorf("JumlahMinggu(2025) = %d, want 53", n)
	}
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, loket.WIB)
	if a := MingguLaporan("", now); KunciMinggu(a) != "2026-49" {
		t.Errorf("bawaan = %s, want minggu lalu 2026-49", KunciMinggu(a))
	}
	if a := MingguLaporan("2026-50", now); KunciMinggu(a) != "2026-50" {
		t.Errorf("pilih minggu berjalan = %s", KunciMinggu(a))
	}
	if a := MingguLaporan("2026-51", now); KunciMinggu(a) != "2026-49" {
		t.Error("minggu depan tidak boleh dipilih")
	}
}

// TestSusunBagianAnak: sub-judul (mis. "A.3", "III.A", "5.c") dilipat di dalam induknya; baris setingkat sub-judul
// sesudahnya (mis. "5.d") kembali ke induk; baris tingkat teratas tanpa judul (mis. "3") menjadi bagian lepas.
func TestSusunBagianAnak(t *testing.T) {
	j := func(k string) TampilIsian {
		return TampilIsian{BarisIsian: BarisIsian{Kunci: k, Jenis: "judul", Label: k}}
	}
	a := func(k string) TampilIsian {
		return TampilIsian{BarisIsian: BarisIsian{Kunci: k, Jenis: "angka"}, Sel: []Sel{{}}}
	}
	bag, r := SusunBagian([]TampilIsian{j("A"), a("A.1"), j("A.3"), a("A.3.a"), j("B"), a("B.1"),
		j("III"), j("III.A"), a("III.A.1"), j("III.B"), a("III.B.1"), a("3"), j("5"), j("5.c"), a("5.c.1"), a("5.d")})
	susun := func(b BagianIsian) string {
		var x []string
		for _, it := range b.Isi {
			if it.Sub != nil {
				var y []string
				for _, z := range it.Sub.Isi {
					y = append(y, z.Baris.Kunci)
				}
				x = append(x, it.Sub.Judul.Kunci+"["+strings.Join(y, ",")+"]")
			} else {
				x = append(x, it.Baris.Kunci)
			}
		}
		k := b.Judul.Kunci
		if b.Lepas {
			k = "lepas"
		}
		return k + ":" + strings.Join(x, " ")
	}
	var got []string
	for _, b := range bag {
		got = append(got, susun(b))
	}
	want := "A:A.1 A.3[A.3.a] | B:B.1 | III:III.A[III.A.1] III.B[III.B.1] | lepas:3 | 5:5.c[5.c.1] 5.d"
	if strings.Join(got, " | ") != want {
		t.Errorf("bagian =\n%s\nwant\n%s", strings.Join(got, " | "), want)
	}
	if bag[2].Total != 2 || bag[0].Total != 2 || len(r.Belum) != 4 {
		t.Errorf("total III = %d, A = %d, belum = %d", bag[2].Total, bag[0].Total, len(r.Belum))
	}
}

// TestSusunBagianF10: Formulir 10 dibagi menurut bagian I sampai V; sub-judul bernomor (I.4) tetap di bagian I; sel
// isian dihitung (Baru dan Lama sendiri-sendiri), baris otomatis tidak.
func TestSusunBagianF10(t *testing.T) {
	h, _, _ := siapkanHandler(t)
	var err error
	if h.F10, err = MuatFormulir10(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	var baris []NilaiF10
	for _, d := range h.F10 {
		baris = append(baris, NilaiF10{BarisF10Def: d, Isian: d.Sumber == "isian"})
	}
	bag := SusunBagianF10(baris)
	if len(bag) != 5 || bag[0].Judul.Bagian != "I" || bag[4].Judul.Bagian != "V" {
		t.Fatalf("bagian = %d", len(bag))
	}
	if bag[0].Isian != 3 || bag[0].Kelas() != "merah" || bag[3].Isian != 0 || bag[3].Pesan() != "Otomatis dari RME" {
		t.Errorf("I isian %d kelas %q; IV isian %d pesan %q", bag[0].Isian, bag[0].Kelas(), bag[3].Isian, bag[3].Pesan())
	}
}

// TestSusunKelompokLB1: baris kesakitan dikelompokkan per kelompok A sampai O dengan jumlah kasus.
func TestSusunKelompokLB1(t *testing.T) {
	g := SusunKelompokLB1([]reporting.BarisLB1{{Jenis: "kelompok", No: "A"}, {Jenis: "penyakit", Total: 2}, {Jenis: "induk"},
		{Jenis: "sub", Total: 1}, {Jenis: "kelompok", No: "B"}, {Jenis: "penyakit"}})
	if len(g) != 2 || g[0].Kasus != 3 || len(g[0].Baris) != 3 || g[1].Kasus != 0 {
		t.Errorf("kelompok = %+v", g)
	}
	if g := SusunKelompokLB1([]reporting.BarisLB1{{Jenis: "penyakit", Total: 1}}); len(g) != 1 || g[0].AdaJudul {
		t.Error("formulir tanpa kelompok menjadi satu grup tanpa judul")
	}
}

// TestLaporanKlasterSasaran: kolom sasaran Laporan Klaster dibaca dari tabel sasaran per desa untuk tahun laporan dan
// persen dihitung terhadapnya; lingkup kabupaten menampilkan satu baris per Puskesmas.
func TestLaporanKlasterSasaran(t *testing.T) {
	h, lk, _ := siapkanHandler(t)
	var err error
	if h.Sasaran, err = MuatSasaran(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	if h.FormIsian, err = FormIsianBaku(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	h.Isian = NewStoreIsian()
	f, ok := h.cariFormIsian("klaster/pws-anc")
	if !ok || f.Bagian != BagianKlaster {
		t.Fatal("PWS ANC tidak terdaftar sebagai Laporan Klaster")
	}
	u := lk.UnitByID("pkm-mantangai")
	desa := h.DesaWilayah(u)
	var b BarisIsian
	for _, x := range f.Baris {
		if x.Kunci == "C.1" {
			b = x
		}
	}
	k4 := 5
	if err := h.Isian.Simpan(context.Background(), u.ID, f.Kode, "2027-03", kunciSel(b, 1, desa[0]), Nilai{Baru: &k4}, audit.Sebagai("kapus")); err != nil {
		t.Fatal(err)
	}
	var kode string
	for _, d := range h.rj.Lk.Desa {
		if d.Puskesmas == u.Nama && d.Nama == desa[0] {
			kode = d.Kode
		}
	}
	_, _, sas, _ := h.Sasaran.Nilai(2027, kode, "ibu_hamil")
	for _, tp := range h.SusunIsian(f, SatuUnit(u), "2027-03") {
		if tp.Kunci != "C.1" {
			continue
		}
		s := tp.Desa[0].Sel
		if !s[0].Rumus || s[0].Nilai != sas || s[1].Nilai != 5 || s[2].Teks() != TeksPersen(reporting.Persepuluhan(5, sas)) {
			t.Errorf("desa %s: sasaran %d (want %d), K4 %d, persen %q", desa[0], s[0].Nilai, sas, s[1].Nilai, s[2].Teks())
		}
		if !tp.Total[0].Ada || tp.Total[0].Nilai < sas {
			t.Errorf("jumlah sasaran = %d", tp.Total[0].Nilai)
		}
	}
	kab := Lingkup{Kode: "kab", Units: lk.Units}
	for _, tp := range h.SusunIsian(f, kab, "2027-03") {
		if tp.Kunci != "C.1" {
			continue
		}
		if len(tp.Desa) != len(lk.Units) {
			t.Fatalf("lingkup kabupaten = %d baris, want %d Puskesmas", len(tp.Desa), len(lk.Units))
		}
		for _, d := range tp.Desa {
			if d.Desa == u.Nama && (d.Sel[1].Nilai != 5 || d.Sel[1].Nama != "") {
				t.Errorf("baris %s: K4 %d, input %q (harus jumlah isian, hanya baca)", d.Desa, d.Sel[1].Nilai, d.Sel[1].Nama)
			}
		}
	}
}
