package loket

import (
	"bytes"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func TestRekapMenghitungStatusDanPenerimaan(t *testing.T) {
	tanggal := time.Date(2026, 12, 12, 0, 0, 0, 0, WIB)
	waktuBayar := time.Date(2026, 12, 12, 10, 30, 0, 0, WIB)
	kunjungan := []Kunjungan{
		{ID: "V-1", Tanggal: "2026-12-12", Bayar: Pembayaran{
			Status: "LUNAS", Total: 150, Metode: "Tunai", NoKuitansi: "KW-1", Dibayar: waktuBayar,
			Items: []Item{{Kode: "A.1", Qty: 1, Jumlah: 100}, {Kode: "A.2", Qty: 1, Jumlah: 50}},
		}},
		{ID: "V-2", Tanggal: "2026-12-12", Bayar: Pembayaran{
			Status: "LUNAS", Total: 200, Metode: "QRIS (simulasi)", NoKuitansi: "KW-2-BARU", Dibayar: waktuBayar.Add(2 * time.Minute),
			Items: []Item{{Kode: "A.1", Qty: 2, Jumlah: 200}},
			Batal: []KuitansiBatal{{
				NoKuitansi: "KW-2", Total: 900, Metode: "Tunai", Dibayar: waktuBayar.Add(time.Minute),
				Items: []Item{{Kode: "A.1", Qty: 9, Jumlah: 900}}, Alasan: "Salah rincian tarif", Waktu: waktuBayar.Add(90 * time.Second),
			}},
		}},
		{ID: "V-3", Tanggal: "2026-12-12", Bayar: Pembayaran{Status: "DITANGGUNG_JKN"}},
		{ID: "V-4", Tanggal: "2026-12-12", Bayar: Pembayaran{Status: "TANPA_RETRIBUSI"}},
		{ID: "V-5", Tanggal: "2026-12-12", Bayar: Pembayaran{Status: "BELUM", Total: 999}},
	}
	s := &Store{
		Tarif: []Tarif{
			{Kode: "A.1", Kelompok: "Administrasi", Uraian: "Pendaftaran"},
			{Kode: "A.2", Kelompok: "Administrasi", Uraian: "Kartu"},
		},
		kunjungan: make(map[string]*Kunjungan, len(kunjungan)),
		urutan:    make([]string, 0, len(kunjungan)),
		unitOf:    make(map[string]string, len(kunjungan)),
	}
	for i := range kunjungan {
		k := &kunjungan[i]
		s.kunjungan[k.ID] = k
		s.urutan = append(s.urutan, k.ID)
		s.unitOf[k.ID] = "pkm-uji"
	}

	got := s.Rekap(Unit{ID: "pkm-uji"}, tanggal)
	counts := make(map[string]int, len(got.Kunjungan))
	for _, status := range got.Kunjungan {
		counts[status.Status] = status.Jumlah
	}
	for status, want := range map[string]int{
		"LUNAS": 2, "DITANGGUNG_JKN": 1, "TANPA_RETRIBUSI": 1, "BELUM": 1,
	} {
		if counts[status] != want {
			t.Errorf("kunjungan %s = %d, want %d", status, counts[status], want)
		}
	}
	if got.TotalLunas != 350 {
		t.Errorf("total lunas = %d, want 350", got.TotalLunas)
	}
	if got.Metode[0].Total != 150 || got.Metode[1].Total != 200 {
		t.Errorf("total per metode = %+v, want Tunai 150 dan QRIS 200", got.Metode)
	}
	if len(got.Tarif) != 2 || got.Tarif[0].JumlahItem != 3 || got.Tarif[0].Total != 300 ||
		got.Tarif[1].JumlahItem != 1 || got.Tarif[1].Total != 50 {
		t.Errorf("total per kode tarif = %+v", got.Tarif)
	}
	if len(got.Kelompok) != 1 || got.Kelompok[0].Total != 350 {
		t.Errorf("total per kelompok = %+v, want Administrasi 350", got.Kelompok)
	}
	if len(got.Kuitansi) != 2 {
		t.Errorf("jumlah kuitansi = %d, want 2", len(got.Kuitansi))
	}
	if got.Kuitansi[1].Nomor != "KW-2-BARU" {
		t.Errorf("kuitansi aktif = %+v, want hanya KW-2-BARU", got.Kuitansi)
	}
	if len(got.Batal) != 1 || got.Batal[0].Nomor != "KW-2" || got.Batal[0].Total != 900 || got.Batal[0].Alasan != "Salah rincian tarif" {
		t.Errorf("kuitansi batal = %+v, want tercatat terpisah dari penerimaan", got.Batal)
	}
}

func TestRekapXLSXFormulaSafeText(t *testing.T) {
	data, err := buatRekapXLSX(RekapHarian{
		Kelompok: []KelompokRekap{{Nama: "+Kelompok", Total: 5}},
		Tarif:    []TarifRekap{{Kelompok: "+Kelompok", Kode: "A.1", Uraian: "=1+1", JumlahItem: 1, Total: 5}},
		Batal:    []KuitansiBatalRekap{{Nomor: "KW-1", Jam: "10.30", Total: 5, Alasan: "=bukan formula"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	wb, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = wb.Close() }()
	got, err := wb.GetCellValue("Per tarif", "D3")
	if err != nil {
		t.Fatal(err)
	}
	if got != "'=1+1" {
		t.Errorf("teks formula = %q, want %q", got, "'=1+1")
	}
	got, err = wb.GetCellValue("Batal", "D2")
	if err != nil {
		t.Fatal(err)
	}
	if got != "'=bukan formula" {
		t.Errorf("alasan formula = %q, want %q", got, "'=bukan formula")
	}
}
