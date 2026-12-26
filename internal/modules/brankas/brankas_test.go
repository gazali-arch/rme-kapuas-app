package brankas

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func pdf(n int) []byte {
	b := []byte("%PDF-1.7\n")
	if n > len(b) {
		b = append(b, bytes.Repeat([]byte("x"), n-len(b))...)
	}
	return b[:max(n, 0)]
}

func ooxml(t *testing.T, entri ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entri {
		w, err := zw.Create(e)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("<x/>")); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestPeriksaIsiBerkas: tipe ditentukan dari isi (magic bytes), bukan ekstensi; batas ukuran 5 MB tepat di, di bawah,
// dan di atas; arsip bukan OOXML dan zip bomb ditolak.
func TestPeriksaIsiBerkas(t *testing.T) {
	xlsx := ooxml(t, "[Content_Types].xml", "xl/workbook.xml")
	docx := ooxml(t, "[Content_Types].xml", "word/document.xml")
	zipBiasa := ooxml(t, "foto.jpg", "catatan.txt")
	var bom bytes.Buffer
	zw := zip.NewWriter(&bom)
	w, _ := zw.Create("xl/workbook.xml")
	_, _ = w.Write(bytes.Repeat([]byte{0}, 101<<20))
	_ = zw.Close()

	tests := []struct {
		nama, berkas string
		isi          []byte
		tipe         string
		err          error
	}{
		{"pdf sah", "rekap.pdf", pdf(100), "pdf", nil},
		{"pdf huruf besar", "REKAP.PDF", pdf(100), "pdf", nil},
		{"pdf 5 MB tepat", "a.pdf", pdf(MaksUkuran), "pdf", nil},
		{"pdf 5 MB + 1", "a.pdf", pdf(MaksUkuran + 1), "", ErrBesar},
		{"kosong", "a.pdf", nil, "", ErrKosong},
		{"tanpa tanda tangan PDF", "a.pdf", []byte("%PDF"), "", ErrTipe},
		{"teks biasa berekstensi pdf", "a.pdf", []byte("halo dunia"), "", ErrTipe},
		{"exe berkedok pdf", "a.pdf", []byte("MZ\x90\x00"), "", ErrTipe},
		{"xlsx sah", "daftar.xlsx", xlsx, "xlsx", nil},
		{"docx sah", "kak.docx", docx, "docx", nil},
		{"zip biasa", "a.xlsx", zipBiasa, "", ErrTipe},
		{"pdf berkedok xlsx", "a.xlsx", pdf(50), "", ErrTipe},
		{"xlsx berkedok docx", "a.docx", xlsx, "", ErrTipe},
		{"docx berkedok pdf", "a.pdf", docx, "", ErrTipe},
		{"tanpa ekstensi", "berkas", pdf(50), "", ErrTipe},
		{"ekstensi lain", "a.exe", pdf(50), "", ErrTipe},
		{"zip bomb", "a.xlsx", bom.Bytes(), "", ErrTipe},
		{"zip rusak", "a.xlsx", []byte("PK\x03\x04rusak"), "", ErrTipe},
	}
	for _, tc := range tests {
		_, tipe, sha, err := Periksa(tc.berkas, tc.isi)
		if !errors.Is(err, tc.err) || tipe != tc.tipe || (err == nil && len(sha) != 64) {
			t.Errorf("%s: tipe %q sha %d err %v; want tipe %q err %v", tc.nama, tipe, len(sha), err, tc.tipe, tc.err)
		}
	}
}

func TestBersihkanNama(t *testing.T) {
	tests := map[string]string{
		"rekap.pdf":                       "rekap.pdf",
		"../../etc/passwd.pdf":            "passwd.pdf",
		`C:\Users\x\rekap Mei.pdf`:        "rekap Mei.pdf",
		"a\x00b\nc.pdf":                   "abc.pdf",
		`"<script>".pdf`:                  "script.pdf",
		"":                                "berkas",
		"..":                              "berkas",
		"   ":                             "berkas",
		strings.Repeat("a", 200) + ".pdf": strings.Repeat("a", 116) + ".pdf",
	}
	for in, want := range tests {
		if got := BersihkanNama(in); got != want {
			t.Errorf("BersihkanNama(%.30q) = %q, want %q", in, got, want)
		}
	}
}

// TestLingkupBidang (AGENTS 8B.A.2): perencanaan/BOK tidak menerima berkas absensi; kepegawaian tidak menerima berkas
// perencanaan; bidang kosong tidak punya akses; kategori umum dapat dibuka semua bidang.
func TestLingkupBidang(t *testing.T) {
	boleh := func(bidang, kat string) bool { k, _ := KategoriByKode(kat); return Boleh(bidang, k) }
	tests := []struct {
		bidang, kat string
		want        bool
	}{
		{"perencanaan", "kak_tor_rab_bok", true},
		{"perencanaan", "mmd", true},
		{"perencanaan", "absensi", false},
		{"perencanaan", "berita_acara_stok_opname", false},
		{"kepegawaian", "absensi", true},
		{"kepegawaian", "kak_tor_rab_bok", false},
		{"kepegawaian", "mmd", false},
		{"logistik", "berita_acara_stok_opname", true},
		{"logistik", "absensi", false},
		{"", "laporan_terkunci", false},
		{"", "absensi", false},
		{"kepegawaian", "laporan_terkunci", true},
		{"perencanaan", "laporan_terkunci", true},
		{"logistik", "laporan_terkunci", true},
		{"asing", "laporan_terkunci", true}, // bidang tak dikenal hanya lolos pada kategori umum
		{"asing", "absensi", false},
	}
	for _, tc := range tests {
		if got := boleh(tc.bidang, tc.kat); got != tc.want {
			t.Errorf("Boleh(%q, %q) = %v, want %v", tc.bidang, tc.kat, got, tc.want)
		}
	}
	if n := len(KategoriUntuk("")); n != 0 {
		t.Errorf("bidang kosong melihat %d kategori", n)
	}
}

func baruStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	now := time.Date(2027, 3, 15, 10, 0, 0, 0, time.UTC)
	return NewStore(DirBerkas{Dir: dir}, func() time.Time { return now }), dir
}

func TestStoreUnggahUnduhBatal(t *testing.T) {
	s, dir := baruStore(t)
	ctx := context.Background()
	isi := pdf(2000)
	if _, err := s.Unggah(ctx, "perencanaan", "absensi", "a.pdf", "", "P", "id-p", isi); !errors.Is(err, ErrLingkup) {
		t.Errorf("unggah ke kategori di luar lingkup = %v", err)
	}
	if _, err := s.Unggah(ctx, "", "laporan_terkunci", "a.pdf", "", "P", "id-p", isi); !errors.Is(err, ErrLingkup) {
		t.Errorf("unggah tanpa bidang = %v", err)
	}
	if _, err := s.Unggah(ctx, "perencanaan", "tidak_ada", "a.pdf", "", "P", "id-p", isi); !errors.Is(err, ErrKategori) {
		t.Errorf("kategori asing = %v", err)
	}
	for per, ok := range map[string]bool{"": true, "2027": true, "2027-03": true, "2027-13": false, "2027-00": false, "27-03": false, "2027-3": false, "abc": false} {
		_, err := s.Unggah(ctx, "perencanaan", "kak_tor_rab_bok", "a.pdf", per, "P", "id-p", isi)
		if (err == nil) != ok {
			t.Errorf("periode %q: err = %v, want ok = %v", per, err, ok)
		}
	}
	d, err := s.Unggah(ctx, "perencanaan", "mmd", "mmd.pdf", "2027-03", "Petugas", "id-petugas", isi)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, d.ID+".pdf")); err != nil {
		t.Errorf("berkas harus ada di disk dengan nama UUID: %v", err)
	}
	// Batas pandang: bidang lain tidak melihat dan tidak mengunduh.
	if n := len(s.Daftar("kepegawaian", "")); n != 0 {
		t.Errorf("kepegawaian melihat %d berkas perencanaan", n)
	}
	if _, _, err := s.Isi("kepegawaian", d.ID); !errors.Is(err, ErrLingkup) {
		t.Errorf("unduh lintas bidang = %v", err)
	}
	if _, _, err := s.Isi("", d.ID); !errors.Is(err, ErrLingkup) {
		t.Errorf("unduh tanpa bidang = %v", err)
	}
	if _, _, err := s.Isi("perencanaan", "tidak-ada"); !errors.Is(err, ErrTidakAda) {
		t.Errorf("unduh id asing = %v", err)
	}
	got, b, err := s.Isi("perencanaan", d.ID)
	if err != nil || !bytes.Equal(b, isi) || got.Nama != "mmd.pdf" {
		t.Fatalf("unduh = %v %v", got, err)
	}
	// Integritas: isi di disk berubah.
	if err := os.WriteFile(filepath.Join(dir, d.ID+".pdf"), []byte("%PDF-diubah"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Isi("perencanaan", d.ID); !errors.Is(err, ErrIntegritas) {
		t.Errorf("isi berubah = %v, want ErrIntegritas", err)
	}
	// Pembatalan: alasan minimal 5 huruf, satu kali, lintas bidang ditolak, dan berkas tetap ada di disk.
	if _, err := s.Batalkan(ctx, "kepegawaian", d.ID, "alasan cukup", "Petugas", "id-petugas"); !errors.Is(err, ErrLingkup) {
		t.Errorf("batal lintas bidang = %v", err)
	}
	if _, err := s.Batalkan(ctx, "perencanaan", d.ID, "abcd", "Petugas", "id-petugas"); !errors.Is(err, ErrAlasan) {
		t.Errorf("alasan 4 huruf = %v", err)
	}
	if _, err := s.Batalkan(ctx, "perencanaan", d.ID, "abcde", "Petugas", "id-petugas"); err != nil {
		t.Errorf("alasan 5 huruf = %v", err)
	}
	if _, err := s.Batalkan(ctx, "perencanaan", d.ID, "alasan lagi", "Petugas", "id-petugas"); !errors.Is(err, ErrSudahBatal) {
		t.Errorf("batal dua kali = %v", err)
	}
	if _, _, err := s.Isi("perencanaan", d.ID); !errors.Is(err, ErrSudahBatal) {
		t.Errorf("unduh berkas dibatalkan = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, d.ID+".pdf")); err != nil {
		t.Error("berkas dibatalkan tidak boleh dihapus dari disk")
	}
	if l := s.Daftar("perencanaan", "mmd"); len(l) != 1 || !l[0].Dibatalkan || l[0].AlasanBatal != "abcde" {
		t.Errorf("daftar = %+v", l)
	}
}

func TestPenyimpananDanJalurBerkas(t *testing.T) {
	s := NewStore(nil, time.Now)
	if _, err := s.Unggah(context.Background(), "perencanaan", "mmd", "a.pdf", "", "P", "id-p", pdf(100)); !errors.Is(err, ErrPenyimpanan) {
		t.Errorf("tanpa penyimpanan = %v", err)
	}
	d := DirBerkas{Dir: t.TempDir()}
	for _, id := range []string{"../x", "..\\x", "", "abc", "00000000-0000-0000-0000-000000000000", "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"} {
		if _, err := d.Baca(id, "pdf"); !errors.Is(err, ErrTidakAda) {
			t.Errorf("Baca(%q) = %v, want ErrTidakAda", id, err)
		}
		if err := d.Tulis(id, "pdf", []byte("x")); !errors.Is(err, ErrTidakAda) {
			t.Errorf("Tulis(%q) = %v, want ErrTidakAda", id, err)
		}
	}
	id, _ := idBaru()
	if err := d.Tulis(id, "exe", []byte("x")); !errors.Is(err, ErrTidakAda) {
		t.Errorf("tipe asing = %v", err)
	}
	if err := d.Tulis(id, "pdf", []byte("%PDF-")); err != nil {
		t.Fatal(err)
	}
	if err := d.Tulis(id, "pdf", []byte("%PDF-2")); err == nil {
		t.Error("menulis ulang berkas yang sama harus gagal (O_EXCL)")
	}
	if idBaru2, _ := idBaru(); idBaru2 == id || !reID.MatchString(idBaru2) {
		t.Errorf("id baru tidak unik atau bukan UUID v4: %s", idBaru2)
	}
}

func TestBatalkanHanyaPengunggahAtauAdmin(t *testing.T) {
	s, _ := baruStore(t)
	ctx := context.Background()
	umum, err := s.Unggah(ctx, "kepegawaian", "laporan_terkunci", "lap.pdf", "2027-03", "Pegawai Dua", "id-2", pdf(100))
	if err != nil {
		t.Fatal(err)
	}
	if umum.OlehID != "id-2" {
		t.Fatalf("OlehID = %q", umum.OlehID)
	}
	khusus, err := s.Unggah(ctx, "kepegawaian", "absensi", "absen.pdf", "2027-03", "Pegawai Dua", "id-2", pdf(100))
	if err != nil {
		t.Fatal(err)
	}
	const alasan = "alasan cukup"
	// Bidang lain (bukan pengunggah) di kategori umum: ditolak, tetap errors.Is ErrLingkup.
	_, err = s.Batalkan(ctx, "perencanaan", umum.ID, alasan, "Perencana Satu", "id-1")
	if !errors.Is(err, ErrBukanPengunggah) || !errors.Is(err, ErrLingkup) {
		t.Errorf("bukan pengunggah, kategori umum = %v", err)
	}
	// Bidang kosong tetap ditolak, walau ID dan nama sama dengan pengunggah.
	if _, err := s.Batalkan(ctx, "", umum.ID, alasan, "Pegawai Dua", "id-2"); !errors.Is(err, ErrLingkup) {
		t.Errorf("bidang kosong = %v", err)
	}
	// Id tidak ada didahulukan.
	if _, err := s.Batalkan(ctx, "perencanaan", "tidak-ada", alasan, "X", "id-x"); !errors.Is(err, ErrTidakAda) {
		t.Errorf("tidak ada = %v", err)
	}
	// Kategori di luar bidang: ErrLingkup biasa, juga bagi admin yang tidak punya akses kategori itu.
	if _, err := s.Batalkan(ctx, "perencanaan", khusus.ID, alasan, "Pegawai Dua", "id-2"); !errors.Is(err, ErrLingkup) || errors.Is(err, ErrBukanPengunggah) {
		t.Errorf("kategori luar bidang = %v", err)
	}
	if _, err := s.Batalkan(ctx, BidangAdmin, khusus.ID, alasan, "Admin", "id-a"); !errors.Is(err, ErrLingkup) {
		t.Errorf("admin pada kategori di luar bidang = %v", err)
	}
	// Pengunggah dan admin boleh.
	if _, err := s.Batalkan(ctx, "kepegawaian", khusus.ID, alasan, "Pegawai Dua", "id-2"); err != nil {
		t.Errorf("pengunggah = %v", err)
	}
	if _, err := s.Batalkan(ctx, BidangAdmin, umum.ID, alasan, "Admin", "id-a"); err != nil {
		t.Errorf("admin pada kategori umum = %v", err)
	}
	// Sudah batal: pengunggah dan admin mendapat ErrSudahBatal.
	if _, err := s.Batalkan(ctx, "kepegawaian", umum.ID, alasan, "Pegawai Dua", "id-2"); !errors.Is(err, ErrSudahBatal) {
		t.Errorf("sudah batal = %v", err)
	}
}

// Dua akun bernama tampil sama tetapi ID berbeda: hanya pemilik ID yang berhak; mengganti nama tidak menghilangkan hak.
func TestBatalkanMemakaiIDBukanNama(t *testing.T) {
	s, _ := baruStore(t)
	ctx := context.Background()
	const alasan = "alasan cukup"
	d, err := s.Unggah(ctx, "kepegawaian", "laporan_terkunci", "lap.pdf", "2027-03", "Budi", "id-budi-1", pdf(100))
	if err != nil {
		t.Fatal(err)
	}
	// Nama sama persis, ID lain: ditolak (juga dari bidang yang sama).
	for _, bidang := range []string{"kepegawaian", "perencanaan"} {
		if _, err := s.Batalkan(ctx, bidang, d.ID, alasan, "Budi", "id-budi-2"); !errors.Is(err, ErrBukanPengunggah) {
			t.Errorf("nama sama, ID beda (%s) = %v, want ErrBukanPengunggah", bidang, err)
		}
		if BolehBatal(bidang, "id-budi-2", "Budi", d) {
			t.Errorf("BolehBatal(%s) nama sama, ID beda harus salah", bidang)
		}
	}
	// ID kosong (sesi tanpa ID) tidak pernah cocok dengan berkas ber-ID.
	if BolehBatal("kepegawaian", "", "Budi", d) {
		t.Error("ID pemanggil kosong tidak boleh membatalkan berkas ber-ID")
	}
	// Pengunggah yang sudah mengganti nama tampil tetap berhak.
	if _, err := s.Batalkan(ctx, "kepegawaian", d.ID, alasan, "Budi Santoso", "id-budi-1"); err != nil {
		t.Errorf("pengunggah ganti nama = %v", err)
	}
}

// Berkas lama (OlehID kosong): cadangan nama persis; admin tetap boleh; berkas ber-ID tidak pernah lewat nama.
func TestBolehBatalBerkasLama(t *testing.T) {
	lama := Dokumen{ID: "l", Kategori: "laporan_terkunci", Oleh: "Budi"}
	if !BolehBatal("kepegawaian", "id-apa-saja", "Budi", lama) {
		t.Error("berkas lama: nama persis harus berhak")
	}
	if !BolehBatal("kepegawaian", "", "Budi", lama) {
		t.Error("berkas lama: nama persis tanpa ID sesi harus berhak")
	}
	if BolehBatal("kepegawaian", "id-x", "budi", lama) || BolehBatal("kepegawaian", "id-x", "Budi S", lama) || BolehBatal("kepegawaian", "id-x", "", lama) {
		t.Error("berkas lama: nama beda (atau kosong) harus ditolak")
	}
	if !BolehBatal(BidangAdmin, "id-a", "Admin", lama) {
		t.Error("admin harus boleh membatalkan berkas lama")
	}
	baru := Dokumen{ID: "b", Kategori: "laporan_terkunci", Oleh: "Budi", OlehID: "id-1"}
	if BolehBatal("kepegawaian", "id-2", "Budi", baru) {
		t.Error("berkas ber-ID tidak boleh dicocokkan lewat nama")
	}
	if !BolehBatal("kepegawaian", "id-1", "Nama Lain", baru) {
		t.Error("ID sama harus berhak walau nama berbeda")
	}
	if BolehBatal("perencanaan", "id-1", "Budi", Dokumen{Kategori: "absensi", OlehID: "id-1"}) {
		t.Error("kategori di luar bidang tetap ditolak")
	}
}
