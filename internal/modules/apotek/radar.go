package apotek

import (
	"sort"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// RadarUnit meringkas batch bermasalah kedaluwarsa pada Apotek satu unit. Hanya angka agregat obat; tanpa data pasien.
type RadarUnit struct {
	Unit        string
	Kedaluwarsa int // batch berstok yang sudah lewat tanggal ED
	Kritis      int // batch berstok dengan sisa hari sampai ambang kritis
	Perhatian   int // batch berstok dalam ambang ED
	SatuanLewat int // jumlah satuan pada batch yang sudah kedaluwarsa
	EDTerdekat  time.Time
}

// Total adalah jumlah batch yang perlu tindak lanjut.
func (r RadarUnit) Total() int { return r.Kedaluwarsa + r.Kritis + r.Perhatian }

// RadarED menghitung radar kedaluwarsa tiap unit memakai ambang parameter LPLPO berversi (sama dengan peringatan apotek).
// Urutan: batch kedaluwarsa terbanyak lebih dulu, lalu kritis, lalu nama unit.
func (s *Store) RadarED(units []string, now time.Time) ([]RadarUnit, error) {
	now = now.In(loket.WIB)
	parameter, ok := parameterUntuk(s.Param, now)
	if !ok {
		return nil, ErrParameterLPLPO
	}
	out := make([]RadarUnit, 0, len(units))
	for _, u := range units {
		kedal, kritis, perhatian := ObatMendekatiED(s.Stok(u), now, parameter.AmbangEDKritisHari, parameter.AmbangEDHari)
		r := RadarUnit{Unit: u, Kedaluwarsa: len(kedal), Kritis: len(kritis), Perhatian: len(perhatian)}
		for _, b := range kedal {
			r.SatuanLewat += b.Batch.Jumlah
		}
		for _, grup := range [][]PeringatanED{kedal, kritis, perhatian} {
			for _, b := range grup {
				if r.EDTerdekat.IsZero() || b.Batch.ED.Before(r.EDTerdekat) {
					r.EDTerdekat = b.Batch.ED
				}
			}
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Kedaluwarsa != out[j].Kedaluwarsa {
			return out[i].Kedaluwarsa > out[j].Kedaluwarsa
		}
		if out[i].Kritis != out[j].Kritis {
			return out[i].Kritis > out[j].Kritis
		}
		return out[i].Unit < out[j].Unit
	})
	return out, nil
}
