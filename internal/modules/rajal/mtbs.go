package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// MTBS di Pustu (Pedoman Kerja Pustu 2024 hlm. 116–118 dan 133–161; struktur data dari Postman SATUSEHAT "12. Use Case -
// MTBS Prioritas"). Daftar klasifikasi tiap bagian diambil dari Bagan MTBS 2022 (repo referensi,
// juknis/mtbs). Aplikasi TIDAK menetapkan klasifikasi dari gejala: nakes yang memeriksa dengan bagan MTBS memilih
// klasifikasi dari daftar dan mencatat bagian yang diperiksa serta warnanya (merah, kuning, hijau). Warna merah memicu peringatan rujuk segera ke Puskesmas.

// DomainMTBS adalah satu bagian pemeriksaan MTBS atau MTBM (bayi muda).
type DomainMTBS struct {
	Kode, Kelompok, Nama, Contoh, Sumber string
	Klasifikasi                          []KlasMTBS // pilihan klasifikasi menurut Bagan MTBS 2022
}

// KlasMTBS adalah satu klasifikasi pada Bagan MTBS 2022 (juknis/mtbs/bagan-mtbs-2022.pdf pada repo referensi).
// Warna klasifikasi tidak disimpan karena tidak terbaca dari teks PDF; nakes memilih warna menurut bagan.
type KlasMTBS struct {
	Kode, Nama, Versi string
	Halaman           int // nomor halaman cetak pada bagan
}

// Kelompok MTBS menurut umur.
const (
	KelompokMTBM = "mtbm" // bayi muda, 0 sampai kurang dari 2 bulan
	KelompokMTBS = "mtbs" // balita sakit, 2 sampai 59 bulan
)

// WarnaMTBS adalah tingkat klasifikasi pada bagan MTBS: merah (rujuk segera), kuning (tatalaksana), hijau (rawat di rumah).
var WarnaMTBS = []string{"Merah", "Kuning", "Hijau"}

func loadMTBS(fsys fs.FS) ([]DomainMTBS, error) {
	rows, err := readCSV(fsys, "data/klinis/mtbs-domain.csv")
	if err != nil {
		return nil, err
	}
	klas, err := readCSV(fsys, "data/klinis/mtbs-klasifikasi.csv")
	if err != nil {
		return nil, err
	}
	out := make([]DomainMTBS, 0, len(rows))
	ada := map[string]bool{}
	for _, r := range rows {
		d := DomainMTBS{Kode: r["kode"], Kelompok: r["kelompok"], Nama: r["nama"], Contoh: r["contoh"], Sumber: r["sumber"]}
		if d.Kode == "" || d.Nama == "" || ada[d.Kode] || (d.Kelompok != KelompokMTBM && d.Kelompok != KelompokMTBS) {
			return nil, fmt.Errorf("mtbs-domain.csv: baris %q tidak valid", d.Kode)
		}
		ada[d.Kode] = true
		out = append(out, d)
	}
	idx := map[string]int{}
	for i, d := range out {
		idx[d.Kode] = i
	}
	kodeKlas := map[string]bool{}
	for _, r := range klas {
		i, ok := idx[r["domain"]]
		hal, errHal := strconv.Atoi(r["halaman"])
		if !ok || r["kode"] == "" || r["nama"] == "" || errHal != nil || kodeKlas[r["kode"]] {
			return nil, fmt.Errorf("mtbs-klasifikasi.csv: baris %q tidak valid", r["kode"])
		}
		kodeKlas[r["kode"]] = true
		out[i].Klasifikasi = append(out[i].Klasifikasi, KlasMTBS{Kode: r["kode"], Nama: r["nama"], Versi: r["versi"], Halaman: hal})
	}
	return out, nil
}

// punyaKlasifikasi memeriksa apakah nama klasifikasi ada pada daftar domain (tanpa membedakan huruf besar kecil).
func (d DomainMTBS) punyaKlasifikasi(nama string) bool {
	for _, k := range d.Klasifikasi {
		if strings.EqualFold(k.Nama, strings.TrimSpace(nama)) {
			return true
		}
	}
	return false
}

// PoliAnak adalah kode poli anak di Puskesmas (gedung) yang memakai bagan MTBS.
const PoliAnak = "ANAK"

// PakaiMTBS menyatakan kunjungan memakai bagian MTBS beserta kelompok umurnya: layanan Balita sakit di Pustu, atau Poli
// Anak di Puskesmas untuk pasien 0–59 bulan (umur tidak diketahui atau di atas 59 bulan memakai SOAP biasa).
func PakaiMTBS(k loket.Kunjungan, umurBulan int) (kelompok string, ok bool) {
	if k.TitikLayanan != "" {
		return KelompokMTBSUmur(umurBulan), k.Layanan == loket.LayananMTBS
	}
	kel := KelompokMTBSUmur(umurBulan)
	return kel, k.PoliKode == PoliAnak && kel != ""
}

// KodeMTBS mengembalikan seluruh isian layar MTBS (daftar putih penyimpanan).
func (c *Catalog) KodeMTBS() []string {
	out := []string{"mtbs_kia", "mtbs_catatan"}
	for _, d := range c.MTBS {
		out = append(out, "mtbs_"+d.Kode+"_ada", "mtbs_"+d.Kode+"_klas", "mtbs_"+d.Kode+"_warna")
	}
	return out
}

// KelompokMTBSUmur menentukan kelompok MTBS dari umur dalam bulan; kosong di luar 0–59 bulan atau umur tidak diketahui.
func KelompokMTBSUmur(bulan int) string {
	switch {
	case bulan >= 0 && bulan < 2:
		return KelompokMTBM
	case bulan >= 2 && bulan <= 59:
		return KelompokMTBS
	}
	return ""
}

// DomainKelompok mengembalikan domain pemeriksaan satu kelompok. Umur tidak diketahui memakai kelompok MTBS.
func (c *Catalog) DomainKelompok(kelompok string) []DomainMTBS {
	if kelompok == "" {
		kelompok = KelompokMTBS
	}
	var out []DomainMTBS
	for _, d := range c.MTBS {
		if d.Kelompok == kelompok {
			out = append(out, d)
		}
	}
	return out
}

// PeringatanMTBS memeriksa isian MTBS (lunak): domain diperiksa tanpa klasifikasi atau warna, belum ada domain yang
// diperiksa, dan klasifikasi merah tanpa rencana tindak lanjut rujuk ke Puskesmas.
func (c *Catalog) PeringatanMTBS(e Encounter, kelompok string, pustu bool) []Peringatan {
	var w []Peringatan
	f := e.Fields
	diperiksa, merah := 0, 0
	for _, d := range c.DomainKelompok(kelompok) {
		if f["mtbs_"+d.Kode+"_ada"] != "ya" {
			continue
		}
		diperiksa++
		klas, warna := strings.TrimSpace(f["mtbs_"+d.Kode+"_klas"]), f["mtbs_"+d.Kode+"_warna"]
		if klas != "" && len(d.Klasifikasi) > 0 && !d.punyaKlasifikasi(klas) {
			w = append(w, Peringatan{"mtbs-klas-" + d.Kode, "MTBS " + d.Nama + ": klasifikasi tidak ada pada daftar Bagan MTBS 2022. Pilih dari daftar atau periksa ketikan.", "mtbs"})
		}
		if klas == "" || !contains(WarnaMTBS, warna) {
			w = append(w, Peringatan{"mtbs-lengkap-" + d.Kode, "MTBS " + d.Nama + ": klasifikasi dan warna belum diisi.", "mtbs"})
		}
		if warna == "Merah" {
			merah++
		}
	}
	if diperiksa == 0 {
		w = append(w, Peringatan{"mtbs-kosong", "Belum ada bagian MTBS yang ditandai diperiksa.", "mtbs"})
	}
	switch {
	case merah == 0:
	case pustu && f["rtl"] != RTLRujukPuskesmas:
		w = append(w, Peringatan{"mtbs-merah", "Ada klasifikasi MTBS merah: pilih rencana tindak lanjut Rujuk ke Puskesmas (stabilisasi pra-rujukan sesuai kewenangan).", "akhir"})
	case !pustu && f["rtl"] != "Rujuk ke FKRTL" && f["rtl"] != "Rujuk ke rawat inap":
		w = append(w, Peringatan{"mtbs-merah", "Ada klasifikasi MTBS merah: pilih rencana tindak lanjut Rujuk ke FKRTL atau Rujuk ke rawat inap (bagan MTBS: rujuk segera setelah tindakan pra-rujukan).", "akhir"})
	}
	return w
}

// UmurHari menghitung umur dalam hari penuh; -1 bila tanggal lahir tidak diketahui.
func UmurHari(p loket.Pasien, now time.Time) int {
	if p.TglLahir.IsZero() {
		return -1
	}
	lahir := time.Date(p.TglLahir.Year(), p.TglLahir.Month(), p.TglLahir.Day(), 0, 0, 0, 0, loket.WIB)
	h := now.In(loket.WIB)
	return int(time.Date(h.Year(), h.Month(), h.Day(), 0, 0, 0, 0, loket.WIB).Sub(lahir).Hours() / 24)
}

// Kunjungan neonatal (Pedoman Kerja Pustu 2024 hlm. 116–117): KN1 usia 6–48 jam, KN2 usia 3–7 hari, KN3 usia 8–28 hari.
var KunjunganNeonatal = []string{"KN1", "KN2", "KN3"}

// SaranKN menyarankan kunjungan neonatal menurut umur hari; kosong di luar 0–28 hari atau umur tidak diketahui.
func SaranKN(hari int) string {
	switch {
	case hari >= 0 && hari <= 2:
		return "KN1"
	case hari >= 3 && hari <= 7:
		return "KN2"
	case hari >= 8 && hari <= 28:
		return "KN3"
	}
	return ""
}
