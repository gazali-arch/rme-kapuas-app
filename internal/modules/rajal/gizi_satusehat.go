package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
)

// Padanan asuhan gizi ke terminologi SATUSEHAT (Lampiran Terminologi Gizi, disunting 19 November 2024).
// Dua berkas: gizi-interpretasi-satusehat.csv (rentang angka: skor skrining, LiLA, IMT, lingkar pinggang, berat badan
// menurut umur, IMT sebelum hamil) dan gizi-kode-satusehat.csv (pilihan berkode: diagnosis gizi, diet, riwayat, dan
// lainnya). Keduanya hanya dipakai pada bridging SATUSEHAT (belum aktif); layar asuhan gizi tidak berubah.
// Satuan nilai pada rentang: skor bulat, kg/m2 dan cm persepuluhan (IMT 18,5 = 185), {Zscore} dikali 100 (-3,01 = -301).

// InterpretasiGiziSatusehat mencari rentang SATUSEHAT untuk satu hasil pengukuran gizi.
func (c *Catalog) InterpretasiGiziSatusehat(parameter, jk string, nilai int) (InterpretasiSatusehat, bool) {
	return cariInterpretasi(c.GiziInterpretasi, parameter, jk, nilai)
}

// KodeGiziSatusehat adalah satu pilihan berkode pada lampiran gizi. TeksLampiran disalin apa adanya dari lampiran
// (padanan bahasa Inggris dan keterangan Indonesia tidak dipisah). KodeIDNT terisi untuk diagnosis gizi (NI, NC, NB, NO).
// KunciApp terisi bila pilihan itu sama dengan kategori di data aplikasi (kategori kenaikan berat badan hamil).
type KodeGiziSatusehat struct {
	Kelompok, Sistem, Kode, KodeIDNT, TeksLampiran, KunciApp string
	Tabel                                                    int
}

func loadKodeGizi(fsys fs.FS, kenaikan []KenaikanBBHamil) ([]KodeGiziSatusehat, error) {
	const nama = "gizi-kode-satusehat.csv"
	rows, err := readCSV(fsys, "data/klinis/"+nama)
	if err != nil {
		return nil, err
	}
	kategori := map[string]bool{}
	for _, k := range kenaikan {
		kategori[k.Kategori] = true
	}
	out := make([]KodeGiziSatusehat, 0, len(rows))
	ada := map[string]bool{}
	for _, r := range rows {
		tabel, errTabel := strconv.Atoi(r["tabel_lampiran"])
		x := KodeGiziSatusehat{Kelompok: r["kelompok"], Sistem: r["sistem_satusehat"], Kode: r["kode_satusehat"],
			KodeIDNT: r["kode_idnt"], TeksLampiran: r["teks_lampiran"], KunciApp: r["kunci_app"], Tabel: tabel}
		kunci := x.Kelompok + "|" + x.Kode
		if x.Kelompok == "" || x.Sistem == "" || x.Kode == "" || x.TeksLampiran == "" || errTabel != nil || ada[kunci] ||
			(x.KunciApp != "" && !kategori[x.KunciApp]) {
			return nil, fmt.Errorf("%s: baris %q tidak valid", nama, x.Kode)
		}
		ada[kunci] = true
		out = append(out, x)
	}
	return out, nil
}

// KodePilihanGizi mengembalikan semua pilihan berkode dalam satu kelompok (misalnya "masalah_gizi" atau "jenis_diet").
func (c *Catalog) KodePilihanGizi(kelompok string) []KodeGiziSatusehat {
	var out []KodeGiziSatusehat
	for _, x := range c.GiziKode {
		if x.Kelompok == kelompok {
			out = append(out, x)
		}
	}
	return out
}

// KodeKenaikanBBHamil mengembalikan kode SATUSEHAT target kenaikan berat badan hamil untuk satu kategori IMT
// sebelum hamil (Kurus, Normal, Gemuk, Obesitas) menurut data/klinis/kenaikan-bb-hamil.csv.
func (c *Catalog) KodeKenaikanBBHamil(kategori string) (KodeGiziSatusehat, bool) {
	for _, x := range c.GiziKode {
		if x.Kelompok == "target_kenaikan_bb_hamil" && x.KunciApp == kategori {
			return x, true
		}
	}
	return KodeGiziSatusehat{}, false
}
