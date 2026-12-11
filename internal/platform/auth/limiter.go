package auth

import (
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
}

type percobaan struct {
	n      int
	sampai time.Time
}

// NewLimiter membuat pembatas.
func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{max: max, window: window, m: map[string]*percobaan{}, now: time.Now}
}

// Terblokir menyatakan apakah kunci sedang diblokir.
func (l *Limiter) Terblokir(kunci string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.m[kunci]
	return a != nil && a.n >= l.max && l.now().Before(a.sampai)
}

// Gagal mencatat satu kegagalan dan mengembalikan jumlah kegagalan terkini.
func (l *Limiter) Gagal(kunci string) int {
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
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.m, kunci)
}

// Jumlah mengembalikan jumlah kegagalan yang masih berlaku untuk kunci.
func (l *Limiter) Jumlah(kunci string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.m[kunci]
	if a == nil || l.now().After(a.sampai) {
		return 0
	}
	return a.n
}
