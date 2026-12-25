// Package loket berisi prototipe Loket (pendaftaran, antrean, dan kasir) pada ruang kerja RME Puskesmas.
// Semua data berada di memori dan berisi data dummy; tidak ada database, sesi, atau autentikasi.
package loket

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Pasien adalah data inti pasien (dummy).
type Pasien struct {
	ID            string
	NoRM          string
	NIK           string
	Nama          string
	JK            string // "L" atau "P"; kosong bila belum diketahui (pasien darurat)
	TempatLahir   string
	TglLahir      time.Time
	UmurPerkiraan int // dipakai bila TglLahir tidak diketahui (pasien darurat)
	Alamat        string
	Desa          string
	Telepon       string
	WAOptIn       bool
	NoBPJS        string
	StatusBPJS    string // "AKTIF", "NONAKTIF", atau "-"
	Darurat       bool
	Verifikasi    string
	// Orang tua/wali (ASIK 3.5.0): wajib salah satu bila sasaran belum punya NIK.
	NIKIbu   string
	NamaIbu  string
	NamaWali string
}

// NIKMask menyamarkan NIK: enam digit awal dan dua digit akhir.
func (p Pasien) NIKMask() string {
	if len(p.NIK) != 16 {
		return "—"
	}
	return p.NIK[:6] + "********" + p.NIK[14:]
}

// JKLabel mengembalikan teks jenis kelamin.
func (p Pasien) JKLabel() string {
	switch p.JK {
	case "L":
		return "Laki-laki"
	case "P":
		return "Perempuan"
	}
	return "Belum diketahui"
}

// Umur mengembalikan umur dalam teks singkat terhadap waktu now.
func (p Pasien) Umur(now time.Time) string {
	if p.TglLahir.IsZero() {
		if p.UmurPerkiraan > 0 {
			return fmt.Sprintf("±%d th", p.UmurPerkiraan)
		}
		return "—"
	}
	y := now.Year() - p.TglLahir.Year()
	m := int(now.Month()) - int(p.TglLahir.Month())
	if now.Day() < p.TglLahir.Day() {
		m--
	}
	if m < 0 {
		y--
		m += 12
	}
	if y < 1 {
		return fmt.Sprintf("%d bln", m)
	}
	return fmt.Sprintf("%d th", y)
}

// NamaSamar menyamarkan nama untuk layar publik/ruang tunggu (mis. "S*** A***").
func (p Pasien) NamaSamar() string {
	parts := strings.Fields(p.Nama)
	for i, s := range parts {
		r := []rune(s)
		if len(r) > 1 {
			parts[i] = string(r[0]) + "***"
		}
	}
	return strings.Join(parts, " ")
}

// SamarkanNama menampilkan inisial tiap kata tanpa membocorkan panjang nama.
func SamarkanNama(nama string) string {
	parts := strings.Fields(nama)
	for i, kata := range parts {
		r := []rune(kata)
		if len(r) > 0 {
			parts[i] = string(unicode.ToUpper(r[0])) + "*****"
		}
	}
	return strings.Join(parts, " ")
}

// Poli adalah satu unit layanan.
type Poli struct {
	Kode          string
	Nama          string
	Prefix        string
	Ikon          string
	Nakes         []string
	Dokter        bool   // memakai kuota dokter
	Jenis         string // jenis kunjungan yang dilayani: "Sakit" atau "Sehat"
	HanyaRanap    bool   // hanya ada pada Puskesmas Rawat Inap
	Jejaring      bool   // layanan titik jejaring desa (Pustu/UPKDK), bukan poli di gedung Puskesmas
	Duapuluhempat bool   // layanan 24 jam
	Sensitif      bool   // poli P2M/sensitif (TB): namanya tidak boleh tampil di TV ruang tunggu
	Keterangan    string
}

// Kunjungan adalah satu pendaftaran pasien pada hari tertentu.
type Kunjungan struct {
	ID        string
	PasienID  string
	PoliKode  string
	Nakes     string
	Penjamin  string // "UMUM" atau "BPJS"
	Jenis     string // "Sakit", "Sehat", "CKG", atau "Lainnya"
	Nomor     string
	Tanggal   string // yyyy-mm-dd (WIB)
	Daftar    time.Time
	Status    string // MENUNGGU, DIPANGGIL, DIPERIKSA, SELESAI, BATAL
	Prioritas string // "MERAH" untuk UGD, kosong untuk biasa
	Bayar     Pembayaran
	// TitikLayanan adalah ID titik layanan jejaring desa (data/wilayah/upkdk.csv); kosong untuk gedung Puskesmas.
	TitikLayanan string
	// Layanan adalah kode layanan siklus hidup Pustu (layanan_jejaring.go); kosong untuk gedung Puskesmas dan data lama.
	Layanan string
	// Persetujuan adalah persetujuan administrasi/asuransi pasien JKN (persetujuan.go); kosong untuk kunjungan lama, Umum,
	// dan kunjungan yang tidak didaftarkan lewat formulir Loket.
	Persetujuan Persetujuan
}

// Pembayaran memuat rincian retribusi dan statusnya.
type Pembayaran struct {
	Status     string          `json:"status"` // BELUM, LUNAS, DITANGGUNG_JKN, TANPA_RETRIBUSI
	Items      []Item          `json:"items,omitempty"`
	Total      int             `json:"total"`
	Metode     string          `json:"metode,omitempty"`
	NoKuitansi string          `json:"no_kuitansi,omitempty"`
	Dibayar    time.Time       `json:"dibayar,omitzero"`
	Batal      []KuitansiBatal `json:"batal,omitempty"`
	// Retribusi yang dipungut nakes di titik jejaring desa (Pustu), lalu disetorkan ke Puskesmas sebagai pendapatan
	// Puskesmas. Kosong untuk pembayaran di kasir Puskesmas.
	DipungutDi string `json:"dipungut_di,omitempty"` // ID titik layanan
	DipungutOl string `json:"dipungut_oleh,omitempty"`
	Setoran    *Setor `json:"setoran,omitempty"`
	// TanpaUsulan adalah kode baku alasan kasir membayar tanpa memasukkan usulan layanan (ops.go DaftarAlasanTanpaUsulan).
	// Kosong bila tidak ada usulan yang dilewati. Tersimpan di jsonb pembayaran; tanpa kolom baru.
	TanpaUsulan string `json:"tanpa_usulan,omitempty"`
}

// Setor mencatat penyetoran retribusi Pustu ke Puskesmas (serah terima dua langkah: disetor nakes Pustu, diterima
// kasir Puskesmas).
type Setor struct {
	No           string    `json:"no"`
	Disetor      time.Time `json:"disetor"`
	DisetorOleh  string    `json:"disetor_oleh"`
	Diterima     time.Time `json:"diterima,omitzero"`
	DiterimaOleh string    `json:"diterima_oleh,omitempty"`
}

// KuitansiBatal menyimpan salinan kuitansi yang dibatalkan tanpa menghapus rincian atau jejaknya.
type KuitansiBatal struct {
	NoKuitansi string    `json:"no_kuitansi"`
	Total      int       `json:"total"`
	Metode     string    `json:"metode"`
	Dibayar    time.Time `json:"dibayar"`
	Items      []Item    `json:"items,omitempty"`
	Alasan     string    `json:"alasan"`
	OlehNama   string    `json:"oleh_nama,omitempty"`
	OlehPeran  string    `json:"oleh_peran,omitempty"`
	Waktu      time.Time `json:"waktu"`
}

// Item adalah satu baris tarif pada rincian.
type Item struct {
	Kode   string `json:"kode"`
	Uraian string `json:"uraian"`
	Satuan string `json:"satuan"`
	Tarif  int    `json:"tarif"`
	Qty    int    `json:"qty"`
	Jumlah int    `json:"jumlah"`
}

// Usulan adalah satu baris tarif yang diusulkan dari layanan yang tercatat (order laboratorium, resep). Kasir yang
// memutuskan memasukkannya ke rincian. Usulan tidak memuat data klinis.
type Usulan struct {
	Kode    string // kode tarif
	Qty     int
	Asal    string // "Laboratorium" atau "Resep"
	Catatan string // peringatan untuk Kasir, mis. jumlah jenis obat melebihi paket
}

// SumberUsulan menyediakan usulan tagihan satu kunjungan (dipenuhi modul Rawat Jalan). siap false bila pemeriksaan
// belum selesai.
type SumberUsulan interface {
	UsulanTagihan(vid string) (usulan []Usulan, siap bool)
}

// Tarif adalah satu baris master tarif retribusi.
type Tarif struct {
	Kode, Kelompok, Uraian, Satuan, Catatan, BerlakuSejak string
	Tarif                                                 int
}

// Unit adalah Puskesmas tempat Loket bekerja.
type Unit struct {
	ID, Nama, Kemampuan, Karakteristik, Kode string
	Alamat, Kecamatan, Lat, Lon              string // profil Puskesmas (data/wilayah/puskesmas.csv)
}

// Ranap menyatakan apakah unit berstatus Rawat Inap menurut KMK 1206/2026.
func (u Unit) Ranap() bool { return u.Kemampuan == "Rawat Inap" }

// Aksi adalah catatan jejak aktivitas (audit log). Sama dengan audit.Entri.
type Aksi = audit.Entri
