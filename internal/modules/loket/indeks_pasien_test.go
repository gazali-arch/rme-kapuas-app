package loket

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// penyimpanUji adalah Penyimpan palsu: Muat mengembalikan isi pasien; simpanGagal membuat SimpanPasien gagal.
type penyimpanUji struct {
	mu          sync.Mutex
	pasien      []Pasien
	simpanGagal bool
	disalin     []Pasien
}

func (p *penyimpanUji) SimpanPasien(_ context.Context, x Pasien) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.simpanGagal {
		return errors.New("simpan gagal")
	}
	p.disalin = append(p.disalin, x)
	return nil
}
func (p *penyimpanUji) SimpanKunjungan(context.Context, Kunjungan, string) error { return nil }
func (p *penyimpanUji) Muat(context.Context, time.Time) ([]Pasien, []KunjunganUnit, error) {
	return p.pasien, nil, nil
}

func storeUji(t *testing.T) *Store {
	t.Helper()
	s, err := NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// cariAcuan adalah salinan persis pemindaian lama (sebelum indeks): pembanding tes kesetaraan.
func cariAcuan(s *Store, q Query) ([]Pasien, string) {
	ids := make([]string, 0, len(s.pasien))
	for id := range s.pasien {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	kunci := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(q.Q), " ", ""))
	nama := strings.ToLower(strings.TrimSpace(q.Nama))
	switch {
	case kunci != "":
		var out []Pasien
		for _, id := range ids {
			p := s.pasien[id]
			if p.NIK == kunci || strings.ToUpper(p.NoRM) == kunci || (p.NoBPJS != "" && p.NoBPJS == kunci) || (p.NIKIbu != "" && p.NIKIbu == kunci) {
				out = append(out, *p)
			}
		}
		return out, ""
	case nama != "" || q.Tgl != "" || q.Desa != "":
		if nama == "" || q.Tgl == "" || q.Desa == "" {
			return nil, "Pencarian nama wajib mengisi Nama, Tanggal Lahir, dan Desa sekaligus."
		}
		tgl, err := time.Parse("2006-01-02", q.Tgl)
		if err != nil {
			return nil, "Format tanggal lahir tidak valid."
		}
		var out []Pasien
		for _, id := range ids {
			p := s.pasien[id]
			if strings.ToLower(p.Nama) == nama && p.TglLahir.Equal(tgl) && p.Desa == q.Desa {
				out = append(out, *p)
			}
		}
		return out, ""
	}
	return nil, ""
}

// pasienAcak membuat pasien dengan banyak kasus tepi: NIK ganda hasil muat, NIK ibu dengan banyak anak, nama kembar,
// tanggal lahir kosong, nomor RM huruf kecil, nama berhuruf besar atau Unicode, ID melewati P-9999, dan nilai yang
// kebetulan sama antar kolom.
func pasienAcak(n int, r *rand.Rand) []Pasien {
	nama := []string{"Budi Santoso", "BUDI SANTOSO", "budi santoso ", "Siti Aisyah", "ÉMILE Dupont", "İsmail Çelik", "Nor Hayati", "Ahmad"}
	desa := []string{"Mantangai", "Katunjung", "Timpah", "Sei Ahas"}
	out := make([]Pasien, 0, n)
	for i := 1; i <= n; i++ {
		id := fmt.Sprintf("P-%04d", i)
		if i > n/2 {
			id = fmt.Sprintf("P-%d", 9990+i) // melewati P-9999: urutan teks berbeda dari urutan angka
		}
		p := Pasien{ID: id, NoRM: fmt.Sprintf("RM-%06d", 100000+i), NIK: fmt.Sprintf("9999%012d", i), Nama: nama[r.Intn(len(nama))],
			TglLahir: time.Date(1990+r.Intn(3), time.Month(1+r.Intn(2)), 1+r.Intn(2), 0, 0, 0, 0, time.UTC), Desa: desa[r.Intn(len(desa))]}
		switch r.Intn(9) {
		case 0:
			p.NIK, p.NIKIbu = "", fmt.Sprintf("9999%012d", 1+r.Intn(5)) // anak: beberapa anak satu ibu
		case 1:
			p.NIK = fmt.Sprintf("9999%012d", 1+r.Intn(n)) // NIK ganda hasil muat
		case 2:
			p.NoBPJS = fmt.Sprintf("000%010d", r.Intn(6))
		case 3:
			p.NoRM = strings.ToLower(p.NoRM)
		case 4:
			p.TglLahir = time.Time{}
		case 5:
			p.NoBPJS, p.NIKIbu = p.NIK, p.NoRM // nilai sama antar kolom pasien yang sama
		case 6:
			p.Darurat = true
		}
		out = append(out, p)
	}
	return out
}

func queryAcak(s *Store, r *rand.Rand, n int) []Query {
	var ids []string
	for id := range s.pasien {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var qs []Query
	spasi := func(x string) string {
		if len(x) > 4 && r.Intn(2) == 0 {
			return " " + x[:4] + " " + x[4:] + " "
		}
		return x
	}
	for i := 0; i < n; i++ {
		p := s.pasien[ids[r.Intn(len(ids))]]
		switch r.Intn(9) {
		case 0:
			qs = append(qs, Query{Q: spasi(p.NIK)})
		case 1:
			qs = append(qs, Query{Q: strings.ToLower(spasi(p.NoRM))})
		case 2:
			qs = append(qs, Query{Q: spasi(p.NoBPJS)})
		case 3:
			qs = append(qs, Query{Q: spasi(p.NIKIbu)})
		case 4:
			qs = append(qs, Query{Nama: strings.ToUpper(p.Nama), Tgl: p.TglLahir.Format("2006-01-02"), Desa: p.Desa})
		case 5:
			qs = append(qs, Query{Nama: "  " + strings.ToLower(p.Nama) + " ", Tgl: p.TglLahir.Format("2006-01-02"), Desa: p.Desa})
		case 6:
			qs = append(qs, Query{Nama: p.Nama, Tgl: "2001-02-03", Desa: p.Desa}) // tanggal tidak cocok
		case 7:
			qs = append(qs, Query{Nama: p.Nama}, Query{Nama: p.Nama, Tgl: "bukan-tanggal", Desa: p.Desa}, Query{Q: "TIDAKADA"}, Query{})
		default:
			qs = append(qs, Query{Nama: p.Nama, Tgl: p.TglLahir.Format("2006-01-02"), Desa: p.Desa + "x"})
		}
	}
	return qs
}

// Cari lewat indeks harus menghasilkan hasil dan pesan yang sama persis (isi, urutan, jumlah) dengan pemindaian lama.
func TestCariIndeksSamaDenganPemindaianLama(t *testing.T) {
	for _, seed := range []int64{1, 2, 3} {
		r := rand.New(rand.NewSource(seed)) // #nosec G404 -- data uji deterministik
		s := storeUji(t)
		if err := s.PakaiPenyimpan(context.Background(), &penyimpanUji{pasien: pasienAcak(400, r)}, false); err != nil {
			t.Fatal(err)
		}
		adaHasilGanda, adaNama := false, false
		for i, q := range queryAcak(s, r, 3000) {
			got, gotPesan := s.Cari(q)
			want, wantPesan := cariAcuan(s, q)
			if !reflect.DeepEqual(got, want) || gotPesan != wantPesan {
				t.Fatalf("seed %d query %d %+v:\n got  %v %q\n want %v %q", seed, i, q, ids(got), gotPesan, ids(want), wantPesan)
			}
			adaHasilGanda = adaHasilGanda || len(want) > 1
			adaNama = adaNama || (q.Nama != "" && len(want) > 0)
		}
		if !adaHasilGanda || !adaNama {
			t.Fatalf("seed %d: data uji tidak mencakup hasil ganda (%v) atau pencarian nama (%v)", seed, adaHasilGanda, adaNama)
		}
		// urutPasien harus sama dengan urutan teks ID.
		var want []string
		for id := range s.pasien {
			want = append(want, id)
		}
		slices.Sort(want)
		var got []string
		for _, p := range s.urutPasien() {
			got = append(got, p.ID)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("seed %d: urutPasien tidak sama dengan urutan teks ID", seed)
		}
	}
}

func ids(ps []Pasien) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.ID)
	}
	return out
}

// Hasil terurut menurut teks ID (bukan angka): P-10000 mendahului P-9999.
func TestCariUrutanTeksID(t *testing.T) {
	s := storeUji(t)
	ibu := "9999000000000001"
	data := []Pasien{
		{ID: "P-9999", NoRM: "RM-1", NIKIbu: ibu, Nama: "Anak A"},
		{ID: "P-10000", NoRM: "RM-2", NIKIbu: ibu, Nama: "Anak B"},
		{ID: "P-2", NoRM: "RM-3", NIKIbu: ibu, Nama: "Anak C"},
	}
	if err := s.PakaiPenyimpan(context.Background(), &penyimpanUji{pasien: data}, false); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Cari(Query{Q: ibu})
	if want := []string{"P-10000", "P-2", "P-9999"}; !slices.Equal(ids(got), want) {
		t.Errorf("urutan = %v, want %v (teks)", ids(got), want)
	}
}

// Ibu yang mendaftar dengan NIK yang sudah tercatat sebagai NIK ibu pada bayinya TIDAK ganda: yang dihitung ganda hanya
// kolom NIK. Kolom lain yang kebetulan bernilai sama (NoRM, NoBPJS) juga tidak.
func TestTambahPasienNIKGandaHanyaKolomNIK(t *testing.T) {
	s := storeUji(t)
	oleh := audit.Sebagai("uji")
	const nikIbu = "9999000000000042"
	bayi, err := s.TambahPasien(Pasien{Nama: "Bayi Ny. Siti", NIKIbu: nikIbu, NamaIbu: "Siti", Desa: "Mantangai"}, oleh)
	if err != nil {
		t.Fatalf("bayi dengan NIK ibu: %v", err)
	}
	if hasil, _ := s.Cari(Query{Q: nikIbu}); len(hasil) != 1 || hasil[0].ID != bayi.ID {
		t.Fatalf("pencarian NIK ibu menemukan %v, want bayi %s", ids(hasil), bayi.ID)
	}
	ibu, err := s.TambahPasien(Pasien{NIK: nikIbu, Nama: "Siti", Desa: "Mantangai"}, oleh)
	if err != nil {
		t.Fatalf("ibu mendaftar dengan NIK yang dipakai sebagai NIK ibu bayinya: %v, want berhasil", err)
	}
	if ibu.ID == bayi.ID {
		t.Fatal("ibu mendapat ID yang sama dengan bayi")
	}
	// Sekarang pencarian NIK itu menemukan keduanya (ibu lewat NIK, bayi lewat NIK ibu), seperti pemindaian lama.
	if hasil, _ := s.Cari(Query{Q: nikIbu}); len(hasil) != 2 {
		t.Errorf("pencarian NIK ibu menemukan %v, want ibu dan bayi", ids(hasil))
	}
	// NIK yang sama untuk kedua kalinya di kolom NIK tetap ganda dan mengembalikan pasien yang sudah ada.
	if x, err := s.TambahPasien(Pasien{NIK: nikIbu, Nama: "Orang Lain"}, oleh); !errors.Is(err, ErrNIKGanda) || x.ID != ibu.ID {
		t.Errorf("NIK ganda = %v (%s), want ErrNIKGanda untuk %s", err, x.ID, ibu.ID)
	}
	// NIK baru yang sama dengan NoRM atau NoBPJS pasien lain bukan NIK ganda.
	lain, err := s.TambahPasien(Pasien{NIK: "9999000000000077", NoBPJS: "0001112223334", Nama: "Pemilik BPJS"}, oleh)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.TambahPasien(Pasien{NIK: lain.NoBPJS, Nama: "NIK sama dengan nomor BPJS"}, oleh); err != nil {
		t.Errorf("NIK yang sama dengan NoBPJS pasien lain: %v, want berhasil", err)
	}
	if _, err := s.TambahPasien(Pasien{NIK: lain.NoRM, Nama: "NIK sama dengan nomor RM"}, oleh); err != nil {
		t.Errorf("NIK yang sama dengan NoRM pasien lain: %v, want berhasil", err)
	}
}

// Penyimpanan gagal tidak meninggalkan jejak di indeks, nomor urut dikembalikan, dan penghitung darurat tidak bergerak.
func TestTambahPasienGagalSimpanTidakMengindeks(t *testing.T) {
	s := storeUji(t)
	pen := &penyimpanUji{}
	if err := s.PakaiPenyimpan(context.Background(), pen, false); err != nil {
		t.Fatal(err)
	}
	oleh := audit.Sebagai("uji")
	pen.mu.Lock()
	pen.simpanGagal = true
	pen.mu.Unlock()
	if _, err := s.TambahPasien(Pasien{NIK: "9999000000000001", Nama: "Gagal", Darurat: true}, oleh); err == nil {
		t.Fatal("TambahPasien harus gagal bila penyimpanan gagal")
	}
	if hasil, _ := s.Cari(Query{Q: "9999000000000001"}); len(hasil) != 0 || len(s.urutPasien()) != 0 || s.SeqDarurat() != 1 {
		t.Errorf("indeks tercemar: hasil %v, urut %d, seqDarurat %d", ids(hasil), len(s.urutPasien()), s.SeqDarurat())
	}
	pen.mu.Lock()
	pen.simpanGagal = false
	pen.mu.Unlock()
	p, err := s.TambahPasien(Pasien{NIK: "9999000000000001", Nama: "Berhasil"}, oleh)
	if err != nil || p.ID != "P-0001" {
		t.Fatalf("setelah pulih: %+v %v, want P-0001", p, err)
	}
}

// Muat awal mengganti isi indeks (pasien lama hilang dari pencarian), dan cabang data contoh tetap konsisten.
func TestIndeksIkutMuatAwal(t *testing.T) {
	s := storeUji(t) // berisi pasien contoh dari seed
	contoh, _ := s.Cari(Query{Q: "9999000000000001"})
	if len(contoh) != 1 {
		t.Fatalf("pasien contoh tidak ditemukan: %v", ids(contoh))
	}
	nContoh := len(s.urutPasien())
	pen := &penyimpanUji{}
	if err := s.PakaiPenyimpan(context.Background(), pen, true); err != nil { // penyimpan kosong + isiContoh: contoh disalin
		t.Fatal(err)
	}
	if len(pen.disalin) != nContoh || len(s.urutPasien()) != nContoh {
		t.Fatalf("salin contoh: %d tersalin, %d di memori, want %d", len(pen.disalin), len(s.urutPasien()), nContoh)
	}
	if hasil, _ := s.Cari(Query{Q: "9999000000000001"}); len(hasil) != 1 {
		t.Error("pasien contoh hilang dari indeks setelah penyalinan")
	}
	baru := []Pasien{{ID: "P-0007", NoRM: "RM-100007", NIK: "9999111111111111", Nama: "Dari Database", Darurat: true}}
	if err := s.PakaiPenyimpan(context.Background(), &penyimpanUji{pasien: baru}, false); err != nil {
		t.Fatal(err)
	}
	if hasil, _ := s.Cari(Query{Q: "9999000000000001"}); len(hasil) != 0 {
		t.Errorf("pasien contoh masih ditemukan setelah memuat isi database: %v", ids(hasil))
	}
	if hasil, _ := s.Cari(Query{Q: "rm-100007"}); len(hasil) != 1 || hasil[0].ID != "P-0007" {
		t.Errorf("pasien dari database tidak ditemukan: %v", ids(hasil))
	}
	if n := s.SeqDarurat(); n != 2 {
		t.Errorf("SeqDarurat = %d, want 2", n)
	}
	p, err := s.TambahPasien(Pasien{NIK: "9999222222222222", Nama: "Setelah Muat"}, audit.Sebagai("uji"))
	if err != nil || p.ID != "P-0008" {
		t.Errorf("pasien sesudah muat = %+v %v, want P-0008", p, err)
	}
}

func TestSeqDaruratDariIndeks(t *testing.T) {
	s := storeUji(t)
	oleh := audit.Sebagai("uji")
	awal := s.SeqDarurat()
	for i := 0; i < 3; i++ {
		if _, err := s.TambahPasien(Pasien{Nama: fmt.Sprintf("Mr. X %d", i), Darurat: true}, oleh); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.TambahPasien(Pasien{Nama: "Bukan darurat", NIK: "9999000000000555"}, oleh); err != nil {
		t.Fatal(err)
	}
	if got := s.SeqDarurat(); got != awal+3 {
		t.Errorf("SeqDarurat = %d, want %d", got, awal+3)
	}
}

// Penjaga statis agar indeks tidak pernah basi bila ada kode baru:
//  1. Store.pasien hanya ditulis lewat masukkanPasien (indeks_pasien.go) dan muat awal (penyimpan.go, yang wajib memanggil
//     bangunIndeksPasien SESUDAH mengisi peta); tidak ada delete.
//  2. Kolom yang diindeks (NIK, NoRM, NoBPJS, NIKIbu, Nama, TglLahir, Desa, Darurat) tidak diubah di tempat. Pengecualian
//     tercatat: dua penulisan pada pasien yang belum masuk Store (nomor RM di TambahPasien, tanggal lahir saat membaca baris).
//
// Fitur ubah atau soft-merge pasien kelak harus memperbarui indeks lewat fungsi di indeks_pasien.go; tes ini sengaja
// gagal sampai itu dikerjakan.
func TestSemuaTulisanPasienLewatIndeks(t *testing.T) {
	tulisPeta := regexp.MustCompile(`\.pasien\s*(\[[^\]]*\])?\s*(=[^=]|,[^=\n]*=[^=])`)
	hapus := regexp.MustCompile(`delete\(\s*[A-Za-z_.]*pasien\b`)
	ubahKolom := regexp.MustCompile(`\b[A-Za-z_][A-Za-z0-9_]*(\[[^\]]*\])?\.(NIK|NoRM|NoBPJS|NIKIbu|Nama|TglLahir|Desa|Darurat)\s*(=[^=]|\+=|-=|\+\+|--)`)
	izinKolom := map[string][]string{
		"store.go":    {`p.NoRM = fmt.Sprintf("RM-%06d", 100000+s.seqPas)`}, // pasien baru, sebelum masukkanPasien
		"postgres.go": {`p.TglLahir = *r.TglLahir`},                         // membaca baris database menjadi Pasien baru
		"handlers.go": {`d.Desa = append(d.Desa, x)`},                       // data halaman formulir, bukan Pasien
	}
	berkas, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range berkas {
		if strings.HasSuffix(f, "_test.go") || f == "indeks_pasien.go" {
			continue
		}
		b, err := os.ReadFile(f) // #nosec G304 -- berkas sumber paket sendiri
		if err != nil {
			t.Fatal(err)
		}
		isi := string(b)
		if f == "penyimpan.go" {
			isiPeta, bangun := strings.Index(isi, "s.pasien[x.ID] = &x"), strings.Index(isi, "s.bangunIndeksPasien()")
			if isiPeta < 0 || bangun < isiPeta {
				t.Errorf("%s mengisi Store.pasien tetapi tidak memanggil bangunIndeksPasien sesudahnya", f)
			}
		}
		for i, baris := range strings.Split(isi, "\n") {
			ringkas := strings.TrimSpace(baris)
			if strings.HasPrefix(ringkas, "//") {
				continue
			}
			if f != "penyimpan.go" && tulisPeta.MatchString(baris) {
				t.Errorf("%s:%d menulis Store.pasien di luar indeks_pasien.go: %s", f, i+1, ringkas)
			}
			if hapus.MatchString(baris) {
				t.Errorf("%s:%d menghapus pasien dari peta: %s", f, i+1, ringkas)
			}
			if ubahKolom.MatchString(baris) && !slices.Contains(izinKolom[f], ringkas) {
				t.Errorf("%s:%d mengubah kolom pasien yang diindeks di tempat: %s", f, i+1, ringkas)
			}
		}
	}
}

// Urutan idUrut mengikuti TEKS ID, termasuk ID yang ditambahkan sesudah melewati P-9999 (ID baru jatuh di tengah, bukan
// di ujung), pada muat awal, penambahan, dan penggabungan berulang di antara pemanggilan urutPasien.
func TestIdUrutMenurutTeksSetelahP9999(t *testing.T) {
	s := storeUji(t)
	muat := []Pasien{{ID: "P-9999", NoRM: "RM-1"}, {ID: "P-10000", NoRM: "RM-2"}, {ID: "P-2", NoRM: "RM-3"}}
	if err := s.PakaiPenyimpan(context.Background(), &penyimpanUji{pasien: muat}, false); err != nil {
		t.Fatal(err)
	}
	cek := func(tahap string) {
		t.Helper()
		var want []string
		for id := range s.pasien {
			want = append(want, id)
		}
		slices.Sort(want)
		var got []string
		for _, p := range s.urutPasien() {
			got = append(got, p.ID)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s: urutPasien = %v, want %v", tahap, got, want)
		}
	}
	cek("muat awal")
	if want := []string{"P-10000", "P-2", "P-9999"}; !slices.Equal(func() []string {
		var o []string
		for _, p := range s.urutPasien() {
			o = append(o, p.ID)
		}
		return o
	}(), want) {
		t.Fatal("muat awal tidak terurut menurut teks")
	}
	oleh := audit.Sebagai("uji")
	for i := 0; i < 5; i++ {
		if _, err := s.TambahPasien(Pasien{NIK: fmt.Sprintf("9999%012d", 500+i), Nama: "Baru"}, oleh); err != nil {
			t.Fatal(err)
		}
		if i%2 == 0 {
			cek(fmt.Sprintf("setelah tambah %d", i)) // penggabungan di tengah rangkaian tambahan
		}
	}
	cek("setelah semua tambah")
	// Tambahan yang datang tidak berurutan (mis. kelak dari jalur lain) tetap tergabung terurut.
	for _, id := range []string{"P-5000", "P-100", "P-3", "P-99999"} {
		if err := s.masukkanPasien(&Pasien{ID: id, NoRM: "RM-" + id}); err != nil {
			t.Fatal(err)
		}
	}
	cek("setelah tambahan tidak berurutan")
	if got := s.urutPasien()[0].ID; got != "P-100" {
		t.Errorf("pasien pertama = %s, want P-100 (teks)", got)
	}
}

// Indeks menolak ID yang sudah ada: kunci dan penghitung darurat tidak ganda, peta tidak ditimpa.
func TestMasukkanPasienIDGanda(t *testing.T) {
	s := storeUji(t)
	awal := s.SeqDarurat()
	a := &Pasien{ID: "P-7777", NoRM: "RM-7", NIK: "9999000000007777", Darurat: true}
	if err := s.masukkanPasien(a); err != nil {
		t.Fatal(err)
	}
	b := &Pasien{ID: "P-7777", NoRM: "RM-8", NIK: "9999000000008888", Darurat: true}
	if err := s.masukkanPasien(b); !errors.Is(err, errPasienAda) {
		t.Fatalf("ID ganda = %v, want errPasienAda", err)
	}
	if s.pasien["P-7777"] != a || s.SeqDarurat() != awal+1 {
		t.Error("ID ganda menimpa peta atau menggandakan penghitung darurat")
	}
	if hasil, _ := s.Cari(Query{Q: "9999000000008888"}); len(hasil) != 0 {
		t.Error("kunci pasien yang ditolak masuk ke indeks")
	}
}

// hashNama: nama sama setelah huruf kecil, tanggal lahir yang sama sebagai waktu (zona berbeda), dan desa sama persis
// menghasilkan hash yang sama; perbedaan di salah satunya berbeda.
func TestHashNama(t *testing.T) {
	tgl := time.Date(1990, 5, 17, 0, 0, 0, 0, time.UTC)
	lain := tgl.In(time.FixedZone("WIB", 7*3600))
	h := hashNama("Budi Santoso", tgl, "Mantangai")
	for nama, x := range map[string]uint64{
		"huruf besar":     hashNama("BUDI SANTOSO", tgl, "Mantangai"),
		"huruf kecil":     hashNama("budi santoso", tgl, "Mantangai"),
		"zona waktu lain": hashNama("Budi Santoso", lain, "Mantangai"),
	} {
		if x != h {
			t.Errorf("%s: hash berbeda", nama)
		}
	}
	for nama, x := range map[string]uint64{
		"nama lain":     hashNama("Budi Santosa", tgl, "Mantangai"),
		"tanggal lain":  hashNama("Budi Santoso", tgl.AddDate(0, 0, 1), "Mantangai"),
		"desa lain":     hashNama("Budi Santoso", tgl, "Katunjung"),
		"desa berhuruf": hashNama("Budi Santoso", tgl, "mantangai"),
		"nama bergeser": hashNama("Budi Santos", tgl, "oMantangai"),
	} {
		if x == h {
			t.Errorf("%s: hash sama", nama)
		}
	}
}

// Pencarian, penambahan, dan penghitung darurat serentak (jalankan dengan -race).
func TestIndeksPasienSerentak(t *testing.T) {
	s := storeUji(t)
	r := rand.New(rand.NewSource(7)) // #nosec G404 -- data uji deterministik
	data := pasienAcak(200, r)
	if err := s.PakaiPenyimpan(context.Background(), &penyimpanUji{pasien: data}, false); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				switch (g + i) % 4 {
				case 0:
					nik := fmt.Sprintf("8888%012d", g*1000+i)
					if p, err := s.TambahPasien(Pasien{NIK: nik, Nama: "Serentak", Desa: "Mantangai", Darurat: i%5 == 0}, audit.Sebagai("uji")); err != nil {
						t.Errorf("TambahPasien: %v", err)
					} else if hasil, _ := s.Cari(Query{Q: nik}); len(hasil) != 1 || hasil[0].ID != p.ID {
						t.Errorf("pasien baru %s tidak langsung ditemukan: %v", p.ID, ids(hasil))
					}
				case 1:
					s.Cari(Query{Q: data[i].NIK})
				case 2:
					s.Cari(Query{Nama: data[i].Nama, Tgl: data[i].TglLahir.Format("2006-01-02"), Desa: data[i].Desa})
				default:
					_ = s.SeqDarurat()
					_ = len(s.PasienDesa("Mantangai"))
				}
			}
		}()
	}
	wg.Wait()
	// Setelah semuanya selesai, indeks tetap sama dengan pemindaian lama.
	for _, q := range queryAcak(s, r, 500) {
		got, gotPesan := s.Cari(q)
		want, wantPesan := cariAcuan(s, q)
		if !reflect.DeepEqual(got, want) || gotPesan != wantPesan {
			t.Fatalf("setelah beban serentak %+v: got %v want %v", q, ids(got), ids(want))
		}
	}
}
