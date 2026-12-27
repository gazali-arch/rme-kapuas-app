package publicportal

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

// Fasyankes adalah jumlah fasilitas dan tenaga kesehatan satu kecamatan menurut data Dinas Kesehatan Kab. Kapuas
// (data/wilayah/fasyankes-kecamatan.csv). Hanya angka agregat; belum diverifikasi.
type Fasyankes struct {
	Kode, Nama, Sumber                string
	Tahun                             int
	RumahSakit, RumahBersalin, Pkm    int
	Dokter, Paramedis                 int
	Apotek, Apoteker                  int
	PenyehatTradisional, TokoObatTrad int
}

// Tambah menjumlahkan dua baris (untuk total kabupaten).
func (f Fasyankes) Tambah(g Fasyankes) Fasyankes {
	f.RumahSakit += g.RumahSakit
	f.RumahBersalin += g.RumahBersalin
	f.Pkm += g.Pkm
	f.Dokter += g.Dokter
	f.Paramedis += g.Paramedis
	f.Apotek += g.Apotek
	f.Apoteker += g.Apoteker
	f.PenyehatTradisional += g.PenyehatTradisional
	f.TokoObatTrad += g.TokoObatTrad
	return f
}

// KodeRSUD adalah baris tenaga RSUD kabupaten yang dihitung terpisah dari kecamatan.
const KodeRSUD = "RSUD"

// muatFasyankes membaca data/wilayah/fasyankes-kecamatan.csv. Berkas boleh tidak ada.
func muatFasyankes(fsys fs.FS) (map[string]Fasyankes, error) {
	f, err := fsys.Open("data/wilayah/fasyankes-kecamatan.csv")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("buka fasyankes kecamatan: %w", err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca fasyankes kecamatan: %w", err)
	}
	out := map[string]Fasyankes{}
	for i, r := range rows {
		if i == 0 {
			continue
		}
		if len(r) < 13 {
			return nil, fmt.Errorf("fasyankes kecamatan baris %d: kolom kurang", i+1)
		}
		n := func(s string) (int, error) {
			if s == "" {
				return 0, nil
			}
			v, err := strconv.Atoi(s)
			if err != nil || v < 0 {
				return 0, fmt.Errorf("fasyankes kecamatan baris %d: angka %q tidak valid", i+1, s)
			}
			return v, nil
		}
		var x Fasyankes
		x.Kode, x.Nama, x.Sumber = r[0], r[1], r[12]
		for j, p := range []*int{&x.Tahun, &x.RumahSakit, &x.RumahBersalin, &x.Pkm, &x.Dokter, &x.Paramedis, &x.Apotek, &x.Apoteker, &x.PenyehatTradisional, &x.TokoObatTrad} {
			v, err := n(r[2+j])
			if err != nil {
				return nil, err
			}
			*p = v
		}
		out[x.Kode] = x
	}
	return out, nil
}

// FasyankesKecamatan mengembalikan data fasilitas satu kecamatan.
func (w *Wilayah) FasyankesKecamatan(kode string) (Fasyankes, bool) {
	f, ok := w.fas[kode]
	return f, ok
}

// FasyankesKabupaten menjumlahkan seluruh kecamatan; RSUD dikembalikan terpisah. ok false bila data tidak ada.
func (w *Wilayah) FasyankesKabupaten() (kab Fasyankes, rsud Fasyankes, ok bool) {
	if len(w.fas) == 0 {
		return Fasyankes{}, Fasyankes{}, false
	}
	for _, k := range w.Kecamatan {
		if f, ada := w.fas[k.Kode]; ada {
			kab = kab.Tambah(f)
			kab.Tahun, kab.Sumber = f.Tahun, f.Sumber
		}
	}
	return kab, w.fas[KodeRSUD], true
}

// TipFasyankes menyusun baris tooltip peta berisi fasilitas dan tenaga kesehatan satu kecamatan (data Dinas Kesehatan,
// agregat, belum diverifikasi). Kosong bila kecamatan tidak punya data. Nama dan alamat fasilitas tidak pernah ditampilkan.
func (w *Wilayah) TipFasyankes(kodeKec string) string {
	f, ok := w.fas[kodeKec]
	if !ok {
		return ""
	}
	judul := "Fasilitas kesehatan Kec. " + f.Nama
	if f.Tahun > 0 {
		judul += fmt.Sprintf(" (%d)", f.Tahun)
	}
	return strings.Join([]string{
		judul,
		fmt.Sprintf("Rumah sakit %d · Rumah bersalin %d", f.RumahSakit, f.RumahBersalin),
		fmt.Sprintf("Puskesmas %d · Apotek %d", f.Pkm, f.Apotek),
		fmt.Sprintf("Dokter %d · Paramedis %d · Apoteker %d", f.Dokter, f.Paramedis, f.Apoteker),
		fmt.Sprintf("Penyehat tradisional %d · Toko obat tradisional %d", f.PenyehatTradisional, f.TokoObatTrad),
		"(data Dinkes, belum diverifikasi)",
	}, "\n")
}
