package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

// Padanan imunisasi ke terminologi SATUSEHAT (Lampiran Terminologi Imunisasi): kelompok vaksin CVX (Tabel 2), nama CVX
// (Tabel 3, hanya lima jenis), dan gejala KIPI (Lampiran 5). Berkas imunisasi-jenis-satusehat.csv dan
// kipi-gejala-satusehat.csv hanya dipakai pada bridging SATUSEHAT (belum aktif); layar imunisasi tidak berubah. Kode KFA
// produk vaksin (Tabel 1) sengaja tidak disalin: lampiran menyebutnya hanya contoh, dan kode KFA dipilih menurut produk
// yang dipakai tiap fasyankes.

// JenisImunisasiSatusehat adalah satu jenis imunisasi pada lampiran beserta kode CVX-nya. Satu jenis dapat punya beberapa
// kelompok CVX (DPT-HB-Hib: HepB, HIB, DTAP). CVXKode kosong bila lampiran tidak memberi nama CVX untuk jenis itu.
// KodeApp terisi bila jenis itu sama dengan satu vaksin di data/klinis/vaksin-program.csv.
type JenisImunisasiSatusehat struct {
	Jenis, CVXKode, CVXDisplay, KodeApp string
	GroupKode, GroupDisplay             []string
	Urut                                int
}

// GejalaKIPISatusehat adalah satu gejala KIPI (kejadian ikutan pasca imunisasi) pada lampiran.
type GejalaKIPISatusehat struct {
	Sistem, Kode, Padanan, Keterangan string
}

func loadImunisasiJenis(fsys fs.FS, vaksin []Vaksin) ([]JenisImunisasiSatusehat, error) {
	const nama = "imunisasi-jenis-satusehat.csv"
	rows, err := readCSV(fsys, "data/klinis/"+nama)
	if err != nil {
		return nil, err
	}
	dikenal := map[string]bool{}
	for _, v := range vaksin {
		dikenal[v.Kode] = true
	}
	out := make([]JenisImunisasiSatusehat, 0, len(rows))
	ada, dipakai := map[string]bool{}, map[string]bool{}
	for _, r := range rows {
		urut, errUrut := strconv.Atoi(r["urut"])
		x := JenisImunisasiSatusehat{Jenis: r["jenis_lampiran"], CVXKode: r["cvx_kode"], CVXDisplay: r["cvx_display"], KodeApp: r["kode_app"],
			GroupKode: strings.Split(r["cvx_group_kode"], ";"), GroupDisplay: strings.Split(r["cvx_group_display"], ";"), Urut: urut}
		if x.Jenis == "" || errUrut != nil || ada[x.Jenis] || len(x.GroupKode) != len(x.GroupDisplay) || x.GroupKode[0] == "" ||
			(x.CVXKode == "") != (x.CVXDisplay == "") {
			return nil, fmt.Errorf("%s: baris %q tidak valid", nama, x.Jenis)
		}
		if x.KodeApp != "" && (!dikenal[x.KodeApp] || dipakai[x.KodeApp]) {
			return nil, fmt.Errorf("%s: kode_app %q pada %q tidak dikenal atau ganda", nama, x.KodeApp, x.Jenis)
		}
		ada[x.Jenis] = true
		dipakai[x.KodeApp] = true
		out = append(out, x)
	}
	return out, nil
}

func loadKIPI(fsys fs.FS) ([]GejalaKIPISatusehat, error) {
	const nama = "kipi-gejala-satusehat.csv"
	rows, err := readCSV(fsys, "data/klinis/"+nama)
	if err != nil {
		return nil, err
	}
	out := make([]GejalaKIPISatusehat, 0, len(rows))
	ada := map[string]bool{}
	for _, r := range rows {
		x := GejalaKIPISatusehat{Sistem: r["sistem_satusehat"], Kode: r["kode_satusehat"], Padanan: r["padanan_satusehat"], Keterangan: r["keterangan"]}
		if x.Sistem == "" || x.Kode == "" || x.Keterangan == "" || ada[x.Kode] {
			return nil, fmt.Errorf("%s: baris %q tidak valid", nama, x.Kode)
		}
		ada[x.Kode] = true
		out = append(out, x)
	}
	return out, nil
}

// KodeImunisasiSatusehat mengembalikan padanan SATUSEHAT untuk satu vaksin di aplikasi (kode vaksin-program.csv).
// ok=false bila lampiran tidak memuat vaksin itu (misalnya heksavalen DPT-HB-Hib-IPV).
func (c *Catalog) KodeImunisasiSatusehat(kodeVaksin string) (JenisImunisasiSatusehat, bool) {
	for _, x := range c.ImunisasiJenis {
		if x.KodeApp != "" && x.KodeApp == kodeVaksin {
			return x, true
		}
	}
	return JenisImunisasiSatusehat{}, false
}

// GejalaKIPIDariKode mencari satu gejala KIPI menurut kode SATUSEHAT.
func (c *Catalog) GejalaKIPIDariKode(kode string) (GejalaKIPISatusehat, bool) {
	for _, x := range c.KIPIGejala {
		if x.Kode == kode {
			return x, true
		}
	}
	return GejalaKIPISatusehat{}, false
}
