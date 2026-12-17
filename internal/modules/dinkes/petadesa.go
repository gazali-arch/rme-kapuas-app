package dinkes

import (
	"net/http"
	"strconv"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// Peta Desa (A-Dinkes): batas desa satu kecamatan, diwarnai menurut jumlah penduduk proyeksi (KMK 920/2025). Hanya agregat
// per desa; tidak ada data pasien. Tema program (PWS, imunisasi, dan lain-lain) menyusul saat sumber angkanya tersedia.

// BentukDesa adalah satu desa pada peta.
type BentukDesa struct {
	Nama, Kode, D string
	Penduduk      int
	Tingkat       int
	LX, LY        float64
}

type halamanPetaDesa struct {
	Pilihan        []*publicportal.Kecamatan
	Kec            *publicportal.Kecamatan
	Dasar          string
	ViewBox        string
	Bentuk         []BentukDesa
	Titik          []TitikPuskesmas
	Ubin           []publicportal.Ubin
	Maks, Tahun    int
	Total          int
	RTitik, FLabel float64
}

func (h *Handler) petaDesa(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "Peta Desa", "peringatan")
	d := &halamanPetaDesa{}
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
		for _, ds := range d.Kec.Desa {
			th := publicportal.TahunPenduduk(ds.Penduduk, p.Now.Year())
			if th != 0 {
				d.Tahun = th
				jumlah[ds.Kode] = ds.Penduduk[th].Jumlah()
				d.Total += jumlah[ds.Kode]
				d.Maks = max(d.Maks, jumlah[ds.Kode])
			}
		}
		for _, ds := range d.Kec.Desa {
			lx, ly := proj.XY(ds.Centroid)
			n := jumlah[ds.Kode]
			d.Bentuk = append(d.Bentuk, BentukDesa{Nama: ds.Nama, Kode: ds.Kode, D: proj.PathD(ds.Polys), Penduduk: n, Tingkat: Tingkat(n, d.Maks), LX: lx, LY: ly})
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
