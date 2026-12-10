package publicportal

import (
	"log"
	"math"
	"strings"
)

// Puskesmas adalah data contoh (DUMMY) untuk prototipe. Lokasi hanya indikatif.
type Puskesmas struct {
	ID      string
	Nama    string
	Ranap   bool
	KecKode string
	KecNama string
	Loc     *Pt
	Anchor  string
	Wilker  []*Desa // wilayah kerja (desa/kelurahan)
}

// Jenis mengembalikan teks jenis layanan.
func (p *Puskesmas) Jenis() string {
	if p.Ranap {
		return "Rawat Inap"
	}
	return "Non-Rawat Inap"
}

type pkmSeed struct {
	Nama  string
	Ranap bool
}

// Daftar 26 Puskesmas dari PRD Bagian 2 butir 3 beserta jenisnya.
var pkmSeeds = []pkmSeed{
	{"Terusan Tengah", true}, {"Pulau Kupang", true}, {"Anjir Serapat", true}, {"Lupak", true},
	{"Tamban Catur", true}, {"Dadahup", true}, {"Mandomai", true}, {"Mantangai", true},
	{"Danau Rawah", true}, {"Lamunti", true}, {"Timpah", true}, {"Pujon", true}, {"Sei Hanyo", true},
	{"Tamban Baru", false}, {"Pulau Telo", false}, {"Panamas", false}, {"Selat", false},
	{"Melati", false}, {"Basarang", false}, {"Barimba", false}, {"Sei Tatas", false},
	{"Palangkau", false}, {"Palingkau", false}, {"Talekung Punei", false}, {"Jangkang", false},
	{"Sei Pinang", false},
}

// BuildPuskesmas menyusun daftar Puskesmas dan menempatkan titiknya dari wilayah kerja:
// desa bernama sama (atau berawalan sama) dengan Puskesmas bila ada di wilayah kerjanya,
// jika tidak desa yang paling dekat dengan pusat wilayah kerja. Lokasi ini indikatif.
func BuildPuskesmas(w *Wilayah) []*Puskesmas {
	byID := map[string]*Puskesmas{}
	out := make([]*Puskesmas, 0, len(pkmSeeds))
	for _, s := range pkmSeeds {
		p := &Puskesmas{ID: SlugPuskesmas(s.Nama), Nama: "Puskesmas " + s.Nama, Ranap: s.Ranap}
		byID[p.ID] = p
		out = append(out, p)
	}
	kecOf := map[*Desa]*Kecamatan{}
	for _, k := range w.Kecamatan {
		for _, d := range k.Desa {
			kecOf[d] = k
			if p, ok := byID[d.PkmID]; ok {
				p.Wilker = append(p.Wilker, d)
			}
		}
	}
	for _, p := range out {
		if len(p.Wilker) == 0 {
			log.Printf("peringatan: %s belum punya wilayah kerja", p.Nama)
			continue
		}
		var polys [][][]Pt
		for _, d := range p.Wilker {
			polys = append(polys, d.Polys...)
		}
		center := weightedCentroid(polys)
		key := normNama(strings.TrimPrefix(p.Nama, "Puskesmas "))
		var best *Desa
		bestRank, bestDist := 3, math.Inf(1)
		for _, d := range p.Wilker {
			rank := 2
			switch n := normNama(d.Nama); {
			case n == key:
				rank = 0
			case strings.HasPrefix(n, key):
				rank = 1
			}
			dist := math.Hypot(d.Centroid.Lon-center.Lon, d.Centroid.Lat-center.Lat)
			if rank < bestRank || (rank == bestRank && dist < bestDist) {
				best, bestRank, bestDist = d, rank, dist
			}
		}
		pt := best.Centroid
		p.Loc = &pt
		p.KecKode, p.KecNama = kecOf[best].Kode, kecOf[best].Nama
		p.Anchor = "pusat " + strings.ToLower(best.Jenis) + " " + best.Nama
	}
	return out
}

func normNama(s string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}
