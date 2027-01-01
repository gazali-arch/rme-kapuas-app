// Package tagihan adalah tagihan rawat inap di Kasir (Gelombang 2a). Satu tagihan per rawatan, dibuka setelah pasien
// dipulangkan secara klinis (pemulangan tidak pernah diblokir tagihan). Komponen otomatis (administrasi, kamar, gizi,
// kamar bersalin, visite dokter) dan paket obat dihitung dari catatan rawat inap menurut tarif Perda Kab. Kapuas
// No. 1 Tahun 2024; Kasir menambah komponen manual (persalinan, tindakan, laboratorium, ambulans) dari daftar Perda.
// Kasir tidak pernah melihat isi klinis: rincian hanya memuat kode tarif, jumlah, dan tanggal.
//
// Penyimpanan utama adalah PostgreSQL (tabel tagihan_ranap, migrasi 00069). Penyimpan memori (memori.go) hanya untuk
// uji unit dan mode staging tanpa database; di produksi tidak pernah dipakai (lihat AGENTS.md, pengecualian tercatat).
package tagihan

import (
	"errors"
	"time"
)

// Status tagihan.
const (
	StatusBelum = "BELUM"
	StatusLunas = "LUNAS"
	StatusJKN   = "DITANGGUNG_JKN"
)

// Penjamin tagihan, dibekukan saat tagihan dibuka.
const (
	PenjaminUmum = "UMUM"
	PenjaminBPJS = "BPJS"
)

// Asal baris rincian. Hanya baris OTOMATIS dan MANUAL yang boleh dihapus Kasir; baris OBAT mengikuti penyerahan Apotek.
const (
	AsalOtomatis = "OTOMATIS"
	AsalObat     = "OBAT"
	AsalManual   = "MANUAL"
)

// Metode pembayaran, sama dengan Kasir rawat jalan (rekap kas memakai label yang sama).
const (
	MetodeTunai = "Tunai"
	MetodeQRIS  = "QRIS (simulasi)"
)

// Batas isian.
const (
	MaksQtyManual = 99
	// maksBaris membatasi pertumbuhan rincian oleh Kasir (paket obat otomatis dapat sampai satu per permintaan, maks. 200).
	maksBaris = 250
	// maksTotal menjaga total tetap jauh di bawah batas integer database (rupiah).
	maksTotal = 1_000_000_000
)

// Item adalah satu baris rincian tagihan. Semua nilai rupiah berupa bilangan bulat tanpa desimal.
type Item struct {
	Kode   string `json:"kode"`
	Uraian string `json:"uraian"`
	Satuan string `json:"satuan"`
	Tarif  int    `json:"tarif"`
	Qty    int    `json:"qty"`
	Jumlah int    `json:"jumlah"`
	Asal   string `json:"asal"`
	// Ref adalah ID permintaan obat (O1, O2, ...) untuk baris OBAT; kosong untuk baris lain.
	Ref string `json:"ref,omitempty"`
	// Catatan adalah keterangan untuk Kasir (sumber hitungan, tanggal merah). Tanpa data klinis.
	Catatan string `json:"catatan,omitempty"`
	// Perlu menandai baris yang perlu dikonfirmasi sebelum dibayar (mis. visite pada tanggal merah).
	Perlu bool `json:"perlu,omitempty"`
}

// Batal menyimpan salinan kuitansi yang dibatalkan. Tidak pernah dihapus.
type Batal struct {
	NomorKuitansi string    `json:"nomor_kuitansi"`
	Total         int       `json:"total"`
	Metode        string    `json:"metode"`
	Dibayar       time.Time `json:"dibayar"`
	Items         []Item    `json:"items,omitempty"`
	Alasan        string    `json:"alasan"`
	OlehNama      string    `json:"oleh_nama,omitempty"`
	OlehPeran     string    `json:"oleh_peran,omitempty"`
	Waktu         time.Time `json:"waktu"`
}

// Tagihan adalah tagihan satu rawatan.
type Tagihan struct {
	RawatID       string
	Unit          string
	PasienID      string
	Penjamin      string
	Status        string
	Items         []Item
	Total         int
	Metode        string
	NomorKuitansi string
	Dibayar       time.Time // nol bila belum dibayar
	Batal         []Batal
	Versi         int
	Dibuka        time.Time
	Diubah        time.Time
}

// Final menyatakan rincian sudah tertutup (lunas atau ditanggung JKN).
func (t Tagihan) Final() bool { return t.Status != StatusBelum }

// HitungTotal mengembalikan jumlah seluruh baris rincian.
func HitungTotal(items []Item) int {
	n := 0
	for _, it := range items {
		n += it.Jumlah
	}
	return n
}

// Salin menyalin tagihan beserta irisannya agar perubahan pada salinan tidak menyentuh aslinya.
func (t Tagihan) Salin() Tagihan {
	t.Items = append([]Item(nil), t.Items...)
	t.Batal = append([]Batal(nil), t.Batal...)
	return t
}

// Galat yang aman ditampilkan kepada Kasir.
var (
	ErrTidakAda        = errors.New("tagihan rawat inap tidak ditemukan pada Puskesmas ini")
	ErrBelumPulang     = errors.New("tagihan dibuka setelah pasien dipulangkan")
	ErrSebelumBerlaku  = errors.New("rawatan ini dipulangkan sebelum tagihan rawat inap digital berlaku; penagihannya tidak melalui halaman ini")
	ErrAsalTakAda      = errors.New("kunjungan asal rawatan tidak ditemukan sehingga penjamin tidak dapat ditentukan; hubungi admin Puskesmas")
	ErrSudahFinal      = errors.New("tagihan sudah ditutup dan rincian tidak dapat diubah")
	ErrBasi            = errors.New("rincian sudah berubah sejak halaman dibuka; periksa kembali rincian lalu ulangi")
	ErrTarifTakDikenal = errors.New("kode tarif tidak dikenal atau tidak boleh ditambahkan manual")
	ErrQty             = errors.New("jumlah harus bilangan bulat 1 sampai 99")
	ErrBarisTakAda     = errors.New("baris tidak ditemukan")
	ErrBarisTerkunci   = errors.New("baris obat mengikuti penyerahan Apotek dan tidak dapat dihapus Kasir")
	ErrKembar          = errors.New("komponen otomatis dengan kode yang sama masih ada; hapus baris otomatis lebih dulu")
	ErrMetode          = errors.New("metode pembayaran tidak dikenal")
	ErrTotalNol        = errors.New("tagihan tanpa rincian tidak dapat dibayar")
	ErrBukanUmum       = errors.New("tagihan ditanggung JKN tidak dipungut dari pasien")
	ErrBanyakBaris     = errors.New("rincian terlalu besar: jumlah baris atau total melebihi batas")
)
