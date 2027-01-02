package loket

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// sumberUji menggantikan modul rawat inap. Bila s diisi, Penerimaan memanggil Rekap di dalamnya: itu hanya selesai bila kunci
// Store sudah dilepas sebelum sumber dipanggil (bukti tidak ada urutan kunci lintas Store).
type sumberUji struct {
	s            *Store
	u            Unit
	hasil        PenerimaanLuar
	galat        error
	dipakai      int
	dari, sampai time.Time
}

func (x *sumberUji) Penerimaan(_ context.Context, unit string, dari, sampai time.Time) (PenerimaanLuar, error) {
	x.dipakai++
	x.dari, x.sampai = dari, sampai
	if x.s != nil {
		_ = x.s.Rekap(x.u, dari)
	}
	if x.galat != nil {
		return PenerimaanLuar{Sumber: "Rawat inap"}, x.galat
	}
	return x.hasil, nil
}

func storeRekapUji() (*Store, Unit, time.Time) {
	tanggal := time.Date(2026, 12, 12, 0, 0, 0, 0, WIB)
	bayar := time.Date(2026, 12, 12, 10, 30, 0, 0, WIB)
	k := &Kunjungan{ID: "V-1", Tanggal: "2026-12-12", Bayar: Pembayaran{Status: "LUNAS", Total: 100, Metode: "Tunai", NoKuitansi: "KW-1", Dibayar: bayar,
		Items: []Item{{Kode: "A.1", Qty: 1, Jumlah: 100}}}}
	s := &Store{
		Tarif:     []Tarif{{Kode: "A.1", Kelompok: "Rawat Jalan", Uraian: "Pemeriksaan"}, {Kode: "E.2", Kelompok: "Pelayanan Rawat Inap", Uraian: "Tarif Rawat Inap"}},
		kunjungan: map[string]*Kunjungan{k.ID: k}, urutan: []string{k.ID}, unitOf: map[string]string{k.ID: "pkm-uji"},
	}
	return s, Unit{ID: "pkm-uji"}, tanggal
}

func TestRekapLengkapMenggabungkanRawatInap(t *testing.T) {
	s, u, tanggal := storeRekapUji()
	x := &sumberUji{s: s, u: u, hasil: PenerimaanLuar{Sumber: "Rawat inap", JKN: 2,
		Lunas: []PenerimaanKuitansi{
			{Nomor: "KWR/1", Waktu: tanggal.Add(9 * time.Hour), Metode: "QRIS (simulasi)", Total: 300, Items: []Item{{Kode: "E.2", Qty: 3, Jumlah: 225}, {Kode: "A.1", Qty: 1, Jumlah: 75}}},
			{Nomor: "KWR/2", Waktu: tanggal.Add(11 * time.Hour), Metode: "Tunai", Total: 50, Items: []Item{{Kode: "E.2", Qty: 1, Jumlah: 50}}},
		},
		Batal: []PenerimaanBatal{{Nomor: "KWR/0", Waktu: tanggal.Add(8 * time.Hour), Total: 999, Alasan: "Salah hitung"}, {Nomor: "KWR/0B", Waktu: tanggal.Add(8*time.Hour + time.Minute), Total: 999, Alasan: "Salah lagi"}}}}
	s.SetSumberPenerimaan(x)

	r, err := s.RekapLengkap(context.Background(), u, tanggal.Add(15*time.Hour)) // jam di dalam hari tidak mengubah hari rekap
	if err != nil {
		t.Fatal(err)
	}
	if x.dipakai != 1 || !x.dari.Equal(tanggal) || !x.sampai.Equal(tanggal.AddDate(0, 0, 1)) {
		t.Errorf("rentang sumber = %v sampai %v (%d panggilan), want satu hari WIB penuh", x.dari, x.sampai, x.dipakai)
	}
	if r.TotalLunas != 450 || r.Metode[0].Total != 150 || r.Metode[1].Total != 300 {
		t.Errorf("total = %d, metode = %+v, want 450 (Tunai 150, QRIS 300)", r.TotalLunas, r.Metode)
	}
	if len(r.PerSumber) != 2 || r.PerSumber[0] != (SumberRekap{SumberRawatJalan, 1, 100}) || r.PerSumber[1] != (SumberRekap{"Rawat inap", 2, 350}) {
		t.Errorf("PerSumber = %+v", r.PerSumber)
	}
	if !r.JKNAda || r.JKNRanap != 2 {
		t.Errorf("JKN = %v %d, want informasi 2", r.JKNAda, r.JKNRanap)
	}
	if len(r.Kuitansi) != 3 || r.Kuitansi[0].Nomor != "KWR/1" || r.Kuitansi[0].Sumber != "Rawat inap" || r.Kuitansi[1].Nomor != "KW-1" || r.Kuitansi[1].Sumber != SumberRawatJalan || r.Kuitansi[2].Nomor != "KWR/2" {
		t.Errorf("kuitansi (harus urut waktu) = %+v", r.Kuitansi)
	}
	if len(r.Batal) != 2 || r.Batal[0].Nomor != "KWR/0" || r.Batal[1].Nomor != "KWR/0B" || r.Batal[0].Sumber != "Rawat inap" {
		t.Errorf("batal = %+v (dua pembatalan satu hari tidak boleh hilang)", r.Batal)
	}
	for _, tr := range r.Tarif {
		switch tr.Kode {
		case "E.2":
			if tr.JumlahItem != 4 || tr.Total != 275 {
				t.Errorf("E.2 = %+v, want 4 item Rp275", tr)
			}
		case "A.1":
			if tr.JumlahItem != 2 || tr.Total != 175 {
				t.Errorf("A.1 = %+v, want 2 item Rp175 (rawat jalan 100 + rawat inap 75)", tr)
			}
		}
	}
	for _, kl := range r.Kelompok {
		if kl.Nama == "Pelayanan Rawat Inap" && kl.Total != 275 {
			t.Errorf("kelompok rawat inap = %d, want 275", kl.Total)
		}
	}
}

// Sumber gagal: rekap tidak disajikan sebagian (total kas tidak boleh tampak lengkap padahal tidak).
func TestRekapLengkapGagalTertutup(t *testing.T) {
	s, u, tanggal := storeRekapUji()
	s.SetSumberPenerimaan(&sumberUji{galat: errors.New("database tidak tersedia")})
	r, err := s.RekapLengkap(context.Background(), u, tanggal)
	if !errors.Is(err, ErrSumberRekap) || r.TotalLunas != 0 || len(r.Kuitansi) != 0 {
		t.Errorf("rekap = %+v err %v, want ErrSumberRekap tanpa data sebagian", r, err)
	}
}

// Tanpa sumber (mode rawat jalan saja) hasilnya sama dengan Rekap ditambah satu baris sumber.
func TestRekapLengkapTanpaSumber(t *testing.T) {
	s, u, tanggal := storeRekapUji()
	r, err := s.RekapLengkap(context.Background(), u, tanggal)
	if err != nil || r.TotalLunas != 100 || len(r.PerSumber) != 1 || r.JKNAda {
		t.Errorf("rekap = %+v err %v", r, err)
	}
}

func TestRekapXLSXMemuatSumberDanJKN(t *testing.T) {
	s, u, tanggal := storeRekapUji()
	s.SetSumberPenerimaan(&sumberUji{hasil: PenerimaanLuar{Sumber: "Rawat inap", JKN: 3,
		Lunas: []PenerimaanKuitansi{{Nomor: "KWR/1", Waktu: tanggal.Add(9 * time.Hour), Metode: "Tunai", Total: 50}},
		Batal: []PenerimaanBatal{{Nomor: "=KWR/0", Waktu: tanggal.Add(8 * time.Hour), Total: 1, Alasan: "=SUM(1)"}}}})
	r, err := s.RekapLengkap(context.Background(), u, tanggal)
	if err != nil {
		t.Fatal(err)
	}
	data, err := buatRekapXLSX(r)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	ringkasan, _ := f.GetRows("Ringkasan")
	var persumber, jkn int
	for _, row := range ringkasan {
		if len(row) >= 2 && row[0] == "Penerimaan per sumber" {
			persumber++
		}
		if len(row) >= 3 && row[0] == "Informasi bukan kas" && row[2] == "3" {
			jkn++
		}
	}
	if persumber != 2 || jkn != 1 {
		t.Errorf("ringkasan: %d baris per sumber, %d baris JKN; rows = %v", persumber, jkn, ringkasan)
	}
	kuitansi, _ := f.GetRows("Kuitansi")
	if len(kuitansi) != 3 || kuitansi[0][3] != "Sumber" || kuitansi[1][3] != "Rawat inap" || kuitansi[2][3] != "Rawat jalan" {
		t.Errorf("kuitansi = %v", kuitansi)
	}
	batal, _ := f.GetRows("Batal")
	if len(batal) != 2 || batal[1][4] != "Rawat inap" || batal[1][0] != "'=KWR/0" || batal[1][3] != "'=SUM(1)" {
		t.Errorf("batal = %v (formula harus dinetralkan)", batal)
	}
}
