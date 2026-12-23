// Paket spm berisi inti ekspor bukti validasi SPM (AGENTS.md 3.2, PRD): tipe baris berdaftar putih, pseudonim HMAC,
// penyamaran indikator sensitif, audit gagal-tertutup, dan pemuatan kunci. Paket ini tidak punya rute HTTP dan tidak
// mengambil data pasien; pemanggil menyuplai baris sumber.
package spm

import "fmt"

// Indikator adalah satu dari 12 jenis pelayanan dasar SPM. Kode sama dengan kunci di konfigurasi.DaftarTargetAwal.
type Indikator struct {
	Kode     string
	Singkat  string // kode pendek untuk pseudonim
	Sensitif bool
}

// daftarIndikator harus sama dengan 12 entri spm_* di konfigurasi.DaftarTargetAwal (dijaga oleh tes).
var daftarIndikator = []Indikator{
	{"spm_ibu_hamil", "IBH", false},
	{"spm_ibu_bersalin", "IBS", false},
	{"spm_bayi_baru_lahir", "BBL", false},
	{"spm_balita", "BLT", false},
	{"spm_usia_pendidikan_dasar", "UPD", false},
	{"spm_usia_produktif", "UPR", false},
	{"spm_usia_lanjut", "ULN", false},
	{"spm_hipertensi", "HT", false},
	{"spm_diabetes_melitus", "DM", false},
	{"spm_odgj_berat", "ODGJ", true},
	{"spm_terduga_tb", "TB", true},
	{"spm_risiko_hiv", "HIV", true},
}

// DaftarIndikator mengembalikan salinan daftar 12 indikator.
func DaftarIndikator() []Indikator { return append([]Indikator(nil), daftarIndikator...) }

// CariIndikator mencari indikator menurut kode; galat bila tidak dikenal.
func CariIndikator(kode string) (Indikator, error) {
	for _, i := range daftarIndikator {
		if i.Kode == kode {
			return i, nil
		}
	}
	return Indikator{}, fmt.Errorf("spm: indikator %q tidak dikenal", kode)
}
