package publicportal

import (
	"sync"
	"time"
)

// Batas verifikasi QR publik per alamat klien (lihat docs/catatan-percobaan-gagal.md):
//
//	tingkat 1 (ketat, PostgreSQL, auth.Limiter jenis verifikasi_gagal): kode tidak ditemukan dan PIN salah,
//	          batasVerifikasiGagal per jendelaVerifikasiGagal; akses sah tidak mengurangi jatah.
//	tingkat 2 (longgar, memori, pembatasLaju): semua akses, batasAksesPerMenit per menit.
//
// Instansi yang berbagi satu alamat publik (NAT kantor, Puskesmas, BPJS, Inspektorat) hanya terkena tingkat 1 bila banyak
// kode salah dalam 15 menit; verifikasi sah dalam jumlah besar hanya menyentuh tingkat 2 yang longgar.
const (
	batasVerifikasiGagal   = 30
	jendelaVerifikasiGagal = 15 * time.Minute
	batasAksesPerMenit     = 300
	kapasitasKunciLaju     = 20_000
	// kunciLimpahan menampung semua alamat yang tidak muat lagi di tabel (kapasitasKunciLaju), supaya banjir alamat
	// tetap dibatasi tanpa menambah memori.
	kunciLimpahan = "__overflow__"
)

// pembatasLaju membatasi jumlah akses per kunci (alamat klien) dalam jendela tetap. Hanya di memori: tujuannya mengendalikan
// beban, bukan kebenaran data (hilang saat restart hanya mereset kuota), dan menulis ke PostgreSQL pada tiap permintaan
// anonim justru membuka jalan banjir ke database. Tabel dibatasi kapasitas; kunci yang tidak muat memakai satu bucket bersama.
type pembatasLaju struct {
	mu        sync.Mutex
	maks      int
	jendela   time.Duration
	kapasitas int
	now       func() time.Time
	m         map[string]*jendelaLaju
	sapuAkhir time.Time
}

type jendelaLaju struct {
	n      int
	mulai  time.Time
	tinggi bool // entri limpahan: tidak dibuang oleh sapuan
}

func newPembatasLaju(maks int, jendela time.Duration, kapasitas int) *pembatasLaju {
	return &pembatasLaju{maks: maks, jendela: jendela, kapasitas: kapasitas, now: time.Now, m: map[string]*jendelaLaju{}}
}

// Izinkan menghitung satu akses untuk kunci. ok false bila batas jendela terlampaui; tunggu adalah detik sampai jendela
// berganti (minimal 1).
func (p *pembatasLaju) Izinkan(kunci string) (ok bool, tunggu int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	sekarang := p.now()
	e := p.m[kunci]
	if e == nil {
		if len(p.m) >= p.kapasitas {
			p.sapuLocked(sekarang)
		}
		if len(p.m) >= p.kapasitas {
			kunci = kunciLimpahan
			e = p.m[kunci]
		}
		if e == nil {
			e = &jendelaLaju{mulai: sekarang, tinggi: kunci == kunciLimpahan}
			p.m[kunci] = e
		}
	}
	if sekarang.Sub(e.mulai) >= p.jendela {
		e.n, e.mulai = 0, sekarang
	}
	e.n++
	if e.n <= p.maks {
		return true, 0
	}
	sisa := p.jendela - sekarang.Sub(e.mulai)
	tunggu = int((sisa + time.Second - 1) / time.Second)
	return false, max(tunggu, 1)
}

// sapuLocked membuang entri yang jendelanya sudah berganti. Paling sering sekali per detik: pada tabel penuh dengan entri
// aktif semua, sapuan berulang pada tiap permintaan akan menjadi biaya O(N) per permintaan.
func (p *pembatasLaju) sapuLocked(sekarang time.Time) {
	if sekarang.Sub(p.sapuAkhir) < time.Second {
		return
	}
	p.sapuAkhir = sekarang
	for k, e := range p.m {
		if !e.tinggi && sekarang.Sub(e.mulai) >= p.jendela {
			delete(p.m, k)
		}
	}
}

// ukuran mengembalikan jumlah kunci yang dilacak (untuk tes).
func (p *pembatasLaju) ukuran() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.m)
}
