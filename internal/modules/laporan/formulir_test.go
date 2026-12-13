package laporan

import (
	"context"
	"errors"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func siapkanHandler(t *testing.T) (*Handler, *loket.Store, *rajal.Store) {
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
	h := &Handler{rj: rj}
	if h.F5, err = MuatFormulir5(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	return h, lk, rj
}

// kunjunganSelesai mendaftarkan pasien ke poli lalu menyelesaikan pemeriksaan dengan isian sehat/akhir.
func kunjunganSelesai(t *testing.T, lk *loket.Store, rj *rajal.Store, pid, poli, jenis, bagian string, f map[string]string) {
	t.Helper()
	u := lk.UnitByID("pkm-mantangai")
	k, err := lk.DaftarKunjungan(u, pid, poli, "Ns. Contoh E", "UMUM", jenis, audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	oleh := audit.Sebagai("perawat")
	if err := rj.Simpan(k.ID, bagian, f, map[string][]string{"layanan": {"imunisasi"}}, oleh); err != nil {
		t.Fatal(err)
	}
	if err := lk.UbahStatus(k.ID, "DIPERIKSA", oleh); err != nil {
		t.Fatal(err)
	}
	if err := rj.SelesaiTTD(k.ID, nil, oleh, nil); err != nil {
		t.Fatal(err)
	}
}

func TestFormulir5(t *testing.T) {
	h, lk, rj := siapkanHandler(t)
	now := lk.Now().In(loket.WIB)
	u := lk.UnitByID("pkm-mantangai")
	desa := h.DesaWilayah(u)
	if len(desa) == 0 {
		t.Fatal("desa wilayah kerja kosong")
	}
	p, err := lk.TambahPasien(loket.Pasien{Nama: "Bayi Uji Dummy", JK: "P", TglLahir: now.AddDate(0, 0, -60), Desa: desa[0], Alamat: "Jl. Contoh"}, audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	isi := func(v, dosis string) map[string]string {
		return map[string]string{"imun_vaksin": v, "imun_dosis": dosis, "imun_batch": "B-1", "imun_ed": "2099-12-31", "bb": "5", "tb": "55"}
	}
	kunjunganSelesai(t, lk, rj, p.ID, "SEHAT", "Sehat", "sehat", isi("OPV", "2"))
	kunjunganSelesai(t, lk, rj, p.ID, "SEHAT", "Sehat", "sehat", isi("DPT-HB-HIB", "1"))
	awal := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	baris, total := h.HitungF5(SatuUnit(u), awal)
	idx := map[string]int{}
	for i, k := range h.F5 {
		idx[k.Kode] = i
	}
	if total.Nilai[idx["POLIO2"]][1] != 1 || total.Nilai[idx["DPT1"]][1] != 1 || total.Jml(idx["POLIO1"]) != 0 || total.Jml(idx["IDL"]) != 0 {
		t.Errorf("total = %+v", total.Nilai)
	}
	if baris[0].Desa != desa[0] || baris[0].Jml(idx["POLIO2"]) != 1 || len(baris) < len(desa) {
		t.Errorf("baris desa = %+v", baris[0])
	}
}

func TestLengkapDasar(t *testing.T) {
	riw := []imunisasi{{"HB0", 0}, {"BCG", 0}, {"OPV", 1}, {"OPV", 2}, {"OPV", 3}, {"OPV", 4}, {"DPT-HB-HIB", 1}, {"DPT-HB-HIB", 2}, {"DPT-HB-HIB", 3}, {"IPV", 0}}
	if lengkapDasar(riw) {
		t.Error("tanpa MR belum lengkap")
	}
	if !lengkapDasar(append(riw, imunisasi{"MR", 1})) {
		t.Error("dengan MR harus lengkap")
	}
	if lengkapDasar(append(riw[1:], imunisasi{"MR", 1})) {
		t.Error("tanpa HB0 belum lengkap")
	}
	if !lengkapDasar(append(riw[:9:9], imunisasi{"MR", 1})) {
		t.Error("IPV bukan syarat IDL (Tabel 5 butir 16 PMK 31/2019)")
	}
}

// TestDefinisiPMK: kode ISPA non-pneumonia dan diare non-spesifik mengikuti Tabel 10 PMK 31/2019.
func TestDefinisiPMK(t *testing.T) {
	for kode, want := range map[string]bool{"J00": true, "J01.9": true, "J02.9": false, "J03.9": false, "J06.9": true, "J10.1": true, "J11.1": true, "J20.9": false} {
		if got := rajal.ISPANonPneumonia([]rajal.Dx{{Kode: kode}}); got != want {
			t.Errorf("ISPA non-pneumonia %s = %v, want %v", kode, got, want)
		}
	}
	if rajal.ISPANonPneumonia([]rajal.Dx{{Kode: "J06.9"}, {Kode: "J18.9"}}) {
		t.Error("ISPA dengan pneumonia bukan ISPA non-pneumonia")
	}
}

// TestTutupBuku: pengesahan hanya tanggal 1–5 bulan berikutnya; lewat batas dikunci otomatis dengan snapshot;
// pengesahan kedua ditolak; isian ikut terkunci.
func TestTutupBuku(t *testing.T) {
	h, lk, _ := siapkanHandler(t)
	h.Tutup = NewStoreTutup()
	jejak := 0
	h.Tutup.Catat = func(audit.Pelaku, string, string) { jejak++ }
	u := lk.UnitByID("pkm-mantangai")
	nov := time.Date(2026, 11, 1, 0, 0, 0, 0, loket.WIB)
	ctx := context.Background()
	oleh := audit.Sebagai("kapus")
	if _, err := h.Sahkan(ctx, u, nov, time.Date(2026, 11, 30, 10, 0, 0, 0, loket.WIB), "Kapus", oleh); !errors.Is(err, ErrBelumWaktu) {
		t.Errorf("sahkan November pada 30 Nov = %v, want ErrBelumWaktu", err)
	}
	if k := h.StatusPeriode(ctx, u, nov, time.Date(2026, 12, 5, 23, 59, 0, 0, loket.WIB)); k.Status != StatusDraft {
		t.Errorf("5 Des 23.59 = %s, want draf", k.Status)
	}
	k, err := h.Sahkan(ctx, u, nov, time.Date(2026, 12, 3, 9, 0, 0, 0, loket.WIB), "dr. Kepala", oleh)
	if err != nil || k.Status != StatusDisahkan || k.Oleh != "dr. Kepala" {
		t.Fatalf("sahkan 3 Des = %+v %v", k, err)
	}
	if _, err := h.Sahkan(ctx, u, nov, time.Date(2026, 12, 4, 9, 0, 0, 0, loket.WIB), "x", oleh); !errors.Is(err, ErrSudahKunci) {
		t.Errorf("sahkan kedua = %v, want ErrSudahKunci", err)
	}
	okt := time.Date(2026, 10, 1, 0, 0, 0, 0, loket.WIB)
	if k := h.StatusPeriode(ctx, u, okt, time.Date(2026, 11, 6, 0, 0, 1, 0, loket.WIB)); k.Status != StatusOtomatis || k.Oleh != "Sistem" {
		t.Errorf("Oktober setelah 5 Nov = %+v, want AUTO_LOCKED_SYSTEM", k)
	}
	if _, err := h.Sahkan(ctx, u, okt, time.Date(2026, 11, 7, 9, 0, 0, 0, loket.WIB), "x", oleh); !errors.Is(err, ErrSudahKunci) && !errors.Is(err, ErrLewatBatas) {
		t.Errorf("sahkan setelah kunci otomatis = %v", err)
	}
	if jejak != 2 {
		t.Errorf("jejak tutup buku = %d, want 2", jejak)
	}
	if lain := lk.UnitByID("pkm-palingkau"); h.StatusPeriode(ctx, lain, nov, time.Date(2026, 12, 3, 9, 0, 0, 0, loket.WIB)).Status != StatusDraft {
		t.Error("Puskesmas lain tidak ikut disahkan")
	}
}

// TestFormIsian: Formulir 1, 2, 3, 4, 6, 7, 8, 9, 17, 20, dan 9 Laporan Klaster termuat; rumus jumlah dan persentase; tabel desa menjumlahkan per desa.
func TestFormIsian(t *testing.T) {
	forms, err := FormIsianBaku(rmekapuas.Assets)
	if err != nil || len(forms) != 19 {
		t.Fatalf("FormIsianBaku = %d form, %v", len(forms), err)
	}
	for _, f := range forms {
		if min := 5; f.Bagian == BagianKlaster && len(f.Baris) < 2 || f.Bagian != BagianKlaster && len(f.Baris) < min {
			t.Errorf("%s hanya %d baris", f.No, len(f.Baris))
		}
	}
	if _, err := bacaKolom("A;B;C=1+4"); err == nil {
		t.Error("rumus merujuk kolom di luar baris harus ditolak")
	}
	kol, err := bacaKolom("Sasaran;Dapat;Total=1+2;Cakupan (%)=2/1")
	if err != nil {
		t.Fatal(err)
	}
	sel := []Sel{{Nilai: 8, Ada: true}, {Nilai: 3, Ada: true}, {}, {}}
	hitungRumus(kol, sel)
	if sel[2].Nilai != 11 || sel[3].Teks() != "37,5" {
		t.Errorf("rumus = %d, %q", sel[2].Nilai, sel[3].Teks())
	}
	nol := []Sel{{Nilai: 0, Ada: true}, {Nilai: 0, Ada: true}, {}, {}}
	hitungRumus(kol, nol)
	if nol[2].Teks() != "0" || nol[3].Ada {
		t.Errorf("sasaran 0: total %q, cakupan ada=%v", nol[2].Teks(), nol[3].Ada)
	}

	h, lk, _ := siapkanHandler(t)
	h.FormIsian = forms
	h.Isian = NewStoreIsian()
	f, _ := h.cariFormIsian("formulir-20")
	u := lk.UnitByID("pkm-mantangai")
	desa := h.DesaWilayah(u)
	if len(desa) < 2 {
		t.Fatal("desa wilayah kerja kurang")
	}
	var b BarisIsian
	for _, x := range f.Baris {
		if x.Kunci == "2.a" {
			b = x
		}
	}
	oleh := audit.Sebagai("kapus")
	for i, d := range desa[:2] {
		v := i + 2
		if err := h.Isian.Simpan(context.Background(), u.ID, f.Kode, "2026", kunciSel(b, 0, d), Nilai{Baru: &v}, oleh); err != nil {
			t.Fatal(err)
		}
	}
	for _, tp := range h.SusunIsian(f, SatuUnit(u), "2026") {
		if tp.Kunci != "2.a" {
			continue
		}
		if len(tp.Desa) != len(desa) || tp.Desa[0].Sel[3].Nilai != 2 || tp.Total[0].Nilai != 5 || tp.Total[3].Nilai != 5 || tp.Total[1].Ada {
			t.Errorf("filariasis per desa = %+v total %+v", tp.Desa[0].Sel, tp.Total)
		}
	}
	if _, ok := h.Isian.Ambil(u.ID, f.Kode, "2025", kunciSel(b, 0, desa[0])); ok {
		t.Error("isian tahun lain tidak boleh terbaca")
	}
}
