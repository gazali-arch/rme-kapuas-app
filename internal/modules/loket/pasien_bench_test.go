package loket_test

import (
	"context"
	"fmt"
	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// penyimpanBesar menyajikan pasien sintetis ke PakaiPenyimpan (jalur muat awal produksi) tanpa database.
type penyimpanBesar struct{ pasien []loket.Pasien }

func (p *penyimpanBesar) SimpanPasien(context.Context, loket.Pasien) error { return nil }
func (p *penyimpanBesar) SimpanKunjungan(context.Context, loket.Kunjungan, string) error {
	return nil
}
func (p *penyimpanBesar) Muat(context.Context, time.Time) ([]loket.Pasien, []loket.KunjunganUnit, error) {
	return p.pasien, nil, nil
}

var (
	namaDepan    = []string{"Ahmad", "Budi", "Citra", "Dewi", "Eka", "Fitri", "Gunawan", "Hendra", "Indah", "Joko", "Kartika", "Lestari", "Mawar", "Nurul", "Oki", "Putri", "Rahmat", "Siti", "Tono", "Wati"}
	namaBelakang = []string{"Santoso", "Wijaya", "Pratama", "Lestari", "Hidayat", "Saputra", "Nugroho", "Kusuma", "Rahayu", "Setiawan", "Susanto", "Wulandari", "Yulianto", "Maulana", "Permana"}
	desaUji      = []string{"Mantangai", "Katunjung", "Sei Ahas", "Timpah", "Kapuas Hulu", "Tambak Bajai", "Pulau Kupang", "Palingkau", "Basarang", "Selat"}
)

// nikUji menghasilkan NIK sintetis 16 digit yang unik (awalan 9999 menandai data uji).
func nikUji(i int) string { return fmt.Sprintf("9999%012d", i) }

// pasienSintetis membuat n pasien: sepersepuluh adalah anak tanpa NIK dengan NIK ibu, tujuh dari sepuluh punya BPJS.
func pasienSintetis(n int) []loket.Pasien {
	out := make([]loket.Pasien, 0, n)
	for i := 1; i <= n; i++ {
		p := loket.Pasien{
			ID: fmt.Sprintf("P-%04d", i), NoRM: fmt.Sprintf("RM-%06d", 100000+i), NIK: nikUji(i),
			Nama: namaDepan[i%len(namaDepan)] + " " + namaBelakang[(i/len(namaDepan))%len(namaBelakang)] + fmt.Sprintf(" %d", i%97),
			JK:   "L", TglLahir: time.Date(1950+i%60, time.Month(1+i%12), 1+i%28, 0, 0, 0, 0, time.UTC),
			Desa: desaUji[i%len(desaUji)], StatusBPJS: "-",
		}
		if i%10 == 0 {
			p.NIK, p.NIKIbu = "", nikUji(i-1)
		}
		if i%10 < 7 {
			p.NoBPJS, p.StatusBPJS = fmt.Sprintf("000%010d", i), "AKTIF"
		}
		if i%50 == 0 {
			p.Darurat = true
		}
		out = append(out, p)
	}
	return out
}

func storeBesar(b *testing.B, n int) (*loket.Store, []loket.Pasien) {
	b.Helper()
	s, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		b.Fatal(err)
	}
	data := pasienSintetis(n)
	if err := s.PakaiPenyimpan(context.Background(), &penyimpanBesar{pasien: data}, false); err != nil {
		b.Fatal(err)
	}
	return s, data
}

func ukuran() []int { return []int{100_000, 300_000} }

func BenchmarkCariKunci(b *testing.B) {
	for _, n := range ukuran() {
		s, data := storeBesar(b, n)
		kasus := map[string]func(i int) loket.Query{
			"NIK":    func(i int) loket.Query { return loket.Query{Q: data[(i*7919)%n/10*10+1].NIK + " "} },
			"NoRM":   func(i int) loket.Query { return loket.Query{Q: "rm-" + data[(i*7919)%n].NoRM[3:]} },
			"BPJS":   func(i int) loket.Query { return loket.Query{Q: data[(i*7919)%n/10*10+1].NoBPJS} },
			"NIKIbu": func(i int) loket.Query { return loket.Query{Q: nikUji(((i*7919)%(n/10))*10 + 9)} },
			"Nama": func(i int) loket.Query {
				p := data[(i*7919)%n]
				return loket.Query{Nama: p.Nama, Tgl: p.TglLahir.Format("2006-01-02"), Desa: p.Desa}
			},
			"Tidak ketemu": func(int) loket.Query { return loket.Query{Q: "0000000000000000"} },
		}
		for _, nama := range []string{"NIK", "NoRM", "BPJS", "NIKIbu", "Nama", "Tidak ketemu"} {
			f := kasus[nama]
			b.Run(fmt.Sprintf("%s/%d", nama, n), func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if hasil, _ := s.Cari(f(i)); nama != "Tidak ketemu" && len(hasil) == 0 {
						b.Fatalf("%s: tidak ketemu pada iterasi %d", nama, i)
					}
				}
			})
		}
	}
}

// BenchmarkCariParalel mengukur pencarian serentak dari banyak goroutine (satu mutex Store untuk semua Puskesmas).
func BenchmarkCariParalel(b *testing.B) {
	for _, n := range ukuran() {
		s, data := storeBesar(b, n)
		var c atomic.Int64
		b.Run(fmt.Sprintf("%d", n), func(b *testing.B) {
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					i := int(c.Add(1))
					if hasil, _ := s.Cari(loket.Query{Q: data[(i*7919)%n/10*10+1].NIK}); len(hasil) == 0 {
						b.Error("tidak ketemu")
						return
					}
				}
			})
		})
	}
}

func BenchmarkTambahPasien(b *testing.B) {
	for _, n := range ukuran() {
		s, _ := storeBesar(b, n)
		var c atomic.Int64
		b.Run(fmt.Sprintf("%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				k := int(c.Add(1)) + 5_000_000
				if _, err := s.TambahPasien(loket.Pasien{NIK: nikUji(k), Nama: "Baru Uji", Desa: "Mantangai"}, audit.Sebagai("uji")); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkSeqDarurat(b *testing.B) {
	for _, n := range ukuran() {
		s, _ := storeBesar(b, n)
		b.Run(fmt.Sprintf("%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = s.SeqDarurat()
			}
		})
	}
}

// BenchmarkMuatPasien mengukur waktu PakaiPenyimpan saja (pembuatan Store dan GC di luar penghitung waktu) dan melaporkan
// heap yang tertahan sesudahnya (pasien beserta indeksnya) sebagai MB-heap.
func BenchmarkMuatPasien(b *testing.B) {
	for _, n := range ukuran() {
		data := pasienSintetis(n)
		b.Run(fmt.Sprintf("%d", n), func(b *testing.B) {
			var sebelum, sesudah runtime.MemStats
			var terakhir *loket.Store
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				runtime.GC()
				runtime.ReadMemStats(&sebelum)
				s, err := loket.NewStore(rmekapuas.Assets)
				if err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
				if err := s.PakaiPenyimpan(context.Background(), &penyimpanBesar{pasien: data}, false); err != nil {
					b.Fatal(err)
				}
				b.StopTimer()
				runtime.GC()
				runtime.ReadMemStats(&sesudah)
				terakhir = s
				b.ReportMetric(float64(int64(sesudah.HeapAlloc)-int64(sebelum.HeapAlloc))/(1<<20), "MB-heap")
			}
			runtime.KeepAlive(terakhir)
		})
	}
}
