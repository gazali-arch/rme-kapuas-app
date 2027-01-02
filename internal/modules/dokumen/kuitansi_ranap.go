package dokumen

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/tagihan"
)

// JenisKuitansiRanap adalah kode jenis dokumen Kuitansi Rawat Inap pada kode verifikasi dan registri QR (migrasi 00069).
const JenisKuitansiRanap = "KWR"

// VersiTemplatKuitansiRanap adalah versi template templates/typst/kuitansi_ranap.typ.
const VersiTemplatKuitansiRanap = "kuitansi_ranap 2026.1"

// DataKuitansiRanap adalah isi data.json template kuitansi_ranap.typ. Memuat nama lengkap dan no. RM (seperti kuitansi rawat
// jalan) dan rincian tarif Perda, tetapi tidak diagnosis, CPPT, atau nama obat: baris obat hanya "Paket obat" menurut tarif.
type DataKuitansiRanap struct {
	Versi   string `json:"versi"`
	Dicetak string `json:"dicetak"`
	KopSurat
	Unit          DataUnit            `json:"unit"`
	No            string              `json:"no"`
	Tanggal       string              `json:"tanggal"`
	Nama          string              `json:"nama"`
	NoRM          string              `json:"no_rm"`
	Layanan       string              `json:"layanan"`
	Dirawat       string              `json:"dirawat"`
	Metode        string              `json:"metode"`
	Baris         []DataBarisKuitansi `json:"baris"`
	Total         string              `json:"total"`
	VerifikasiURL string              `json:"verifikasi_url"`
	PIN           string              `json:"pin"`
}

// DataKuitansiRanapDari menyusun isi kuitansi rawat inap. items harus sudah melewati tagihan.Layanan.Tampil (uraian sensitif
// disamarkan). t harus LUNAS.
func DataKuitansiRanapDari(u loket.Unit, p loket.Pasien, rr tagihan.RawatRingkas, t tagihan.Tagihan, items []tagihan.Item, now time.Time) DataKuitansiRanap {
	d := DataKuitansiRanap{
		Versi: VersiTemplatKuitansiRanap, Dicetak: tglPanjang(now) + " " + now.In(loket.WIB).Format("15.04"),
		KopSurat: KopBawaan(u), Unit: DataUnit{Nama: u.Nama, Alamat: atauStrip(u.Alamat), Kode: atauStrip(u.Kode)}, No: t.NomorKuitansi,
		Tanggal: tglPanjang(t.Dibayar) + " " + t.Dibayar.In(loket.WIB).Format("15.04") + " WIB",
		Nama:    p.Nama, NoRM: atauStrip(p.NoRM), Layanan: "Rawat Inap", Metode: atauStrip(t.Metode),
		Dirawat: fmt.Sprintf("%s s.d. %s (%d hari)", tglPanjang(rr.Masuk), tglPanjang(rr.Pulang), rr.Hari),
		Baris:   []DataBarisKuitansi{}, Total: Rupiah(t.Total),
	}
	for _, it := range items {
		d.Baris = append(d.Baris, DataBarisKuitansi{Uraian: it.Uraian, Jumlah: it.Qty, Subtotal: Rupiah(it.Jumlah)})
	}
	return d
}

// infoKuitansiRanap menyusun info verifikasi KWR: hanya nama tersamar, tanpa NIK atau isi klinis. Penandatangan adalah unit
// Kasir (pembayaran tidak mencatat petugas), "sah" berarti LUNAS dan belum dibatalkan.
func infoKuitansiRanap(u loket.Unit, p loket.Pasien, t tagihan.Tagihan, kode string) Info {
	return Info{Kode: kode, Jenis: "Kuitansi Retribusi Rawat Inap", Nomor: t.NomorKuitansi, Faskes: u.Nama, NamaSamar: Samarkan(p.Nama),
		Ditandatangani: true, SidikSah: t.Status == tagihan.StatusLunas, Penandatangan: "Kasir " + u.Nama, Peran: "kasir", Waktu: t.Dibayar}
}

// rincianKuitansiRanap: isi yang dibuka dengan PIN; tanpa rincian tarif (seperti kuitansi rawat jalan).
func rincianKuitansiRanap(t tagihan.Tagihan, p loket.Pasien) []Pasangan {
	return []Pasangan{{"Nama pasien", p.Nama}, {"Tanggal bayar", tglPanjang(t.Dibayar)}, {"Metode", t.Metode}, {"Total", Rupiah(t.Total)}}
}

// PenerbitKuitansiRanap mengembalikan fungsi untuk tagihan.Layanan.Penerbit: data tetap registri QR jenis KWR. Nama pasien
// disamarkan di sini; tidak ada NIK, ID pasien, rincian, atau alasan bebas petugas.
func PenerbitKuitansiRanap(pen Penanda) func(u loket.Unit, p loket.Pasien) tagihan.EfekDokumen {
	return func(u loket.Unit, p loket.Pasien) tagihan.EfekDokumen {
		return tagihan.EfekDokumen{
			Jenis: JenisKuitansiRanap, Judul: "Kuitansi Retribusi Rawat Inap", Faskes: u.Nama, NamaSamar: Samarkan(p.Nama),
			Penandatangan: "Kasir " + u.Nama, Peran: "kasir", KunciVersi: kunciVersiBawaan,
			Kode:        func(nomor string) string { return pen.Kode(JenisKuitansiRanap, nomor) },
			AlasanBatal: AlasanKuitansiBatal,
		}
	}
}

// RegistriKuitansiRanap menjembatani tagihan.Memori (mode tanpa database dan uji) ke Registri QR. Di PostgreSQL registri ditulis
// langsung di transaksi tagihan (tagihan.Postgres), bukan lewat jembatan ini.
type RegistriKuitansiRanap struct{ Reg Registri }

// Terbitkan mendaftarkan KWR baru.
func (r RegistriKuitansiRanap) Terbitkan(ctx context.Context, unit, nomor string, e tagihan.EfekDokumen, waktu time.Time) error {
	in := Info{Kode: e.Kode(nomor), Jenis: e.Judul, Nomor: nomor, Faskes: e.Faskes, NamaSamar: e.NamaSamar, Ditandatangani: true,
		Penandatangan: e.Penandatangan, Peran: e.Peran, SidikSah: true, Waktu: waktu}
	if err := r.Reg.Daftarkan(ctx, Ringkasan{Jenis: e.Jenis, Unit: unit, Info: in}, waktu); err != nil {
		return fmt.Errorf("daftarkan KWR %s: %w", nomor, err)
	}
	return nil
}

// Batalkan menandai semua versi cetak KWR nomor itu DIBATALKAN.
func (r RegistriKuitansiRanap) Batalkan(ctx context.Context, unit, nomor string, e tagihan.EfekDokumen, waktu time.Time) error {
	if _, err := r.Reg.UbahStatus(ctx, e.Jenis, nomor, unit, StatusDibatalkan, e.AlasanBatal, waktu); err != nil {
		return fmt.Errorf("batalkan KWR %s: %w", nomor, err)
	}
	return nil
}

// temuanKWR menyusun temuan verifikasi untuk kode yang sudah ada di registri. Status (SAH atau DIBATALKAN) selalu dari registri.
// Rincian setelah PIN hanya untuk KWR berstatus SAH yang nomornya masih ada pada tagihan LUNAS; KWR yang dibatalkan (nomor
// lama, termasuk yang sudah diganti nomor baru setelah bayar ulang) tidak pernah membuka rincian tagihan apa pun.
func (p *Pemeriksa) temuanKWR(rg Terdaftar, kode string) temuan {
	in := rg.Info
	in.Kode = kode
	t := temuan{jenis: rg.Jenis, no: in.Nomor, unit: rg.Unit, status: rg.Status, alasan: rg.Alasan, info: in}
	if statusAtauSah(rg.Status) != StatusSah || p.Tagihan == nil || !p.Pen.Cocok(JenisKuitansiRanap, in.Nomor, kode) {
		return t
	}
	// Tagihan dibaca saat PIN benar (BukaRincian), bukan pada setiap pemeriksaan publik sebelum PIN.
	unit, nomor := rg.Unit, in.Nomor
	t.rincian = func(time.Time) []Pasangan {
		ctx, cancel := context.WithTimeout(context.Background(), batasRegistri)
		defer cancel()
		tg, ada, err := p.Tagihan.PerNomor(ctx, unit, nomor)
		if err != nil {
			log.Printf("verifikasi KWR %s: baca tagihan: %v", nomor, err)
			return nil
		}
		if !ada || tg.NomorKuitansi != nomor {
			return nil
		}
		pas, okPasien := p.Lk.PasienByID(tg.PasienID)
		if !okPasien {
			log.Printf("verifikasi KWR %s: pasien tagihan tidak ditemukan", nomor)
			return nil
		}
		return rincianKuitansiRanap(tg, pas)
	}
	return t
}

// cariKWRMemori mencari KWR di memori (mode tanpa registri). PostgreSQL tidak dipindai: LunasMemori nil di sana.
func (p *Pemeriksa) cariKWRMemori(kode string) (temuan, bool) {
	if p.Tagihan == nil || len(kode) != 22 {
		return temuan{}, false
	}
	for _, tg := range p.Tagihan.LunasMemori() {
		if !p.Pen.Cocok(JenisKuitansiRanap, tg.NomorKuitansi, kode) {
			continue
		}
		u := p.Lk.UnitByID(tg.Unit)
		pas, okPasien := p.Lk.PasienByID(tg.PasienID)
		if !okPasien {
			continue
		}
		return temuan{jenis: JenisKuitansiRanap, no: tg.NomorKuitansi, unit: u.ID, info: infoKuitansiRanap(u, pas, tg, kode),
			rincian: func(time.Time) []Pasangan { return rincianKuitansiRanap(tg, pas) }}, true
	}
	return temuan{}, false
}
