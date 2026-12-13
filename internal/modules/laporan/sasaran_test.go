package laporan

import (
	"strconv"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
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
	if len(bag[1].Baris) != 2 || bag[1].Judul.Label != "B. Dua" {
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

// TestSusunBagianAnak: judul anak (mis. "A.3") tetap di bagian induknya; judul induk tanpa isi (mis. "III" lalu
// "III.A") menjadi judul biasa dan anak-anaknya menjadi bagian sendiri.
func TestSusunBagianAnak(t *testing.T) {
	j := func(k string) TampilIsian {
		return TampilIsian{BarisIsian: BarisIsian{Kunci: k, Jenis: "judul", Label: k}}
	}
	a := func(k string) TampilIsian {
		return TampilIsian{BarisIsian: BarisIsian{Kunci: k, Jenis: "angka"}, Sel: []Sel{{}}}
	}
	bag, _ := SusunBagian([]TampilIsian{j("A"), a("A.1"), j("A.3"), a("A.3.a"), j("B"), a("B.1"),
		j("III"), j("III.A"), a("III.A.1"), j("III.B"), a("III.B.1")})
	var got []string
	for _, b := range bag {
		k := b.Judul.Kunci
		if b.Induk {
			k += "(judul)"
		}
		got = append(got, k)
	}
	if want := "A B III(judul) III.A III.B"; strings.Join(got, " ") != want {
		t.Errorf("bagian = %q, want %q", strings.Join(got, " "), want)
	}
	if len(bag[0].Baris) != 3 || bag[0].Total != 2 {
		t.Errorf("bagian A = %d baris, %d sel; want 3 baris (A.1, A.3, A.3.a), 2 sel", len(bag[0].Baris), bag[0].Total)
	}
}
