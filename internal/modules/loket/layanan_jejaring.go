package loket

import (
	"errors"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Layanan siklus hidup di Pustu (Pedoman Kerja Puskesmas Pembantu, Kemenkes 2024, Bab C; docs/catatan-pustu-pedoman.md).
// Pustu melayani menurut kelompok siklus hidup, bukan menurut poli. Poli TB/paru dan poli gigi tidak dilayani di Pustu
// (dirujuk ke Puskesmas); skrining gejala TB tetap dilakukan di semua layanan.

// LayananJejaring adalah satu layanan yang dapat dipilih saat mendaftar di Pustu.
type LayananJejaring struct {
	Kode    string
	Nama    string
	Ringkas string // isi layanan menurut pedoman, tampil di formulir pendaftaran
	Panduan string // pengingat di layar pemeriksaan
	Jenis   string // jenis kunjungan untuk layar dan laporan: Sakit, Sehat, atau CKG
	// Batas umur dalam bulan penuh (inklusif); -1 berarti tanpa batas.
	BulanMin, BulanMaks int
	Kelompok            string // keterangan kelompok umur untuk pesan galat
}

// Kode layanan Pustu.
const (
	LayananPengobatan     = "pengobatan"
	LayananMTBS           = "mtbs"
	LayananCKG            = "ckg"
	LayananKIAKB          = "kia_kb"
	LayananBayiBalita     = "bayi_balita"
	LayananRemaja         = "remaja"
	LayananPTM            = "ptm"
	LayananLansia         = "lansia"
	LayananKunjunganRumah = "kunjungan_rumah"
	LayananSehatLain      = "sehat"
)

// LayananPustu berurutan seperti di formulir pendaftaran Pustu.
var LayananPustu = []LayananJejaring{
	{LayananPengobatan, "Pengobatan terbatas", "Penyakit ringan sesuai kewenangan perawat/bidan, lanjutan pengobatan dari dokter Puskesmas",
		"Pengobatan terbatas standar Pustu. Kasus di luar kewenangan atau pelimpahan wewenang dokter: rujuk ke Puskesmas.", "Sakit", -1, -1, ""},
	{LayananMTBS, "Balita sakit (MTBS)", "Bayi muda dan balita sakit, 0–59 bulan, memakai bagan MTBS",
		"Gunakan bagan MTBS (bayi muda < 2 bulan, balita 2–59 bulan). Klasifikasi merah: rujuk segera ke Puskesmas.", "Sakit", 0, 59, "balita 0–59 bulan"},
	{LayananCKG, "Cek Kesehatan Gratis (CKG)", "Paket CKG sesuai umur (didelegasikan Puskesmas, KMK 84/2026)",
		"Butir pemeriksaan gigi dan periodontal CKG dirujuk ke Poli Gigi Puskesmas.", "CKG", -1, -1, ""},
	{LayananKIAKB, "KIA dan KB", "ANC K2–K6, nifas KF2–KF4, KB termasuk KB pasca salin",
		"ANC K1 boleh dicatat di Pustu, lalu rujuk ibu ke dokter Puskesmas untuk pemeriksaan K1 lengkap. Nifas: periksa payudara, kesehatan jiwa, vitamin A, KB pasca salin.", "Sehat", 120, -1, "usia 10 tahun ke atas"},
	{LayananBayiBalita, "Bayi dan balita sehat", "Neonatal KN1–KN3, imunisasi, tumbuh kembang, vitamin A, 0–71 bulan",
		"Neonatal memakai bagan MTBS bayi muda. Pantau berat dan panjang badan, imunisasi sesuai jadwal Buku KIA.", "Sehat", 0, 71, "anak 0–71 bulan"},
	{LayananRemaja, "Usia sekolah dan remaja", "Status gizi, TTD remaja putri, imunisasi, skrining anemia, 6–18 tahun",
		"Skrining status gizi, anemia, kesehatan jiwa, merokok; Tablet Tambah Darah untuk remaja putri.", "Sehat", 72, 227, "usia 6–18 tahun"},
	{LayananPTM, "PTM dewasa", "Skrining hipertensi, diabetes, obesitas, kanker, layak hamil, 18–59 tahun",
		"Skrining PTM dan faktor risiko. Pemantauan obat hipertensi/DM dari dokter memakai layanan Pengobatan terbatas.", "Sehat", 216, 719, "usia 18–59 tahun"},
	{LayananLansia, "Lansia", "Skrining geriatri (SKILAS, AKS), PTM, katarak, 60 tahun ke atas",
		"Skrining geriatri terpadu dan PTM. Pantau kepatuhan obat penyakit kronis.", "Sehat", 720, -1, "usia 60 tahun ke atas"},
	{LayananKunjunganRumah, "Kunjungan rumah", "Kunjungan rumah khusus oleh nakes Pustu bersama kader untuk sasaran yang belum mengakses layanan, tidak patuh berobat, atau punya tanda bahaya",
		"Kunjungan rumah khusus (Pedoman Kerja Pustu hlm. 375–380). Catat alasan, kelompok sasaran, kegiatan, hasil, dan tindak lanjut. Tanda bahaya: rujuk segera ke Pustu atau Puskesmas.", "Sehat", -1, -1, ""},
	{LayananSehatLain, "Layanan sehat lainnya", "Imunisasi atau konseling di luar layanan di atas",
		"", "Sehat", -1, -1, ""},
}

// LayananJejaringByKode mengembalikan layanan Pustu menurut kode.
func LayananJejaringByKode(kode string) (LayananJejaring, bool) {
	for _, l := range LayananPustu {
		if l.Kode == kode {
			return l, true
		}
	}
	return LayananJejaring{}, false
}

// LayananInfo mengembalikan layanan Pustu kunjungan ini; kosong untuk kunjungan di gedung atau kunjungan lama.
func (k Kunjungan) LayananInfo() LayananJejaring {
	l, _ := LayananJejaringByKode(k.Layanan)
	return l
}

// CocokUmur menyatakan umur (bulan penuh; -1 bila tidak diketahui) masuk kelompok layanan. Umur tidak diketahui
// (pasien darurat tanpa tanggal lahir) tidak ditolak.
func (l LayananJejaring) CocokUmur(bulan int) bool {
	if bulan < 0 {
		return true
	}
	return (l.BulanMin < 0 || bulan >= l.BulanMin) && (l.BulanMaks < 0 || bulan <= l.BulanMaks)
}

// layananBawaan memetakan jenis kunjungan formulir lama ke layanan Pustu.
func layananBawaan(jenis string) string {
	switch jenis {
	case "Sakit":
		return LayananPengobatan
	case "CKG":
		return LayananCKG
	}
	return LayananSehatLain
}

// Galat pilihan layanan Pustu.
var (
	ErrLayananJejaring = errors.New("pilih layanan Pustu dari daftar")
)

// UmurLayananError: umur pasien di luar kelompok layanan yang dipilih.
type UmurLayananError struct{ Layanan, Kelompok string }

func (e UmurLayananError) Error() string {
	return "layanan " + e.Layanan + " untuk " + e.Kelompok + "; pilih layanan lain yang sesuai umur pasien"
}

// umurBulanPasien menghitung umur dalam bulan penuh; dari umur perkiraan (tahun) bila tanggal lahir tidak diketahui;
// -1 bila keduanya tidak ada.
func umurBulanPasien(p Pasien, now time.Time) int {
	if p.TglLahir.IsZero() {
		if p.UmurPerkiraan > 0 {
			return p.UmurPerkiraan * 12
		}
		return -1
	}
	l := p.TglLahir
	m := (now.Year()-l.Year())*12 + int(now.Month()) - int(l.Month())
	if now.Day() < l.Day() {
		m--
	}
	return m
}

// DaftarLayananJejaring mendaftarkan kunjungan di titik jejaring desa menurut layanan siklus hidup Pustu. Jenis
// kunjungan (Sakit, Sehat, CKG) ditentukan oleh layanan; umur pasien harus masuk kelompok layanan.
func (s *Store) DaftarLayananJejaring(u Unit, desa, pasienID, titikID, nakes, penjamin, layanan string, oleh audit.Pelaku) (Kunjungan, error) {
	l, ok := LayananJejaringByKode(layanan)
	if !ok {
		return Kunjungan{}, ErrLayananJejaring
	}
	s.mu.Lock()
	p, ada := s.pasien[pasienID]
	s.mu.Unlock()
	if ada && p != nil && !l.CocokUmur(umurBulanPasien(*p, s.Now())) {
		return Kunjungan{}, UmurLayananError{l.Nama, l.Kelompok}
	}
	return s.daftarJejaring(u, desa, pasienID, titikID, nakes, penjamin, l.Jenis, l.Kode, oleh)
}
