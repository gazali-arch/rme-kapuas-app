package laporan

import (
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/reporting"
)

// RanapF10 adalah ringkasan satu episode rawat inap untuk Formulir 10 bagian II (tanpa isi klinis lain).
type RanapF10 struct {
	PasienID  string
	Masuk     time.Time
	Keluar    time.Time // nol bila masih dirawat
	CaraKode  string    // kode cara pulang (data/ranap/pilihan.csv)
	Kebidanan bool
	Dx        []string // kode ICD-10 diagnosis masuk dan pulang
	HariRawat int      // lama dirawat bila sudah pulang
}

// Kunci sumber Formulir 10 bagian II (data/laporan/formulir-10.csv).
const (
	f10RanapPasien    = "ranap_pasien"
	f10RanapKebidanan = "ranap_kebidanan"
	f10RanapBalita    = "ranap_balita"
	f10RanapCedera    = "ranap_cedera"
	f10RanapPTM       = "ranap_ptm"
	f10RanapSembuh    = "ranap_sembuh"
	f10RanapHari      = "ranap_hari"
	// caraSembuh adalah kode cara pulang yang dihitung pada II.6.
	caraSembuh = "SEMBUH"
)

func init() {
	for _, k := range []string{f10RanapPasien, f10RanapKebidanan, f10RanapBalita, f10RanapCedera, f10RanapPTM, f10RanapSembuh, f10RanapHari} {
		sumberF10[k] = true
	}
}

// cedera menyatakan kategori ICD-10 bab XIX cedera, keracunan, dan akibat sebab luar (S00–T98).
func cedera(kat string) bool { return kat >= "S00" && kat <= "T98" }

// balitaSaat menyatakan pasien berumur kurang dari 5 tahun pada waktu t.
func balitaSaat(p loket.Pasien, t time.Time) bool {
	if p.TglLahir.IsZero() {
		return p.UmurPerkiraan > 0 && p.UmurPerkiraan < 5
	}
	return p.TglLahir.AddDate(5, 0, 0).After(t)
}

// hitungRanapF10 menghitung baris II.1–II.7 untuk lingkup dan bulan. II.1–II.5 dari pasien yang masuk pada bulan
// itu; II.6–II.7 dari pasien yang pulang pada bulan itu.
func (h *Handler) hitungRanapF10(l Lingkup, awal, akhir time.Time, tambah func(k string, baru, lama int)) {
	if h.DataRanap == nil {
		return
	}
	for _, u := range l.Units {
		wil := map[string]bool{}
		if l.Luar {
			for _, d := range h.DesaWilayah(u) {
				wil[d] = true
			}
		}
		for _, x := range h.DataRanap(u.ID, awal, akhir) {
			p, _ := h.rj.Lk.PasienByID(x.PasienID)
			if (l.Desa != "" && p.Desa != l.Desa) || (l.Luar && wil[p.Desa]) {
				continue
			}
			if !x.Masuk.Before(awal) && x.Masuk.Before(akhir) {
				tambah(f10RanapPasien, 1, 0)
				if x.Kebidanan {
					tambah(f10RanapKebidanan, 1, 0)
				}
				if balitaSaat(p, x.Masuk) {
					tambah(f10RanapBalita, 1, 0)
				}
				ced, ptm := false, false
				for _, k := range x.Dx {
					kat := reporting.Kategori(k)
					ced = ced || cedera(kat)
					ptm = ptm || penyakitTidakMenular(kat)
				}
				if ced {
					tambah(f10RanapCedera, 1, 0)
				}
				if ptm {
					tambah(f10RanapPTM, 1, 0)
				}
			}
			if !x.Keluar.IsZero() && !x.Keluar.Before(awal) && x.Keluar.Before(akhir) {
				if x.CaraKode == caraSembuh {
					tambah(f10RanapSembuh, 1, 0)
				}
				tambah(f10RanapHari, x.HariRawat, 0)
			}
		}
	}
}
