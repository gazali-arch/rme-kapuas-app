package konfigurasi

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func tgl(s string) time.Time { t, _ := time.Parse("2006-01-02", s); return t }

func baru(t *testing.T) *Store {
	t.Helper()
	s := NewStore(func() time.Time { return tgl("2027-03-15") })
	if err := s.IsiBawaan(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s
}

func sasaran(nilai, mulai string) Masukan {
	return Masukan{Jenis: "sasaran", Kunci: "cbr", BerlakuMulai: mulai, Nilai: map[string]string{"nilai": nilai, "satuan": "per 1.000"}, Alasan: "SK Bupati contoh nomor 1", Oleh: "Petugas"}
}

// TestNormalisasiBatas: nilai di bawah, tepat di, dan di atas batas tiap isian.
func TestNormalisasiBatas(t *testing.T) {
	tests := []struct {
		nama  string
		nilai string
		ok    bool
	}{
		{"kurang dari min", "-0.0001", false},
		{"tepat min", "0", true},
		{"desimal 4 digit", "12.3456", true},
		{"desimal 5 digit", "12.34567", false},
		{"tepat max", "100000", true},
		{"di atas max", "100000.0001", false},
		{"huruf", "abc", false},
		{"koma", "12,5", false},
		{"kosong", "", false},
		{"notasi ilmiah", "1e3", false},
	}
	for _, tc := range tests {
		_, _, _, err := Normalisasi(sasaran(tc.nilai, "2027-04-01"))
		if (err == nil) != tc.ok {
			t.Errorf("%s (%q): err = %v, ok = %v", tc.nama, tc.nilai, err, tc.ok)
		}
	}
	var ei ErrIsian
	if _, _, _, err := Normalisasi(sasaran("", "2027-04-01")); !errors.As(err, &ei) || ei.Label != "Nilai" {
		t.Errorf("isian kosong = %v", err)
	}
}

func TestNormalisasiAturanLain(t *testing.T) {
	m := sasaran("17.5", "2027-04-01")
	m.Jenis = "tidak_ada"
	if _, _, _, err := Normalisasi(m); !errors.Is(err, ErrJenis) {
		t.Errorf("jenis asing = %v", err)
	}
	for _, k := range []string{"", "a", "Besar", "ada spasi", strings.Repeat("a", 41), "a-b"} {
		m = sasaran("17.5", "2027-04-01")
		m.Kunci = k
		if _, _, _, err := Normalisasi(m); !errors.Is(err, ErrKunci) {
			t.Errorf("kunci %q = %v, want ErrKunci", k, err)
		}
	}
	for _, k := range []string{"ab", strings.Repeat("a", 40), "cbr_2027"} {
		m = sasaran("17.5", "2027-04-01")
		m.Kunci = k
		if _, _, _, err := Normalisasi(m); err != nil {
			t.Errorf("kunci %q ditolak: %v", k, err)
		}
	}
	m = sasaran("17.5", "2027-4-1")
	if _, _, _, err := Normalisasi(m); !errors.Is(err, ErrTanggal) {
		t.Errorf("tanggal = %v", err)
	}
	m = sasaran("17.5", "2027-04-01")
	m.Alasan = "kurang 9"
	if _, _, _, err := Normalisasi(m); !errors.Is(err, ErrAlasan) {
		t.Errorf("alasan 8 huruf = %v", err)
	}
	m.Alasan = "sembilan 9"
	if _, _, _, err := Normalisasi(m); err != nil {
		t.Errorf("alasan 10 huruf = %v", err)
	}
}

// TestVersiBerlaku: versi baru berlaku mulai tanggalnya; sebelum itu versi lama tetap dipakai, sehingga laporan lama
// dapat dihitung ulang dengan nilai yang berlaku pada waktunya.
func TestVersiBerlaku(t *testing.T) {
	s := baru(t)
	ctx := context.Background()
	v, ok := s.Aktif("sasaran", "persen_bumil_risti", tgl("2027-03-15"))
	if !ok || v.Nilai["nilai"] != "20" || v.Nomor != 1 {
		t.Fatalf("bawaan = %+v %v", v, ok)
	}
	if _, ok := s.Aktif("sasaran", "persen_bumil_risti", tgl("2025-12-31")); ok {
		t.Error("sebelum tanggal berlaku versi 1 tidak boleh aktif")
	}
	if _, ok := s.Aktif("sasaran", "persen_bumil_risti", tgl("2026-01-01")); !ok {
		t.Error("tepat tanggal berlaku harus aktif")
	}
	if _, err := s.Tambah(ctx, sasaran("17.5", "2027-04-01")); err != nil {
		t.Fatal(err)
	}
	v2, err := s.Tambah(ctx, sasaran("18", "2027-07-01"))
	if err != nil || v2.Nomor != 2 {
		t.Fatalf("versi 2 = %+v %v", v2, err)
	}
	for tanggal, want := range map[string]string{"2027-03-31": "", "2027-04-01": "17.5", "2027-06-30": "17.5", "2027-07-01": "18", "2030-01-01": "18"} {
		got, ok := s.Aktif("sasaran", "cbr", tgl(tanggal))
		if want == "" && ok || want != "" && got.Nilai["nilai"] != want {
			t.Errorf("aktif %s = %q (ada %v), want %q", tanggal, got.Nilai["nilai"], ok, want)
		}
	}
	// Versi harus berurutan menurut tanggal dan nilainya harus berbeda.
	if _, err := s.Tambah(ctx, sasaran("19", "2027-07-01")); !errors.Is(err, ErrTanggalLalu) {
		t.Errorf("tanggal sama dengan versi terakhir = %v", err)
	}
	if _, err := s.Tambah(ctx, sasaran("19", "2027-06-30")); !errors.Is(err, ErrTanggalLalu) {
		t.Errorf("tanggal sebelum versi terakhir = %v", err)
	}
	if _, err := s.Tambah(ctx, sasaran("18", "2027-08-01")); !errors.Is(err, ErrSamaDenganAktif) {
		t.Errorf("nilai sama = %v", err)
	}
	if n := len(s.Riwayat("sasaran", "cbr")); n != 2 {
		t.Errorf("riwayat = %d versi, want 2 (penolakan tidak menambah versi)", n)
	}
	// Daftar jenis: kunci urut kode dengan jumlah versi.
	d := s.Daftar("sasaran", tgl("2027-03-15"))
	if len(d) != 2 || d[0].Kunci != "cbr" || d[0].AdaAktif || d[0].Jumlah != 2 || d[1].Kunci != "persen_bumil_risti" || !d[1].AdaAktif {
		t.Errorf("Daftar = %+v", d)
	}
}

// Target awal hanya yang tertulis pada peraturan: 6 indikator mutu Puskesmas dan 12 jenis SPM kabupaten/kota (100%).
func TestIsiBawaanTargetMutu(t *testing.T) {
	s := baru(t)
	if len(DaftarTargetAwal) != 18 {
		t.Fatalf("jumlah target awal = %d, want 18", len(DaftarTargetAwal))
	}
	sekarang := tgl("2027-03-15")
	cek := func(kunci, target, satuan string) {
		t.Helper()
		v, ok := s.Aktif("target_mutu", kunci, sekarang)
		if !ok || v.Nilai["target"] != target || v.Nilai["satuan"] != satuan || v.Nilai["arah"] != "minimal" || v.Nilai["sumber"] == "" {
			t.Errorf("%s = %+v ok=%v, want target %s %s", kunci, v.Nilai, ok, target, satuan)
		}
	}
	cek("inm_kebersihan_tangan", "85", "persen")
	cek("inm_apd", "100", "persen")
	cek("inm_identifikasi_pasien", "100", "persen")
	cek("inm_tb_so", "90", "persen")
	cek("inm_anc_standar", "100", "persen")
	cek("inm_kepuasan_pasien", "76.61", "skor")
	spmN := 0
	for _, t0 := range DaftarTargetAwal {
		if strings.HasPrefix(t0.Kunci, "spm_") {
			spmN++
			cek(t0.Kunci, "100", "persen")
		}
	}
	if spmN != 12 {
		t.Errorf("jumlah jenis SPM = %d, want 12", spmN)
	}
	// Isi bawaan idempoten.
	if err := s.IsiBawaan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := len(s.Riwayat("target_mutu", "inm_apd")); n != 1 {
		t.Errorf("riwayat inm_apd = %d, want 1", n)
	}
}

func TestTargetMutuSatuanDanArahDitolak(t *testing.T) {
	dasar := TargetAwal{"uji_target", "Uji", "Kelompok", "50", "persen", "sumber uji"}.Masukan()
	if _, _, _, err := Normalisasi(dasar); err != nil {
		t.Fatalf("masukan sah ditolak: %v", err)
	}
	salahSatuan := dasar
	salahSatuan.Nilai = map[string]string{"nama": "Uji", "kelompok": "K", "target": "50", "satuan": "pecahan", "arah": "minimal", "sumber": "s"}
	if _, _, _, err := Normalisasi(salahSatuan); err == nil {
		t.Error("satuan tidak dikenal harus ditolak")
	}
	salahArah := dasar
	salahArah.Nilai = map[string]string{"nama": "Uji", "kelompok": "K", "target": "50", "satuan": "persen", "arah": "sekitar", "sumber": "s"}
	if _, _, _, err := Normalisasi(salahArah); err == nil {
		t.Error("arah tidak dikenal harus ditolak")
	}
}

// TestNormalisasiBulatDanPanjangTeks: cabang tipe bulat (Min/Max) dan panjang teks tetap teruji lewat jenis yang masih ada.
func TestNormalisasiBulatDanPanjangTeks(t *testing.T) {
	skdr := func(kasus string) error {
		_, _, _, err := Normalisasi(Masukan{Jenis: "ambang_skdr", Kunci: "skdr_a", BerlakuMulai: "2027-04-01", Nilai: map[string]string{"kasus": kasus}, Alasan: "SK Kadinkes contoh"})
		return err
	}
	for _, tc := range []struct {
		kasus string
		ok    bool
	}{{"1", true}, {"100000", true}, {"0", false}, {"100001", false}, {"x", false}, {"2.5", false}, {"", false}} {
		if err := skdr(tc.kasus); (err == nil) != tc.ok {
			t.Errorf("ambang kasus %q: %v", tc.kasus, err)
		}
	}
	label := func(n int) error {
		_, _, _, err := Normalisasi(Masukan{Jenis: "terminologi", Kunci: "satusehat", BerlakuMulai: "2027-04-01", Nilai: map[string]string{"label_versi": strings.Repeat("a", n)}, Alasan: "label versi contoh"})
		return err
	}
	if label(60) != nil || label(61) == nil {
		t.Error("label versi terminologi maksimal 60 huruf")
	}
	// Jenis yang sudah dihapus dari katalog ditolak.
	for _, jenis := range []string{"smd_pertanyaan", "jadwal_p1"} {
		_, _, _, err := Normalisasi(Masukan{Jenis: jenis, Kunci: "k", BerlakuMulai: "2027-04-01", Nilai: map[string]string{"nilai": "1"}, Alasan: "jenis sudah dihapus"})
		if !errors.Is(err, ErrJenis) {
			t.Errorf("jenis %s = %v, want ErrJenis", jenis, err)
		}
	}
}
