package dokumen

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/lab"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/tagihan"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// JenisSKL adalah kode jenis dokumen Keterangan Lahir pada kode verifikasi.
const JenisSKL = "SKL"

// VersiTemplatSKL adalah versi template templates/typst/keterangan_lahir.typ (naikkan setiap mengubah template).
const VersiTemplatSKL = "keterangan_lahir 2026.1"

// Pasangan adalah satu baris rincian dokumen.
type Pasangan struct{ Label, Nilai string }

// Info adalah hasil verifikasi satu dokumen.
type Info struct {
	Kode, Jenis, Nomor, Faskes string
	Penandatangan, Peran       string
	Waktu                      time.Time
	Ditandatangani, SidikSah   bool
	NamaSamar                  string
	Rincian                    []Pasangan // hanya setelah PIN cocok
	// Status adalah StatusSah, StatusDibatalkan, atau StatusDiganti. Kosong dibaca StatusSah (dokumen dari jalur memori).
	Status string
}

// Berlaku benar bila dokumen tidak dibatalkan atau diganti.
func (i Info) Berlaku() bool { return i.Status == "" || i.Status == StatusSah }

// Galat verifikasi yang aman ditampilkan.
var (
	ErrPIN       = errors.New("PIN tidak sesuai")
	ErrTerblokir = errors.New("terlalu banyak percobaan PIN; coba lagi 15 menit lagi")
	// ErrRincianLuarJendela: PIN cocok, tetapi dokumen sudah di luar jendela memori sehingga rinciannya belum bisa dibaca
	// dari tabel sumber (PR lanjutan). Pesannya aman ditampilkan ke publik.
	ErrRincianLuarJendela = errors.New("rincian tidak tersedia daring, hubungi Puskesmas penerbit")
)

const (
	maksGagal  = 5
	jedaBlokir = 15 * time.Minute
)

// Pemeriksa mencari dokumen menurut kode verifikasi dan membatasi percobaan PIN per dokumen.
type Pemeriksa struct {
	Pen  Penanda
	Lk   *loket.Store
	Inap *ranap.Store
	Lab  *lab.Store   // nil: hasil laboratorium tidak diverifikasi
	Rj   *rajal.Store // nil: Surat Keterangan Sehat tidak diverifikasi
	// Labkesda: nil berarti hasil laboratorium Labkesda tidak diverifikasi.
	Labkesda SumberLabkesda
	// Apotek: nil berarti SBBK tidak diverifikasi.
	Apotek *apotek.Store
	// Sakit: nil berarti Surat Keterangan Sakit tidak diverifikasi.
	Sakit *SuratSakitStore
	// Tagihan: nil berarti rincian Kuitansi Rawat Inap (KWR) tidak dapat dibuka; statusnya tetap dari registri.
	Tagihan *tagihan.Layanan
	Now     func() time.Time
	// Reg adalah registri QR permanen (PostgreSQL). Nil berarti mode tanpa database: verifikasi hanya mencocokkan
	// dokumen di memori dan cetak tidak mendaftarkan apa pun.
	Reg Registri

	mu sync.Mutex
	// pin membatasi percobaan PIN salah per kode verifikasi. Dibuat saat pertama dipakai; hitungannya di memori kecuali
	// PakaiPenyimpanPercobaan dipanggil (PostgreSQL, tahan restart dan dibagi antar instance).
	pin       *auth.Limiter
	penyimpan auth.PenyimpanPercobaan
}

// PakaiPenyimpanPercobaan memindahkan hitungan PIN salah ke penyimpan bersama. Panggil sekali saat server mulai.
func (p *Pemeriksa) PakaiPenyimpanPercobaan(s auth.PenyimpanPercobaan) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.penyimpan, p.pin = s, nil
}

// pembatasPIN mengembalikan pembatas PIN, membuatnya bila belum ada. Pemanggil memegang p.mu.
func (p *Pemeriksa) pembatasPIN() *auth.Limiter {
	if p.pin == nil {
		l := auth.NewLimiter(maksGagal, jedaBlokir)
		l.AturJam(func() time.Time { return p.Now() })
		if p.penyimpan != nil {
			l.PakaiPenyimpan("pin_dokumen", p.penyimpan)
		}
		p.pin = l
	}
	return p.pin
}

type temuanSKL struct {
	R   ranap.Rawat
	B   ranap.Bayi
	Ibu loket.Pasien
	U   loket.Unit
}

func (p *Pemeriksa) cariSKL(kode string) (temuanSKL, bool) {
	if p.Inap == nil || len(kode) != 22 {
		return temuanSKL{}, false
	}
	for _, u := range p.Lk.Units {
		for _, r := range p.Inap.Daftar(u.ID, func(x *ranap.Rawat) bool { return x.Persalinan != nil }) {
			for _, b := range r.Persalinan.Bayi {
				if b.SKL != nil && p.Pen.Cocok(JenisSKL, b.SKL.No, kode) {
					ibu, _ := p.Lk.PasienByID(r.PasienID)
					return temuanSKL{R: r, B: b, Ibu: ibu, U: u}, true
				}
			}
		}
	}
	return temuanSKL{}, false
}

func infoSKL(t temuanSKL, kode string) Info {
	in := Info{Kode: kode, Jenis: "Keterangan Lahir", Nomor: t.B.SKL.No, Faskes: t.U.Nama, NamaSamar: Samarkan(t.B.Isian["nama_bayi"])}
	if in.NamaSamar == "" {
		in.NamaSamar = "Bayi dari " + Samarkan(t.Ibu.Nama)
	}
	if ttd := t.B.SKL.TTD; ttd != nil {
		in.Ditandatangani, in.Penandatangan, in.Peran, in.Waktu = true, ttd.Nama, ttd.Peran, ttd.Waktu
		in.SidikSah = ttd.Sidik == ranap.SidikSKL(t.B.SKL.No, t.B)
	}
	return in
}

// temuan adalah satu dokumen yang cocok dengan kode verifikasi.
type temuan struct {
	jenis, no string
	unit      string // ID fasilitas penerbit
	status    string // StatusSah atau lainnya; kosong dibaca StatusSah
	alasan    string // alasan baku bila status bukan SAH
	info      Info
	rincian   func(now time.Time) []Pasangan
}

// urutanJenis adalah urutan pemindaian memori bila kode belum ada di registri.
var urutanJenis = []string{JenisSKL, JenisLab, JenisLabkesda, JenisSKS, JenisSBBK, JenisRujukan, JenisSuratSakit, JenisResume, JenisKuitansi, JenisKuitansiRanap}

// temukanJenis mencari dokumen satu jenis di memori menurut kode verifikasi.
func (p *Pemeriksa) temukanJenis(jenis, kode string) (temuan, bool) {
	switch jenis {
	case JenisSKL:
		if t, ok := p.cariSKL(kode); ok {
			return temuan{jenis: JenisSKL, no: t.B.SKL.No, unit: t.U.ID, info: infoSKL(t, kode), rincian: func(now time.Time) []Pasangan {
				d := DataSKL(t.R, t.B, t.Ibu, t.U, p.Inap.M, now)
				tempat := d.Unit.Nama
				if t.R.TitikLayanan != "" {
					tempat = p.TempatLahir(t.R, t.U)
				}
				return []Pasangan{{"Nama bayi", d.NamaBayi}, {"Lahir", d.Hari + ", " + d.Tanggal + " pukul " + d.Jam + " WIB"}, {"Jenis kelamin", d.JK},
					{"Berat lahir", d.BB}, {"Panjang badan", d.PB}, {"Tempat lahir", tempat}, {"Nama ibu", d.Ibu.Nama}, {"Nama ayah", d.Ayah.Nama}}
			}}, true
		}
	case JenisLab:
		if t, ok := p.cariLab(kode); ok {
			return temuan{jenis: JenisLab, no: NomorLab(t.U, t.B), unit: t.U.ID, info: infoLab(t, kode), rincian: func(time.Time) []Pasangan { return p.rincianLab(t) }}, true
		}
	case JenisLabkesda:
		if sp, ok := p.cariLabkesda(kode); ok {
			return temuan{jenis: JenisLabkesda, no: sp.Kode, unit: unitLabkesda, info: p.infoLabkesda(sp, kode), rincian: func(time.Time) []Pasangan { return p.rincianLabkesda(sp) }}, true
		}
	case JenisSKS:
		if t, ok := p.cariSKS(kode); ok {
			return temuan{jenis: JenisSKS, no: NomorSKS(t.U, t.B), unit: t.U.ID, info: infoSKS(t, kode), rincian: func(now time.Time) []Pasangan { return rincianSKS(t, now) }}, true
		}
	case JenisSBBK:
		if b, ok := p.cariSBBK(kode); ok {
			return temuan{jenis: JenisSBBK, no: b.Nomor, unit: b.Asal, info: p.infoSBBK(b, kode), rincian: func(time.Time) []Pasangan { return p.rincianSBBK(b) }}.denganStatus(p.statusSBBK(b.Nomor)), true
		}
	case JenisRujukan:
		if t, ok := p.cariRujukan(kode); ok {
			return temuan{jenis: JenisRujukan, no: NomorRujukan(t.U, t.B), unit: t.U.ID, info: infoRujukan(t, kode), rincian: func(now time.Time) []Pasangan { return rincianRujukan(t, now) }}, true
		}
	case JenisSuratSakit:
		if t, ok := p.cariSakit(kode); ok {
			return temuan{jenis: JenisSuratSakit, no: t.SK.Nomor, unit: t.U.ID, info: infoSakit(t, kode), rincian: func(time.Time) []Pasangan { return rincianSakit(t) }}, true
		}
	case JenisResume:
		if t, ok := p.cariResume(kode); ok {
			return temuan{jenis: JenisResume, no: NomorResume(t.U, t.B), unit: t.U.ID, info: infoResume(t, kode), rincian: func(time.Time) []Pasangan { return rincianResume(t) }}, true
		}
	case JenisKuitansiRanap:
		return p.cariKWRMemori(kode)
	case JenisKuitansi:
		if t, ok := p.cariKuitansi(kode); ok {
			return temuan{jenis: JenisKuitansi, no: t.B.K.Bayar.NoKuitansi, unit: t.U.ID, info: infoKuitansi(t, kode), rincian: func(time.Time) []Pasangan { return rincianKuitansi(t) }}, true
		}
	}
	return temuan{}, false
}

// statusSBBK menyebut DIBATALKAN bila SBBK sudah dikoreksi (jurnal balik), beserta alasan bakunya.
func (p *Pemeriksa) statusSBBK(nomor string) (status, alasan string) {
	if p.Apotek != nil {
		if _, ada := p.Apotek.SBBKKoreksiBySBBK(nomor); ada {
			return StatusDibatalkan, AlasanSBBKDikoreksi
		}
	}
	return StatusSah, ""
}

// denganStatus mengisi status dan alasan temuan.
func (t temuan) denganStatus(status, alasan string) temuan {
	t.status, t.alasan = status, alasan
	return t
}

// temukan mencari dokumen menurut kode verifikasi. Dengan registri (PostgreSQL), kode dicari di registri lebih dulu:
// satu query berindeks, termasuk dokumen di luar jendela memori. Kode yang belum terdaftar (dicetak sebelum registri
// ada) dipindai di memori lalu didaftarkan (pengisian malas). Tanpa registri, hanya pemindaian memori.
// Galat hanya ErrRegistri (registri tidak dapat dibaca); kode yang tidak ditemukan bukan galat.
func (p *Pemeriksa) temukan(kode string) (temuan, bool, error) {
	if len(kode) != 22 {
		return temuan{}, false, nil
	}
	if p.Reg == nil {
		t, ok := p.pindaiMemori(kode)
		return t, ok, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), batasRegistri)
	defer cancel()
	rg, ada, err := p.Reg.CariKode(ctx, kode)
	if err != nil {
		log.Printf("registri QR: %v", err)
		return temuan{}, false, ErrRegistri
	}
	if !ada {
		t, ok := p.pindaiMemori(kode)
		if ok {
			p.isiMalas(t)
		}
		return t, ok, nil
	}
	// KWR: status selalu dari registri; rincian dibaca dari tagihan menurut nomor (bukan dari memori).
	if rg.Jenis == JenisKuitansiRanap {
		return p.temuanKWR(rg, kode), true, nil
	}
	// Terdaftar: pindai hanya jenisnya. Dokumen yang masih di memori memakai isi hidup (sidik dihitung ulang, rincian
	// tersedia); status dibatalkan atau diganti dari registri tetap berlaku.
	if t, ok := p.temukanJenis(rg.Jenis, kode); ok {
		if rg.Status != StatusSah {
			t.status, t.alasan = rg.Status, rg.Alasan
		}
		return t, true, nil
	}
	in := rg.Info
	in.Kode = kode
	return temuan{jenis: rg.Jenis, no: in.Nomor, unit: rg.Unit, status: rg.Status, info: in}, true, nil
}

func (p *Pemeriksa) pindaiMemori(kode string) (temuan, bool) {
	for _, j := range urutanJenis {
		if t, ok := p.temukanJenis(j, kode); ok {
			return t, true
		}
	}
	return temuan{}, false
}

// batasRegistri membatasi satu pembacaan atau penulisan registri.
const batasRegistri = 5 * time.Second

// isiMalas mendaftarkan dokumen yang ditemukan lewat pemindaian memori. Kegagalan hanya dicatat: verifikasi tetap
// dijawab dari memori.
func (p *Pemeriksa) isiMalas(t temuan) {
	ctx, cancel := context.WithTimeout(context.Background(), batasRegistri)
	defer cancel()
	if err := p.Reg.Daftarkan(ctx, t.ringkasan(), p.Now()); err != nil {
		log.Printf("registri QR: pengisian malas %s %s: %v", t.jenis, t.no, err)
	}
}

// ringkasan menyusun baris registri dari temuan. Status memori (kosong) dibaca SAH.
func (t temuan) ringkasan() Ringkasan {
	in := t.info
	in.Rincian, in.Status = nil, ""
	return Ringkasan{Jenis: t.jenis, Unit: t.unit, Status: t.status, Alasan: t.alasan, Info: in}
}

// Periksa mengembalikan ringkasan publik dokumen: status, nomor, faskes, penandatangan, dan nama tersamar. Galat hanya
// ErrRegistri (registri tidak dapat dibaca); kode yang tidak ditemukan mengembalikan ok false tanpa galat.
func (p *Pemeriksa) Periksa(kode string) (Info, bool, error) {
	t, ok, err := p.temukan(kode)
	if err != nil || !ok {
		return Info{}, false, err
	}
	in := t.info
	in.Status = statusAtauSah(t.status)
	return in, true, nil
}

// Cari seperti Periksa, tanpa galat: registri yang tidak terbaca dianggap tidak ditemukan. Layar publik memakai Periksa.
func (p *Pemeriksa) Cari(kode string) (Info, bool) {
	in, ok, _ := p.Periksa(kode)
	return in, ok
}

// statusAtauSah mengembalikan StatusSah untuk status kosong.
func statusAtauSah(status string) string {
	if status == "" {
		return StatusSah
	}
	return status
}

// BukaRincian membuka isi dokumen bila PIN verifikasi fisik cocok. Paling banyak 5 percobaan salah per dokumen dalam
// 15 menit. Dokumen yang hanya ada di registri (di luar jendela memori) mengembalikan ErrRincianLuarJendela setelah PIN cocok.
func (p *Pemeriksa) BukaRincian(kode, pin string) (Info, error) {
	t, ok, err := p.temukan(kode)
	if err != nil {
		return Info{}, err
	}
	if !ok {
		return Info{}, ErrPIN
	}
	now := p.Now()
	p.mu.Lock()
	lim := p.pembatasPIN()
	p.mu.Unlock()
	if lim.Terblokir(kode) {
		return Info{}, ErrTerblokir
	}
	if pin != p.Pen.PIN(t.jenis, t.no) {
		lim.Gagal(kode)
		return Info{}, ErrPIN
	}
	lim.Reset(kode)
	if t.rincian == nil {
		return Info{}, ErrRincianLuarJendela
	}
	in := t.info
	in.Status = statusAtauSah(t.status)
	in.NamaSamar, in.Rincian = "", t.rincian(now)
	if len(in.Rincian) == 0 {
		return Info{}, ErrRincianLuarJendela // mis. tagihan sudah diganti nomor baru atau tidak terbaca
	}
	return in, nil
}

// DataUnit, DataOrang, dan DataKeteranganLahir adalah isi data.json template keterangan_lahir.typ.
type DataUnit struct {
	Nama   string `json:"nama"`
	Alamat string `json:"alamat"`
	Kode   string `json:"kode"`
}

// DataOrang adalah data orang tua pada template.
type DataOrang struct {
	Nama      string `json:"nama"`
	Umur      string `json:"umur,omitempty"`
	NIK       string `json:"nik"`
	Alamat    string `json:"alamat,omitempty"`
	Pekerjaan string `json:"pekerjaan,omitempty"`
}

// DataKeteranganLahir adalah isi data.json template keterangan_lahir.typ.
type DataKeteranganLahir struct {
	TempatLahir string `json:"tempat_lahir"`
	Versi       string `json:"versi"`
	Dicetak     string `json:"dicetak"`
	KopSurat
	Unit          DataUnit  `json:"unit"`
	No            string    `json:"no"`
	Hari          string    `json:"hari"`
	Tanggal       string    `json:"tanggal"`
	Jam           string    `json:"jam"`
	JK            string    `json:"jk"`
	Jenis         string    `json:"jenis"`
	AnakKe        string    `json:"anak_ke"`
	Gestasi       string    `json:"gestasi"`
	BB            string    `json:"bb"`
	PB            string    `json:"pb"`
	LK            string    `json:"lk"`
	NamaBayi      string    `json:"nama_bayi"`
	Ibu           DataOrang `json:"ibu"`
	Ayah          DataOrang `json:"ayah"`
	Saksi1        string    `json:"saksi1"`
	Saksi2        string    `json:"saksi2"`
	Penolong      string    `json:"penolong"`
	TTDKeterangan string    `json:"ttd_keterangan"`
	Sidik         string    `json:"sidik"`
	VerifikasiURL string    `json:"verifikasi_url"`
	PIN           string    `json:"pin"`
}

var namaBulan = [...]string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

func tglPanjang(t time.Time) string {
	t = t.In(loket.WIB)
	return fmt.Sprintf("%d %s %d", t.Day(), namaBulan[t.Month()], t.Year())
}

func atauStrip(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func angka(n int, satuan string) string {
	if n == 0 {
		return "—"
	}
	return strconv.Itoa(n) + satuan
}

// TempatLahir menyebut tempat lahir bayi: titik layanan Pustu/UPKDK beserta Puskesmas induknya bila persalinan dicatat
// di sana, selain itu Puskesmas.
func (p *Pemeriksa) TempatLahir(r ranap.Rawat, u loket.Unit) string {
	if r.TitikLayanan != "" {
		if t, ok := p.Lk.TitikByID(r.TitikLayanan); ok {
			return t.Nama + " (wilayah " + u.Nama + ")"
		}
	}
	return u.Nama + ", " + atauStrip(u.Alamat)
}

// DataSKL menyusun isi Keterangan Lahir. Kode verifikasi dan PIN diisi pemanggil.
func DataSKL(r ranap.Rawat, b ranap.Bayi, ibu loket.Pasien, u loket.Unit, m *ranap.Master, now time.Time) DataKeteranganLahir {
	d := DataKeteranganLahir{
		Versi: VersiTemplatSKL, Dicetak: tglPanjang(now) + " " + now.In(loket.WIB).Format("15.04"),
		KopSurat: KopBawaan(u), Unit: DataUnit{Nama: u.Nama, Alamat: atauStrip(u.Alamat), Kode: atauStrip(u.Kode)}, TempatLahir: u.Nama + ", " + atauStrip(u.Alamat),
		Hari: b.Hari(), Tanggal: tglPanjang(b.Lahir), Jam: b.Lahir.In(loket.WIB).Format("15.04"),
		JK: b.JKLabel(), AnakKe: angka(b.AnakKe, ""), Gestasi: angka(b.Gestasi, " minggu"),
		BB: angka(b.BB, " gram"), PB: angka(b.PB, " cm"), LK: angka(b.LK, " cm"),
		NamaBayi: atauStrip(b.Isian["nama_bayi"]),
		Ibu:      DataOrang{Nama: atauStrip(ibu.Nama), Umur: ibu.Umur(b.Lahir), NIK: atauStrip(ibu.NIKMask()), Alamat: atauStrip(ibu.Alamat)},
		Ayah:     DataOrang{Nama: atauStrip(b.Isian["nama_ayah"]), NIK: atauStrip(b.Isian["nik_ayah"]), Pekerjaan: atauStrip(b.Isian["pekerjaan"])},
		Saksi1:   atauStrip(b.Isian["saksi1"]), Saksi2: atauStrip(b.Isian["saksi2"]), Penolong: "................",
		TTDKeterangan: "Belum ditandatangani elektronik.",
	}
	if ibu.Desa != "" {
		d.Ibu.Alamat += ", " + ibu.Desa
	}
	if m != nil {
		d.Jenis = atauStrip(m.LabelPoned("jenis_kelahiran", b.Jenis))
	} else {
		d.Jenis = atauStrip(b.Jenis)
	}
	if b.SKL != nil {
		d.No = b.SKL.No
		if ttd := b.SKL.TTD; ttd != nil {
			d.Penolong = ttd.Nama
			sah := ttd.Sidik == ranap.SidikSKL(b.SKL.No, b)
			d.Sidik = SidikPendek(ttd.Sidik)
			d.TTDKeterangan = fmt.Sprintf("Ditandatangani elektronik (PIN) oleh %s (%s), %s %s WIB.", ttd.Nama, ttd.Peran,
				tglPanjang(ttd.Waktu), ttd.Waktu.In(loket.WIB).Format("15.04"))
			if !sah {
				d.TTDKeterangan = "TANDA TANGAN TIDAK SAH: isi berubah setelah ditandatangani."
			}
		}
	}
	if d.Sidik == "" {
		d.Sidik = "—"
	}
	return d
}
