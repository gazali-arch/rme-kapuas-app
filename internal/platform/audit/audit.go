// Package audit mencatat jejak aktivitas (audit log) yang tidak dapat diubah (AGENTS 3.2, PRD Fase 0 langkah 6).
// Ada dua pencatat: Memori untuk prototipe tanpa database, dan Postgres yang menulis ke tabel audit_logs.
package audit

import (
	"context"
	"strings"
	"sync"
	"time"
)

// Pelaku adalah siapa yang melakukan aksi: akun, peran AKTIF (bukan gabungan peran), dan Puskesmas tempat bertugas.
type Pelaku struct {
	UserID, Username, Peran, FacilityID string
}

// Sebagai membuat Pelaku yang hanya berisi peran (proses sistem, data contoh, atau uji).
func Sebagai(peran string) Pelaku { return Pelaku{Peran: peran} }

// Entri adalah satu baris jejak aktivitas (AGENTS 3.6: user_id, facility_id, active_role, action, target).
type Entri struct {
	Waktu      time.Time
	UserID     string
	Username   string
	FacilityID string
	Peran      string
	Aksi       string
	Target     string
}

// Baru membuat entri dari pelaku, aksi, dan sasaran.
func Baru(oleh Pelaku, aksi, target string) Entri {
	return Entri{UserID: oleh.UserID, Username: oleh.Username, FacilityID: oleh.FacilityID, Peran: oleh.Peran, Aksi: aksi, Target: target}
}

// Pencatat menyimpan dan membaca jejak aktivitas. Catat tidak boleh mengubah atau menghapus entri lama.
type Pencatat interface {
	Catat(ctx context.Context, e Entri) error
	// Terbaru mengembalikan n entri terakhir milik satu Puskesmas (isolasi antar-Puskesmas), terbaru lebih dulu.
	Terbaru(ctx context.Context, facilityID string, n int) ([]Entri, error)
	// TerbaruPeran mengembalikan n entri terakhir milik satu peran aktif LINTAS UNIT (bukan terisolasi per
	// Puskesmas; hanya untuk layar tingkat kabupaten yang sudah dibatasi perannya), n dibatasi 1..500, terbaru
	// lebih dulu. awalan (boleh kosong) menyaring aksi yang diawali teks itu di sumber data, dicocokkan apa
	// adanya (huruf besar/kecil dibedakan; %, _, dan \ tidak diperlakukan sebagai wildcard). Entri tanpa unit
	// (lingkup kabupaten) ikut dengan FacilityID kosong. Postgres hanya membaca 90 hari terakhir; Memori
	// memakai batas yang sama terhadap Entri.Waktu relatif ke waktu sekarang.
	TerbaruPeran(ctx context.Context, peran, awalan string, n int) ([]Entri, error)
}

// BatasTerbaruPeran adalah jumlah maksimum entri yang dikembalikan TerbaruPeran.
const BatasTerbaruPeran = 500

// batasPeran membatasi n ke 1..BatasTerbaruPeran.
func batasPeran(n int) int {
	switch {
	case n < 1:
		return 1
	case n > BatasTerbaruPeran:
		return BatasTerbaruPeran
	}
	return n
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

// Terbaru mengembalikan n entri terakhir milik satu Puskesmas, terbaru lebih dulu.
func (m *Memori) Terbaru(_ context.Context, facilityID string, n int) ([]Entri, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Entri, 0, n)
	for i := len(m.isi) - 1; i >= 0 && len(out) < n; i-- {
		if m.isi[i].FacilityID == facilityID {
			out = append(out, m.isi[i])
		}
	}
	return out, nil
}

// JendelaPeran adalah rentang waktu yang dibaca TerbaruPeran (sama dengan kueri Postgres: 90 hari).
const JendelaPeran = 90 * 24 * time.Hour

// TerbaruPeran mengembalikan n entri terakhir milik satu peran aktif lintas unit, terbaru lebih dulu, hanya dari
// JendelaPeran terakhir (dihitung dari time.Now terhadap Entri.Waktu). Entri berwaktu nol tidak ada: Catat mengisinya.
func (m *Memori) TerbaruPeran(_ context.Context, peran, awalan string, n int) ([]Entri, error) {
	n = batasPeran(n)
	batas := time.Now().Add(-JendelaPeran)
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Entri, 0, n)
	for i := len(m.isi) - 1; i >= 0 && len(out) < n; i-- {
		if m.isi[i].Peran == peran && strings.HasPrefix(m.isi[i].Aksi, awalan) && !m.isi[i].Waktu.Before(batas) {
			out = append(out, m.isi[i])
		}
	}
	return out, nil
}
