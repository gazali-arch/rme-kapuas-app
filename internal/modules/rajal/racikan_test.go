package rajal_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

const (
	kfaParasetamol = "92001267" // Paracetamol 500 mg Tablet
	kfaCTM         = "92000565" // Chlorphenamine Maleate 4 mg Tablet
)

func racikDTD(jumlah int, bahan ...rajal.BahanRacik) rajal.Resep {
	return rajal.Resep{Nama: "uji", Jumlah: jumlah, Racikan: &rajal.Racikan{Jenis: rajal.RacikanDTD, Bentuk: "kapsul", Bahan: bahan}}
}

func bahanDTD(nama, dosis, kuat string) rajal.BahanRacik {
	return rajal.BahanRacik{Kfa: kfaParasetamol, Nama: nama, DosisPerJadi: dosis, SatuanDosis: "mg", KekuatanSediaan: kuat, SatuanKekuatan: "mg"}
}

// Contoh resmi Playbook Pelayanan Kefarmasian: 125 mg per kapsul x 20 kapsul dari tablet 500 mg = 5 tablet.
func TestHitungRacikanContohPlaybook(t *testing.T) {
	kb, err := racikDTD(20, bahanDTD("Paracetamol 500 mg Tablet", "125", "500")).Hitung()
	if err != nil {
		t.Fatal(err)
	}
	if len(kb) != 1 || kb[0].Tepat != "5" || kb[0].Stok != 5 {
		t.Fatalf("d.t.d.: %+v", kb)
	}
	// non-d.t.d.: 10 tablet dibagi menjadi 30 kapsul; jumlah sediaan dipakai apa adanya.
	r := rajal.Resep{Jumlah: 30, Racikan: &rajal.Racikan{Jenis: rajal.RacikanNonDTD, Bentuk: "kapsul",
		Bahan: []rajal.BahanRacik{{Kfa: kfaParasetamol, Nama: "P", JumlahSediaan: "10"}}}}
	kb, err = r.Hitung()
	if err != nil || kb[0].Tepat != "10" || kb[0].Stok != 10 {
		t.Fatalf("non-d.t.d.: %+v %v", kb, err)
	}
}

// Pembulatan: non-narkotika dibulatkan ke atas untuk stok, nilai tepat tetap ditampilkan; tanpa kesalahan float.
func TestHitungRacikanPembulatanNonNarkotika(t *testing.T) {
	for _, tc := range []struct {
		ket, dosis, kuat string
		jumlah           int
		tepat            string
		stok             int
	}{
		{"pecahan setengah", "250", "500", 15, "7,5", 8},
		{"tak habis dibagi", "100", "300", 20, "±6,6667", 7},
		{"desimal kecil", "0,1", "0,3", 3, "1", 1},
		{"tepat bulat dari desimal", "62,5", "500", 8, "1", 1},
		{"sedikit di atas bulat", "100,01", "500", 5, "1,0001", 2},
	} {
		kb, err := racikDTD(tc.jumlah, bahanDTD("P", tc.dosis, tc.kuat)).Hitung()
		if err != nil {
			t.Errorf("%s: %v", tc.ket, err)
			continue
		}
		if kb[0].Tepat != tc.tepat || kb[0].Stok != tc.stok {
			t.Errorf("%s: tepat=%q stok=%d, want %q %d", tc.ket, kb[0].Tepat, kb[0].Stok, tc.tepat, tc.stok)
		}
	}
	// non-d.t.d. 7,5 tablet: stok dipotong 8, nilai tepat 7,5.
	r := rajal.Resep{Jumlah: 20, Racikan: &rajal.Racikan{Jenis: rajal.RacikanNonDTD, Bentuk: "bungkus",
		Bahan: []rajal.BahanRacik{{Kfa: kfaParasetamol, Nama: "P", JumlahSediaan: "7,5"}}}}
	kb, err := r.Hitung()
	if err != nil || kb[0].Tepat != "7,5" || kb[0].Stok != 8 {
		t.Fatalf("7,5: %+v %v", kb, err)
	}
}

// Narkotika tidak dibulatkan: kebutuhan tidak bulat ditolak, kebutuhan bulat diterima.
func TestHitungRacikanNarkotikaTidakDibulatkan(t *testing.T) {
	b := bahanDTD("Kodein", "250", "500")
	b.Narkotika = true
	if _, err := racikDTD(15, b).Hitung(); err == nil || !strings.Contains(err.Error(), "narkotika tidak dibulatkan") {
		t.Fatalf("narkotika 7,5 harus ditolak: %v", err)
	}
	kb, err := racikDTD(16, b).Hitung()
	if err != nil || kb[0].Stok != 8 || kb[0].Tepat != "8" || !kb[0].Narkotika {
		t.Fatalf("narkotika bulat: %+v %v", kb, err)
	}
	// non-d.t.d. narkotika pecahan juga ditolak.
	r := rajal.Resep{Jumlah: 10, Racikan: &rajal.Racikan{Jenis: rajal.RacikanNonDTD, Bentuk: "kapsul",
		Bahan: []rajal.BahanRacik{{Kfa: kfaParasetamol, Nama: "N", Narkotika: true, JumlahSediaan: "2,5"}}}}
	if _, err := r.Hitung(); err == nil {
		t.Error("narkotika non-d.t.d. 2,5 harus ditolak")
	}
}

func TestHitungRacikanMasukanTidakSah(t *testing.T) {
	for _, tc := range []struct {
		ket, dosis, kuat string
		jumlah           int
	}{
		{"dosis kosong", "", "500", 10},
		{"kekuatan kosong", "125", "", 10},
		{"notasi ilmiah", "1e3", "500", 10},
		{"pecahan", "1/2", "500", 10},
		{"negatif", "-125", "500", 10},
		{"nol", "0", "500", 10},
		{"nol desimal", "0,0", "500", 10},
		{"titik di depan", ".5", "500", 10},
		{"koma di belakang", "5,", "500", 10},
		{"huruf", "abc", "500", 10},
		{"spasi dalam", "1 2", "500", 10},
		{"terlalu banyak desimal", "0,00001", "500", 10},
		{"terlalu panjang", "12345678", "500", 10},
		{"kekuatan nol", "125", "0", 10},
		{"jumlah nol", "125", "500", 0},
		{"jumlah terlalu besar", "125", "500", 1000},
		{"jumlah negatif", "125", "500", -1},
	} {
		if kb, err := racikDTD(tc.jumlah, bahanDTD("P", tc.dosis, tc.kuat)).Hitung(); err == nil {
			t.Errorf("%s: harus ditolak, dapat %+v", tc.ket, kb)
		}
	}
	b := bahanDTD("P", "125", "500")
	b.SatuanKekuatan = "kg"
	if _, err := racikDTD(10, b).Hitung(); err == nil {
		t.Error("satuan tidak dikenal harus ditolak")
	}
	if _, err := racikDTD(10).Hitung(); err == nil {
		t.Error("tanpa bahan harus ditolak")
	}
	if _, err := (rajal.Resep{Jumlah: 1}).Hitung(); err == nil {
		t.Error("bukan racikan harus ditolak")
	}
	// kebutuhan melebihi batas wajar
	if _, err := racikDTD(999, bahanDTD("P", "9999999", "0,0001")).Hitung(); err == nil || !strings.Contains(err.Error(), "terlalu besar") {
		t.Errorf("kebutuhan raksasa: %v", err)
	}
	// galat menyebut nomor bahan dan berbahasa Indonesia
	_, err := racikDTD(10, bahanDTD("A", "125", "500"), bahanDTD("B", "x", "500")).Hitung()
	if err == nil || !strings.Contains(err.Error(), "bahan 2 (B)") || !strings.Contains(err.Error(), "dosis per satuan jadi") {
		t.Errorf("galat kolom: %v", err)
	}
}

func masukan(bahan ...rajal.MasukanBahan) rajal.MasukanRacikan {
	return rajal.MasukanRacikan{Jenis: rajal.RacikanDTD, Bentuk: "kapsul", Jumlah: 20, Dosis: "3 x 1 kapsul", Aturan: "Sesudah makan", Bahan: bahan}
}

func TestBangunRacikanDariKatalog(t *testing.T) {
	c := katalog(t)
	r, err := c.BangunRacikan(masukan(
		rajal.MasukanBahan{Obat: kfaParasetamol, DosisPerJadi: "125", SatuanDosis: "mg", KekuatanSediaan: "500", SatuanKekuatan: "mg"},
		rajal.MasukanBahan{Obat: "Chlorphenamine Maleate 4 mg Tablet", DosisPerJadi: "2", SatuanDosis: "mg", KekuatanSediaan: "4", SatuanKekuatan: "mg"},
	))
	if err != nil {
		t.Fatal(err)
	}
	if r.Kfa != "" || r.Bentuk != "Racikan kapsul" || r.Jumlah != 20 || r.Racikan == nil || len(r.Racikan.Bahan) != 2 {
		t.Fatalf("resep = %+v", r)
	}
	if r.Racikan.Bahan[0].Kfa != kfaParasetamol || r.Racikan.Bahan[1].Kfa != kfaCTM {
		t.Errorf("kode bahan dari katalog: %+v", r.Racikan.Bahan)
	}
	if !strings.HasPrefix(r.Nama, "Racikan kapsul: Paracetamol") || !strings.Contains(r.Nama, " + Chlorphenamine") {
		t.Errorf("nama = %q bentuk = %q", r.Nama, r.Bentuk)
	}
	if got := r.RingkasBahan(); len(got) != 2 || !strings.Contains(got[0], ": 5 sediaan") || !strings.Contains(got[1], ": 10 sediaan") || !strings.Contains(got[0], "dosis 125 mg per satuan jadi x 20, kekuatan sediaan 500 mg") {
		t.Errorf("ringkas = %v", got)
	}

	for ket, m := range map[string]rajal.MasukanRacikan{
		"tanpa bahan":         masukan(),
		"obat tak dikenal":    masukan(rajal.MasukanBahan{Obat: "zzzzqq", DosisPerJadi: "1", SatuanDosis: "mg", KekuatanSediaan: "1", SatuanKekuatan: "mg"}),
		"obat terlalu pendek": masukan(rajal.MasukanBahan{Obat: "pa", DosisPerJadi: "1", SatuanDosis: "mg", KekuatanSediaan: "1", SatuanKekuatan: "mg"}),
		"nama ambigu":         masukan(rajal.MasukanBahan{Obat: "Tablet", DosisPerJadi: "1", SatuanDosis: "mg", KekuatanSediaan: "1", SatuanKekuatan: "mg"}),
		"obat ganda": masukan(
			rajal.MasukanBahan{Obat: kfaParasetamol, DosisPerJadi: "1", SatuanDosis: "mg", KekuatanSediaan: "1", SatuanKekuatan: "mg"},
			rajal.MasukanBahan{Obat: kfaParasetamol, DosisPerJadi: "1", SatuanDosis: "mg", KekuatanSediaan: "1", SatuanKekuatan: "mg"}),
		"dosis rusak": masukan(rajal.MasukanBahan{Obat: kfaParasetamol, DosisPerJadi: "1e9", SatuanDosis: "mg", KekuatanSediaan: "1", SatuanKekuatan: "mg"}),
	} {
		if _, err := c.BangunRacikan(m); err == nil {
			t.Errorf("%s: harus ditolak", ket)
		}
	}
	m := masukan(rajal.MasukanBahan{Obat: kfaParasetamol, DosisPerJadi: "1", SatuanDosis: "mg", KekuatanSediaan: "1", SatuanKekuatan: "mg"})
	m.Bentuk = "tablet"
	if _, err := c.BangunRacikan(m); err == nil {
		t.Error("bentuk tidak dikenal harus ditolak")
	}
	m = masukan(rajal.MasukanBahan{Obat: kfaParasetamol, DosisPerJadi: "1", SatuanDosis: "mg", KekuatanSediaan: "1", SatuanKekuatan: "mg"})
	m.Jenis = "lain"
	if _, err := c.BangunRacikan(m); err == nil {
		t.Error("jenis tidak dikenal harus ditolak")
	}
	var banyak []rajal.MasukanBahan
	for range rajal.MaksBahanRacikan + 1 {
		banyak = append(banyak, rajal.MasukanBahan{Obat: kfaParasetamol})
	}
	if _, err := c.BangunRacikan(masukan(banyak...)); err == nil || !strings.Contains(err.Error(), "maksimal") {
		t.Errorf("terlalu banyak bahan: %v", err)
	}
	// Nama bahan dari formulir tidak dipercaya: nama selalu dari katalog.
	r, err = c.BangunRacikan(masukan(rajal.MasukanBahan{Obat: kfaParasetamol, DosisPerJadi: "125", SatuanDosis: "mg", KekuatanSediaan: "500", SatuanKekuatan: "mg"}))
	if err != nil || r.Racikan.Bahan[0].Nama != "Paracetamol 500 mg Tablet" {
		t.Errorf("nama dari katalog: %+v %v", r.Racikan, err)
	}
}

// Store: tersimpan lewat penjaga HIV, ubah jumlah dihitung ulang, hapus, audit tanpa isi, JSON bolak-balik.
func TestStoreRacikan(t *testing.T) {
	lk, s := stores(t)
	const vid = "V-0001"
	dok := pelakuUji("dokter", "u-1")
	per := pelakuUji("perawat", "u-p")
	m := masukan(rajal.MasukanBahan{Obat: kfaParasetamol, DosisPerJadi: "125", SatuanDosis: "mg", KekuatanSediaan: "500", SatuanKekuatan: "mg"})
	if err := s.TambahRacikanJaga(vid, m, dok, nil); err != nil {
		t.Fatal(err)
	}
	e := s.Get(vid)
	if len(e.Resep) != 1 || e.Resep[0].Racikan == nil {
		t.Fatalf("resep = %+v", e.Resep)
	}
	// Dua racikan dengan bahan sama diperbolehkan (jumlah dan dosis dapat berbeda).
	if err := s.TambahRacikanJaga(vid, m, dok, nil); err != nil {
		t.Fatalf("racikan kedua: %v", err)
	}
	// Ubah jumlah satuan jadi: hitung ulang; nilai tidak sah ditolak dan data tidak berubah.
	if err := s.UbahResepJaga(vid, 0, "2 x 1", "sebelum makan", 40, dok, nil); err != nil {
		t.Fatal(err)
	}
	if got := s.Get(vid).Resep[0]; got.Jumlah != 40 || got.Dosis != "2 x 1" {
		t.Errorf("ubah: %+v", got)
	}
	if err := s.UbahResepJaga(vid, 0, "x", "y", 0, dok, nil); err == nil {
		t.Error("jumlah 0 pada racikan harus ditolak")
	}
	if got := s.Get(vid).Resep[0].Jumlah; got != 40 {
		t.Errorf("jumlah berubah walau ditolak: %d", got)
	}
	// Narkotika: ubah jumlah menjadi ganjil membuat kebutuhan pecahan, harus ditolak.
	mn := masukan(rajal.MasukanBahan{Obat: kfaCTM, Narkotika: true, DosisPerJadi: "2", SatuanDosis: "mg", KekuatanSediaan: "4", SatuanKekuatan: "mg"})
	if err := s.TambahRacikanJaga(vid, mn, dok, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.UbahResepJaga(vid, 2, "x", "y", 21, dok, nil); err == nil || !strings.Contains(err.Error(), "narkotika tidak dibulatkan") {
		t.Errorf("narkotika ubah ke pecahan: %v", err)
	}
	if err := s.HapusResepJaga(vid, 2, dok, nil); err != nil {
		t.Fatal(err)
	}

	// Audit tidak memuat nama atau kode obat.
	for _, a := range lk.Jejak("pkm-mantangai", 500) {
		l := strings.ToLower(a.Aksi + " " + a.Target)
		if strings.Contains(l, "paracetamol") || strings.Contains(l, kfaParasetamol) || strings.Contains(l, kfaCTM) {
			t.Errorf("audit memuat isi: %+v", a)
		}
	}

	// JSON bolak-balik mempertahankan racikan; resep biasa tidak mendapat kunci baru (sidik tanda tangan lama aman).
	b, err := json.Marshal(s.Get(vid).Resep)
	if err != nil {
		t.Fatal(err)
	}
	var kembali []rajal.Resep
	if err := json.Unmarshal(b, &kembali); err != nil || kembali[0].Racikan == nil || kembali[0].Racikan.Bahan[0].DosisPerJadi != "125" {
		t.Fatalf("json: %v %+v", err, kembali)
	}
	biasa, err := json.Marshal(rajal.Resep{Kfa: kfaParasetamol, Nama: "P", Jumlah: 3})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(biasa), "racikan") {
		t.Errorf("resep biasa memuat kunci racikan: %s", biasa)
	}

	// Penjagaan HIV: izin ditolak pada kunjungan HIV mengembalikan ErrHIVTertutup dan resep tidak bertambah.
	if err := s.TambahDx(vid, "B20.0", "", dok); err != nil {
		t.Fatal(err)
	}
	tolak := rajal.IzinHIV(func(rajal.Encounter) bool { return false })
	n := len(s.Get(vid).Resep)
	if err := s.TambahRacikanJaga(vid, m, per, tolak); !errors.Is(err, rajal.ErrHIVTertutup) {
		t.Errorf("HIV: %v, want ErrHIVTertutup", err)
	}
	if len(s.Get(vid).Resep) != n {
		t.Error("resep bertambah walau ditolak")
	}
}

// Racikan tidak mengacaukan pemeriksaan kelengkapan resep (dosis dan jumlah wajib) dan peringatan alergi berbasis nama.
func TestRacikanKelengkapanDanAlergi(t *testing.T) {
	c := katalog(t)
	r, err := c.BangunRacikan(rajal.MasukanRacikan{Jenis: rajal.RacikanDTD, Bentuk: "kapsul", Jumlah: 10,
		Bahan: []rajal.MasukanBahan{{Obat: kfaParasetamol, DosisPerJadi: "125", SatuanDosis: "mg", KekuatanSediaan: "500", SatuanKekuatan: "mg"}}})
	if err != nil {
		t.Fatal(err)
	}
	kurang := rajal.ResepBelumLengkap(rajal.Encounter{Resep: []rajal.Resep{r}})
	if len(kurang) != 1 || !strings.Contains(kurang[0], "dosis belum diisi") {
		t.Errorf("kelengkapan: %v", kurang)
	}
	w := rajal.PeringatanAlergiObat([]rajal.Resep{r}, "paracetamol")
	if len(w) != 2 {
		t.Errorf("alergi pada nama racikan: %+v", w)
	}
}

// Satuan dosis dan kekuatan sediaan boleh berbeda; hitungan mengonversi (kesalahan 1000 kali tidak terjadi diam-diam).
func TestHitungRacikanKonversiSatuan(t *testing.T) {
	for _, tc := range []struct {
		ket, dosis, sd, kuat, sk string
		jumlah                   int
		tepat                    string
	}{
		{"gram ke miligram", "0,5", "g", "500", "mg", 10, "10"},
		{"miligram ke gram", "500", "mg", "0,5", "g", 10, "10"},
		{"mikrogram ke miligram", "250", "mcg", "0,25", "mg", 4, "4"},
		{"satuan sama", "125", "mg", "500", "mg", 20, "5"},
	} {
		b := rajal.BahanRacik{Kfa: kfaParasetamol, Nama: "P", DosisPerJadi: tc.dosis, SatuanDosis: tc.sd, KekuatanSediaan: tc.kuat, SatuanKekuatan: tc.sk}
		kb, err := racikDTD(tc.jumlah, b).Hitung()
		if err != nil || kb[0].Tepat != tc.tepat {
			t.Errorf("%s: %+v %v, want %s", tc.ket, kb, err, tc.tepat)
		}
	}
	b := bahanDTD("P", "125", "500")
	b.SatuanDosis = ""
	if _, err := racikDTD(10, b).Hitung(); err == nil || !strings.Contains(err.Error(), "satuan dosis") {
		t.Errorf("tanpa satuan dosis: %v", err)
	}
}

// "1.000" bisa berarti seribu atau satu: ditolak, bukan ditebak.
func TestHitungRacikanTitikAmbigu(t *testing.T) {
	for _, dosis := range []string{"1.000", "0.125", "12.345"} {
		_, err := racikDTD(10, bahanDTD("P", dosis, "500")).Hitung()
		if err == nil || !strings.Contains(err.Error(), "ribuan") {
			t.Errorf("%q harus ditolak sebagai ambigu: %v", dosis, err)
		}
	}
	for dosis, tepat := range map[string]string{"7.5": "0,15", "0,125": "0,0025", "250": "5", "1.25": "0,025"} {
		kb, err := racikDTD(10, bahanDTD("P", dosis, "500")).Hitung()
		if err != nil || kb[0].Tepat != tepat {
			t.Errorf("%q: %+v %v, want %s", dosis, kb, err, tepat)
		}
	}
}

// Setiap racikan punya kunci unik (RACIK-n) sehingga peringatan per obat tidak bertabrakan, dan kunci tidak dipakai ulang.
func TestRacikanKunciUnikDanPeringatanAlergi(t *testing.T) {
	_, s := stores(t)
	const vid = "V-0001"
	dok := pelakuUji("dokter", "u-1")
	m := masukan(rajal.MasukanBahan{Obat: kfaParasetamol, DosisPerJadi: "125", SatuanDosis: "mg", KekuatanSediaan: "500", SatuanKekuatan: "mg"})
	m2 := masukan(rajal.MasukanBahan{Obat: kfaCTM, DosisPerJadi: "2", SatuanDosis: "mg", KekuatanSediaan: "4", SatuanKekuatan: "mg"})
	for _, x := range []rajal.MasukanRacikan{m, m2} {
		if err := s.TambahRacikanJaga(vid, x, dok, nil); err != nil {
			t.Fatal(err)
		}
	}
	r := s.Get(vid).Resep
	if r[0].Kfa != "RACIK-1" || r[1].Kfa != "RACIK-2" {
		t.Fatalf("kunci = %q %q", r[0].Kfa, r[1].Kfa)
	}
	// Alergi paracetamol hanya mengenai racikan pertama; kode peringatan tidak bertabrakan.
	w := rajal.PeringatanAlergiObat(r, "paracetamol")
	cocok := 0
	for _, p := range w {
		if strings.HasPrefix(p.Kode, "alergi-cocok-") {
			cocok++
			if p.Kode != "alergi-cocok-RACIK-1" {
				t.Errorf("kode = %q", p.Kode)
			}
		}
	}
	if cocok != 1 {
		t.Errorf("peringatan cocok = %d, want 1 (hanya racikan yang memuat paracetamol)", cocok)
	}
	// Hapus yang pertama lalu tambah: kunci bebas dipakai lagi, tidak ada duplikat.
	if err := s.HapusResepJaga(vid, 0, dok, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.TambahRacikanJaga(vid, m, dok, nil); err != nil {
		t.Fatal(err)
	}
	r = s.Get(vid).Resep
	if len(r) != 2 || r[0].Kfa == r[1].Kfa {
		t.Errorf("kunci setelah hapus dan tambah: %q %q", r[0].Kfa, r[1].Kfa)
	}
}

// Kunjungan yang tidak dikenal ditolak; Pustu ditolak di tingkat Store (bukan hanya handler).
func TestTambahRacikanKunjunganTidakDikenal(t *testing.T) {
	_, s := stores(t)
	m := masukan(rajal.MasukanBahan{Obat: kfaParasetamol, DosisPerJadi: "125", SatuanDosis: "mg", KekuatanSediaan: "500", SatuanKekuatan: "mg"})
	if err := s.TambahRacikanJaga("V-9999", m, pelakuUji("dokter", "u-1"), nil); err == nil {
		t.Error("kunjungan tidak dikenal harus ditolak")
	}
}
