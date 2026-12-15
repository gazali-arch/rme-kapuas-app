package laporan

import (
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Pembaca agregat untuk pantauan Dinkes (A-Dinkes, Peringatan Dini): jumlah kasus mingguan W2/SKDR (Formulir 17) dan capaian
// SPM Usia Produktif satu Puskesmas, dihitung dengan mesin formulir isian yang sama dengan layar laporan. Hanya angka
// agregat per Puskesmas; tanpa data pasien.

// KasusPenyakit adalah jumlah kasus dan kematian satu penyakit pada satu minggu di satu Puskesmas. Ada false berarti
// Puskesmas belum mengisi satu pun angka untuk penyakit itu pada minggu tersebut.
type KasusPenyakit struct {
	Kode, Nama       string // Kode SMS SKDR (A, B, ...)
	Kasus, Meninggal int
	Ada              bool
}

// KasusW2 mengembalikan jumlah kasus dan kematian tiap penyakit potensial KLB pada minggu yang dimulai awal (hari Minggu
// WIB) untuk satu Puskesmas, menurut urutan Formulir 17. Daftar kosong bila Formulir 17 belum termuat.
func (h *Handler) KasusW2(u loket.Unit, awal time.Time) []KasusPenyakit {
	f, ok := h.cariFormIsian("formulir-17")
	if !ok {
		return nil
	}
	nama := map[string]string{}
	for _, b := range f.Baris {
		if b.Jenis == "judul" {
			nama[b.Kunci] = strings.TrimSpace(strings.TrimPrefix(b.Label, b.Kunci+"."))
		}
	}
	var out []KasusPenyakit
	for _, t := range h.SusunIsian(f, SatuUnit(u), KunciMinggu(awal)) {
		if t.Jenis != "desa" || len(t.Total) < 2 {
			continue
		}
		kode, _, _ := strings.Cut(t.Kunci, ".")
		k := KasusPenyakit{Kode: kode, Nama: nama[kode]}
		if t.Total[0].Ada {
			k.Kasus, k.Ada = t.Total[0].Nilai, true
		}
		if t.Total[1].Ada {
			k.Meninggal, k.Ada = t.Total[1].Nilai, true
		}
		out = append(out, k)
	}
	return out
}

// CapaianSPM adalah sasaran dan capaian SPM Usia Produktif (15–64 tahun) satu Puskesmas pada satu bulan. Persepuluhan adalah
// persentase dalam persepuluhan persen (835 = 83,5%), dihitung dengan bilangan bulat.
type CapaianSPM struct {
	Sasaran, Capaian int
	Persepuluhan     int
	Ada              bool // sasaran tersedia (tahun laporan ada di tabel sasaran KMK 920/2025)
}

// CapaianSPMUsiaProduktif mengembalikan sasaran dan capaian SPM Usia Produktif satu Puskesmas pada bulan yang dimulai awal.
func (h *Handler) CapaianSPMUsiaProduktif(u loket.Unit, awal time.Time) CapaianSPM {
	f, ok := h.cariFormIsian("klaster/spm-usia-produktif")
	if !ok {
		return CapaianSPM{}
	}
	for _, t := range h.SusunIsian(f, SatuUnit(u), awal.Format("2006-01")) {
		if t.Jenis != "desa" || len(t.Total) < 4 {
			continue
		}
		var c CapaianSPM
		if t.Total[0].Ada {
			c.Sasaran, c.Ada = t.Total[0].Nilai, true
		}
		if t.Total[3].Ada {
			c.Capaian = t.Total[3].Nilai
		}
		if c.Sasaran > 0 {
			c.Persepuluhan = c.Capaian * 1000 / c.Sasaran
		}
		return c
	}
	return CapaianSPM{}
}
