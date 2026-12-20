package ranap_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func master(t *testing.T) *ranap.Master {
	t.Helper()
	m, err := ranap.MuatMaster(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("MuatMaster: %v", err)
	}
	return m
}

// TestSkorPenilaian: skor dan kategori Morse, VIP, dan Norton pada batas rentang (PRD 4.C, koreksi formulir contoh).
func TestSkorPenilaian(t *testing.T) {
	sk := master(t).Skala
	morse := func(riwayat, dxSek, alat, iv, jalan, mental int) map[string]int {
		return map[string]int{"riwayat_jatuh": riwayat, "diagnosis_sekunder": dxSek, "alat_bantu": alat, "terapi_iv": iv, "cara_berjalan": jalan, "status_mental": mental}
	}
	for _, c := range []struct {
		nama     string
		instr    string
		jawab    map[string]int
		total    int
		kategori string
		alert    bool
	}{
		{"morse nol", "morse", morse(1, 1, 1, 1, 1, 1), 0, "Tidak berisiko", false},
		{"morse 20", "morse", morse(1, 1, 1, 2, 1, 1), 20, "Tidak berisiko", false},
		{"morse 25", "morse", morse(2, 1, 1, 1, 1, 1), 25, "Risiko rendah", false},
		{"morse 40", "morse", morse(2, 2, 1, 1, 1, 1), 40, "Risiko rendah", false},
		{"morse 45", "morse", morse(2, 1, 1, 2, 1, 1), 45, "Risiko tinggi", true},
		{"morse maks", "morse", morse(2, 2, 3, 2, 3, 2), 125, "Risiko tinggi", true},
		{"vip 0", "vip", map[string]int{"vip": 1}, 0, "Tidak ada tanda phlebitis", false},
		{"vip 4", "vip", map[string]int{"vip": 5}, 4, "Awal tromboflebitis", true},
		{"vip 5", "vip", map[string]int{"vip": 6}, 5, "Stadium lanjut tromboflebitis", true},
		{"norton 20", "norton", map[string]int{"kondisi_fisik": 1, "kesadaran": 1, "aktivitas": 1, "mobilitas": 1, "inkontinensia": 1}, 20, "Tidak berisiko", false},
		{"norton 15", "norton", map[string]int{"kondisi_fisik": 2, "kesadaran": 2, "aktivitas": 2, "mobilitas": 2, "inkontinensia": 2}, 15, "Tidak berisiko", false},
		{"norton 14", "norton", map[string]int{"kondisi_fisik": 3, "kesadaran": 2, "aktivitas": 2, "mobilitas": 2, "inkontinensia": 2}, 14, "Berisiko dekubitus", true},
		{"nyeri 7", "nyeri", map[string]int{"skala": 8}, 7, "Nyeri berat", true},
		{"katz A", "katz", map[string]int{"grade": 1}, 0, "Mandiri (A)", false},
		{"katz G", "katz", map[string]int{"grade": 7}, 6, "Ketergantungan total (G)", true},
	} {
		p, err := sk.Nilai(c.instr, c.jawab)
		if err != nil {
			t.Errorf("%s: %v", c.nama, err)
			continue
		}
		if p.Total != c.total || p.Kategori != c.kategori || p.Alert != c.alert {
			t.Errorf("%s: total %d kategori %q alert %v; want %d %q %v", c.nama, p.Total, p.Kategori, p.Alert, c.total, c.kategori, c.alert)
		}
	}
	if _, err := sk.Nilai("morse", map[string]int{"riwayat_jatuh": 1}); !errors.Is(err, ranap.ErrJawaban) {
		t.Errorf("jawaban tidak lengkap harus ditolak, dapat %v", err)
	}
	if _, err := sk.Nilai("vip", map[string]int{"vip": 7}); !errors.Is(err, ranap.ErrJawaban) {
		t.Errorf("pilihan di luar daftar harus ditolak, dapat %v", err)
	}
}

// TestEWS: zona dari skor total dan dari satu parameter tertinggi (legenda RM 8); alert mulai skor 3 (PRD 4.C).
func TestEWS(t *testing.T) {
	sk := master(t).Skala
	for _, c := range []struct {
		rr, sis, nadi, kes int
		total              int
		zona               string
		alert              bool
	}{
		{16, 120, 80, 1, 0, "Putih", false},
		{22, 120, 80, 1, 1, "Hijau", false},
		{22, 105, 105, 1, 3, "Hijau", true},
		{22, 95, 105, 1, 4, "Kuning", true},
		{16, 120, 135, 1, 3, "Oranye", true}, // satu parameter skor 3
		{16, 120, 80, 5, 4, "Merah", true},   // tidak berespons: skor 4
		{32, 85, 55, 1, 9, "Merah", true},
		{4, 120, 80, 1, 4, "Merah", true},
	} {
		e, err := sk.HitungEWS(c.rr, c.sis, c.nadi, c.kes)
		if err != nil {
			t.Errorf("%+v: %v", c, err)
			continue
		}
		if e.Total != c.total || e.Zona != c.zona || e.Alert != c.alert || e.Tindakan == "" && c.zona != "Putih" {
			t.Errorf("RR %d sis %d nadi %d kes %d: total %d zona %q alert %v; want %d %q %v", c.rr, c.sis, c.nadi, c.kes, e.Total, e.Zona, e.Alert, c.total, c.zona, c.alert)
		}
	}
	if _, err := sk.HitungEWS(16, 120, 80, 0); err == nil {
		t.Error("kesadaran kosong harus ditolak")
	}
}

// TestAlurRawatInap: kunjungan dengan SPR diterima, observasi menghitung EWS, MAR REJECT mencatat pernyataan,
// instruksi lisan diverifikasi, pulang APS wajib pernyataan, lalu catatan terkunci.
func TestAlurRawatInap(t *testing.T) {
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	rj := rajal.NewStore(lk, cat)
	s := ranap.NewStore(rj, master(t))
	ctx := context.Background()
	oleh := audit.Sebagai("perawat")
	u := lk.UnitByID("pkm-mantangai")
	k, err := lk.DaftarKunjungan(u, "P-0008", "UGD", "dr. Jaga Contoh", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Masuk(ctx, u, k.ID, "U-1", "dr. Jaga Contoh", "Dehidrasi", false, "Ns. Uji", oleh); !errors.Is(err, ranap.ErrBukanSPR) {
		t.Fatalf("tanpa SPR harus ditolak, dapat %v", err)
	}
	if err := rj.TambahDx(k.ID, "A09", "", oleh); err != nil {
		t.Fatal(err)
	}
	if err := rj.Simpan(k.ID, "akhir", map[string]string{"rtl": ranap.RTLRawatInap}, nil, oleh); err != nil {
		t.Fatal(err)
	}
	if c := s.Calon(u); len(c) != 1 || c[0].K.ID != k.ID {
		t.Fatalf("calon = %d, want 1", len(c))
	}
	if _, err := s.Masuk(ctx, lk.UnitByID("pkm-barimba"), k.ID, "U-1", "dr. A", "x", false, "Ns. Uji", oleh); err == nil {
		t.Error("unit lain tidak boleh menerima")
	}
	r, err := s.Masuk(ctx, u, k.ID, "U-1", "dr. Jaga Contoh", "Dehidrasi sedang", false, "Ns. Uji", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Masuk(ctx, u, k.ID, "U-2", "dr. Jaga Contoh", "x", false, "Ns. Uji", oleh); !errors.Is(err, ranap.ErrSudahMasuk) {
		t.Errorf("masuk ganda = %v", err)
	}
	if err := s.SimpanCatatan(ctx, r.ID, u.ID, map[string][]string{"cara": {"Spontan"}}, oleh); !errors.Is(err, ranap.ErrBukanKebidanan) {
		t.Errorf("catatan persalinan pada pasien non-kebidanan = %v", err)
	}
	if len(s.Calon(u)) != 0 || s.BedTerisi(u.ID)["U-1"] != r.ID {
		t.Error("pasien diterima harus keluar dari calon dan mengisi U-1")
	}
	o, err := s.Observasi(ctx, r.ID, u.ID, ranap.IsianObservasi{RR: "32", SpO2: "92", O2: "UDARA", Sistolik: "85", Diastolik: "60", Nadi: "125", Suhu: "38,5", Kesadaran: "1", Nyeri: "3"}, "Ns. Uji", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if o.EWS.Total != 8 || o.EWS.Zona != "Merah" || o.Suhu != 385 {
		t.Errorf("EWS = %+v suhu %d", o.EWS, o.Suhu)
	}
	if _, err := s.Observasi(ctx, r.ID, u.ID, ranap.IsianObservasi{RR: "abc", O2: "UDARA"}, "Ns. Uji", oleh); !errors.Is(err, ranap.ErrTTV) {
		t.Errorf("TTV tidak sah = %v", err)
	}
	if err := s.TambahObat(ctx, r.ID, u.ID, ranap.Obat{Nama: "Parasetamol", Dosis: "500 mg", Rute: "oral", Frekuensi: "3x sehari"}, oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.CatatMAR(ctx, r.ID, u.ID, 0, "REJECT", "mual", "Ns. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.TambahCPPT(ctx, r.ID, u.ID, ranap.CPPT{Profesi: "PERAWAT", S: "Lemas", Instruksi: "Infus RL 20 tpm", Jenis: "PO", Pemberi: "dr. Jaga Contoh"}, oleh); err != nil {
		t.Fatal(err)
	}
	x, _ := s.Get(r.ID)
	if !x.AdaPernyataan("TOLAK_OBAT") || x.InstruksiTertunda() != 1 {
		t.Errorf("pernyataan tolak obat %v, instruksi tertunda %d", x.AdaPernyataan("TOLAK_OBAT"), x.InstruksiTertunda())
	}
	if err := s.Verifikasi(ctx, r.ID, u.ID, 0, ranap.TTD{Nama: "dr. Jaga Contoh", Peran: "dokter", Metode: "PIN"}, oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.Verifikasi(ctx, r.ID, u.ID, 0, ranap.TTD{Nama: "dr. Jaga Contoh"}, oleh); !errors.Is(err, ranap.ErrSudahVerif) {
		t.Errorf("verifikasi ganda = %v", err)
	}
	if _, err := s.Nilai(ctx, r.ID, u.ID, "vip", map[string]int{"vip": 3}, "Ns. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	pulang := ranap.IsianPulang{Cara: "APS", Kondisi: "Sadar, lemas", Resume: "Dirawat 1 hari", DxKode: []string{"A09"}}
	if err := s.Pulangkan(ctx, r.ID, u.ID, pulang, "dr. Jaga Contoh", nil, oleh); !errors.Is(err, ranap.ErrPerluAPS) {
		t.Errorf("APS tanpa pernyataan = %v", err)
	}
	if err := s.Nyatakan(ctx, r.ID, u.ID, "APS", "Keluarga meminta pulang; risiko dijelaskan", "Ibu pasien", "ORANGTUA", "Ns. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.Pulangkan(ctx, r.ID, u.ID, ranap.IsianPulang{Cara: "APS", Kondisi: "x", Resume: "y", DxKode: []string{"ZZZ"}}, "dr.", nil, oleh); !errors.Is(err, ranap.ErrDxPulang) {
		t.Errorf("dx tidak dikenal = %v", err)
	}
	ttd := &ranap.TTD{Nama: "dr. Jaga Contoh", Peran: "dokter", Metode: "PIN"}
	if err := s.Pulangkan(ctx, r.ID, u.ID, pulang, "dr. Jaga Contoh", ttd, oleh); err != nil {
		t.Fatal(err)
	}
	x, _ = s.Get(r.ID)
	if x.Status() != ranap.StatusPulang || !x.SidikSah() || x.HariRawat(lk.Now().Add(72*time.Hour)) != 1 {
		t.Errorf("status %s sidik %v hari %d", x.Status(), x.SidikSah(), x.HariRawat(lk.Now()))
	}
	if err := s.TambahObat(ctx, r.ID, u.ID, ranap.Obat{Nama: "a", Dosis: "b", Rute: "c", Frekuensi: "d"}, oleh); !errors.Is(err, ranap.ErrTerkunci) {
		t.Errorf("setelah pulang harus terkunci, dapat %v", err)
	}
	if len(s.Periode(u.ID, lk.Now().AddDate(0, 0, -1), lk.Now().AddDate(0, 0, 1))) != 1 {
		t.Error("periode harus memuat pasien pulang")
	}
}

// TestTriaseUGD: triase hanya untuk kunjungan UGD unit; kategori wajib; antrean mengurutkan merah, belum ditriase,
// lalu hijau; triase ulang menambah riwayat dan terkunci setelah pemeriksaan selesai.
func TestTriaseUGD(t *testing.T) {
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	rj := rajal.NewStore(lk, cat)
	s := ranap.NewStore(rj, master(t))
	ctx := context.Background()
	oleh := audit.Sebagai("perawat")
	u := lk.UnitByID("pkm-mantangai")
	daftar := func(pid string) string {
		t.Helper()
		k, err := lk.DaftarKunjungan(u, pid, "UGD", "dr. Jaga Contoh", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
		if err != nil {
			t.Fatal(err)
		}
		return k.ID
	}
	v1, v2, v3 := daftar("P-0005"), daftar("P-0006"), daftar("P-0007")
	if err := s.SimpanTriase(ctx, u, v1, ranap.Triase{Keluhan: "Demam"}, oleh); !errors.Is(err, ranap.ErrKategoriTriase) {
		t.Errorf("tanpa kategori = %v", err)
	}
	if err := s.SimpanTriase(ctx, u, v1, ranap.Triase{Keluhan: "Demam", Kategori: "HIJAU", Transportasi: "KLOTOK"}, oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.SimpanTriase(ctx, u, v2, ranap.Triase{Keluhan: "Sesak", Kategori: "MERAH", B: "RR > 32 x/menit"}, oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.SimpanTriase(ctx, u, v2, ranap.Triase{Kategori: "UNGU", Keluhan: "x"}, oleh); !errors.Is(err, ranap.ErrKategoriTriase) {
		t.Errorf("kategori tidak dikenal = %v", err)
	}
	if err := s.SimpanTriase(ctx, lk.UnitByID("pkm-barimba"), v1, ranap.Triase{Keluhan: "x", Kategori: "HIJAU"}, oleh); err == nil {
		t.Error("unit lain tidak boleh mentriase")
	}
	a := s.AntreanUGD(u)
	var urut []string
	for _, x := range a {
		if x.B.K.ID == v1 || x.B.K.ID == v2 || x.B.K.ID == v3 {
			urut = append(urut, x.B.K.ID)
		}
	}
	if len(urut) != 3 || urut[0] != v2 || urut[1] != v3 || urut[2] != v1 {
		t.Errorf("urutan antrean = %v, want merah %s, belum %s, hijau %s", urut, v2, v3, v1)
	}
	if err := s.SimpanTriase(ctx, u, v1, ranap.Triase{Keluhan: "Demam tinggi", Kategori: "KUNING"}, oleh); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.CatatanTriase(v1); len(c.Riwayat) != 2 || c.Terakhir().Kategori != "KUNING" {
		t.Errorf("triase ulang = %+v", c)
	}
	if err := lk.UbahStatus(v1, "DIPERIKSA", oleh); err != nil {
		t.Fatal(err)
	}
	if err := rj.Selesai(v1, nil, oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.SimpanTriase(ctx, u, v1, ranap.Triase{Keluhan: "x", Kategori: "HIJAU"}, oleh); !errors.Is(err, ranap.ErrUGDSelesai) {
		t.Errorf("triase setelah selesai = %v", err)
	}
}

func rawatKebidanan(t *testing.T) (*ranap.Store, *loket.Store, loket.Unit, ranap.Rawat) {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	rj := rajal.NewStore(lk, cat)
	s := ranap.NewStore(rj, master(t))
	oleh := audit.Sebagai("bidan")
	u := lk.UnitByID("pkm-mantangai")
	k, err := lk.DaftarKunjungan(u, "P-0005", "UGD", "Bd. Jaga Contoh", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if err := rj.Simpan(k.ID, "akhir", map[string]string{"rtl": ranap.RTLRawatInap}, nil, oleh); err != nil {
		t.Fatal(err)
	}
	r, err := s.Masuk(context.Background(), u, k.ID, "B-1", "Bd. Jaga Contoh", "Inpartu kala I", true, "Bd. Uji", oleh)
	if err != nil {
		t.Fatal(err)
	}
	return s, lk, u, r
}

// TestPartograf: grafik mulai dari temuan pertama fase aktif; melewati garis waspada dan bertindak terdeteksi; DJJ di
// luar 110–160 dihitung; input tidak sah ditolak; pasien non-kebidanan ditolak.
func TestPartograf(t *testing.T) {
	s, lk, u, r := rawatKebidanan(t)
	ctx, oleh := context.Background(), audit.Sebagai("bidan")
	t0 := lk.Now().Add(-9 * time.Hour)
	w := func(jam int) string {
		return t0.Add(time.Duration(jam) * time.Hour).In(loket.WIB).Format(ranap.FormatWaktu)
	}
	add := func(jam int, djj, buka string) error {
		return s.TambahPartograf(ctx, r.ID, u.ID, ranap.IsianPartograf{Waktu: w(jam), DJJ: djj, Pembukaan: buka, Ketuban: "J", Kontraksi: "3", Durasi: "20-40"}, "Bd. Uji", oleh)
	}
	if err := s.TambahPartograf(ctx, r.ID, u.ID, ranap.IsianPartograf{Waktu: w(0)}, "Bd. Uji", oleh); !errors.Is(err, ranap.ErrKosong) {
		t.Errorf("titik kosong = %v", err)
	}
	if err := add(0, "300", "4"); !errors.Is(err, ranap.ErrTTV) {
		t.Errorf("DJJ tidak sah = %v", err)
	}
	if err := add(0, "140", "4"); err != nil {
		t.Fatal(err)
	}
	x, _ := s.Get(r.ID)
	if g := s.M.GrafikPartograf(x.Persalinan); !g.Ada || g.Lewat != "" {
		t.Errorf("titik awal pembukaan 4: ada %v lewat %q", g.Ada, g.Lewat)
	}
	if err := add(3, "170", "5"); err != nil {
		t.Fatal(err)
	}
	x, _ = s.Get(r.ID)
	if g := s.M.GrafikPartograf(x.Persalinan); g.Lewat != "WASPADA" || g.DJJLuar != 1 {
		t.Errorf("pembukaan 5 pada jam ke-3: lewat %q DJJ luar %d, want WASPADA 1", g.Lewat, g.DJJLuar)
	}
	if err := add(7, "130", "6"); err != nil {
		t.Fatal(err)
	}
	x, _ = s.Get(r.ID)
	if g := s.M.GrafikPartograf(x.Persalinan); g.Lewat != "BERTINDAK" || len(g.Buka) != 3 || g.BukaGaris == "" {
		t.Errorf("pembukaan 6 pada jam ke-7: lewat %q titik %d", g.Lewat, len(g.Buka))
	}
	if err := s.TambahKalaIV(ctx, r.ID, u.ID, ranap.IsianKalaIV{JamKe: "3", Sistolik: "110"}, "Bd. Uji", oleh); !errors.Is(err, ranap.ErrWajib) {
		t.Errorf("jam ke 3 = %v", err)
	}
	if err := s.TambahKalaIV(ctx, r.ID, u.ID, ranap.IsianKalaIV{JamKe: "1", Sistolik: "110", Diastolik: "70", Nadi: "80", Suhu: "36,8", Kontraksi: "BAIK", KandungKemih: "KOSONG", Perdarahan: "50"}, "Bd. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.SimpanCatatan(ctx, r.ID, u.ID, map[string][]string{"cara": {"Spontan"}, "episiotomi": {"Ya"}, "pendamping": {"Suami", "Keluarga"}}, oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.SimpanCatatan(ctx, r.ID, u.ID, map[string][]string{"episiotomi": {"Mungkin"}}, oleh); !errors.Is(err, ranap.ErrPilihan) {
		t.Errorf("pilihan tidak dikenal = %v", err)
	}
	x, _ = s.Get(r.ID)
	if x.Persalinan.Isian["pendamping"] != "Suami; Keluarga" || x.Persalinan.Isian["episiotomi"] != "Ya" {
		t.Errorf("catatan = %v", x.Persalinan.Isian)
	}

	if err := s.TambahNifas(ctx, r.ID, u.ID, ranap.IsianNifas{Ke: "KF9"}, "Bd. Uji", oleh); !errors.Is(err, ranap.ErrPilihan) {
		t.Errorf("KF tidak dikenal = %v", err)
	}
	if err := s.TambahNifas(ctx, r.ID, u.ID, ranap.IsianNifas{Ke: "KF1", Sistolik: "110", Diastolik: "70", Lokhia: "RUBRA", Layanan: []string{"ttv", "vitamin_a"}}, "Bd. Uji", oleh); err != nil {
		t.Fatal(err)
	}
}

// TestBayiSKLSHK: bayi lahir hidup didaftarkan sebagai pasien; APGAR dihitung; Keterangan Lahir wajib data lengkap,
// terbit sekali dan mengunci isiannya; SHK mencatat umur bayi dan peringatan di luar 48–72 jam; bayi lahir mati tidak
// memiliki Keterangan Lahir atau SHK; kelengkapan berkas mengikuti isian.
func TestBayiSKLSHK(t *testing.T) {
	s, lk, u, r := rawatKebidanan(t)
	ctx, oleh := context.Background(), audit.Sebagai("bidan")
	lahir := lk.Now().Add(-3 * time.Hour).In(loket.WIB)
	in := ranap.IsianBayi{Lahir: lahir.Format(ranap.FormatWaktu), JK: "P", Jenis: "TUNGGAL", AnakKe: "2", Gestasi: "38", BB: "2300", PB: "47", LK: "33", Keadaan: "HIDUP"}
	if err := s.TambahBayi(ctx, r.ID, u.ID, ranap.IsianBayi{JK: "P"}, "Bd. Uji", oleh); !errors.Is(err, ranap.ErrBayi) {
		t.Errorf("bayi tanpa data = %v", err)
	}
	if err := s.TambahBayi(ctx, r.ID, u.ID, in, "Bd. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	x, _ := s.Get(r.ID)
	b := x.Persalinan.Bayi[0]
	if b.PasienID == "" || b.Urut != 1 || !b.Hidup() {
		t.Fatalf("bayi = %+v", b)
	}
	if pb, ok := lk.PasienByID(b.PasienID); !ok || !strings.HasPrefix(pb.Nama, "By. Ny. ") || pb.JK != "P" {
		t.Errorf("pasien bayi = %+v", pb)
	}
	if w := s.M.PeringatanBayi(b, lk.Now()); len(w) != 1 || !strings.Contains(w[0], "BBLR") {
		t.Errorf("peringatan awal = %v", w)
	}
	if err := s.NilaiApgar(ctx, r.ID, u.ID, 0, "1", map[string]int{"appearance": 2, "pulse": 3, "grimace": 2, "activity": 2, "respiration": 2}, oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.NilaiApgar(ctx, r.ID, u.ID, 0, "7", map[string]int{}, oleh); !errors.Is(err, ranap.ErrPilihan) {
		t.Errorf("menit tidak dikenal = %v", err)
	}
	if err := s.NilaiApgar(ctx, r.ID, u.ID, 0, "5", map[string]int{"appearance": 1}, oleh); !errors.Is(err, ranap.ErrJawaban) {
		t.Errorf("APGAR tidak lengkap = %v", err)
	}
	x, _ = s.Get(r.ID)
	if a := x.Persalinan.Bayi[0].NilaiApgar("1"); a == nil || a.Total != 6 || a.Kategori != "Asfiksia sedang" || !a.Alert {
		t.Errorf("APGAR 1 menit = %+v", a)
	}
	if err := s.TerbitkanSKL(ctx, r.ID, u.ID, 0, nil, oleh); !errors.Is(err, ranap.ErrSKLData) {
		t.Errorf("SKL tanpa nama ayah = %v", err)
	}
	if err := s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"nama_ayah": {"Budi Contoh"}, "nama_bayi": {"Aisyah"}, "hb0": {"Diberikan"}, "tindakan_normal": {"Mengeringkan", "Menghangatkan"}}, oleh); err != nil {
		t.Fatal(err)
	}
	ttd := &ranap.TTD{Nama: "Bd. Uji", Peran: "bidan", Metode: "PIN"}
	if err := s.TerbitkanSKL(ctx, r.ID, u.ID, 0, ttd, oleh); err != nil {
		t.Fatal(err)
	}
	x, _ = s.Get(r.ID)
	skl := x.Persalinan.Bayi[0].SKL
	if skl == nil || !strings.HasPrefix(skl.No, "SKL/") || skl.TTD == nil || skl.TTD.Sidik == "" {
		t.Fatalf("SKL = %+v", skl)
	}
	if err := s.TerbitkanSKL(ctx, r.ID, u.ID, 0, ttd, oleh); !errors.Is(err, ranap.ErrSKLTerbit) {
		t.Errorf("SKL ganda = %v", err)
	}
	if err := s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"nama_ayah": {"Orang Lain"}}, oleh); !errors.Is(err, ranap.ErrSKLTerbit) {
		t.Errorf("ubah data SKL setelah terbit = %v", err)
	}
	if err := s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"hb0_batch": {"HB0-123"}}, oleh); err != nil {
		t.Errorf("isian di luar SKL harus tetap dapat diubah: %v", err)
	}
	if err := s.SimpanSHK(ctx, r.ID, u.ID, 0, ranap.IsianSHK{Diambil: lahir.Add(time.Hour).Format(ranap.FormatWaktu), Status: "DIAMBIL", Pendukung: map[string]string{"transfusi": "Tidak"}}, "Bd. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.SimpanSHK(ctx, r.ID, u.ID, 0, ranap.IsianSHK{Diambil: lahir.Add(-time.Hour).Format(ranap.FormatWaktu), Status: "DIAMBIL"}, "Bd. Uji", oleh); !errors.Is(err, ranap.ErrSHKWaktu) {
		t.Errorf("SHK sebelum lahir = %v", err)
	}
	if err := s.SimpanSHK(ctx, r.ID, u.ID, 0, ranap.IsianSHK{Diambil: lahir.Add(time.Hour).Format(ranap.FormatWaktu), Status: "BASI"}, "Bd. Uji", oleh); !errors.Is(err, ranap.ErrPilihan) {
		t.Errorf("status SHK tidak dikenal = %v", err)
	}
	x, _ = s.Get(r.ID)
	b = x.Persalinan.Bayi[0]
	if b.SHK == nil || b.SHK.UmurJam != 1 || b.SHK.Urutan != 1 {
		t.Fatalf("SHK = %+v", b.SHK)
	}
	ada := false
	for _, w := range s.M.PeringatanBayi(b, lk.Now()) {
		ada = ada || strings.Contains(w, "di luar anjuran 48–72 jam")
	}
	if !ada {
		t.Errorf("SHK umur 1 jam harus diberi peringatan: %v", s.M.PeringatanBayi(b, lk.Now()))
	}
	klaim := map[string]bool{}
	for _, k := range s.KelengkapanKlaim(x) {
		klaim[k.Nama] = k.Ok
	}
	if !klaim["Bukti pengambilan sampel SHK bayi 1"] || !klaim["Keterangan Lahir bayi 1"] || klaim["Partograf fase aktif"] || klaim["Resume pulang ditandatangani"] {
		t.Errorf("kelengkapan = %v", klaim)
	}
	mati := in
	mati.Keadaan = "MATI"
	if err := s.TambahBayi(ctx, r.ID, u.ID, mati, "Bd. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.TerbitkanSKL(ctx, r.ID, u.ID, 1, ttd, oleh); !errors.Is(err, ranap.ErrBayiMati) {
		t.Errorf("SKL bayi lahir mati = %v", err)
	}
	if err := s.SimpanSHK(ctx, r.ID, u.ID, 1, ranap.IsianSHK{Status: "DIAMBIL"}, "Bd. Uji", oleh); !errors.Is(err, ranap.ErrBayiMati) {
		t.Errorf("SHK bayi lahir mati = %v", err)
	}
	x, _ = s.Get(r.ID)
	if x.Persalinan.Bayi[1].PasienID != "" {
		t.Error("bayi lahir mati tidak didaftarkan sebagai pasien")
	}
}

// TestKlaimRITP: klaim hanya dapat disusun setelah pulang; daftar periksa dihitung dari data; nilai klaim tidak
// ditebak; berkas hanya dapat ditandai siap bila lengkap, lalu terkunci; rincian pembanding memakai tarif Perda.
func TestKlaimRITP(t *testing.T) {
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	rj := rajal.NewStore(lk, cat)
	s := ranap.NewStore(rj, master(t))
	ctx, oleh := context.Background(), audit.Sebagai("perawat")
	u := lk.UnitByID("pkm-mantangai")
	k, err := lk.DaftarKunjungan(u, "P-0001", "UGD", "dr. Jaga Contoh", "BPJS", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if err := rj.TambahDx(k.ID, "A09", "", oleh); err != nil {
		t.Fatal(err)
	}
	if err := rj.Simpan(k.ID, "akhir", map[string]string{"rtl": ranap.RTLRawatInap}, nil, oleh); err != nil {
		t.Fatal(err)
	}
	r, err := s.Masuk(ctx, u, k.ID, "U-2", "dr. Jaga Contoh", "Dehidrasi", false, "Ns. Uji", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SimpanKlaim(ctx, r.ID, u.ID, ranap.IsianKlaim{NoSEP: "X"}, "Ns. Uji", oleh); !errors.Is(err, ranap.ErrKlaimBelumPulang) {
		t.Errorf("klaim sebelum pulang = %v", err)
	}
	if err := s.Setujui(ctx, r.ID, u.ID, "Ibu Pasien", "ORANGTUA", []string{"P1", "P2", "P3"}, true, "Ns. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.SimpanAsesmen(ctx, r.ID, u.ID, map[string]string{"keluhan_utama": "Diare"}, "Ns. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Observasi(ctx, r.ID, u.ID, ranap.IsianObservasi{RR: "20", SpO2: "98", O2: "UDARA", Sistolik: "120", Diastolik: "80", Nadi: "80", Suhu: "36,8", Kesadaran: "1", Nyeri: "0"}, "Ns. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.TambahCPPT(ctx, r.ID, u.ID, ranap.CPPT{Profesi: "PERAWAT", S: "Membaik"}, oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.TambahObat(ctx, r.ID, u.ID, ranap.Obat{Nama: "Oralit", Dosis: "200 ml", Rute: "oral", Frekuensi: "3x"}, oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.Pulangkan(ctx, r.ID, u.ID, ranap.IsianPulang{Cara: "SEMBUH", Kondisi: "Baik", Resume: "Membaik", DxKode: []string{"A09"}}, "dr. Jaga Contoh",
		&ranap.TTD{Nama: "dr. Jaga Contoh", Peran: "dokter", Metode: "PIN"}, oleh); err != nil {
		t.Fatal(err)
	}
	x, _ := s.Get(r.ID)
	if ranap.JenisKlaim(x) != ranap.KlaimRITP {
		t.Errorf("jenis klaim = %s", ranap.JenisKlaim(x))
	}
	if err := s.TandaiSiapKlaim(ctx, r.ID, u.ID, nil, "Ns. Uji", oleh); !errors.Is(err, ranap.ErrKlaimBelumLengkap) {
		t.Errorf("tandai siap tanpa berkas = %v", err)
	}
	if err := s.SimpanKlaim(ctx, r.ID, u.ID, ranap.IsianKlaim{NoSEP: "0123R0010126V000001", Nilai: "abc"}, "Ns. Uji", oleh); !errors.Is(err, ranap.ErrKlaimNilai) {
		t.Errorf("nilai tidak sah = %v", err)
	}
	if err := s.SimpanKlaim(ctx, r.ID, u.ID, ranap.IsianKlaim{Kode: []string{"Z.9"}, Qty: []string{"1"}}, "Ns. Uji", oleh); !errors.Is(err, ranap.ErrKlaimTarif) {
		t.Errorf("tarif tidak dikenal = %v", err)
	}
	in := ranap.IsianKlaim{NoSEP: "0123R0010126V000001", Nilai: "1.250.000", Berkas: []string{"sep", "kartu", "lab", "kuitansi"}, Kode: []string{"E.1", "E.2"}, Qty: []string{"1", "2"}}
	if err := s.SimpanKlaim(ctx, r.ID, u.ID, in, "Ns. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	kl := s.KlaimDari(r.ID)
	b := s.DaftarBerkas(x, kl)
	if ranap.Lengkap(b, kl) {
		t.Error("SPTJM belum dicentang: klaim tidak boleh lengkap")
	}
	if kl.NilaiKlaim != 1250000 || ranap.Meterai(kl.NilaiKlaim) {
		t.Errorf("nilai klaim = %d", kl.NilaiKlaim)
	}
	if !ranap.Meterai(5_000_001) || ranap.Meterai(5_000_000) {
		t.Error("batas meterai: di atas Rp5.000.000")
	}
	in.Berkas = append(in.Berkas, "sptjm")
	if err := s.SimpanKlaim(ctx, r.ID, u.ID, in, "Ns. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	if baris, total := s.Biaya(s.KlaimDari(r.ID).Item); len(baris) != 2 || total != 25000+2*75000 {
		t.Errorf("biaya pembanding = %v total %d", baris, total)
	}
	if err := s.TandaiSiapKlaim(ctx, r.ID, u.ID, &ranap.TTD{Nama: "Ns. Uji", Peran: "perawat", Metode: "PIN"}, "Ns. Uji", oleh); err != nil {
		t.Fatalf("tandai siap: %v", err)
	}
	if kl = s.KlaimDari(r.ID); !kl.Siap || kl.SiapOleh == nil || kl.SiapOleh.Sidik == "" {
		t.Errorf("klaim siap = %+v", kl)
	}
	if err := s.SimpanKlaim(ctx, r.ID, u.ID, ranap.IsianKlaim{NoSEP: "Lain"}, "Ns. Uji", oleh); !errors.Is(err, ranap.ErrKlaimSiap) {
		t.Errorf("ubah setelah siap = %v", err)
	}
}

func TestSHKDataSampelDanHasil(t *testing.T) {
	m := master(t)
	if len(m.SHKIsian) != 5 {
		t.Errorf("bagian isian SHK = %d, want 5 (sampel, penerimaan, skrining, konfirmasi, diagnosis)", len(m.SHKIsian))
	}
	n := 0
	for _, b := range m.SHKIsian {
		n += len(b.Field)
	}
	if n != 19 {
		t.Errorf("isian SHK = %d, want 19", n)
	}

	s, lk, u, r := rawatKebidanan(t)
	ctx, oleh := context.Background(), audit.Sebagai("bidan")
	lahir := lk.Now().Add(-5 * time.Hour).In(loket.WIB)
	in := ranap.IsianBayi{Lahir: lahir.Format(ranap.FormatWaktu), JK: "L", Jenis: "TUNGGAL", AnakKe: "1", Gestasi: "39", BB: "3200", PB: "49", LK: "34", Keadaan: "HIDUP"}
	if err := s.TambahBayi(ctx, r.ID, u.ID, in, "Bd. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	waktu := func(jam int) string { return lahir.Add(time.Duration(jam) * time.Hour).Format(ranap.FormatWaktu) }
	simpan := func(isi map[string][]string) error {
		return s.SimpanSHKIsian(ctx, r.ID, u.ID, 0, isi, "Bd. Uji", oleh)
	}
	// Tanpa bukti pengambilan sampel, data sampel dan hasil ditolak.
	if err := simpan(map[string][]string{"tsh_nilai": {"5"}}); !errors.Is(err, ranap.ErrSHKBelum) {
		t.Errorf("hasil tanpa bukti sampel = %v", err)
	}
	if err := s.SimpanSHK(ctx, r.ID, u.ID, 0, ranap.IsianSHK{Diambil: waktu(1), Status: "DIAMBIL"}, "Bd. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	// Penulisan angka: paling banyak lima angka bulat dan dua angka di belakang koma.
	for _, v := range []string{"1,234", "abc", "100000", "-1", "1,", ",5"} {
		if err := simpan(map[string][]string{"tsh_nilai": {v}}); !errors.Is(err, ranap.ErrDesimal) {
			t.Errorf("TSH %q = %v, want ErrDesimal", v, err)
		}
	}
	if err := simpan(map[string][]string{"tsh_interp": {"Aneh"}}); !errors.Is(err, ranap.ErrPilihan) {
		t.Errorf("interpretasi tak dikenal = %v", err)
	}
	if err := simpan(map[string][]string{"tgl_kirim": {waktu(0)}}); !errors.Is(err, ranap.ErrSHKUrutan) {
		t.Errorf("waktu kirim sebelum waktu ambil = %v", err)
	}
	if err := simpan(map[string][]string{"tgl_kirim": {waktu(2)}, "tgl_terima": {waktu(1)}}); !errors.Is(err, ranap.ErrSHKUrutan) {
		t.Errorf("waktu terima sebelum waktu kirim = %v", err)
	}
	isi := map[string][]string{"tgl_kirim": {waktu(2)}, "tgl_terima": {waktu(3)}, "kelayakan": {"Layak"}, "tsh_tgl_periksa": {waktu(3)},
		"tsh_nilai": {"99999.99"}, "tsh_interp": {"Tinggi"}, "obat_ibu": {"Contoh obat"}}
	if err := simpan(isi); err != nil {
		t.Fatal(err)
	}
	x, _ := s.Get(r.ID)
	b := x.Persalinan.Bayi[0]
	if b.SHK.Isian["tsh_nilai"] != "99999,99" || b.SHK.Isian["tsh_interp"] != "Tinggi" || b.SHK.Isian["obat_ibu"] != "Contoh obat" {
		t.Errorf("isian SHK = %v", b.SHK.Isian)
	}
	tinggi := func(b ranap.Bayi) bool {
		for _, w := range m.PeringatanBayi(b, lk.Now()) {
			if strings.Contains(w, "TSH skrining tinggi") {
				return true
			}
		}
		return false
	}
	if !tinggi(b) {
		t.Errorf("TSH tinggi tanpa konfirmasi harus diberi peringatan: %v", m.PeringatanBayi(b, lk.Now()))
	}
	// Memperbarui bukti pengambilan tidak menghapus data hasil.
	if err := s.SimpanSHK(ctx, r.ID, u.ID, 0, ranap.IsianSHK{Diambil: waktu(1), Status: "DIKIRIM"}, "Bd. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	x, _ = s.Get(r.ID)
	if x.Persalinan.Bayi[0].SHK.Isian["tsh_nilai"] != "99999,99" {
		t.Errorf("hasil hilang saat bukti sampel diperbarui: %v", x.Persalinan.Bayi[0].SHK.Isian)
	}
	// Tes konfirmasi mengosongkan peringatan; nilai kosong menghapus isian.
	if err := simpan(map[string][]string{"konf_tgl_hasil": {waktu(4)}, "konf_ft4_nilai": {"1.1"}, "konf_ft4_interp": {"Rendah"}, "tsh_tgl_hasil": {""}}); err != nil {
		t.Fatal(err)
	}
	x, _ = s.Get(r.ID)
	b = x.Persalinan.Bayi[0]
	if tinggi(b) || b.SHK.Isian["konf_ft4_nilai"] != "1,1" {
		t.Errorf("setelah konfirmasi: %v", b.SHK.Isian)
	}
	if err := simpan(map[string][]string{"tsh_nilai": {""}, "tsh_interp": {""}}); err != nil {
		t.Fatal(err)
	}
	x, _ = s.Get(r.ID)
	if _, ada := x.Persalinan.Bayi[0].SHK.Isian["tsh_nilai"]; ada {
		t.Error("nilai kosong harus menghapus isian")
	}
	// Sampel tidak layak diberi peringatan ambil ulang.
	if err := simpan(map[string][]string{"kelayakan": {"Tidak layak"}, "alasan_tolak": {"Bercak kurang"}}); err != nil {
		t.Fatal(err)
	}
	x, _ = s.Get(r.ID)
	ulang := false
	for _, w := range m.PeringatanBayi(x.Persalinan.Bayi[0], lk.Now()) {
		ulang = ulang || strings.Contains(w, "tidak layak: ambil sampel ulang")
	}
	if !ulang {
		t.Error("sampel tidak layak harus diberi peringatan")
	}
}
