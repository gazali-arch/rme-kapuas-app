package publicportal

import (
	"fmt"
	"math"
)

// Ubin adalah satu gambar ubin peta dasar OpenStreetMap beserta kotaknya dalam satuan SVG proyeksi peta.
type Ubin struct {
	URL        string
	X, Y, W, H float64
}

// UbinHost adalah satu-satunya alamat peta dasar; CSP halaman peta hanya membuka alamat ini.
const UbinHost = "https://tile.openstreetmap.org"

func ubinX(lon float64, z int) float64 { return (lon + 180) / 360 * math.Exp2(float64(z)) }

func ubinY(lat float64, z int) float64 {
	r := lat * math.Pi / 180
	return (1 - math.Log(math.Tan(r)+1/math.Cos(r))/math.Pi) / 2 * math.Exp2(float64(z))
}

func ubinLon(x float64, z int) float64 { return x/math.Exp2(float64(z))*360 - 180 }

func ubinLat(y float64, z int) float64 {
	n := math.Pi - 2*math.Pi*y/math.Exp2(float64(z))
	return math.Atan(math.Sinh(n)) * 180 / math.Pi
}

// UbinOSM memilih tingkat zoom tertinggi (maksimal 12) yang menutup b dengan paling banyak maks ubin, lalu menempatkan
// tiap ubin pada koordinat SVG proyeksi p. Ubin diletakkan lewat sudut barat laut dan tenggara masing-masing, sehingga
// sejajar dengan poligon wilayah walau proyeksi p bukan Mercator. Mengembalikan nil bila tak ada zoom yang memenuhi.
func (p Projection) UbinOSM(b Bounds, maks int) []Ubin {
	for z := 12; z >= 4; z-- {
		x0, x1 := int(math.Floor(ubinX(b.MinLon, z))), int(math.Floor(ubinX(b.MaxLon, z)))
		y0, y1 := int(math.Floor(ubinY(b.MaxLat, z))), int(math.Floor(ubinY(b.MinLat, z)))
		if (x1-x0+1)*(y1-y0+1) > maks {
			continue
		}
		var out []Ubin
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				ax, ay := p.XY(Pt{Lon: ubinLon(float64(x), z), Lat: ubinLat(float64(y), z)})
				bx, by := p.XY(Pt{Lon: ubinLon(float64(x+1), z), Lat: ubinLat(float64(y+1), z)})
				out = append(out, Ubin{URL: fmt.Sprintf("%s/%d/%d/%d.png", UbinHost, z, x, y), X: round1(ax), Y: round1(ay), W: round1(bx - ax), H: round1(by - ay)})
			}
		}
		return out
	}
	return nil
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// PerluasLanskap memperlebar b ke kiri dan kanan (sekitar titik tengahnya) sampai lebar:tinggi peta minimal rasio. Wilayah
// yang tinggi dan sempit seperti Kapuas tampil di tengah kanvas lebar dengan peta dasar mengisi sisi kiri dan kanannya,
// bukan ruang kosong. Bila b sudah cukup lebar, b dikembalikan apa adanya.
func (p Projection) PerluasLanskap(b Bounds, rasio float64) Bounds {
	w := (b.MaxLon - b.MinLon) * p.cosLat * p.Scale
	h := (b.MaxLat - b.MinLat) * p.Scale
	if rasio <= 0 || h <= 0 || w >= h*rasio {
		return b
	}
	tambah := (h*rasio - w) / (p.cosLat * p.Scale) // derajat bujur total
	b.MinLon -= tambah / 2
	b.MaxLon += tambah / 2
	return b
}

// TinggiSVG mengembalikan tinggi b dalam satuan SVG proyeksi p.
func (p Projection) TinggiSVG(b Bounds) float64 { return (b.MaxLat - b.MinLat) * p.Scale }

// Batas mengembalikan kotak pembatas kecamatan ditambah margin 4% agar tepi wilayah tidak menempel pada bingkai peta.
func (k *Kecamatan) Batas() Bounds {
	b := boundsOf(k.Polys)
	dx, dy := (b.MaxLon-b.MinLon)*0.04, (b.MaxLat-b.MinLat)*0.04
	return Bounds{MinLon: b.MinLon - dx, MaxLon: b.MaxLon + dx, MinLat: b.MinLat - dy, MaxLat: b.MaxLat + dy}
}

// Memuat menyatakan titik geografis ada di dalam kotak b.
func (b Bounds) Memuat(pt Pt) bool {
	return pt.Lon >= b.MinLon && pt.Lon <= b.MaxLon && pt.Lat >= b.MinLat && pt.Lat <= b.MaxLat
}
