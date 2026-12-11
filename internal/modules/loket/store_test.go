package loket_test

import (
	"errors"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"strings"
	"sync"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

func newStore(t *testing.T) *loket.Store {
	t.Helper()
	s, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return s
}

// hari membuat waktu WIB pada hari dan jam tertentu (4 Jan 2027 = Senin).
func hari(offsetHari, jam, menit int) time.Time {
	return time.Date(2027, 1, 4+offsetHari, jam, menit, 0, 0, loket.WIB)
}

func TestJadwal(t *testing.T) {
	umum, _ := loket.PoliByKode("UMUM")
	ugd, _ := loket.PoliByKode("UGD")
	tests := []struct {
		nama  string
		poli  loket.Poli
		waktu time.Time
		teks  string
		buka  bool
	}{
		{"Senin pagi buka", umum, hari(0, 8, 0), "07.30–11.30", true},
		{"Senin sebelum buka", umum, hari(0, 7, 29), "07.30–11.30", false},
		{"Senin tepat tutup", umum, hari(0, 11, 30), "07.30–11.30", false},
		{"Kamis 11.29 masih buka", umum, hari(3, 11, 29), "07.30–11.30", true},
		{"Jumat 10.29 buka", umum, hari(4, 10, 29), "07.30–10.30", true},
		{"Jumat 10.30 tutup", umum, hari(4, 10, 30), "07.30–10.30", false},
		{"Sabtu 10.59 buka", umum, hari(5, 10, 59), "07.30–11.00", true},
		{"Sabtu 11.00 tutup", umum, hari(5, 11, 0), "07.30–11.00", false},
		{"Minggu tutup", umum, hari(6, 9, 0), "Tutup (Minggu)", false},
		{"UGD Minggu malam buka 24 jam", ugd, hari(6, 23, 0), "24 jam", true},
	}
	for _, tc := range tests {
		t.Run(tc.nama, func(t *testing.T) {
			teks, buka := loket.Jadwal(tc.poli, tc.waktu)
			if teks != tc.teks || buka != tc.buka {
				t.Errorf("Jadwal = (%q, %v), want (%q, %v)", teks, buka, tc.teks, tc.buka)
			}
		})
	}
}

func TestCariHanyaKecocokanTepat(t *testing.T) {
	s := newStore(t)
	if got, _ := s.Cari(loket.Query{Q: "9999000000000001"}); len(got) != 1 {
		t.Fatalf("NIK lengkap: %d hasil, want 1", len(got))
	}
	if got, _ := s.Cari(loket.Query{Q: "999900000000"}); len(got) != 0 {
		t.Errorf("NIK sebagian tidak boleh cocok, dapat %d", len(got))
	}
	if got, _ := s.Cari(loket.Query{Q: "rm-100001"}); len(got) != 1 {
		t.Errorf("No. RM tanpa beda huruf besar: %d hasil, want 1", len(got))
	}
	if got, pesan := s.Cari(loket.Query{Nama: "Siti Aminah Dummy"}); len(got) != 0 || pesan == "" {
		t.Errorf("nama saja harus ditolak dengan pesan, dapat %d hasil, pesan %q", len(got), pesan)
	}
	if _, pesan := s.Cari(loket.Query{Nama: "x", Tgl: "31-12-1990", Desa: "y"}); !strings.Contains(pesan, "tanggal") {
		t.Errorf("format tanggal salah harus ditolak, pesan %q", pesan)
	}
	if got, _ := s.Cari(loket.Query{}); got != nil {
		t.Errorf("pencarian kosong tidak boleh menampilkan daftar pasien")
	}
}

func TestTambahPasienNIKGanda(t *testing.T) {
	s := newStore(t)
	_, err := s.TambahPasien(loket.Pasien{NIK: "9999000000000001", Nama: "Ganda"}, audit.Sebagai("loket_kasir"))
	if !errors.Is(err, loket.ErrNIKGanda) {
		t.Fatalf("err = %v, want ErrNIKGanda", err)
	}
	p, err := s.TambahPasien(loket.Pasien{NIK: "9999000000000555", Nama: "Baru"}, audit.Sebagai("loket_kasir"))
	if err != nil || p.ID == "" || p.NoRM == "" {
		t.Fatalf("pasien baru gagal: %+v, %v", p, err)
	}
}

func TestAturanRegistrasi(t *testing.T) {
	s := newStore(t)
	ranap := s.UnitByID("pkm-mantangai")
	nonRanap := s.UnitByID("pkm-danau-rawah")
	if !ranap.Ranap() || nonRanap.Ranap() {
		t.Fatalf("data unit tidak sesuai KMK 1206/2026: Mantangai ranap=%v, Danau Rawah ranap=%v", ranap.Ranap(), nonRanap.Ranap())
	}
	tests := []struct {
		nama                              string
		unit                              loket.Unit
		pasien, poli, nakes, jamin, jenis string
		wantErr                           string
	}{
		{"BPJS nonaktif ditolak", ranap, "P-0003", "UMUM", "dr. Contoh A", "BPJS", "Sakit", "BPJS"},
		{"tanpa BPJS ditolak", ranap, "P-0005", "UMUM", "dr. Contoh A", "BPJS", "Sakit", "BPJS"},
		{"UGD pada non-Ranap ditolak", nonRanap, "P-0005", "UGD", "dr. Jaga Contoh", "UMUM", "Sakit", "non-Rawat Inap"},
		{"CKG pada poli umum ditolak", ranap, "P-0005", "UMUM", "dr. Contoh A", "UMUM", "CKG", "jenis"},
		{"Sakit pada layanan sehat ditolak", ranap, "P-0005", "SEHAT", "Ns. Contoh E", "UMUM", "Sakit", "jenis"},
		{"nakes bukan milik poli ditolak", ranap, "P-0005", "UMUM", "Bd. Contoh C", "UMUM", "Sakit", "tenaga kesehatan"},
		{"poli tidak dikenal", ranap, "P-0005", "XXX", "dr. Contoh A", "UMUM", "Sakit", "poli"},
		{"penjamin tidak dikenal", ranap, "P-0005", "UMUM", "dr. Contoh A", "ASURANSI", "Sakit", "penjamin"},
		{"sehat oleh perawat diterima", ranap, "P-0005", "SEHAT", "Ns. Contoh E", "UMUM", "CKG", ""},
		{"UGD pada Ranap diterima", ranap, "P-0005", "UGD", "dr. Jaga Contoh", "UMUM", "Sakit", ""},
	}
	for _, tc := range tests {
		t.Run(tc.nama, func(t *testing.T) {
			_, err := s.DaftarKunjungan(tc.unit, tc.pasien, tc.poli, tc.nakes, tc.jamin, tc.jenis, audit.Sebagai("loket_kasir"))
			switch {
			case tc.wantErr == "" && err != nil:
				t.Errorf("tidak diharapkan galat: %v", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Errorf("err = %v, want mengandung %q", err, tc.wantErr)
			}
		})
	}
}

func TestStatusAntrean(t *testing.T) {
	s := newStore(t)
	u := s.UnitByID("pkm-mantangai")
	k, err := s.DaftarKunjungan(u, "P-0007", "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UbahStatus(k.ID, "SELESAI", audit.Sebagai("dokter")); err == nil {
		t.Error("MENUNGGU langsung ke SELESAI harus ditolak")
	}
	for _, st := range []string{"DIPANGGIL", "DIPERIKSA", "SELESAI"} {
		if err := s.UbahStatus(k.ID, st, audit.Sebagai("dokter")); err != nil {
			t.Fatalf("ke %s: %v", st, err)
		}
	}
	if err := s.UbahStatus(k.ID, "BATAL", audit.Sebagai("loket_kasir")); err == nil {
		t.Error("kunjungan SELESAI tidak boleh dibatalkan")
	}
	if err := s.UbahStatus("V-9999", "BATAL", audit.Sebagai("loket_kasir")); err == nil {
		t.Error("kunjungan tidak ada harus galat")
	}
}

func TestKasir(t *testing.T) {
	s := newStore(t)
	u := s.UnitByID("pkm-mantangai")
	k, err := s.DaftarKunjungan(u, "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if k.Bayar.Status != "BELUM" || k.Bayar.Total != 10000 || len(k.Bayar.Items) != 1 {
		t.Fatalf("retribusi awal tidak sesuai Perda A.1: %+v", k.Bayar)
	}
	if err := s.TambahItem(k.ID, "TIDAK-ADA", 1, audit.Sebagai("loket_kasir")); err == nil {
		t.Error("kode tarif tidak dikenal harus ditolak")
	}
	if err := s.TambahItem(k.ID, "A.1", 100, audit.Sebagai("loket_kasir")); err == nil {
		t.Error("jumlah di atas 99 harus ditolak")
	}
	if err := s.Bayar(u, k.ID, "Kartu kredit", audit.Sebagai("loket_kasir")); err == nil {
		t.Error("metode tidak dikenal harus ditolak")
	}
	if err := s.Bayar(u, k.ID, "Tunai", audit.Sebagai("loket_kasir")); err != nil {
		t.Fatal(err)
	}
	b, _ := s.KunjunganByID(k.ID)
	if b.K.Bayar.Status != "LUNAS" || !strings.HasPrefix(b.K.Bayar.NoKuitansi, "KW/MANTANGAI/") {
		t.Errorf("setelah bayar: %+v", b.K.Bayar)
	}
	if err := s.TambahItem(k.ID, "A.1", 1, audit.Sebagai("loket_kasir")); err == nil {
		t.Error("rincian yang sudah lunas tidak boleh diubah")
	}
	if err := s.Bayar(u, k.ID, "Tunai", audit.Sebagai("loket_kasir")); err == nil {
		t.Error("pembayaran ganda harus ditolak")
	}
	// BPJS: ditanggung JKN, tidak ada retribusi.
	kb, err := s.DaftarKunjungan(u, "P-0001", "PTM", "dr. Contoh A", "BPJS", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if kb.Bayar.Status != "DITANGGUNG_JKN" || kb.Bayar.Total != 0 {
		t.Errorf("BPJS: %+v", kb.Bayar)
	}
}

func TestNomorAntreanUnikSaatSerentak(t *testing.T) {
	s := newStore(t)
	u := s.UnitByID("pkm-mantangai")
	var pasien []string
	for i := 0; i < 40; i++ {
		p, err := s.TambahPasien(loket.Pasien{Nama: "Serentak", JK: "L", StatusBPJS: "-"}, audit.Sebagai("loket_kasir"))
		if err != nil {
			t.Fatal(err)
		}
		pasien = append(pasien, p.ID)
	}
	var wg sync.WaitGroup
	nomor := make(chan string, len(pasien))
	for _, id := range pasien {
		wg.Add(1)
		go func() {
			defer wg.Done()
			k, err := s.DaftarKunjungan(u, id, "KIA", "Bd. Contoh C", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
			if err != nil {
				t.Error(err)
				return
			}
			nomor <- k.Nomor
		}()
	}
	wg.Wait()
	close(nomor)
	seen := map[string]bool{}
	for n := range nomor {
		if seen[n] {
			t.Errorf("nomor antrean ganda: %s", n)
		}
		seen[n] = true
	}
	if len(seen) != len(pasien) {
		t.Errorf("jumlah nomor = %d, want %d", len(seen), len(pasien))
	}
}

func TestPasienHelper(t *testing.T) {
	p := loket.Pasien{NIK: "9999000000000001", Nama: "Siti Aminah", TglLahir: time.Date(1990, 3, 14, 0, 0, 0, 0, time.UTC)}
	if got := p.NIKMask(); got != "999900********01" {
		t.Errorf("NIKMask = %q", got)
	}
	if got := p.NamaSamar(); got != "S*** A***" {
		t.Errorf("NamaSamar = %q", got)
	}
	if got := p.Umur(time.Date(2026, 3, 13, 0, 0, 0, 0, time.UTC)); got != "35 th" {
		t.Errorf("Umur sehari sebelum ulang tahun = %q, want 35 th", got)
	}
	if got := (loket.Pasien{}).NIKMask(); got != "—" {
		t.Errorf("NIK kosong = %q", got)
	}
}

func TestJamRingkas(t *testing.T) {
	got := loket.JamRingkas()
	want := []string{"Senin–Kamis 07.30–11.30", "Jumat 07.30–10.30", "Sabtu 07.30–11.00"}
	if len(got) != len(want) {
		t.Fatalf("JamRingkas = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("baris %d = %q, want %q", i, got[i], want[i])
		}
	}
}
