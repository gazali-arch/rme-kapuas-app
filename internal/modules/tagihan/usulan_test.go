package tagihan_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/tagihan"
)

func aturanUji(t *testing.T) (*tagihan.Aturan, tagihan.FungsiTarif, *rajal.Catalog) {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	a, err := tagihan.MuatAturan(rmekapuas.Assets, lk.Tarif)
	if err != nil {
		t.Fatal(err)
	}
	ada := map[string]loket.Tarif{}
	for _, x := range lk.Tarif {
		ada[x.Kode] = x
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	return a, func(k string) (loket.Tarif, bool) { x, ok := ada[k]; return x, ok }, cat
}

func wib(y int, m time.Month, d, jam int) time.Time {
	return time.Date(y, m, d, jam, 0, 0, 0, loket.WIB)
}

func kode(items []tagihan.Item) map[string]tagihan.Item {
	out := map[string]tagihan.Item{}
	for _, it := range items {
		out[it.Kode] = it
	}
	return out
}

// Rawat 2 Mar (Senin) sampai 9 Mar 2026: 7 hari. CPPT dokter Senin, Rabu, Sabtu; CPPT perawat dan CPPT di luar masa rawat
// tidak dihitung.
func rawatUjiHitung(kebidanan bool) ranap.Rawat {
	return ranap.Rawat{ID: "R-0001", Unit: "pkm-mantangai", Masuk: wib(2026, 3, 2, 9), Kebidanan: kebidanan,
		Pulang: &ranap.Pulang{Waktu: wib(2026, 3, 9, 10)},
		CPPT: []ranap.CPPT{
			{Waktu: wib(2026, 3, 2, 10), Profesi: "DOKTER"}, {Waktu: wib(2026, 3, 2, 16), Profesi: "DOKTER"}, // hari yang sama: 1 visite
			{Waktu: wib(2026, 3, 3, 10), Profesi: "PERAWAT"},
			{Waktu: wib(2026, 3, 4, 10), Profesi: "DOKTER"},
			{Waktu: wib(2026, 3, 7, 11), Profesi: "DOKTER"},
			{Waktu: wib(2026, 3, 20, 11), Profesi: "DOKTER"}, // setelah pulang
		}}
}

func TestOtomatisKomponenDanVisite(t *testing.T) {
	a, tarif, _ := aturanUji(t)
	items, err := a.Otomatis(rawatUjiHitung(false), tarif)
	if err != nil {
		t.Fatal(err)
	}
	m := kode(items)
	want := map[string][2]int{"E.1": {1, 25000}, "E.2": {7, 525000}, "E.3": {7, 525000}, "E.10": {2, 70000}, "E.11": {1, 45000}}
	if len(items) != len(want) {
		t.Fatalf("baris = %d (%v), want %d", len(items), items, len(want))
	}
	for k, w := range want {
		if it := m[k]; it.Qty != w[0] || it.Jumlah != w[1] || it.Asal != tagihan.AsalOtomatis {
			t.Errorf("%s = %+v, want qty %d jumlah %d asal OTOMATIS", k, it, w[0], w[1])
		}
	}
	if total := tagihan.HitungTotal(items); total != 1190000 {
		t.Errorf("total = %d, want 1190000", total)
	}
	if _, ada := m["E.4"]; ada {
		t.Error("kamar bersalin ditagih pada rawat non-kebidanan")
	}
	for _, it := range items {
		if it.Perlu {
			t.Errorf("baris %s perlu konfirmasi tanpa tanggal merah", it.Kode)
		}
		visite := it.Kode == "E.10" || it.Kode == "E.11"
		if visite != (it.Catatan != "") {
			t.Errorf("baris %s: catatan = %q (hanya visite yang menyebut sumber hitungannya)", it.Kode, it.Catatan)
		}
	}
	// Sumber visite disebut dengan tanggalnya: 2 dan 4 Mar untuk hari kerja, 7 Mar untuk hari libur.
	if c := m["E.10"].Catatan; !strings.Contains(c, "2 Mar 2026") || !strings.Contains(c, "4 Mar 2026") || !strings.Contains(c, "belum diverifikasi") || strings.Contains(c, "7 Mar") {
		t.Errorf("catatan E.10 = %q", c)
	}
	if c := m["E.11"].Catatan; !strings.Contains(c, "7 Mar 2026") || strings.Contains(c, "2 Mar") {
		t.Errorf("catatan E.11 = %q", c)
	}
}

func TestOtomatisKebidananMenambahKamarBersalin(t *testing.T) {
	a, tarif, _ := aturanUji(t)
	items, err := a.Otomatis(rawatUjiHitung(true), tarif)
	if err != nil {
		t.Fatal(err)
	}
	if it := kode(items)["E.4"]; it.Qty != 7 || it.Jumlah != 350000 {
		t.Errorf("E.4 = %+v, want qty 7 jumlah 350000", it)
	}
}

// Rawat satu hari tanpa CPPT dokter: tanpa baris visite; hari rawat minimal 1 walau masuk dan pulang di tanggal yang sama.
func TestOtomatisTanpaVisiteHariMinimalSatu(t *testing.T) {
	a, tarif, _ := aturanUji(t)
	r := ranap.Rawat{Masuk: wib(2026, 3, 2, 8), Pulang: &ranap.Pulang{Waktu: wib(2026, 3, 2, 20)}}
	items, err := a.Otomatis(r, tarif)
	if err != nil {
		t.Fatal(err)
	}
	m := kode(items)
	if m["E.2"].Qty != 1 || m["E.3"].Qty != 1 || m["E.10"].Qty != 0 || m["E.11"].Qty != 0 || len(items) != 3 {
		t.Errorf("rincian = %+v", items)
	}
}

// Tanggal merah pada hari kerja tetap dihitung E.10 tetapi diberi catatan perlu konfirmasi; Sabtu/Minggu tidak perlu.
func TestOtomatisTanggalMerahPerluKonfirmasi(t *testing.T) {
	a, tarif, _ := aturanUji(t)
	// 17 Agustus 2026 adalah Senin (hari kerja, tanggal merah).
	r := ranap.Rawat{Masuk: wib(2026, 8, 16, 20), Pulang: &ranap.Pulang{Waktu: wib(2026, 8, 18, 10)},
		CPPT: []ranap.CPPT{{Waktu: wib(2026, 8, 17, 9), Profesi: "DOKTER"}, {Waktu: wib(2026, 8, 18, 9), Profesi: "DOKTER"}}}
	items, err := a.Otomatis(r, tarif)
	if err != nil {
		t.Fatal(err)
	}
	it := kode(items)["E.10"]
	if it.Qty != 2 {
		t.Fatalf("E.10 qty = %d, want 2", it.Qty)
	}
	if !it.Perlu || !strings.Contains(it.Catatan, "Perlu konfirmasi, tanggal merah dihitung sebagai hari kerja: 17 Agu 2026 (Hari Kemerdekaan Republik Indonesia)") {
		t.Errorf("perlu = %v catatan = %q", it.Perlu, it.Catatan)
	}
	if strings.Contains(it.Catatan[strings.Index(it.Catatan, "Perlu konfirmasi"):], "18 Agu") {
		t.Errorf("tanggal biasa 18 Agu ikut ditandai perlu konfirmasi: %q", it.Catatan)
	}
	// Tanggal merah yang jatuh pada Minggu (25 Jan 2026 bukan libur tetap; 1 Mei 2026 Jumat) dicek lewat kalender.
	if _, ok := a.Libur(wib(2026, 5, 1, 12)); !ok {
		t.Error("1 Mei harus tanggal merah")
	}
	if _, ok := a.Libur(wib(2026, 5, 2, 12)); ok {
		t.Error("2 Mei bukan tanggal merah tetap")
	}
}

func TestOtomatisBelumPulang(t *testing.T) {
	a, tarif, _ := aturanUji(t)
	if _, err := a.Otomatis(ranap.Rawat{Masuk: wib(2026, 3, 2, 8)}, tarif); !errors.Is(err, tagihan.ErrBelumPulang) {
		t.Errorf("err = %v, want ErrBelumPulang", err)
	}
}

// Aturan wajib cocok dengan tarif aktif: kode yang tidak ada di Perda membuat pemuatan gagal (server menolak start).
func TestMuatAturanMenolakKodeTidakAda(t *testing.T) {
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	var tanpaE2 []loket.Tarif
	for _, x := range lk.Tarif {
		if x.Kode != "E.2" {
			tanpaE2 = append(tanpaE2, x)
		}
	}
	if _, err := tagihan.MuatAturan(rmekapuas.Assets, tanpaE2); err == nil || !strings.Contains(err.Error(), "E.2") {
		t.Errorf("err = %v, want galat memuat E.2", err)
	}
}

// obatUji memilih obat katalog menurut paket yang dihasilkan aturan paket-obat.csv.
func obatUji(t *testing.T, cat *rajal.Catalog, paket string) rajal.Resep {
	t.Helper()
	cand := append([]string{}, cat.KFAPaket()...)
	for _, o := range cat.CariObat("amoxicillin", 5) {
		cand = append(cand, o.Kode)
	}
	for _, k := range cand {
		o, ok := cat.Obat(k)
		if !ok {
			continue
		}
		r := rajal.Resep{Kfa: o.Kode, Nama: o.Nama, Bentuk: o.Bentuk, Jumlah: 10}
		if cat.PaketObat([]rajal.Resep{r}) == paket {
			return r
		}
	}
	t.Skipf("tidak ada obat katalog untuk paket %s", paket)
	return rajal.Resep{}
}

func TestObatPaketPerPermintaanDiserahkan(t *testing.T) {
	_, tarif, cat := aturanUji(t)
	p1, p2 := obatUji(t, cat, "P.1"), obatUji(t, cat, "P.2")
	r := ranap.Rawat{PermintaanObat: []ranap.PermintaanObat{
		{ID: "O1", Status: ranap.ObatDiserahkan, Item: []rajal.Resep{p1}, Serah: &ranap.SerahObat{}},
		{ID: "O2", Status: ranap.ObatDiserahkan, Item: []rajal.Resep{p1, p2}, Serah: &ranap.SerahObat{}},
		{ID: "O3", Status: ranap.ObatMenunggu, Item: []rajal.Resep{p1}},
		{ID: "O4", Status: ranap.ObatBatal, Item: []rajal.Resep{p1}},
		{ID: "O5", Status: ranap.ObatDiserahkan, Item: []rajal.Resep{p2}, Serah: &ranap.SerahObat{Kurang: []string{p2.Nama}}}, // tidak ada yang sampai ke pasien
	}}
	items, err := tagihan.Obat(r, cat.PaketObat, tarif)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("baris obat = %d (%+v), want 2 (O1 dan O2)", len(items), items)
	}
	if items[0].Ref != "O1" || items[0].Kode != "P.1" || items[0].Jumlah != 15000 || items[0].Asal != tagihan.AsalObat {
		t.Errorf("O1 = %+v", items[0])
	}
	if items[1].Ref != "O2" || items[1].Kode != "P.2" || items[1].Jumlah != 35000 {
		t.Errorf("O2 = %+v, want P.2 Rp35.000 (ada antibiotik)", items[1])
	}
}

// Obat yang tidak tersedia saat serah tidak ikut menentukan paket: O1 berisi antibiotik yang kurang, sisanya obat biasa.
func TestObatKurangTidakMenentukanPaket(t *testing.T) {
	_, tarif, cat := aturanUji(t)
	p1, p2 := obatUji(t, cat, "P.1"), obatUji(t, cat, "P.2")
	r := ranap.Rawat{PermintaanObat: []ranap.PermintaanObat{
		{ID: "O1", Status: ranap.ObatDiserahkan, Item: []rajal.Resep{p1, p2}, Serah: &ranap.SerahObat{Kurang: []string{p2.Nama}}},
	}}
	items, err := tagihan.Obat(r, cat.PaketObat, tarif)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Kode != "P.1" {
		t.Errorf("rincian = %+v, want satu paket P.1", items)
	}
}

func TestObatLebihDariEmpatJenisBercatatan(t *testing.T) {
	_, tarif, cat := aturanUji(t)
	p1 := obatUji(t, cat, "P.1")
	var banyak []rajal.Resep
	for i := 0; i < rajal.MaksJenisPaket+1; i++ {
		banyak = append(banyak, p1)
	}
	items, err := tagihan.Obat(ranap.Rawat{PermintaanObat: []ranap.PermintaanObat{{ID: "O1", Status: ranap.ObatDiserahkan, Item: banyak}}}, cat.PaketObat, tarif)
	if err != nil || len(items) != 1 || !strings.Contains(items[0].Catatan, "melebihi") || !items[0].Perlu {
		t.Errorf("items = %+v err = %v, want satu baris bercatatan melebihi 4 jenis dan perlu konfirmasi", items, err)
	}
}

func TestSinkronObatHanyaMenyentuhBarisObat(t *testing.T) {
	manual := tagihan.Item{Kode: "E.5", Qty: 1, Tarif: 1000000, Jumlah: 1000000, Asal: tagihan.AsalManual}
	auto := tagihan.Item{Kode: "E.1", Qty: 1, Tarif: 25000, Jumlah: 25000, Asal: tagihan.AsalOtomatis}
	o1 := tagihan.Item{Kode: "P.1", Qty: 1, Tarif: 15000, Jumlah: 15000, Asal: tagihan.AsalObat, Ref: "O1"}
	o2 := tagihan.Item{Kode: "P.2", Qty: 1, Tarif: 35000, Jumlah: 35000, Asal: tagihan.AsalObat, Ref: "O2"}

	items := []tagihan.Item{auto, o1, manual}
	if _, berubah := tagihan.SinkronObat(items, []tagihan.Item{o1}); berubah {
		t.Error("obat sama dilaporkan berubah")
	}
	baru, berubah := tagihan.SinkronObat(items, []tagihan.Item{o1, o2})
	if !berubah || len(baru) != 4 {
		t.Fatalf("baru = %+v berubah = %v", baru, berubah)
	}
	m := kode(baru)
	if m["E.1"] != auto || m["E.5"] != manual {
		t.Error("baris otomatis atau manual berubah saat sinkron obat")
	}
	// Permintaan O1 habis diretur: barisnya hilang, baris lain utuh.
	baru, berubah = tagihan.SinkronObat(baru, []tagihan.Item{o2})
	if !berubah || len(baru) != 3 || kode(baru)["P.1"].Kode != "" || kode(baru)["E.5"] != manual {
		t.Errorf("setelah O1 hilang: %+v", baru)
	}
	if _, berubah := tagihan.SinkronObat(nil, nil); berubah {
		t.Error("rincian kosong dilaporkan berubah")
	}
}

func TestFormatNomorMemakaiBulanWIB(t *testing.T) {
	// 31 Mar 2026 20.00 UTC = 1 Apr 2026 03.00 WIB: nomor memakai bulan WIB.
	got := tagihan.FormatNomor("pkm-mantangai", time.Date(2026, 3, 31, 20, 0, 0, 0, time.UTC), 7)
	if got != "KWR/MANTANGAI/2026/04/0007" {
		t.Errorf("nomor = %q", got)
	}
}

// Berkas aturan yang rusak membuat pemuatan gagal: tanggal mulai berlaku wajib ada dan sah.
func TestMuatAturanMenolakMulaiBerlakuRusak(t *testing.T) {
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	asli, err := fs.ReadFile(rmekapuas.Assets, "data/tarif/tagihan-ranap.csv")
	if err != nil {
		t.Fatal(err)
	}
	libur, err := fs.ReadFile(rmekapuas.Assets, "data/tarif/hari-libur.csv")
	if err != nil {
		t.Fatal(err)
	}
	buat := func(isi string) fs.FS {
		return fstest.MapFS{"data/tarif/tagihan-ranap.csv": {Data: []byte(isi)}, "data/tarif/hari-libur.csv": {Data: libur}}
	}
	if _, err := tagihan.MuatAturan(buat(string(asli)), lk.Tarif); err != nil {
		t.Fatalf("berkas asli: %v", err)
	}
	for nama, isi := range map[string]string{
		"hilang":     strings.Replace(string(asli), "2026.1,mulai_berlaku,2027-01-01", "2026.1,keterangan_lain,x", 1),
		"bukan date": strings.Replace(string(asli), "2027-01-01", "1 Januari 2027", 1),
		"ganda":      string(asli) + "2026.1,mulai_berlaku,2028-01-01,ganda\n",
	} {
		if _, err := tagihan.MuatAturan(buat(isi), lk.Tarif); err == nil {
			t.Errorf("%s: berkas rusak diterima", nama)
		}
	}
	a, err := tagihan.MuatAturan(buat(string(asli)), lk.Tarif)
	if err != nil {
		t.Fatal(err)
	}
	if !a.Berlaku(wib(2027, 1, 1, 0)) || a.Berlaku(wib(2026, 12, 31, 23)) {
		t.Error("batas mulai berlaku harus awal hari 1 Januari 2027 WIB")
	}
}
