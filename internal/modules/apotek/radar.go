package apotek

import (
	"context"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// RadarUnit meringkas batch bermasalah kedaluwarsa (Apotek induk dan sub-stok Pustu) serta jumlah obat stok menipis
// pada satu Puskesmas. Hanya angka agregat obat; tanpa data pasien.
type RadarUnit struct {
	Unit             string
	Kedaluwarsa      int // batch berstok di Apotek induk yang sudah lewat tanggal ED
	Kritis           int // batch berstok di Apotek induk dengan sisa hari sampai ambang kritis
	Perhatian        int // batch berstok di Apotek induk dalam ambang ED
	SatuanLewat      int // jumlah satuan pada batch Apotek induk yang sudah kedaluwarsa
	StokMenipis      int // jumlah jenis obat dengan stok layak pakai di bawah stok pengaman
	PustuKedaluwarsa int // batch berstok di sub-stok Pustu yang sudah lewat tanggal ED
	PustuKritis      int // batch berstok di sub-stok Pustu dengan sisa hari sampai ambang kritis
	PustuPerhatian   int // batch berstok di sub-stok Pustu dalam ambang ED
	EDTerdekat       time.Time
}

// Total adalah jumlah batch bermasalah ED di Apotek induk.
func (r RadarUnit) Total() int { return r.Kedaluwarsa + r.Kritis + r.Perhatian }

// TotalPustu adalah jumlah batch bermasalah ED di seluruh sub-stok Pustu milik Puskesmas ini.
func (r RadarUnit) TotalPustu() int { return r.PustuKedaluwarsa + r.PustuKritis + r.PustuPerhatian }

// StokPustu mengembalikan salinan seluruh batch obat pada sub-stok Pustu (lokasi "desa:*") milik satu Puskesmas.
func (s *Store) StokPustu(unit string) []Batch {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Batch
	for _, b := range s.stok[unit] {
		if strings.HasPrefix(b.Lokasi, "desa:") {
			out = append(out, *b)
		}
	}
	return out
}

// RadarED menghitung radar kedaluwarsa (Apotek induk + sub-stok Pustu) dan stok menipis tiap unit memakai ambang
// parameter LPLPO berversi. Urutan: kedaluwarsa terbanyak, lalu kritis, lalu stok menipis, lalu nama unit.
func (s *Store) RadarED(units []string, now time.Time) ([]RadarUnit, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.RadarEDCtx(ctx, units, now)
}

// RadarEDCtx sama dengan RadarED dengan konteks pemanggil (untuk pembacaan pemakaian 3 bulan dari PostgreSQL).
func (s *Store) RadarEDCtx(ctx context.Context, units []string, now time.Time) ([]RadarUnit, error) {
	now = now.In(loket.WIB)
	parameter, ok := parameterUntuk(s.Param, now)
	if !ok {
		return nil, ErrParameterLPLPO
	}
	out := make([]RadarUnit, 0, len(units))
	for _, u := range units {
		kedal, kritis, perhatian := ObatMendekatiED(s.Stok(u), now, parameter.AmbangEDKritisHari, parameter.AmbangEDHari)
		pKedal, pKritis, pPerhatian := ObatMendekatiED(s.StokPustu(u), now, parameter.AmbangEDKritisHari, parameter.AmbangEDHari)
		r := RadarUnit{
			Unit: u, Kedaluwarsa: len(kedal), Kritis: len(kritis), Perhatian: len(perhatian),
			PustuKedaluwarsa: len(pKedal), PustuKritis: len(pKritis), PustuPerhatian: len(pPerhatian),
		}
		if pr, err := s.RingkasanPeringatan(ctx, u, now); err != nil {
			log.Printf("apotek: radar stok menipis %q: %v", u, err) // #nosec G706 -- nilai dikutip (%q)
		} else {
			r.StokMenipis = len(pr.StokMenipis)
		}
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
		if totalED := (out[i].Kedaluwarsa + out[i].PustuKedaluwarsa) - (out[j].Kedaluwarsa + out[j].PustuKedaluwarsa); totalED != 0 {
			return totalED > 0
		}
		if totalKritis := (out[i].Kritis + out[i].PustuKritis) - (out[j].Kritis + out[j].PustuKritis); totalKritis != 0 {
			return totalKritis > 0
		}
		if out[i].StokMenipis != out[j].StokMenipis {
			return out[i].StokMenipis > out[j].StokMenipis
		}
		return out[i].Unit < out[j].Unit
	})
	return out, nil
}
