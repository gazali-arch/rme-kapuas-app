package laporan

import (
	"encoding/csv"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"strings"
)

// Katalog laporan berversi (data/laporan/katalog.csv): laporan dikelompokkan per tema dan subtema, masing-masing
// dengan periode, sumber data, dan status ketersediaan di prototipe.

// Sumber data laporan.
const (
	SumberOtomatis = "otomatis" // seluruhnya dihitung dari RME
	SumberCampuran = "campuran" // sebagian dari RME, sisanya diisi Puskesmas atau diambil dari e-PKP
	SumberManual   = "manual"   // diisi Puskesmas
	SumberEPKP     = "epkp"     // dari aplikasi e-PKP
)

// ItemKatalog adalah satu laporan.
type ItemKatalog struct {
	Versi, Tema, Subtema, Kode, Judul, Periode, Sumber, Status, Rute, Keterangan string
}

// Tersedia menyatakan apakah laporan sudah dapat dibuka.
func (i ItemKatalog) Tersedia() bool { return i.Status == "tersedia" && i.Rute != "" }

// Subtema adalah kelompok laporan di bawah satu tema.
type Subtema struct {
	Nama string
	Item []ItemKatalog
}

// Tema adalah kelompok laporan teratas.
type Tema struct {
	Nama    string
	Subtema []Subtema
}

// MuatKatalog membaca katalog laporan dan mengelompokkannya menurut urutan berkas.
func MuatKatalog(fsys fs.FS) ([]Tema, error) {
	f, err := fsys.Open("data/laporan/katalog.csv")
	if err != nil {
		return nil, fmt.Errorf("buka katalog laporan: %w", err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca katalog laporan: %w", err)
	}
	var out []Tema
	kode := map[string]bool{}
	for i, r := range rows[1:] {
		if len(r) < 10 {
			return nil, fmt.Errorf("katalog laporan baris %d: kolom kurang", i+2)
		}
		it := ItemKatalog{Versi: r[0], Tema: r[1], Subtema: r[2], Kode: r[3], Judul: r[4], Periode: r[5], Sumber: r[6], Status: r[7], Rute: r[8], Keterangan: r[9]}
		switch {
		case it.Tema == "" || it.Kode == "" || it.Judul == "" || kode[it.Kode]:
			return nil, fmt.Errorf("katalog laporan baris %d tidak valid", i+2)
		case it.Sumber != SumberOtomatis && it.Sumber != SumberCampuran && it.Sumber != SumberManual && it.Sumber != SumberEPKP:
			return nil, fmt.Errorf("katalog laporan baris %d: sumber %q tidak dikenal", i+2, it.Sumber)
		case it.Status != "tersedia" && it.Status != "rencana":
			return nil, fmt.Errorf("katalog laporan baris %d: status %q tidak dikenal", i+2, it.Status)
		case it.Status == "tersedia" && !strings.HasPrefix(it.Rute, "/rme/"):
			return nil, fmt.Errorf("katalog laporan baris %d: laporan tersedia tanpa rute", i+2)
		}
		kode[it.Kode] = true
		if len(out) == 0 || out[len(out)-1].Nama != it.Tema {
			out = append(out, Tema{Nama: it.Tema})
		}
		t := &out[len(out)-1]
		if len(t.Subtema) == 0 || t.Subtema[len(t.Subtema)-1].Nama != it.Subtema {
			t.Subtema = append(t.Subtema, Subtema{Nama: it.Subtema})
		}
		s := &t.Subtema[len(t.Subtema)-1]
		s.Item = append(s.Item, it)
	}
	return out, nil
}

type katalogPage struct {
	pageBase
	Tema             []Tema
	Tersedia, Jumlah int
}

func (h *Handler) katalog(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Daftar laporan")
	b.Tab = "katalog"
	d := katalogPage{pageBase: b, Tema: h.Katalog}
	for _, t := range h.Katalog {
		for _, s := range t.Subtema {
			for _, it := range s.Item {
				d.Jumlah++
				if it.Tersedia() {
					d.Tersedia++
				}
			}
		}
	}
	if err := h.r.Render(w, http.StatusOK, "laporan_katalog", "layout", d); err != nil {
		log.Printf("render laporan_katalog: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}
