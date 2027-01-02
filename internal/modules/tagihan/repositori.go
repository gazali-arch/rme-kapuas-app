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
	// PerNomor membaca tagihan menurut nomor kuitansi aktif (bukan nomor yang sudah dibatalkan).
	PerNomor(ctx context.Context, unit, nomor string) (t Tagihan, ada bool, err error)
	// Hari membaca data rekap kas Puskesmas untuk rentang [dari, sampai) dalam satu pandangan yang konsisten.
	Hari(ctx context.Context, unit string, dari, sampai time.Time) (HariKas, error)
	// PastikanTerdaftar mendaftarkan dokumen KWR tagihan LUNAS bila belum ada (tagihan LUNAS sebelum registri, atau cetak ulang),
	// di bawah kunci baris tagihan: pembatalan serentak menunggu dan kemudian melihat status, sehingga tidak ada baris SAH untuk
	// nomor yang sedang dibatalkan. Tagihan yang sudah tidak LUNAS mengembalikan ErrBukanLunas. Tidak mengubah versi tagihan.
	PastikanTerdaftar(ctx context.Context, rawatID string, efek *EfekDokumen) (Tagihan, error)
	// Ubah menjalankan fn atas salinan tagihan di bawah kunci. Galat dari fn membatalkan seluruh perubahan. Perubahan status
	// ke LUNAS mendaftarkan dokumen KWR di registri QR, dan LUNAS yang dibatalkan menandai SEMUA versi cetaknya DIBATALKAN,
	// dalam transaksi yang sama (gagal satu, gagal semua). efek wajib untuk kedua perubahan itu; PostgreSQL menolak tanpanya
	// (ErrDokumenWajib). Perubahan lain boleh efek nil.
	Ubah(ctx context.Context, rawatID string, fn func(t *Tagihan, beriNomor Penomor) error, efek *EfekDokumen) (Tagihan, error)
}

// FormatNomor menyusun nomor kuitansi rawat inap: KWR/<UNIT>/<YYYY>/<MM>/<NNNN> (bulan menurut WIB).
func FormatNomor(unit string, waktu time.Time, urut int) string {
	return fmt.Sprintf("KWR/%s/%s/%04d", strings.ToUpper(strings.TrimPrefix(unit, "pkm-")), waktu.In(loket.WIB).Format("2006/01"), urut)
}

// periode mengembalikan kunci bulan yyyymm (WIB) penghitung nomor.
func periode(waktu time.Time) string { return waktu.In(loket.WIB).Format("200601") }
