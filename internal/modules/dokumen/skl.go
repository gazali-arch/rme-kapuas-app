package dokumen

import (
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/lab"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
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
}

// Galat verifikasi yang aman ditampilkan.
var (
	ErrPIN       = errors.New("PIN tidak sesuai")
	ErrTerblokir = errors.New("terlalu banyak percobaan PIN; coba lagi 15 menit lagi")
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
	Now  func() time.Time

	mu    sync.Mutex
	gagal map[string][]time.Time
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

// Cari mengembalikan ringkasan publik dokumen: status, nomor, faskes, penandatangan, dan nama tersamar.
func (p *Pemeriksa) Cari(kode string) (Info, bool) {
	if t, ok := p.cariSKL(kode); ok {
		return infoSKL(t, kode), true
	}
	if t, ok := p.cariLab(kode); ok {
		return infoLab(t, kode), true
	}
	if t, ok := p.cariSKS(kode); ok {
		return infoSKS(t, kode), true
	}
	return Info{}, false
}

// BukaRincian membuka isi dokumen bila PIN verifikasi fisik cocok. Paling banyak 5 percobaan salah per dokumen dalam
// 15 menit.
func (p *Pemeriksa) BukaRincian(kode, pin string) (Info, error) {
	t, okSKL := p.cariSKL(kode)
	tl, okLab := p.cariLab(kode)
	var tsk temuanSKS
	okSKS := false
	if !okSKL && !okLab {
		tsk, okSKS = p.cariSKS(kode)
	}
	if !okSKL && !okLab && !okSKS {
		return Info{}, ErrPIN
	}
	jenis, no := JenisSKL, ""
	switch {
	case okSKL:
		no = t.B.SKL.No
	case okLab:
		jenis, no = JenisLab, NomorLab(tl.U, tl.B)
	default:
		jenis, no = JenisSKS, NomorSKS(tsk.U, tsk.B)
	}
	now := p.Now()
	p.mu.Lock()
	if p.gagal == nil {
		p.gagal = map[string][]time.Time{}
	}
	var baru []time.Time
	for _, w := range p.gagal[kode] {
		if now.Sub(w) < jedaBlokir {
			baru = append(baru, w)
		}
	}
	p.gagal[kode] = baru
	if len(baru) >= maksGagal {
		p.mu.Unlock()
		return Info{}, ErrTerblokir
	}
	if pin != p.Pen.PIN(jenis, no) {
		p.gagal[kode] = append(baru, now)
		p.mu.Unlock()
		return Info{}, ErrPIN
	}
	delete(p.gagal, kode)
	p.mu.Unlock()
	if okSKS {
		in := infoSKS(tsk, kode)
		in.NamaSamar, in.Rincian = "", rincianSKS(tsk, now)
		return in, nil
	}
	if okLab {
		in := infoLab(tl, kode)
		in.NamaSamar, in.Rincian = "", p.rincianLab(tl)
		return in, nil
	}
	in := infoSKL(t, kode)
	d := DataSKL(t.R, t.B, t.Ibu, t.U, p.Inap.M, now)
	in.NamaSamar = ""
	in.Rincian = []Pasangan{
		{"Nama bayi", d.NamaBayi}, {"Lahir", d.Hari + ", " + d.Tanggal + " pukul " + d.Jam + " WIB"}, {"Jenis kelamin", d.JK},
		{"Berat lahir", d.BB}, {"Panjang badan", d.PB}, {"Tempat lahir", d.Unit.Nama}, {"Nama ibu", d.Ibu.Nama}, {"Nama ayah", d.Ayah.Nama},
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
	Versi         string    `json:"versi"`
	Dicetak       string    `json:"dicetak"`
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

// DataSKL menyusun isi Keterangan Lahir. Kode verifikasi dan PIN diisi pemanggil.
func DataSKL(r ranap.Rawat, b ranap.Bayi, ibu loket.Pasien, u loket.Unit, m *ranap.Master, now time.Time) DataKeteranganLahir {
	d := DataKeteranganLahir{
		Versi: VersiTemplatSKL, Dicetak: tglPanjang(now) + " " + now.In(loket.WIB).Format("15.04"),
		Unit: DataUnit{Nama: u.Nama, Alamat: atauStrip(u.Alamat), Kode: atauStrip(u.Kode)},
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
