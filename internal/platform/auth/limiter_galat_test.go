package auth

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// Bawaan: galat membaca penyimpan memblokir kunci (gagal-tertutup). BukaBilaGalat (hanya untuk pembatas non-kredensial)
// membuat galat baca tidak memblokir, tetapi kegagalan yang tidak dapat ditulis tetap dihitung di memori.
func TestLimiterBukaBilaGalat(t *testing.T) {
	jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	rusak := baruSimpanPalsu()
	rusak.galat = errors.New("PostgreSQL mati")

	tertutup := limiterSimpan(rusak, &jam)
	if !tertutup.Terblokir("1.2.3.4") {
		t.Error("bawaan: galat baca harus memblokir (gagal-tertutup)")
	}

	terbuka := limiterSimpan(rusak, &jam)
	terbuka.BukaBilaGalat()
	if terbuka.Terblokir("1.2.3.4") {
		t.Fatal("BukaBilaGalat: galat baca tidak boleh memblokir")
	}
	for i := 0; i < 5; i++ { // penulisan juga gagal: hitungan jatuh ke memori dan tetap membatasi
		terbuka.Gagal("1.2.3.4")
	}
	if !terbuka.Terblokir("1.2.3.4") {
		t.Error("kegagalan yang tidak tertulis ke penyimpan tetap dihitung di memori dan memblokir setelah batas")
	}
	if terbuka.Terblokir("5.6.7.8") {
		t.Error("kunci lain tidak boleh ikut terblokir")
	}

	// Penyimpan sehat: perilaku sama dengan bawaan.
	sehat := baruSimpanPalsu()
	l := limiterSimpan(sehat, &jam)
	l.BukaBilaGalat()
	for i := 0; i < 5; i++ {
		l.Gagal("9.9.9.9")
	}
	if !l.Terblokir("9.9.9.9") {
		t.Error("dengan penyimpan sehat, batas tetap berlaku")
	}
}

// Pada mode tanpa penyimpan, entri berkunci alamat yang jendelanya sudah lewat dibuang bila peta melewati batas sapuan,
// supaya peta tidak tumbuh tanpa batas.
func TestLimiterMemoriMenyapuEntriKedaluwarsa(t *testing.T) {
	jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	l := NewLimiter(5, 15*time.Minute)
	l.now = func() time.Time { return jam }
	for i := 0; i < batasSapuMemori+10; i++ {
		l.Gagal(fmt.Sprintf("ip-%d", i))
	}
	jam = jam.Add(16 * time.Minute) // semua jendela lewat
	l.Gagal("ip-baru")
	l.mu.Lock()
	n := len(l.m)
	l.mu.Unlock()
	if n > 10 {
		t.Errorf("setelah sapuan peta berisi %d entri, want hampir kosong", n)
	}
	if l.Terblokir("ip-baru") {
		t.Error("satu kegagalan tidak boleh memblokir")
	}
}

// Bawaan (jendela bergeser): kegagalan yang jarang pun akhirnya memblokir karena tiap kegagalan memperpanjang jendela. Jendela
// tetap: hitungan dimulai dari kegagalan pertama dan tidak diperpanjang, sehingga kegagalan yang tersebar (banyak pengguna di
// balik satu NAT) tidak menumpuk tanpa batas waktu, dan blokir berakhir tepat jendela sejak kegagalan pertama.
func TestLimiterJendelaTetap(t *testing.T) {
	for nama, simpan := range map[string]PenyimpanPercobaan{"penyimpan": baruSimpanPalsu(), "memori": nil} {
		t.Run(nama, func(t *testing.T) {
			jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
			baru := func(tetap bool, jenis string) *Limiter {
				l := NewLimiter(5, 15*time.Minute)
				l.now = func() time.Time { return jam }
				if simpan != nil {
					l.PakaiPenyimpan(jenis, simpan)
				}
				if tetap {
					l.JendelaTetap()
				}
				return l
			}
			geser, tetap := baru(false, "geser"), baru(true, "tetap")
			// Satu kegagalan tiap 4 menit: bergeser menumpuk sampai memblokir pada kegagalan ke-5; tetap tidak, karena
			// jendela 15 menit hanya memuat 4 kegagalan lalu mulai lagi.
			for i := 0; i < 12; i++ {
				geser.Gagal("ip")
				tetap.Gagal("ip")
				jam = jam.Add(4 * time.Minute)
			}
			if !geser.Terblokir("ip") {
				t.Error("kontrol: jendela bergeser harus memblokir kegagalan jarang yang terus-menerus")
			}
			if tetap.Terblokir("ip") {
				t.Error("jendela tetap tidak boleh memblokir 1 kegagalan per 4 menit (maksimal 4 per jendela)")
			}
			if n := tetap.Jumlah("ip"); n > 4 {
				t.Errorf("hitungan jendela tetap = %d, want paling banyak 4 per jendela 15 menit", n)
			}

			// Kegagalan cepat: blokir berakhir tepat jendela sejak kegagalan pertama, bukan sejak yang terakhir.
			jam = time.Date(2027, 1, 5, 8, 0, 0, 0, time.UTC)
			cepat := baru(true, "tetap-cepat")
			awal := jam
			for i := 0; i < 5; i++ {
				cepat.Gagal("ip2")
				jam = jam.Add(10 * time.Second)
			}
			blokir, sampai := cepat.TerblokirSampai("ip2")
			if !blokir || !sampai.Equal(awal.Add(15*time.Minute)) {
				t.Fatalf("TerblokirSampai = %v %v, want terblokir sampai %v (kegagalan pertama + 15 menit)", blokir, sampai, awal.Add(15*time.Minute))
			}
			jam = awal.Add(15*time.Minute + time.Second)
			if cepat.Terblokir("ip2") {
				t.Error("blokir harus berakhir 15 menit sejak kegagalan pertama")
			}
			if n := cepat.Gagal("ip2"); n != 1 {
				t.Errorf("kegagalan sesudah jendela lewat = %d, want mulai lagi dari 1", n)
			}
		})
	}
}
