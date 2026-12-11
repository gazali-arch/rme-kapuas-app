// Package audit mencatat jejak aktivitas (audit log) yang tidak dapat diubah (AGENTS 3.2, PRD Fase 0 langkah 6).
// Ada dua pencatat: Memori untuk prototipe tanpa database, dan Postgres yang menulis ke tabel audit_logs.
package audit

import (
	"context"
	"sync"
	"time"
)

// Entri adalah satu baris jejak aktivitas. Peran adalah peran AKTIF saat aksi dilakukan, bukan gabungan peran.
type Entri struct {
	Waktu  time.Time
	Peran  string
	Aksi   string
	Target string
}

// Pencatat menyimpan dan membaca jejak aktivitas. Catat tidak boleh mengubah atau menghapus entri lama.
type Pencatat interface {
	Catat(ctx context.Context, e Entri) error
	Terbaru(ctx context.Context, n int) ([]Entri, error)
}

// Memori menyimpan jejak di memori, paling banyak Batas entri terakhir. Hilang saat server berhenti.
type Memori struct {
	mu    sync.Mutex
	isi   []Entri
	Batas int
}

// NewMemori membuat pencatat memori dengan batas 5.000 entri.
func NewMemori() *Memori { return &Memori{Batas: 5000} }

// Catat menambah satu entri.
func (m *Memori) Catat(_ context.Context, e Entri) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e.Waktu.IsZero() {
		e.Waktu = time.Now()
	}
	m.isi = append(m.isi, e)
	if m.Batas > 0 && len(m.isi) > m.Batas {
		m.isi = append([]Entri(nil), m.isi[len(m.isi)-m.Batas:]...)
	}
	return nil
}

// Terbaru mengembalikan n entri terakhir, terbaru lebih dulu.
func (m *Memori) Terbaru(_ context.Context, n int) ([]Entri, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Entri, 0, n)
	for i := len(m.isi) - 1; i >= 0 && len(out) < n; i-- {
		out = append(out, m.isi[i])
	}
	return out, nil
}
