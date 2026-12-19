package posyandu

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/xuri/excelize/v2"
)

type memSimpan struct{ isi []Catatan }

func (m *memSimpan) Simpan(_ context.Context, c Catatan) (bool, error) {
	for _, x := range m.isi {
		if x.MutasiID == c.MutasiID {
			return false, nil
		}
	}
	m.isi = append(m.isi, c)
	return true, nil
}
func (m *memSimpan) MuatSejak(context.Context, time.Time) ([]Catatan, error) { return nil, nil }

var oleh = audit.Pelaku{UserID: "demo-kader1", Peran: "kader_posyandu", FacilityID: "pkm-mantangai"}

func master(t *testing.T) *Master {
	t.Helper()
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	m, err := MuatMaster(rmekapuas.Assets, cat)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func baru(t *testing.T) (*Store, *memSimpan, *time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 14, 2, 0, 0, 0, time.UTC)
	s := NewStore(master(t), func() time.Time { return now })
	p := &memSimpan{}
	if err := s.PakaiPenyimpan(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	return s, p, &now
}

func mutasi(n int) string { return strings.Repeat("0", 31) + string(rune('a'+n)) }

func TestMasterEmpatKelompok(t *testing.T) {
	m := master(t)
	var kode []string
	for _, k := range m.Kelompok {
		kode = append(kode, k.Kode)
		if len(m.Isian[k.Kode]) == 0 {
			t.Errorf("kelompok %s tanpa isian", k.Kode)
		}
	}
	if strings.Join(kode, ",") != "BALITA,BUMIL,REMAJA,LANSIA" {
		t.Errorf("kelompok = %v", kode)
	}
}

func TestValidasiIsian(t *testing.T) {
	m := master(t)
	_, errs := m.Validasi(Balita, "L", map[string]string{})
	if errs["bb"] == "" {
		t.Error("berat badan balita wajib")
	}
	bersih, errs := m.Validasi(Balita, "L", map[string]string{"bb": "8.4", "tb": "72", "cara_ukur": "Telentang"})
	if len(errs) > 0 || bersih["bb"] != "8,4" || bersih["tb"] != "72" {
		t.Errorf("isian sah ditolak: %v %v", bersih, errs)
	}
	if _, errs = m.Validasi(Balita, "L", map[string]string{"bb": "84"}); errs["bb"] == "" {
		t.Error("berat badan balita 84 kg seharusnya ditolak (pagar salah ketik)")
	}
	if _, errs = m.Validasi(Bumil, "P", map[string]string{"bb": "55", "lila": "24", "td_sis": "120"}); errs["td_dia"] == "" {
		t.Error("tekanan darah harus sistolik dan diastolik sekaligus")
	}
	if _, errs = m.Validasi(Bumil, "P", map[string]string{"bb": "55", "lila": "24", "td_sis": "120,5", "td_dia": "80"}); errs["td_sis"] == "" {
		t.Error("tekanan darah harus bilangan bulat")
	}
	if _, errs = m.Validasi(Balita, "L", map[string]string{"bb": "8", "vit_a": "Mungkin"}); errs["vit_a"] == "" {
		t.Error("pilihan di luar daftar seharusnya ditolak")
	}
	for _, x := range m.IsianUntuk(Remaja, "L") {
		if x.Kode == "ttd" {
			t.Error("tablet tambah darah remaja hanya untuk remaja putri")
		}
	}
}

// Kader tidak menerima diagnosis, nama program sensitif, atau saran tata laksana klinis (AGENTS 3.2, 11.7).
func TestNilaiKaderTanpaDiagnosisSensitif(t *testing.T) {
	m := master(t)
	f := map[string]string{"bb": "5,5", "tb": "65", "cara_ukur": "Telentang"}
	// Penilaian CKG asli memuat lanjutan pemeriksaan program sensitif untuk anak dengan status malnutrisi.
	adaSensitif := false
	for _, h := range m.Klinis.PertumbuhanAnak(f, "L", 12) {
		adaSensitif = adaSensitif || strings.Contains(h.Pemeriksaan, "Tuberkulosis")
	}
	if !adaSensitif {
		t.Fatal("kasus uji tidak memicu butir sensitif; ganti angka uji")
	}
	ts := m.Nilai(Balita, "L", 12, f)
	if len(ts) == 0 || !AdaRujuk(ts) {
		t.Fatalf("balita gizi kurang seharusnya dirujuk: %+v", ts)
	}
	kasus := append(ts, m.Nilai(Bumil, "P", 300, map[string]string{"lila": "22", "td_sis": "165", "td_dia": "105"})...)
	kasus = append(kasus, m.Nilai(Lansia, "L", 800, map[string]string{"bb": "95", "tb": "160", "lp": "110", "td_sis": "185", "td_dia": "115"})...)
	for _, x := range kasus {
		teks := strings.ToLower(x.Pemeriksaan + " " + x.Nilai + " " + x.Hasil)
		for _, larang := range []string{"tuberkulosis", " tb", "hiv", "jiwa", "hipertensi", "obesitas", "diabetes", "kek", "mantoux", "obat"} {
			if strings.Contains(teks, larang) {
				t.Errorf("teks untuk kader memuat %q: %+v", larang, x)
			}
		}
	}
}

func TestNilaiBumilDanLansia(t *testing.T) {
	m := master(t)
	cari := func(ts []Temuan, nama string) Temuan {
		for _, x := range ts {
			if strings.HasPrefix(x.Pemeriksaan, nama) {
				return x
			}
		}
		t.Fatalf("temuan %s tidak ada di %+v", nama, ts)
		return Temuan{}
	}
	ts := m.Nilai(Bumil, "P", 300, map[string]string{"lila": "23,4", "td_sis": "110", "td_dia": "70"})
	if x := cari(ts, "Lingkar lengan"); !x.Rujuk || x.Hasil != HasilRujuk {
		t.Errorf("LILA 23,4 cm = %+v, want perlu dirujuk", x)
	}
	if x := cari(ts, "Tekanan darah"); x.Rujuk || x.Hasil != HasilNormal || x.Nilai != "110/70 mmHg" {
		t.Errorf("TD 110/70 = %+v, want normal", x)
	}
	ts = m.Nilai(Bumil, "P", 300, map[string]string{"lila": "23,5", "td_sis": "150", "td_dia": "80"})
	if x := cari(ts, "Lingkar lengan"); x.Rujuk {
		t.Errorf("LILA 23,5 cm tepat di ambang seharusnya normal: %+v", x)
	}
	if x := cari(ts, "Tekanan darah"); !x.Rujuk {
		t.Errorf("TD 150/80 seharusnya dirujuk: %+v", x)
	}
	ts = m.Nilai(Lansia, "P", 800, map[string]string{"bb": "50", "tb": "160", "lp": "70"})
	if x := cari(ts, "Indeks massa"); x.Rujuk || x.Nilai != "19,5 kg/m²" {
		t.Errorf("IMT 19,5 = %+v, want normal", x)
	}
	if x := cari(ts, "Lingkar perut"); x.Rujuk {
		t.Errorf("LP perempuan 70 cm = %+v, want normal", x)
	}
	// Remaja tidak memakai IMT dewasa.
	for _, x := range m.Nilai(Remaja, "L", 180, map[string]string{"bb": "50", "tb": "165"}) {
		if strings.HasPrefix(x.Pemeriksaan, "Indeks massa tubuh (IMT)") {
			t.Errorf("remaja dinilai dengan IMT dewasa: %+v", x)
		}
	}
}

// Kiriman ulang formulir dengan client_mutation_id yang sama tidak menggandakan catatan (AGENTS 7.3).
func TestSimpanIdempoten(t *testing.T) {
	s, p, _ := baru(t)
	ctx := context.Background()
	c := Catatan{MutasiID: mutasi(0), Unit: "pkm-mantangai", Posyandu: "pos-1", PasienID: "P-0009", Kelompok: Balita, Isian: map[string]string{"bb": "8,4"}}
	a, baru1, err := s.Simpan(ctx, c, "L", 10, oleh)
	if err != nil || !baru1 {
		t.Fatalf("simpan pertama: %v %v", baru1, err)
	}
	b, baru2, err := s.Simpan(ctx, c, "L", 10, oleh)
	if err != nil || baru2 || b.ID != a.ID {
		t.Fatalf("simpan ulang: baru=%v id=%s/%s err=%v", baru2, a.ID, b.ID, err)
	}
	if len(p.isi) != 1 || len(s.Riwayat("P-0009", Balita, 10)) != 1 {
		t.Errorf("catatan ganda: penyimpan %d", len(p.isi))
	}
	c.MutasiID = "bukan-uuid"
	if _, _, err := s.Simpan(ctx, c, "L", 10, oleh); !errors.Is(err, ErrMutasi) {
		t.Errorf("client_mutation_id tidak sah = %v", err)
	}
}

func TestSimpanMenolakKelompokTidakCocok(t *testing.T) {
	s, _, _ := baru(t)
	ctx := context.Background()
	c := Catatan{MutasiID: mutasi(1), Unit: "pkm-mantangai", Posyandu: "pos-1", PasienID: "P-0001", Kelompok: Balita, Isian: map[string]string{"bb": "30"}}
	if _, _, err := s.Simpan(ctx, c, "P", 120, oleh); !errors.Is(err, ErrTidakCocok) {
		t.Errorf("anak 10 tahun di kelompok balita = %v", err)
	}
	c.Kelompok = Bumil
	if _, _, err := s.Simpan(ctx, c, "L", 300, oleh); !errors.Is(err, ErrTidakCocok) {
		t.Errorf("laki-laki di kelompok ibu hamil = %v", err)
	}
	if _, _, err := s.Simpan(ctx, c, "P", -1, oleh); !errors.Is(err, ErrTanpaTglLhr) {
		t.Errorf("tanpa tanggal lahir = %v", err)
	}
}

func TestSelisihDanRekap(t *testing.T) {
	s, _, now := baru(t)
	ctx := context.Background()
	c := Catatan{Unit: "pkm-mantangai", Posyandu: "pos-1", PasienID: "P-0009", Kelompok: Balita}
	c.MutasiID, c.Isian = mutasi(2), map[string]string{"bb": "8,4"}
	a, _, _ := s.Simpan(ctx, c, "L", 10, oleh)
	if a.Selisih != "Penimbangan pertama yang tercatat" {
		t.Errorf("selisih pertama = %q", a.Selisih)
	}
	*now = now.AddDate(0, 0, 30)
	c.MutasiID, c.Isian = mutasi(3), map[string]string{"bb": "8,9"}
	b, _, _ := s.Simpan(ctx, c, "L", 11, oleh)
	if b.Selisih != "Naik 0,5 kg dibanding penimbangan 14 Des 2026" {
		t.Errorf("selisih kedua = %q", b.Selisih)
	}
	c.Posyandu, c.PasienID, c.Kelompok, c.MutasiID, c.Isian = "pos-2", "P-0001", Bumil, mutasi(4), map[string]string{"bb": "55", "lila": "22"}
	if _, _, err := s.Simpan(ctx, c, "P", 300, oleh); err != nil {
		t.Fatal(err)
	}
	c.Unit, c.MutasiID = "pkm-lain", mutasi(5)
	if _, _, err := s.Simpan(ctx, c, "P", 300, oleh); err != nil {
		t.Fatal(err)
	}
	r := s.Rekap("pkm-mantangai", now.AddDate(0, -2, 0), now.AddDate(0, 0, 1))
	if x := r["pos-1"]; x == nil || x.Total != 2 || x.Sasaran != 1 || x.Jumlah[Balita] != 2 || x.Rujuk != 0 {
		t.Errorf("rekap pos-1 = %+v", x)
	}
	if x := r["pos-2"]; x == nil || x.Total != 1 || x.Rujuk != 1 {
		t.Errorf("rekap pos-2 = %+v (LILA 22 cm seharusnya dirujuk)", x)
	}
	if len(r) != 2 {
		t.Errorf("rekap memuat Puskesmas lain: %v", r)
	}
}

// Catatan luring dapat bertanggal lebih awal dari catatan yang sudah ada: urutan waktu dan selisih berat badan tetap
// dihitung menurut waktu pencatatan.
func TestCatatanLuringBertanggalLebihAwal(t *testing.T) {
	s, _, now := baru(t)
	ctx := context.Background()
	c := Catatan{Unit: "pkm-mantangai", Posyandu: "pos-1", PasienID: "P-0009", Kelompok: Balita}
	c.MutasiID, c.Isian = mutasi(0), map[string]string{"bb": "9,0"}
	if _, _, err := s.Simpan(ctx, c, "L", 10, oleh); err != nil {
		t.Fatal(err)
	}
	c.MutasiID, c.Isian, c.Waktu, c.Sumber = "0f8fad5b-d9cb-469f-a165-70867728950e", map[string]string{"bb": "8,5"}, now.AddDate(0, 0, -10), SumberLuring
	lama, baru1, err := s.Simpan(ctx, c, "L", 10, oleh)
	if err != nil || !baru1 {
		t.Fatalf("simpan luring: %v %v", baru1, err)
	}
	if !lama.Waktu.Equal(now.AddDate(0, 0, -10)) || lama.Sumber != SumberLuring || lama.Selisih != "Penimbangan pertama yang tercatat" {
		t.Errorf("catatan luring = %+v", lama)
	}
	r := s.Riwayat("P-0009", Balita, 5)
	if len(r) != 2 || r[0].Isian["bb"] != "9,0" || r[1].Isian["bb"] != "8,5" {
		t.Errorf("riwayat tidak urut waktu: %+v", r)
	}
	*now = now.Add(time.Hour)
	c.MutasiID, c.Isian, c.Waktu, c.Sumber = mutasi(1), map[string]string{"bb": "9,4"}, time.Time{}, ""
	if x, _, _ := s.Simpan(ctx, c, "L", 10, oleh); x.Selisih != "Naik 0,4 kg dibanding penimbangan 14 Des 2026" || x.Sumber != SumberDaring {
		t.Errorf("selisih setelah catatan luring = %q (%s)", x.Selisih, x.Sumber)
	}
}

// Daftar kunjungan rumah: perlu dirujuk dan belum tercatat berkunjung, atau datang bulan lalu tetapi belum bulan ini.
// Hasil "tidak ditemui" tidak menutup; "ditemui" menutup. Kiriman ulang tidak menggandakan.
func TestDaftarKunjunganRumah(t *testing.T) {
	s, _, now := baru(t)
	ctx := context.Background()
	rujuk := map[string]string{"bb": "5,5", "tb": "65", "cara_ukur": "Telentang"}
	normal := map[string]string{"bb": "9,6", "tb": "75,7", "cara_ukur": "Telentang"}
	n := 0
	catat := func(pid string, waktu time.Time, isi map[string]string) {
		t.Helper()
		c := Catatan{MutasiID: mutasi(n), Unit: "pkm-mantangai", Posyandu: "pos-1", PasienID: pid, Kelompok: Balita, Waktu: waktu, Isian: isi}
		n++
		if _, _, err := s.Simpan(ctx, c, "L", 12, oleh); err != nil {
			t.Fatal(err)
		}
	}
	catat("P-A", *now, rujuk)                                                                                                        // perlu dirujuk, belum berkunjung
	catat("P-B", time.Date(2026, 11, 20, 2, 0, 0, 0, time.UTC), normal)                                                              // datang bulan lalu saja
	catat("P-C", time.Date(2026, 10, 10, 2, 0, 0, 0, time.UTC), normal)                                                              // terakhir dua bulan lalu: di luar daftar
	catat("P-D", now.Add(-24*time.Hour), rujuk)                                                                                      // perlu dirujuk, sudah berkunjung
	catat("P-E", time.Date(2026, 11, 20, 2, 0, 0, 0, time.UTC), normal)                                                              // bulan lalu
	catat("P-E", time.Date(2026, 12, 2, 2, 0, 0, 0, time.UTC), map[string]string{"bb": "9,9", "tb": "76", "cara_ukur": "Telentang"}) // dan sudah datang bulan ini
	sudah := func(pid string, sejak time.Time) bool { return pid == "P-D" }
	daftar := func() map[string]TindakLanjut {
		out := map[string]TindakLanjut{}
		for _, x := range s.DaftarTindakLanjut("pkm-mantangai", "pos-1", *now, sudah) {
			out[x.PasienID] = x
		}
		return out
	}
	d := daftar()
	if len(d) != 2 || d["P-A"].Kode != TindakRujukKR || d["P-B"].Kode != TindakAjakKR {
		t.Fatalf("daftar kunjungan rumah = %+v", d)
	}
	if len(s.DaftarTindakLanjut("pkm-lain", "pos-1", *now, sudah)) != 0 {
		t.Error("daftar memuat catatan Puskesmas lain")
	}
	k := KunjunganRumah{MutasiID: "1f8fad5b-d9cb-469f-a165-70867728950e", Unit: "pkm-mantangai", Posyandu: "pos-1", PasienID: "P-A", Kode: TindakRujukKR, Hasil: "TIDAK_DITEMUI"}
	if baru1, err := s.SimpanKunjunganRumah(ctx, k, sudah, oleh); err != nil || !baru1 {
		t.Fatalf("kunjungan tidak ditemui: %v %v", baru1, err)
	}
	if baru2, err := s.SimpanKunjunganRumah(ctx, k, sudah, oleh); err != nil || baru2 {
		t.Errorf("kiriman ulang kunjungan rumah: %v %v", baru2, err)
	}
	if x := daftar()["P-A"]; x.Terakhir == nil || x.Terakhir.Hasil != "TIDAK_DITEMUI" {
		t.Errorf("tidak ditemui seharusnya tetap di daftar dengan catatan kunjungan: %+v", x)
	}
	k.MutasiID, k.Hasil = "2f8fad5b-d9cb-469f-a165-70867728950e", "DITEMUI"
	if _, err := s.SimpanKunjunganRumah(ctx, k, sudah, oleh); err != nil {
		t.Fatal(err)
	}
	if _, ada := daftar()["P-A"]; ada {
		t.Error("sasaran yang sudah ditemui seharusnya keluar dari daftar")
	}
	k.MutasiID, k.PasienID = "3f8fad5b-d9cb-469f-a165-70867728950e", "P-C"
	if _, err := s.SimpanKunjunganRumah(ctx, k, sudah, oleh); !errors.Is(err, ErrBukanDaftar) {
		t.Errorf("sasaran di luar daftar = %v", err)
	}
	k.PasienID, k.Kode, k.Hasil = "P-B", TindakAjakKR, "DIAGNOSIS"
	if _, err := s.SimpanKunjunganRumah(ctx, k, sudah, oleh); !errors.Is(err, ErrHasilKR) {
		t.Errorf("hasil di luar daftar = %v", err)
	}
}

func TestTemplatImporDanKunciTetap(t *testing.T) {
	m := master(t)
	b, err := m.BuatTemplat(Balita)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows, err := f.GetRows("Data")
	if err != nil || len(rows) != 1 {
		t.Fatalf("lembar Data = %v %v", rows, err)
	}
	semua, wajib := m.KolomTemplat(Balita)
	if strings.Join(rows[0], "|") != strings.Join(semua, "|") || len(wajib) != 3 || wajib[2] != "Berat badan (kg)" {
		t.Errorf("judul template = %v, wajib %v", rows[0], wajib)
	}
	a := MutasiImpor("pkm-mantangai", "P-0011", Balita, "2026-12-10")
	if !MutasiSah(a) || a != MutasiImpor("pkm-mantangai", "P-0011", Balita, "2026-12-10") || a == MutasiImpor("pkm-mantangai", "P-0011", Balita, "2026-12-11") {
		t.Errorf("kunci impor tidak tetap atau tidak sah: %s", a)
	}
	for _, s := range []string{"2026-12-10", "10/12/2026", "10-12-2026"} {
		if tg, ok := BacaTanggal(s); !ok || tg.Format("2006-01-02") != "2026-12-10" {
			t.Errorf("BacaTanggal(%q) = %v %v", s, tg, ok)
		}
	}
	if _, ok := BacaTanggal("12/14/2026"); ok {
		t.Error("format bulan/hari Amerika seharusnya ditolak")
	}
}

// Ambang Buku KIA 2024: tekanan darah ibu hamil 140/90, LiLA balita menurut umur (batas bawah, tepat, dan atas).
func TestAmbangBukuKIA(t *testing.T) {
	m := master(t)
	rujuk := func(kelompok string, bulan int, f map[string]string, nama string) bool {
		t.Helper()
		for _, x := range m.Nilai(kelompok, "P", bulan, f) {
			if strings.HasPrefix(x.Pemeriksaan, nama) {
				return x.Rujuk
			}
		}
		t.Fatalf("temuan %s tidak ada untuk %v", nama, f)
		return false
	}
	for _, c := range []struct {
		sis, dia string
		want     bool
	}{{"135", "85", false}, {"139", "89", false}, {"140", "80", true}, {"120", "90", true}} {
		if got := rujuk(Bumil, 300, map[string]string{"td_sis": c.sis, "td_dia": c.dia}, "Tekanan darah"); got != c.want {
			t.Errorf("TD ibu hamil %s/%s rujuk = %v, want %v", c.sis, c.dia, got, c.want)
		}
	}
	for _, c := range []struct {
		bulan int
		lila  string
		want  bool
	}{{4, "10,9", true}, {4, "11", false}, {8, "11,4", true}, {8, "12,4", true}, {8, "12,5", false}, {59, "13", false}} {
		if got := rujuk(Balita, c.bulan, map[string]string{"lila": c.lila}, "Lingkar lengan"); got != c.want {
			t.Errorf("LiLA %s cm umur %d bulan rujuk = %v, want %v", c.lila, c.bulan, got, c.want)
		}
	}
}

// Naik (N) / Tidak naik (T) menurut KBM KMS Buku KIA 2024, dibanding penimbangan bulan lalu.
func TestNaikTidakNaikKBM(t *testing.T) {
	s, _, _ := baru(t)
	ctx := context.Background()
	n := 0
	timbang := func(waktu time.Time, bb string, bulan int) Temuan {
		t.Helper()
		c := Catatan{MutasiID: mutasi(n), Unit: "pkm-mantangai", Posyandu: "pos-1", PasienID: "P-NT", Kelompok: Balita, Waktu: waktu, Isian: map[string]string{"bb": bb}}
		n++
		x, _, err := s.Simpan(ctx, c, "L", bulan, oleh)
		if err != nil {
			t.Fatal(err)
		}
		for _, tm := range x.Temuan {
			if tm.Pemeriksaan == PemeriksaanNT {
				return tm
			}
		}
		t.Fatalf("tanpa penilaian N/T: %+v", x.Temuan)
		return Temuan{}
	}
	tgl := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 2, 0, 0, 0, time.UTC) }
	if x := timbang(tgl(2026, 9, 14), "7,7", 5); !strings.Contains(x.Hasil, "penimbangan pertama") || x.Rujuk {
		t.Errorf("penimbangan pertama = %+v", x)
	}
	if x := timbang(tgl(2026, 10, 14), "8,0", 6); x.Hasil != HasilTidakNaik || !x.Rujuk || x.Nilai != "+300 g (KBM 400 g)" {
		t.Errorf("naik 300 g pada umur 6 bulan (KBM 400) = %+v", x)
	}
	if x := timbang(tgl(2026, 11, 14), "8,4", 7); x.Hasil != HasilNaik || x.Rujuk {
		t.Errorf("naik 400 g pada umur 7 bulan (KBM 400, tepat) = %+v", x)
	}
	if x := timbang(tgl(2027, 1, 14), "8,9", 9); !strings.Contains(x.Hasil, "bulan lalu tidak ditimbang") {
		t.Errorf("Desember tidak ditimbang = %+v", x)
	}
	r := s.Rekap("pkm-mantangai", tgl(2026, 9, 1), tgl(2027, 2, 1))
	if x := r["pos-1"]; x == nil || x.Naik != 1 || x.TidakNaik != 1 {
		t.Errorf("rekap N/T = %+v", x)
	}
	if k, ok := s.M.KBMUntuk(0); ok {
		t.Errorf("umur 0 bulan seharusnya tanpa KBM, dapat %d", k)
	}
	if k, _ := s.M.KBMUntuk(30); k != 200 {
		t.Errorf("KBM umur 30 bulan = %d, want 200", k)
	}
}

func TestNilaiLansiaLengkap(t *testing.T) {
	m := master(t)
	cari := func(ts []Temuan, nama string) (Temuan, bool) {
		for _, x := range ts {
			if x.Pemeriksaan == nama {
				return x, true
			}
		}
		return Temuan{}, false
	}
	dasar := map[string]string{"bb": "55", "lila": "24", "lb": "35", "gds": "110", "kol": "180", "skilas_kognitif": "Tidak terganggu", "skilas_depresi": "Tidak terganggu", "aks_skor": "20"}
	_, errs := m.Validasi(Lansia, "L", dasar)
	if len(errs) != 0 {
		t.Fatalf("isian lansia yang wajar ditolak: %v", errs)
	}
	ts := m.Nilai(Lansia, "L", 800, dasar)
	for _, nama := range []string{"Lingkar lengan atas (LILA)", "Lingkar betis", "Gula darah sewaktu", "Kolesterol total", "Skrining lansia sederhana (SKILAS)", "Kemandirian (AKS)"} {
		x, ok := cari(ts, nama)
		if !ok || x.Rujuk {
			t.Errorf("%s: ada=%v rujuk=%v, want normal", nama, ok, x.Rujuk)
		}
	}
	buruk := map[string]string{"lila": "22,9", "lb": "33", "gds": "210", "kol": "200", "skilas_pendengaran": "Tidak dapat diperiksa", "aks_skor": "11"}
	ts = m.Nilai(Lansia, "L", 800, buruk)
	for _, nama := range []string{"Lingkar lengan atas (LILA)", "Lingkar betis", "Gula darah sewaktu", "Kolesterol total", "Skrining lansia sederhana (SKILAS)", "Kemandirian (AKS)"} {
		x, ok := cari(ts, nama)
		if !ok || !x.Rujuk || x.Hasil != HasilRujuk {
			t.Errorf("%s: ada=%v rujuk=%v, want perlu dirujuk", nama, ok, x.Rujuk)
		}
	}
	// Lingkar betis memakai batas menurut jenis kelamin: 33 cm normal untuk perempuan, dirujuk untuk laki-laki.
	if x, _ := cari(m.Nilai(Lansia, "P", 800, map[string]string{"lb": "33"}), "Lingkar betis"); x.Rujuk {
		t.Error("lingkar betis 33 cm perempuan harus normal")
	}
	if _, errs := m.Validasi(Lansia, "L", map[string]string{"skilas_kognitif": "mungkin"}); errs["skilas_kognitif"] == "" {
		t.Error("pilihan SKILAS di luar daftar harus ditolak")
	}
	if _, errs := m.Validasi(Lansia, "L", map[string]string{"aks_skor": "21"}); errs["aks_skor"] == "" {
		t.Error("skor AKS di atas 20 harus ditolak")
	}
}
