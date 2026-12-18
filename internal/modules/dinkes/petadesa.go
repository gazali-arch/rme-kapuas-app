package dinkes

import (
	"net/http"
	"strconv"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// Peta Desa (A-Dinkes): batas desa satu kecamatan, diwarnai menurut satu tema: jumlah penduduk proyeksi (KMK 920/2025),
// jumlah Posyandu, jumlah UPKDK (Pustu, Poskesdes, Polindes; Kepbup 22/2026), atau jumlah sekolah. Hanya agregat per desa;
// tidak ada data pasien. Tema program (PWS, imunisasi, dan lain-lain) menyusul saat sumber angkanya tersedia.

// TemaPetaDesa adalah satu pilihan tema peta desa.
type TemaPetaDesa struct{ Kunci, Label, Satuan, Judul string }

// TemaDesa adalah tema yang tersedia, urut seperti di layar. Tema pertama adalah bawaan.
var TemaDesa = []TemaPetaDesa{
	{"penduduk", "Penduduk", "jiwa", "jumlah penduduk proyeksi"},
	{"posyandu", "Posyandu", "Posyandu", "jumlah Posyandu"},
	{"upkdk", "Pustu, Poskesdes, Polindes", "unit", "jumlah unit layanan kesehatan desa (UPKDK)"},
	{"sekolah", "Sekolah", "sekolah", "jumlah sekolah (SD, SMP, SMA)"},
}

func temaDipilih(kunci string) TemaPetaDesa {
	for _, t := range TemaDesa {
		if t.Kunci == kunci {
			return t
		}
	}
	return TemaDesa[0]
}

// nilaiTema mengembalikan nilai satu desa untuk tema; ok false bila datanya belum ada.
func nilaiTema(ds *publicportal.Desa, tema string, sekarang int) (int, bool) {
	if tema == "penduduk" {
		th := publicportal.TahunPenduduk(ds.Penduduk, sekarang)
		if th == 0 {
			return 0, false
		}
		return ds.Penduduk[th].Jumlah(), true
	}
	if ds.Sarana == nil {
		return 0, false
	}
	sr := ds.Sarana
	switch tema {
	case "posyandu":
		return sr.Posyandu, true
	case "upkdk":
		return sr.Pustu + sr.Poskesdes + sr.Polindes, true
	case "sekolah":
		return sr.SD + sr.SMP + sr.SMA, true
	}
	return 0, false
}

// BentukDesa adalah satu desa pada peta.
type BentukDesa struct {
	Nama, Kode, D string
	Nilai         int
	Ada           bool
	Tingkat       int
	LX, LY        float64
}

type halamanPetaDesa struct {
	Pilihan        []*publicportal.Kecamatan
	Tema           TemaPetaDesa
	Kec            *publicportal.Kecamatan
	Dasar          string
	ViewBox        string
	Bentuk         []BentukDesa
	Titik          []TitikPuskesmas
	Ubin           []publicportal.Ubin
	Maks, Tahun    int
	Total          int
	TanpaData      int // desa tanpa data untuk tema ini
	RTitik, FLabel float64
}

func (h *Handler) petaDesa(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "Peta Desa", "peringatan")
	d := &halamanPetaDesa{Tema: temaDipilih(r.URL.Query().Get("tema"))}
	if h.Peta != nil {
		d.Pilihan = h.Peta.Kecamatan
		d.Kec = h.Peta.Kec(r.URL.Query().Get("kec"))
		if d.Kec == nil && len(d.Pilihan) > 0 {
			d.Kec = d.Pilihan[0]
		}
	}
	if d.Kec != nil {
		b := d.Kec.Batas()
		proj := publicportal.NewProjection(b)
		d.ViewBox = proj.BoxFor(b)
		box := b
		if r.URL.Query().Get("dasar") == "osm" {
			d.Dasar = "osm"
			box = proj.PerluasLanskap(b, 1.6)
			d.ViewBox = proj.BoxFor(box)
			d.Ubin = proj.UbinOSM(box, 64)
			if len(d.Ubin) > 0 {
				web.BukaGambarLuar(w, publicportal.UbinHost)
			}
		}
		tinggi := proj.TinggiSVG(b)
		d.RTitik, d.FLabel = tinggi*0.012, tinggi*0.03
		jumlah := map[string]int{}
		ada := map[string]bool{}
		for _, ds := range d.Kec.Desa {
			if n, ok := nilaiTema(ds, d.Tema.Kunci, p.Now.Year()); ok {
				jumlah[ds.Kode], ada[ds.Kode] = n, true
				d.Total += n
				d.Maks = max(d.Maks, n)
				if d.Tema.Kunci == "penduduk" {
					d.Tahun = publicportal.TahunPenduduk(ds.Penduduk, p.Now.Year())
				}
			} else {
				d.TanpaData++
			}
		}
		for _, ds := range d.Kec.Desa {
			lx, ly := proj.XY(ds.Centroid)
			n := jumlah[ds.Kode]
			d.Bentuk = append(d.Bentuk, BentukDesa{Nama: ds.Nama, Kode: ds.Kode, D: proj.PathD(ds.Polys), Nilai: n, Ada: ada[ds.Kode], Tingkat: Tingkat(n, d.Maks), LX: lx, LY: ly})
		}
		for _, u := range h.lk.Units {
			lat, e1 := strconv.ParseFloat(u.Lat, 64)
			lon, e2 := strconv.ParseFloat(u.Lon, 64)
			if e1 != nil || e2 != nil || !box.Memuat(publicportal.Pt{Lon: lon, Lat: lat}) {
				continue
			}
			x, y := proj.XY(publicportal.Pt{Lon: lon, Lat: lat})
			d.Titik = append(d.Titik, TitikPuskesmas{Nama: u.Nama, X: x, Y: y})
		}
		h.catat(r, "VIEW A-Dinkes peta desa", d.Kec.Kode)
	}
	p.PetaDesa = d
	h.render(w, "dinkes_petadesa", p)
}

// TemaPilihan mengembalikan daftar tema untuk pilihan di layar.
func (halamanPetaDesa) TemaPilihan() []TemaPetaDesa { return TemaDesa }
