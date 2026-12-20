package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
)

// Padanan bagian TB ke terminologi SATUSEHAT (Lampiran Terminologi Tuberkulosis, disunting 8 September 2024), dari
// data/klinis/tb-kode-satusehat.csv. Dipakai nanti pada bridging (SATUSEHAT atau SITB); layar TB tidak berubah.
// Aplikasi hanya mencatat sementara pasien TB; pilihan kode di sini tidak menetapkan diagnosis, klasifikasi, atau paduan OAT.

// KodeTBSatusehat adalah satu pilihan berkode pada lampiran TB. TeksLampiran disalin dari lampiran (padanan bahasa
// Inggris dan keterangan Indonesia tidak dipisah). KunciApp terisi bila pilihan itu sama dengan satu pilihan isian TB di
// aplikasi (Opsi*TB pada tb.go).
type KodeTBSatusehat struct {
	Kelompok, Sistem, Kode, TeksLampiran, KunciApp string
	Tabel                                          int
}

func loadKodeTB(fsys fs.FS) ([]KodeTBSatusehat, error) {
	const nama = "tb-kode-satusehat.csv"
	rows, err := readCSV(fsys, "data/klinis/"+nama)
	if err != nil {
		return nil, err
	}
	// Setiap kunci_app harus salah satu pilihan isian TB yang sekarang dipakai layar, agar padanan tidak menyimpang.
	pilihan := map[string][]string{
		"riwayat_pengobatan_tb":  OpsiRiwayatTB,
		"jenis_pemeriksaan":      OpsiPeriksaTB,
		"hasil_mikroskopis":      OpsiHasilBTA,
		"hasil_akhir_pengobatan": OpsiHasilAkhirTB,
	}
	out := make([]KodeTBSatusehat, 0, len(rows))
	ada := map[string]bool{}
	dipakai := map[string]bool{}
	for _, r := range rows {
		tabel, errTabel := strconv.Atoi(r["tabel_lampiran"])
		x := KodeTBSatusehat{Kelompok: r["kelompok"], Sistem: r["sistem_satusehat"], Kode: r["kode_satusehat"],
			TeksLampiran: r["teks_lampiran"], KunciApp: r["kunci_app"], Tabel: tabel}
		kunci := x.Kelompok + "|" + x.Kode
		if x.Kelompok == "" || x.Sistem == "" || x.Kode == "" || x.TeksLampiran == "" || errTabel != nil || ada[kunci] {
			return nil, fmt.Errorf("%s: baris %q tidak valid", nama, x.Kode)
		}
		if x.KunciApp != "" {
			if !contains(pilihan[x.Kelompok], x.KunciApp) || dipakai[x.Kelompok+"|"+x.KunciApp] {
				return nil, fmt.Errorf("%s: kunci_app %q pada %q tidak dikenal atau ganda", nama, x.KunciApp, x.Kode)
			}
			dipakai[x.Kelompok+"|"+x.KunciApp] = true
		}
		ada[kunci] = true
		out = append(out, x)
	}
	return out, nil
}

// KodePilihanTB mengembalikan semua pilihan berkode dalam satu kelompok (misalnya "paduan_pengobatan").
func (c *Catalog) KodePilihanTB(kelompok string) []KodeTBSatusehat {
	var out []KodeTBSatusehat
	for _, x := range c.TBKode {
		if x.Kelompok == kelompok {
			out = append(out, x)
		}
	}
	return out
}

// KodeTBDariPilihan mengembalikan kode SATUSEHAT untuk satu pilihan isian TB di aplikasi (misalnya kelompok
// "hasil_akhir_pengobatan", pilihan "Sembuh"). ok=false bila pilihan itu tidak punya padanan satu lawan satu.
func (c *Catalog) KodeTBDariPilihan(kelompok, pilihan string) (KodeTBSatusehat, bool) {
	for _, x := range c.TBKode {
		if x.Kelompok == kelompok && x.KunciApp != "" && x.KunciApp == pilihan {
			return x, true
		}
	}
	return KodeTBSatusehat{}, false
}
