package auth

import (
	"context"
	"log"
	"sync"
	"time"
)

// Limiter membatasi percobaan masuk yang gagal. Setelah max kegagalan dalam jendela waktu, kunci diblokir
// sampai jendela berakhir (AGENTS 3.7: blokir 15 menit setelah 5 kali gagal).
type Limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	m      map[string]*percobaan
	now    func() time.Time
	// jenis dan simpan terisi lewat PakaiPenyimpan: hitungan dibaca dan ditulis di penyimpan bersama (PostgreSQL) dan
	// bukan di memori. Penyimpan yang gagal dibaca dianggap penuh (gagal-tertutup): kunci diperlakukan terblokir.
	jenis  string
	simpan PenyimpanPercobaan
	// bukaBilaGalat: galat membaca penyimpan tidak memblokir kunci. Hanya untuk pembatas yang bukan kredensial (mis.
	// verifikasi QR publik), yang layanannya sendiri sudah gagal-tertutup bila penyimpan bermasalah. Bawaan: gagal-tertutup.
	bukaBilaGalat bool
	// jendelaTetap: jendela dihitung dari kegagalan pertama dan tidak diperpanjang oleh kegagalan berikutnya ("N kegagalan
	// per jendela"). Bawaan (geser): setiap kegagalan memperpanjang jendela, jadi kegagalan yang tersebar jarang pun
	// akhirnya memblokir; cocok untuk kredensial, tidak untuk alamat bersama (NAT).
	jendelaTetap bool
	sapuTerakhir time.Time // sapuan terakhir entri kedaluwarsa di memori
}

type percobaan struct {
	n      int
	sampai time.Time
}

// NewLimiter membuat pembatas.
func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{max: max, window: window, m: map[string]*percobaan{}, now: time.Now}
}

// AturJam mengganti sumber waktu pembatas (disuntik tes atau pemilik yang punya jam sendiri). Nil berarti time.Now.
func (l *Limiter) AturJam(f func() time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if f == nil {
		f = time.Now
	}
	l.now = f
}

// PakaiPenyimpan memindahkan hitungan ke penyimpan bersama. jenis membedakan pembatas satu sama lain di penyimpan.
// Panggil sekali saat server mulai, sebelum menerima permintaan.
func (l *Limiter) PakaiPenyimpan(jenis string, p PenyimpanPercobaan) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.jenis, l.simpan = jenis, p
}

// BukaBilaGalat membuat galat membaca penyimpan tidak memblokir kunci (bawaan: memblokir). Jangan dipakai untuk
// pembatas kredensial (sandi, PIN, TOTP). Panggil sekali saat server mulai.
func (l *Limiter) BukaBilaGalat() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.bukaBilaGalat = true
}

// JendelaTetap membuat jendela dihitung dari kegagalan pertama dan tidak diperpanjang oleh kegagalan berikutnya (bawaan:
// bergeser pada tiap kegagalan). Dipakai untuk pembatas per alamat bersama (verifikasi QR publik), supaya kegagalan yang
// jarang dari banyak pengguna di balik satu NAT tidak menumpuk tanpa batas waktu. Jangan dipakai untuk kredensial. Panggil
// sekali saat server mulai.
func (l *Limiter) JendelaTetap() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.jendelaTetap = true
}

func konteksPercobaan() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), batasWaktuPercobaan)
}

// bacaSimpan membaca hitungan dari penyimpan. aktif salah bila kunci belum pernah gagal atau jendelanya sudah lewat.
// Penyimpan yang tidak terbaca dianggap penuh (gagal-tertutup) kecuali bukaBilaGalat (dianggap kosong).
func (l *Limiter) bacaSimpan(kunci string) (n int, sampai time.Time, aktif bool) {
	ctx, cancel := konteksPercobaan()
	defer cancel()
	n, sampai, ada, err := l.simpan.Baca(ctx, l.jenis, kunci)
	if err != nil {
		log.Printf("pembatas %s: %v", l.jenis, err)
		if l.bukaBilaGalat {
			return 0, time.Time{}, false
		}
		return l.max, l.now().Add(l.window), true // gagal-tertutup
	}
	return n, sampai, ada && !l.now().After(sampai)
}

// Terblokir menyatakan apakah kunci sedang diblokir.
func (l *Limiter) Terblokir(kunci string) bool {
	blokir, _ := l.TerblokirSampai(kunci)
	return blokir
}

// TerblokirSampai seperti Terblokir, dan mengembalikan akhir blokir bila terblokir.
func (l *Limiter) TerblokirSampai(kunci string) (bool, time.Time) {
	if l.simpan != nil {
		if n, sampai, aktif := l.bacaSimpan(kunci); aktif && n >= l.max {
			return true, sampai
		}
		// Kegagalan yang tidak dapat ditulis ke penyimpan dihitung di memori (lihat Gagal) dan ikut menutup kunci.
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.m[kunci]
	if a != nil && a.n >= l.max && l.now().Before(a.sampai) {
		return true, a.sampai
	}
	return false, time.Time{}
}

// Gagal mencatat satu kegagalan dan mengembalikan jumlah kegagalan terkini.
func (l *Limiter) Gagal(kunci string) int {
	if l.simpan != nil {
		ctx, cancel := konteksPercobaan()
		defer cancel()
		sekarang := l.now()
		sampai := sekarang.Add(l.window)
		if l.jendelaTetap {
			// Jendela yang masih berjalan dipertahankan: kegagalan baru tidak memperpanjangnya.
			if _, lama, ada, err := l.simpan.Baca(ctx, l.jenis, kunci); err == nil && ada && !sekarang.After(lama) {
				sampai = lama
			}
		}
		n, err := l.simpan.Catat(ctx, l.jenis, kunci, sekarang, sampai)
		if err == nil {
			return n
		}
		// Penulisan gagal: kegagalan tetap dihitung di memori proses ini (jatuh ke bawah), jadi tebakan berulang tidak
		// lolos tanpa batas selama penyimpan bermasalah.
		log.Printf("pembatas %s: %v", l.jenis, err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sapuLocked()
	a := l.m[kunci]
	if a == nil || l.now().After(a.sampai) {
		a = &percobaan{}
		l.m[kunci] = a
	}
	a.n++
	if !l.jendelaTetap || a.n == 1 {
		a.sampai = l.now().Add(l.window)
	}
	return a.n
}

// batasSapuMemori: di atas jumlah ini entri yang jendelanya sudah lewat dibuang (paling sering sekali per jendela), agar peta
// berkunci IP tidak tumbuh tanpa batas pada mode tanpa penyimpan. Pemanggil memegang l.mu.
const batasSapuMemori = 50_000

func (l *Limiter) sapuLocked() {
	if len(l.m) <= batasSapuMemori {
		return
	}
	sekarang := l.now()
	if sekarang.Sub(l.sapuTerakhir) < l.window {
		return
	}
	l.sapuTerakhir = sekarang
	for k, a := range l.m {
		if sekarang.After(a.sampai) {
			delete(l.m, k)
		}
	}
}

// Reset menghapus catatan setelah berhasil masuk.
func (l *Limiter) Reset(kunci string) {
	if l.simpan != nil {
		ctx, cancel := konteksPercobaan()
		defer cancel()
		if err := l.simpan.Reset(ctx, l.jenis, kunci, l.now()); err != nil {
			log.Printf("pembatas %s: %v", l.jenis, err)
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.m, kunci)
}

// Jumlah mengembalikan jumlah kegagalan yang masih berlaku untuk kunci.
func (l *Limiter) Jumlah(kunci string) int {
	terbesar := 0
	if l.simpan != nil {
		if n, _, aktif := l.bacaSimpan(kunci); aktif {
			terbesar = n
		}
		// Kegagalan yang tak tertulis ke penyimpan dihitung di memori (lihat Gagal); ambil yang terbesar, bukan jumlah,
		// supaya kegagalan yang tertulis dan terhitung ganda tidak melipatgandakan hitungan.
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.m[kunci]
	if a != nil && !l.now().After(a.sampai) && a.n > terbesar {
		terbesar = a.n
	}
	return terbesar
}
