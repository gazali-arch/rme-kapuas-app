package dinkes

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pws"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// Peta Desa (A-Dinkes): batas desa satu kecamatan, diwarnai menurut satu tema: jumlah penduduk proyeksi (KMK 920/2025),
// jumlah Posyandu, jumlah UPKDK (Pustu, Poskesdes, Polindes; Kepbup 22/2026), atau jumlah sekolah. Hanya agregat per desa;
// tidak ada data pasien. Tema program (PWS, imunisasi, dan lain-lain) menyusul saat sumber angkanya tersedia.

// AmbangSamar: pada tema PWS, angka desa di atas 0 dan di bawah ambang ini tidak ditampilkan (tertulis "kurang dari N") agar
// kelompok kecil tidak dapat dikenali. Nilai 5 adalah usulan awal; **Perlu konfirmasi** Dinkes (rancangan kader butir 1).
const AmbangSamar = 5

// TemaPetaDesa adalah satu pilihan tema peta desa.
type TemaPetaDesa struct{ Kunci, Label, Satuan, Judul string }

// TemaDesa adalah tema yang tersedia, urut seperti di layar. Tema pertama adalah bawaan.
var TemaDesa = buatTema()

const awalanPWS = "pws_"

func buatTema() []TemaPetaDesa {
	t := []TemaPetaDesa{
		{"penduduk", "Penduduk", "jiwa", "jumlah penduduk proyeksi"},
		{"posyandu", "Posyandu", "Posyandu", "jumlah Posyandu"},
		{"upkdk", "Pustu, Poskesdes, Polindes", "unit", "jumlah unit layanan kesehatan desa (UPKDK)"},
		{"sekolah", "Sekolah", "sekolah", "jumlah sekolah (SD, SMP, SMA)"},
	}
	for _, ind := range pws.Daftar {
		t = append(t, TemaPetaDesa{awalanPWS + ind.Kode, "PWS: " + ind.Singkat, "pasien", "capaian PWS " + ind.Nama + " (pasien unik dalam bulan terpilih)"})
	}
	return t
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
func nilaiTema(ds *publicportal.Desa, tema string, sekarang int, capaianPWS map[string]map[string]int) (int, bool) {
	if kode, ok := strings.CutPrefix(tema, awalanPWS); ok {
		m, ada := capaianPWS[ds.Kode]
		if !ada {
			return 0, false
		}
		n, ada := m[kode]
		return n, ada
	}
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
	Samar         bool // angka kecil disamarkan (tema PWS)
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
	PWS            bool
	Bulan          string
	BulanLabel     string
	PilihanBulan   []PilihanBulan
	Samar          int // desa dengan angka disamarkan
	AmbangSamar    int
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
		var capaianPWS map[string]map[string]int
		if d.PWS = strings.HasPrefix(d.Tema.Kunci, awalanPWS); d.PWS {
			awal := bulanDipilih(r.URL.Query().Get("bulan"), p.Now)
			d.Bulan, d.BulanLabel, d.PilihanBulan, d.AmbangSamar = awal.Format("2006-01"), namaPeriode(awal), pilihanBulan(p.Now), AmbangSamar
			capaianPWS = h.capaianPWS(d.Kec, awal)
		}
		jumlah := map[string]int{}
		ada := map[string]bool{}
		samar := map[string]bool{}
		for _, ds := range d.Kec.Desa {
			if n, ok := nilaiTema(ds, d.Tema.Kunci, p.Now.Year(), capaianPWS); ok {
				jumlah[ds.Kode], ada[ds.Kode] = n, true
				if d.PWS && n > 0 && n < AmbangSamar {
					samar[ds.Kode] = true
					d.Samar++
					continue
				}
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
			tk := Tingkat(n, d.Maks)
			if samar[ds.Kode] {
				n, tk = 0, 1 // nilai asli tidak dikirim ke layar
			}
			d.Bentuk = append(d.Bentuk, BentukDesa{Nama: ds.Nama, Kode: ds.Kode, D: proj.PathD(ds.Polys), Nilai: n, Ada: ada[ds.Kode], Tingkat: tk, Samar: samar[ds.Kode], LX: lx, LY: ly})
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

// capaianPWS menghitung capaian PWS (pasien unik per indikator, dalam satu bulan) tiap desa di kecamatan, dari Puskesmas
// pemilik wilayah kerja desa itu. Kosong bila sumber hitung tidak dipasang.
func (h *Handler) capaianPWS(kec *publicportal.Kecamatan, awal time.Time) map[string]map[string]int {
	if h.PWSHitung == nil {
		return nil
	}
	dalam := map[string]bool{}
	for _, ds := range kec.Desa {
		dalam[ds.Kode] = true
	}
	perUnit := map[string][]loket.DesaOpsi{}
	for _, x := range h.lk.Desa {
		if dalam[x.Kode] {
			perUnit[x.Puskesmas] = append(perUnit[x.Puskesmas], x)
		}
	}
	out := map[string]map[string]int{}
	for _, u := range h.lk.Units {
		desa := perUnit[u.Nama]
		if len(desa) == 0 {
			continue
		}
		for _, ds := range h.PWSHitung(u, desa, awal).Desa {
			if !dalam[ds.Kode] {
				continue
			}
			m := map[string]int{}
			for _, b := range ds.Baris {
				m[b.Indikator.Kode] = b.Capaian
			}
			out[ds.Kode] = m
		}
	}
	return out
}
