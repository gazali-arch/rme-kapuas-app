package rajal_test

import (
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func TestKatalogGeriLanjut(t *testing.T) {
	c := katalog(t)
	if n := len(c.KodeGeriTunggal()); n != 23 {
		t.Errorf("isian geriatri lanjutan = %d, mau 23", n)
	}
	// Kode hanya dari Postman 42.
	cek := []struct{ kel, label, kode string }{
		{"minicog_ingat", "Benar 2 kata", "TK000168"},
		{"cdt_interp", "Gambar jam benar atau tepat", "TK000171"},
		{"interp_ad8", "Curiga gangguan kognitif atau demensia", "698464007"},
		{"interp_sppb", "Mobilitas terbatas", "82971005"},
		{"interp_rapuh", "Sindrom kerapuhan", "TK000238"},
		{"interp_sarc", "Risiko sarkopenia", "TK000250"},
		{"interp_iadl", "Independen atau mandiri", "LA12302-8"},
	}
	for _, x := range cek {
		if p, ok := c.KodeGeriDari(x.kel, x.label); !ok || p.Kode != x.kode {
			t.Errorf("%s/%s = %+v %v, mau kode %s", x.kel, x.label, p, ok, x.kode)
		}
	}
	// Pilihan tanpa kode di Postman 42 tidak boleh ditebak: kode kosong dan ditandai perlu konfirmasi.
	for _, x := range [][2]string{{"minicog_ingat", "Benar 0 kata"}, {"minicog_ingat", "Benar 3 kata"}, {"interp_minicog", "Kemungkinan tidak ada gangguan kognitif"},
		{"interp_minicog", "Kemungkinan gangguan kognitif"}, {"interp_mnasf", "Berisiko malnutrisi"},
		{"interp_ad8", "Normal"}, {"interp_rapuh", "Pra-kerapuhan"}, {"interp_sarc", "Tidak berisiko sarkopenia"}, {"interp_iadl", "Perlu bantuan sesekali"}} {
		p, ok := c.KodeGeriDari(x[0], x[1])
		if !ok || p.Kode != "" || p.Sistem != "" || !strings.Contains(p.Sumber, "perlu konfirmasi") {
			t.Errorf("%v harus tanpa kode dan perlu konfirmasi: %+v %v", x, p, ok)
		}
	}
	// Instrumen depresi (GDS-4 atau GDS-15) menunggu keputusan; tidak boleh ada di bagian ini.
	for _, x := range c.GeriLanjut.Isian {
		if strings.Contains(strings.ToLower(x.Kode), "gds") {
			t.Errorf("isian %s: instrumen depresi menunggu keputusan", x.Kode)
		}
	}
}

// Ambang sumber: batas kategori tepat pada angka di SPEC web-kesehatan-lansia, termasuk batas bawah dan atas.
func TestAmbangGeriLanjut(t *testing.T) {
	c := katalog(t)
	cek := []struct {
		f     string
		skor  string
		inter string
		beda  bool
	}{
		{"minicog", "2", "Kemungkinan gangguan kognitif", false},
		{"minicog", "3", "Kemungkinan gangguan kognitif", true},
		{"minicog", "3", "Kemungkinan tidak ada gangguan kognitif", false},
		{"ad8", "1", "Normal", false},
		{"ad8", "2", "Normal", true},
		{"ad8", "2", "Curiga gangguan kognitif atau demensia", false},
		{"sppb", "9", "Mobilitas terbatas", false},
		{"sppb", "10", "Mobilitas terbatas", true},
		{"mnasf", "7", "Malnutrisi", false},
		{"mnasf", "8", "Berisiko malnutrisi", false},
		{"mnasf", "11", "Berisiko malnutrisi", false},
		{"mnasf", "12", "Status gizi normal", false},
		{"rapuh", "0", "Tidak ada kerapuhan", false},
		{"rapuh", "1", "Pra-kerapuhan", false},
		{"rapuh", "2", "Pra-kerapuhan", false},
		{"rapuh", "3", "Sindrom kerapuhan", false},
		{"rapuh", "3", "Pra-kerapuhan", true},
		{"sarc", "10", "Tidak berisiko sarkopenia", false},
		{"sarc", "11", "Risiko sarkopenia", false},
		{"sarc", "11", "Tidak berisiko sarkopenia", true},
		{"iadl", "2", "Perlu bantuan sesekali", false},
		{"iadl", "3", "Independen atau mandiri", false},
		{"iadl", "8", "Independen atau mandiri", false},
		{"iadl", "0", "Dikerjakan oleh orang lain", false},
	}
	for _, x := range cek {
		e := rajal.Encounter{Fields: map[string]string{"gl_" + x.f + "_total": x.skor, "gl_" + x.f + "_interp": x.inter}}
		w := c.PeringatanGeriLanjut(e)
		if got := len(w) > 0; got != x.beda {
			t.Errorf("%s skor %s interpretasi %q: peringatan %v, mau %v (%+v)", x.f, x.skor, x.inter, got, x.beda, w)
		}
		if err := c.ValidasiGeriLanjut(e.Fields); len(err) != 0 {
			t.Errorf("%s skor %s: galat tak terduga %v", x.f, x.skor, err)
		}
	}
}

func TestValidasiGeriLanjut(t *testing.T) {
	c := katalog(t)
	cek := []struct {
		nama  string
		f     map[string]string
		galat string
	}{
		{"kosong", map[string]string{}, ""},
		{"lengkap", map[string]string{"gl_minicog_ingat": "Benar 2 kata", "gl_cdt_skor": "2", "gl_minicog_total": "4", "gl_lingkar_betis": "31,5", "gl_presbikusis_ka": "Ya", "gl_amt_total": "7"}, ""},
		{"skor di atas maks", map[string]string{"gl_minicog_total": "6"}, "gl_minicog_total"},
		{"ad8 di atas maks", map[string]string{"gl_ad8_total": "9"}, "gl_ad8_total"},
		{"cdt hanya 0 sampai 2", map[string]string{"gl_cdt_skor": "3"}, "gl_cdt_skor"},
		{"sppb 13", map[string]string{"gl_sppb_total": "13"}, "gl_sppb_total"},
		{"desimal pada skor", map[string]string{"gl_mnasf_total": "11,5"}, "gl_mnasf_total"},
		{"negatif", map[string]string{"gl_rapuh_total": "-1"}, "gl_rapuh_total"},
		{"huruf", map[string]string{"gl_sarc_total": "dua"}, "gl_sarc_total"},
		{"sarc 21", map[string]string{"gl_sarc_total": "21"}, "gl_sarc_total"},
		{"iadl 9", map[string]string{"gl_iadl_total": "9"}, "gl_iadl_total"},
		{"betis dua desimal", map[string]string{"gl_lingkar_betis": "31,55"}, "gl_lingkar_betis"},
		{"betis terlalu besar", map[string]string{"gl_lingkar_betis": "150"}, "gl_lingkar_betis"},
		{"betis luapan int", map[string]string{"gl_lingkar_betis": "922337203685477581"}, "gl_lingkar_betis"},
		{"betis luapan berdesimal", map[string]string{"gl_lingkar_betis": "922337203685477581,5"}, "gl_lingkar_betis"},
		{"betis awalan plus", map[string]string{"gl_lingkar_betis": "+31,5"}, "gl_lingkar_betis"},
		{"betis negatif", map[string]string{"gl_lingkar_betis": "-1"}, "gl_lingkar_betis"},
		{"betis dua pemisah", map[string]string{"gl_lingkar_betis": "3,1,5"}, "gl_lingkar_betis"},
		{"betis spasi dalam", map[string]string{"gl_lingkar_betis": "3 1"}, "gl_lingkar_betis"},
		{"betis pemisah saja", map[string]string{"gl_lingkar_betis": ","}, "gl_lingkar_betis"},
		{"betis tanpa angka desimal", map[string]string{"gl_lingkar_betis": "31,"}, "gl_lingkar_betis"},
		{"betis batas atas", map[string]string{"gl_lingkar_betis": "100,0"}, ""},
		{"betis di atas batas", map[string]string{"gl_lingkar_betis": "100,1"}, "gl_lingkar_betis"},
		{"betis titik", map[string]string{"gl_lingkar_betis": "31.5"}, ""},
		{"betis nol di depan", map[string]string{"gl_lingkar_betis": "031,5"}, ""},
		{"betis bulat", map[string]string{"gl_lingkar_betis": "32"}, ""},
		{"betis kosong", map[string]string{"gl_lingkar_betis": ""}, ""},
		{"skor luapan", map[string]string{"gl_amt_total": "922337203685477581"}, "gl_amt_total"},
		{"skor awalan plus", map[string]string{"gl_amt_total": "+5"}, "gl_amt_total"},
		{"skor spasi dalam", map[string]string{"gl_amt_total": "1 0"}, "gl_amt_total"},
		{"skor nol di depan", map[string]string{"gl_amt_total": "007"}, ""},
		{"interpretasi asing", map[string]string{"gl_ad8_interp": "Mungkin"}, "gl_ad8_interp"},
		{"ingat asing", map[string]string{"gl_minicog_ingat": "Benar 4 kata"}, "gl_minicog_ingat"},
		{"presbikusis asing", map[string]string{"gl_presbikusis_ki": "Mungkin"}, "gl_presbikusis_ki"},
	}
	for _, x := range cek {
		err := c.ValidasiGeriLanjut(x.f)
		if x.galat == "" {
			if len(err) != 0 {
				t.Errorf("%s: galat tak terduga %v", x.nama, err)
			}
			continue
		}
		if err[x.galat] == "" || !strings.Contains(err[x.galat], ":") {
			t.Errorf("%s: harus galat pada %s, dapat %v", x.nama, x.galat, err)
		}
	}
}

func TestPeringatanGeriLanjut(t *testing.T) {
	c := katalog(t)
	if w := c.PeringatanGeriLanjut(rajal.Encounter{Fields: map[string]string{}}); len(w) != 0 {
		t.Errorf("bagian kosong tidak boleh memberi peringatan: %+v", w)
	}
	w := c.PeringatanGeriLanjut(rajal.Encounter{Fields: map[string]string{"gl_minicog_total": "2", "gl_rapuh_interp": "Sindrom kerapuhan"}})
	var kode []string
	for _, p := range w {
		kode = append(kode, p.Kode)
	}
	if strings.Join(kode, ",") != "geri-minicog-interp,geri-rapuh-skor" {
		t.Errorf("peringatan = %v", kode)
	}
	// Skor di luar rentang atau bukan angka (tersimpan lewat simpan otomatis) diingatkan sekali saat selesai.
	for _, f := range []map[string]string{{"gl_ad8_total": "99", "gl_ad8_interp": "Normal"}, {"gl_minicog_total": "abc", "gl_minicog_interp": "Normal"}} {
		w := c.PeringatanGeriLanjut(rajal.Encounter{Fields: f})
		if len(w) != 1 || w[0].Kode != "geri-galat" {
			t.Errorf("isian salah %v: peringatan = %+v, mau satu geri-galat", f, w)
		}
	}
}

// Bagian geriatri lanjutan berlaku pada lansia di layar Sehat juga: tidak ditolak karena jenis kunjungan.
func TestPeriksaSimpanGeriLanjut(t *testing.T) {
	c := katalog(t)
	for _, jenis := range []string{"Sakit", "Sehat", "CKG"} {
		if g := c.PeriksaSimpan(loket.Kunjungan{Jenis: jenis}, rajal.BagianGeriLanjut, map[string]string{"gl_minicog_total": "4"}, nil); g != nil {
			t.Errorf("geriatri lanjutan pada kunjungan %s harus diterima, dapat %+v", jenis, g)
		}
	}
	g := c.PeriksaSimpan(loket.Kunjungan{Jenis: "Sehat"}, rajal.BagianGeriLanjut, map[string]string{"gl_minicog_total": "9", "gl_ad8_interp": "Mungkin"}, nil)
	if g == nil || g.Err["gl_minicog_total"] == "" || g.Err["gl_ad8_interp"] == "" || g.Bagian != rajal.BagianGeriLanjut {
		t.Fatalf("isian salah harus ditolak per isian, dapat %+v", g)
	}
	if !strings.Contains(g.Pesan, "Bagian skrining geriatri lanjutan belum disimpan") {
		t.Errorf("pesan tanpa nama bagian: %q", g.Pesan)
	}
	// Bagian lama pada Kunjungan Sehat tetap tidak ditolak.
	for _, bagian := range []string{"geriatri", "sehat", "ptm"} {
		if g := c.PeriksaSimpan(loket.Kunjungan{Jenis: "Sehat"}, bagian, map[string]string{}, nil); g != nil {
			t.Errorf("bagian %s pada Kunjungan Sehat harus diterima, dapat %+v", bagian, g)
		}
	}
}

// Pilihan atau isian tanpa kode resmi tidak boleh ditebak: seluruh baris geriatri-kode.csv yang bertanda "perlu
// konfirmasi" harus tanpa sistem dan kode. Isian bertanda perlu konfirmasi hanya untuk rentang skor turunan.
func TestGeriLanjutPerluKonfirmasiTanpaKode(t *testing.T) {
	c := katalog(t)
	ditandai := 0
	for _, x := range c.GeriLanjut.Kode {
		if !strings.Contains(x.Sumber, "perlu konfirmasi") {
			if x.Padanan == "" && x.Kode == "" {
				t.Errorf("%s/%s: tanpa kode harus ada padanan atau penanda perlu konfirmasi", x.Kelompok, x.Label)
			}
			continue
		}
		ditandai++
		if x.Sistem != "" || x.Kode != "" {
			t.Errorf("%s/%s ditandai perlu konfirmasi tetapi berkode %s|%s", x.Kelompok, x.Label, x.Sistem, x.Kode)
		}
	}
	if ditandai == 0 {
		t.Error("tidak ada baris bertanda perlu konfirmasi: pemeriksaan tidak menelusuri apa pun")
	}
	// Isian yang ditandai: rentang skor CDT (0 sampai 2) dan AMT (0 sampai 10) diturunkan, bukan dari sumber langsung.
	var tanda []string
	for _, x := range c.GeriLanjut.Isian {
		if strings.Contains(x.Sumber, "perlu konfirmasi") {
			tanda = append(tanda, x.Kode)
		}
	}
	if strings.Join(tanda, ",") != "cdt_skor,amt_total" {
		t.Errorf("isian bertanda perlu konfirmasi = %v, mau cdt_skor dan amt_total", tanda)
	}
}

// Katalog yang melanggar aturan "perlu konfirmasi berarti tanpa kode" ditolak saat dimuat, dengan galat Indonesia.
func TestLoadGeriTolakKodeBertandaKonfirmasi(t *testing.T) {
	const nama = "data/klinis/geriatri-kode.csv"
	asli, err := fs.ReadFile(rmekapuas.Assets, nama)
	if err != nil {
		t.Fatal(err)
	}
	salah := strings.Replace(string(asli),
		"2026.1,minicog_ingat,,,,Benar 0 kata,perlu konfirmasi:",
		"2026.1,minicog_ingat,http://terminology.kemkes.go.id,TK999999,,Benar 0 kata,perlu konfirmasi:", 1)
	if salah == string(asli) {
		t.Fatal("baris uji tidak ditemukan di geriatri-kode.csv")
	}
	_, err = rajal.LoadCatalog(timpaFS{FS: rmekapuas.Assets, nama: nama, isi: salah})
	if err == nil || !strings.Contains(err.Error(), "bertanda perlu konfirmasi") {
		t.Errorf("LoadCatalog = %v, harus galat bertanda perlu konfirmasi", err)
	}
}

// timpaFS mengganti isi satu berkas pada FS lain.
type timpaFS struct {
	fs.FS
	nama, isi string
}

func (f timpaFS) Open(nama string) (fs.File, error) {
	var (
		b   fs.File
		err error
	)
	if nama == f.nama {
		b, err = fstest.MapFS{nama: {Data: []byte(f.isi)}}.Open(nama)
	} else {
		b, err = f.FS.Open(nama)
	}
	if err != nil {
		return nil, fmt.Errorf("buka %s: %w", nama, err)
	}
	return b, nil
}
