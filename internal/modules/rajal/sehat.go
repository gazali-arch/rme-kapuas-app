package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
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
	{Nilai: "nifas", Label: "Nifas (KF)"},
	{Nilai: "neonatal", Label: "Neonatal (KN1–KN3)"},
	{Nilai: "kb", Label: "KB"},
	{Nilai: SubLayananPTM, Label: "Skrining PTM (dewasa dan lansia)"},
	{Nilai: SubLayananKR, Label: "Kunjungan rumah"},
	{Nilai: SubLayananUBM, Label: "Upaya berhenti merokok (UBM)"},
	{Nilai: "konseling", Label: "Konseling"},
}

// MetodeKB adalah pilihan metode kontrasepsi.
var MetodeKB = []string{"Pil", "Suntik 1 bulan", "Suntik 3 bulan", "Implan", "IUD", "Kondom", "MOW", "MOP"}

// Pilihan isian ANC, nifas, dan KB (Buku KIA 2024, Pedoman Kerja Pustu 2024). Kode KF mengikuti data/poned/pilihan.csv.
var (
	KunjunganANC    = []string{"K1", "K2", "K3", "K4", "K5", "K6"}
	KunjunganNifas  = []string{"KF1", "KF2", "KF3", "KF4"}
	PresentasiJanin = []string{"Kepala", "Bokong", "Lintang", "Belum teraba"}
	StatusT         = []string{"T0", "T1", "T2", "T3", "T4", "T5"}
	RekomendasiANC  = []string{"ANC dilanjutkan di FKTP", "Rujuk untuk konsultasi", "Rujuk ANC/persalinan di rumah sakit"}
	KunjunganKB     = []string{"Peserta baru", "Kunjungan ulang", "Ganti cara"}
	// MetodeKBTindakan: metode dengan tindakan medis yang wajib persetujuan tindakan tertulis (informed consent).
	MetodeKBTindakan = []string{"Implan", "IUD", "MOW", "MOP"}
	LokhiaNifas      = []string{"Rubra (merah)", "Sanguinolenta (merah kecokelatan)", "Serosa (kekuningan)", "Alba (putih)", "Tidak normal (berbau/banyak)"}
)

// ButirKIA adalah satu butir layanan ANC atau nifas yang dicentang petugas.
type ButirKIA struct{ Kode, Label, Sumber string }

func loadButir(fsys fs.FS, name string) ([]ButirKIA, error) {
	rows, err := readCSV(fsys, name)
	if err != nil {
		return nil, err
	}
	out := make([]ButirKIA, 0, len(rows))
	for _, r := range rows {
		if r["kode"] == "" || r["label"] == "" {
			return nil, fmt.Errorf("%s: kode dan label wajib", name)
		}
		out = append(out, ButirKIA{Kode: r["kode"], Label: r["label"], Sumber: r["sumber"]})
	}
	return out, nil
}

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
	if contains(layanan, SubLayananUBM) {
		for k, m := range c.ValidasiUBM(f, hari) {
			out[k] = m
		}
	}
	if contains(layanan, "imunisasi") {
		for k, m := range c.ValidasiKIPI(f, hari) {
			out[k] = m
		}
	}
	if contains(layanan, "kb") {
		if !contains(MetodeKB, f["kb_metode"]) {
			out["kb_metode"] = "Pilih metode KB."
		}
		if !contains(KunjunganKB, f["kb_kunjungan"]) {
			out["kb_kunjungan"] = "Pilih jenis kunjungan KB."
		}
		if contains(MetodeKBTindakan, f["kb_metode"]) && f["kb_ic"] != "ya" {
			out["kb_ic"] = "Metode " + f["kb_metode"] + " wajib persetujuan tindakan tertulis (informed consent) yang ditandatangani."
		}
	}
	if contains(layanan, "nifas") && !contains(KunjunganNifas, f["nifas_kf"]) {
		out["nifas_kf"] = "Pilih kunjungan nifas KF1–KF4."
	}
	if contains(layanan, "neonatal") && !contains(KunjunganNeonatal, f["neo_kn"]) {
		out["neo_kn"] = "Pilih kunjungan neonatal KN1–KN3."
	}
	for k, m := range c.ValidasiIsianKIA(f, hari) {
		out[k] = m
	}
	if contains(layanan, "konseling") && strings.TrimSpace(f["konseling_topik"]) == "" {
		out["konseling_topik"] = "Tulis topik konseling."
	}
	if contains(layanan, "anc") {
		if strings.TrimSpace(f["anc_uk"]) == "" {
			out["anc_uk"] = "Usia kehamilan (minggu) wajib diisi."
		} else if !angkaAntara(f["anc_uk"], 1, 45) {
			out["anc_uk"] = "Usia kehamilan 1–45 minggu."
		}
		if !contains(KunjunganANC, f["anc_kunjungan"]) {
			out["anc_kunjungan"] = "Pilih kunjungan ANC K1–K6."
		}
		if v := f["anc_tfu"]; v != "" && !angkaAntara(v, 1, 50) {
			out["anc_tfu"] = "Tinggi fundus 1–50 cm."
		}
		if v := f["anc_djj"]; v != "" && !angkaAntara(v, 60, 220) {
			out["anc_djj"] = "Denyut jantung janin 60–220 kali/menit."
		}
		if v := f["anc_ttd"]; v != "" && !angkaAntara(v, 0, 120) {
			out["anc_ttd"] = "Jumlah Tablet Tambah Darah 0–120."
		}
		for k, m := range validasiANCTambahan(f, hari) {
			out[k] = m
		}
		for k, m := range c.validasiANCKode(f) {
			out[k] = m
		}
	}
	return out
}

const syaratPilihLayanan = "Pilih minimal satu layanan yang diberikan."

// SyaratSelesaiSehat mengembalikan alasan pemeriksaan sehat belum boleh diselesaikan. Berbeda dengan peringatan
// kesiapan bridging (lunak), syarat ini menyangkut keselamatan dan kelengkapan layanan sehingga wajib dipenuhi.
func (c *Catalog) SyaratSelesaiSehat(e Encounter, hari time.Time) []string {
	var out []string
	if len(e.Multi["layanan"]) == 0 {
		out = append(out, syaratPilihLayanan)
	}
	errs := c.ValidasiSehat(e.Fields, e.Multi["layanan"], hari)
	for _, k := range []string{"imun_vaksin", "imun_batch", "imun_ed", "anc_uk", "anc_kunjungan", "anc_tfu", "anc_djj", "anc_ttd",
		"nifas_kf", "neo_kn", "kb_metode", "kb_kunjungan", "kb_ic", "konseling_topik"} {
		if m := errs[k]; m != "" {
			out = append(out, m)
		}
	}
	return out
}

// angkaAntara menyatakan teks adalah bilangan bulat dalam rentang [lo, hi].
func angkaAntara(v string, lo, hi int) bool {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	return err == nil && n >= lo && n <= hi
}

// RisikoK1Pustu menyatakan ANC K1 dicatat di Pustu: ibu perlu dirujuk ke dokter Puskesmas untuk K1 lengkap
// (Pedoman Kerja Pustu 2024 hlm. 42; keputusan Zali Desember 2026: K1 boleh dicatat di Pustu dengan pengingat).
func RisikoK1Pustu(k loket.Kunjungan, f map[string]string) bool {
	return k.TitikLayanan != "" && f["anc_kunjungan"] == "K1"
}
