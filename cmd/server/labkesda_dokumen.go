package main

import (
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/dokumen"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/labkesda"
)

// sumberLabkesdaDok menghubungkan labkesda.Store ke dokumen.SumberLabkesda tanpa impor silang antarmodul.
type sumberLabkesdaDok struct{ s *labkesda.Store }

func konversiSpesimenDok(sp labkesda.Spesimen) dokumen.SpesimenLabkesda {
	riwayat := make([]dokumen.LangkahLabkesda, 0, len(sp.Riwayat))
	for _, r := range sp.Riwayat {
		riwayat = append(riwayat, dokumen.LangkahLabkesda{Status: r.Status, Waktu: r.Waktu, Oleh: r.Oleh})
	}
	return dokumen.SpesimenLabkesda{
		Kode:      sp.Kode,
		UnitAsal:  sp.UnitAsal,
		NamaSamar: sp.NamaSamar,
		JK:        sp.JK,
		Umur:      sp.Umur,
		Tes:       sp.Tes,
		Status:    sp.Status,
		Hasil:     sp.Hasil,
		Catatan:   sp.Catatan,
		Riwayat:   riwayat,
		Dibuat:    sp.Dibuat,
		Mandiri:   sp.Mandiri,
		NoRM:      sp.NoRM,
		Pengirim:  sp.Pengirim,
		Rujukan:   sp.Rujukan,
	}
}

func (a sumberLabkesdaDok) Ambil(kode string) (dokumen.SpesimenLabkesda, bool) {
	sp, ok := a.s.Ambil(kode)
	if !ok {
		return dokumen.SpesimenLabkesda{}, false
	}
	return konversiSpesimenDok(sp), true
}

func (a sumberLabkesdaDok) DaftarSelesai() []dokumen.SpesimenLabkesda {
	semua := a.s.Daftar("")
	out := make([]dokumen.SpesimenLabkesda, 0, len(semua))
	for _, sp := range semua {
		if sp.Status == labkesda.StatusSelesai {
			out = append(out, konversiSpesimenDok(sp))
		}
	}
	return out
}

func (a sumberLabkesdaDok) DaftarTarif() []dokumen.TarifLabkesda {
	tarif := a.s.DaftarTarif()
	out := make([]dokumen.TarifLabkesda, 0, len(tarif))
	for _, t := range tarif {
		out = append(out, dokumen.TarifLabkesda{Kode: t.Kode, Uraian: t.Uraian, Sensitif: t.Sensitif})
	}
	return out
}
