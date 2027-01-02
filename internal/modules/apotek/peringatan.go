package apotek

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// PeringatanED adalah batch yang harus ditindaklanjuti karena kedaluwarsa atau mendekati tanggal ED.
type PeringatanED struct {
	Batch       Batch
	SisaHari    int
	HariSejakED int
	Kelompok    string
}

// PemakaianObat adalah total unit yang keluar untuk resep dalam periode.
type PemakaianObat struct {
	KFA, Nama string
	Jumlah    int
}

// PeringatanStok adalah obat dengan stok unexpired di bawah stok pengaman.
type PeringatanStok struct {
	KFA, Nama       string
	Stok, Ambang    int
	RataRataBulanan int
}

// Peringatan menyatukan hasil tiga jenis peringatan stok.
type Peringatan struct {
	Kedaluwarsa []PeringatanED
	Kritis      []PeringatanED
	Perhatian   []PeringatanED
	StokMenipis []PeringatanStok
}

// ObatMendekatiED mengelompokkan batch berisi stok menurut ambang ED berversi.
// Batch yang tanggalnya hari ini belum kedaluwarsa; ambang kritis juga meliputi ED hari ini.
func ObatMendekatiED(stok []Batch, now time.Time, ambangKritis, ambangED int) (kedaluwarsa, kritis, perhatian []PeringatanED) {
	tanggal := now
	for _, batch := range stok {
		if batch.Jumlah <= 0 {
			continue
		}
		hari := batch.SisaHari(tanggal)
		baris := PeringatanED{Batch: batch, SisaHari: hari}
		switch {
		case hari < 0:
			baris.Kelompok = "Sudah kedaluwarsa"
			baris.HariSejakED = -hari
			kedaluwarsa = append(kedaluwarsa, baris)
		case hari <= ambangKritis:
			baris.Kelompok = "Kritis"
			kritis = append(kritis, baris)
		case hari <= ambangED:
			baris.Kelompok = "Perhatian"
			perhatian = append(perhatian, baris)
		}
	}
	urutED := func(items []PeringatanED) {
		sort.SliceStable(items, func(i, j int) bool {
			if items[i].SisaHari != items[j].SisaHari {
				return items[i].SisaHari < items[j].SisaHari
			}
			if items[i].Batch.KFA != items[j].Batch.KFA {
				return items[i].Batch.KFA < items[j].Batch.KFA
			}
			return items[i].Batch.ID < items[j].Batch.ID
		})
	}
	urutED(kedaluwarsa)
	urutED(kritis)
	urutED(perhatian)
	return kedaluwarsa, kritis, perhatian
}

// ObatStokMenipis compares unexpired stock with the configured percentage of average monthly usage;
// all arithmetic is integer-based and the safety threshold is rounded up.
func ObatStokMenipis(stok []Batch, pemakaian []PemakaianObat, now time.Time, pengamanPersen int) []PeringatanStok {
	totalStok := make(map[string]int)
	nama := make(map[string]string)
	for _, batch := range stok {
		if !batch.Kedaluwarsa(now) {
			totalStok[batch.KFA] += max(batch.Jumlah, 0)
			if nama[batch.KFA] == "" {
				nama[batch.KFA] = batch.Nama
			}
		}
	}
	totalPemakaian := make(map[string]int)
	for _, pemakaianObat := range pemakaian {
		if pemakaianObat.Jumlah <= 0 {
			continue
		}
		if nama[pemakaianObat.KFA] == "" {
			nama[pemakaianObat.KFA] = pemakaianObat.Nama
		}
		totalPemakaian[pemakaianObat.KFA] += pemakaianObat.Jumlah
	}
	out := make([]PeringatanStok, 0)
	for kfa, jumlah := range totalPemakaian {
		rataRata := (jumlah + 2) / 3
		ambang := (jumlah*pengamanPersen + 299) / 300
		if totalStok[kfa] < ambang {
			out = append(out, PeringatanStok{
				KFA: kfa, Nama: nama[kfa], Stok: totalStok[kfa],
				Ambang: ambang, RataRataBulanan: rataRata,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Nama != out[j].Nama {
			return out[i].Nama < out[j].Nama
		}
		return out[i].KFA < out[j].KFA
	})
	return out
}

// RingkasanPeringatan reads current configuration and three months of recipe-out mutations for one unit.
func (s *Store) RingkasanPeringatan(ctx context.Context, unit string, now time.Time) (Peringatan, error) {
	now = now.In(loket.WIB)
	parameter, ok := parameterUntuk(s.Param, now)
	if !ok {
		return Peringatan{}, ErrParameterLPLPO
	}
	sejak := now.AddDate(0, -3, 0)
	s.mu.Lock()
	pg := s.simpan
	mutasi := append([]Mutasi(nil), s.mutasi...)
	s.mu.Unlock()

	var pemakaian []PemakaianObat
	if pg != nil {
		var err error
		pemakaian, err = pg.RekapPemakaian(ctx, unit, sejak, now)
		if err != nil {
			return Peringatan{}, fmt.Errorf("baca pemakaian obat: %w", err)
		}
	} else {
		total := map[string]*PemakaianObat{}
		for _, m := range mutasi {
			if m.Unit != unit || (m.Jenis != JenisKeluarResep && m.Jenis != JenisMasukRetur) || m.Waktu.Before(sejak) || m.Waktu.After(now) ||
				(m.Jenis == JenisKeluarResep && m.Jumlah >= 0) || (m.Jenis == JenisMasukRetur && m.Jumlah <= 0) {
				continue
			}
			x := total[m.KFA]
			if x == nil {
				x = &PemakaianObat{KFA: m.KFA, Nama: m.Nama}
				total[m.KFA] = x
			}
			x.Jumlah += -m.Jumlah
		}
		for _, item := range total {
			pemakaian = append(pemakaian, *item)
		}
	}
	stok := s.Stok(unit)
	kedaluwarsa, kritis, perhatian := ObatMendekatiED(stok, now, parameter.AmbangEDKritisHari, parameter.AmbangEDHari)
	return Peringatan{
		Kedaluwarsa: kedaluwarsa,
		Kritis:      kritis,
		Perhatian:   perhatian,
		StokMenipis: ObatStokMenipis(stok, pemakaian, now, parameter.PengamanPersen),
	}, nil
}

func (p Peringatan) JumlahBadge() int {
	return len(p.Kedaluwarsa) + len(p.Kritis) + len(p.StokMenipis)
}
