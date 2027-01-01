package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/lab"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/labkesda"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
)

// Stub Penyimpan sintetis khusus tes beban (hanya di *_test.go, tidak menambah store in-memory di produksi).
// Seluruh data memakai awalan NIK 9999 dan teks sintetis.

type stubLoket struct {
	pasien    []loket.Pasien
	kunjungan []loket.KunjunganUnit
}

func (s *stubLoket) SimpanPasien(context.Context, loket.Pasien) error { return nil }
func (s *stubLoket) SimpanKunjungan(context.Context, loket.Kunjungan, string) error {
	return nil
}
func (s *stubLoket) Muat(context.Context, time.Time) ([]loket.Pasien, []loket.KunjunganUnit, error) {
	return s.pasien, s.kunjungan, nil
}

type stubRajal struct {
	enc []rajal.Encounter
	add []rajal.Addendum
}

func (s *stubRajal) SimpanPemeriksaan(context.Context, rajal.Encounter, time.Time) error {
	return nil
}
func (s *stubRajal) MuatPemeriksaan(context.Context, time.Time) ([]rajal.Encounter, error) {
	return s.enc, nil
}
func (s *stubRajal) TambahAddendum(_ context.Context, a rajal.Addendum, _ time.Time) (rajal.Addendum, bool, error) {
	return a, true, nil
}
func (s *stubRajal) MuatAddendum(context.Context, time.Time) ([]rajal.Addendum, error) {
	return s.add, nil
}

type stubApotek struct {
	stok  []apotek.Batch
	serah []apotek.Penyerahan
	dist  []apotek.Distribusi
	sbbk  []apotek.SBBK
}

func (s *stubApotek) AdaStok(context.Context) (bool, error)                   { return true, nil }
func (s *stubApotek) TambahStok(context.Context, apotek.Batch) (int64, error) { return 0, nil }
func (s *stubApotek) MuatStok(context.Context) ([]apotek.Batch, error)        { return s.stok, nil }
func (s *stubApotek) MuatPenyerahan(context.Context, time.Time) ([]apotek.Penyerahan, error) {
	return s.serah, nil
}
func (s *stubApotek) Serahkan(context.Context, apotek.Penyerahan, time.Time) error { return nil }
func (s *stubApotek) Terima(context.Context, apotek.Batch, string, string) (int64, error) {
	return 0, nil
}
func (s *stubApotek) Koreksi(context.Context, string, int64, int, int, string, string, string) error {
	return nil
}
func (s *stubApotek) EditCepat(context.Context, string, int64, string, string, int, int, string, string) error {
	return nil
}
func (s *stubApotek) MutasiTerbaru(context.Context, string, time.Time, int) ([]apotek.Mutasi, error) {
	return nil, nil
}
func (s *stubApotek) RekapMutasi(context.Context, string, time.Time, time.Time) ([]apotek.RekapMutasi, error) {
	return nil, nil
}
func (s *stubApotek) RekapPemakaian(context.Context, string, time.Time, time.Time) ([]apotek.PemakaianObat, error) {
	return nil, nil
}
func (s *stubApotek) Kirim(context.Context, apotek.Distribusi, []apotek.Langkah) ([]int64, error) {
	return nil, nil
}
func (s *stubApotek) TerimaKiriman(context.Context, apotek.Distribusi, []apotek.Langkah) ([]int64, error) {
	return nil, nil
}
func (s *stubApotek) MuatDistribusi(context.Context, time.Time) ([]apotek.Distribusi, error) {
	return s.dist, nil
}
func (s *stubApotek) KirimSBBK(context.Context, apotek.SBBK) (string, []int64, error) {
	return "", nil, nil
}
func (s *stubApotek) MuatSBBK(context.Context, time.Time) ([]apotek.SBBK, error) {
	return s.sbbk, nil
}
func (s *stubApotek) SBBKByNomor(context.Context, string) (apotek.SBBK, bool, error) {
	return apotek.SBBK{}, false, nil
}
func (s *stubApotek) KoreksiSBBK(context.Context, apotek.SBBKKoreksi) (string, []int64, error) {
	return "", nil, nil
}
func (s *stubApotek) MuatSBBKKoreksi(context.Context, time.Time) ([]apotek.SBBKKoreksi, error) {
	return nil, nil
}
func (s *stubApotek) SBBKKoreksiBySBBK(context.Context, string) (apotek.SBBKKoreksi, bool, error) {
	return apotek.SBBKKoreksi{}, false, nil
}
func (s *stubApotek) SimpanPengajuanLPLPO(context.Context, apotek.PengajuanLPLPO) error {
	return nil
}
func (s *stubApotek) SetujuiPengajuanLPLPO(context.Context, apotek.PengajuanLPLPO) error {
	return nil
}
func (s *stubApotek) MuatPengajuanLPLPO(context.Context, time.Time) ([]apotek.PengajuanLPLPO, error) {
	return nil, nil
}

type stubLab struct{ hasil []lab.Hasil }

func (s *stubLab) Simpan(context.Context, lab.Hasil, time.Time) error { return nil }
func (s *stubLab) Muat(context.Context, time.Time) ([]lab.Hasil, error) {
	return s.hasil, nil
}

type stubLabkesda struct{ data []labkesda.Spesimen }

func (s *stubLabkesda) Baru(context.Context, labkesda.Spesimen) (string, error) { return "", nil }
func (s *stubLabkesda) Ubah(context.Context, labkesda.Spesimen, string) error   { return nil }
func (s *stubLabkesda) Muat(context.Context, time.Time) ([]labkesda.Spesimen, error) {
	return s.data, nil
}

type stubRanap struct {
	rawat  []ranap.Rawat
	triase []ranap.CatatTriase
	klaim  []ranap.Klaim
}

func (s *stubRanap) Simpan(context.Context, ranap.Rawat) error { return nil }
func (s *stubRanap) Muat(context.Context, time.Time) ([]ranap.Rawat, error) {
	return s.rawat, nil
}
func (s *stubRanap) NomorTerakhir(context.Context) (int, error)       { return len(s.rawat), nil }
func (s *stubRanap) SimpanKlaim(context.Context, ranap.Klaim) error   { return nil }
func (s *stubRanap) MuatKlaim(context.Context) ([]ranap.Klaim, error) { return s.klaim, nil }
func (s *stubRanap) SimpanTriase(context.Context, ranap.CatatTriase, time.Time) error {
	return nil
}
func (s *stubRanap) MuatTriase(context.Context, time.Time) ([]ranap.CatatTriase, error) {
	return s.triase, nil
}

type hasilModul struct {
	nama      string
	entri     int
	muatDur   time.Duration
	deltaMB   float64
	puncakMB  float64
	kumulMB   float64
	inuseMB   float64
	sysMB     float64
	numGC     uint32
	goroutine int
}

type hasilProfilHeap struct {
	n         int
	modul     []hasilModul
	totalDur  time.Duration
	heapAlloc float64
	heapInuse float64
	sys       float64
	puncak    float64
	numGC     uint32
	goroutine int
}

const mib = float64(1 << 20)

var (
	bebanNamaDepan    = []string{"Ahmad", "Budi", "Citra", "Dewi", "Eka", "Fitri", "Gunawan", "Hendra", "Indah", "Joko"}
	bebanNamaBelakang = []string{"Santoso", "Wijaya", "Pratama", "Lestari", "Hidayat", "Saputra", "Nugroho", "Kusuma"}
	bebanDesa         = []string{"Mantangai", "Katunjung", "Sei Ahas", "Timpah", "Tambak Bajai", "Palingkau", "Basarang", "Selat"}
	bebanICD          = []string{"J06.9", "I10", "E11.9", "K29.7", "A09", "M54.5", "R50.9", "Z34.0"}
)

func bacaHeapSetelahGC() runtime.MemStats {
	runtime.GC()
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return ms
}

func muatStubLoket(t *testing.T, s *loket.Store, n int, units []loket.Unit, now time.Time) time.Duration {
	t.Helper()
	pas := make([]loket.Pasien, n)
	kun := make([]loket.KunjunganUnit, n)
	for i := 0; i < n; i++ {
		id := i + 1
		pid := fmt.Sprintf("P-%06d", id)
		nik := fmt.Sprintf("9999%012d", id)
		p := loket.Pasien{
			ID:         pid,
			NoRM:       fmt.Sprintf("RM-%06d", 100000+id),
			NIK:        nik,
			Nama:       bebanNamaDepan[i%len(bebanNamaDepan)] + " " + bebanNamaBelakang[(i/len(bebanNamaDepan))%len(bebanNamaBelakang)],
			JK:         []string{"L", "P"}[i%2],
			TglLahir:   time.Date(1950+i%60, time.Month(1+i%12), 1+i%28, 0, 0, 0, 0, time.UTC),
			Desa:       bebanDesa[i%len(bebanDesa)],
			StatusBPJS: "-",
		}
		if i%10 == 0 {
			p.NIK, p.NIKIbu = "", fmt.Sprintf("9999%012d", id+1)
		}
		if i%10 < 7 {
			p.NoBPJS, p.StatusBPJS = fmt.Sprintf("000%010d", id), "AKTIF"
		}
		if i%50 == 0 {
			p.Darurat = true
		}
		pas[i] = p
		u := units[i%len(units)]
		tgl := now.Add(-time.Duration(i%90) * 24 * time.Hour)
		kun[i] = loket.KunjunganUnit{
			UnitID: u.ID,
			Kunjungan: loket.Kunjungan{
				ID:       fmt.Sprintf("V-%06d", id),
				PasienID: pid,
				PoliKode: "umum",
				Nakes:    "dr. Contoh",
				Penjamin: []string{"BPJS", "UMUM"}[i%2],
				Jenis:    "Sakit",
				Nomor:    fmt.Sprintf("A-%03d", i%300+1),
				Tanggal:  tgl.Format("2006-01-02"),
				Daftar:   tgl,
				Status:   "SELESAI",
				Bayar: loket.Pembayaran{
					Status:     "DITANGGUNG_JKN",
					Total:      15000,
					Metode:     "TUNAI",
					NoKuitansi: fmt.Sprintf("KW/%s/%06d", u.ID, id),
					Dibayar:    tgl,
				},
			},
		}
	}
	mulai := time.Now()
	if err := s.PakaiPenyimpan(context.Background(), &stubLoket{pasien: pas, kunjungan: kun}, false); err != nil {
		t.Fatalf("muat loket: %v", err)
	}
	return time.Since(mulai)
}

func muatStubRajal(t *testing.T, s *rajal.Store, n int, units []loket.Unit, now time.Time) time.Duration {
	t.Helper()
	encs := make([]rajal.Encounter, n)
	adds := make([]rajal.Addendum, 0, n/50)
	for i := 0; i < n; i++ {
		id := i + 1
		vid := fmt.Sprintf("V-%06d", id)
		uid := units[i%len(units)].ID
		tgl := now.Add(-time.Duration(i%90) * 24 * time.Hour)
		dxKode := bebanICD[i%len(bebanICD)]
		e := rajal.Encounter{
			VID: vid,
			Fields: map[string]string{
				"keluhan_utama": "Demam dan batuk sejak dua hari lalu",
				"td_sis":        "120",
				"td_dia":        "80",
				"suhu":          "37,2",
				"nadi":          "82",
				"bb":            "60",
				"tb":            "165",
				"soap_s":        "Keluhan demam ringan, nafsu makan menurun",
				"soap_o":        "Keadaan umum baik, faring sedikit hiperemis",
				"soap_a":        "Diagnosis klinis sesuai ICD-10 " + dxKode,
				"soap_p":        "Terapi simtomatik, istirahat cukup, kontrol bila memberat",
			},
			Multi:       map[string][]string{},
			Dx:          []rajal.Dx{{Kode: dxKode, Display: "Diagnosis contoh", Kasus: rajal.KasusBaru}},
			Selesai:     true,
			SelesaiAt:   tgl,
			PemeriksaID: "dokter1",
			TTD: &rajal.TandaTangan{
				UserID:   "dokter1",
				Nama:     "dr. Contoh",
				Peran:    "dokter",
				Unit:     uid,
				Waktu:    tgl,
				Metode:   "PIN",
				PasienID: fmt.Sprintf("P-%06d", id),
			},
		}
		if i%2 == 0 {
			e.Dx = append(e.Dx, rajal.Dx{Kode: "R51", Display: "Nyeri kepala", Kasus: rajal.KasusBaru})
		}
		if i%4 != 0 { // 75% berisi resep (2–3 obat)
			nObat := 2 + i%2
			e.Resep = make([]rajal.Resep, nObat)
			for j := 0; j < nObat; j++ {
				e.Resep[j] = rajal.Resep{
					Kfa:    fmt.Sprintf("9300%04d", j+1),
					Nama:   fmt.Sprintf("Obat Contoh %d", j+1),
					Bentuk: "Tablet",
					Dosis:  "500 mg",
					Aturan: "3x1 sesudah makan",
					Jumlah: 10,
				}
			}
		}
		if i%5 == 0 { // 20% order lab
			e.Multi["lab"] = []string{"HB", "GDS", "LEUK"}
		}
		if i%20 < 3 { // 15% tindakan
			e.Tindakan = []rajal.Tindakan{{Kode: "TDK-01", Nama: "Tindakan rawat jalan contoh", Versi: "v1", Qty: 1}}
		}
		encs[i] = e
		if i%50 == 0 { // 2% addendum
			adds = append(adds, rajal.Addendum{
				ID:       int64(len(adds) + 1),
				VID:      vid,
				Unit:     uid,
				PasienID: fmt.Sprintf("P-%06d", id),
				UserID:   "dokter1",
				Nama:     "dr. Contoh",
				Peran:    "dokter",
				Waktu:    tgl.Add(time.Hour),
				Alasan:   "Tambahan catatan evaluasi",
				Bagian:   "anamnesis",
				Isi:      "Pasien menyampaikan riwayat alergi ringan",
				Metode:   "PIN",
			})
		}
	}
	mulai := time.Now()
	if err := s.PakaiPenyimpan(context.Background(), &stubRajal{enc: encs, add: adds}); err != nil {
		t.Fatalf("muat rajal: %v", err)
	}
	return time.Since(mulai)
}

func muatStubApotek(t *testing.T, s *apotek.Store, n int, units []loket.Unit, now time.Time) time.Duration {
	t.Helper()
	// 27 lokasi (26 Puskesmas + GFK) × 30 obat × 2 batch = 1.620 batch.
	stok := make([]apotek.Batch, 0, (len(units)+1)*30*2)
	var bid int64
	for u := -1; u < len(units); u++ {
		uid := apotek.UnitGFK
		if u >= 0 {
			uid = units[u].ID
		}
		for o := 0; o < 30; o++ {
			for b := 0; b < 2; b++ {
				bid++
				stok = append(stok, apotek.Batch{
					ID:     bid,
					Unit:   uid,
					KFA:    fmt.Sprintf("9300%04d", o+1),
					Nama:   fmt.Sprintf("Obat Contoh %d", o+1),
					Batch:  fmt.Sprintf("B-%04d", bid),
					ED:     now.AddDate(0, 6+b*6, 0),
					Jumlah: 500,
				})
			}
		}
	}
	nSerah := n * 3 / 4
	serah := make([]apotek.Penyerahan, nSerah)
	for i := 0; i < nSerah; i++ {
		id := i + 1
		tgl := now.Add(-time.Duration(i%90) * 24 * time.Hour)
		nBaris := 2 + i%2
		baris := make([]apotek.BarisSerah, nBaris)
		for j := 0; j < nBaris; j++ {
			baris[j] = apotek.BarisSerah{
				KFA:     fmt.Sprintf("9300%04d", j+1),
				Nama:    fmt.Sprintf("Obat Contoh %d", j+1),
				Dosis:   "500 mg",
				Aturan:  "3x1",
				Diminta: 10,
				Diberi:  10,
				Alokasi: []apotek.Alokasi{{BatchID: int64(j + 1), Batch: "B-0001", ED: now.AddDate(1, 0, 0), Jumlah: 10}},
			}
		}
		serah[i] = apotek.Penyerahan{
			VID:       fmt.Sprintf("V-%06d", id),
			Unit:      units[i%len(units)].ID,
			Waktu:     tgl,
			OlehID:    "apoteker1",
			OlehNama:  "Apt. Contoh",
			OlehPeran: "apoteker_unit",
			Penerima:  "Pasien Contoh",
			Telaah:    []string{"administratif", "farmasetik", "klinis"},
			Baris:     baris,
		}
	}
	dist := make([]apotek.Distribusi, 200)
	for i := range dist {
		dist[i] = apotek.Distribusi{
			ID:          fmt.Sprintf("DIST-%04d", i+1),
			Unit:        units[i%len(units)].ID,
			Desa:        "6203012001",
			Status:      apotek.StatusDiterima,
			DikirimOleh: "Apt. Contoh",
			Dikirim:     now.Add(-time.Duration(i%90) * 24 * time.Hour),
			Item:        []apotek.ItemDistribusi{{KFA: "93000001", Nama: "Obat Contoh 1", Batch: "B-0001", ED: now.AddDate(1, 0, 0), Jumlah: 50}},
		}
	}
	sbbk := make([]apotek.SBBK, 100)
	for i := range sbbk {
		sbbk[i] = apotek.SBBK{
			Nomor:  fmt.Sprintf("SBBK/2026/%04d", i+1),
			Asal:   apotek.UnitGFK,
			Tujuan: units[i%len(units)].ID,
			Oleh:   "GFK Contoh",
			Waktu:  now.Add(-time.Duration(i%90) * 24 * time.Hour),
			Item:   []apotek.ItemSBBK{{KFA: "93000001", Nama: "Obat Contoh 1", Batch: "B-0001", ED: now.AddDate(1, 0, 0), Jumlah: 500, SumberID: 1}},
		}
	}
	mulai := time.Now()
	if err := s.PakaiPenyimpan(context.Background(), &stubApotek{stok: stok, serah: serah, dist: dist, sbbk: sbbk}, false); err != nil {
		t.Fatalf("muat apotek: %v", err)
	}
	return time.Since(mulai)
}

func muatStubLab(t *testing.T, s *lab.Store, n int, units []loket.Unit, now time.Time) time.Duration {
	t.Helper()
	nLab := n / 5
	hasil := make([]lab.Hasil, nLab)
	for i := 0; i < nLab; i++ {
		tgl := now.Add(-time.Duration(i%90) * 24 * time.Hour)
		hasil[i] = lab.Hasil{
			VID:  fmt.Sprintf("V-%06d", i+1),
			Unit: units[i%len(units)].ID,
			Item: []lab.Item{
				{Kode: "HB", Nilai: "13.2", Tanda: "N"},
				{Kode: "GDS", Nilai: "110", Tanda: "N"},
				{Kode: "LEUK", Nilai: "7200", Tanda: "N"},
			},
			DiisiOleh:   "Analis Contoh",
			DiisiAt:     tgl,
			Valid:       true,
			ValidOleh:   "PJ Lab Contoh",
			ValidOlehID: "lab1",
			ValidAt:     tgl.Add(15 * time.Minute),
		}
	}
	mulai := time.Now()
	if err := s.PakaiPenyimpan(context.Background(), &stubLab{hasil: hasil}); err != nil {
		t.Fatalf("muat lab: %v", err)
	}
	return time.Since(mulai)
}

func muatStubLabkesda(t *testing.T, s *labkesda.Store, n int, units []loket.Unit, now time.Time) time.Duration {
	t.Helper()
	nSp := n / 50
	data := make([]labkesda.Spesimen, nSp)
	for i := 0; i < nSp; i++ {
		tgl := now.Add(-time.Duration(i%90) * 24 * time.Hour)
		data[i] = labkesda.Spesimen{
			Kode:      fmt.Sprintf("LAB-2026-%06d", i+1),
			VID:       fmt.Sprintf("V-%06d", i+1),
			UnitAsal:  units[i%len(units)].ID,
			NamaSamar: "A*** S***",
			JK:        []string{"L", "P"}[i%2],
			Umur:      "34 th",
			Tes:       []string{"HB", "GDS"},
			Status:    labkesda.StatusSelesai,
			Hasil:     map[string]string{"HB": "13.0", "GDS": "108"},
			Dibuat:    tgl,
			Riwayat: []labkesda.Langkah{
				{Status: labkesda.StatusDikirim, Waktu: tgl, Oleh: "Lab PKM"},
				{Status: labkesda.StatusDiterima, Waktu: tgl.Add(time.Hour), Oleh: "Labkesda"},
				{Status: labkesda.StatusSelesai, Waktu: tgl.Add(4 * time.Hour), Oleh: "PJ Labkesda"},
			},
		}
	}
	mulai := time.Now()
	if err := s.PakaiPenyimpan(context.Background(), &stubLabkesda{data: data}); err != nil {
		t.Fatalf("muat labkesda: %v", err)
	}
	return time.Since(mulai)
}

func muatStubRanap(t *testing.T, s *ranap.Store, n int, units []loket.Unit, now time.Time) time.Duration {
	t.Helper()
	var ranapUnits []loket.Unit
	for _, u := range units {
		if u.Ranap() {
			ranapUnits = append(ranapUnits, u)
		}
	}
	if len(ranapUnits) == 0 {
		ranapUnits = units
	}
	nRawat := n * 3 / 100
	rawat := make([]ranap.Rawat, nRawat)
	klaim := make([]ranap.Klaim, nRawat)
	for i := 0; i < nRawat; i++ {
		id := i + 1
		rid := fmt.Sprintf("R-%06d", id)
		uid := ranapUnits[i%len(ranapUnits)].ID
		tgl := now.Add(-time.Duration(i%90) * 24 * time.Hour)
		obs := make([]ranap.Observasi, 4)
		for j := range obs {
			obs[j] = ranap.Observasi{Waktu: tgl.Add(time.Duration(j*6) * time.Hour), RR: 18, SpO2: 98, Sistolik: 120, Diastolik: 80, Nadi: 80, Suhu: 368, Oleh: "Perawat"}
		}
		cppt := make([]ranap.CPPT, 3)
		for j := range cppt {
			cppt[j] = ranap.CPPT{Waktu: tgl.Add(time.Duration(j*12) * time.Hour), Profesi: "Dokter", Oleh: "dr. Contoh", S: "Demam berkurang", O: "TTV stabil", A: "Perbaikan klinis", P: "Lanjut terapi"}
		}
		obat := make([]ranap.Obat, 2)
		for j := range obat {
			obat[j] = ranap.Obat{
				Nama: fmt.Sprintf("Obat Ranap %d", j+1), Dosis: "500 mg", Rute: "Oral", Frekuensi: "3x1", Mulai: tgl, Oleh: "dr. Contoh",
				MAR: []ranap.MAR{
					{Waktu: tgl, Kode: "DIBERI", Oleh: "Perawat"},
					{Waktu: tgl.Add(8 * time.Hour), Kode: "DIBERI", Oleh: "Perawat"},
					{Waktu: tgl.Add(16 * time.Hour), Kode: "DIBERI", Oleh: "Perawat"},
				},
			}
		}
		pulang := tgl.Add(48 * time.Hour)
		rawat[i] = ranap.Rawat{
			ID:        rid,
			Nomor:     id,
			Unit:      uid,
			PasienID:  fmt.Sprintf("P-%06d", id),
			AsalVID:   fmt.Sprintf("V-%06d", id),
			Masuk:     tgl,
			Bed:       "B-01",
			DPJP:      "dr. Contoh",
			Indikasi:  "Observasi demam dan dehidrasi ringan",
			DxMasuk:   []rajal.Dx{{Kode: "A09", Display: "Gastroenteritis contoh"}},
			Asesmen:   map[string]string{"keluhan": "Diare cair", "riwayat": "Tidak ada alergi obat"},
			Observasi: obs,
			CPPT:      cppt,
			Obat:      obat,
			Pulang: &ranap.Pulang{
				Waktu: pulang, Cara: "SEMBUH", Kondisi: "Membaik",
				Dx: []rajal.Dx{{Kode: "A09", Display: "Gastroenteritis contoh"}}, Resume: "Pasien pulang dalam kondisi stabil", Oleh: "dr. Contoh",
			},
		}
		klaim[i] = ranap.Klaim{
			RawatID: rid, Unit: uid, NilaiKlaim: 750000, Diubah: pulang, Oleh: "Admin PKM",
		}
	}
	nTriase := n * 5 / 100
	triase := make([]ranap.CatatTriase, nTriase)
	for i := 0; i < nTriase; i++ {
		tgl := now.Add(-time.Duration(i%90) * 24 * time.Hour)
		triase[i] = ranap.CatatTriase{
			VID:  fmt.Sprintf("V-%06d", i+1),
			Unit: ranapUnits[i%len(ranapUnits)].ID,
			Riwayat: []ranap.Triase{{
				Waktu: tgl, Keluhan: "Sesak ringan / demam", A: "Bebas", B: "Spontan", C: "Stabil", Kategori: "KUNING", Oleh: "Perawat UGD",
			}},
		}
	}
	mulai := time.Now()
	if err := s.PakaiPenyimpan(context.Background(), &stubRanap{rawat: rawat, triase: triase, klaim: klaim}); err != nil {
		t.Fatalf("muat ranap: %v", err)
	}
	return time.Since(mulai)
}

func ukurProfilHeap(t *testing.T, n int) hasilProfilHeap {
	t.Helper()
	now := time.Now().In(loket.WIB)
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("loket.NewStore: %v", err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("rajal.LoadCatalog: %v", err)
	}
	mRanap, err := ranap.MuatMaster(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("ranap.MuatMaster: %v", err)
	}
	units := lk.Units
	rj := rajal.NewStore(lk, cat)
	ap := apotek.NewStore(rj)
	lb := lab.NewStore(rj)
	lkd := labkesda.NewStore(rj)
	rn := ranap.NewStore(rj, mRanap)

	hasil := hasilProfilHeap{n: n}
	catat := func(nama string, entri int, dur time.Duration, sebelum, puncak, sesudah runtime.MemStats) {
		delta := float64(int64(sesudah.HeapAlloc)-int64(sebelum.HeapAlloc)) / mib // #nosec G115 -- selisih ukuran heap uji
		pMB := float64(puncak.HeapAlloc) / mib
		if pMB > hasil.puncak {
			hasil.puncak = pMB
		}
		hasil.totalDur += dur
		hasil.modul = append(hasil.modul, hasilModul{
			nama:      nama,
			entri:     entri,
			muatDur:   dur,
			deltaMB:   delta,
			puncakMB:  pMB,
			kumulMB:   float64(sesudah.HeapAlloc) / mib,
			inuseMB:   float64(sesudah.HeapInuse) / mib,
			sysMB:     float64(sesudah.Sys) / mib,
			numGC:     sesudah.NumGC,
			goroutine: runtime.NumGoroutine(),
		})
	}

	var sebelum, puncak, sesudah runtime.MemStats

	// 1. Loket
	sebelum = bacaHeapSetelahGC()
	dur := muatStubLoket(t, lk, n, units, now)
	runtime.ReadMemStats(&puncak)
	sesudah = bacaHeapSetelahGC()
	pas, kun := lk.JumlahEntri()
	catat("loket (pasien+kunjungan)", pas+kun, dur, sebelum, puncak, sesudah)

	// 2. Rajal
	sebelum = sesudah
	dur = muatStubRajal(t, rj, n, units, now)
	runtime.ReadMemStats(&puncak)
	sesudah = bacaHeapSetelahGC()
	enc, add := rj.JumlahEntri()
	catat("rajal (enc+addendum)", enc+add, dur, sebelum, puncak, sesudah)

	// 3. Apotek
	sebelum = sesudah
	dur = muatStubApotek(t, ap, n, units, now)
	runtime.ReadMemStats(&puncak)
	sesudah = bacaHeapSetelahGC()
	serah, batch, dist, sbbk := ap.JumlahEntri()
	catat("apotek (serah+stok+dist+sbbk)", serah+batch+dist+sbbk, dur, sebelum, puncak, sesudah)

	// 4. Lab
	sebelum = sesudah
	dur = muatStubLab(t, lb, n, units, now)
	runtime.ReadMemStats(&puncak)
	sesudah = bacaHeapSetelahGC()
	catat("lab (hasil)", lb.JumlahEntri(), dur, sebelum, puncak, sesudah)

	// 5. Labkesda
	sebelum = sesudah
	dur = muatStubLabkesda(t, lkd, n, units, now)
	runtime.ReadMemStats(&puncak)
	sesudah = bacaHeapSetelahGC()
	catat("labkesda (spesimen)", lkd.JumlahEntri(), dur, sebelum, puncak, sesudah)

	// 6. Ranap
	sebelum = sesudah
	dur = muatStubRanap(t, rn, n, units, now)
	runtime.ReadMemStats(&puncak)
	sesudah = bacaHeapSetelahGC()
	rwt, tr, klm := rn.JumlahEntri()
	catat("ranap (episode+triase+klaim)", rwt+tr+klm, dur, sebelum, puncak, sesudah)

	hasil.heapAlloc = float64(sesudah.HeapAlloc) / mib
	hasil.heapInuse = float64(sesudah.HeapInuse) / mib
	hasil.sys = float64(sesudah.Sys) / mib
	hasil.numGC = sesudah.NumGC
	hasil.goroutine = runtime.NumGoroutine()

	runtime.KeepAlive(lk)
	runtime.KeepAlive(rj)
	runtime.KeepAlive(ap)
	runtime.KeepAlive(lb)
	runtime.KeepAlive(lkd)
	runtime.KeepAlive(rn)
	return hasil
}

// TestProfilHeapRingan selalu berjalan di CI untuk memastikan generator sintetis dan JumlahEntri 6 store tetap selaras.
func TestProfilHeapRingan(t *testing.T) {
	h := ukurProfilHeap(t, 100)
	if len(h.modul) != 6 {
		t.Fatalf("jumlah modul = %d, want 6", len(h.modul))
	}
	wantEntri := []int{200, 102, 1995, 20, 2, 11}
	for i, m := range h.modul {
		// Batas entri apotek bergantung jumlah unit di data embedded (26 PKM + GFK = 27).
		if i == 2 {
			if m.entri < 375 {
				t.Errorf("%s entri = %d, terlalu kecil", m.nama, m.entri)
			}
			continue
		}
		if m.entri != wantEntri[i] {
			t.Errorf("%s entri = %d, want %d", m.nama, m.entri, wantEntri[i])
		}
	}
}

// TestProfilHeapSkalaBesar mengukur RAM nyata pada 100.000 dan 300.000 pasien+kunjungan (jendela 90 hari).
// Dipagari SIKDA_UJI_BEBAN=1 agar go test -race ./... di CI tidak melambat atau kehabisan RAM.
// Jalankan tanpa -race: SIKDA_UJI_BEBAN=1 go test -v -run TestProfilHeapSkalaBesar -timeout 15m ./cmd/server
func TestProfilHeapSkalaBesar(t *testing.T) {
	if os.Getenv("SIKDA_UJI_BEBAN") != "1" {
		t.Skip("lewati uji beban skala besar (set SIKDA_UJI_BEBAN=1 untuk menjalankan)")
	}
	const batas3GB = 3 * 1024.0 // 3 GiB dalam MiB
	var hasil []hasilProfilHeap
	for _, n := range []int{100_000, 300_000} {
		h := ukurProfilHeap(t, n)
		hasil = append(hasil, h)
		t.Logf("\n=== Skala %d pasien + %d kunjungan (90 hari) ===", n, n)
		t.Logf("%-30s %9s %10s %10s %10s %10s %10s %6s %4s",
			"Modul", "Entri", "Waktu", "DeltaMB", "PuncakMB", "KumulMB", "InuseMB", "NumGC", "Gor")
		for _, m := range h.modul {
			t.Logf("%-30s %9d %10s %10.1f %10.1f %10.1f %10.1f %6d %4d",
				m.nama, m.entri, m.muatDur.Round(time.Millisecond), m.deltaMB, m.puncakMB, m.kumulMB, m.inuseMB, m.numGC, m.goroutine)
		}
		t.Logf("TOTAL: waktu=%s HeapAlloc=%.1f MB HeapInuse=%.1f MB (%.1f%% dari 3 GB) Sys=%.1f MB Puncak=%.1f MB NumGC=%d Goroutine=%d",
			h.totalDur.Round(time.Millisecond), h.heapAlloc, h.heapInuse, h.heapInuse*100/batas3GB, h.sys, h.puncak, h.numGC, h.goroutine)
		runtime.GC()
		runtime.GC()
		debug.FreeOSMemory()
	}
	if len(hasil) == 2 {
		a, b := hasil[0], hasil[1]
		tumbuhAlloc := (b.heapAlloc - a.heapAlloc) / 2
		tumbuhInuse := (b.heapInuse - a.heapInuse) / 2
		tumbuhSys := (b.sys - a.sys) / 2
		t.Logf("\n=== Pertumbuhan per 100.000 kunjungan (dari 100k -> 300k) ===")
		t.Logf("HeapAlloc: +%.1f MB/100k | HeapInuse: +%.1f MB/100k | Sys: +%.1f MB/100k", tumbuhAlloc, tumbuhInuse, tumbuhSys)
		t.Logf("Sisa terhadap batas container Go 3 GB pada 300k: HeapInuse=%.1f MB (%.1f%% terpakai)", b.heapInuse, b.heapInuse*100/batas3GB)
	}
}
