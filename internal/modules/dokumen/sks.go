package dokumen

import (
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// Surat Keterangan Sehat dari Cek Kesehatan Gratis (KMK HK.01.07/MENKES/84/2026: "Untuk mendapatkan Surat Keterangan
// Sehat, pemohon diberikan paket pelayanan CKG"). Diterbitkan dari kunjungan CKG yang sudah selesai dan
// ditandatangani dokter, tanpa temuan tidak normal. Isi diambil dari pemeriksaan yang terkunci, sehingga sidik
// tanda tangan pemeriksaan sekaligus membuktikan isi surat.

// JenisSKS adalah kode jenis dokumen Surat Keterangan Sehat pada kode verifikasi.
const JenisSKS = "SKS"

// VersiTemplatSKS adalah versi template templates/typst/keterangan_sehat.typ.
const VersiTemplatSKS = "keterangan_sehat 2026.1"

// PeranPenerbitSKS adalah peran penanda tangan CKG yang boleh menerbitkan surat (perlu konfirmasi).
var PeranPenerbitSKS = map[string]bool{"dokter": true}

// NomorSKS menyusun nomor surat (rajal.NomorSKS).
func NomorSKS(u loket.Unit, b loket.Baris) string { return rajal.NomorSKS(u, b) }

// AlasanTanpaSKS menjelaskan mengapa surat belum dapat diterbitkan; kosong bila dapat.
func AlasanTanpaSKS(rj *rajal.Store, b loket.Baris, e rajal.Encounter) string {
	_, abn, paket := rj.HasilCKGKunjungan(b, e)
	switch {
	case !rajal.ModeCKG(b.K):
		return "Surat Keterangan Sehat diterbitkan dari kunjungan Cek Kesehatan Gratis (CKG)."
	case !paket:
		return "Umur peserta belum termasuk paket CKG di RME."
	case !e.Selesai || e.TTD == nil:
		return "CKG belum diselesaikan dan ditandatangani."
	case !PeranPenerbitSKS[e.TTD.Peran]:
		return "CKG ditandatangani " + e.TTD.Peran + "; Surat Keterangan Sehat ditandatangani dokter. Minta dokter memeriksa peserta."
	case e.TTD.Sidik != rajal.SidikIsi(e, b.P.ID):
		return "Tanda tangan CKG tidak sah (isi berubah setelah ditandatangani)."
	case abn:
		return "Ada hasil CKG yang tidak normal; surat tidak diterbitkan otomatis. Dokter menindaklanjuti hasilnya lebih dulu."
	}
	return ""
}

// DataKeteranganSehat adalah isi data.json template keterangan_sehat.typ.
type DataKeteranganSehat struct {
	Versi   string `json:"versi"`
	Dicetak string `json:"dicetak"`
	KopSurat
	Unit           DataUnit   `json:"unit"`
	No             string     `json:"no"`
	Pasien         DataPasien `json:"pasien"`
	TTL            string     `json:"ttl"`
	Alamat         string     `json:"alamat"`
	Tanggal        string     `json:"tanggal"`
	Ukur           []Pasangan `json:"ukur"`
	Dokter         string     `json:"dokter"`
	Ditandatangani string     `json:"ditandatangani"`
	Sidik          string     `json:"sidik"`
	VerifikasiURL  string     `json:"verifikasi_url"`
	PIN            string     `json:"pin"`
}

func ukurCKG(f map[string]string) []Pasangan {
	var out []Pasangan
	tambah := func(label, v, satuan string) {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, Pasangan{label, v + satuan})
		}
	}
	tambah("Tinggi badan", f["tb"], " cm")
	tambah("Berat badan", f["bb"], " kg")
	if f["td_sis"] != "" && f["td_dia"] != "" {
		tambah("Tekanan darah", f["td_sis"]+"/"+f["td_dia"], " mmHg")
	}
	return out
}

// DataSKS menyusun isi Surat Keterangan Sehat.
func DataSKS(u loket.Unit, b loket.Baris, e rajal.Encounter, now time.Time) DataKeteranganSehat {
	d := DataKeteranganSehat{
		Versi: VersiTemplatSKS, Dicetak: tglPanjang(now) + " " + now.In(loket.WIB).Format("15.04"),
		KopSurat: KopBawaan(u), Unit: DataUnit{Nama: u.Nama, Alamat: atauStrip(u.Alamat), Kode: atauStrip(u.Kode)}, No: NomorSKS(u, b),
		Pasien:  DataPasien{Nama: b.P.Nama, NoRM: b.P.NoRM, NIK: atauStrip(b.P.NIKMask()), JK: b.P.JKLabel(), Umur: b.P.Umur(b.K.Daftar)},
		Alamat:  atauStrip(b.P.Alamat),
		Tanggal: tglPanjang(b.K.Daftar), Ukur: ukurCKG(e.Fields), Sidik: "—", Dokter: "................",
	}
	if b.P.Desa != "" {
		d.Alamat += ", Desa/Kel. " + b.P.Desa
	}
	d.TTL = atauStrip(b.P.TempatLahir)
	if !b.P.TglLahir.IsZero() {
		d.TTL += ", " + tglPanjang(b.P.TglLahir)
	}
	if t := e.TTD; t != nil {
		d.Dokter, d.Sidik = t.Nama, SidikPendek(t.Sidik)
		d.Ditandatangani = tglPanjang(t.Waktu) + " " + t.Waktu.In(loket.WIB).Format("15.04") + " WIB"
	}
	return d
}

type temuanSKS struct {
	B loket.Baris
	E rajal.Encounter
	U loket.Unit
}

func (p *Pemeriksa) cariSKS(kode string) (temuanSKS, bool) {
	if p.Rj == nil || len(kode) != 22 {
		return temuanSKS{}, false
	}
	now := p.Now()
	for _, u := range p.Lk.Units {
		for _, b := range p.Lk.KunjunganPeriode(u, now.Add(-loket.JendelaMuat), now.Add(24*time.Hour)) {
			if !rajal.ModeCKG(b.K) || !p.Pen.Cocok(JenisSKS, NomorSKS(u, b), kode) {
				continue
			}
			// Surat hanya pernah terbit dari CKG yang ditandatangani dokter; keabsahan isi dinilai dari sidik.
			e := p.Rj.Get(b.K.ID)
			if e.TTD == nil || !PeranPenerbitSKS[e.TTD.Peran] {
				return temuanSKS{}, false
			}
			return temuanSKS{B: b, E: e, U: u}, true
		}
	}
	return temuanSKS{}, false
}

func infoSKS(t temuanSKS, kode string) Info {
	in := Info{Kode: kode, Jenis: "Surat Keterangan Sehat", Nomor: NomorSKS(t.U, t.B), Faskes: t.U.Nama, NamaSamar: Samarkan(t.B.P.Nama)}
	if tt := t.E.TTD; tt != nil {
		in.Ditandatangani, in.Penandatangan, in.Peran, in.Waktu = true, tt.Nama, tt.Peran, tt.Waktu
		in.SidikSah = tt.Sidik == rajal.SidikIsi(t.E, t.B.P.ID)
	}
	return in
}

func rincianSKS(t temuanSKS, now time.Time) []Pasangan {
	d := DataSKS(t.U, t.B, t.E, now)
	out := []Pasangan{{"Nama", d.Pasien.Nama}, {"Tempat, tanggal lahir", d.TTL}, {"Tanggal pemeriksaan", d.Tanggal}}
	out = append(out, d.Ukur...)
	return append(out, Pasangan{"Kesimpulan", "Sehat"})
}
