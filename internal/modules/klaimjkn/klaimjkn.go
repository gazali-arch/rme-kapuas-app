// Package klaimjkn menyusun daftar kerja klaim non-kapitasi JKN rawat jalan (PRD 8B.C): ANC, nifas (PNC), dan KB pada
// peserta BPJS, dari kunjungan di gedung Puskesmas dan di Pustu/UPKDK. Aplikasi hanya memeriksa kelengkapan data yang
// tercatat dan menyiapkan lembar rekap untuk dicetak; aplikasi TIDAK menentukan kelayakan klaim dan TIDAK menebak tarif.
// Daftar berkas mengikuti Perbadan BPJS Kesehatan 7/2018 Pasal 12–13 (repo referensi, regulasi/bpjs). Tarif belum
// dimasukkan karena bagian tarif FKTP pada Permenkes 3/2023 belum terbaca dari berkas (perlu konfirmasi,
// docs/catatan-klaim-jkn.md). Klaim persalinan dan rawat inap tetap di /rme/ranap/{id}/klaim.
package klaimjkn

import (
	"fmt"
	"sort"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// Jenis klaim rawat jalan.
const (
	JenisANC = "ANC"
	JenisPNC = "PNC"
	JenisKB  = "KB"
)

// Jenis adalah satu jenis klaim beserta berkas pendukung yang disiapkan petugas di luar aplikasi.
type Jenis struct {
	Kode, Nama string
	Dasar      string // pasal pada Perbadan BPJS Kesehatan 7/2018 yang menjadi sumber daftar berkas
	Berkas     []string
}

// BerkasUmum adalah kelengkapan administrasi umum pengajuan klaim FKTP (Perbadan BPJS Kesehatan 7/2018 Pasal 12).
var BerkasUmum = []string{
	"Formulir pengajuan klaim (FPK) ditandatangani pimpinan FKTP atau pejabat yang diberi wewenang",
	"Rekapitulasi pelayanan (lembar ini)",
	"Kuitansi asli bermaterai",
	"Surat tanggung jawab mutlak bermaterai ditandatangani pimpinan FKTP atau pejabat yang diberi wewenang",
	"Bukti pelayanan yang sudah ditandatangani peserta atau anggota keluarga",
}

// DasarRegulasi mencatat sumber daftar berkas dan statusnya. Perbadan 7/2018 belum dipastikan masih berlaku
// (perlu konfirmasi, docs/catatan-klaim-jkn.md).
const DasarRegulasi = "Perbadan BPJS Kesehatan 7/2018 (BN 1712/2018) Pasal 12–13. Belum dipastikan masih berlaku; konfirmasi ke BPJS Kesehatan."

// DaftarJenis berurutan seperti di layar. Berkas pendukung mengikuti Perbadan BPJS Kesehatan 7/2018 Pasal 13.
var DaftarJenis = []Jenis{
	{JenisANC, "Pemeriksaan kehamilan (ANC)", "Pasal 13 huruf b", []string{
		"Catatan pemeriksaan kehamilan (dari RME)",
		"Salinan lembar pelayanan pada Buku KIA sesuai pelayanan yang diberikan",
		"Bila peserta tidak punya Buku KIA: kartu ibu atau keterangan pelayanan pengganti, ditandatangani ibu hamil dan petugas",
	}},
	{JenisPNC, "Pelayanan nifas (PNC)", "Pasal 13 huruf b", []string{
		"Catatan kunjungan nifas KF (dari RME)",
		"Salinan lembar pelayanan pada Buku KIA sesuai pelayanan yang diberikan",
		"Bila peserta tidak punya Buku KIA: kartu ibu atau keterangan pelayanan pengganti, ditandatangani ibu dan petugas",
	}},
	{JenisKB, "Pelayanan KB", "Pasal 13 huruf d", []string{
		"Salinan buku peserta KB",
		"Salinan surat persetujuan tindakan untuk Implan, IUD, dan MOP/vasektomi (aplikasi mewajibkan juga untuk MOW)",
	}},
}

// JenisByKode mengembalikan jenis klaim.
func JenisByKode(kode string) (Jenis, bool) {
	for _, j := range DaftarJenis {
		if j.Kode == kode {
			return j, true
		}
	}
	return Jenis{}, false
}

// Cek adalah satu syarat kelengkapan data yang diperiksa otomatis.
type Cek struct {
	Label string
	Ok    bool
}

// Baris adalah satu layanan peserta BPJS yang dapat disiapkan berkas klaimnya.
type Baris struct {
	Jenis     string
	VID       string
	Tanggal   time.Time
	Nama      string
	NoKartu   string
	NoRM      string
	Rincian   string // mis. "K2 · 24 minggu", "KF2", "Implan · Peserta baru"
	Tempat    string // "Puskesmas" atau nama titik layanan
	Petugas   string
	Cek       []Cek
	Lengkap   bool
	Kurang    []string
	TitikDesa bool
}

func (b *Baris) hitung() {
	b.Lengkap = true
	for _, c := range b.Cek {
		if !c.Ok {
			b.Lengkap = false
			b.Kurang = append(b.Kurang, c.Label)
		}
	}
}

func ada(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// Susun mengumpulkan layanan ANC, nifas, dan KB peserta BPJS pada unit dalam rentang [awal, akhir). Kunjungan batal dan
// pemeriksaan yang belum diselesaikan tidak dimasukkan.
func Susun(lk *loket.Store, rj *rajal.Store, u loket.Unit, awal, akhir time.Time) []Baris {
	var out []Baris
	for _, b := range lk.KunjunganPeriode(u, awal, akhir) {
		if b.K.Penjamin != "BPJS" || b.K.Jenis != "Sehat" {
			continue
		}
		e := rj.Get(b.K.ID)
		if !e.Selesai {
			continue
		}
		dasar := Baris{VID: b.K.ID, Tanggal: b.K.Daftar.In(loket.WIB), Nama: b.P.Nama, NoKartu: b.P.NoBPJS, NoRM: b.P.NoRM,
			Tempat: "Puskesmas", Petugas: b.K.Nakes}
		if e.TTD != nil {
			dasar.Petugas = e.TTD.Nama
		}
		if b.K.TitikLayanan != "" {
			dasar.TitikDesa = true
			if t, ok := lk.TitikByID(b.K.TitikLayanan); ok {
				dasar.Tempat = t.Nama
			}
		}
		umum := []Cek{
			{"Kepesertaan JKN aktif", b.P.StatusBPJS == "AKTIF"},
			{"Nomor kartu JKN tercatat", b.P.NoBPJS != ""},
			{"Pemeriksaan ditandatangani dengan sah", rajal.TTDSah(e)},
		}
		f, layanan := e.Fields, e.Multi["layanan"]
		if ada(layanan, "anc") {
			r := dasar
			r.Jenis, r.Rincian = JenisANC, fmt.Sprintf("%s · %s minggu", strip(f["anc_kunjungan"]), strip(f["anc_uk"]))
			r.Cek = append(append([]Cek{}, umum...),
				Cek{"Kunjungan ANC (K1–K6) tercatat", ada(rajal.KunjunganANC, f["anc_kunjungan"])},
				Cek{"Usia kehamilan tercatat", f["anc_uk"] != ""},
				Cek{"Tekanan darah dan berat badan tercatat", f["td_sis"] != "" && f["bb"] != ""},
				Cek{fmt.Sprintf("Layanan ANC terpadu dicentang (%d dari %d)", len(e.Multi["anc_butir"]), len(rj.Cat.ButirANC)), len(e.Multi["anc_butir"]) > 0},
			)
			r.hitung()
			out = append(out, r)
		}
		if ada(layanan, "nifas") {
			r := dasar
			r.Jenis, r.Rincian = JenisPNC, strip(f["nifas_kf"])
			r.Cek = append(append([]Cek{}, umum...),
				Cek{"Kunjungan nifas (KF1–KF4) tercatat", ada(rajal.KunjunganNifas, f["nifas_kf"])},
				Cek{"Tekanan darah dan suhu tercatat", f["td_sis"] != "" && f["suhu"] != ""},
				Cek{fmt.Sprintf("Layanan nifas dicentang (%d dari %d)", len(e.Multi["nifas_butir"]), len(rj.Cat.ButirNifas)), len(e.Multi["nifas_butir"]) > 0},
			)
			r.hitung()
			out = append(out, r)
		}
		if ada(layanan, "kb") {
			r := dasar
			r.Jenis, r.Rincian = JenisKB, strip(f["kb_metode"])+" · "+strip(f["kb_kunjungan"])
			if f["kb_pasca_salin"] == "ya" {
				r.Rincian += " · pasca salin"
			}
			r.Cek = append(append([]Cek{}, umum...),
				Cek{"Metode KB tercatat", ada(rajal.MetodeKB, f["kb_metode"])},
				Cek{"Jenis kunjungan KB tercatat", ada(rajal.KunjunganKB, f["kb_kunjungan"])},
			)
			if ada(rajal.MetodeKBTindakan, f["kb_metode"]) {
				r.Cek = append(r.Cek, Cek{"Persetujuan tindakan (informed consent) ditandatangani", f["kb_ic"] == "ya"})
			}
			r.hitung()
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Jenis != out[j].Jenis {
			return urutJenis(out[i].Jenis) < urutJenis(out[j].Jenis)
		}
		return out[i].Tanggal.Before(out[j].Tanggal)
	})
	return out
}

func urutJenis(kode string) int {
	for i, j := range DaftarJenis {
		if j.Kode == kode {
			return i
		}
	}
	return len(DaftarJenis)
}

func strip(s string) string {
	if s == "" {
		return "–"
	}
	return s
}

// Ringkas adalah jumlah layanan per jenis.
type Ringkas struct {
	Jenis           Jenis
	Jumlah, Lengkap int
}

// Ringkasan menghitung jumlah per jenis; jenis tanpa layanan tetap tercantum (nol).
func Ringkasan(bs []Baris) []Ringkas {
	out := make([]Ringkas, 0, len(DaftarJenis))
	for _, j := range DaftarJenis {
		r := Ringkas{Jenis: j}
		for _, b := range bs {
			if b.Jenis == j.Kode {
				r.Jumlah++
				if b.Lengkap {
					r.Lengkap++
				}
			}
		}
		out = append(out, r)
	}
	return out
}
