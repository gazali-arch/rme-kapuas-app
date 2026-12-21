package rajal

import (
	"strings"
	"time"
)

// Pencatatan KIPI (kejadian ikutan pasca imunisasi) pada layanan imunisasi Kunjungan Sehat, menurut Postman SATUSEHAT
// Imunisasi ("Imunisasi Disertai dengan KIPI oleh Nakes" dan "oleh Pasien": Immunization.reaction dengan Observation
// LOINC 31044-1). Gejala dipilih dari data/klinis/kipi-gejala-satusehat.csv (Lampiran Terminologi Imunisasi, Lampiran 5).
// Aplikasi hanya mencatat; penilaian kausalitas dan pelaporan surveilans KIPI dilakukan sesuai pedoman program.

// Isian KIPI.
const (
	FKIPI       = "imun_kipi"
	FKIPIWaktu  = "imun_kipi_waktu"
	FKIPIKet    = "imun_kipi_ket"
	FKIPIGejala = "imun_kipi_gejala" // isian ganda (Multi)
)

// Pilihan status KIPI. "Terpantau nakes" dan "Dilaporkan pasien" sejajar dengan Immunization.reaction.reported false dan true.
const (
	KIPITidak     = "Tidak ada KIPI"
	KIPINakes     = "KIPI terpantau nakes"
	KIPIDilapor   = "KIPI dilaporkan pasien atau keluarga"
	maksKetKIPI   = 300
	formatWaktuKI = "2006-01-02T15:04"
)

// OpsiKIPI adalah pilihan status KIPI.
var OpsiKIPI = []string{KIPITidak, KIPINakes, KIPIDilapor}

// KIPIDilaporkanPasien menyatakan nilai Immunization.reaction.reported untuk status KIPI (true bila dilaporkan pasien).
func KIPIDilaporkanPasien(status string) bool { return status == KIPIDilapor }

// kipiAda menyatakan status KIPI mencatat adanya kejadian.
func kipiAda(status string) bool { return status == KIPINakes || status == KIPIDilapor }

// ValidasiKIPI memeriksa isian KIPI (galat per isian). hari adalah hari layanan; waktu KIPI tidak boleh di masa depan.
func (c *Catalog) ValidasiKIPI(f map[string]string, hari time.Time) map[string]string {
	out := map[string]string{}
	status := strings.TrimSpace(f[FKIPI])
	if status != "" && !contains(OpsiKIPI, status) {
		out[FKIPI] = "Status KIPI: pilih salah satu dari daftar."
	}
	if !kipiAda(status) && out[FKIPI] == "" && strings.TrimSpace(f[FKIPIWaktu]) != "" {
		out[FKIPIWaktu] = "Waktu KIPI diisi, tetapi status KIPI bukan KIPI terpantau atau dilaporkan."
	}
	if v := strings.TrimSpace(f[FKIPIWaktu]); v != "" && out[FKIPIWaktu] == "" {
		t, err := time.Parse(formatWaktuKI, v)
		akhirHari := time.Date(hari.Year(), hari.Month(), hari.Day(), 23, 59, 0, 0, time.UTC)
		switch {
		case err != nil:
			out[FKIPIWaktu] = "Waktu KIPI: isi tanggal dan jam dengan benar."
		case t.After(akhirHari):
			out[FKIPIWaktu] = "Waktu KIPI tidak boleh di masa depan."
		}
	}
	if len([]rune(strings.TrimSpace(f[FKIPIKet]))) > maksKetKIPI {
		out[FKIPIKet] = "Keterangan KIPI: paling banyak 300 karakter."
	}
	return out
}

// PeringatanKIPI memberi peringatan lunak untuk KIPI: gejala di luar daftar atau dipilih tanpa status KIPI, kelengkapan gejala
// dan waktu, serta pengingat pelaporan.
func (c *Catalog) PeringatanKIPI(e Encounter) []Peringatan {
	if !contains(e.Multi["layanan"], "imunisasi") {
		return nil
	}
	var w []Peringatan
	for _, g := range e.Multi[FKIPIGejala] {
		if _, ok := c.GejalaKIPIDariKode(g); !ok {
			w = append(w, Peringatan{"kipi-gejala-asing", "KIPI: ada gejala yang tidak ada di daftar SATUSEHAT.", "sehat"})
			break
		}
	}
	if !kipiAda(e.Fields[FKIPI]) {
		if len(e.Multi[FKIPIGejala]) > 0 {
			w = append(w, Peringatan{"kipi-status", "KIPI: gejala dipilih, tetapi status KIPI belum dipilih sebagai terpantau atau dilaporkan.", "sehat"})
		}
		return w
	}
	if len(e.Multi[FKIPIGejala]) == 0 || strings.TrimSpace(e.Fields[FKIPIWaktu]) == "" {
		w = append(w, Peringatan{"kipi-lengkap", "KIPI: gejala dan waktu kejadian belum lengkap (diperlukan untuk SATUSEHAT Imunisasi).", "sehat"})
	}
	w = append(w, Peringatan{"kipi-lapor", "KIPI tercatat: tangani dan laporkan sesuai pedoman surveilans KIPI.", "sehat"})
	return w
}

// pilihanKIPI menyusun pilihan gejala KIPI untuk templat (kode SATUSEHAT sebagai nilai, keterangan Indonesia sebagai label).
func (c *Catalog) pilihanKIPI(terpilih []string) []Pilihan {
	out := make([]Pilihan, 0, len(c.KIPIGejala))
	for _, g := range c.KIPIGejala {
		out = append(out, Pilihan{Nilai: g.Kode, Label: g.Keterangan, On: contains(terpilih, g.Kode)})
	}
	return out
}
