package dokumen

import (
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Kuitansi Retribusi ber-QR: PDF resmi dari pembayaran LUNAS dengan nomor kuitansi yang sama dengan kuitansi HTML Kasir
// (loket.Pembayaran.NoKuitansi). Tanpa diagnosis; uraian tarif sensitif memakai uraian generik (loket.Store.Tampilkan)
// dan poli sensitif memakai nama generik (Poli.NamaPublik), sama dengan layar Kasir.

// JenisKuitansi adalah kode jenis dokumen Kuitansi pada kode verifikasi.
const JenisKuitansi = "KWT"

// VersiTemplatKuitansi adalah versi template templates/typst/kuitansi.typ.
const VersiTemplatKuitansi = "kuitansi 2026.1"

// DataBarisKuitansi adalah satu baris rincian tarif.
type DataBarisKuitansi struct {
	Uraian   string `json:"uraian"`
	Jumlah   int    `json:"jumlah"`
	Subtotal string `json:"subtotal"`
}

// DataKuitansi adalah isi data.json template kuitansi.typ.
type DataKuitansi struct {
	Versi         string              `json:"versi"`
	Dicetak       string              `json:"dicetak"`
	Unit          DataUnit            `json:"unit"`
	No            string              `json:"no"`
	Tanggal       string              `json:"tanggal"`
	Nama          string              `json:"nama"`
	NoRM          string              `json:"no_rm"`
	Layanan       string              `json:"layanan"`
	Metode        string              `json:"metode"`
	Baris         []DataBarisKuitansi `json:"baris"`
	Total         string              `json:"total"`
	VerifikasiURL string              `json:"verifikasi_url"`
	PIN           string              `json:"pin"`
}

// Rupiah memformat bilangan bulat sebagai "Rp 15.000" (tanpa pecahan).
func Rupiah(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var bagian []string
	for len(s) > 3 {
		bagian = append([]string{s[len(s)-3:]}, bagian...)
		s = s[:len(s)-3]
	}
	bagian = append([]string{s}, bagian...)
	out := "Rp " + strings.Join(bagian, ".")
	if neg {
		out = "-" + out
	}
	return out
}

// BisaKuitansi menyatakan kuitansi PDF dapat diterbitkan: pembayaran LUNAS dengan nomor kuitansi. Kuitansi yang dibatalkan
// (nomor dikosongkan oleh BatalkanKuitansi) tidak dapat dicetak.
func BisaKuitansi(b loket.Baris) bool {
	return b.K.Bayar.Status == "LUNAS" && b.K.Bayar.NoKuitansi != ""
}

// DataKuitansiDari menyusun isi kuitansi. b harus sudah melewati loket.Store.Tampilkan (uraian sensitif disamarkan).
func DataKuitansiDari(u loket.Unit, b loket.Baris, now time.Time) DataKuitansi {
	by := b.K.Bayar
	d := DataKuitansi{
		Versi: VersiTemplatKuitansi, Dicetak: tglPanjang(now) + " " + now.In(loket.WIB).Format("15.04"),
		Unit: DataUnit{Nama: u.Nama, Alamat: atauStrip(u.Alamat), Kode: atauStrip(u.Kode)}, No: by.NoKuitansi,
		Tanggal: tglPanjang(by.Dibayar) + " " + by.Dibayar.In(loket.WIB).Format("15.04") + " WIB",
		Nama:    b.P.Nama, NoRM: atauStrip(b.P.NoRM), Layanan: b.Poli.NamaPublik() + " · " + b.K.Nomor, Metode: atauStrip(by.Metode),
		Baris: []DataBarisKuitansi{}, Total: Rupiah(by.Total),
	}
	for _, it := range by.Items {
		d.Baris = append(d.Baris, DataBarisKuitansi{Uraian: it.Uraian, Jumlah: it.Qty, Subtotal: Rupiah(it.Jumlah)})
	}
	return d
}

type temuanKuitansi struct {
	B loket.Baris
	U loket.Unit
}

func (p *Pemeriksa) cariKuitansi(kode string) (temuanKuitansi, bool) {
	if len(kode) != 22 {
		return temuanKuitansi{}, false
	}
	now := p.Now()
	for _, u := range p.Lk.Units {
		for _, b := range p.Lk.KunjunganPeriode(u, now.Add(-loket.JendelaMuat), now.Add(24*time.Hour)) {
			if BisaKuitansi(b) && p.Pen.Cocok(JenisKuitansi, b.K.Bayar.NoKuitansi, kode) {
				return temuanKuitansi{B: b, U: u}, true
			}
		}
	}
	return temuanKuitansi{}, false
}

// infoKuitansi: kuitansi tidak punya tanda tangan pribadi (pembayaran tidak mencatat petugas kasir), jadi
// penandatangan adalah unit Kasir dan "sah" berarti pembayaran LUNAS dan belum dibatalkan.
func infoKuitansi(t temuanKuitansi, kode string) Info {
	return Info{Kode: kode, Jenis: "Kuitansi Retribusi", Nomor: t.B.K.Bayar.NoKuitansi, Faskes: t.U.Nama, NamaSamar: Samarkan(t.B.P.Nama),
		Ditandatangani: true, SidikSah: BisaKuitansi(t.B), Penandatangan: "Kasir " + t.U.Nama, Peran: "kasir", Waktu: t.B.K.Bayar.Dibayar}
}

// rincianKuitansi: isi yang dibuka dengan PIN; tanpa rincian tarif (uraian layanan bisa menyiratkan penyakit).
func rincianKuitansi(t temuanKuitansi) []Pasangan {
	by := t.B.K.Bayar
	return []Pasangan{{"Nama pasien", t.B.P.Nama}, {"Tanggal bayar", tglPanjang(by.Dibayar)}, {"Metode", by.Metode}, {"Total", Rupiah(by.Total)}}
}
