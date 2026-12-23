package rajal

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// TestBolehHIVSemuaKombinasi menguji aturan Zali untuk setiap kombinasi peran x poli x status pemeriksa.
func TestBolehHIVSemuaKombinasi(t *testing.T) {
	peran := []string{"dokter", "dokter_gigi", "perawat", "bidan", "nakes_pustu",
		"kapus", "admin_puskesmas", "dinkes_bidang", "loket_kasir", "apoteker_unit", "lab_analyst", "kader_posyandu", "gfk", "tidak_dikenal", ""}
	poli := []string{"TB", "UMUM", "GIGI", "KIA", "ANAK", "PTM", "SEHAT", "UGD", "PUSTU", ""}
	const saya, lain = "u-saya", "u-lain"
	pemeriksa := map[string]string{"sendiri": saya, "dokter lain": lain, "kosong (data lama)": ""}

	for _, p := range peran {
		for _, pk := range poli {
			for nama, pid := range pemeriksa {
				izinPeriksa := auth.Boleh(p, auth.IzinPeriksa)
				want := izinPeriksa && (pk == "TB" || (p == "dokter" && pid == saya))
				sess := auth.Session{UserID: saya, Aktif: auth.Penugasan{Peran: p}}
				row := loket.Baris{K: loket.Kunjungan{ID: "V-1", PoliKode: pk}}
				if got := bolehHIV(sess, row, Encounter{PemeriksaID: pid}); got != want {
					t.Errorf("peran=%q poli=%q pemeriksa=%s: bolehHIV = %v, want %v", p, pk, nama, got, want)
				}
			}
		}
	}
}

// UserID sesi kosong tidak boleh cocok dengan PemeriksaID kosong (kunjungan lama).
func TestBolehHIVUserIDKosongTidakCocok(t *testing.T) {
	sess := auth.Session{Aktif: auth.Penugasan{Peran: "dokter"}}
	row := loket.Baris{K: loket.Kunjungan{PoliKode: "UMUM"}}
	if bolehHIV(sess, row, Encounter{}) {
		t.Error("UserID kosong cocok dengan PemeriksaID kosong")
	}
}

// Matriks izin tidak diubah: peran pemegang IzinPeriksa tetap lima peran yang ada.
func TestBolehHIVMatriksIzinTidakBerubah(t *testing.T) {
	var got []string
	for _, p := range []string{"dokter", "dokter_gigi", "perawat", "bidan", "nakes_pustu", "kapus", "admin_puskesmas", "dinkes_bidang"} {
		if auth.Boleh(p, auth.IzinPeriksa) {
			got = append(got, p)
		}
	}
	if fmt.Sprint(got) != "[dokter dokter_gigi perawat bidan nakes_pustu]" {
		t.Errorf("pemegang IzinPeriksa = %v", got)
	}
}

// PemeriksaID ikut tersimpan di jsonb dan terbaca kembali. Payload lama tanpa field itu dimuat dengan PemeriksaID
// kosong (tanpa migrasi).
func TestPemeriksaIDTahanJSONB(t *testing.T) {
	b, err := json.Marshal(isi{Fields: map[string]string{"a": "b"}, PemeriksaID: "u-1"})
	if err != nil {
		t.Fatal(err)
	}
	var x isi
	if err := json.Unmarshal(b, &x); err != nil || x.PemeriksaID != "u-1" {
		t.Fatalf("roundtrip = %+v, %v", x, err)
	}
	var lama isi
	if err := json.Unmarshal([]byte(`{"fields":{"keluhan_utama":"batuk"}}`), &lama); err != nil || lama.PemeriksaID != "" {
		t.Fatalf("payload lama = %+v, %v", lama, err)
	}
}

func TestTBTerisiAkses(t *testing.T) {
	hanyaHIV := map[string]string{"tb_hiv": "Menolak tes", "tb_hiv_edukasi_tgl": "2026-01-02", "tb_periksa": "  "}
	if !TBTerisiAkses(hanyaHIV, true) || !TBTerisi(hanyaHIV) {
		t.Error("yang berhak: isian status HIV harus dihitung")
	}
	if TBTerisiAkses(hanyaHIV, false) {
		t.Error("yang tak berhak: isian status HIV tidak boleh dihitung")
	}
	hanyaHIV["tb_catatan"] = "x"
	if !TBTerisiAkses(hanyaHIV, false) {
		t.Error("isian TB lain harus tetap dihitung")
	}
	if got := PeringatanTBAkses(Encounter{Fields: map[string]string{"tb_hiv": "Menolak tes"}}, false); got != nil {
		t.Errorf("peringatan TB bagi yang tak berhak untuk kunjungan hanya-tb_hiv = %v", got)
	}
}
