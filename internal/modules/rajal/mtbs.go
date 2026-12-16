package rajal

import (
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// MTBS di Pustu (Pedoman Kerja Pustu 2024 hlm. 116–118 dan 133–161; struktur data dari Postman SATUSEHAT "12. Use Case -
// MTBS Prioritas"). Bagan MTBS (pohon klasifikasi) tidak ada di repo referensi, jadi aplikasi TIDAK menetapkan klasifikasi:
// nakes yang memeriksa dengan bagan MTBS mencatat domain yang diperiksa, klasifikasi menurut bagan, dan warnanya (merah,
// kuning, hijau). Warna merah memicu peringatan rujuk segera ke Puskesmas.

// DomainMTBS adalah satu bagian pemeriksaan MTBS atau MTBM (bayi muda).
type DomainMTBS struct {
	Kode, Kelompok, Nama, Contoh, Sumber string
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
	return out, nil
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
func (c *Catalog) PeringatanMTBS(e Encounter, kelompok string) []Peringatan {
	var w []Peringatan
	f := e.Fields
	diperiksa, merah := 0, 0
	for _, d := range c.DomainKelompok(kelompok) {
		if f["mtbs_"+d.Kode+"_ada"] != "ya" {
			continue
		}
		diperiksa++
		klas, warna := strings.TrimSpace(f["mtbs_"+d.Kode+"_klas"]), f["mtbs_"+d.Kode+"_warna"]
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
	if merah > 0 && f["rtl"] != RTLRujukPuskesmas {
		w = append(w, Peringatan{"mtbs-merah", "Ada klasifikasi MTBS merah: pilih rencana tindak lanjut Rujuk ke Puskesmas (stabilisasi pra-rujukan sesuai kewenangan).", "akhir"})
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
