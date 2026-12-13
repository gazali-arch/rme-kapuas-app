package ranap_test

import (
	"context"
	"errors"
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
