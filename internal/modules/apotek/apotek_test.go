package apotek_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func tgl(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}

func TestFEFO(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, loket.WIB)
	stok := []apotek.Batch{
		{ID: 1, KFA: "A", Batch: "JAUH", ED: tgl("2028-01-01"), Jumlah: 100},
		{ID: 2, KFA: "A", Batch: "DEKAT", ED: tgl("2027-01-01"), Jumlah: 5},
		{ID: 3, KFA: "A", Batch: "LEWAT", ED: tgl("2026-12-11"), Jumlah: 50},
		{ID: 4, KFA: "A", Batch: "HARIINI", ED: tgl("2026-12-12"), Jumlah: 2},
		{ID: 5, KFA: "B", Batch: "LAIN", ED: tgl("2026-12-20"), Jumlah: 9},
	}
	al, kurang := apotek.FEFO(stok, "A", 10, now)
	if kurang != 0 || len(al) != 3 || al[0].Batch != "HARIINI" || al[1].Batch != "DEKAT" || al[2].Batch != "JAUH" || al[2].Jumlah != 3 {
		t.Errorf("FEFO = %+v kurang %d; want HARIINI 2, DEKAT 5, JAUH 3 (LEWAT dilewati)", al, kurang)
	}
	if _, kurang := apotek.FEFO(stok, "B", 12, now); kurang != 3 {
		t.Errorf("kekurangan = %d, want 3", kurang)
	}
	if al, kurang := apotek.FEFO(stok, "C", 4, now); len(al) != 0 || kurang != 4 {
		t.Errorf("obat tanpa stok: %+v %d", al, kurang)
	}
}

func TestObatMendekatiEDBatasHari(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, loket.WIB)
	stok := []apotek.Batch{
		{ID: 1, KFA: "A", Batch: "KEMARIN", ED: tgl("2026-12-11"), Jumlah: 1},
		{ID: 2, KFA: "A", Batch: "HARIINI", ED: tgl("2026-12-12"), Jumlah: 1},
		{ID: 3, KFA: "A", Batch: "HARI30", ED: tgl("2027-01-11"), Jumlah: 1},
		{ID: 4, KFA: "A", Batch: "HARI31", ED: tgl("2027-01-12"), Jumlah: 1},
		{ID: 5, KFA: "A", Batch: "HARI90", ED: tgl("2027-03-12"), Jumlah: 1},
		{ID: 6, KFA: "A", Batch: "HARI91", ED: tgl("2027-03-13"), Jumlah: 1},
		{ID: 7, KFA: "A", Batch: "KOSONG", ED: tgl("2026-12-12"), Jumlah: 0},
	}
	expired, critical, warning := apotek.ObatMendekatiED(stok, now, 30, 90)
	if len(expired) != 1 || expired[0].Batch.Batch != "KEMARIN" || expired[0].Kelompok != "Sudah kedaluwarsa" || expired[0].HariSejakED != 1 {
		t.Errorf("expired = %+v, want yesterday only", expired)
	}
	if len(critical) != 2 || critical[0].Batch.Batch != "HARIINI" || critical[1].Batch.Batch != "HARI30" {
		t.Errorf("critical = %+v, want today and day 30", critical)
	}
	if len(warning) != 2 || warning[0].Batch.Batch != "HARI31" || warning[1].Batch.Batch != "HARI90" {
		t.Errorf("warning = %+v, want day 31 and day 90", warning)
	}
}

func TestObatStokMenipisBatasDanTanpaPemakaian(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, loket.WIB)
	pemakaian := []apotek.PemakaianObat{{KFA: "ADA", Nama: "Obat ada pemakaian", Jumlah: 15}, {KFA: "KOSONG", Nama: "Tanpa pemakaian", Jumlah: 0}}
	batas := []apotek.Batch{
		{KFA: "ADA", Nama: "Obat ada pemakaian", ED: tgl("2027-12-12"), Jumlah: 1},
		{KFA: "KOSONG", Nama: "Tanpa pemakaian", ED: tgl("2027-12-12"), Jumlah: 0},
	}
	if got := apotek.ObatStokMenipis(batas, pemakaian, now, 20); len(got) != 0 {
		t.Fatalf("stok tepat ambang: %+v, want tidak ada peringatan", got)
	}
	batas[0].Jumlah = 0
	batas = append(batas, apotek.Batch{KFA: "ADA", Nama: "Obat ada pemakaian", ED: tgl("2026-12-11"), Jumlah: 100})
	got := apotek.ObatStokMenipis(batas, pemakaian, now, 20)
	if len(got) != 1 || got[0].KFA != "ADA" || got[0].Stok != 0 || got[0].Ambang != 1 || got[0].RataRataBulanan != 5 {
		t.Errorf("stok satu di bawah ambang dan batch kedaluwarsa: %+v", got)
	}
}

func store(t *testing.T) *apotek.Store {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	s := apotek.NewStore(rajal.NewStore(lk, cat))
	if s.Param, err = apotek.MuatParameterLPLPO(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	if got := s.Param[0]; got.AmbangEDHari != 90 || got.AmbangEDKritisHari != 30 {
		t.Fatalf("parameter ED = %+v, want 90/30", got)
	}
	return s
}

func lengkap(vid, kfa string, n int) apotek.Permintaan {
	return apotek.Permintaan{Unit: "pkm-mantangai", VID: vid, Resep: []rajal.Resep{{Kfa: kfa, Nama: kfa, Jumlah: n}},
		Telaah: []string{"administratif", "farmasetik", "klinis"}, Penerima: "Pasien sendiri", Nama: "Apt. Contoh J"}
}

func TestSerahkanValidasiDanStok(t *testing.T) {
	s := store(t)
	stok := s.Stok("pkm-mantangai")
	if len(stok) == 0 {
		t.Fatal("stok contoh kosong")
	}
	kfa := stok[0].KFA
	total := func() int {
		n := 0
		for _, b := range s.Stok("pkm-mantangai") {
			if b.KFA == kfa && !b.Kedaluwarsa(time.Now()) {
				n += b.Jumlah
			}
		}
		return n
	}
	awal := total()
	oleh := audit.Sebagai("apoteker_unit")
	q := lengkap("V-1", kfa, 25)
	q.Telaah = q.Telaah[:2]
	if _, err := s.Serahkan(context.Background(), q, oleh); !errors.Is(err, apotek.ErrTelaah) {
		t.Errorf("telaah kurang: %v", err)
	}
	q = lengkap("V-1", kfa, 25)
	q.Penerima = "  "
	if _, err := s.Serahkan(context.Background(), q, oleh); !errors.Is(err, apotek.ErrPenerima) {
		t.Errorf("tanpa penerima: %v", err)
	}
	p, err := s.Serahkan(context.Background(), lengkap("V-1", kfa, 25), oleh)
	if err != nil {
		t.Fatal(err)
	}
	if p.Baris[0].Diberi != 25 || len(p.Baris[0].Alokasi) != 2 || p.Baris[0].Alokasi[0].Jumlah != 20 {
		t.Errorf("FEFO 25 = %+v; want 20 dari batch ED dekat lalu 5 dari batch ED jauh", p.Baris[0])
	}
	if total() != awal-25 {
		t.Errorf("stok = %d, want %d", total(), awal-25)
	}
	if _, err := s.Serahkan(context.Background(), lengkap("V-1", kfa, 1), oleh); !errors.Is(err, apotek.ErrSudahDiserahkan) {
		t.Errorf("penyerahan ganda: %v", err)
	}
	// Dua baris resep obat yang sama tidak memakai stok yang sama dua kali.
	r := s.Rencana("pkm-mantangai", []rajal.Resep{{Kfa: kfa, Jumlah: awal - 25}, {Kfa: kfa, Jumlah: 10}})
	if r[0].Kurang() != 0 || r[1].Diberi != 0 || r[1].Kurang() != 10 {
		t.Errorf("rencana dua baris = %+v", r)
	}
}

// Penyerahan bersamaan tidak pernah memotong melebihi stok (AGENTS 7.5: konkurensi stok FEFO).
func TestSerahkanBersamaanTidakMelebihiStok(t *testing.T) {
	s := store(t)
	kfa := s.Stok("pkm-mantangai")[0].KFA
	tersedia := 0
	for _, b := range s.Stok("pkm-mantangai") {
		if b.KFA == kfa && !b.Kedaluwarsa(time.Now()) {
			tersedia += b.Jumlah
		}
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	diberi := 0
	for i := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, err := s.Serahkan(context.Background(), lengkap(fmt.Sprintf("V-%d", i), kfa, 13), audit.Sebagai("apoteker_unit"))
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			diberi += p.Baris[0].Diberi
			mu.Unlock()
		}()
	}
	wg.Wait()
	if diberi != tersedia {
		t.Errorf("total diberi %d, want tepat stok tersedia %d (40 x 13 = 520 melebihi stok)", diberi, tersedia)
	}
	for _, b := range s.Stok("pkm-mantangai") {
		if b.Jumlah < 0 {
			t.Errorf("stok negatif: %+v", b)
		}
	}
}

// Obat tanpa jumlah dari penulis resep tidak mengambil stok dan ditandai untuk dikonfirmasi.
func TestRencanaTanpaJumlah(t *testing.T) {
	s := store(t)
	kfa := s.Stok("pkm-mantangai")[0].KFA
	r := s.Rencana("pkm-mantangai", []rajal.Resep{{Kfa: kfa, Jumlah: 0}})
	if !r[0].TanpaJumlah() || len(r[0].Alokasi) != 0 || r[0].Diberi != 0 {
		t.Errorf("rencana tanpa jumlah = %+v", r[0])
	}
}

func TestTerimaDanKoreksi(t *testing.T) {
	s := store(t)
	ctx, oleh := context.Background(), audit.Sebagai("apoteker_unit")
	ed := time.Now().AddDate(1, 0, 0)
	q := apotek.PenerimaanStok{Unit: "pkm-mantangai", KFA: "92001267", Nama: "Paracetamol", Batch: "  ab-123 ", ED: ed, Jumlah: 100, Sumber: "GFK Kabupaten", OlehNama: "Apt"}
	b, err := s.Terima(ctx, q, oleh)
	if err != nil || b.Batch != "AB-123" || b.Jumlah != 100 {
		t.Fatalf("terima = %+v %v", b, err)
	}
	if b2, err := s.Terima(ctx, q, oleh); err != nil || b2.ID != b.ID || b2.Jumlah != 200 {
		t.Errorf("batch sama harus ditambahkan: %+v %v", b2, err)
	}
	for nama, ubah := range map[string]func(*apotek.PenerimaanStok){
		"ED lewat":   func(p *apotek.PenerimaanStok) { p.ED = time.Now().AddDate(0, 0, -1) },
		"ED beda":    func(p *apotek.PenerimaanStok) { p.ED = ed.AddDate(0, 1, 0) },
		"jumlah 0":   func(p *apotek.PenerimaanStok) { p.Jumlah = 0 },
		"batch aneh": func(p *apotek.PenerimaanStok) { p.Batch = "A B<script>" },
		"sumber":     func(p *apotek.PenerimaanStok) { p.Sumber = "Toko" },
	} {
		x := q
		ubah(&x)
		if _, err := s.Terima(ctx, x, oleh); err == nil {
			t.Errorf("%s harus ditolak", nama)
		}
	}
	if err := s.Koreksi(ctx, "pkm-mantangai", b.ID, 190, apotek.JenisKoreksi, "ok", "Apt", oleh); !errors.Is(err, apotek.ErrAlasan) {
		t.Errorf("alasan pendek: %v", err)
	}
	if err := s.Koreksi(ctx, "pkm-mantangai", b.ID, 200, apotek.JenisKoreksi, "stok opname", "Apt", oleh); !errors.Is(err, apotek.ErrTanpaUbah) {
		t.Errorf("tanpa perubahan: %v", err)
	}
	if err := s.Koreksi(ctx, "pkm-mantangai", b.ID, 190, apotek.JenisKoreksi, "stok opname Desember", "Apt", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.Koreksi(ctx, "pkm-mantangai", b.ID, 0, apotek.JenisKeluarED, "kedaluwarsa", "Apt", oleh); !errors.Is(err, apotek.ErrBelumED) {
		t.Errorf("keluarkan batch belum kedaluwarsa: %v", err)
	}
	if err := s.Koreksi(ctx, "pkm-lain", b.ID, 5, apotek.JenisKoreksi, "stok opname", "Apt", oleh); !errors.Is(err, apotek.ErrBatchTidak) {
		t.Errorf("batch Puskesmas lain: %v", err)
	}
	var lewat apotek.Batch
	for _, x := range s.Stok("pkm-mantangai") {
		if x.Kedaluwarsa(time.Now()) {
			lewat = x
		}
	}
	if err := s.Koreksi(ctx, "pkm-mantangai", lewat.ID, 99, apotek.JenisKeluarED, "kedaluwarsa, kembali ke GFK", "Apt", oleh); err != nil {
		t.Fatal(err)
	}
	m, _ := s.Mutasi(ctx, "pkm-mantangai", 10)
	if len(m) != 4 || m[0].Jenis != apotek.JenisKeluarED || m[0].Jumlah != -lewat.Jumlah || m[1].Jumlah != -10 || m[3].Jumlah != 100 {
		t.Errorf("mutasi = %+v", m)
	}
}

// LPLPO November dihitung mundur dari stok sekarang (Desember): mutasi Desember tidak mengubah angka November.
func TestLPLPODuaBulan(t *testing.T) {
	s := store(t)
	ctx, oleh := context.Background(), audit.Sebagai("apoteker_unit")
	jam := time.Date(2026, 11, 10, 9, 0, 0, 0, loket.WIB)
	s.Now = func() time.Time { return jam }
	const kfa = "92004603" // tidak ada di stok contoh
	b, err := s.Terima(ctx, apotek.PenerimaanStok{Unit: "pkm-mantangai", KFA: kfa, Nama: "Obat Uji", Batch: "L1", ED: jam.AddDate(1, 0, 0), Jumlah: 100, Sumber: "GFK Kabupaten", OlehNama: "Apt"}, oleh)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Serahkan(ctx, lengkap("V-N1", kfa, 30), oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.Koreksi(ctx, "pkm-mantangai", b.ID, 65, apotek.JenisKoreksi, "stok opname November", "Apt", oleh); err != nil {
		t.Fatal(err)
	}
	jam = time.Date(2026, 12, 5, 9, 0, 0, 0, loket.WIB)
	if _, err := s.Serahkan(ctx, lengkap("V-D1", kfa, 10), oleh); err != nil {
		t.Fatal(err)
	}
	cari := func(l apotek.LPLPO) apotek.BarisLPLPO {
		for _, x := range l.Baris {
			if x.KFA == kfa {
				return x
			}
		}
		t.Fatalf("obat %s tidak ada di LPLPO", kfa)
		return apotek.BarisLPLPO{}
	}
	nov, err := s.LPLPO(ctx, "pkm-mantangai", time.Date(2026, 11, 1, 0, 0, 0, 0, loket.WIB))
	if err != nil {
		t.Fatal(err)
	}
	want := apotek.BarisLPLPO{KFA: kfa, Nama: "Obat Uji", Awal: 0, Terima: 100, Persediaan: 100, Pakai: 30, Koreksi: -5, Sisa: 65, Optimum: 72, Permintaan: 7}
	if got := cari(nov); got != want || nov.Berjalan {
		t.Errorf("LPLPO November = %+v (berjalan %v), want %+v", got, nov.Berjalan, want)
	}
	des, err := s.LPLPO(ctx, "pkm-mantangai", jam)
	if err != nil {
		t.Fatal(err)
	}
	if got := cari(des); got.Awal != 65 || got.Pakai != 10 || got.Sisa != 55 || !des.Berjalan {
		t.Errorf("LPLPO Desember = %+v (berjalan %v)", got, des.Berjalan)
	}
}

func TestHitungLPLPOPermintaanTidakNegatif(t *testing.T) {
	p := apotek.ParameterLPLPO{WaktuTunggu: 1, PengamanPersen: 20}
	b := apotek.HitungLPLPO(map[string]int{"A": 500}, map[string]string{"A": "A"}, []apotek.RekapMutasi{{KFA: "A", KeluarResep: -10}}, p)
	if b[0].Optimum != 24 || b[0].Permintaan != 0 || b[0].Awal != 510 {
		t.Errorf("baris = %+v; want optimum 24 (20 + 4), permintaan 0 karena sisa 500", b[0])
	}
}

func TestRingkasanPeringatanMemuatBatchKedaluwarsaContoh(t *testing.T) {
	s := store(t)
	now := s.Now().In(loket.WIB)
	s.Now = func() time.Time { return now }
	got, err := s.RingkasanPeringatan(context.Background(), "pkm-mantangai", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Kedaluwarsa) == 0 || got.Kedaluwarsa[0].Batch.Batch != "DMY1267X" {
		t.Fatalf("batch expired contoh = %+v, want DMY1267X", got.Kedaluwarsa)
	}
	near := false
	for _, batch := range got.Perhatian {
		near = near || batch.Batch.Batch == "DMY1267A"
	}
	if !near {
		t.Fatalf("batch ED dekat contoh = %+v, want DMY1267A", got.Perhatian)
	}
	if got.JumlahBadge() != len(got.Kedaluwarsa)+len(got.Kritis) {
		t.Errorf("badge = %d, want expired plus critical only", got.JumlahBadge())
	}
}

func TestObatLuar(t *testing.T) {
	for bentuk, want := range map[string]bool{"Krim": true, "Salep Mata": true, "Tetes Telinga": true, "Supositoria": true,
		"Suspensi / Cairan Obat Luar": true, "Tablet": false, "Sirup": false, "Tetes Oral (Oral Drops)": false, "Kapsul": false} {
		if got := apotek.ObatLuar(bentuk); got != want {
			t.Errorf("ObatLuar(%q) = %v, want %v", bentuk, got, want)
		}
	}
}
