// Package apotek adalah Farmasi Puskesmas tahap 1: antrean e-resep dari pemeriksaan yang sudah ditandatangani,
// telaah resep, penyerahan obat dengan pemotongan stok FEFO (kedaluwarsa terdekat keluar lebih dulu), dan stok per batch.
package apotek

import (
	"sort"
	"time"
)

// Batch adalah stok satu nomor batch satu obat di satu Puskesmas.
type Batch struct {
	ID     int64
	Unit   string
	KFA    string
	Nama   string
	Batch  string
	ED     time.Time // tanggal kedaluwarsa (tanggal saja)
	Jumlah int
	// Lokasi kosong adalah Apotek Puskesmas; "desa:<kode>" sub-stok Pustu satu desa; "kirim:<kode>" dalam perjalanan.
	Lokasi string
}

// Kedaluwarsa menyatakan apakah batch sudah lewat tanggal kedaluwarsa pada hari now (WIB).
func (b Batch) Kedaluwarsa(now time.Time) bool { return hariKe(b.ED) < hariKe(now) }

// SisaHari mengembalikan jumlah hari sampai kedaluwarsa (negatif bila sudah lewat).
func (b Batch) SisaHari(now time.Time) int { return hariKe(b.ED) - hariKe(now) }

// hariKe mengubah tanggal menjadi nomor hari kalender agar perbandingan tidak terpengaruh jam atau zona waktu.
func hariKe(t time.Time) int {
	y, m, d := t.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// Alokasi adalah jumlah yang diambil dari satu batch.
type Alokasi struct {
	BatchID int64     `json:"batch_id"`
	Batch   string    `json:"batch"`
	ED      time.Time `json:"ed"`
	Jumlah  int       `json:"jumlah"`
}

// FEFO memilih batch untuk memenuhi jumlah obat: batch yang belum kedaluwarsa dengan ED terdekat lebih dulu (lalu ID
// terkecil). Mengembalikan alokasi dan kekurangan bila stok tidak cukup. Batch kedaluwarsa tidak pernah dipakai.
func FEFO(stok []Batch, kfa string, jumlah int, now time.Time) (out []Alokasi, kurang int) {
	var pilih []Batch
	for _, b := range stok {
		if b.KFA == kfa && b.Jumlah > 0 && !b.Kedaluwarsa(now) {
			pilih = append(pilih, b)
		}
	}
	sort.SliceStable(pilih, func(i, j int) bool {
		if !pilih[i].ED.Equal(pilih[j].ED) {
			return pilih[i].ED.Before(pilih[j].ED)
		}
		return pilih[i].ID < pilih[j].ID
	})
	sisa := jumlah
	for _, b := range pilih {
		if sisa <= 0 {
			break
		}
		n := min(b.Jumlah, sisa)
		out = append(out, Alokasi{BatchID: b.ID, Batch: b.Batch, ED: b.ED, Jumlah: n})
		sisa -= n
	}
	return out, max(sisa, 0)
}
