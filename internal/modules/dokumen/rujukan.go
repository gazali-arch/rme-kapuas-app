package dokumen

import (
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// Surat Rujukan FKTP ke FKRTL dengan susunan lembar cetak PCare BPJS Kesehatan (docs/catatan-dokumen.md, Tahap 4):
// identitas FKTP, identitas peserta (nama, umur dan tanggal lahir, No. Kartu BPJS, status,
// jenis kelamin), diagnosa, terapi yang telah diberikan, salam sejawat, dan dokter. Barcode BPJS diganti QR verifikasi
// RME; nomor rujukan PCare menggantikan nomor internal setelah bridging BPJS tersambung.

// JenisRujukan adalah kode jenis dokumen Surat Rujukan pada kode verifikasi.
const JenisRujukan = "RJK"

// VersiTemplatRujukan adalah versi template templates/typst/surat_rujukan.typ.
const VersiTemplatRujukan = "surat_rujukan 2026.1"

// MasaBerlakuRujukan adalah masa berlaku Surat Rujukan FKTP ke FKRTL: 90 hari (3 bulan) sejak tanggal rujukan,
// sesuai ketentuan rujukan BPJS yang dipakai Puskesmas (ditetapkan Zali, Desember 2026).
const MasaBerlakuRujukan = 90

// NomorRujukan menyusun nomor surat (rajal.NomorRujukan).
func NomorRujukan(u loket.Unit, b loket.Baris) string { return rajal.NomorRujukan(u, b) }

// DataSuratRujukan adalah isi data.json template surat_rujukan.typ.
type DataSuratRujukan struct {
	Versi          string   `json:"versi"`
	Dicetak        string   `json:"dicetak"`
	Unit           DataUnit `json:"unit"`
	Kabupaten      string   `json:"kabupaten"`
	No             string   `json:"no"`
	Tujuan         string   `json:"tujuan"`
	Nama           string   `json:"nama"`
	Umur           string   `json:"umur"`
	TglLahir       string   `json:"tgl_lahir"`
	NoKartu        string   `json:"no_kartu"`
	Status         string   `json:"status"`
	JK             string   `json:"jk"`
	Diagnosa       []string `json:"diagnosa"`
	Diberikan      string   `json:"diberikan"`
	Tanggal        string   `json:"tanggal"`
	BerlakuSampai  string   `json:"berlaku_sampai"`
	Dokter         string   `json:"dokter"`
	Ditandatangani string   `json:"ditandatangani"`
	Sidik          string   `json:"sidik"`
	VerifikasiURL  string   `json:"verifikasi_url"`
	PIN            string   `json:"pin"`
}

func tglAngka(t time.Time) string { return t.In(loket.WIB).Format("02-01-2006") }

// DataRujukan menyusun isi Surat Rujukan lengkap dari pemeriksaan yang terkunci (tanpa penyamaran).
func DataRujukan(u loket.Unit, b loket.Baris, e rajal.Encounter, now time.Time) DataSuratRujukan {
	return DataRujukanUntuk(u, b, e, now, true)
}

// DataRujukanUntuk seperti DataRujukan. Bila bolehHIV false (pengunduh tidak lolos rajal.BolehHIV) dan kunjungan memuat
// data HIV (rajal.KunjunganHIV), diagnosis HIV dicetak "Diagnosis sensitif" tanpa kode, dan nama obat resep tidak
// dicetak (rajal.TeksResepHIV), sama dengan rekam medis dan layar periksa. Teks bebas tindakan tidak disaring.
func DataRujukanUntuk(u loket.Unit, b loket.Baris, e rajal.Encounter, now time.Time, bolehHIV bool) DataSuratRujukan {
	d := DataSuratRujukan{
		Versi: VersiTemplatRujukan, Dicetak: tglPanjang(now) + " " + now.In(loket.WIB).Format("15.04"),
		Unit: DataUnit{Nama: u.Nama, Alamat: atauStrip(u.Alamat), Kode: atauStrip(u.Kode)}, Kabupaten: "Kabupaten Kapuas",
		No: NomorRujukan(u, b), Tujuan: atauStrip(strings.TrimSpace(e.Fields["tujuan_rujuk"])),
		Nama: b.P.Nama, Umur: b.P.Umur(b.K.Daftar), JK: b.P.JK, NoKartu: atauStrip(b.P.NoBPJS), Status: "—",
		Tanggal: tglPanjang(b.K.Daftar), BerlakuSampai: tglPanjang(b.K.Daftar.In(loket.WIB).AddDate(0, 0, MasaBerlakuRujukan)),
		Dokter: "................", Sidik: "—", TglLahir: "—",
	}
	if !b.P.TglLahir.IsZero() {
		d.TglLahir = tglAngka(b.P.TglLahir)
	}
	if b.K.Penjamin != "BPJS" {
		d.NoKartu = "— (pasien umum)"
	}
	dx, sembunyiObat := e.Dx, false
	if !bolehHIV {
		dx, sembunyiObat = rajal.SamarkanDxHIV(e.Dx), rajal.KunjunganHIV(e)
	}
	for _, x := range dx {
		d.Diagnosa = append(d.Diagnosa, strings.TrimSpace(x.Kode+" "+x.Display))
	}
	var obat []string
	if sembunyiObat && len(e.Resep) > 0 {
		obat = append(obat, rajal.TeksResepHIV)
	} else if !sembunyiObat {
		for _, r := range e.Resep {
			obat = append(obat, strings.TrimSpace(r.Nama))
		}
	}
	if t := strings.TrimSpace(e.Fields["tindakan"]); t != "" {
		obat = append(obat, t)
	}
	d.Diberikan = atauStrip(strings.Join(obat, ", "))
	if t := e.TTD; t != nil {
		d.Dokter, d.Sidik = t.Nama, SidikPendek(t.Sidik)
		d.Ditandatangani = tglPanjang(t.Waktu) + " " + t.Waktu.In(loket.WIB).Format("15.04") + " WIB"
	}
	return d
}

type temuanRujukan struct {
	B loket.Baris
	E rajal.Encounter
	U loket.Unit
}

func (p *Pemeriksa) cariRujukan(kode string) (temuanRujukan, bool) {
	if p.Rj == nil || len(kode) != 22 {
		return temuanRujukan{}, false
	}
	now := p.Now()
	for _, u := range p.Lk.Units {
		for _, b := range p.Lk.KunjunganPeriode(u, now.Add(-loket.JendelaMuat), now.Add(24*time.Hour)) {
			if !p.Pen.Cocok(JenisRujukan, NomorRujukan(u, b), kode) {
				continue
			}
			e := p.Rj.Get(b.K.ID)
			if e.TTD == nil || !rajal.PeranPerujuk[e.TTD.Peran] || e.Fields["rtl"] != rajal.RTLRujukFKRTL {
				return temuanRujukan{}, false
			}
			return temuanRujukan{B: b, E: e, U: u}, true
		}
	}
	return temuanRujukan{}, false
}

func infoRujukan(t temuanRujukan, kode string) Info {
	in := Info{Kode: kode, Jenis: "Surat Rujukan", Nomor: NomorRujukan(t.U, t.B), Faskes: t.U.Nama, NamaSamar: Samarkan(t.B.P.Nama)}
	if tt := t.E.TTD; tt != nil {
		in.Ditandatangani, in.Penandatangan, in.Peran, in.Waktu = true, tt.Nama, tt.Peran, tt.Waktu
		in.SidikSah = rajal.TTDSah(t.E)
	}
	return in
}

// rincianRujukan: isi yang dibuka dengan PIN, tanpa diagnosis dan terapi (verifikasi publik tidak memuat diagnosis).
func rincianRujukan(t temuanRujukan, now time.Time) []Pasangan {
	d := DataRujukan(t.U, t.B, t.E, now)
	return []Pasangan{{"Nama pasien", d.Nama}, {"Tanggal lahir", d.TglLahir}, {"Tanggal rujukan", d.Tanggal},
		{"Berlaku sampai", d.BerlakuSampai}, {"Dirujuk ke", d.Tujuan},
		{"Dokter perujuk", d.Dokter}}
}
