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
	// Perkiraan bernilai true bila titik di peta adalah pusat desa, bukan koordinat Puskesmas.
	Perkiraan bool
	Kode      string // kode Puskesmas menurut KMK 1206/2026
	Alamat    string
	// Kemampuan pelayanan dan karakteristik wilayah kerja menurut KMK 1206/2026.
	Kemampuan     string
	Karakteristik string
	Wilker        []*Desa // wilayah kerja (desa/kelurahan)
}

// PkmData adalah data satu Puskesmas dari data/wilayah/puskesmas.csv (KMK 1206/2026 dan database Puskesmas).
type PkmData struct {
	Kode, Alamat, Kemampuan, Karakteristik string
	Loc                                    Pt
}

// LoadPuskesmasDB membaca data/wilayah/puskesmas.csv. Kolom dibaca menurut nama header.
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
	if len(rows) == 0 {
		return out, nil
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[h] = i
	}
	for _, need := range []string{"id", "kode", "kemampuan", "karakteristik", "alamat", "lat", "lon"} {
		if _, ok := col[need]; !ok {
			return nil, fmt.Errorf("database Puskesmas: kolom %q tidak ada", need)
		}
	}
	for i, r := range rows[1:] {
		get := func(k string) string { return r[col[k]] }
		lat, err1 := strconv.ParseFloat(get("lat"), 64)
		lon, err2 := strconv.ParseFloat(get("lon"), 64)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("database Puskesmas baris %d: koordinat tidak valid", i+2)
		}
		out[get("id")] = PkmData{Kode: get("kode"), Alamat: get("alamat"), Kemampuan: get("kemampuan"), Karakteristik: get("karakteristik"), Loc: Pt{Lon: lon, Lat: lat}}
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
	for _, p := range out {
		if d, ok := db[p.ID]; ok {
			p.Kode, p.Alamat, p.Kemampuan, p.Karakteristik = d.Kode, d.Alamat, d.Kemampuan, d.Karakteristik
			p.Ranap = d.Kemampuan == "Rawat Inap" // KMK 1206/2026 menjadi acuan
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
		p.Anchor = "pusat " + strings.ToLower(best.Jenis) + " " + best.Nama
		p.Perkiraan = true
		if d, ok := db[p.ID]; ok {
			pt = d.Loc
			p.Anchor, p.Perkiraan = "", false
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
