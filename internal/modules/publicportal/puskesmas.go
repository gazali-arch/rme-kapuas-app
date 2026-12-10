package publicportal

import (
	"log"
	"regexp"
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
	Desa  string // nama desa penanda lokasi (opsional)
	Kec   string // nama kecamatan penanda
}

// Daftar 26 Puskesmas dari PRD Bagian 2 butir 3. Penanda lokasi adalah tebakan prototipe
// (pusat desa/kecamatan) dan WAJIB diganti dengan koordinat resmi dari master data.
var pkmSeeds = []pkmSeed{
	{"Terusan Tengah", true, "", "Bataguh"},
	{"Pulau Kupang", true, "Pulau Kupang", "Bataguh"},
	{"Anjir Serapat", true, "Anjir Serapat Tengah", "Kapuas Timur"},
	{"Lupak", true, "Lupak Dalam", "Kapuas Kuala"},
	{"Tamban Catur", true, "", "Tamban Catur"},
	{"Dadahup", true, "Dadahup", "Dadahup"},
	{"Mandomai", true, "Mandomai", "Kapuas Barat"},
	{"Mantangai", true, "Mantangai Hilir", "Mantangai"},
	{"Danau Rawah", true, "Danau Rawah", "Mantangai"},
	{"Lamunti", true, "Lamunti", "Mantangai"},
	{"Timpah", true, "Timpah", "Timpah"},
	{"Pujon", true, "Pujon", "Kapuas Tengah"},
	{"Sei Hanyo", true, "Sei Hanyo", "Kapuas Hulu"},
	{"Tamban Baru", false, "Tamban Baru Tengah", "Tamban Catur"},
	{"Pulau Telo", false, "Pulau Telo", "Selat"},
	{"Panamas", false, "Panamas", "Selat"},
	{"Selat", false, "Selat Tengah", "Selat"},
	{"Melati", false, "", "Selat"},
	{"Basarang", false, "Basarang", "Basarang"},
	{"Barimba", false, "Barimba", "Kapuas Hilir"},
	{"Sei Tatas", false, "Sei Tatas", "Pulau Petak"},
	{"Palangkau", false, "Palangkau Baru", "Kapuas Murung"},
	{"Palingkau", false, "Palingkau Baru", "Kapuas Murung"},
	{"Talekung Punei", false, "Talekung Punei", "Kapuas Murung"},
	{"Jangkang", false, "Jangkang", "Pasak Talawang"},
	{"Sei Pinang", false, "Sei Pinang", "Mandau Talawang"},
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// BuildPuskesmas menempatkan Puskesmas contoh pada peta bila penandanya ditemukan.
func BuildPuskesmas(w *Wilayah) []*Puskesmas {
	out := make([]*Puskesmas, 0, len(pkmSeeds))
	for _, s := range pkmSeeds {
		p := &Puskesmas{
			ID:    "pkm-" + strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(s.Nama), "-"), "-"),
			Nama:  "Puskesmas " + s.Nama,
			Ranap: s.Ranap,
		}
		if s.Kec != "" {
			for _, k := range w.Kecamatan {
				if k.Nama != s.Kec {
					continue
				}
				p.KecKode, p.KecNama = k.Kode, k.Nama
				pt := k.Centroid
				p.Anchor = "pusat kecamatan " + k.Nama
				if s.Desa != "" {
					found := false
					for _, d := range k.Desa {
						if d.Nama == s.Desa {
							pt, found = d.Centroid, true
							p.Anchor = "pusat " + strings.ToLower(d.Jenis) + " " + d.Nama
							break
						}
					}
					if !found {
						log.Printf("peringatan: penanda %q tidak ditemukan di kecamatan %s", s.Desa, s.Kec)
					}
				}
				p.Loc = &pt
				break
			}
		}
		out = append(out, p)
	}
	return out
}
