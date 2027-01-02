package tagihan

import (
	"context"
	"fmt"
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
	// Registri adalah registri QR tiruan/uji (atau registri mode tanpa database). Nil: tanpa registri. Bila ada, kegagalannya
	// menggagalkan pembayaran atau pembatalan (gagal-tertutup), sama seperti transaksi PostgreSQL.
	Registri RegistriDokumen
}

// RegistriDokumen mencatat dokumen KWR untuk penyimpan Memori.
type RegistriDokumen interface {
	Terbitkan(ctx context.Context, unit, nomor string, e EfekDokumen, waktu time.Time) error
	Batalkan(ctx context.Context, unit, nomor string, e EfekDokumen, waktu time.Time) error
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
func (m *Memori) Ubah(ctx context.Context, rawatID string, fn func(t *Tagihan, beriNomor Penomor) error, efek *EfekDokumen) (Tagihan, error) {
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
	if m.Registri != nil {
		// Registri lebih dulu, memori kemudian: kegagalan registri membatalkan perubahan (tidak ada dokumen yatim). Seperti
		// PostgreSQL, perubahan yang memerlukan registri ditolak bila efek tidak disiapkan.
		if efek == nil && (lama.Status != StatusLunas) != (baru.Status != StatusLunas) {
			return Tagihan{}, ErrDokumenWajib
		}
		switch {
		case lama.Status != StatusLunas && baru.Status == StatusLunas:
			if err := m.Registri.Terbitkan(ctx, baru.Unit, baru.NomorKuitansi, *efek, baru.Dibayar); err != nil {
				return Tagihan{}, fmt.Errorf("%w: daftarkan kuitansi %s: %v", ErrRegistri, baru.NomorKuitansi, err)
			}
		case lama.Status == StatusLunas && baru.Status != StatusLunas:
			if err := m.Registri.Batalkan(ctx, lama.Unit, lama.NomorKuitansi, *efek, baru.Diubah); err != nil {
				return Tagihan{}, fmt.Errorf("%w: tandai kuitansi %s batal: %v", ErrRegistri, lama.NomorKuitansi, err)
			}
		}
	}
	m.tagihan[rawatID] = baru.Salin()
	for k, n := range sementara {
		m.penghitung[k] = n
	}
	return baru, nil
}

// PerNomor membaca tagihan menurut nomor kuitansi aktif.
func (m *Memori) PerNomor(_ context.Context, unit, nomor string) (Tagihan, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if nomor == "" {
		return Tagihan{}, false, nil
	}
	for _, t := range m.tagihan {
		if t.Unit == unit && t.NomorKuitansi == nomor {
			return t.Salin(), true, nil
		}
	}
	return Tagihan{}, false, nil
}

// Hari membaca data rekap kas untuk rentang [dari, sampai).
func (m *Memori) Hari(_ context.Context, unit string, dari, sampai time.Time) (HariKas, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out HariKas
	dalam := func(w time.Time) bool { return !w.IsZero() && !w.Before(dari) && w.Before(sampai) }
	for _, t := range m.tagihan {
		if t.Unit != unit {
			continue
		}
		if t.Status == StatusLunas && dalam(t.Dibayar) {
			out.Lunas = append(out.Lunas, t.Salin())
		}
		for _, b := range t.Batal {
			if dalam(b.Waktu) {
				out.Batal = append(out.Batal, t.Salin())
				break
			}
		}
		if t.Status == StatusJKN && dalam(t.Dibuka) {
			out.JKN++
		}
	}
	return out, nil
}

// LunasMemori mengembalikan seluruh tagihan LUNAS. Hanya penyimpan memori yang menyediakannya: verifikasi QR tanpa registri
// memindai memori dengannya, sedangkan PostgreSQL tidak pernah dipindai dari rute publik (registri yang dipakai).
func (m *Memori) LunasMemori() []Tagihan {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Tagihan
	for _, t := range m.tagihan {
		if t.Status == StatusLunas {
			out = append(out, t.Salin())
		}
	}
	return out
}

// PastikanTerdaftar mendaftarkan KWR untuk tagihan LUNAS bila ada registri; lihat Repositori.
func (m *Memori) PastikanTerdaftar(ctx context.Context, rawatID string, efek *EfekDokumen) (Tagihan, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tagihan[rawatID]
	if !ok {
		return Tagihan{}, ErrTidakAda
	}
	if t.Status != StatusLunas || t.NomorKuitansi == "" {
		return Tagihan{}, ErrBukanLunas
	}
	if m.Registri != nil {
		if efek == nil {
			return Tagihan{}, ErrDokumenWajib
		}
		if err := m.Registri.Terbitkan(ctx, t.Unit, t.NomorKuitansi, *efek, t.Dibayar); err != nil {
			return Tagihan{}, fmt.Errorf("%w: daftarkan kuitansi %s: %v", ErrRegistri, t.NomorKuitansi, err)
		}
	}
	return t.Salin(), nil
}
