package tagihan_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/tagihan"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// lingkungan adalah Puskesmas uji lengkap: loket, rawat jalan, rawat inap, dan Layanan tagihan di atas Repositori.
type lingkungan struct {
	lk   *loket.Store
	rj   *rajal.Store
	inap *ranap.Store
	ly   *tagihan.Layanan
	u    loket.Unit
	now  time.Time
	mu   sync.Mutex
}

func (e *lingkungan) sekarang() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.now
}

func (e *lingkungan) atur(t time.Time) {
	e.mu.Lock()
	e.now = t
	e.mu.Unlock()
}

// baru membuat lingkungan dengan jam terkendali, mulai Senin 1 Maret 2027 09.00 WIB.
func baru(t *testing.T, repo tagihan.Repositori) *lingkungan {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	m, err := ranap.MuatMaster(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	a, err := tagihan.MuatAturan(rmekapuas.Assets, lk.Tarif)
	if err != nil {
		t.Fatal(err)
	}
	e := &lingkungan{lk: lk, now: wib(2027, 3, 1, 9)}
	lk.Now = e.sekarang
	e.rj = rajal.NewStore(lk, cat)
	e.inap = ranap.NewStore(e.rj, m)
	e.ly = tagihan.NewLayanan(repo, e.inap, lk, a)
	e.ly.Penerbit = penerbitUji
	e.u = lk.UnitByID("pkm-mantangai")
	return e
}

var ctx = context.Background()

// penerbitUji menyusun data registri QR untuk uji: kode 22 karakter dari SHA-256 nomor, nama selalu tersamar.
func penerbitUji(u loket.Unit, p loket.Pasien) tagihan.EfekDokumen {
	return tagihan.EfekDokumen{Jenis: "KWR", Judul: "Kuitansi Retribusi Rawat Inap", Faskes: u.Nama, NamaSamar: "P*** U***",
		Penandatangan: "Kasir " + u.Nama, Peran: "kasir", KunciVersi: 1, AlasanBatal: tagihan.AlasanKuitansiBatal,
		Kode: func(nomor string) string {
			h := sha256.Sum256([]byte("uji|" + nomor))
			return hex.EncodeToString(h[:11])
		}}
}

// efekUji adalah penerbitUji untuk pasien rawatan rid, bagi uji yang memanggil Repositori.Ubah langsung.
func (e *lingkungan) efekUji(rid string) *tagihan.EfekDokumen {
	r, _ := e.inap.Get(rid)
	p, _ := e.lk.PasienByID(r.PasienID)
	ef := penerbitUji(e.u, p)
	return &ef
}

// registriTiruan menggantikan registri QR untuk Memori: status per nomor, dengan saklar gagal.
type registriTiruan struct {
	mu                      sync.Mutex
	status                  map[string]string // unit|nomor -> SAH atau DIBATALKAN
	gagalTerbit, gagalBatal bool
	terbit, batal           int
}

func (r *registriTiruan) Terbitkan(_ context.Context, unit, nomor string, _ tagihan.EfekDokumen, _ time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gagalTerbit {
		return errors.New("registri tiruan: gagal terbit")
	}
	if r.status == nil {
		r.status = map[string]string{}
	}
	r.status[unit+"|"+nomor] = "SAH"
	r.terbit++
	return nil
}

func (r *registriTiruan) Batalkan(_ context.Context, unit, nomor string, _ tagihan.EfekDokumen, _ time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gagalBatal {
		return errors.New("registri tiruan: gagal batal")
	}
	if r.status[unit+"|"+nomor] == "SAH" {
		r.status[unit+"|"+nomor] = "DIBATALKAN"
	}
	r.batal++
	return nil
}

// rawatan mendaftarkan pasien lewat UGD dan menerimanya di rawat inap.
func (e *lingkungan) rawatan(t *testing.T, pasien, penjamin string, kebidanan bool) ranap.Rawat {
	t.Helper()
	k, err := e.lk.DaftarKunjungan(e.u, pasien, "UGD", "dr. Jaga Contoh", penjamin, "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.rj.Simpan(k.ID, "akhir", map[string]string{"rtl": ranap.RTLRawatInap}, nil, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	r, err := e.inap.Masuk(ctx, e.u, k.ID, e.bedKosong(t), "dr. Jaga Contoh", "Dehidrasi", kebidanan, "Ns. Uji", audit.Sebagai("perawat"))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (e *lingkungan) bedKosong(t *testing.T) string {
	t.Helper()
	terisi := e.inap.BedTerisi(e.u.ID)
	for _, b := range e.inap.M.TempatTidurUnit(e.u.ID) {
		if _, ok := terisi[b.Kode]; !ok {
			return b.Kode
		}
	}
	t.Fatal("tidak ada tempat tidur kosong")
	return ""
}

func (e *lingkungan) cppt(t *testing.T, rid, profesi string, waktu time.Time) {
	t.Helper()
	e.atur(waktu)
	if err := e.inap.TambahCPPT(ctx, rid, e.u.ID, ranap.CPPT{Profesi: profesi, Oleh: "Uji", S: "s"}, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
}

func (e *lingkungan) pulang(t *testing.T, rid string, waktu time.Time) {
	t.Helper()
	e.atur(waktu)
	in := ranap.IsianPulang{Cara: "SEMBUH", Kondisi: "Baik", Resume: "Membaik", DxKode: []string{"A09"}}
	if err := e.inap.Pulangkan(ctx, rid, e.u.ID, in, "dr. Uji", nil, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
}

// obat memesan satu obat paket dan menandainya diserahkan Apotek.
func (e *lingkungan) obat(t *testing.T, rid string, paket string, serah bool) string {
	t.Helper()
	o := obatUji(t, e.rj.Cat, paket)
	pid, err := e.inap.BuatPermintaanObat(ctx, rid, e.u.ID, []ranap.IsianObat{{Obat: o.Kfa, Dosis: "1 tab", Aturan: "3x sehari", Jumlah: "10"}}, "", "dr. Uji", "dokter", audit.Sebagai("dokter"))
	if err != nil {
		t.Fatal(err)
	}
	if serah {
		if err := e.inap.TandaiObatDiserahkan(ctx, rid, e.u.ID, pid, "Keluarga", "Apoteker Uji", nil, audit.Sebagai("apoteker_unit")); err != nil {
			t.Fatal(err)
		}
	}
	return pid
}

// siap: pasien Umum (P-0008), dirawat 1 sampai 8 Maret 2027, CPPT dokter Senin dan Sabtu, sudah pulang.
func (e *lingkungan) siap(t *testing.T) ranap.Rawat {
	t.Helper()
	r := e.rawatan(t, "P-0008", "UMUM", false)
	e.cppt(t, r.ID, "DOKTER", wib(2027, 3, 1, 10))
	e.cppt(t, r.ID, "DOKTER", wib(2027, 3, 6, 10))
	e.pulang(t, r.ID, wib(2027, 3, 8, 10))
	got, _ := e.inap.Get(r.ID)
	return got
}

func kasir() audit.Pelaku { return audit.Sebagai("loket_kasir") }

// ---------- skenario yang dijalankan terhadap Memori dan PostgreSQL ----------

func skenarioBukaRincianAwal(t *testing.T, repo tagihan.Repositori) {
	e := baru(t, repo)
	r := e.rawatan(t, "P-0008", "UMUM", false)
	e.cppt(t, r.ID, "DOKTER", wib(2027, 3, 1, 10))
	e.cppt(t, r.ID, "DOKTER", wib(2027, 3, 6, 10))

	// Pasien belum pulang: tagihan belum dapat dibuka.
	if _, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir()); !errors.Is(err, tagihan.ErrBelumPulang) {
		t.Fatalf("Buka sebelum pulang: err = %v, want ErrBelumPulang", err)
	}
	e.pulang(t, r.ID, wib(2027, 3, 8, 10))

	// Rawatan milik Puskesmas lain atau yang tidak ada dijawab sama.
	if _, err := e.ly.Buka(ctx, "pkm-barimba", r.ID, kasir()); !errors.Is(err, tagihan.ErrTidakAda) {
		t.Errorf("Buka lintas unit: err = %v, want ErrTidakAda", err)
	}
	if _, err := e.ly.Buka(ctx, e.u.ID, "R-9999", kasir()); !errors.Is(err, tagihan.ErrTidakAda) {
		t.Errorf("Buka rawat tidak ada: err = %v, want ErrTidakAda", err)
	}

	tg, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	if err != nil {
		t.Fatal(err)
	}
	// E.1 25.000 + E.2 7x75.000 + E.3 7x75.000 + E.10 1x35.000 + E.11 1x45.000
	if tg.Status != tagihan.StatusBelum || tg.Penjamin != tagihan.PenjaminUmum || tg.Total != 1155000 || tg.Versi != 1 || len(tg.Items) != 5 {
		t.Fatalf("tagihan = %+v", tg)
	}
	// Idempoten: pembukaan kedua tidak mengubah apa pun.
	tg2, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	if err != nil || tg2.Versi != 1 || tg2.Total != tg.Total {
		t.Errorf("Buka kedua = %+v err = %v", tg2, err)
	}
	// Tagihan tidak terlihat dari Puskesmas lain.
	if _, ada, _ := e.ly.Ambil(ctx, "pkm-barimba", r.ID); ada {
		t.Error("tagihan terbaca dari Puskesmas lain")
	}
	// Uraian sensitif tidak bocor: semua item Perda biasa di sini, tetapi Tampil tetap dipakai untuk semua baris.
	if got := e.ly.Tampil(tg.Items); len(got) != len(tg.Items) {
		t.Errorf("Tampil = %d baris", len(got))
	}
}

func skenarioKebidanan(t *testing.T, repo tagihan.Repositori) {
	e := baru(t, repo)
	r := e.rawatan(t, "P-0005", "UMUM", true)
	e.pulang(t, r.ID, wib(2027, 3, 3, 10))
	tg, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	if err != nil {
		t.Fatal(err)
	}
	ada := map[string]int{}
	for _, it := range tg.Items {
		ada[it.Kode] = it.Qty
	}
	if ada["E.4"] != 2 || ada["E.2"] != 2 {
		t.Errorf("rincian kebidanan = %+v, want E.2 dan E.4 masing-masing 2 hari", ada)
	}
}

func skenarioBPJS(t *testing.T, repo tagihan.Repositori) {
	e := baru(t, repo)
	// P-0001 peserta BPJS aktif.
	aktif := e.rawatan(t, "P-0001", "BPJS", false)
	e.pulang(t, aktif.ID, wib(2027, 3, 2, 10))

	tg, err := e.ly.Buka(ctx, e.u.ID, aktif.ID, kasir())
	if err != nil {
		t.Fatal(err)
	}
	if tg.Status != tagihan.StatusJKN || tg.Penjamin != tagihan.PenjaminBPJS || tg.Total != 0 || len(tg.Items) != 0 || tg.NomorKuitansi != "" {
		t.Fatalf("BPJS aktif = %+v, want DITANGGUNG_JKN tanpa rincian dan kuitansi", tg)
	}
	if _, err := e.ly.Bayar(ctx, e.u.ID, aktif.ID, tg.Versi, tagihan.MetodeTunai, kasir()); !errors.Is(err, tagihan.ErrBukanUmum) {
		t.Errorf("Bayar JKN: err = %v, want ErrBukanUmum", err)
	}
	if _, err := e.ly.TambahManual(ctx, e.u.ID, aktif.ID, tg.Versi, "E.5", 1, kasir()); !errors.Is(err, tagihan.ErrSudahFinal) {
		t.Errorf("TambahManual JKN: err = %v, want ErrSudahFinal", err)
	}
	if _, ubah, err := e.ly.Sinkron(ctx, e.u.ID, aktif.ID, kasir()); err != nil || ubah {
		t.Errorf("Sinkron JKN = %v %v, want tanpa perubahan", ubah, err)
	}
	// Tampil di daftar "sudah diproses", bukan "menunggu penagihan".
	if d, _ := e.ly.Antrean(ctx, e.u.ID); len(d.Menunggu) != 0 || len(d.Selesai) != 1 {
		t.Errorf("antrean = %+v", d)
	}
}

// Kepesertaan tidak aktif saat tagihan dibuka diperlakukan sebagai Umum.
func TestPenjaminTagihan(t *testing.T) {
	for _, c := range []struct{ kunjungan, status, want string }{
		{"BPJS", "AKTIF", tagihan.PenjaminBPJS},
		{"BPJS", "NONAKTIF", tagihan.PenjaminUmum},
		{"BPJS", "-", tagihan.PenjaminUmum},
		{"BPJS", "", tagihan.PenjaminUmum},
		{"UMUM", "AKTIF", tagihan.PenjaminUmum},
		{"UMUM", "NONAKTIF", tagihan.PenjaminUmum},
	} {
		if got := tagihan.PenjaminTagihan(c.kunjungan, c.status); got != c.want {
			t.Errorf("PenjaminTagihan(%q, %q) = %q, want %q", c.kunjungan, c.status, got, c.want)
		}
	}
}

func skenarioManual(t *testing.T, repo tagihan.Repositori) {
	e := baru(t, repo)
	r := e.siap(t)
	tg, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	if err != nil {
		t.Fatal(err)
	}
	awal := tg.Total

	tg, err = e.ly.TambahManual(ctx, e.u.ID, r.ID, tg.Versi, "E.5", 1, kasir())
	if err != nil {
		t.Fatal(err)
	}
	if tg.Total != awal+1000000 || tg.Versi != 2 {
		t.Fatalf("setelah E.5: total %d versi %d", tg.Total, tg.Versi)
	}
	// Kode yang sama digabung pada baris manual yang sama, sampai batas 99.
	tg, err = e.ly.TambahManual(ctx, e.u.ID, r.ID, tg.Versi, "E.5", 2, kasir())
	if err != nil || tg.Total != awal+3000000 {
		t.Fatalf("gabung E.5: total %d err %v", tg.Total, err)
	}
	var manual int
	for _, it := range tg.Items {
		if it.Kode == "E.5" {
			manual++
			if it.Asal != tagihan.AsalManual || it.Qty != 3 {
				t.Errorf("E.5 = %+v", it)
			}
		}
	}
	if manual != 1 {
		t.Errorf("baris E.5 = %d, want 1 (digabung)", manual)
	}

	galat := func(nama string, want error, _ tagihan.Tagihan, err error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%s: err = %v, want %v", nama, err, want)
		}
	}
	v := tg.Versi
	x, err := e.ly.TambahManual(ctx, e.u.ID, r.ID, v, "P.1", 1, kasir())
	galat("paket obat manual", tagihan.ErrTarifTakDikenal, x, err)
	x, err = e.ly.TambahManual(ctx, e.u.ID, r.ID, v, "A.1", 1, kasir())
	galat("tarif rawat jalan", tagihan.ErrTarifTakDikenal, x, err)
	x, err = e.ly.TambahManual(ctx, e.u.ID, r.ID, v, "ZZ.9", 1, kasir())
	galat("kode tidak ada", tagihan.ErrTarifTakDikenal, x, err)
	x, err = e.ly.TambahManual(ctx, e.u.ID, r.ID, v, "E.7", 0, kasir())
	galat("qty nol", tagihan.ErrQty, x, err)
	x, err = e.ly.TambahManual(ctx, e.u.ID, r.ID, v, "E.7", 100, kasir())
	galat("qty 100", tagihan.ErrQty, x, err)
	x, err = e.ly.TambahManual(ctx, e.u.ID, r.ID, v, "E.5", 97, kasir())
	galat("gabungan melebihi 99", tagihan.ErrQty, x, err)
	x, err = e.ly.TambahManual(ctx, e.u.ID, r.ID, v, "E.3", 1, kasir())
	galat("duplikat komponen otomatis", tagihan.ErrKembar, x, err)
	x, err = e.ly.TambahManual(ctx, e.u.ID, r.ID, v-1, "E.7", 1, kasir())
	galat("versi usang", tagihan.ErrBasi, x, err)
	x, err = e.ly.TambahManual(ctx, "pkm-barimba", r.ID, v, "E.7", 1, kasir())
	galat("lintas unit", tagihan.ErrTidakAda, x, err)
	x, err = e.ly.Hapus(ctx, e.u.ID, r.ID, v, 99, kasir())
	galat("hapus indeks di luar", tagihan.ErrBarisTakAda, x, err)
	x, err = e.ly.Hapus(ctx, e.u.ID, r.ID, v, -1, kasir())
	galat("hapus indeks negatif", tagihan.ErrBarisTakAda, x, err)

	// Setelah baris otomatis E.3 dihapus, Kasir boleh memasukkan E.3 manual dengan jumlah yang benar.
	idx := -1
	for i, it := range tg.Items {
		if it.Kode == "E.3" {
			idx = i
		}
	}
	tg, err = e.ly.Hapus(ctx, e.u.ID, r.ID, v, idx, kasir())
	if err != nil {
		t.Fatal(err)
	}
	tg, err = e.ly.TambahManual(ctx, e.u.ID, r.ID, tg.Versi, "E.3", 5, kasir())
	if err != nil {
		t.Fatal(err)
	}
	if jml := tagihan.HitungTotal(tg.Items); jml != tg.Total {
		t.Errorf("total %d != jumlah baris %d", tg.Total, jml)
	}
}

func skenarioObat(t *testing.T, repo tagihan.Repositori) {
	e := baru(t, repo)
	r := e.rawatan(t, "P-0008", "UMUM", false)
	e.obat(t, r.ID, "P.1", true)  // O1 diserahkan sebelum pulang
	e.obat(t, r.ID, "P.2", false) // O2 menunggu, dibatalkan otomatis saat pulang
	e.pulang(t, r.ID, wib(2027, 3, 2, 10))

	tg, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	if err != nil {
		t.Fatal(err)
	}
	var obat []tagihan.Item
	for _, it := range tg.Items {
		if it.Asal == tagihan.AsalObat {
			obat = append(obat, it)
		}
	}
	if len(obat) != 1 || obat[0].Kode != "P.1" || obat[0].Ref != "O1" || obat[0].Jumlah != 15000 {
		t.Fatalf("baris obat = %+v, want satu P.1 untuk O1", obat)
	}
	// Baris obat terkunci bagi Kasir.
	idx := -1
	for i, it := range tg.Items {
		if it.Asal == tagihan.AsalObat {
			idx = i
		}
	}
	if _, err := e.ly.Hapus(ctx, e.u.ID, r.ID, tg.Versi, idx, kasir()); !errors.Is(err, tagihan.ErrBarisTerkunci) {
		t.Errorf("hapus baris obat: err = %v, want ErrBarisTerkunci", err)
	}
	// Sinkron idempoten dan tidak menyentuh baris manual Kasir.
	tg, err = e.ly.TambahManual(ctx, e.u.ID, r.ID, tg.Versi, "E.7", 1, kasir())
	if err != nil {
		t.Fatal(err)
	}
	tg2, berubah, err := e.ly.Sinkron(ctx, e.u.ID, r.ID, kasir())
	if err != nil || berubah || tg2.Versi != tg.Versi {
		t.Errorf("Sinkron tanpa perubahan = versi %d berubah %v err %v", tg2.Versi, berubah, err)
	}
}

func skenarioBayar(t *testing.T, repo tagihan.Repositori) {
	e := baru(t, repo)
	r := e.siap(t)
	tg, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, "Kartu", kasir()); !errors.Is(err, tagihan.ErrMetode) {
		t.Errorf("metode asing: err = %v", err)
	}
	// Formulir dibuka pada versi lama lalu rincian berubah: pembayaran ditolak.
	usang := tg.Versi
	if tg, err = e.ly.TambahManual(ctx, e.u.ID, r.ID, tg.Versi, "E.7", 1, kasir()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ly.Bayar(ctx, e.u.ID, r.ID, usang, tagihan.MetodeTunai, kasir()); !errors.Is(err, tagihan.ErrBasi) {
		t.Errorf("versi usang: err = %v, want ErrBasi", err)
	}
	if _, err := e.ly.Bayar(ctx, "pkm-barimba", r.ID, tg.Versi, tagihan.MetodeTunai, kasir()); !errors.Is(err, tagihan.ErrTidakAda) {
		t.Errorf("bayar lintas unit: err = %v, want ErrTidakAda", err)
	}

	e.atur(wib(2027, 3, 8, 14))
	lunas, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir())
	if err != nil {
		t.Fatal(err)
	}
	if lunas.Status != tagihan.StatusLunas || lunas.NomorKuitansi != "KWR/MANTANGAI/2027/03/0001" || lunas.Metode != tagihan.MetodeTunai || lunas.Dibayar.IsZero() {
		t.Fatalf("lunas = %+v", lunas)
	}
	if _, pg := repo.(*tagihan.Postgres); pg {
		// Waktu bayar resmi adalah jam database (trigger menimpa kiriman aplikasi).
		if d := time.Since(lunas.Dibayar); d < 0 || d > time.Minute {
			t.Errorf("waktu bayar %v bukan jam database saat ini", lunas.Dibayar)
		}
	} else if !lunas.Dibayar.Equal(wib(2027, 3, 8, 14)) {
		t.Errorf("waktu bayar = %v, want jam aplikasi", lunas.Dibayar)
	}
	// Tersimpan: dibaca ulang sama.
	baca, ada, err := e.ly.Ambil(ctx, e.u.ID, r.ID)
	if err != nil || !ada || baca.Status != tagihan.StatusLunas || baca.Total != lunas.Total || baca.NomorKuitansi != lunas.NomorKuitansi || baca.Versi != lunas.Versi || !baca.Dibayar.Equal(lunas.Dibayar) {
		t.Fatalf("baca ulang = %+v ada %v err %v", baca, ada, err)
	}
	// Rincian terkunci setelah lunas.
	for nama, err := range map[string]error{
		"bayar lagi": errOf(e.ly.Bayar(ctx, e.u.ID, r.ID, lunas.Versi, tagihan.MetodeTunai, kasir())),
		"tambah":     errOf(e.ly.TambahManual(ctx, e.u.ID, r.ID, lunas.Versi, "E.7", 1, kasir())),
		"hapus":      errOf(e.ly.Hapus(ctx, e.u.ID, r.ID, lunas.Versi, 0, kasir())),
	} {
		if !errors.Is(err, tagihan.ErrSudahFinal) {
			t.Errorf("%s setelah lunas: err = %v, want ErrSudahFinal", nama, err)
		}
	}
	// Nomor berikutnya di bulan yang sama naik satu; bulan baru mulai dari 0001 lagi.
	r2 := e.rawatan(t, "P-0009", "UMUM", false)
	e.pulang(t, r2.ID, wib(2027, 3, 8, 15))
	t2, err := e.ly.Buka(ctx, e.u.ID, r2.ID, kasir())
	if err != nil {
		t.Fatal(err)
	}
	l2, err := e.ly.Bayar(ctx, e.u.ID, r2.ID, t2.Versi, tagihan.MetodeQRIS, kasir())
	if err != nil || l2.NomorKuitansi != "KWR/MANTANGAI/2027/03/0002" {
		t.Fatalf("nomor kedua = %q err %v", l2.NomorKuitansi, err)
	}
	r3 := e.rawatan(t, "P-0010", "UMUM", false)
	e.pulang(t, r3.ID, wib(2027, 3, 31, 23)) // 23.00 WIB masih Maret
	t3, _ := e.ly.Buka(ctx, e.u.ID, r3.ID, kasir())
	e.atur(time.Date(2027, 3, 31, 17, 30, 0, 0, time.UTC)) // 1 April 00.30 WIB
	l3, err := e.ly.Bayar(ctx, e.u.ID, r3.ID, t3.Versi, tagihan.MetodeTunai, kasir())
	if err != nil || l3.NomorKuitansi != "KWR/MANTANGAI/2027/04/0001" {
		t.Fatalf("nomor bulan baru = %q err %v, want KWR/MANTANGAI/2027/04/0001 (bulan menurut WIB)", l3.NomorKuitansi, err)
	}
}

func errOf(_ tagihan.Tagihan, err error) error { return err }

func skenarioTotalNol(t *testing.T, repo tagihan.Repositori) {
	e := baru(t, repo)
	r := e.rawatan(t, "P-0008", "UMUM", false)
	e.pulang(t, r.ID, wib(2027, 3, 1, 12))
	tg, _ := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	for len(tg.Items) > 0 {
		var err error
		if tg, err = e.ly.Hapus(ctx, e.u.ID, r.ID, tg.Versi, 0, kasir()); err != nil {
			t.Fatal(err)
		}
	}
	if tg.Total != 0 {
		t.Fatalf("total = %d", tg.Total)
	}
	if _, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir()); !errors.Is(err, tagihan.ErrTotalNol) {
		t.Errorf("bayar tagihan kosong: err = %v, want ErrTotalNol", err)
	}
}

// Obat yang diserahkan setelah tagihan dibuka: rincian usang, pembayaran ditolak sampai Kasir memperbarui rincian obat.
func skenarioObatBerubahSebelumBayar(t *testing.T, repo tagihan.Repositori) {
	e := baru(t, repo)
	r := e.rawatan(t, "P-0008", "UMUM", false)
	pid := e.obat(t, r.ID, "P.1", false) // menunggu Apotek
	// Permintaan menunggu dibatalkan otomatis saat pulang; simulasikan penyerahan terakhir sebelum pulang secara bersamaan:
	// tagihan dibuka oleh hook pulang lebih dulu, lalu penyerahan terlambat tercatat lewat pemeriksaan ulang.
	if err := e.inap.TandaiObatDiserahkan(ctx, r.ID, e.u.ID, pid, "Keluarga", "Apoteker Uji", nil, audit.Sebagai("apoteker_unit")); err != nil {
		t.Fatal(err)
	}
	e.pulang(t, r.ID, wib(2027, 3, 1, 18))
	tg, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	if err != nil {
		t.Fatal(err)
	}
	// Tagihan dibuka dengan obat lengkap; mengubah rincian obat secara manual di penyimpan tidak mungkin lewat Layanan.
	// Mengganti baris obat langsung di Repositori meniru keadaan usang.
	_, err = e.ly.Repo.Ubah(ctx, r.ID, func(t *tagihan.Tagihan, _ tagihan.Penomor) error {
		var tanpa []tagihan.Item
		for _, it := range t.Items {
			if it.Asal != tagihan.AsalObat {
				tanpa = append(tanpa, it)
			}
		}
		t.Items, t.Total = tanpa, tagihan.HitungTotal(tanpa)
		return nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	lama, _, _ := e.ly.Ambil(ctx, e.u.ID, r.ID)
	// Bayar menyinkronkan obat lebih dulu (versi naik), sehingga formulir lama ditolak.
	if _, err := e.ly.Bayar(ctx, e.u.ID, r.ID, lama.Versi, tagihan.MetodeTunai, kasir()); !errors.Is(err, tagihan.ErrBasi) {
		t.Fatalf("bayar dengan rincian obat usang: err = %v, want ErrBasi", err)
	}
	baru, ada, _ := e.ly.Ambil(ctx, e.u.ID, r.ID)
	if !ada || baru.Status != tagihan.StatusBelum || baru.Total != tg.Total {
		t.Fatalf("setelah sinkron: %+v, want BELUM dengan total %d", baru, tg.Total)
	}
	if _, err := e.ly.Bayar(ctx, e.u.ID, r.ID, baru.Versi, tagihan.MetodeTunai, kasir()); err != nil {
		t.Errorf("bayar setelah rincian diperbarui: %v", err)
	}
}

// Dua kasir membayar tagihan yang sama: tepat satu berhasil dan nomor kuitansi hanya terpakai satu.
func skenarioBayarSerentak(t *testing.T, repo tagihan.Repositori) {
	e := baru(t, repo)
	r := e.siap(t)
	tg, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	if err != nil {
		t.Fatal(err)
	}
	const n = 8
	var ok, gagal atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir()); err == nil {
				ok.Add(1)
			} else {
				gagal.Add(1)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 1 || gagal.Load() != n-1 {
		t.Fatalf("berhasil %d gagal %d, want 1 dan %d", ok.Load(), gagal.Load(), n-1)
	}
	// Nomor berikutnya adalah 0002: pembayaran yang kalah tidak menghabiskan nomor.
	r2 := e.rawatan(t, "P-0009", "UMUM", false)
	e.pulang(t, r2.ID, wib(2027, 3, 8, 16))
	t2, _ := e.ly.Buka(ctx, e.u.ID, r2.ID, kasir())
	l2, err := e.ly.Bayar(ctx, e.u.ID, r2.ID, t2.Versi, tagihan.MetodeTunai, kasir())
	if err != nil || l2.NomorKuitansi != "KWR/MANTANGAI/2027/03/0002" {
		t.Errorf("nomor kedua = %q err %v, want KWR/MANTANGAI/2027/03/0002 tanpa lubang", l2.NomorKuitansi, err)
	}
}

// Banyak tagihan berbeda dibayar serentak di Puskesmas dan bulan yang sama: nomor unik dan berurutan tanpa lubang.
func skenarioNomorUnikSerentak(t *testing.T, repo tagihan.Repositori) {
	e := baru(t, repo)
	pasien := []string{"P-0001", "P-0002", "P-0004", "P-0005", "P-0006", "P-0007", "P-0008", "P-0009"}
	var ids []string
	var vers []int
	for _, p := range pasien {
		r := e.rawatan(t, p, "UMUM", false)
		e.pulang(t, r.ID, wib(2027, 3, 2, 10))
		tg, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
		if err != nil {
			t.Fatal(err)
		}
		ids, vers = append(ids, r.ID), append(vers, tg.Versi)
	}
	hasil := make([]string, len(ids))
	var wg sync.WaitGroup
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l, err := e.ly.Bayar(ctx, e.u.ID, ids[i], vers[i], tagihan.MetodeTunai, kasir())
			if err != nil {
				t.Errorf("bayar %s: %v", ids[i], err)
				return
			}
			hasil[i] = l.NomorKuitansi
		}()
	}
	wg.Wait()
	ada := map[string]bool{}
	for _, no := range hasil {
		ada[no] = true
	}
	if len(ada) != len(ids) {
		t.Fatalf("nomor = %v, want %d nomor unik", hasil, len(ids))
	}
	for i := 1; i <= len(ids); i++ {
		if no := fmt.Sprintf("KWR/MANTANGAI/2027/03/%04d", i); !ada[no] {
			t.Errorf("nomor %s tidak terpakai (ada lubang): %v", no, hasil)
		}
	}
}

func skenarioAntrean(t *testing.T, repo tagihan.Repositori) {
	e := baru(t, repo)
	r := e.siap(t)
	aktif := e.rawatan(t, "P-0009", "UMUM", false) // masih dirawat: tidak muncul
	_ = aktif
	d, err := e.ly.Antrean(ctx, e.u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Menunggu) != 1 || d.Menunggu[0].R.ID != r.ID || d.Menunggu[0].T != nil || len(d.Selesai) != 0 {
		t.Fatalf("antrean = %+v", d)
	}
	if d.Menunggu[0].R.Hari != 7 || d.Menunggu[0].P.ID != "P-0008" {
		t.Errorf("ringkasan = %+v", d.Menunggu[0])
	}
	tg, _ := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	if d, _ = e.ly.Antrean(ctx, e.u.ID); len(d.Menunggu) != 1 || d.Menunggu[0].T == nil || d.Menunggu[0].T.Status != tagihan.StatusBelum {
		t.Errorf("setelah dibuka: %+v", d.Menunggu)
	}
	if _, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir()); err != nil {
		t.Fatal(err)
	}
	if d, _ = e.ly.Antrean(ctx, e.u.ID); len(d.Menunggu) != 0 || len(d.Selesai) != 1 || d.Selesai[0].T.Status != tagihan.StatusLunas {
		t.Errorf("setelah lunas: %+v", d)
	}
	e.atur(wib(2027, 3, 8, 10).Add(tagihan.RiwayatSelesai + time.Hour))
	if d, _ = e.ly.Antrean(ctx, e.u.ID); len(d.Selesai) != 0 {
		t.Errorf("riwayat lewat 7 hari masih tampil: %+v", d.Selesai)
	}
	// Puskesmas lain tidak melihat apa pun.
	if d, _ = e.ly.Antrean(ctx, "pkm-barimba"); len(d.Menunggu) != 0 || len(d.Selesai) != 0 {
		t.Errorf("antrean unit lain = %+v", d)
	}
}

type skenario struct {
	nama string
	fn   func(*testing.T, tagihan.Repositori)
}

var semuaSkenario = []skenario{
	{"rincian awal", skenarioBukaRincianAwal},
	{"kebidanan", skenarioKebidanan},
	{"BPJS", skenarioBPJS},
	{"manual", skenarioManual},
	{"obat", skenarioObat},
	{"bayar", skenarioBayar},
	{"total nol", skenarioTotalNol},
	{"obat berubah sebelum bayar", skenarioObatBerubahSebelumBayar},
	{"bayar serentak", skenarioBayarSerentak},
	{"nomor unik serentak", skenarioNomorUnikSerentak},
	{"antrean", skenarioAntrean},
	{"batal dan bayar ulang", skenarioBatalBayarUlang},
	{"rekap kas", skenarioRekapKas},
	{"batal serentak", skenarioBatalSerentak},
	{"bayar versi lama versus batal", skenarioBayarVersusBatal},
}

func TestLayananMemori(t *testing.T) {
	for _, s := range semuaSkenario {
		t.Run(s.nama, func(t *testing.T) { s.fn(t, tagihan.NewMemori()) })
	}
}

// Rincian yang sudah sangat besar (banyak paket obat) tidak dapat tumbuh lagi, tetapi tetap dapat dikurangi Kasir.
func TestRincianBesarHanyaBolehMenyusut(t *testing.T) {
	repo := tagihan.NewMemori()
	e := baru(t, repo)
	r := e.siap(t)
	var besar []tagihan.Item
	for i := 0; i < 251; i++ {
		besar = append(besar, tagihan.Item{Kode: "P.1", Uraian: "Paket", Satuan: "Per Resep", Tarif: 15000, Qty: 1, Jumlah: 15000, Asal: tagihan.AsalObat, Ref: fmt.Sprintf("O%d", i+1)})
	}
	if _, _, err := repo.Buka(ctx, tagihan.Tagihan{RawatID: r.ID, Unit: e.u.ID, PasienID: r.PasienID, Penjamin: tagihan.PenjaminUmum, Status: tagihan.StatusBelum,
		Items: append([]tagihan.Item{{Kode: "E.1", Uraian: "Administrasi", Tarif: 25000, Qty: 1, Jumlah: 25000, Asal: tagihan.AsalOtomatis}}, besar...), Total: 25000 + 251*15000, Dibuka: e.sekarang()}); err != nil {
		t.Fatal(err)
	}
	tg, _, _ := e.ly.Ambil(ctx, e.u.ID, r.ID)
	if _, err := e.ly.TambahManual(ctx, e.u.ID, r.ID, tg.Versi, "E.7", 1, kasir()); !errors.Is(err, tagihan.ErrBanyakBaris) {
		t.Fatalf("tambah pada rincian besar: err = %v, want ErrBanyakBaris", err)
	}
	if tg, err := e.ly.Hapus(ctx, e.u.ID, r.ID, tg.Versi, 0, kasir()); err != nil || len(tg.Items) != 251 {
		t.Errorf("hapus baris otomatis pada rincian besar: baris %d err %v", len(tg.Items), err)
	}
}

// ---------- hook pemulangan ----------

type repoGagal struct{ panik bool }

func (r repoGagal) gagal() error {
	if r.panik {
		panic("repositori rusak")
	}
	return errors.New("database tidak tersedia")
}
func (r repoGagal) Ambil(context.Context, string) (tagihan.Tagihan, bool, error) {
	return tagihan.Tagihan{}, false, r.gagal()
}
func (r repoGagal) Unit(context.Context, string, []string) (map[string]tagihan.Tagihan, error) {
	return nil, r.gagal()
}
func (r repoGagal) Buka(context.Context, tagihan.Tagihan) (tagihan.Tagihan, bool, error) {
	return tagihan.Tagihan{}, false, r.gagal()
}
func (r repoGagal) Ubah(context.Context, string, func(*tagihan.Tagihan, tagihan.Penomor) error, *tagihan.EfekDokumen) (tagihan.Tagihan, error) {
	return tagihan.Tagihan{}, r.gagal()
}
func (r repoGagal) PastikanTerdaftar(context.Context, string, *tagihan.EfekDokumen) (tagihan.Tagihan, error) {
	return tagihan.Tagihan{}, r.gagal()
}
func (r repoGagal) PerNomor(context.Context, string, string) (tagihan.Tagihan, bool, error) {
	return tagihan.Tagihan{}, false, r.gagal()
}
func (r repoGagal) Hari(context.Context, string, time.Time, time.Time) (tagihan.HariKas, error) {
	return tagihan.HariKas{}, r.gagal()
}

// Kegagalan atau panik saat membuka tagihan tidak pernah menggagalkan pemulangan klinis, dan hook sebelumnya tetap jalan.
func TestSetelahPulangTidakMenggagalkanPemulangan(t *testing.T) {
	for nama, repo := range map[string]tagihan.Repositori{"galat": repoGagal{}, "panik": repoGagal{panik: true}} {
		t.Run(nama, func(t *testing.T) {
			e := baru(t, repo)
			sebelumnya := 0
			e.inap.SetelahPulang = e.ly.SetelahPulang(func(ranap.Rawat) { sebelumnya++ })
			r := e.rawatan(t, "P-0008", "UMUM", false)
			e.pulang(t, r.ID, wib(2027, 3, 2, 10)) // e.pulang gagal-uji bila Pulangkan mengembalikan galat
			got, _ := e.inap.Get(r.ID)
			if got.Pulang == nil {
				t.Fatal("pasien tidak terpulangkan")
			}
			if sebelumnya != 1 {
				t.Errorf("hook sebelumnya dipanggil %d kali, want 1", sebelumnya)
			}
		})
	}
}

// Hook membuka tagihan saat pulang dengan jejak bertanda Puskesmas rawatan; pembukaan kedua oleh Kasir idempoten.
func TestSetelahPulangMembukaTagihanDenganJejakPuskesmas(t *testing.T) {
	e := baru(t, tagihan.NewMemori())
	am := audit.NewMemori()
	e.lk.SetAudit(am)
	e.inap.SetelahPulang = e.ly.SetelahPulang(nil)
	r := e.rawatan(t, "P-0008", "UMUM", false)
	e.pulang(t, r.ID, wib(2027, 3, 2, 10))
	tg, ada, err := e.ly.Ambil(ctx, e.u.ID, r.ID)
	if err != nil || !ada || tg.Status != tagihan.StatusBelum || tg.Versi != 1 {
		t.Fatalf("tagihan setelah pulang = %+v ada %v err %v", tg, ada, err)
	}
	jejak, err := am.Terbaru(ctx, e.u.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	ditemukan := false
	for _, j := range jejak {
		if j.Aksi == "CREATE tagihan rawat inap" {
			ditemukan = true
			if j.FacilityID != e.u.ID || j.Peran != "sistem" {
				t.Errorf("jejak = %+v, want Puskesmas %s dan peran sistem", j, e.u.ID)
			}
		}
	}
	if !ditemukan {
		t.Error("jejak CREATE tagihan rawat inap tidak tampil pada jejak Puskesmas")
	}
	if again, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir()); err != nil || again.Versi != 1 {
		t.Errorf("Buka kedua = %+v err %v", again, err)
	}
}

// ---------- mulai berlaku ----------

func TestRawatanSebelumMulaiBerlakuTidakDitagih(t *testing.T) {
	e := baru(t, tagihan.NewMemori())
	e.atur(wib(2026, 12, 29, 9))
	lama := e.rawatan(t, "P-0008", "UMUM", false)
	e.pulang(t, lama.ID, wib(2026, 12, 31, 23)) // sehari sebelum berlaku
	e.atur(wib(2027, 1, 1, 9))
	baruan := e.rawatan(t, "P-0009", "UMUM", false)
	e.pulang(t, baruan.ID, wib(2027, 1, 1, 0)) // tepat awal hari berlaku

	d, err := e.ly.Antrean(ctx, e.u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Menunggu) != 1 || d.Menunggu[0].R.ID != baruan.ID {
		t.Fatalf("antrean = %+v, want hanya rawatan yang dipulangkan sejak 1 Jan 2027", d.Menunggu)
	}
	if _, err := e.ly.Buka(ctx, e.u.ID, lama.ID, kasir()); !errors.Is(err, tagihan.ErrSebelumBerlaku) {
		t.Errorf("Buka rawatan lama: err = %v, want ErrSebelumBerlaku", err)
	}
	// Tanpa tagihan terbuka tidak ada yang dapat dibayar.
	if _, err := e.ly.Bayar(ctx, e.u.ID, lama.ID, 1, tagihan.MetodeTunai, kasir()); !errors.Is(err, tagihan.ErrTidakAda) {
		t.Errorf("Bayar rawatan lama tanpa tagihan: err = %v, want ErrTidakAda", err)
	}
	if _, err := e.ly.Buka(ctx, e.u.ID, baruan.ID, kasir()); err != nil {
		t.Errorf("Buka rawatan pada hari berlaku: %v", err)
	}
}

// ---------- kunjungan asal hilang ----------

type penyimpanRawat struct{ rawat []ranap.Rawat }

func (p penyimpanRawat) Simpan(context.Context, ranap.Rawat) error { return nil }
func (p penyimpanRawat) Muat(context.Context, time.Time) ([]ranap.Rawat, error) {
	return p.rawat, nil
}
func (p penyimpanRawat) NomorTerakhir(context.Context) (int, error)       { return 1, nil }
func (p penyimpanRawat) SimpanKlaim(context.Context, ranap.Klaim) error   { return nil }
func (p penyimpanRawat) MuatKlaim(context.Context) ([]ranap.Klaim, error) { return nil, nil }
func (p penyimpanRawat) SimpanTriase(context.Context, ranap.CatatTriase, time.Time) error {
	return nil
}
func (p penyimpanRawat) MuatTriase(context.Context, time.Time) ([]ranap.CatatTriase, error) {
	return nil, nil
}

// Kunjungan asal yang tidak ditemukan menolak pembukaan (penjamin tidak dapat ditentukan), tidak diam-diam menjadi Umum.
func TestBukaMenolakBilaKunjunganAsalHilang(t *testing.T) {
	e := baru(t, tagihan.NewMemori())
	e.atur(wib(2027, 3, 9, 9))
	hilang := ranap.Rawat{ID: "R-0099", Nomor: 99, Unit: e.u.ID, PasienID: "P-0008", AsalVID: "V-TAK-ADA", Masuk: wib(2027, 3, 7, 9),
		Pulang: &ranap.Pulang{Waktu: wib(2027, 3, 8, 9), Cara: "SEMBUH"}}
	if err := e.inap.PakaiPenyimpan(ctx, penyimpanRawat{rawat: []ranap.Rawat{hilang}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ly.Buka(ctx, e.u.ID, "R-0099", kasir()); !errors.Is(err, tagihan.ErrAsalTakAda) {
		t.Fatalf("err = %v, want ErrAsalTakAda", err)
	}
	if _, ada, _ := e.ly.Ambil(ctx, e.u.ID, "R-0099"); ada {
		t.Error("tagihan terbuka walau penjamin tidak dapat ditentukan")
	}
}

// Panik pada hook sebelumnya tidak melewatkan pembukaan tagihan.
func TestSetelahPulangPanikHookSebelumnyaTetapMembukaTagihan(t *testing.T) {
	e := baru(t, tagihan.NewMemori())
	e.inap.SetelahPulang = e.ly.SetelahPulang(func(ranap.Rawat) { panic("hook SATUSEHAT rusak") })
	r := e.rawatan(t, "P-0008", "UMUM", false)
	e.pulang(t, r.ID, wib(2027, 3, 2, 10))
	if _, ada, _ := e.ly.Ambil(ctx, e.u.ID, r.ID); !ada {
		t.Error("tagihan tidak dibuka setelah hook sebelumnya panik")
	}
}

// Repositori yang macet tidak menahan pemulangan lebih dari batas waktu hook.
type repoMacet struct{ repoGagal }

func (repoMacet) Ambil(c context.Context, _ string) (tagihan.Tagihan, bool, error) {
	<-c.Done()
	return tagihan.Tagihan{}, false, fmt.Errorf("repositori macet: %w", c.Err())
}

func TestSetelahPulangBerhentiPadaBatasWaktu(t *testing.T) {
	e := baru(t, repoMacet{})
	e.inap.SetelahPulang = e.ly.SetelahPulang(nil)
	r := e.rawatan(t, "P-0008", "UMUM", false)
	mulai := time.Now()
	e.pulang(t, r.ID, wib(2027, 3, 2, 10))
	if d := time.Since(mulai); d > 10*time.Second {
		t.Errorf("pemulangan menunggu repositori macet %v", d)
	}
	if got, _ := e.inap.Get(r.ID); got.Pulang == nil {
		t.Error("pasien tidak terpulangkan")
	}
}

// Rawatan tanpa kunjungan asal: hook mencatat galat tanpa menggagalkan pemulangan, dan baris ditandai di daftar Kasir.
func TestKunjunganAsalHilangDitandaiDiDaftar(t *testing.T) {
	e := baru(t, tagihan.NewMemori())
	e.atur(wib(2027, 3, 9, 9))
	hilang := ranap.Rawat{ID: "R-0098", Nomor: 98, Unit: e.u.ID, PasienID: "P-0008", AsalVID: "V-TAK-ADA", Masuk: wib(2027, 3, 7, 9),
		Pulang: &ranap.Pulang{Waktu: wib(2027, 3, 8, 9), Cara: "SEMBUH"}}
	if err := e.inap.PakaiPenyimpan(ctx, penyimpanRawat{rawat: []ranap.Rawat{hilang}}); err != nil {
		t.Fatal(err)
	}
	e.ly.SetelahPulang(nil)(hilang) // tidak boleh panik atau membuka tagihan
	d, err := e.ly.Antrean(ctx, e.u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Menunggu) != 1 || d.Menunggu[0].Masalah != tagihan.ErrAsalTakAda.Error() || d.Menunggu[0].T != nil {
		t.Errorf("antrean = %+v, want satu baris bertanda masalah kunjungan asal", d.Menunggu)
	}
}

// Menggeser tanggal mulai berlaku ke depan tidak mengunci tagihan yang sudah terbuka: tetap dapat diubah dan dibayar.
func TestTagihanTerbukaTetapDapatDibayarBilaMulaiBerlakuDigeser(t *testing.T) {
	e := baru(t, tagihan.NewMemori())
	r := e.siap(t)
	tg, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	if err != nil {
		t.Fatal(err)
	}
	e.ly.Aturan.MulaiBerlaku = wib(2027, 6, 1, 0) // go-live digeser setelah tagihan terbuka
	if d, _ := e.ly.Antrean(ctx, e.u.ID); len(d.Menunggu) != 1 || d.Menunggu[0].T == nil {
		t.Errorf("tagihan yang sudah terbuka harus tetap tampil di daftar: %+v", d.Menunggu)
	}
	tg, err = e.ly.TambahManual(ctx, e.u.ID, r.ID, tg.Versi, "E.7", 1, kasir())
	if err != nil {
		t.Fatalf("ubah tagihan terbuka: %v", err)
	}
	if _, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir()); err != nil {
		t.Errorf("bayar tagihan terbuka: %v", err)
	}
}
