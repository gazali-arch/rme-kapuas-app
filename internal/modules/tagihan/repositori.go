package tagihan

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Penomor memberi nomor kuitansi berikutnya untuk satu Puskesmas pada bulan (WIB) dari waktu yang diberikan. Nomor
// hanya sah bila perubahan tagihan yang memintanya berhasil disimpan: pada PostgreSQL penghitung dinaikkan di dalam
// transaksi yang sama, sehingga pembayaran yang gagal tidak meninggalkan lubang nomor.
type Penomor func(unit string, waktu time.Time) (string, error)

// Repositori menyimpan tagihan. Semua perubahan lewat Ubah, yang membaca dan mengunci satu tagihan, menjalankan fn, lalu
// menulis hasilnya dan menaikkan Versi satu, sebagai satu kesatuan.
type Repositori interface {
	// Ambil membaca satu tagihan; ada false bila belum dibuka.
	Ambil(ctx context.Context, rawatID string) (t Tagihan, ada bool, err error)
	// Unit membaca tagihan milik satu Puskesmas menurut daftar ID rawat inap (kunci: ID rawat inap).
	Unit(ctx context.Context, unit string, rawatIDs []string) (map[string]Tagihan, error)
	// Buka membuat tagihan baru. Idempoten: bila sudah ada, tagihan yang ada dikembalikan dan dibuat false.
	Buka(ctx context.Context, t Tagihan) (ada Tagihan, dibuat bool, err error)
	// Ubah menjalankan fn atas salinan tagihan di bawah kunci. Galat dari fn membatalkan seluruh perubahan.
	Ubah(ctx context.Context, rawatID string, fn func(t *Tagihan, beriNomor Penomor) error) (Tagihan, error)
}

// FormatNomor menyusun nomor kuitansi rawat inap: KWR/<UNIT>/<YYYY>/<MM>/<NNNN> (bulan menurut WIB).
func FormatNomor(unit string, waktu time.Time, urut int) string {
	return fmt.Sprintf("KWR/%s/%s/%04d", strings.ToUpper(strings.TrimPrefix(unit, "pkm-")), waktu.In(loket.WIB).Format("2006/01"), urut)
}

// periode mengembalikan kunci bulan yyyymm (WIB) penghitung nomor.
func periode(waktu time.Time) string { return waktu.In(loket.WIB).Format("200601") }
