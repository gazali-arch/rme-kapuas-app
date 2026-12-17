package posyandu

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Pemantauan lanjutan dari Pustu masuk daftar kader dengan kode generik, kedaluwarsa setelah JangkaPantau, dan keluar
// dari daftar bila sudah ditemui.
func TestPantauDariPustuMasukDaftar(t *testing.T) {
	s, _, now := baru(t)
	ctx := context.Background()
	s.Pantau = func(unit, posyandu string, waktu time.Time) []Pantau {
		if unit != "pkm-mantangai" || posyandu != "pos-1" {
			return nil
		}
		return []Pantau{{PasienID: "P-X", Sejak: waktu.Add(-24 * time.Hour)}, {PasienID: "P-LAMA", Sejak: waktu.Add(-JangkaPantau - time.Hour)}}
	}
	d := s.DaftarTindakLanjut("pkm-mantangai", "pos-1", *now, nil)
	if len(d) != 1 || d[0].PasienID != "P-X" || d[0].Kode != TindakPantauKR {
		t.Fatalf("daftar = %+v, want hanya P-X dengan KR-PANTAU", d)
	}
	if len(s.DaftarTindakLanjut("pkm-mantangai", "pos-lain", *now, nil)) != 0 {
		t.Error("pemantauan hanya untuk Posyandu yang sumbernya mengembalikan sasaran")
	}
	k := KunjunganRumah{MutasiID: mutasi(1), Unit: "pkm-mantangai", Posyandu: "pos-1", PasienID: "P-LAMA", Kode: TindakPantauKR, Hasil: "DITEMUI"}
	if _, err := s.SimpanKunjunganRumah(ctx, k, nil, oleh); !errors.Is(err, ErrBukanDaftar) {
		t.Errorf("pemantauan kedaluwarsa = %v, want ErrBukanDaftar", err)
	}
	k.PasienID = "P-X"
	if _, err := s.SimpanKunjunganRumah(ctx, k, nil, oleh); err != nil {
		t.Fatal(err)
	}
	if d := s.DaftarTindakLanjut("pkm-mantangai", "pos-1", *now, nil); len(d) != 0 {
		t.Errorf("sasaran yang sudah ditemui masih di daftar: %+v", d)
	}
	if _, ok := cariPilihan(s.M.Tindakan, TindakPantauKR); !ok || s.M.TeksTindakan(TindakPantauKR) == TindakPantauKR {
		t.Error("teks tindakan KR-PANTAU harus ada di master")
	}
}

func TestRekapMingguanKader(t *testing.T) {
	s, _, now := baru(t)
	ctx := context.Background()
	minggu := AwalMingguRekap(*now)
	r := RekapMingguan{MutasiID: mutasi(1), Unit: "pkm-mantangai", Posyandu: "pos-1", Minggu: minggu, TidakAkses: 2, TidakPatuh: 1, TandaBahaya: 0, GejalaTBMalaria: 3}
	if baru1, err := s.SimpanRekapMingguan(ctx, r, oleh); err != nil || !baru1 {
		t.Fatalf("simpan rekap = %v %v", baru1, err)
	}
	if baru2, err := s.SimpanRekapMingguan(ctx, r, oleh); err != nil || baru2 {
		t.Errorf("kiriman ulang = %v %v, tidak boleh ganda", baru2, err)
	}
	// Koreksi untuk minggu yang sama: kiriman terbaru yang dipakai.
	*now = now.Add(time.Hour)
	r2 := r
	r2.MutasiID, r2.TidakAkses = mutasi(2), 5
	if _, err := s.SimpanRekapMingguan(ctx, r2, oleh); err != nil {
		t.Fatal(err)
	}
	if x, ok := s.RekapTerakhir("pkm-mantangai", "pos-1", minggu); !ok || x.TidakAkses != 5 || x.GejalaTBMalaria != 3 {
		t.Errorf("rekap terakhir = %+v %v", x, ok)
	}
	if _, ok := s.RekapTerakhir("pkm-lain", "pos-1", minggu); ok {
		t.Error("rekap Puskesmas lain tidak boleh terbaca")
	}
	per := s.RekapPerPosyandu("pkm-mantangai", []string{"pos-1", "pos-2"}, minggu)
	if len(per) != 1 || per["pos-1"].TidakAkses != 5 {
		t.Errorf("per posyandu = %+v", per)
	}
	bad := r
	bad.MutasiID, bad.TandaBahaya = mutasi(3), 1000
	if _, err := s.SimpanRekapMingguan(ctx, bad, oleh); !errors.Is(err, ErrJumlahRekap) {
		t.Errorf("jumlah 1000 = %v", err)
	}
	bad.TandaBahaya, bad.TidakPatuh = 0, -1
	if _, err := s.SimpanRekapMingguan(ctx, bad, oleh); !errors.Is(err, ErrJumlahRekap) {
		t.Errorf("jumlah negatif = %v", err)
	}
	bad.TidakPatuh, bad.Minggu = 0, minggu.AddDate(0, 0, -7*JendelaRekap)
	if _, err := s.SimpanRekapMingguan(ctx, bad, oleh); !errors.Is(err, ErrMingguRekap) {
		t.Errorf("minggu terlalu lama = %v", err)
	}
	bad.Minggu = minggu.AddDate(0, 0, 1) // bukan Senin
	if _, err := s.SimpanRekapMingguan(ctx, bad, oleh); !errors.Is(err, ErrMingguRekap) {
		t.Errorf("bukan Senin = %v", err)
	}
	bad.Minggu, bad.MutasiID = minggu, "bukan-uuid"
	if _, err := s.SimpanRekapMingguan(ctx, bad, oleh); !errors.Is(err, ErrMutasi) {
		t.Errorf("mutasi tidak sah = %v", err)
	}
}
