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
