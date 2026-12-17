package labkesda

import (
	"encoding/csv"
	"fmt"
	"io/fs"
	"strconv"
)

// TarifLab adalah satu pemeriksaan laboratorium klinik Labkesda beserta tarif retribusinya
// (data/tarif/tarif-labkesda.csv, mengikuti daftar tarif Labkesda Kab. Kapuas menurut Perda 9/2025).
type TarifLab struct {
	Kode, Kelompok, Uraian, Estimasi string
	Tarif                            int
	// Sensitif: hasil ditahan dari tampilan web dan diserahkan dengan konseling (AGENTS 13.4, Pasal 33 UU PDP).
	Sensitif bool
	Sumber   string
}

// MuatTarif membaca tarif Labkesda dari berkas data. Kode ganda, tarif nol, atau kolom kosong ditolak.
func MuatTarif(fsys fs.FS) ([]TarifLab, error) {
	const nama = "data/tarif/tarif-labkesda.csv"
	f, err := fsys.Open(nama)
	if err != nil {
		return nil, fmt.Errorf("buka %s: %w", nama, err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", nama, err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("berkas kosong: %s", nama)
	}
	kolom := map[string]int{}
	for i, h := range rows[0] {
		kolom[h] = i
	}
	for _, h := range []string{"kode", "kelompok", "uraian", "estimasi", "tarif", "sensitif", "sumber"} {
		if _, ok := kolom[h]; !ok {
			return nil, fmt.Errorf("%s: kolom %q tidak ada", nama, h)
		}
	}
	ada := map[string]bool{}
	out := make([]TarifLab, 0, len(rows)-1)
	for i, r := range rows[1:] {
		if len(r) != len(rows[0]) {
			return nil, fmt.Errorf("%s baris %d: jumlah kolom tidak sesuai", nama, i+2)
		}
		t, err := strconv.Atoi(r[kolom["tarif"]])
		x := TarifLab{Kode: r[kolom["kode"]], Kelompok: r[kolom["kelompok"]], Uraian: r[kolom["uraian"]], Estimasi: r[kolom["estimasi"]],
			Tarif: t, Sensitif: r[kolom["sensitif"]] == "ya", Sumber: r[kolom["sumber"]]}
		if err != nil || t <= 0 || x.Kode == "" || x.Kelompok == "" || x.Uraian == "" {
			return nil, fmt.Errorf("%s baris %d tidak valid", nama, i+2)
		}
		if ada[x.Kode] {
			return nil, fmt.Errorf("%s baris %d: kode %s ganda", nama, i+2, x.Kode)
		}
		ada[x.Kode] = true
		out = append(out, x)
	}
	return out, nil
}

// PakaiTarif memasang tarif Labkesda. Tanpa tarif, pendaftaran pasien mandiri ditolak.
func (s *Store) PakaiTarif(t []TarifLab) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tarif = append([]TarifLab(nil), t...)
}

// DaftarTarif mengembalikan salinan daftar tarif menurut urutan berkas.
func (s *Store) DaftarTarif() []TarifLab {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]TarifLab(nil), s.tarif...)
}

// tarifByKode dipanggil dengan s.mu terkunci atau dari kode yang tidak berbagi data tulis.
func (s *Store) tarifByKode(kode string) (TarifLab, bool) {
	for _, t := range s.tarif {
		if t.Kode == kode {
			return t, true
		}
	}
	return TarifLab{}, false
}
