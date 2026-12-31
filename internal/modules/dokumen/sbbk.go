package dokumen

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// JenisSBBK adalah kode jenis dokumen Surat Bukti Barang Keluar pada kode verifikasi.
const JenisSBBK = "SBBK"

// VersiTemplatSBBK adalah versi template templates/typst/sbbk.typ (naikkan setiap mengubah template).
const VersiTemplatSBBK = "sbbk 2026.1"

// NamaGFK adalah nama pengeluar pada kop SBBK.
const NamaGFK = "Gudang Farmasi Kabupaten Kapuas"

// SidikSBBK menghitung sidik SHA-256 isi SBBK yang tercetak (nomor, tujuan, pembuat, waktu, dan seluruh batch).
func SidikSBBK(b apotek.SBBK) string {
	j, err := json.Marshal(struct {
		Nomor, Asal, Tujuan, Oleh string
		Waktu                     string
		Item                      []apotek.ItemSBBK
	}{b.Nomor, b.Asal, b.Tujuan, b.Oleh, b.Waktu.UTC().Format(time.RFC3339Nano), b.Item})
	if err != nil {
		return ""
	}
	s := sha256.Sum256(j)
	return hex.EncodeToString(s[:])
}

// BarisSBBK adalah satu baris obat pada template.
type BarisSBBK struct {
	No     int    `json:"no"`
	Nama   string `json:"nama"`
	KFA    string `json:"kfa"`
	Batch  string `json:"batch"`
	ED     string `json:"ed"`
	Jumlah int    `json:"jumlah"`
}

// DataSBBK adalah isi data.json template sbbk.typ. Tidak memuat data pasien.
type DataSBBK struct {
	Versi         string      `json:"versi"`
	Dicetak       string      `json:"dicetak"`
	No            string      `json:"no"`
	Dari          string      `json:"dari"`
	Kepada        string      `json:"kepada"`
	Alamat        string      `json:"alamat"`
	Waktu         string      `json:"waktu"`
	Oleh          string      `json:"oleh"`
	Baris         []BarisSBBK `json:"baris"`
	Total         int         `json:"total"`
	Sidik         string      `json:"sidik"`
	VerifikasiURL string      `json:"verifikasi_url"`
	PIN           string      `json:"pin"`
}

func namaTujuan(lk *loket.Store, id string) (nama, alamat string) {
	for _, u := range lk.Units {
		if u.ID == id {
			return u.Nama, u.Alamat
		}
	}
	return id, ""
}

// DataSBBKDari menyusun data template dari SBBK.
func DataSBBKDari(lk *loket.Store, b apotek.SBBK, now time.Time) DataSBBK {
	nama, alamat := namaTujuan(lk, b.Tujuan)
	d := DataSBBK{Versi: VersiTemplatSBBK, Dicetak: now.In(loket.WIB).Format("02-01-2006 15:04"), No: b.Nomor, Dari: NamaGFK, Kepada: nama, Alamat: alamat,
		Waktu: b.Waktu.In(loket.WIB).Format("02-01-2006 15:04"), Oleh: b.Oleh, Total: b.Total(), Sidik: SidikSBBK(b)}
	for i, it := range b.Item {
		d.Baris = append(d.Baris, BarisSBBK{No: i + 1, Nama: it.Nama, KFA: it.KFA, Batch: it.Batch, ED: it.ED.Format("02-01-2006"), Jumlah: it.Jumlah})
	}
	return d
}

func (p *Pemeriksa) cariSBBK(kode string) (apotek.SBBK, bool) {
	if p.Apotek == nil || len(kode) != 22 {
		return apotek.SBBK{}, false
	}
	for _, b := range p.Apotek.SBBKTerbaru("", 1<<30) {
		if p.Pen.Cocok(JenisSBBK, b.Nomor, kode) {
			return b, true
		}
	}
	return apotek.SBBK{}, false
}

// infoSBBK: SBBK dibuat petugas GFK tanpa tanda tangan PIN, sehingga berstatus terdaftar (bukan ditandatangani).
func (p *Pemeriksa) infoSBBK(b apotek.SBBK, kode string) Info {
	nama, _ := namaTujuan(p.Lk, b.Tujuan)
	return Info{Kode: kode, Jenis: "Surat Bukti Barang Keluar (SBBK)", Nomor: b.Nomor, Faskes: NamaGFK, Waktu: b.Waktu, NamaSamar: "Tujuan: " + nama}
}

// rincianSBBK menyusun isi yang dibuka dengan PIN: tujuan, pembuat, dan daftar batch.
func (p *Pemeriksa) rincianSBBK(b apotek.SBBK) []Pasangan {
	d := DataSBBKDari(p.Lk, b, p.Now())
	out := []Pasangan{{"Dari", d.Dari}, {"Kepada", d.Kepada}, {"Dikeluarkan", d.Waktu + " WIB oleh " + d.Oleh}}
	for _, x := range d.Baris {
		out = append(out, Pasangan{strconv.Itoa(x.No) + ". " + x.Nama, "batch " + x.Batch + ", ED " + x.ED + ", " + strconv.Itoa(x.Jumlah) + " satuan"})
	}
	return append(out, Pasangan{"Jumlah satuan", strconv.Itoa(d.Total)})
}

// sbbkPDF mengunduh SBBK ber-QR. Berada di bawah /gfk sehingga izin GFK diperiksa middleware auth.
func (h *Handler) sbbkPDF(w http.ResponseWriter, r *http.Request) {
	if h.Pem.Apotek == nil {
		http.NotFound(w, r)
		return
	}
	nomor := r.URL.Query().Get("nomor")
	b, ok := h.Pem.Apotek.SBBKByNomor(nomor)
	if !ok {
		http.NotFound(w, r)
		return
	}
	d := DataSBBKDari(h.Pem.Lk, b, h.Pem.Now())
	d.VerifikasiURL, d.PIN = h.AlamatVerifikasi(r, h.Pem.Pen.Kode(JenisSBBK, b.Nomor)), h.Pem.Pen.PIN(JenisSBBK, b.Nomor)
	kembali := "/gfk/sbbk/cetak?nomor=" + url.QueryEscape(b.Nomor)
	status, alasan := h.Pem.statusSBBK(b.Nomor)
	rg := Ringkasan{Jenis: JenisSBBK, Unit: b.Asal, Status: status, Alasan: alasan, Info: h.Pem.infoSBBK(b, h.Pem.Pen.Kode(JenisSBBK, b.Nomor))}
	if !h.daftarkan(w, r, kembali, rg) {
		return
	}
	h.kirimPDF(w, r, kembali, "sbbk", "sbbk.pdf", d.VerifikasiURL, d, "PRINT_CERT PDF SBBK "+b.Nomor, b.Nomor)
}
