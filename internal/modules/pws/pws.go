// Package pws menghitung ringkasan capaian layanan per desa (PWS sederhana) dari kunjungan yang sudah selesai, dan
// membandingkannya dengan sasaran tahunan desa (KMK 920/2025). Ini bukan mesin PWS lengkap menurut AGENTS bagian 11:
// belum ada target indikator berversi, kuadran, tren, atau snapshot tutup buku. Data kunjungan di memori hanya mencakup
// 90 hari, jadi angka adalah capaian dalam bulan terpilih, bukan capaian kumulatif tahun berjalan.
//
// Penduduk dihitung menurut desa tempat tinggal pasien dan hanya dari kunjungan di Puskesmas yang sama; warga yang
// berobat ke Puskesmas lain tidak terhitung. Tiap angka adalah jumlah pasien unik, bukan jumlah kunjungan.
package pws

import (
	"fmt"
	"sort"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// SasaranFn mengembalikan sasaran tahunan satu kelompok di satu desa (jumlah L+P). ok=false bila tidak tersedia.
type SasaranFn func(tahun int, kodeDesa, kelompok string) (jml int, ok bool)

// Indikator adalah satu baris ringkasan PWS desa.
type Indikator struct {
	Kode, Nama, Singkat string
	// Kelompok adalah kelompok sasaran tahunan sebagai pembanding (data/wilayah/sasaran-kelompok.csv); kosong: tanpa
	// pembanding.
	Kelompok string
}

// Daftar indikator ringkasan. Definisi mengikuti isian yang tercatat di RME (K1 murni dan K4 atau lebih dalam bulan
// itu); pembanding sasaran hanya kelompok umur terdekat, bukan sasaran resmi tiap indikator PWS.
var Daftar = []Indikator{
	{"ANC_K1", "Ibu hamil dengan kunjungan ANC K1", "K1", "ibu_hamil"},
	{"ANC_K4", "Ibu hamil dengan kunjungan ANC K4, K5, atau K6", "K4+", "ibu_hamil"},
	{"NIFAS", "Ibu nifas dengan kunjungan nifas (KF)", "KF", "ibu_melahirkan_nifas"},
	{"NEONATAL", "Bayi baru lahir dengan kunjungan neonatal (KN)", "KN", "kelahiran_hidup"},
	{"IMUNISASI", "Pasien yang mendapat imunisasi", "Imun.", ""},
	{"TD", "Penduduk usia 18 tahun ke atas dengan tekanan darah terukur", "TD", "usia_18_plus_tahun"},
	{"GULA", "Penduduk usia 18 tahun ke atas dengan gula darah diperiksa", "Gula", "usia_18_plus_tahun"},
	{"SKILAS", "Lansia dengan skrining SKILAS lengkap", "SKILAS", "usia_lanjut_60_plus_tahun"},
	{"KUNJ_RUMAH", "Sasaran yang dikunjungi di rumah oleh nakes Pustu", "Kunj. rumah", ""},
}

// Baris adalah capaian satu indikator di satu desa.
type Baris struct {
	Indikator  Indikator
	Capaian    int
	Sasaran    int // sasaran tahunan kelompok; 0 bila belum ada
	AdaSasaran bool
}

// Desa adalah ringkasan satu desa.
type Desa struct {
	Kode, Nama string
	Baris      []Baris
}

// Hasil adalah ringkasan PWS satu bulan untuk satu atau beberapa desa.
type Hasil struct {
	Awal, Akhir time.Time
	Tahun       int
	Desa        []Desa
}

// Hitung menyusun ringkasan desa-desa (kode dan nama dari wilayah kerja unit) untuk satu bulan.
func Hitung(lk *loket.Store, rj *rajal.Store, u loket.Unit, desa []loket.DesaOpsi, awal time.Time, sasaran SasaranFn) Hasil {
	h := Hasil{Awal: awal, Akhir: awal.AddDate(0, 1, 0), Tahun: awal.Year()}
	idx := map[string]int{} // nama desa -> indeks
	pasien := make([]map[string]map[string]bool, len(desa))
	for i, d := range desa {
		idx[d.Nama] = i
		pasien[i] = map[string]map[string]bool{}
		for _, ind := range Daftar {
			pasien[i][ind.Kode] = map[string]bool{}
		}
	}
	for _, b := range lk.KunjunganPeriode(u, h.Awal, h.Akhir) {
		i, ok := idx[b.P.Desa]
		if !ok {
			continue
		}
		e := rj.Get(b.K.ID)
		if !e.Selesai {
			continue
		}
		p, f := pasien[i], e.Fields
		umur := rajal.UmurTahun(b.P, b.K.Daftar)
		tandai := func(kode string) { p[kode][b.P.ID] = true }
		switch f["anc_kunjungan"] {
		case "K1":
			tandai("ANC_K1")
		case "K4", "K5", "K6":
			tandai("ANC_K4")
		}
		if f["nifas_kf"] != "" {
			tandai("NIFAS")
		}
		if f["neo_kn"] != "" {
			tandai("NEONATAL")
		}
		if f["imun_vaksin"] != "" {
			tandai("IMUNISASI")
		}
		if umur >= 18 {
			if f["td_sis"] != "" && f["td_dia"] != "" {
				tandai("TD")
			}
			if f["gds"] != "" || f["gdp"] != "" {
				tandai("GULA")
			}
		}
		if umur >= 60 && rj.Cat.Geriatri(f).SKILASLengkap {
			tandai("SKILAS")
		}
		if b.K.Layanan == loket.LayananKunjunganRumah {
			tandai("KUNJ_RUMAH")
		}
	}
	for i, d := range desa {
		out := Desa{Kode: d.Kode, Nama: d.Nama}
		for _, ind := range Daftar {
			br := Baris{Indikator: ind, Capaian: len(pasien[i][ind.Kode])}
			if ind.Kelompok != "" && sasaran != nil {
				br.Sasaran, br.AdaSasaran = sasaran(h.Tahun, d.Kode, ind.Kelompok)
			}
			out.Baris = append(out.Baris, br)
		}
		h.Desa = append(h.Desa, out)
	}
	sort.SliceStable(h.Desa, func(i, j int) bool { return h.Desa[i].Nama < h.Desa[j].Nama })
	return h
}

// Persen mengembalikan capaian terhadap sasaran tahunan dalam persepuluhan persen (bilangan bulat, tanpa float);
// ok=false bila sasaran tidak ada.
func (b Baris) Persen() (persepuluhan int, ok bool) {
	if !b.AdaSasaran || b.Sasaran <= 0 {
		return 0, false
	}
	return b.Capaian * 1000 / b.Sasaran, true
}

// PersenTeks menampilkan Persen dengan satu angka di belakang koma (koma desimal); "–" bila sasaran tidak ada.
func (b Baris) PersenTeks() string {
	p, ok := b.Persen()
	if !ok {
		return "–"
	}
	return fmt.Sprintf("%d,%d%%", p/10, p%10)
}
