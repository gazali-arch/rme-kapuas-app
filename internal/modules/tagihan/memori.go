package tagihan

import (
	"context"
	"sync"
	"time"
)

// Memori adalah penyimpan tagihan di memori proses.
//
// PENGECUALIAN TERCATAT (AGENTS.md Bagian 1, disetujui pemilik): satu-satunya store in-memory baru yang diizinkan pada
// modul ini. Hanya untuk uji unit dan mode staging/uji lokal tanpa DATABASE_URL (jalankan.ps1), supaya tampilan Kasir
// rawat inap tetap dapat dicoba di laptop. Di produksi tidak pernah aktif: config.Validasi menolak start tanpa
// DATABASE_URL, dan cmd/server hanya memasangnya saat pool nil. Data hilang saat server mulai ulang.
type Memori struct {
	mu         sync.Mutex
	tagihan    map[string]Tagihan
	penghitung map[string]int // unit|yyyymm -> nomor terakhir
}

var _ Repositori = (*Memori)(nil)

// NewMemori membuat penyimpan memori kosong.
func NewMemori() *Memori {
	return &Memori{tagihan: map[string]Tagihan{}, penghitung: map[string]int{}}
}

// Ambil membaca satu tagihan.
func (m *Memori) Ambil(_ context.Context, rawatID string) (Tagihan, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tagihan[rawatID]
	return t.Salin(), ok, nil
}

// Unit membaca tagihan satu Puskesmas menurut daftar ID rawat inap.
func (m *Memori) Unit(_ context.Context, unit string, rawatIDs []string) (map[string]Tagihan, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]Tagihan{}
	for _, id := range rawatIDs {
		if t, ok := m.tagihan[id]; ok && t.Unit == unit {
			out[id] = t.Salin()
		}
	}
	return out, nil
}

// Buka membuat tagihan baru; bila sudah ada, yang ada dikembalikan.
func (m *Memori) Buka(_ context.Context, t Tagihan) (Tagihan, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ada, ok := m.tagihan[t.RawatID]; ok {
		return ada.Salin(), false, nil
	}
	t.Versi = 1
	t.Diubah = t.Dibuka
	t.Batal = nil
	m.tagihan[t.RawatID] = t.Salin()
	return t.Salin(), true, nil
}

// Ubah menjalankan fn atas salinan di bawah kunci; penghitung nomor baru berlaku bila fn berhasil.
func (m *Memori) Ubah(_ context.Context, rawatID string, fn func(t *Tagihan, beriNomor Penomor) error) (Tagihan, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	lama, ok := m.tagihan[rawatID]
	if !ok {
		return Tagihan{}, ErrTidakAda
	}
	baru := lama.Salin()
	sementara := map[string]int{}
	penomor := func(unit string, waktu time.Time) (string, error) {
		k := unit + "|" + periode(waktu)
		n, ada := sementara[k]
		if !ada {
			n = m.penghitung[k]
		}
		n++
		sementara[k] = n
		return FormatNomor(unit, waktu, n), nil
	}
	if err := fn(&baru, penomor); err != nil {
		return Tagihan{}, err
	}
	baru.Versi = lama.Versi + 1
	m.tagihan[rawatID] = baru.Salin()
	for k, n := range sementara {
		m.penghitung[k] = n
	}
	return baru, nil
}
