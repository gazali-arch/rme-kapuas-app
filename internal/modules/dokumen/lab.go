package dokumen

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/lab"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// JenisLab adalah kode jenis dokumen Hasil Laboratorium pada kode verifikasi.
const JenisLab = "LAB"

// VersiTemplatLab adalah versi template templates/typst/hasil_lab.typ (naikkan setiap mengubah template).
const VersiTemplatLab = "hasil_lab 2026.1"

// NomorLab menyusun nomor dokumen hasil laboratorium (lab.NomorDokumen).
func NomorLab(u loket.Unit, b loket.Baris) string { return lab.NomorDokumen(u, b) }

// SidikLab menghitung sidik SHA-256 isi hasil yang tercetak (pemeriksaan, nilai, tanda, validator, waktu validasi).
func SidikLab(no string, h lab.Hasil) string {
	b, err := json.Marshal(struct {
		No        string
		Item      []lab.Item
		Catatan   string
		ValidOleh string
		ValidAt   string
	}{no, h.Item, h.Catatan, h.ValidOleh, h.ValidAt.UTC().Format(time.RFC3339Nano)})
	if err != nil {
		return ""
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// BarisLab adalah satu baris tabel hasil pada template.
type BarisLab struct {
	Nama    string `json:"nama"`
	Hasil   string `json:"hasil"`
	Satuan  string `json:"satuan"`
	Rujukan string `json:"rujukan"`
	Tanda   string `json:"tanda"`
	LOINC   string `json:"loinc"`
	// Sensitif menandai hasil yang tidak ditampilkan pada verifikasi QR publik lapis kedua (tetap tercetak di lembar hasil).
	Sensitif bool `json:"-"`
}

// DataHasilLab adalah isi data.json template hasil_lab.typ.
type DataHasilLab struct {
	Versi   string `json:"versi"`
	Dicetak string `json:"dicetak"`
	KopSurat
	Unit          DataUnit   `json:"unit"`
	No            string     `json:"no"`
	Pasien        DataPasien `json:"pasien"`
	Kunjungan     string     `json:"kunjungan"`
	Peminta       string     `json:"peminta"`
	Baris         []BarisLab `json:"baris"`
	Catatan       string     `json:"catatan"`
	Kritis        bool       `json:"kritis"`
	Validator     string     `json:"validator"`
	Divalidasi    string     `json:"divalidasi"`
	Sidik         string     `json:"sidik"`
	VerifikasiURL string     `json:"verifikasi_url"`
	PIN           string     `json:"pin"`
}

// DataPasien adalah identitas pasien pada dokumen (NIK tersamar).
type DataPasien struct {
	Nama string `json:"nama"`
	NoRM string `json:"no_rm"`
	NIK  string `json:"nik"`
	JK   string `json:"jk"`
	Umur string `json:"umur"`
}

var teksTanda = map[string]string{"": "", "N": "", "L": "Rendah", "H": "Tinggi", "LL": "Kritis rendah", "HH": "Kritis tinggi", "A": "Abnormal"}

// TeksTanda menulis tanda hasil untuk dicetak; kode tidak dikenal dicetak apa adanya.
func TeksTanda(t string) string {
	if s, ok := teksTanda[t]; ok {
		return s
	}
	return t
}

// DataLab menyusun isi Hasil Laboratorium. Kode verifikasi dan PIN diisi pemanggil.
func DataLab(u loket.Unit, b loket.Baris, h lab.Hasil, order []rajal.LabDef, now time.Time) DataHasilLab {
	no := NomorLab(u, b)
	d := DataHasilLab{
		Versi: VersiTemplatLab, Dicetak: tglPanjang(now) + " " + now.In(loket.WIB).Format("15.04"),
		KopSurat: KopBawaan(u), Unit: DataUnit{Nama: u.Nama, Alamat: atauStrip(u.Alamat), Kode: atauStrip(u.Kode)}, No: no,
		Pasien:    DataPasien{Nama: b.P.Nama, NoRM: b.P.NoRM, NIK: atauStrip(b.P.NIKMask()), JK: b.P.JKLabel(), Umur: b.P.Umur(b.K.Daftar)},
		Kunjungan: tglPanjang(b.K.Daftar) + " " + b.K.Daftar.In(loket.WIB).Format("15.04") + " WIB", Peminta: atauStrip(b.K.Nakes),
		Catatan: h.Catatan, Validator: atauStrip(h.ValidOleh), Sidik: SidikPendek(SidikLab(no, h)),
	}
	if h.Valid {
		d.Divalidasi = tglPanjang(h.ValidAt) + " " + h.ValidAt.In(loket.WIB).Format("15.04") + " WIB"
	}
	for _, o := range order {
		x, _ := h.Nilai(o.Kode)
		d.Baris = append(d.Baris, BarisLab{Nama: o.Nama, Hasil: atauStrip(x.Nilai), Satuan: o.Satuan, Rujukan: o.TeksRujukan(b.P.JK),
			Tanda: TeksTanda(x.Tanda), LOINC: o.LOINC, Sensitif: o.Sensitif})
		d.Kritis = d.Kritis || rajal.Kritis(x.Tanda)
	}
	return d
}

type temuanLab struct {
	H lab.Hasil
	B loket.Baris
	U loket.Unit
}

func (p *Pemeriksa) cariLab(kode string) (temuanLab, bool) {
	if p.Lab == nil || len(kode) != 22 {
		return temuanLab{}, false
	}
	for _, h := range p.Lab.Tervalidasi() {
		b, ok := p.Lk.KunjunganByID(h.VID)
		if !ok {
			continue
		}
		u := p.Lk.UnitByID(h.Unit)
		if p.Pen.Cocok(JenisLab, NomorLab(u, b), kode) {
			return temuanLab{H: h, B: b, U: u}, true
		}
	}
	return temuanLab{}, false
}

func infoLab(t temuanLab, kode string) Info {
	return Info{Kode: kode, Jenis: "Hasil Laboratorium", Nomor: NomorLab(t.U, t.B), Faskes: t.U.Nama, NamaSamar: Samarkan(t.B.P.Nama),
		Ditandatangani: t.H.Valid, SidikSah: t.H.Valid, Penandatangan: t.H.ValidOleh, Peran: "validator laboratorium", Waktu: t.H.ValidAt}
}

// rincianLab menyusun isi yang dibuka dengan PIN: identitas ringkas dan hasil per pemeriksaan.
func (p *Pemeriksa) rincianLab(t temuanLab) []Pasangan {
	d := DataLab(t.U, t.B, t.H, p.Lab.Order(t.H.VID), p.Now())
	out := []Pasangan{{"Nama pasien", d.Pasien.Nama}, {"Tanggal kunjungan", d.Kunjungan}, {"Divalidasi", d.Validator + ", " + d.Divalidasi}}
	tahan := false
	for _, x := range d.Baris {
		if x.Sensitif {
			tahan = true
		}
		v := x.Hasil
		if x.Satuan != "" {
			v += " " + x.Satuan
		}
		if x.Tanda != "" {
			v += " (" + x.Tanda + ")"
		}
		if x.Sensitif {
			continue // hasil sensitif tidak ditampilkan pada verifikasi publik (AGENTS 3.7; PRD Pasal 33 UU PDP)
		}
		out = append(out, Pasangan{x.Nama, v})
	}
	if tahan {
		out = append(out, Pasangan{"Catatan", "Sebagian hasil sensitif tidak ditampilkan di sini; hasil sensitif tidak ditampilkan di verifikasi publik, tanyakan langsung kepada petugas."})
	}
	return out
}
