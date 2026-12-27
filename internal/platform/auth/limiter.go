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

func konteksPercobaan() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), batasWaktuPercobaan)
}

// bacaSimpan membaca hitungan dari penyimpan. aktif salah bila kunci belum pernah gagal atau jendelanya sudah lewat.
func (l *Limiter) bacaSimpan(kunci string) (n int, sampai time.Time, aktif bool) {
	ctx, cancel := konteksPercobaan()
	defer cancel()
	n, sampai, ada, err := l.simpan.Baca(ctx, l.jenis, kunci)
	if err != nil {
		log.Printf("pembatas %s: %v", l.jenis, err)
		return l.max, l.now().Add(l.window), true // gagal-tertutup
	}
	return n, sampai, ada && !l.now().After(sampai)
}

// Terblokir menyatakan apakah kunci sedang diblokir.
func (l *Limiter) Terblokir(kunci string) bool {
	if l.simpan != nil {
		if n, _, aktif := l.bacaSimpan(kunci); aktif && n >= l.max {
			return true
		}
		// Kegagalan yang tidak dapat ditulis ke penyimpan dihitung di memori (lihat Gagal) dan ikut menutup kunci.
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.m[kunci]
	return a != nil && a.n >= l.max && l.now().Before(a.sampai)
}

// Gagal mencatat satu kegagalan dan mengembalikan jumlah kegagalan terkini.
func (l *Limiter) Gagal(kunci string) int {
	if l.simpan != nil {
		ctx, cancel := konteksPercobaan()
		defer cancel()
		sekarang := l.now()
		n, err := l.simpan.Catat(ctx, l.jenis, kunci, sekarang, sekarang.Add(l.window))
		if err == nil {
			return n
		}
		// Penulisan gagal: kegagalan tetap dihitung di memori proses ini (jatuh ke bawah), jadi tebakan berulang tidak
		// lolos tanpa batas selama penyimpan bermasalah.
		log.Printf("pembatas %s: %v", l.jenis, err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.m[kunci]
	if a == nil || l.now().After(a.sampai) {
		a = &percobaan{}
		l.m[kunci] = a
	}
	a.n++
	a.sampai = l.now().Add(l.window)
	return a.n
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
