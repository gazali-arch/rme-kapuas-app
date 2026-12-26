package apotek

import (
	"context"
	"strconv"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func tokoRacikan(t *testing.T) (*Store, *Handler, string) {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(rajal.NewStore(lk, cat))
	stok := s.Stok("pkm-mantangai")
	if len(stok) == 0 {
		t.Fatal("stok contoh kosong")
	}
	return s, &Handler{s: s}, stok[0].KFA
}

func totalKFA(s *Store, kfa string) int {
	n := 0
	for _, b := range s.Stok("pkm-mantangai") {
		if b.KFA == kfa && !b.Kedaluwarsa(time.Now()) {
			n += b.Jumlah
		}
	}
	return n
}

func racikNonDTD(kfa, jumlahSediaan string, jadi int) rajal.Resep {
	return rajal.Resep{Nama: "Racikan kapsul: Uji", Bentuk: "Racikan kapsul", Dosis: "3 x 1", Aturan: "Sesudah makan", Jumlah: jadi,
		Racikan: &rajal.Racikan{Jenis: rajal.RacikanNonDTD, Bentuk: "kapsul",
			Bahan: []rajal.BahanRacik{{Kfa: kfa, Nama: "Bahan Uji", JumlahSediaan: jumlahSediaan}}}}
}

// Rencana: baris induk tanpa alokasi, satu baris per bahan, stok bahan dibulatkan ke atas (7,5 menjadi 8).
func TestRencanaRacikan(t *testing.T) {
	s, _, kfa := tokoRacikan(t)
	awal := totalKFA(s, kfa)
	r := s.Rencana("pkm-mantangai", []rajal.Resep{racikNonDTD(kfa, "7,5", 20)})
	if len(r) != 2 {
		t.Fatalf("baris = %+v", r)
	}
	induk, bahan := r[0], r[1]
	if !induk.Racikan || induk.Diminta != 20 || induk.Diberi != 20 || len(induk.Alokasi) != 0 || induk.Kurang() != 0 || induk.TanpaJumlah() {
		t.Errorf("induk = %+v", induk)
	}
	if !bahan.BahanRacik || bahan.KFA != kfa || bahan.Diminta != 8 || bahan.Diberi != 8 || bahan.Hitung != "7,5" || bahan.Kurang() != 0 {
		t.Errorf("bahan = %+v", bahan)
	}
	if totalKFA(s, kfa) != awal {
		t.Error("rencana tidak boleh mengubah stok")
	}
}

// Penyerahan memotong stok sebesar kebutuhan bulat bahan; obat yang sama pada baris biasa tidak memakai stok dua kali.
func TestSerahkanRacikanMemotongStokBahan(t *testing.T) {
	s, _, kfa := tokoRacikan(t)
	awal := totalKFA(s, kfa)
	q := Permintaan{Unit: "pkm-mantangai", VID: "V-RACIK", Resep: []rajal.Resep{racikNonDTD(kfa, "7,5", 20), {Kfa: kfa, Nama: "biasa", Jumlah: 5}},
		Telaah: []string{"administratif", "farmasetik", "klinis"}, Penerima: "Pasien sendiri", Nama: "Apt. Contoh J"}
	p, err := s.Serahkan(context.Background(), q, audit.Sebagai("apoteker_unit"))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Baris) != 3 || !p.Baris[0].Racikan || !p.Baris[1].BahanRacik || p.Baris[2].Racikan || p.Baris[2].BahanRacik {
		t.Fatalf("baris = %+v", p.Baris)
	}
	if got := totalKFA(s, kfa); got != awal-8-5 {
		t.Errorf("stok = %d, want %d (8 bahan racikan + 5 biasa)", got, awal-8-5)
	}
}

// Kekurangan stok bahan tampil pada baris bahan (bukan induk) dan stok yang sama tidak dipakai dua kali.
func TestRencanaRacikanStokKurang(t *testing.T) {
	s, _, kfa := tokoRacikan(t)
	awal := totalKFA(s, kfa)
	habis := racikNonDTD(kfa, strconv.Itoa(awal), 10) // memakai seluruh stok yang ada
	r := s.Rencana("pkm-mantangai", []rajal.Resep{habis, racikNonDTD(kfa, "3", 10)})
	if len(r) != 4 {
		t.Fatalf("baris = %d, want 4", len(r))
	}
	if r[1].Diberi != awal || r[1].Kurang() != 0 {
		t.Errorf("bahan pertama = %+v", r[1])
	}
	if r[3].Diberi != 0 || r[3].Kurang() != 3 {
		t.Errorf("bahan kedua = %+v, want kurang 3", r[3])
	}
	if r[0].Kurang() != 0 || r[2].Kurang() != 0 {
		t.Error("baris induk tidak melaporkan kekurangan")
	}
}

// Racikan yang datanya tidak sah (mis. diubah di luar aplikasi) tidak diserahkan dan tidak menyentuh stok.
func TestRencanaRacikanTidakSahTidakMenyentuhStok(t *testing.T) {
	s, _, kfa := tokoRacikan(t)
	awal := totalKFA(s, kfa)
	rusak := racikNonDTD(kfa, "abc", 10)
	r := s.Rencana("pkm-mantangai", []rajal.Resep{rusak})
	if len(r) != 1 || !r[0].TanpaJumlah() || len(r[0].Alokasi) != 0 {
		t.Errorf("rencana = %+v", r)
	}
	q := Permintaan{Unit: "pkm-mantangai", VID: "V-RUSAK", Resep: []rajal.Resep{rusak},
		Telaah: []string{"administratif", "farmasetik", "klinis"}, Penerima: "Pasien sendiri", Nama: "Apt. Contoh J"}
	if _, err := s.Serahkan(context.Background(), q, audit.Sebagai("apoteker_unit")); err != nil {
		t.Fatal(err)
	}
	if totalKFA(s, kfa) != awal {
		t.Error("stok berubah oleh racikan tidak sah")
	}
}

// Tebus di luar pada racikan: tidak ada baris bahan dan stok tidak disentuh.
func TestRencanaRacikanTebusLuar(t *testing.T) {
	s, _, kfa := tokoRacikan(t)
	x := racikNonDTD(kfa, "7,5", 20)
	x.TebusLuar = true
	r := s.Rencana("pkm-mantangai", []rajal.Resep{x})
	if len(r) != 1 || !r[0].Racikan || !r[0].TebusLuar || r[0].Kurang() != 0 || len(r[0].Alokasi) != 0 {
		t.Errorf("rencana = %+v", r)
	}
}

// Etiket: satu label per racikan (bukan per bahan), satuan dari bentuk, pot berlabel obat luar.
func TestEtiketRacikanSatuLabel(t *testing.T) {
	s, h, kfa := tokoRacikan(t)
	pot := racikNonDTD(kfa, "2", 1)
	pot.Bentuk = "Racikan pot"
	pot.Racikan.Bentuk = "pot"
	baris := s.Rencana("pkm-mantangai", []rajal.Resep{racikNonDTD(kfa, "7,5", 20), pot})
	et := h.susunEtiket(baris, false)
	if len(et) != 2 {
		t.Fatalf("etiket = %+v, want 2 (satu per racikan)", et)
	}
	if et[0].Jumlah != 20 || et[0].Satuan != "kapsul" || et[0].Luar || et[0].Dosis != "3 x 1" {
		t.Errorf("etiket kapsul = %+v", et[0])
	}
	if et[1].Satuan != "pot" || !et[1].Luar {
		t.Errorf("etiket pot = %+v", et[1])
	}
}
