package rajal

import (
	"fmt"
	"io/fs"
)

// Padanan Neonatus dan status gizi anak ke terminologi SATUSEHAT (Lampiran Terminologi Neonatus, Tabel 1–4).
// neonatus-interpretasi-satusehat.csv memuat rentang berat badan lahir (gram, bilangan bulat) dan z-score (dikali 100;
// -3,01 = -301) untuk BB/U, PB/U atau TB/U, dan BB/PB atau BB/TB. status-gizi-anak-satusehat.csv menghubungkan kategori
// status gizi anak di aplikasi (data/klinis/status-gizi-anak.csv) ke kode lampiran. Hanya dipakai pada bridging SATUSEHAT
// (belum aktif); layar tidak berubah. Butir kunjungan neonatal (data/kia/neonatal.csv) tidak punya kode di lampiran ini.

// InterpretasiNeonatusSatusehat mencari rentang SATUSEHAT untuk berat lahir (gram) atau z-score (dikali 100).
func (c *Catalog) InterpretasiNeonatusSatusehat(parameter string, nilai int) (InterpretasiSatusehat, bool) {
	return cariInterpretasi(c.NeonatusInterpretasi, parameter, "", nilai)
}

// PadananGiziAnak menghubungkan satu kategori status gizi anak di aplikasi ke satu kode SATUSEHAT.
type PadananGiziAnak struct {
	Kelompok, Hasil, Parameter string
	Kode, Sistem               string
}

func loadPadananGiziAnak(fsys fs.FS, interpretasi []InterpretasiSatusehat, gizi map[string][]KategoriGizi) ([]PadananGiziAnak, error) {
	const nama = "status-gizi-anak-satusehat.csv"
	rows, err := readCSV(fsys, "data/klinis/"+nama)
	if err != nil {
		return nil, err
	}
	sistem := map[string]string{}
	for _, x := range interpretasi {
		sistem[x.Parameter+"|"+x.Kode] = x.Sistem
	}
	out := make([]PadananGiziAnak, 0, len(rows))
	ada := map[string]bool{}
	for _, r := range rows {
		p := PadananGiziAnak{Kelompok: r["kelompok_app"], Hasil: r["hasil_app"], Parameter: r["parameter_satusehat"], Kode: r["kode_satusehat"]}
		var kenal bool
		for _, k := range gizi[p.Kelompok] {
			kenal = kenal || k.Hasil == p.Hasil
		}
		var ok bool
		p.Sistem, ok = sistem[p.Parameter+"|"+p.Kode]
		kunci := p.Kelompok + "|" + p.Hasil
		if !kenal || !ok || ada[kunci] {
			return nil, fmt.Errorf("%s: baris %q/%q tidak valid (kategori tidak ada di aplikasi, kode tidak ada di lampiran, atau ganda)", nama, p.Kelompok, p.Hasil)
		}
		ada[kunci] = true
		out = append(out, p)
	}
	return out, nil
}

// KodeStatusGiziAnak mengembalikan kode SATUSEHAT untuk satu hasil status gizi anak di aplikasi (kelompok "bb_u",
// "pb_u", atau "bb_pb"). Kelompok lain (IMT/U) tidak ada di lampiran: ok=false.
func (c *Catalog) KodeStatusGiziAnak(kelompok, hasil string) (PadananGiziAnak, bool) {
	for _, p := range c.PadananGiziAnak {
		if p.Kelompok == kelompok && p.Hasil == hasil {
			return p, true
		}
	}
	return PadananGiziAnak{}, false
}
