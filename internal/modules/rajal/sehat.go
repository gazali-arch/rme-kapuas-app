package rajal

import (
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Mode Kunjungan Sehat (PRD 4.A.2): layar ringkas satu halaman tanpa diagnosis sakit: TTV dasar, antropometri,
// lalu sub-layanan imunisasi, ANC, KB, dan konseling. Surat keterangan menyusul.

// Vaksin adalah satu vaksin program imunisasi. Kode adalah kode internal, bukan KFA/CVX.
type Vaksin struct{ Kode, Nama, Sasaran string }

// LayananSehat adalah sub-layanan yang dapat dipilih pada Kunjungan Sehat.
var LayananSehat = []Pilihan{
	{Nilai: "imunisasi", Label: "Imunisasi"},
	{Nilai: "anc", Label: "ANC (pemeriksaan kehamilan)"},
	{Nilai: "kb", Label: "KB"},
	{Nilai: "konseling", Label: "Konseling"},
}

// MetodeKB adalah pilihan metode kontrasepsi.
var MetodeKB = []string{"Pil", "Suntik 1 bulan", "Suntik 3 bulan", "Implan", "IUD", "Kondom", "MOW", "MOP"}

// ModeSehat menyatakan apakah kunjungan memakai layar Kunjungan Sehat.
func ModeSehat(k loket.Kunjungan) bool { return k.Jenis == "Sehat" }

func loadVaksin(fsys fs.FS) ([]Vaksin, error) {
	rows, err := readCSV(fsys, "data/klinis/vaksin-program.csv")
	if err != nil {
		return nil, err
	}
	out := make([]Vaksin, 0, len(rows))
	for _, r := range rows {
		if r["kode"] == "" || r["nama"] == "" {
			return nil, fmt.Errorf("vaksin-program.csv: kode dan nama wajib")
		}
		out = append(out, Vaksin{Kode: r["kode"], Nama: r["nama"], Sasaran: r["sasaran"]})
	}
	return out, nil
}

// Vaksin mengembalikan vaksin menurut kode.
func (c *Catalog) VaksinByKode(kode string) (Vaksin, bool) {
	for _, v := range c.Vaksin {
		if v.Kode == kode {
			return v, true
		}
	}
	return Vaksin{}, false
}

// ValidasiSehat memeriksa isian Kunjungan Sehat: tanda vital dan antropometri (rentang wajar), lalu isian wajib tiap
// sub-layanan yang dipilih. Imunisasi wajib nomor batch/lot dan tanggal kedaluwarsa vaksin (PRD 4.A.2); vaksin yang
// sudah kedaluwarsa pada hari layanan ditolak.
func (c *Catalog) ValidasiSehat(f map[string]string, layanan []string, hari time.Time) map[string]string {
	out := Validasi(f)
	if contains(layanan, "imunisasi") {
		if _, ok := c.VaksinByKode(f["imun_vaksin"]); !ok {
			out["imun_vaksin"] = "Pilih vaksin yang diberikan."
		}
		if len(strings.TrimSpace(f["imun_batch"])) < 3 {
			out["imun_batch"] = "Nomor batch/lot vaksin wajib diisi (lihat label vial)."
		}
		ed := strings.TrimSpace(f["imun_ed"])
		switch t, err := time.Parse("2006-01-02", ed); {
		case ed == "":
			out["imun_ed"] = "Tanggal kedaluwarsa vaksin wajib diisi."
		case err != nil:
			out["imun_ed"] = "Tanggal kedaluwarsa tidak valid."
		case t.Before(time.Date(hari.Year(), hari.Month(), hari.Day(), 0, 0, 0, 0, time.UTC)):
			out["imun_ed"] = "Vaksin sudah kedaluwarsa. Jangan diberikan; ganti dengan vial lain."
		}
	}
	if contains(layanan, "kb") && !contains(MetodeKB, f["kb_metode"]) {
		out["kb_metode"] = "Pilih metode KB."
	}
	if contains(layanan, "konseling") && strings.TrimSpace(f["konseling_topik"]) == "" {
		out["konseling_topik"] = "Tulis topik konseling."
	}
	if contains(layanan, "anc") && strings.TrimSpace(f["anc_uk"]) == "" {
		out["anc_uk"] = "Usia kehamilan (minggu) wajib diisi."
	}
	return out
}

// SyaratSelesaiSehat mengembalikan alasan pemeriksaan sehat belum boleh diselesaikan. Berbeda dengan peringatan
// kesiapan bridging (lunak), syarat ini menyangkut keselamatan dan kelengkapan layanan sehingga wajib dipenuhi.
func (c *Catalog) SyaratSelesaiSehat(e Encounter, hari time.Time) []string {
	var out []string
	if len(e.Multi["layanan"]) == 0 {
		out = append(out, "Pilih minimal satu layanan yang diberikan.")
	}
	errs := c.ValidasiSehat(e.Fields, e.Multi["layanan"], hari)
	for _, k := range []string{"imun_vaksin", "imun_batch", "imun_ed", "anc_uk", "kb_metode", "konseling_topik"} {
		if m := errs[k]; m != "" {
			out = append(out, m)
		}
	}
	return out
}
