package rajal

import (
	"fmt"
	"io/fs"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Skrining PTM dewasa dan lansia di Pustu (Pedoman Kerja Pustu 2024, Bab C.4 hlm. 217–232). Tiga skrining utama
// (obesitas, hipertensi, diabetes) dihitung dari pengukuran memakai ambang CKG yang sama (data/klinis/ambang-ckg.csv).
// Skrining lain dicatat nakes sebagai hasil (normal, tindak lanjut, dirujuk, tidak dilakukan); aplikasi tidak menafsirkan
// kuesionernya. Lansia ditambah skrining geriatri SKILAS dan AKS (internal/lansia).

// SkriningPTM adalah satu butir skrining pada paket layanan dewasa dan lansia.
type SkriningPTM struct {
	Kode, Label, Jenis, Sumber string
	Halaman                    int
}

// Jenis butir skrining PTM.
const (
	PTMUkur  = "ukur"  // hasil dihitung dari pengukuran
	PTMCatat = "catat" // hasil dicatat nakes
)

// OpsiPTM adalah pilihan hasil butir skrining yang dicatat nakes.
var OpsiPTM = []string{"Normal", "Perlu tindak lanjut", "Dirujuk ke Puskesmas", "Tidak dilakukan"}

func loadPTM(fsys fs.FS) ([]SkriningPTM, error) {
	rows, err := readCSV(fsys, "data/klinis/ptm-skrining.csv")
	if err != nil {
		return nil, err
	}
	out := make([]SkriningPTM, 0, len(rows))
	ada := map[string]bool{}
	for _, r := range rows {
		var hal int
		if _, err := fmt.Sscanf(r["halaman"], "%d", &hal); err != nil || r["kode"] == "" || r["label"] == "" ||
			ada[r["kode"]] || (r["jenis"] != PTMUkur && r["jenis"] != PTMCatat) {
			return nil, fmt.Errorf("ptm-skrining.csv: baris %q tidak valid", r["kode"])
		}
		ada[r["kode"]] = true
		out = append(out, SkriningPTM{Kode: r["kode"], Label: r["label"], Jenis: r["jenis"], Sumber: r["sumber"], Halaman: hal})
	}
	return out, nil
}

// KodePTM mengembalikan seluruh isian bagian PTM (daftar putih penyimpanan).
func (c *Catalog) KodePTM() []string {
	out := []string{"lp", "td_sis2", "td_dia2", "gds", "gds2", "gdp", "ptm_catatan"}
	for _, s := range c.PTM {
		if s.Jenis == PTMCatat {
			out = append(out, "ptm_"+s.Kode)
		}
	}
	out = append(out, c.KodeFaktorPTM()...)
	return append(out, c.KodeMataTelinga()...)
}

// LayananPTMLansia menyatakan kunjungan memakai layanan PTM dewasa atau Lansia di Pustu.
func LayananPTMLansia(k loket.Kunjungan) bool {
	return k.Layanan == loket.LayananPTM || k.Layanan == loket.LayananLansia
}

// PTMAktif menyatakan bagian skrining PTM dipakai: layanan PTM atau Lansia di Pustu, atau sub-layanan "Skrining PTM"
// yang dicentang pada Kunjungan Sehat (Puskesmas maupun Pustu).
func PTMAktif(k loket.Kunjungan, e Encounter) bool {
	return LayananPTMLansia(k) || contains(e.Multi["layanan"], SubLayananPTM)
}

// SubLayananPTM adalah nilai sub-layanan Kunjungan Sehat untuk skrining PTM dewasa dan lansia.
const SubLayananPTM = "ptm"

// HasilPTM memilih hasil pengukuran yang relevan untuk skrining PTM (IMT, lingkar perut, tekanan darah, gula darah).
func (c *Catalog) HasilPTM(f map[string]string, jk string) []HasilCKG {
	var out []HasilCKG
	for _, h := range c.KlasifikasiCKG(f, jk) {
		switch h.Pemeriksaan {
		case "Indeks massa tubuh", "Lingkar perut", "Tekanan darah", "Gula darah sewaktu", "Gula darah puasa":
			out = append(out, h)
		}
	}
	return out
}

// perluGDS menyatakan gula darah wajib diperiksa: umur di atas 40 tahun, atau umur 18–40 tahun dengan obesitas
// dan/atau hipertensi (Pedoman Kerja Pustu 2024 hlm. 231).
func (c *Catalog) perluGDS(f map[string]string, jk string, umur int) bool {
	if umur > 40 {
		return true
	}
	for _, h := range c.HasilPTM(f, jk) {
		switch {
		case h.Pemeriksaan == "Indeks massa tubuh" && strings.HasPrefix(h.Hasil, "Obesitas"):
			return true
		case h.Pemeriksaan == "Lingkar perut" && h.Abnormal:
			return true
		case h.Pemeriksaan == "Tekanan darah" && strings.HasPrefix(h.Hasil, "Hipertensi"):
			return true
		}
	}
	return false
}

// SyaratSelesaiPTM mengembalikan alasan skrining PTM belum boleh diselesaikan: pengukuran dasar, gula darah bila
// diwajibkan menurut sasaran, dan untuk lansia SKILAS dan AKS lengkap.
func (c *Catalog) SyaratSelesaiPTM(f map[string]string, jk string, umur int) []string {
	var out []string
	if _, ok := Persepuluhan(f["tb"]); !ok {
		out = append(out, "Tinggi badan belum diisi.")
	}
	if _, ok := Persepuluhan(f["bb"]); !ok {
		out = append(out, "Berat badan belum diisi.")
	}
	if _, ok := Persepuluhan(f["lp"]); !ok {
		out = append(out, "Lingkar perut belum diisi.")
	}
	switch _, _, ulang, ok := TDDipakai(f); {
	case !ok && ulang:
		out = append(out, "Tekanan darah pertama ≥140/90 mmHg: ukur ulang setelah 3–5 menit dan isi pengukuran kedua.")
	case !ok:
		out = append(out, "Tekanan darah belum diisi.")
	}
	_, gdsUlang, gdsOk := GDSDipakai(f)
	switch {
	case !gdsOk && gdsUlang:
		out = append(out, "GDS pertama ≥140 mg/dL: periksa ulang setelah 30 menit–1 jam dan isi hasilnya.")
	case !gdsOk && strings.TrimSpace(f["gdp"]) == "" && c.perluGDS(f, jk, umur):
		out = append(out, "Gula darah wajib diperiksa (umur di atas 40 tahun, atau 18–40 tahun dengan obesitas dan/atau hipertensi).")
	}
	if umur >= 60 {
		g := c.Geriatri(f)
		if !g.SKILASLengkap {
			out = append(out, "Skrining geriatri SKILAS belum dijawab lengkap.")
		}
		if !g.AKSLengkap {
			out = append(out, "Skrining aktivitas sehari-hari (AKS) belum dinilai lengkap.")
		}
	}
	return out
}
