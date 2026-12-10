package publicportal

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math"
	"strconv"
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
	Kode    string // kode Puskesmas (11 digit) dari database Puskesmas
	Alamat  string
	// KodeGanda bernilai true bila kode yang sama tercatat pada Puskesmas lain (perlu verifikasi).
	KodeGanda bool
	Wilker    []*Desa // wilayah kerja (desa/kelurahan)
}

// PkmData adalah data resmi satu Puskesmas dari data/wilayah/puskesmas.csv.
type PkmData struct {
	Kode, Alamat string
	Loc          Pt
}

// LoadPuskesmasDB membaca data/wilayah/puskesmas.csv (id, nama, kode, alamat, lat, lon).
// Nomor telepon dan email sengaja tidak disalin ke repositori aplikasi.
func LoadPuskesmasDB(fsys fs.FS) (map[string]PkmData, error) {
	f, err := fsys.Open("data/wilayah/puskesmas.csv")
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]PkmData{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("buka database Puskesmas: %w", err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca database Puskesmas: %w", err)
	}
	out := make(map[string]PkmData, len(rows))
	for i, r := range rows {
		if i == 0 || len(r) < 6 {
			continue
		}
		lat, err1 := strconv.ParseFloat(r[4], 64)
		lon, err2 := strconv.ParseFloat(r[5], 64)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("database Puskesmas baris %d: koordinat tidak valid", i+1)
		}
		out[r[0]] = PkmData{Kode: r[2], Alamat: r[3], Loc: Pt{Lon: lon, Lat: lat}}
	}
	return out, nil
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
func BuildPuskesmas(w *Wilayah, db map[string]PkmData) []*Puskesmas {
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
	kodeN := map[string]int{}
	for _, d := range db {
		kodeN[d.Kode]++
	}
	for _, p := range out {
		if d, ok := db[p.ID]; ok {
			p.Kode, p.Alamat, p.KodeGanda = d.Kode, d.Alamat, kodeN[d.Kode] > 1
		}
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
		p.Anchor = "pusat " + strings.ToLower(best.Jenis) + " " + best.Nama + " (indikatif)"
		if d, ok := db[p.ID]; ok {
			pt = d.Loc
			p.Anchor = "koordinat dari database Puskesmas"
		}
		p.Loc = &pt
		p.KecKode, p.KecNama = kecOf[best].Kode, kecOf[best].Nama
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
