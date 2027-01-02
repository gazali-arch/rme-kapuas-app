package tagihan_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/dokumen"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/tagihan"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// jamBayar adalah jam aplikasi untuk uji yang membayar lalu membatalkan di hari yang sama. PostgreSQL memakai jam database
// sebagai waktu bayar resmi, jadi jam aplikasi harus jam dinding; memori memakai jam tetap.
func jamBayar(repo tagihan.Repositori) time.Time {
	if _, pg := repo.(*tagihan.Postgres); pg {
		return time.Now()
	}
	return wib(2027, 3, 8, 14)
}

func (e *lingkungan) nomor(n int) string { return tagihan.FormatNomor(e.u.ID, e.sekarang(), n) }

// bayarSiap membuka dan membayar tagihan rawatan r pada jam uji.
func (e *lingkungan) bayarSiap(t *testing.T, repo tagihan.Repositori, rid string) tagihan.Tagihan {
	t.Helper()
	tg, err := e.ly.Buka(ctx, e.u.ID, rid, kasir())
	if err != nil {
		t.Fatal(err)
	}
	e.atur(jamBayar(repo))
	lunas, err := e.ly.Bayar(ctx, e.u.ID, rid, tg.Versi, tagihan.MetodeTunai, kasir())
	if err != nil {
		t.Fatal(err)
	}
	return lunas
}

// ---------- pembatalan dan bayar ulang (memori dan PostgreSQL) ----------

func skenarioBatalBayarUlang(t *testing.T, repo tagihan.Repositori) {
	reg := &registriTiruan{}
	if m, ok := repo.(*tagihan.Memori); ok {
		m.Registri = reg
	}
	e := baru(t, repo)
	r := e.siap(t)
	tg, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	if err != nil {
		t.Fatal(err)
	}
	alasan := "Salah memilih rincian tarif"
	if _, err := e.ly.Batalkan(ctx, e.u.ID, r.ID, tg.Versi, alasan, kasir()); !errors.Is(err, tagihan.ErrBukanLunas) {
		t.Errorf("batal sebelum lunas: err = %v, want ErrBukanLunas", err)
	}
	e.atur(jamBayar(repo))
	lunas, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir())
	if err != nil {
		t.Fatal(err)
	}
	no1 := lunas.NomorKuitansi
	if no1 != e.nomor(1) || !e.ly.BisaBatal(lunas) {
		t.Fatalf("lunas = %+v, want nomor %s dan bisa batal", lunas, e.nomor(1))
	}
	if _, ok := repo.(*tagihan.Memori); ok && (reg.status[e.u.ID+"|"+no1] != "SAH" || reg.terbit != 1) {
		t.Errorf("registri setelah bayar = %v", reg.status)
	}

	// Penolakan: alasan tidak sah, versi usang, Puskesmas lain.
	for nama, a := range map[string]string{"pendek": "salah", "kosong": "   ", "panjang": strings.Repeat("x", 201)} {
		if _, err := e.ly.Batalkan(ctx, e.u.ID, r.ID, lunas.Versi, a, kasir()); !errors.Is(err, tagihan.ErrAlasanBatal) {
			t.Errorf("alasan %s: err = %v, want ErrAlasanBatal", nama, err)
		}
	}
	if _, err := e.ly.Batalkan(ctx, e.u.ID, r.ID, lunas.Versi-1, alasan, kasir()); !errors.Is(err, tagihan.ErrBasi) {
		t.Errorf("versi usang: err = %v, want ErrBasi", err)
	}
	if _, err := e.ly.Batalkan(ctx, "pkm-barimba", r.ID, lunas.Versi, alasan, kasir()); !errors.Is(err, tagihan.ErrTidakAda) {
		t.Errorf("lintas unit: err = %v, want ErrTidakAda", err)
	}

	// Batal pertama.
	buka, err := e.ly.Batalkan(ctx, e.u.ID, r.ID, lunas.Versi, alasan, audit.Pelaku{Username: "kasir.uji", Peran: "loket_kasir"})
	if err != nil {
		t.Fatal(err)
	}
	if buka.Status != tagihan.StatusBelum || buka.NomorKuitansi != "" || !buka.Dibayar.IsZero() || buka.Versi != lunas.Versi+1 || buka.Total != lunas.Total ||
		len(buka.Batal) != 1 || buka.Batal[0].NomorKuitansi != no1 || buka.Batal[0].Total != lunas.Total || buka.Batal[0].Alasan != alasan ||
		buka.Batal[0].OlehNama != "kasir.uji" || len(buka.Batal[0].Items) != len(lunas.Items) {
		t.Fatalf("setelah batal = %+v", buka)
	}
	if reg.status != nil && reg.status[e.u.ID+"|"+no1] != "DIBATALKAN" {
		t.Errorf("registri setelah batal = %v", reg.status)
	}
	if _, err := e.ly.Batalkan(ctx, e.u.ID, r.ID, buka.Versi, alasan, kasir()); !errors.Is(err, tagihan.ErrBukanLunas) {
		t.Errorf("batal dua kali: err = %v, want ErrBukanLunas", err)
	}
	if _, ada, _ := e.ly.PerNomor(ctx, e.u.ID, no1); ada {
		t.Error("nomor yang dibatalkan masih ditemukan sebagai kuitansi aktif")
	}

	// Revisi, bayar ulang dengan nomor baru, lalu batalkan lagi di hari yang sama.
	rev, err := e.ly.TambahManual(ctx, e.u.ID, r.ID, buka.Versi, "E.7", 1, kasir())
	if err != nil {
		t.Fatal(err)
	}
	lunas2, err := e.ly.Bayar(ctx, e.u.ID, r.ID, rev.Versi, tagihan.MetodeQRIS, kasir())
	if err != nil {
		t.Fatal(err)
	}
	no2 := lunas2.NomorKuitansi
	if no2 != e.nomor(2) || no2 == no1 || lunas2.Total != lunas.Total+800000 || len(lunas2.Batal) != 1 {
		t.Fatalf("bayar ulang = %+v, want nomor %s", lunas2, e.nomor(2))
	}
	if got, ada, _ := e.ly.PerNomor(ctx, e.u.ID, no2); !ada || got.RawatID != r.ID {
		t.Errorf("nomor baru tidak ditemukan: %+v %v", got, ada)
	}
	if _, ada, _ := e.ly.PerNomor(ctx, "pkm-barimba", no2); ada {
		t.Error("nomor ditemukan di Puskesmas lain")
	}
	buka2, err := e.ly.Batalkan(ctx, e.u.ID, r.ID, lunas2.Versi, "Salah metode bayar", kasir())
	if err != nil || len(buka2.Batal) != 2 || buka2.Batal[0].NomorKuitansi != no1 || buka2.Batal[1].NomorKuitansi != no2 {
		t.Fatalf("batal kedua = %+v err %v", buka2, err)
	}
	lunas3, err := e.ly.Bayar(ctx, e.u.ID, r.ID, buka2.Versi, tagihan.MetodeTunai, kasir())
	if err != nil || lunas3.NomorKuitansi != e.nomor(3) || len(lunas3.Batal) != 2 {
		t.Fatalf("bayar ketiga = %+v err %v", lunas3, err)
	}

	// Lewat hari pembayaran (WIB): ditolak pra-cek aplikasi; database juga menolak (diuji terpisah di PostgreSQL).
	e.atur(e.sekarang().Add(26 * time.Hour))
	if e.ly.BisaBatal(lunas3) {
		t.Error("BisaBatal benar pada hari berikutnya")
	}
	if _, err := e.ly.Batalkan(ctx, e.u.ID, r.ID, lunas3.Versi, alasan, kasir()); !errors.Is(err, tagihan.ErrBukanHariBayar) {
		t.Errorf("batal hari berikutnya: err = %v, want ErrBukanHariBayar", err)
	}
	if got, _, _ := e.ly.Ambil(ctx, e.u.ID, r.ID); got.Status != tagihan.StatusLunas || got.NomorKuitansi != lunas3.NomorKuitansi {
		t.Errorf("tagihan berubah setelah penolakan: %+v", got)
	}
}

// ---------- rekap kas ----------

func skenarioRekapKas(t *testing.T, repo tagihan.Repositori) {
	e := baru(t, repo)
	e.lk.SetSumberPenerimaan(e.ly)
	now := time.Now()
	e.atur(now)
	pulangSekarang := func(rid string) { e.pulang(t, rid, now) }

	// A: lunas Tunai. B: lunas QRIS, dibatalkan, lunas ulang, dibatalkan lagi, direvisi, lunas Tunai (dua batal dalam sehari).
	// C: BPJS aktif (DITANGGUNG_JKN). D: belum dibayar.
	a, b, c, d := e.rawatan(t, "P-0008", "UMUM", false), e.rawatan(t, "P-0009", "UMUM", false), e.rawatan(t, "P-0001", "BPJS", false), e.rawatan(t, "P-0010", "UMUM", false)
	for _, r := range []string{a.ID, b.ID, c.ID, d.ID} {
		pulangSekarang(r)
	}
	ta, _ := e.ly.Buka(ctx, e.u.ID, a.ID, kasir())
	if _, err := e.ly.Bayar(ctx, e.u.ID, a.ID, ta.Versi, tagihan.MetodeTunai, kasir()); err != nil {
		t.Fatal(err)
	}
	tb, _ := e.ly.Buka(ctx, e.u.ID, b.ID, kasir())
	l1, err := e.ly.Bayar(ctx, e.u.ID, b.ID, tb.Versi, tagihan.MetodeQRIS, kasir())
	if err != nil {
		t.Fatal(err)
	}
	b1, err := e.ly.Batalkan(ctx, e.u.ID, b.ID, l1.Versi, "Salah hitung hari rawat", kasir())
	if err != nil {
		t.Fatal(err)
	}
	l2, err := e.ly.Bayar(ctx, e.u.ID, b.ID, b1.Versi, tagihan.MetodeQRIS, kasir())
	if err != nil {
		t.Fatal(err)
	}
	b2, err := e.ly.Batalkan(ctx, e.u.ID, b.ID, l2.Versi, "Salah metode bayar", kasir())
	if err != nil {
		t.Fatal(err)
	}
	rev, err := e.ly.TambahManual(ctx, e.u.ID, b.ID, b2.Versi, "E.7", 1, kasir())
	if err != nil {
		t.Fatal(err)
	}
	l3, err := e.ly.Bayar(ctx, e.u.ID, b.ID, rev.Versi, tagihan.MetodeTunai, kasir())
	if err != nil {
		t.Fatal(err)
	}
	tc, err := e.ly.Buka(ctx, e.u.ID, c.ID, kasir())
	if err != nil || tc.Status != tagihan.StatusJKN {
		t.Fatalf("C = %+v err %v", tc, err)
	}
	if _, err := e.ly.Buka(ctx, e.u.ID, d.ID, kasir()); err != nil {
		t.Fatal(err)
	}
	// Satu pembayaran rawat jalan untuk memastikan gabungan.
	kj, err := e.lk.DaftarKunjungan(e.u, "P-0004", "UMUM", "dr. Contoh A", "UMUM", "Sakit", kasir())
	if err != nil {
		t.Fatal(err)
	}
	if err := e.lk.Bayar(e.u, kj.ID, "Tunai", kasir()); err != nil {
		t.Fatal(err)
	}

	hari := time.Date(now.In(loket.WIB).Year(), now.In(loket.WIB).Month(), now.In(loket.WIB).Day(), 0, 0, 0, 0, loket.WIB)
	rk, err := e.lk.RekapLengkap(ctx, e.u, hari)
	if err != nil {
		t.Fatal(err)
	}
	const dasar = 175000 // E.1 25.000 + E.2 75.000 + E.3 75.000 (satu hari rawat)
	ranap := dasar + (dasar + 800000)
	if rk.TotalLunas != 10000+ranap {
		t.Errorf("TotalLunas = %d, want %d (batal, JKN, dan belum dibayar bukan kas)", rk.TotalLunas, 10000+ranap)
	}
	if len(rk.PerSumber) != 2 || rk.PerSumber[0] != (loket.SumberRekap{Nama: loket.SumberRawatJalan, Jumlah: 1, Total: 10000}) ||
		rk.PerSumber[1] != (loket.SumberRekap{Nama: "Rawat inap", Jumlah: 2, Total: ranap}) {
		t.Errorf("PerSumber = %+v", rk.PerSumber)
	}
	if rk.Metode[0].Total != 10000+ranap || rk.Metode[1].Total != 0 {
		t.Errorf("metode = %+v, want semua Tunai (kuitansi QRIS sudah dibatalkan)", rk.Metode)
	}
	if !rk.JKNAda || rk.JKNRanap != 1 {
		t.Errorf("JKN = %v %d, want 1 (informasi)", rk.JKNAda, rk.JKNRanap)
	}
	nomorKuitansi := map[string]string{}
	for _, k := range rk.Kuitansi {
		nomorKuitansi[k.Nomor] = k.Sumber
	}
	if len(rk.Kuitansi) != 3 || nomorKuitansi[l3.NomorKuitansi] != "Rawat inap" || nomorKuitansi[l1.NomorKuitansi] != "" || nomorKuitansi[l2.NomorKuitansi] != "" {
		t.Errorf("kuitansi = %+v", rk.Kuitansi)
	}
	var batal []string
	for _, k := range rk.Batal {
		if k.Sumber != "Rawat inap" || k.Total != dasar {
			t.Errorf("batal = %+v", k)
		}
		batal = append(batal, k.Nomor)
	}
	urut := len(batal) == 2 && (batal[0] == l1.NomorKuitansi && batal[1] == l2.NomorKuitansi || batal[0] == l2.NomorKuitansi && batal[1] == l1.NomorKuitansi)
	if !urut {
		t.Errorf("batal = %v, want kedua pembatalan B (satu tagihan batal dua kali dalam sehari)", batal)
	}
	for _, tr := range rk.Tarif {
		if tr.Kode == "E.7" && (tr.JumlahItem != 1 || tr.Total != 800000) {
			t.Errorf("E.7 = %+v", tr)
		}
	}
	for _, kl := range rk.Kelompok {
		if kl.Nama == "Pelayanan Rawat Inap" && kl.Total != ranap {
			t.Errorf("kelompok rawat inap = %d, want %d", kl.Total, ranap)
		}
	}
	// Hari lain kosong.
	if rk2, err := e.lk.RekapLengkap(ctx, e.u, hari.AddDate(0, 0, -1)); err != nil || rk2.TotalLunas != 0 || rk2.JKNRanap != 0 || len(rk2.Batal) != 0 {
		t.Errorf("rekap kemarin = %+v err %v", rk2, err)
	}
	// Puskesmas lain tidak melihat apa pun.
	if rk3, err := e.lk.RekapLengkap(ctx, e.lk.UnitByID("pkm-palingkau"), hari); err != nil || rk3.PerSumber[1].Total != 0 || rk3.JKNRanap != 0 {
		t.Errorf("rekap unit lain = %+v err %v", rk3.PerSumber, err)
	}
}

// ---------- rekap: batas hari WIB ----------

// Pembayaran pukul 23.59 WIB dan 00.00 WIB berikutnya jatuh di hari berbeda; 17.30 UTC sudah hari berikutnya menurut WIB;
// JKN dihitung menurut tanggal dibuka pada hari WIB yang sama.
func TestPenerimaanBatasHariWIB(t *testing.T) {
	e := baru(t, tagihan.NewMemori())
	hari := func(d int) (time.Time, time.Time) {
		a := wib(2027, 3, d, 0)
		return a, a.AddDate(0, 0, 1)
	}
	a := e.rawatan(t, "P-0008", "UMUM", false)
	b := e.rawatan(t, "P-0009", "UMUM", false)
	j := e.rawatan(t, "P-0001", "BPJS", false)
	e.pulang(t, a.ID, wib(2027, 3, 8, 22))
	e.pulang(t, b.ID, wib(2027, 3, 8, 22))
	e.pulang(t, j.ID, time.Date(2027, 3, 8, 16, 59, 0, 0, time.UTC)) // 23.59 WIB tanggal 8
	ta, _ := e.ly.Buka(ctx, e.u.ID, a.ID, kasir())
	tb, _ := e.ly.Buka(ctx, e.u.ID, b.ID, kasir())
	e.atur(time.Date(2027, 3, 8, 16, 59, 30, 0, time.UTC)) // 23.59 WIB tanggal 8
	if _, err := e.ly.Bayar(ctx, e.u.ID, a.ID, ta.Versi, tagihan.MetodeTunai, kasir()); err != nil {
		t.Fatal(err)
	}
	tj, _ := e.ly.Buka(ctx, e.u.ID, j.ID, kasir())        // dibuka 23.59 WIB tanggal 8
	e.atur(time.Date(2027, 3, 8, 17, 30, 0, 0, time.UTC)) // 00.30 WIB tanggal 9
	if _, err := e.ly.Bayar(ctx, e.u.ID, b.ID, tb.Versi, tagihan.MetodeTunai, kasir()); err != nil {
		t.Fatal(err)
	}
	if tj.Status != tagihan.StatusJKN {
		t.Fatalf("J = %+v", tj)
	}
	d8a, d8b := hari(8)
	p8, err := e.ly.Penerimaan(ctx, e.u.ID, d8a, d8b)
	if err != nil || len(p8.Lunas) != 1 || p8.Lunas[0].Total != 1075000 || p8.JKN != 1 {
		t.Errorf("tanggal 8 = %+v err %v, want 1 lunas dan 1 JKN", p8, err)
	}
	d9a, d9b := hari(9)
	p9, err := e.ly.Penerimaan(ctx, e.u.ID, d9a, d9b)
	if err != nil || len(p9.Lunas) != 1 || p9.JKN != 0 {
		t.Errorf("tanggal 9 = %+v err %v, want 1 lunas (00.30 WIB) dan 0 JKN", p9, err)
	}
	// Pembatalan 00.10 WIB tanggal 9 masuk tanggal 9, bukan 8.
	e.atur(time.Date(2027, 3, 8, 17, 40, 0, 0, time.UTC))
	tgb, _, _ := e.ly.Ambil(ctx, e.u.ID, b.ID)
	if _, err := e.ly.Batalkan(ctx, e.u.ID, b.ID, tgb.Versi, "Salah hitung hari rawat", kasir()); err != nil {
		t.Fatal(err)
	}
	p8, _ = e.ly.Penerimaan(ctx, e.u.ID, d8a, d8b)
	p9, _ = e.ly.Penerimaan(ctx, e.u.ID, d9a, d9b)
	if len(p8.Batal) != 0 || len(p9.Batal) != 1 || len(p9.Lunas) != 0 {
		t.Errorf("setelah batal: tanggal 8 %d batal, tanggal 9 %d batal %d lunas", len(p8.Batal), len(p9.Batal), len(p9.Lunas))
	}
}

// ---------- mode lokal tanpa registri dan tanpa Penerbit ----------

// Memori tanpa registri dan Layanan tanpa Penerbit (mode staging tanpa database): bayar, batal, rekap, PerNomor tidak panik.
func TestMemoriTanpaRegistriTidakPanik(t *testing.T) {
	repo := tagihan.NewMemori()
	e := baru(t, repo)
	e.ly.Penerbit = nil
	e.lk.SetSumberPenerimaan(e.ly)
	r := e.siap(t)
	e.atur(wib(2027, 3, 8, 14))
	lunas := e.bayarSiap(t, repo, r.ID)
	if _, ada, err := e.ly.PerNomor(ctx, e.u.ID, lunas.NomorKuitansi); err != nil || !ada {
		t.Errorf("PerNomor = %v %v", ada, err)
	}
	if len(e.ly.LunasMemori()) != 1 {
		t.Errorf("LunasMemori = %d", len(e.ly.LunasMemori()))
	}
	if _, err := e.ly.Batalkan(ctx, e.u.ID, r.ID, lunas.Versi, "Salah hitung hari rawat", kasir()); err != nil {
		t.Fatalf("batal tanpa registri: %v", err)
	}
	rk, err := e.lk.RekapLengkap(ctx, e.u, wib(2027, 3, 8, 0))
	if err != nil || rk.TotalLunas != 0 || len(rk.Batal) != 1 {
		t.Errorf("rekap = %+v err %v", rk, err)
	}
	if _, err := e.lk.RekapLengkap(ctx, e.lk.UnitByID("pkm-palingkau"), wib(2027, 3, 8, 0)); err != nil {
		t.Errorf("rekap unit lain: %v", err)
	}
}

// ---------- registri gagal membatalkan perubahan (Memori dengan registri tiruan) ----------

func TestMemoriRegistriGagalMembatalkanPerubahan(t *testing.T) {
	repo, reg := tagihan.NewMemori(), &registriTiruan{}
	repo.Registri = reg
	e := baru(t, repo)
	r := e.siap(t)
	tg, _ := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	e.atur(wib(2027, 3, 8, 14))

	reg.gagalTerbit = true
	if _, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir()); !errors.Is(err, tagihan.ErrRegistri) {
		t.Fatalf("bayar saat registri gagal: err = %v, want ErrRegistri", err)
	}
	if got, _, _ := e.ly.Ambil(ctx, e.u.ID, r.ID); got.Status != tagihan.StatusBelum || got.NomorKuitansi != "" || got.Versi != tg.Versi {
		t.Fatalf("tagihan berubah walau registri gagal: %+v", got)
	}
	reg.gagalTerbit = false
	lunas, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir())
	if err != nil || lunas.NomorKuitansi != e.nomor(1) {
		t.Fatalf("bayar setelah pulih = %+v err %v, want nomor %s (nomor tidak hangus oleh kegagalan)", lunas, err, e.nomor(1))
	}

	reg.gagalBatal = true
	if _, err := e.ly.Batalkan(ctx, e.u.ID, r.ID, lunas.Versi, "Salah hitung hari rawat", kasir()); !errors.Is(err, tagihan.ErrRegistri) {
		t.Fatalf("batal saat registri gagal: err = %v, want ErrRegistri", err)
	}
	if got, _, _ := e.ly.Ambil(ctx, e.u.ID, r.ID); got.Status != tagihan.StatusLunas || got.NomorKuitansi != lunas.NomorKuitansi || len(got.Batal) != 0 {
		t.Fatalf("tagihan berubah walau registri gagal: %+v", got)
	}
	if reg.status[e.u.ID+"|"+lunas.NomorKuitansi] != "SAH" {
		t.Errorf("registri berubah walau gagal: %v", reg.status)
	}
}

// ---------- verifikasi publik KWR (Pemeriksa) ----------

// registriMemori adalah dokumen.Registri sederhana untuk uji verifikasi: idempoten per kode, UbahStatus untuk semua kode satu nomor.
type registriMemori struct {
	mu    sync.Mutex
	baris map[string]*dokumen.Terdaftar
}

func (r *registriMemori) Daftarkan(_ context.Context, rg dokumen.Ringkasan, terbit time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.baris == nil {
		r.baris = map[string]*dokumen.Terdaftar{}
	}
	if _, ada := r.baris[rg.Info.Kode]; ada {
		return nil
	}
	if rg.Status == "" {
		rg.Status = dokumen.StatusSah
	}
	rg.Info.Status = rg.Status
	r.baris[rg.Info.Kode] = &dokumen.Terdaftar{Ringkasan: rg, Terbit: terbit}
	return nil
}

func (r *registriMemori) CariKode(_ context.Context, kode string) (dokumen.Terdaftar, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ada := r.baris[kode]
	if !ada {
		return dokumen.Terdaftar{}, false, nil
	}
	return *x, true, nil
}

func (r *registriMemori) UbahStatus(_ context.Context, jenis, nomor, unit, status, alasan string, _ time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var n int64
	for _, x := range r.baris {
		if x.Jenis == jenis && x.Info.Nomor == nomor && x.Unit == unit && x.Status == dokumen.StatusSah {
			x.Status, x.Info.Status, x.Alasan = status, status, alasan
			n++
		}
	}
	return n, nil
}

// skenarioVerifikasi: KWR sah membuka rincian dengan PIN; setelah batal statusnya DIBATALKAN dan PIN tidak membuka rincian;
// setelah bayar ulang nomor lama tetap DIBATALKAN tanpa rincian tagihan baru, sedangkan kode baru sah dengan rincian barunya.
func skenarioVerifikasi(t *testing.T, repo tagihan.Repositori, reg dokumen.Registri) {
	pen := dokumen.NewPenanda([]byte("kunci-uji-kuitansi-ranap-32-byte"))
	e := baru(t, repo)
	e.ly.Penerbit = dokumen.PenerbitKuitansiRanap(pen)
	if m, ok := repo.(*tagihan.Memori); ok {
		m.Registri = dokumen.RegistriKuitansiRanap{Reg: reg}
	}
	pem := &dokumen.Pemeriksa{Pen: pen, Lk: e.lk, Inap: e.inap, Tagihan: e.ly, Reg: reg, Now: e.sekarang}
	r := e.siap(t)
	tg, _ := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	e.atur(jamBayar(repo))
	lunas, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir())
	if err != nil {
		t.Fatal(err)
	}
	no1 := lunas.NomorKuitansi
	kode1, pin1 := pen.Kode(dokumen.JenisKuitansiRanap, no1), pen.PIN(dokumen.JenisKuitansiRanap, no1)
	pasien, _ := e.lk.PasienByID(r.PasienID)

	in, ok, err := pem.Periksa(kode1)
	if err != nil || !ok || !in.Berlaku() || in.Status != dokumen.StatusSah || in.Nomor != no1 || strings.Contains(in.NamaSamar, pasien.Nama) || !strings.Contains(in.NamaSamar, "*") {
		t.Fatalf("KWR sah = %+v ok %v err %v", in, ok, err)
	}
	if _, err := pem.BukaRincian(kode1, "0000"); !errors.Is(err, dokumen.ErrPIN) {
		t.Errorf("PIN salah: err = %v", err)
	}
	det, err := pem.BukaRincian(kode1, pin1)
	if err != nil || len(det.Rincian) == 0 || det.Rincian[0].Nilai != pasien.Nama || !strings.Contains(det.Rincian[3].Nilai, dokumen.Rupiah(lunas.Total)) {
		t.Fatalf("rincian KWR sah = %+v err %v", det, err)
	}

	e.atur(jamBayar(repo))
	buka, err := e.ly.Batalkan(ctx, e.u.ID, r.ID, lunas.Versi, "Salah hitung hari rawat", kasir())
	if err != nil {
		t.Fatal(err)
	}
	in, ok, err = pem.Periksa(kode1)
	if err != nil || !ok || in.Berlaku() || in.Status != dokumen.StatusDibatalkan {
		t.Fatalf("KWR batal = %+v ok %v err %v, want ditemukan dengan status DIBATALKAN (bukan tidak ditemukan)", in, ok, err)
	}
	det, err = pem.BukaRincian(kode1, pin1)
	if !errors.Is(err, dokumen.ErrRincianLuarJendela) || len(det.Rincian) != 0 {
		t.Errorf("rincian KWR batal = %+v err %v, want tanpa rincian", det, err)
	}

	rev, err := e.ly.TambahManual(ctx, e.u.ID, r.ID, buka.Versi, "E.7", 1, kasir())
	if err != nil {
		t.Fatal(err)
	}
	lunas2, err := e.ly.Bayar(ctx, e.u.ID, r.ID, rev.Versi, tagihan.MetodeTunai, kasir())
	if err != nil {
		t.Fatal(err)
	}
	no2 := lunas2.NomorKuitansi
	// Nomor lama sudah tidak ada di tagihan (diganti nomor baru): tetap DIBATALKAN dan tidak membuka rincian tagihan baru.
	in, ok, err = pem.Periksa(kode1)
	if err != nil || !ok || in.Status != dokumen.StatusDibatalkan {
		t.Fatalf("KWR lama setelah bayar ulang = %+v ok %v err %v", in, ok, err)
	}
	det, err = pem.BukaRincian(kode1, pin1)
	if !errors.Is(err, dokumen.ErrRincianLuarJendela) || len(det.Rincian) != 0 || det.NamaSamar != "" {
		t.Errorf("rincian KWR lama setelah bayar ulang = %+v err %v", det, err)
	}
	kode2, pin2 := pen.Kode(dokumen.JenisKuitansiRanap, no2), pen.PIN(dokumen.JenisKuitansiRanap, no2)
	if in, ok, err = pem.Periksa(kode2); err != nil || !ok || in.Status != dokumen.StatusSah {
		t.Fatalf("KWR baru = %+v ok %v err %v", in, ok, err)
	}
	if _, err := pem.BukaRincian(kode2, pin1); !errors.Is(err, dokumen.ErrPIN) {
		t.Errorf("PIN nomor lama dipakai pada kode baru: err = %v, want ErrPIN", err)
	}
	det, err = pem.BukaRincian(kode2, pin2)
	if err != nil || len(det.Rincian) != 4 || !strings.Contains(det.Rincian[3].Nilai, dokumen.Rupiah(lunas2.Total)) {
		t.Errorf("rincian KWR baru = %+v err %v", det, err)
	}
	// Kode tidak dikenal atau berjenis lain: tidak ditemukan, tanpa galat.
	if _, ok, err := pem.Periksa(strings.Repeat("A", 22)); ok || err != nil {
		t.Errorf("kode asing: ok %v err %v", ok, err)
	}
}

func TestVerifikasiKWRMemori(t *testing.T) {
	skenarioVerifikasi(t, tagihan.NewMemori(), &registriMemori{})
}

// Verifikasi KWR di mode tanpa registri (Reg nil): KWR lunas ditemukan lewat pemindaian memori dengan rincian setelah PIN.
func TestVerifikasiKWRTanpaRegistri(t *testing.T) {
	pen := dokumen.NewPenanda([]byte("kunci-uji-kuitansi-ranap-32-byte"))
	repo := tagihan.NewMemori()
	e := baru(t, repo)
	e.ly.Penerbit = dokumen.PenerbitKuitansiRanap(pen)
	pem := &dokumen.Pemeriksa{Pen: pen, Lk: e.lk, Inap: e.inap, Tagihan: e.ly, Now: e.sekarang}
	lunas := e.bayarSiap(t, repo, e.siap(t).ID)
	kode, pin := pen.Kode(dokumen.JenisKuitansiRanap, lunas.NomorKuitansi), pen.PIN(dokumen.JenisKuitansiRanap, lunas.NomorKuitansi)
	in, ok, err := pem.Periksa(kode)
	if err != nil || !ok || !in.Berlaku() {
		t.Fatalf("Periksa = %+v ok %v err %v", in, ok, err)
	}
	if det, err := pem.BukaRincian(kode, pin); err != nil || len(det.Rincian) != 4 {
		t.Errorf("rincian = %+v err %v", det, err)
	}
	// Tanpa registri tidak ada status yang bertahan: setelah dibatalkan KWR tidak ditemukan (sama seperti kuitansi rawat jalan);
	// status DIBATALKAN yang tetap terlihat memerlukan registri (mode produksi).
	e.atur(jamBayar(repo))
	if _, err := e.ly.Batalkan(ctx, e.u.ID, lunas.RawatID, lunas.Versi, "Salah hitung hari rawat", kasir()); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := pem.Periksa(kode); ok || err != nil {
		t.Errorf("KWR batal tanpa registri: ok %v err %v, want tidak ditemukan", ok, err)
	}
	// Pemeriksa tanpa Tagihan tidak panik dan tidak menemukan KWR.
	tanpa := &dokumen.Pemeriksa{Pen: pen, Lk: e.lk, Inap: e.inap, Now: e.sekarang}
	if _, ok, err := tanpa.Periksa(kode); ok || err != nil {
		t.Errorf("tanpa Tagihan: ok %v err %v", ok, err)
	}
}

// repoPantau membungkus Repositori dan mencatat apakah sebuah Ubah sedang berjalan (stand-in untuk transaksi tulis).
type repoPantau struct {
	tagihan.Repositori
	dalam atomic.Bool
}

func (r *repoPantau) Ubah(c context.Context, id string, fn func(*tagihan.Tagihan, tagihan.Penomor) error, efek *tagihan.EfekDokumen) (tagihan.Tagihan, error) {
	r.dalam.Store(true)
	defer r.dalam.Store(false)
	t, err := r.Repositori.Ubah(c, id, fn, efek)
	if err != nil {
		return tagihan.Tagihan{}, fmt.Errorf("pantau: %w", err)
	}
	return t, nil
}

// Nama samar (dibaca dari loket.Store) disusun SEBELUM transaksi tulis dimulai, untuk bayar maupun batal, sehingga transaksi
// singkat dan tidak ada urutan kunci lintas Store.
func TestPenerbitDipanggilDiLuarTransaksiTulis(t *testing.T) {
	repo := &repoPantau{Repositori: tagihan.NewMemori()}
	e := baru(t, repo)
	panggilan := 0
	e.ly.Penerbit = func(u loket.Unit, p loket.Pasien) tagihan.EfekDokumen {
		panggilan++
		if repo.dalam.Load() {
			t.Error("Penerbit dipanggil di dalam transaksi tulis")
		}
		return penerbitUji(u, p)
	}
	lunas := e.bayarSiap(t, repo, e.siap(t).ID)
	if _, err := e.ly.Batalkan(ctx, e.u.ID, lunas.RawatID, lunas.Versi, "Salah hitung hari rawat", kasir()); err != nil {
		t.Fatal(err)
	}
	if panggilan != 2 {
		t.Errorf("Penerbit dipanggil %d kali, want 2 (bayar dan batal)", panggilan)
	}
}

// ---------- konkurensi ----------

// Dua pembatalan serentak atas kuitansi yang sama: tepat satu berhasil; riwayat batal hanya satu catatan.
func skenarioBatalSerentak(t *testing.T, repo tagihan.Repositori) {
	e := baru(t, repo)
	r := e.siap(t)
	e.atur(jamBayar(repo))
	tg, _ := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	lunas, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir())
	if err != nil {
		t.Fatal(err)
	}
	const n = 6
	var ok, gagal atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.ly.Batalkan(ctx, e.u.ID, r.ID, lunas.Versi, "Salah hitung hari rawat", kasir()); err == nil {
				ok.Add(1)
			} else {
				gagal.Add(1)
			}
		}()
	}
	wg.Wait()
	got, _, _ := e.ly.Ambil(ctx, e.u.ID, r.ID)
	if ok.Load() != 1 || gagal.Load() != n-1 || len(got.Batal) != 1 || got.Status != tagihan.StatusBelum {
		t.Errorf("berhasil %d gagal %d batal %d status %s; want 1, %d, 1, BELUM", ok.Load(), gagal.Load(), len(got.Batal), got.Status, n-1)
	}
}

// Dua pembatalan dan satu pembayaran dengan versi LUNAS lama berlomba: pembayaran selalu ditolak (versi basi) dan hanya satu batal yang sah.
func skenarioBayarVersusBatal(t *testing.T, repo tagihan.Repositori) {
	e := baru(t, repo)
	r := e.siap(t)
	e.atur(jamBayar(repo))
	tg, _ := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	lunas, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir())
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		_, _ = e.ly.Batalkan(ctx, e.u.ID, r.ID, lunas.Versi, "Salah hitung hari rawat", kasir())
	}()
	go func() {
		defer wg.Done()
		_, _ = e.ly.Bayar(ctx, e.u.ID, r.ID, lunas.Versi, tagihan.MetodeQRIS, kasir())
	}()
	go func() {
		defer wg.Done()
		_, _ = e.ly.Batalkan(ctx, e.u.ID, r.ID, lunas.Versi, "Salah metode bayar", kasir())
	}()
	wg.Wait()
	got, _, _ := e.ly.Ambil(ctx, e.u.ID, r.ID)
	// Bayar dengan versi LUNAS lama selalu ditolak (status LUNAS atau versi bergeser); hanya satu batal yang sah.
	if got.Status != tagihan.StatusBelum || len(got.Batal) != 1 || got.NomorKuitansi != "" {
		t.Errorf("keadaan akhir = %+v, want BELUM dengan tepat satu catatan batal", got)
	}
}

// Cetak (TerbitkanKWR) berlomba dengan pembatalan: setelah keduanya selesai tidak ada baris SAH untuk nomor yang dibatalkan.
func TestPostgresKWRCetakVersusBatal(t *testing.T) {
	pool := poolUji(t)
	kosongkan(t, pool)
	pg := &tagihan.Postgres{Pool: pool}
	pen := dokumen.NewPenanda([]byte("kunci-uji-kuitansi-ranap-32-byte"))
	for putaran := 0; putaran < 6; putaran++ {
		kosongkan(t, pool)
		e := baru(t, pg)
		e.ly.Penerbit = dokumen.PenerbitKuitansiRanap(pen)
		r := e.siap(t)
		e.atur(time.Now())
		tg, _ := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
		lunas, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir())
		if err != nil {
			t.Fatal(err)
		}
		// Kuitansi warisan 2a-1 (tanpa baris registri) dan rotasi kunci: hapus barisnya agar cetak harus mendaftar ulang.
		for _, q := range []string{"ALTER TABLE dokumen_terbit DISABLE TRIGGER USER", "DELETE FROM dokumen_terbit WHERE jenis = 'KWR'", "ALTER TABLE dokumen_terbit ENABLE TRIGGER USER"} {
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
		var wg sync.WaitGroup
		var errBatal error
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, errBatal = e.ly.Batalkan(ctx, e.u.ID, r.ID, lunas.Versi, "Salah hitung hari rawat", kasir())
		}()
		go func() { defer wg.Done(); _, _ = e.ly.TerbitkanKWR(ctx, e.u.ID, r.ID) }()
		wg.Wait()
		if errBatal != nil {
			t.Fatalf("putaran %d: batal: %v", putaran, errBatal)
		}
		for _, b := range barisKWR(t, pool, lunas.NomorKuitansi) {
			if b.Status == "SAH" {
				t.Fatalf("putaran %d: baris %s SAH untuk nomor %s yang dibatalkan (cetak menyelip setelah batal)", putaran, b.Kode, lunas.NomorKuitansi)
			}
		}
		// Setelah batal, cetak ditolak tanpa mendaftarkan apa pun.
		if _, err := e.ly.TerbitkanKWR(ctx, e.u.ID, r.ID); !errors.Is(err, tagihan.ErrBukanLunas) {
			t.Fatalf("putaran %d: cetak setelah batal: err = %v, want ErrBukanLunas", putaran, err)
		}
	}
}

// ---------- perilaku tanpa registri / pasien hilang / Memori konsisten dengan PostgreSQL ----------

// Memori dengan registri menolak perubahan yang butuh registri tanpa EfekDokumen (seperti PostgreSQL), dan pasien yang hilang
// menolak pembayaran: nama samar kosong akan permanen di registri.
func TestMemoriEfekWajibDanPasienHilang(t *testing.T) {
	repo := tagihan.NewMemori()
	repo.Registri = &registriTiruan{}
	e := baru(t, repo)
	r := e.siap(t)
	tg, _ := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	e.ly.Penerbit = nil // Layanan tanpa Penerbit tetapi repositori beregistri
	if _, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir()); !errors.Is(err, tagihan.ErrDokumenWajib) {
		t.Errorf("bayar tanpa efek pada Memori beregistri: err = %v, want ErrDokumenWajib", err)
	}
	if got, _, _ := e.ly.Ambil(ctx, e.u.ID, r.ID); got.Status != tagihan.StatusBelum {
		t.Errorf("status berubah: %s", got.Status)
	}

	// Pasien rawatan tidak ada.
	e2 := baru(t, tagihan.NewMemori())
	e2.atur(wib(2027, 3, 9, 9))
	hilang := ranap.Rawat{ID: "R-0097", Nomor: 97, Unit: e2.u.ID, PasienID: "P-HILANG", AsalVID: "V-TAK-ADA", Masuk: wib(2027, 3, 7, 9), Pulang: &ranap.Pulang{Waktu: wib(2027, 3, 8, 9), Cara: "SEMBUH"}}
	if err := e2.inap.PakaiPenyimpan(ctx, penyimpanRawat{rawat: []ranap.Rawat{hilang}}); err != nil {
		t.Fatal(err)
	}
	t2, _, err := e2.ly.Repo.Buka(ctx, tagihan.Tagihan{RawatID: "R-0097", Unit: e2.u.ID, PasienID: "P-HILANG", Penjamin: tagihan.PenjaminUmum, Status: tagihan.StatusBelum,
		Items: []tagihan.Item{{Kode: "E.1", Qty: 1, Tarif: 25000, Jumlah: 25000, Asal: tagihan.AsalOtomatis}}, Total: 25000, Dibuka: e2.sekarang()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e2.ly.Bayar(ctx, e2.u.ID, "R-0097", t2.Versi, tagihan.MetodeTunai, kasir()); !errors.Is(err, tagihan.ErrPasienTakAda) {
		t.Errorf("bayar pasien hilang: err = %v, want ErrPasienTakAda", err)
	}
	if _, err := e2.ly.TerbitkanKWR(ctx, e2.u.ID, "R-0097"); !errors.Is(err, tagihan.ErrPasienTakAda) {
		t.Errorf("terbitkan pasien hilang: err = %v, want ErrPasienTakAda", err)
	}
}
