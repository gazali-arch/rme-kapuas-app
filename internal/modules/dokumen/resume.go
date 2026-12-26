package dokumen

import (
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// Resume Medis Rawat Jalan: ringkasan satu kunjungan dari pemeriksaan yang sudah selesai dan ditandatangani. Isi diambil
// dari pemeriksaan terkunci dan addendum, sehingga sidik tanda tangan pemeriksaan sekaligus membuktikan isinya.

// JenisResume adalah kode jenis dokumen Resume Medis pada kode verifikasi.
const JenisResume = "RMR"

// VersiTemplatResume adalah versi template templates/typst/resume_medis.typ.
const VersiTemplatResume = "resume_medis 2026.1"

// TeksBebasTerbatas menggantikan teks bebas (keluhan, riwayat, tindakan, isi addendum) pada resume yang diunduh pihak
// tak berhak atas kunjungan yang memuat data HIV: teks bebas dapat menyebut status HIV dan tidak dapat disaring.
const TeksBebasTerbatas = "Tidak ditampilkan (terbatas)."

// NomorResume menyusun nomor resume: RMR/kode Puskesmas/nomor kunjungan/tahun.
func NomorResume(u loket.Unit, b loket.Baris) string {
	kode := u.Kode
	if kode == "" {
		kode = u.ID
	}
	return JenisResume + "/" + kode + "/" + b.K.ID + "/" + strconv.Itoa(b.K.Daftar.In(loket.WIB).Year())
}

// DataAddendum adalah satu addendum pada resume.
type DataAddendum struct {
	Waktu   string `json:"waktu"`
	Penulis string `json:"penulis"`
	Bagian  string `json:"bagian"`
	Alasan  string `json:"alasan"`
	Isi     string `json:"isi"`
	Sah     bool   `json:"sah"`
}

// DataResumeMedis adalah isi data.json template resume_medis.typ.
type DataResumeMedis struct {
	Versi            string         `json:"versi"`
	Dicetak          string         `json:"dicetak"`
	Unit             DataUnit       `json:"unit"`
	No               string         `json:"no"`
	Pasien           DataPasien     `json:"pasien"`
	TTL              string         `json:"ttl"`
	Alamat           string         `json:"alamat"`
	Tanggal          string         `json:"tanggal"`
	Poli             string         `json:"poli"`
	Keluhan          []Pasangan     `json:"keluhan"`
	Pemeriksaan      []Pasangan     `json:"pemeriksaan"`
	Diagnosa         []string       `json:"diagnosa"`
	Tindakan         []string       `json:"tindakan"`
	Resep            []string       `json:"resep"`
	Rencana          []Pasangan     `json:"rencana"`
	Addendum         []DataAddendum `json:"addendum"`
	AddendumTerbatas int            `json:"addendum_terbatas"`
	Dokter           string         `json:"dokter"`
	PeranDokter      string         `json:"peran_dokter"`
	Ditandatangani   string         `json:"ditandatangani"`
	Sidik            string         `json:"sidik"`
	VerifikasiURL    string         `json:"verifikasi_url"`
	PIN              string         `json:"pin"`
}

func tambahPasangan(out []Pasangan, label, v, satuan string) []Pasangan {
	if v = strings.TrimSpace(v); v != "" {
		out = append(out, Pasangan{label, v + satuan})
	}
	return out
}

// DataResume menyusun resume lengkap (tanpa penyamaran).
func DataResume(u loket.Unit, b loket.Baris, e rajal.Encounter, add []rajal.Addendum, now time.Time) DataResumeMedis {
	return DataResumeUntuk(u, b, e, add, now, true)
}

// DataResumeUntuk seperti DataResume. Bila bolehHIV false (pengunduh tidak lolos rajal.BolehHIV) dan kunjungan memuat data
// HIV (rajal.KunjunganHIV): diagnosis HIV dicetak "Diagnosis sensitif" tanpa kode, nama obat tidak dicetak
// (rajal.TeksResepHIV), isi addendum hanya dihitung, dan teks bebas diganti TeksBebasTerbatas. Isian hiv_* dan status HIV
// bagian TB tidak pernah dicetak, bagi siapa pun: resume memakai daftar isian yang disebut satu per satu.
func DataResumeUntuk(u loket.Unit, b loket.Baris, e rajal.Encounter, add []rajal.Addendum, now time.Time, bolehHIV bool) DataResumeMedis {
	samar := !bolehHIV && rajal.KunjunganHIV(e)
	f := e.Fields
	d := DataResumeMedis{
		Versi: VersiTemplatResume, Dicetak: tglPanjang(now) + " " + now.In(loket.WIB).Format("15.04"),
		Unit: DataUnit{Nama: u.Nama, Alamat: atauStrip(u.Alamat), Kode: atauStrip(u.Kode)}, No: NomorResume(u, b),
		Pasien:  DataPasien{Nama: b.P.Nama, NoRM: b.P.NoRM, NIK: atauStrip(b.P.NIKMask()), JK: b.P.JKLabel(), Umur: b.P.Umur(b.K.Daftar)},
		Alamat:  atauStrip(b.P.Alamat),
		Tanggal: tglPanjang(b.K.Daftar), Poli: b.Poli.NamaPublik(),
		Keluhan: []Pasangan{}, Pemeriksaan: []Pasangan{}, Diagnosa: []string{}, Tindakan: []string{}, Resep: []string{},
		Rencana: []Pasangan{}, Addendum: []DataAddendum{}, Dokter: "................", Sidik: "—",
	}
	if b.P.Desa != "" {
		d.Alamat += ", Desa/Kel. " + b.P.Desa
	}
	d.TTL = atauStrip(b.P.TempatLahir)
	if !b.P.TglLahir.IsZero() {
		d.TTL += ", " + tglPanjang(b.P.TglLahir)
	}

	bebas := func(v string) string {
		if samar && strings.TrimSpace(v) != "" {
			return TeksBebasTerbatas
		}
		return v
	}
	d.Keluhan = tambahPasangan(d.Keluhan, "Keluhan utama", bebas(f["keluhan_utama"]), "")
	d.Keluhan = tambahPasangan(d.Keluhan, "Keluhan penyerta", bebas(f["keluhan_penyerta"]), "")
	d.Keluhan = tambahPasangan(d.Keluhan, "Riwayat penyakit dahulu", bebas(f["rpd"]), "")
	alergi := strings.TrimSpace(strings.TrimSpace(f["alergi_jenis"]) + " " + strings.TrimSpace(f["alergi_ket"]))
	d.Keluhan = tambahPasangan(d.Keluhan, "Alergi", bebas(alergi), "")

	p := d.Pemeriksaan
	p = tambahPasangan(p, "Kesadaran", f["kesadaran"], "")
	if f["td_sis"] != "" && f["td_dia"] != "" {
		p = tambahPasangan(p, "Tekanan darah", f["td_sis"]+"/"+f["td_dia"], " mmHg")
	}
	p = tambahPasangan(p, "Suhu", f["suhu"], " °C")
	p = tambahPasangan(p, "Nadi", f["nadi"], " x/menit")
	p = tambahPasangan(p, "Napas", f["napas"], " x/menit")
	p = tambahPasangan(p, "SpO2", f["spo2"], " %")
	p = tambahPasangan(p, "Tinggi badan", f["tb"], " cm")
	p = tambahPasangan(p, "Berat badan", f["bb"], " kg")
	for _, t := range []struct{ kunci, label string }{{"f_kepala", "Kepala dan wajah"}, {"f_mata", "Mata"}, {"f_tht", "THT"},
		{"f_leher", "Leher"}, {"f_dada", "Dada"}, {"f_perut", "Perut"}, {"f_ekstremitas", "Ekstremitas"}, {"f_kulit", "Kulit"}} {
		p = tambahPasangan(p, t.label, bebas(f[t.kunci]), "")
	}
	d.Pemeriksaan = p

	dx := e.Dx
	if samar {
		dx = rajal.SamarkanDxHIV(e.Dx)
	}
	for _, x := range dx {
		d.Diagnosa = append(d.Diagnosa, strings.TrimSpace(x.Kode+" "+x.Display))
	}

	for _, t := range e.Tindakan {
		if samar {
			// Nama tindakan bisa menyebut tes atau layanan sensitif (mis. tes HIV rapid): hanya jumlahnya yang tampil.
			d.Tindakan = append(d.Tindakan, TeksBebasTerbatas)
			break
		}
		s := strings.TrimSpace(t.Nama)
		if t.Qty > 1 {
			s += " (" + strconv.Itoa(t.Qty) + "x)"
		}
		if s != "" {
			d.Tindakan = append(d.Tindakan, s)
		}
	}
	if t := strings.TrimSpace(f["tindakan"]); t != "" {
		d.Tindakan = append(d.Tindakan, bebas(t))
	}

	switch {
	case samar && len(e.Resep) > 0:
		d.Resep = append(d.Resep, rajal.TeksResepHIV)
	case !samar:
		for _, r := range e.Resep {
			s := strings.TrimSpace(r.Nama)
			var rinci []string
			for _, v := range []string{r.Dosis, r.Aturan} {
				if v = strings.TrimSpace(v); v != "" {
					rinci = append(rinci, v)
				}
			}
			if r.Jumlah > 0 {
				rinci = append(rinci, "jumlah "+strconv.Itoa(r.Jumlah))
			}
			if len(rinci) > 0 {
				s += " — " + strings.Join(rinci, ", ")
			}
			if s != "" {
				d.Resep = append(d.Resep, s)
			}
		}
	}

	r := d.Rencana
	// Bidang rencana bisa berisi teks bebas (mis. tujuan rujukan "Klinik VCT"), jadi ikut disamarkan bagi yang tak berhak.
	r = tambahPasangan(r, "Tindak lanjut", bebas(f["rtl"]), "")
	r = tambahPasangan(r, "Tujuan rujukan", bebas(f["tujuan_rujuk"]), "")
	r = tambahPasangan(r, "Tanggal kontrol", f["tgl_kontrol"], "")
	r = tambahPasangan(r, "Prognosis", bebas(f["prognosis"]), "")
	r = tambahPasangan(r, "Edukasi", bebas(strings.Join(e.Multi["edukasi"], ", ")), "")
	d.Rencana = r

	if samar {
		d.AddendumTerbatas = len(add)
	} else {
		for _, a := range add {
			d.Addendum = append(d.Addendum, DataAddendum{Waktu: tglPanjang(a.Waktu) + " " + a.Waktu.In(loket.WIB).Format("15.04") + " WIB",
				Penulis: a.Nama + " (" + a.Peran + ")", Bagian: a.BagianLabel(), Alasan: a.Alasan, Isi: a.Isi, Sah: a.Sah()})
		}
	}

	if t := e.TTD; t != nil {
		d.Dokter, d.PeranDokter, d.Sidik = t.Nama, t.Peran, SidikPendek(t.Sidik)
		d.Ditandatangani = tglPanjang(t.Waktu) + " " + t.Waktu.In(loket.WIB).Format("15.04") + " WIB"
	}
	return d
}

type temuanResume struct {
	B loket.Baris
	E rajal.Encounter
	U loket.Unit
}

func (p *Pemeriksa) cariResume(kode string) (temuanResume, bool) {
	if p.Rj == nil || len(kode) != 22 {
		return temuanResume{}, false
	}
	now := p.Now()
	for _, u := range p.Lk.Units {
		for _, b := range p.Lk.KunjunganPeriode(u, now.Add(-loket.JendelaMuat), now.Add(24*time.Hour)) {
			if !p.Pen.Cocok(JenisResume, NomorResume(u, b), kode) {
				continue
			}
			e := p.Rj.Get(b.K.ID)
			if AlasanTanpaSurat(b, e) != "" {
				return temuanResume{}, false
			}
			return temuanResume{B: b, E: e, U: u}, true
		}
	}
	return temuanResume{}, false
}

func infoResume(t temuanResume, kode string) Info {
	in := Info{Kode: kode, Jenis: "Resume Medis Rawat Jalan", Nomor: NomorResume(t.U, t.B), Faskes: t.U.Nama, NamaSamar: Samarkan(t.B.P.Nama)}
	if tt := t.E.TTD; tt != nil {
		in.Ditandatangani, in.Penandatangan, in.Peran, in.Waktu = true, tt.Nama, tt.Peran, tt.Waktu
		in.SidikSah = rajal.TTDSah(t.E)
	}
	return in
}

// rincianResume: isi yang dibuka dengan PIN. Tanpa diagnosis, obat, dan teks klinis (verifikasi publik tidak memuat
// data klinis; hasil sensitif ditahan, AGENTS 13.4).
func rincianResume(t temuanResume) []Pasangan {
	tgl := "—"
	if !t.B.P.TglLahir.IsZero() {
		tgl = tglAngka(t.B.P.TglLahir)
	}
	dokter := "—"
	if t.E.TTD != nil {
		dokter = t.E.TTD.Nama
	}
	return []Pasangan{{"Nama pasien", t.B.P.Nama}, {"Tanggal lahir", tgl}, {"Tanggal pemeriksaan", tglPanjang(t.B.K.Daftar)},
		{"Pemeriksa", dokter}}
}
