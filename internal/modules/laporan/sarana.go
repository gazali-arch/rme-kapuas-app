package laporan

import (
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"sort"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Sarana adalah master sarana wilayah kerja dari data berversi: UPKDK (Pustu, Poskesdes, Polindes; Keputusan Bupati
// Kapuas 22/DINKES/000/XII.2026), Posyandu (data Posyandu Dinkes 2026), dan sekolah (daftar sekolah 2026-11), masing-masing
// dengan kode desa. Kelompok jenjang sekolah (sd, sltp, slta) dari data/wilayah/jenjang-sekolah.csv.
type Sarana struct {
	Item    []ItemSarana
	jenjang map[string]string // jenjang -> kelompok
}

// ItemSarana adalah satu sarana.
type ItemSarana struct {
	ID, Jenis, Kategori, Nama, KodeDesa string // Jenis "upkdk", "posyandu", "sekolah"; Kategori: Pustu/Poskesdes/Polindes atau jenjang
	Status, Catatan                     string
}

// MuatSarana membaca master sarana. Berkas boleh tidak ada.
func MuatSarana(fsys fs.FS) (*Sarana, error) {
	s := &Sarana{jenjang: map[string]string{}}
	baca := func(nama string, min int, f func(r []string)) error {
		rows, err := bacaCSVSasaran(fsys, "data/wilayah/"+nama)
		if err != nil || rows == nil {
			return err
		}
		ada := map[string]bool{}
		for i, r := range rows[1:] {
			if len(r) < min || r[0] == "" {
				return fmt.Errorf("%s baris %d tidak valid", nama, i+2)
			}
			if min >= 3 {
				if ada[r[0]] {
					return fmt.Errorf("%s baris %d: id %s ganda", nama, i+2, r[0])
				}
				ada[r[0]] = true
			}
			f(r)
		}
		return nil
	}
	if err := baca("jenjang-sekolah.csv", 2, func(r []string) { s.jenjang[r[1]] = r[0] }); err != nil {
		return nil, err
	}
	if err := baca("upkdk.csv", 5, func(r []string) {
		s.Item = append(s.Item, ItemSarana{ID: r[0], Jenis: "upkdk", Kategori: r[1], Nama: r[2], KodeDesa: r[3], Catatan: r[4]})
	}); err != nil {
		return nil, err
	}
	if err := baca("posyandu.csv", 3, func(r []string) {
		s.Item = append(s.Item, ItemSarana{ID: r[0], Jenis: "posyandu", Kategori: "Posyandu", Nama: r[1], KodeDesa: r[2]})
	}); err != nil {
		return nil, err
	}
	if err := baca("sekolah.csv", 5, func(r []string) {
		s.Item = append(s.Item, ItemSarana{ID: r[0], Jenis: "sekolah", Kategori: r[1], Status: r[2], Nama: r[3], KodeDesa: r[4]})
	}); err != nil {
		return nil, err
	}
	return s, nil
}

// cocok menyatakan apakah sarana termasuk sumber, mis. "posyandu", "upkdk:Pustu", "upkdk:Poskesdes,Polindes", "sekolah:sd".
func (s *Sarana) cocok(x ItemSarana, sumber string) bool {
	jenis, kat, _ := strings.Cut(sumber, ":")
	if x.Jenis != jenis {
		return false
	}
	if kat == "" {
		return true
	}
	for _, k := range strings.Split(kat, ",") {
		if x.Kategori == k || (x.Jenis == "sekolah" && s.jenjang[x.Kategori] == k) {
			return true
		}
	}
	return false
}

// SumberSah menyatakan apakah sumber dikenal.
func SumberSah(sumber string) bool {
	jenis, _, _ := strings.Cut(sumber, ":")
	return jenis == "upkdk" || jenis == "posyandu" || jenis == "sekolah"
}

// Daftar mengembalikan sarana menurut sumber pada desa-desa (kode desa), urut desa lalu nama.
func (s *Sarana) Daftar(sumber string, kodeDesa []string) []ItemSarana {
	if s == nil {
		return nil
	}
	urut := map[string]int{}
	for i, k := range kodeDesa {
		urut[k] = i + 1
	}
	var out []ItemSarana
	for _, x := range s.Item {
		if urut[x.KodeDesa] > 0 && s.cocok(x, sumber) {
			out = append(out, x)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if urut[out[i].KodeDesa] != urut[out[j].KodeDesa] {
			return urut[out[i].KodeDesa] < urut[out[j].KodeDesa]
		}
		return out[i].Nama < out[j].Nama
	})
	return out
}

// Hitung mengembalikan jumlah sarana menurut sumber pada desa-desa; ok=false bila master belum dimuat.
func (s *Sarana) Hitung(sumber string, kodeDesa []string) (int, bool) {
	if s == nil || len(s.Item) == 0 {
		return 0, false
	}
	return len(s.Daftar(sumber, kodeDesa)), true
}

// BarisSarana adalah satu baris rekap sarana (desa atau Puskesmas).
type BarisSarana struct {
	Nama                                 string
	Pustu, Poskesdes, Polindes, Posyandu int
	SD, SLTP, SLTA                       int
	Item                                 []ItemSarana // rincian UPKDK dan Posyandu (lingkup Puskesmas)
}

func (s *Sarana) rekap(nama string, kode []string, rinci bool) BarisSarana {
	h := func(sumber string) int { n, _ := s.Hitung(sumber, kode); return n }
	b := BarisSarana{Nama: nama, Pustu: h("upkdk:Pustu"), Poskesdes: h("upkdk:Poskesdes"), Polindes: h("upkdk:Polindes"),
		Posyandu: h("posyandu"), SD: h("sekolah:sd"), SLTP: h("sekolah:sltp"), SLTA: h("sekolah:slta")}
	if rinci {
		b.Item = append(s.Daftar("upkdk", kode), s.Daftar("posyandu", kode)...)
	}
	return b
}

func (b *BarisSarana) tambah(x BarisSarana) {
	b.Pustu, b.Poskesdes, b.Polindes, b.Posyandu = b.Pustu+x.Pustu, b.Poskesdes+x.Poskesdes, b.Polindes+x.Polindes, b.Posyandu+x.Posyandu
	b.SD, b.SLTP, b.SLTA = b.SD+x.SD, b.SLTP+x.SLTP, b.SLTA+x.SLTA
}

type saranaPage struct {
	pageBase
	Lingkup  Lingkup
	Lingkups []PilihanLingkup
	Kab      bool
	Baris    []BarisSarana
	Jumlah   BarisSarana
}

// sarana menampilkan master sarana wilayah kerja: per desa (lingkup Puskesmas) atau per Puskesmas (lingkup kabupaten).
func (h *Handler) sarana(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Data sarana wilayah kerja")
	b.Tab = "sarana"
	d := saranaPage{pageBase: b}
	d.Lingkup, d.Lingkups = h.lingkupIsian(r, b.Unit)
	d.Kab = d.Lingkup.Kode == "kab"
	kodeUnit := func(u loket.Unit) map[string]string {
		m := map[string]string{}
		for _, x := range h.rj.Lk.Desa {
			if x.Puskesmas == u.Nama {
				m[x.Nama] = x.Kode
			}
		}
		return m
	}
	d.Jumlah = BarisSarana{Nama: d.Lingkup.Label}
	if h.Sarana != nil {
		for _, u := range d.Lingkup.Units {
			kode := kodeUnit(u)
			if d.Kab {
				var semua []string
				for _, k := range kode {
					semua = append(semua, k)
				}
				x := h.Sarana.rekap(u.Nama, semua, false)
				d.Baris = append(d.Baris, x)
				d.Jumlah.tambah(x)
				continue
			}
			for _, desa := range h.DesaWilayah(u) {
				x := h.Sarana.rekap(desa, []string{kode[desa]}, true)
				d.Baris = append(d.Baris, x)
				d.Jumlah.tambah(x)
			}
		}
	}
	if err := h.r.Render(w, http.StatusOK, "laporan_sarana", "layout", d); err != nil {
		log.Printf("render laporan_sarana: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}
