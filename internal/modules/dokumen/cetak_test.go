package dokumen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/qrsvg"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/typst"
)

var unitUji = loket.Unit{ID: "pkm-mantangai", Nama: "Puskesmas Mantangai", Kode: "P6203", Alamat: "Jl. Contoh"}

// kunjunganSelesai menyusun kunjungan berobat yang selesai dan ditandatangani sah.
func kunjunganSelesai(dx ...rajal.Dx) (loket.Baris, rajal.Encounter, time.Time) {
	now := time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC)
	b := loket.Baris{
		K: loket.Kunjungan{ID: "V-0010", PoliKode: "UMUM", Jenis: "Sakit", Daftar: now, Penjamin: "UMUM", Nomor: "U-001", Status: "SELESAI"},
		P: loket.Pasien{ID: "P-0009", Nama: "Siti Aminah Dummy", NoRM: "RM-100009", NIK: "9999000000000009", JK: "P",
			TglLahir: time.Date(1990, 3, 14, 0, 0, 0, 0, time.UTC), Alamat: "Jl. Contoh #2 $x$", Desa: "Mantangai"},
		Poli: loket.Poli{Kode: "UMUM", Nama: "Poli Umum"},
	}
	if len(dx) == 0 {
		dx = []rajal.Dx{{Kode: "J06.9", Display: "ISPA"}}
	}
	e := rajal.Encounter{VID: "V-0010", PemeriksaID: "u-1", Selesai: true, SelesaiAt: now,
		Fields:   map[string]string{"keluhan_utama": "Demam dua hari", "td_sis": "120", "td_dia": "80", "suhu": "38.2", "rtl": "Pulang", "tindakan": "Kompres"},
		Multi:    map[string][]string{"edukasi": {"Istirahat", "Minum air"}},
		Dx:       dx,
		Resep:    []rajal.Resep{{Kfa: "1", Nama: "Paracetamol 500 mg", Dosis: "500 mg", Aturan: "3x1", Jumlah: 10}},
		Tindakan: []rajal.Tindakan{{Kode: "T1", Nama: "Injeksi", Qty: 2}}}
	e.TTD = &rajal.TandaTangan{UserID: "u-1", Nama: "dr. Contoh A", Peran: "dokter", Waktu: now, PasienID: b.P.ID}
	e.TTD.Sidik = rajal.SidikIsi(e, b.P.ID)
	return b, e, now
}

func TestDataResumeKonteks(t *testing.T) {
	b, e, now := kunjunganSelesai()
	add := []rajal.Addendum{{Nama: "dr. Contoh A", Peran: "dokter", Waktu: now, Alasan: "Koreksi dosis", Isi: "Dosis menjadi 2x1"}}
	d := DataResume(unitUji, b, e, add, now)
	j, _ := json.Marshal(d)
	for _, want := range []string{"RMR/P6203/V-0010/2026", "Siti Aminah Dummy", "Demam dua hari", "120/80 mmHg", "J06.9 ISPA", "Injeksi (2x)", "Kompres",
		"Paracetamol 500 mg", "jumlah 10", "Dosis menjadi 2x1", "dr. Contoh A", "Istirahat, Minum air", "15 Desember 2026"} {
		if !strings.Contains(string(j), want) {
			t.Errorf("resume tanpa %q: %s", want, j)
		}
	}
	if strings.Contains(string(j), b.P.NIK) {
		t.Error("NIK penuh tercetak pada resume")
	}
	if len(d.Addendum) != 1 || d.AddendumTerbatas != 0 {
		t.Errorf("addendum = %+v terbatas=%d", d.Addendum, d.AddendumTerbatas)
	}
}

func TestDataResumePenyamaranHIV(t *testing.T) {
	b, e, now := kunjunganSelesai(rajal.Dx{Kode: "J06.9", Display: "ISPA"}, rajal.Dx{Kode: "B20.0", Display: "HIV disease"})
	e.Fields["keluhan_utama"] = "Pasien HIV kontrol ARV"
	e.Resep = []rajal.Resep{{Nama: "Dolutegravir 50 mg"}}
	e.Fields["rtl"], e.Fields["tujuan_rujuk"], e.Fields["prognosis"] = "Rujuk ke klinik VCT", "Klinik VCT RSUD", "Kontrol ARV rutin"
	e.Multi["edukasi"] = []string{"Kepatuhan ARV"}
	e.Tindakan = append(e.Tindakan, rajal.Tindakan{Nama: "Tes HIV rapid", Qty: 1})
	add := []rajal.Addendum{{Nama: "dr. A", Peran: "dokter", Waktu: now, Alasan: "Rahasia HIV", Isi: "Isi HIV rahasia"}}
	lengkap, _ := json.Marshal(DataResumeUntuk(unitUji, b, e, add, now, true))
	for _, want := range []string{"B20.0", "Dolutegravir", "Pasien HIV kontrol ARV", "Isi HIV rahasia"} {
		if !strings.Contains(string(lengkap), want) {
			t.Errorf("resume berhak tanpa %q", want)
		}
	}
	d := DataResumeUntuk(unitUji, b, e, add, now, false)
	samar, _ := json.Marshal(d)
	for _, larang := range []string{"B20", "HIV", "Dolutegravir", "ARV", "Isi HIV rahasia", "Rahasia", "VCT"} {
		if strings.Contains(string(samar), larang) {
			t.Errorf("resume tersamar memuat %q: %s", larang, samar)
		}
	}
	if d.AddendumTerbatas != 1 || len(d.Addendum) != 0 || d.Diagnosa[1] != rajal.TeksDxSensitif || d.Resep[0] != rajal.TeksResepHIV {
		t.Errorf("penyamaran tidak lengkap: %+v", d)
	}
	if e.Dx[1].Kode != "B20.0" {
		t.Error("penyamaran mengubah data asli")
	}
}

func TestAlasanTanpaSurat(t *testing.T) {
	b, e, _ := kunjunganSelesai()
	if a := AlasanTanpaSurat(b, e); a != "" {
		t.Fatalf("pemeriksaan sah ditolak: %s", a)
	}
	belum := e
	belum.Selesai, belum.TTD = false, nil
	if AlasanTanpaSurat(b, belum) == "" {
		t.Error("pemeriksaan belum selesai harus ditolak")
	}
	ubah := e
	ubah.Fields = map[string]string{"keluhan_utama": "diubah"}
	if AlasanTanpaSurat(b, ubah) == "" {
		t.Error("tanda tangan tidak sah harus ditolak")
	}
	sehat := b
	sehat.K.Jenis = "Sehat"
	if AlasanTanpaSurat(sehat, e) == "" {
		t.Error("kunjungan Sehat harus ditolak")
	}
}

func TestParseFormSakit(t *testing.T) {
	daftar := time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC) // 15 Des 09.00 WIB
	for _, c := range []struct {
		lama, mulai string
		ok          bool
	}{
		{"1", "2026-12-15", true}, {"14", "2026-12-22", true}, {"3", "2026-12-16", true},
		{"0", "2026-12-15", false}, {"15", "2026-12-15", false}, {"-1", "2026-12-15", false}, {"2.5", "2026-12-15", false},
		{"abc", "2026-12-15", false}, {"", "2026-12-15", false},
		{"3", "2026-12-14", false}, {"3", "2026-12-23", false}, {"3", "15/12/2026", false}, {"3", "", false},
	} {
		_, err := ParseFormSakit(c.lama, c.mulai, "", daftar)
		if (err == nil) != c.ok {
			t.Errorf("lama=%q mulai=%q: err=%v, ok=%v", c.lama, c.mulai, err, c.ok)
		}
		if err != nil && !errors.Is(err, ErrSakitSyarat) {
			t.Errorf("galat tidak dibungkus ErrSakitSyarat: %v", err)
		}
	}
	if f, _ := ParseFormSakit("3", "2026-12-15", "1", daftar); !f.CantumDx {
		t.Error("centang tidak terbaca")
	}
	if f, _ := ParseFormSakit("3", "2026-12-15", "", daftar); f.CantumDx {
		t.Error("tanpa centang diagnosis tidak boleh dicantumkan")
	}
}

func TestDataSakitTanpaDiagnosisBawaan(t *testing.T) {
	b, e, now := kunjunganSelesai()
	form, err := ParseFormSakit("3", "2026-12-15", "", b.K.Daftar)
	if err != nil {
		t.Fatal(err)
	}
	s := NewSuratSakitStore(func() time.Time { return now })
	sk, baru, err := s.Terbitkan(context.Background(), unitUji, b, form, Dokter{ID: "u-1", Nama: "dr. Contoh A", Peran: "dokter"})
	if err != nil || !baru {
		t.Fatalf("terbit: %v baru=%v", err, baru)
	}
	if sk.Nomor != "SKI/P6203/0001/2026" || !sk.Sah() {
		t.Errorf("surat = %+v", sk)
	}
	d := DataSakit(unitUji, b, e, sk, now)
	j, _ := json.Marshal(d)
	if len(d.Diagnosa) != 0 || strings.Contains(string(j), "J06") || strings.Contains(string(j), "ISPA") {
		t.Errorf("diagnosis tercetak tanpa centang: %s", j)
	}
	if d.Lama != "3" || d.Mulai != "15 Desember 2026" || d.Sampai != "17 Desember 2026" {
		t.Errorf("lama/mulai/sampai = %q %q %q", d.Lama, d.Mulai, d.Sampai)
	}
	// Dengan centang dan tidak sensitif: diagnosis tercetak.
	sk.CantumDx = true
	if d := DataSakit(unitUji, b, e, sk, now); len(d.Diagnosa) != 1 || d.Diagnosa[0] != "J06.9 ISPA" {
		t.Errorf("diagnosis berizin = %v", d.Diagnosa)
	}
}

func TestSakitDiagnosisSensitifTidakPernahTercetak(t *testing.T) {
	for nama, dx := range map[string]rajal.Dx{
		"HIV": {Kode: "B20.0", Display: "HIV"}, "TB": {Kode: "A15.0", Display: "TB paru"}, "jiwa": {Kode: "F20.0", Display: "Skizofrenia"}} {
		b, e, now := kunjunganSelesai(rajal.Dx{Kode: "J06.9", Display: "ISPA"}, dx)
		if !DxSensitifSurat(b, e) {
			t.Errorf("%s: harus sensitif", nama)
		}
		// Lapis kedua: surat berisi CantumDx dari data lama tetap tidak mencetak diagnosis.
		d := DataSakit(unitUji, b, e, SuratSakit{Nomor: "SKI/P6203/0001/2026", LamaHari: 2, Mulai: tanggalUTC(now), CantumDx: true, DokterNama: "dr. A", Terbit: now}, now)
		if len(d.Diagnosa) != 0 {
			t.Errorf("%s: diagnosis sensitif tercetak: %v", nama, d.Diagnosa)
		}
	}
	b, e, _ := kunjunganSelesai()
	if DxSensitifSurat(b, e) {
		t.Error("ISPA tidak sensitif")
	}
	b.Poli.Sensitif = true
	if !DxSensitifSurat(b, e) {
		t.Error("poli sensitif harus dianggap sensitif")
	}
}

func TestPeranPenerbitSakit(t *testing.T) {
	for peran, want := range map[string]bool{"dokter": true, "dokter_gigi": true, "perawat": false, "bidan": false, "kasir": false, "": false, "admin": false} {
		if PeranPenerbitSakit[peran] != want {
			t.Errorf("peran %q = %v, want %v", peran, PeranPenerbitSakit[peran], want)
		}
	}
}

func TestTerbitUlangNomorSama(t *testing.T) {
	b, _, now := kunjunganSelesai()
	s := NewSuratSakitStore(func() time.Time { return now })
	f, _ := ParseFormSakit("2", "2026-12-15", "", b.K.Daftar)
	dr := Dokter{ID: "u-1", Nama: "dr. A", Peran: "dokter"}
	a, baru, err := s.Terbitkan(context.Background(), unitUji, b, f, dr)
	if err != nil || !baru {
		t.Fatal(err, baru)
	}
	// Pemanggilan ulang dengan isian lain dan dokter lain mengembalikan surat yang sama.
	f2, _ := ParseFormSakit("9", "2026-12-18", "1", b.K.Daftar)
	c, baru, err := s.Terbitkan(context.Background(), unitUji, b, f2, Dokter{ID: "u-2", Nama: "dr. B", Peran: "dokter_gigi"})
	if err != nil || baru || c != a {
		t.Errorf("terbit ulang = %+v baru=%v err=%v, want surat awal %+v", c, baru, err, a)
	}
	b2 := b
	b2.K.ID = "V-0011"
	n, _, _ := s.Terbitkan(context.Background(), unitUji, b2, f, dr)
	if n.Nomor != "SKI/P6203/0002/2026" {
		t.Errorf("nomor kedua = %s", n.Nomor)
	}
}

func TestNomorSakitPerUnitDanTahun(t *testing.T) {
	b, _, now := kunjunganSelesai()
	waktu := now
	s := NewSuratSakitStore(func() time.Time { return waktu })
	f, _ := ParseFormSakit("2", "2026-12-15", "", b.K.Daftar)
	dr := Dokter{ID: "u-1", Nama: "dr. A", Peran: "dokter"}
	lain := loket.Unit{ID: "pkm-lain", Nama: "Puskesmas Lain", Kode: "P6299"}
	ter := func(vid string, u loket.Unit) string {
		bb := b
		bb.K.ID = vid
		x, _, err := s.Terbitkan(context.Background(), u, bb, f, dr)
		if err != nil {
			t.Fatal(err)
		}
		return x.Nomor
	}
	got := []string{ter("V-1", unitUji), ter("V-2", lain), ter("V-3", unitUji)}
	waktu = time.Date(2027, 1, 5, 3, 0, 0, 0, time.UTC)
	got = append(got, ter("V-4", unitUji))
	want := []string{"SKI/P6203/0001/2026", "SKI/P6299/0001/2026", "SKI/P6203/0002/2026", "SKI/P6203/0001/2027"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("nomor[%d] = %s, want %s", i, got[i], want[i])
		}
	}
}

// Dua puluh dokter menerbitkan bersamaan (kunjungan berbeda, unit sama): nomor tidak ganda dan tidak berlubang.
// Jalankan dengan -race.
func TestNomorSakitTanpaGandaBersamaan(t *testing.T) {
	b, _, now := kunjunganSelesai()
	s := NewSuratSakitStore(func() time.Time { return now })
	f, _ := ParseFormSakit("2", "2026-12-15", "", b.K.Daftar)
	const n = 20
	var wg sync.WaitGroup
	hasil := make([]SuratSakit, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			bb := b
			bb.K.ID = fmt.Sprintf("V-%d", 100+i)
			x, _, err := s.Terbitkan(context.Background(), unitUji, bb, f, Dokter{ID: "u", Nama: "dr", Peran: "dokter"})
			if err != nil {
				t.Error(err)
			}
			hasil[i] = x
		}()
	}
	wg.Wait()
	ada := map[int]bool{}
	for _, x := range hasil {
		if ada[x.Urut] {
			t.Errorf("nomor ganda %s", x.Nomor)
		}
		ada[x.Urut] = true
	}
	for u := 1; u <= n; u++ {
		if !ada[u] {
			t.Errorf("nomor urut %d berlubang", u)
		}
	}
}

// Kunjungan yang sama diterbitkan bersamaan (klik ganda): satu nomor.
func TestTerbitBersamaanKunjunganSamaSatuNomor(t *testing.T) {
	b, _, now := kunjunganSelesai()
	s := NewSuratSakitStore(func() time.Time { return now })
	f, _ := ParseFormSakit("2", "2026-12-15", "", b.K.Daftar)
	var wg sync.WaitGroup
	var mu sync.Mutex
	nomor, baruCount := map[string]bool{}, 0
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			x, baru, err := s.Terbitkan(context.Background(), unitUji, b, f, Dokter{ID: "u", Nama: "dr", Peran: "dokter"})
			if err != nil {
				t.Error(err)
			}
			mu.Lock()
			nomor[x.Nomor] = true
			if baru {
				baruCount++
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	if len(nomor) != 1 || baruCount != 1 {
		t.Errorf("nomor = %v, baru = %d; want satu nomor dan satu penerbitan", nomor, baruCount)
	}
}

type penyimpanGagal struct{ simpan []SuratSakit }

func (p *penyimpanGagal) TambahSuratSakit(_ context.Context, s SuratSakit) error {
	if len(p.simpan) == 0 && s.Urut == 1 && s.VID == "V-gagal" {
		return errors.New("disk penuh")
	}
	p.simpan = append(p.simpan, s)
	return nil
}
func (p *penyimpanGagal) MuatSuratSakit(context.Context) ([]SuratSakit, error) { return p.simpan, nil }

// Penulisan gagal tidak memakai nomor; pemuatan ulang melanjutkan dari nomor tertinggi.
func TestSakitPenyimpan(t *testing.T) {
	b, _, now := kunjunganSelesai()
	s := NewSuratSakitStore(func() time.Time { return now })
	p := &penyimpanGagal{}
	if err := s.PakaiPenyimpan(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	f, _ := ParseFormSakit("2", "2026-12-15", "", b.K.Daftar)
	gagal := b
	gagal.K.ID = "V-gagal"
	if _, _, err := s.Terbitkan(context.Background(), unitUji, gagal, f, Dokter{ID: "u", Nama: "dr", Peran: "dokter"}); err == nil {
		t.Fatal("galat penyimpan harus dikembalikan")
	}
	if _, ada := s.Get("V-gagal"); ada {
		t.Error("surat gagal simpan tidak boleh ada di memori")
	}
	x, _, err := s.Terbitkan(context.Background(), unitUji, b, f, Dokter{ID: "u", Nama: "dr", Peran: "dokter"})
	if err != nil || x.Urut != 1 {
		t.Fatalf("nomor setelah gagal = %+v err=%v, want urut 1", x, err)
	}
	s2 := NewSuratSakitStore(func() time.Time { return now })
	if err := s2.PakaiPenyimpan(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	b3 := b
	b3.K.ID = "V-3"
	y, _, _ := s2.Terbitkan(context.Background(), unitUji, b3, f, Dokter{ID: "u", Nama: "dr", Peran: "dokter"})
	if y.Urut != 2 {
		t.Errorf("setelah muat ulang urut = %d, want 2", y.Urut)
	}
	if again, baru, _ := s2.Terbitkan(context.Background(), unitUji, b, f, Dokter{}); baru || again.Nomor != x.Nomor {
		t.Error("surat termuat harus ditampilkan ulang dengan nomor sama")
	}
}

func TestSidikSakitMendeteksiUbah(t *testing.T) {
	b, _, now := kunjunganSelesai()
	s := NewSuratSakitStore(func() time.Time { return now })
	f, _ := ParseFormSakit("2", "2026-12-15", "", b.K.Daftar)
	x, _, _ := s.Terbitkan(context.Background(), unitUji, b, f, Dokter{ID: "u", Nama: "dr", Peran: "dokter"})
	if !x.Sah() {
		t.Fatal("surat baru harus sah")
	}
	x.LamaHari = 14
	if x.Sah() {
		t.Error("perubahan lama istirahat harus membatalkan sidik")
	}
}

func TestRincianPublikTanpaDiagnosis(t *testing.T) {
	b, e, now := kunjunganSelesai(rajal.Dx{Kode: "B20.0", Display: "HIV"})
	sk := SuratSakit{Nomor: "SKI/P6203/0001/2026", LamaHari: 3, Mulai: tanggalUTC(now), CantumDx: true, DokterNama: "dr. A"}
	var semua []Pasangan
	semua = append(semua, rincianSakit(temuanSakit{B: b, E: e, U: unitUji, SK: sk})...)
	semua = append(semua, rincianResume(temuanResume{B: b, E: e, U: unitUji})...)
	b.K.Bayar = loket.Pembayaran{Status: "LUNAS", NoKuitansi: "KW-1", Total: 15000, Metode: "Tunai", Dibayar: now,
		Items: []loket.Item{{Uraian: "Pelayanan HIV", Qty: 1, Jumlah: 15000}}}
	semua = append(semua, rincianKuitansi(temuanKuitansi{B: b, U: unitUji})...)
	for _, p := range semua {
		x := p.Label + " " + p.Nilai
		for _, larang := range []string{"B20", "HIV", "ISPA", "Paracetamol", "Demam"} {
			if strings.Contains(x, larang) {
				t.Errorf("verifikasi publik memuat %q: %+v", larang, p)
			}
		}
	}
	// Info lapis pertama tidak memuat nama asli.
	if in := infoSakit(temuanSakit{B: b, U: unitUji, SK: sk}, "k"); strings.Contains(fmt.Sprint(in), "Aminah") {
		t.Errorf("info lapis pertama memuat nama asli: %+v", in)
	}
}

func TestRupiah(t *testing.T) {
	for in, want := range map[int]string{0: "Rp 0", 500: "Rp 500", 15000: "Rp 15.000", 1234567: "Rp 1.234.567", -2500: "-Rp 2.500"} {
		if got := Rupiah(in); got != want {
			t.Errorf("Rupiah(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestDataKuitansi(t *testing.T) {
	b, _, now := kunjunganSelesai()
	b.K.Bayar = loket.Pembayaran{Status: "LUNAS", NoKuitansi: "KW/P6203/2026/0007", Total: 17500, Metode: "Tunai", Dibayar: now,
		Items: []loket.Item{{Uraian: "Karcis", Qty: 1, Jumlah: 5000}, {Uraian: "Injeksi", Qty: 2, Jumlah: 12500}}}
	if !BisaKuitansi(b) {
		t.Fatal("pembayaran LUNAS harus bisa dicetak")
	}
	d := DataKuitansiDari(unitUji, b, now)
	j, _ := json.Marshal(d)
	if d.No != "KW/P6203/2026/0007" || d.Total != "Rp 17.500" || len(d.Baris) != 2 || d.Baris[1].Subtotal != "Rp 12.500" || d.Baris[1].Jumlah != 2 {
		t.Errorf("kuitansi = %s", j)
	}
	for _, larang := range []string{"J06", "ISPA", "Demam", "Paracetamol"} {
		if strings.Contains(string(j), larang) {
			t.Errorf("kuitansi memuat %q", larang)
		}
	}
	for nama, ubah := range map[string]func(*loket.Baris){
		"BELUM":           func(x *loket.Baris) { x.K.Bayar.Status = "BELUM" },
		"JKN":             func(x *loket.Baris) { x.K.Bayar.Status = "DITANGGUNG_JKN" },
		"batal":           func(x *loket.Baris) { x.K.Bayar.NoKuitansi = "" },
		"tanpa retribusi": func(x *loket.Baris) { x.K.Bayar.Status = "TANPA_RETRIBUSI" },
	} {
		c := b
		ubah(&c)
		if BisaKuitansi(c) {
			t.Errorf("%s: kuitansi tidak boleh bisa dicetak", nama)
		}
	}
}

func TestPDFDokumenBaru(t *testing.T) {
	m := typst.Baru(rmekapuas.Assets, "", 2)
	if !m.Tersedia() {
		t.Skip("Typst belum terpasang; uji PDF dilewati")
	}
	b, e, now := kunjunganSelesai()
	add := []rajal.Addendum{{Nama: "dr. Contoh A", Peran: "dokter", Waktu: now, Alasan: "Koreksi #1 [uji]", Isi: "Dosis $x$ menjadi 2x1"}}
	b.K.Bayar = loket.Pembayaran{Status: "LUNAS", NoKuitansi: "KW/P6203/2026/0007", Total: 17500, Metode: "Tunai", Dibayar: now,
		Items: []loket.Item{{Uraian: "Karcis", Qty: 1, Jumlah: 5000}, {Uraian: "Injeksi", Qty: 2, Jumlah: 12500}}}
	s := NewSuratSakitStore(func() time.Time { return now })
	f, _ := ParseFormSakit("3", "2026-12-15", "1", b.K.Daftar)
	sk, _, _ := s.Terbitkan(context.Background(), unitUji, b, f, Dokter{ID: "u-1", Nama: "dr. Contoh A", Peran: "dokter"})
	svg, err := qrsvg.SVG("https://contoh.id/public/verify-qr/AAAA")
	if err != nil {
		t.Fatal(err)
	}
	r := DataResume(unitUji, b, e, add, now)
	r.VerifikasiURL, r.PIN = "https://contoh.id/public/verify-qr/AAAA", "1234"
	k := DataKuitansiDari(unitUji, b, now)
	k.VerifikasiURL, k.PIN = r.VerifikasiURL, "1234"
	sd := DataSakit(unitUji, b, e, sk, now)
	sd.VerifikasiURL, sd.PIN = r.VerifikasiURL, "1234"
	rr, tg := tagihanKWR(now)
	kr := DataKuitansiRanapDari(unitUji, pasienKWR(), rr, tg, tg.Items, now)
	kr.VerifikasiURL, kr.PIN = r.VerifikasiURL, "1234"
	for templat, data := range map[string]any{"resume_medis": r, "kuitansi": k, "surat_sakit": sd, "kuitansi_ranap": kr} {
		pdf, err := m.Cetak(context.Background(), templat, data, map[string][]byte{"qr.svg": []byte(svg)})
		if err != nil {
			t.Fatalf("%s: %v", templat, err)
		}
		if !bytes.HasPrefix(pdf, []byte("%PDF")) {
			t.Errorf("%s: bukan PDF", templat)
		}
	}
}
