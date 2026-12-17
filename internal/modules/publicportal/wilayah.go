// Package publicportal melayani halaman depan publik, peta wilayah, profil Puskesmas, dan layar masuk.
package publicportal

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Pt adalah titik geografis (derajat, WGS84).
type Pt struct{ Lon, Lat float64 }

// Kecamatan adalah satu kecamatan beserta desa/kelurahan di dalamnya.
type Kecamatan struct {
	Kode     string
	Nama     string
	Polys    [][][]Pt
	Centroid Pt
	Desa     []*Desa
}

// Desa adalah satu desa atau kelurahan.
type Desa struct {
	PkmID    string // ID Puskesmas pemilik wilayah kerja desa ini
	Kode     string
	Nama     string
	Jenis    string
	KecKode  string
	Polys    [][][]Pt
	Centroid Pt
	Sarana   *Sarana // jumlah sarana pada desa; nil bila belum ada data
	// Penduduk per tahun (proyeksi KMK 920/2025); kosong bila belum ada data.
	Penduduk map[int]Penduduk
}

// Penduduk adalah jumlah penduduk satu desa pada satu tahun.
type Penduduk struct{ LakiLaki, Perempuan int }

// Jumlah mengembalikan total jiwa.
func (p Penduduk) Jumlah() int { return p.LakiLaki + p.Perempuan }

// TahunPenduduk memilih tahun data penduduk yang ditampilkan: tahun berjalan bila ada, jika tidak tahun terdekat
// sesudahnya, jika tidak ada juga tahun terakhir yang tersedia. 0 bila tidak ada data.
func TahunPenduduk(data map[int]Penduduk, sekarang int) int {
	pilih, terakhir := 0, 0
	for th := range data {
		if th >= sekarang && (pilih == 0 || th < pilih) {
			pilih = th
		}
		if th > terakhir {
			terakhir = th
		}
	}
	if pilih == 0 {
		return terakhir
	}
	return pilih
}

// Ribuan menulis bilangan dengan titik pemisah ribuan, mis. 443276 -> "443.276".
func Ribuan(n int) string {
	s := strconv.Itoa(n)
	if n < 0 {
		return "-" + Ribuan(-n)
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s
}

// Sarana adalah jumlah sarana kesehatan dan pendidikan pada satu desa/kelurahan.
// Nilai -1 berarti datanya belum ada (kolom kosong pada CSV).
type Sarana struct {
	Pustu, Poskesdes, Polindes, Posyandu, SD, SMP, SMA int
	Status                                             string // nama sumber data
}

// KabKonteks adalah satu kabupaten sekitar yang hanya dipakai sebagai latar peta (netral).
type KabKonteks struct {
	Kode  string
	Nama  string
	Polys [][][]Pt
	Label Pt
}

// Siluet adalah bentuk pulau/provinsi sekitar untuk tingkat zoom terluar (opsional).
type Siluet struct {
	Nama  string
	Latar bool // wilayah di luar Kalimantan, hanya sebagai latar redup
	Polys [][][]Pt
	Label Pt
}

// Wilayah menyimpan seluruh batas wilayah Kab. Kapuas beserta latar di sekitarnya.
type Wilayah struct {
	Kecamatan []*Kecamatan
	Konteks   []*KabKonteks
	Pulau     []*Siluet
	byKode    map[string]*Kecamatan
	fas       map[string]Fasyankes // fasilitas dan tenaga kesehatan per kecamatan (fasyankes.go)
	Proj      Projection
	// Cakupan peta untuk tiap tingkat zoom: Kapuas+margin, seluruh provinsi, pulau (jika ada).
	Levels []Bounds
	// Nama tingkat zoom untuk ditampilkan ke pengguna.
	LevelNames []string
}

type geoCollection struct {
	Features []struct {
		Properties map[string]string `json:"properties"`
		Geometry   struct {
			Coordinates [][][][]float64 `json:"coordinates"`
		} `json:"geometry"`
	} `json:"features"`
}

// LoadWilayah membaca kecamatan.geojson dan desa.geojson dari fsys.
func LoadWilayah(fsys fs.FS) (*Wilayah, error) {
	kec, err := readCollection(fsys, "data/wilayah/kecamatan.geojson")
	if err != nil {
		return nil, err
	}
	desa, err := readCollection(fsys, "data/wilayah/desa.geojson")
	if err != nil {
		return nil, err
	}
	w := &Wilayah{byKode: make(map[string]*Kecamatan)}
	for _, f := range kec.Features {
		k := &Kecamatan{Kode: f.Properties["kode"], Nama: f.Properties["nama"], Polys: toPolys(f.Geometry.Coordinates)}
		k.Centroid = centroid(k.Polys)
		w.Kecamatan = append(w.Kecamatan, k)
		w.byKode[k.Kode] = k
	}
	sort.Slice(w.Kecamatan, func(i, j int) bool { return w.Kecamatan[i].Kode < w.Kecamatan[j].Kode })
	for _, f := range desa.Features {
		d := &Desa{
			Kode: f.Properties["kode"], Nama: f.Properties["nama"],
			Jenis: f.Properties["jenis"], KecKode: f.Properties["kec_kode"],
			Polys: toPolys(f.Geometry.Coordinates),
		}
		d.Centroid = centroid(d.Polys)
		k, ok := w.byKode[d.KecKode]
		if !ok {
			return nil, fmt.Errorf("desa %s merujuk kecamatan %q yang tidak ada", d.Kode, d.KecKode)
		}
		k.Desa = append(k.Desa, d)
	}
	for _, k := range w.Kecamatan {
		sort.Slice(k.Desa, func(i, j int) bool { return k.Desa[i].Nama < k.Desa[j].Nama })
	}
	var all [][][]Pt
	for _, k := range w.Kecamatan {
		all = append(all, k.Polys...)
	}
	kapuas := boundsOf(all)
	w.Proj = NewProjection(kapuas)

	if err := w.loadWilayahKerja(fsys); err != nil {
		return nil, err
	}

	if err := w.loadSarana(fsys); err != nil {
		return nil, err
	}
	if err := w.loadPenduduk(fsys); err != nil {
		return nil, err
	}
	if w.fas, err = muatFasyankes(fsys); err != nil {
		return nil, err
	}
	if err := w.loadKonteks(fsys); err != nil {
		return nil, err
	}
	if err := w.loadPulau(fsys); err != nil {
		return nil, err
	}

	// Tingkat 0: Kapuas dengan margin agar tetangga terlihat. Tingkat 1: seluruh provinsi sekitar.
	l0 := Bounds{MinLon: kapuas.MinLon - 0.5, MaxLon: kapuas.MaxLon + 0.5, MinLat: kapuas.MinLat - 0.45, MaxLat: kapuas.MaxLat + 0.45}
	w.Levels = []Bounds{l0}
	w.LevelNames = []string{"Kabupaten Kapuas"}
	if len(w.Konteks) > 0 {
		l1 := kapuas
		for _, k := range w.Konteks {
			l1 = unionBounds(l1, boundsOf(k.Polys))
		}
		w.Levels = append(w.Levels, padBounds(l1, 0.03))
		w.LevelNames = append(w.LevelNames, "Provinsi Kalimantan Tengah")
	}
	if len(w.Pulau) > 0 {
		// Cakupan tingkat pulau hanya Kalimantan (tanpa pulau latar) ditambah Kalimantan Tengah.
		var polys [][][]Pt
		for _, s := range w.Pulau {
			if !s.Latar {
				polys = append(polys, s.Polys...)
			}
		}
		if len(polys) > 0 {
			b := boundsOf(polys)
			if len(w.Levels) > 1 {
				b = unionBounds(b, w.Levels[1])
			}
			w.Levels = append(w.Levels, padBounds(b, 0.03))
			w.LevelNames = append(w.LevelNames, "Pulau Kalimantan")
		}
	}
	return w, nil
}

type konteksCollection struct {
	Features []struct {
		Properties map[string]string `json:"properties"`
		Geometry   struct {
			Coordinates [][][][]float64 `json:"coordinates"`
		} `json:"geometry"`
	} `json:"features"`
}

func (w *Wilayah) loadKonteks(fsys fs.FS) error {
	b, err := fs.ReadFile(fsys, "data/wilayah/konteks.geojson")
	if errors.Is(err, fs.ErrNotExist) {
		return nil // latar opsional
	}
	if err != nil {
		return fmt.Errorf("baca konteks: %w", err)
	}
	var c konteksCollection
	if err := json.Unmarshal(b, &c); err != nil {
		return fmt.Errorf("urai konteks: %w", err)
	}
	by := map[string]*KabKonteks{}
	for _, f := range c.Features {
		kode := f.Properties["kab_kode"]
		k := by[kode]
		if k == nil {
			k = &KabKonteks{Kode: kode, Nama: f.Properties["kab_nama"]}
			by[kode] = k
			w.Konteks = append(w.Konteks, k)
		}
		k.Polys = append(k.Polys, toPolys(f.Geometry.Coordinates)...)
	}
	sort.Slice(w.Konteks, func(i, j int) bool { return w.Konteks[i].Kode < w.Konteks[j].Kode })
	for _, k := range w.Konteks {
		k.Label = weightedCentroid(k.Polys)
	}
	return nil
}

func (w *Wilayah) loadPulau(fsys fs.FS) error {
	b, err := fs.ReadFile(fsys, "data/wilayah/pulau.geojson")
	if errors.Is(err, fs.ErrNotExist) {
		return nil // siluet pulau opsional
	}
	if err != nil {
		return fmt.Errorf("baca pulau: %w", err)
	}
	var c konteksCollection
	if err := json.Unmarshal(b, &c); err != nil {
		return fmt.Errorf("urai pulau: %w", err)
	}
	by := map[string]*Siluet{}
	for _, f := range c.Features {
		nama, latar := f.Properties["nama"], f.Properties["latar"] == "1"
		key := fmt.Sprintf("%s|%t", nama, latar)
		sl := by[key]
		if sl == nil {
			sl = &Siluet{Nama: nama, Latar: latar}
			by[key] = sl
			w.Pulau = append(w.Pulau, sl)
		}
		sl.Polys = append(sl.Polys, toPolys(f.Geometry.Coordinates)...)
	}
	for _, sl := range w.Pulau {
		sl.Label = weightedCentroid(sl.Polys)
	}
	return nil
}

// weightedCentroid merata-ratakan titik berat tiap poligon dengan bobot luasnya.
func weightedCentroid(polys [][][]Pt) Pt {
	var sx, sy, sw float64
	for _, p := range polys {
		if len(p) == 0 {
			continue
		}
		a := math.Abs(signedArea(p[0]))
		c := centroid([][][]Pt{p})
		sx += c.Lon * a
		sy += c.Lat * a
		sw += a
	}
	if sw == 0 {
		return Pt{}
	}
	return Pt{Lon: sx / sw, Lat: sy / sw}
}

func unionBounds(a, b Bounds) Bounds {
	return Bounds{
		MinLon: math.Min(a.MinLon, b.MinLon), MaxLon: math.Max(a.MaxLon, b.MaxLon),
		MinLat: math.Min(a.MinLat, b.MinLat), MaxLat: math.Max(a.MaxLat, b.MaxLat),
	}
}

func padBounds(b Bounds, frac float64) Bounds {
	dx, dy := (b.MaxLon-b.MinLon)*frac, (b.MaxLat-b.MinLat)*frac
	return Bounds{MinLon: b.MinLon - dx, MaxLon: b.MaxLon + dx, MinLat: b.MinLat - dy, MaxLat: b.MaxLat + dy}
}

// Kec mengembalikan kecamatan menurut kode, atau nil.
func (w *Wilayah) Kec(kode string) *Kecamatan { return w.byKode[kode] }

// JumlahDesa menghitung seluruh desa/kelurahan.
func (w *Wilayah) JumlahDesa() int {
	n := 0
	for _, k := range w.Kecamatan {
		n += len(k.Desa)
	}
	return n
}

func readCollection(fsys fs.FS, name string) (*geoCollection, error) {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", name, err)
	}
	var c geoCollection
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("urai %s: %w", name, err)
	}
	return &c, nil
}

func toPolys(coords [][][][]float64) [][][]Pt {
	out := make([][][]Pt, 0, len(coords))
	for _, poly := range coords {
		rings := make([][]Pt, 0, len(poly))
		for _, ring := range poly {
			pts := make([]Pt, 0, len(ring))
			for _, p := range ring {
				if len(p) >= 2 {
					pts = append(pts, Pt{Lon: p[0], Lat: p[1]})
				}
			}
			rings = append(rings, pts)
		}
		out = append(out, rings)
	}
	return out
}

// centroid menghitung titik berat cincin luar terbesar.
func centroid(polys [][][]Pt) Pt {
	var best []Pt
	bestArea := -1.0
	for _, poly := range polys {
		if len(poly) == 0 {
			continue
		}
		if a := math.Abs(signedArea(poly[0])); a > bestArea {
			bestArea, best = a, poly[0]
		}
	}
	if len(best) < 3 {
		return Pt{}
	}
	var cx, cy, a2 float64
	for i := 0; i < len(best)-1; i++ {
		p, q := best[i], best[i+1]
		cr := p.Lon*q.Lat - q.Lon*p.Lat
		a2 += cr
		cx += (p.Lon + q.Lon) * cr
		cy += (p.Lat + q.Lat) * cr
	}
	if a2 == 0 {
		return best[0]
	}
	return Pt{Lon: cx / (3 * a2), Lat: cy / (3 * a2)}
}

func signedArea(ring []Pt) float64 {
	var s float64
	for i := 0; i < len(ring)-1; i++ {
		s += ring[i].Lon*ring[i+1].Lat - ring[i+1].Lon*ring[i].Lat
	}
	return s / 2
}

// Bounds adalah kotak pembatas geografis.
type Bounds struct{ MinLon, MaxLon, MinLat, MaxLat float64 }

func boundsOf(polys [][][]Pt) Bounds {
	b := Bounds{MinLon: math.Inf(1), MaxLon: math.Inf(-1), MinLat: math.Inf(1), MaxLat: math.Inf(-1)}
	for _, poly := range polys {
		for _, ring := range poly {
			for _, p := range ring {
				b.MinLon = math.Min(b.MinLon, p.Lon)
				b.MaxLon = math.Max(b.MaxLon, p.Lon)
				b.MinLat = math.Min(b.MinLat, p.Lat)
				b.MaxLat = math.Max(b.MaxLat, p.Lat)
			}
		}
	}
	return b
}

// Projection memetakan koordinat geografis ke satuan SVG (equirectangular terkoreksi lintang).
type Projection struct {
	b      Bounds
	cosLat float64
	Scale  float64
	W, H   float64
	Pad    float64
}

// NewProjection membuat proyeksi untuk kotak pembatas b.
func NewProjection(b Bounds) Projection {
	mid := (b.MinLat + b.MaxLat) / 2
	p := Projection{b: b, cosLat: math.Cos(mid * math.Pi / 180), Scale: 1000}
	p.W = (b.MaxLon - b.MinLon) * p.cosLat * p.Scale
	p.H = (b.MaxLat - b.MinLat) * p.Scale
	p.Pad = math.Max(p.W, p.H) * 0.02
	return p
}

// XY mengubah titik geografis menjadi koordinat SVG.
func (p Projection) XY(pt Pt) (float64, float64) {
	return (pt.Lon - p.b.MinLon) * p.cosLat * p.Scale, (p.b.MaxLat - pt.Lat) * p.Scale
}

// ViewBox mengembalikan nilai atribut viewBox beserta padding.
func (p Projection) ViewBox() string {
	return fmt.Sprintf("%.1f %.1f %.1f %.1f", -p.Pad, -p.Pad, p.W+2*p.Pad, p.H+2*p.Pad)
}

// PathD membuat atribut `d` SVG untuk sekumpulan poligon.
func (p Projection) PathD(polys [][][]Pt) string {
	var sb strings.Builder
	buf := make([]byte, 0, 24)
	num := func(v float64) {
		buf = strconv.AppendFloat(buf[:0], v, 'f', 1, 64)
		sb.Write(buf)
	}
	for _, poly := range polys {
		for _, ring := range poly {
			for i, pt := range ring {
				x, y := p.XY(pt)
				if i == 0 {
					sb.WriteByte('M')
				} else {
					sb.WriteByte('L')
				}
				num(x)
				sb.WriteByte(' ')
				num(y)
			}
			sb.WriteByte('Z')
		}
	}
	return sb.String()
}

// BoxFor mengembalikan viewBox yang mencakup b menurut proyeksi p.
func (p Projection) BoxFor(b Bounds) string {
	x0, y0 := p.XY(Pt{Lon: b.MinLon, Lat: b.MaxLat})
	x1, y1 := p.XY(Pt{Lon: b.MaxLon, Lat: b.MinLat})
	return fmt.Sprintf("%.1f %.1f %.1f %.1f", x0, y0, x1-x0, y1-y0)
}

// SlugPuskesmas membentuk ID Puskesmas dari namanya (mis. "Terusan Tengah" menjadi "pkm-terusan-tengah").
func SlugPuskesmas(nama string) string {
	s := strings.ToLower(strings.TrimSpace(nama))
	var sb strings.Builder
	dash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
			dash = false
		} else if !dash && sb.Len() > 0 {
			sb.WriteByte('-')
			dash = true
		}
	}
	return "pkm-" + strings.TrimRight(sb.String(), "-")
}

// loadWilayahKerja membaca data/wilayah/wilayah-kerja.csv (kode_desa, desa, kecamatan, puskesmas, pencocokan).
// Sumber: Target Penduduk Pusdatin 2027 (KMK 920/2025), dicocokkan ke kode desa GeoJSON.
func (w *Wilayah) loadWilayahKerja(fsys fs.FS) error {
	f, err := fsys.Open("data/wilayah/wilayah-kerja.csv")
	if errors.Is(err, fs.ErrNotExist) {
		return nil // wilayah kerja opsional
	}
	if err != nil {
		return fmt.Errorf("buka wilayah kerja: %w", err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return fmt.Errorf("baca wilayah kerja: %w", err)
	}
	byKode := map[string]*Desa{}
	for _, k := range w.Kecamatan {
		for _, d := range k.Desa {
			byKode[d.Kode] = d
		}
	}
	for i, r := range rows {
		if i == 0 || len(r) < 4 {
			continue
		}
		d, ok := byKode[r[0]]
		if !ok {
			return fmt.Errorf("wilayah kerja baris %d: kode desa %q tidak ada di GeoJSON", i+1, r[0])
		}
		d.PkmID = SlugPuskesmas(r[3])
	}
	return nil
}

// loadSarana membaca data/wilayah/sarana-desa.csv. Berkas boleh tidak ada; tooltip peta lalu hanya menampilkan nama desa.
func (w *Wilayah) loadSarana(fsys fs.FS) error {
	f, err := fsys.Open("data/wilayah/sarana-desa.csv")
	if err != nil {
		return nil //nolint:nilerr // berkas opsional
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return fmt.Errorf("baca sarana-desa.csv: %w", err)
	}
	if len(rows) < 2 {
		return nil
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[h] = i
	}
	for _, name := range []string{"kode_desa", "pustu", "poskesdes", "polindes", "posyandu", "sd", "smp", "sma", "status"} {
		if _, ok := col[name]; !ok {
			return fmt.Errorf("sarana-desa.csv: kolom %q tidak ada", name)
		}
	}
	byKode := map[string]*Desa{}
	for _, k := range w.Kecamatan {
		for _, d := range k.Desa {
			byKode[d.Kode] = d
		}
	}
	for n, r := range rows[1:] {
		d, ok := byKode[r[col["kode_desa"]]]
		if !ok {
			continue
		}
		num := func(name string) (int, error) {
			if strings.TrimSpace(r[col[name]]) == "" {
				return -1, nil
			}
			v, err := strconv.Atoi(strings.TrimSpace(r[col[name]]))
			if err != nil || v < 0 {
				return 0, fmt.Errorf("sarana-desa.csv baris %d: kolom %s tidak valid", n+2, name)
			}
			return v, nil
		}
		s := &Sarana{Status: r[col["status"]]}
		for name, dst := range map[string]*int{"pustu": &s.Pustu, "poskesdes": &s.Poskesdes, "polindes": &s.Polindes, "posyandu": &s.Posyandu, "sd": &s.SD, "smp": &s.SMP, "sma": &s.SMA} {
			v, err := num(name)
			if err != nil {
				return err
			}
			*dst = v
		}
		d.Sarana = s
	}
	return nil
}

// TipDesa menyusun teks tooltip peta: nama desa, wilayah kerja, dan jumlah sarana bila ada.
// Nama sumber sengaja tidak ditampilkan (dicatat di data/wilayah/README.md).
func TipDesa(d *Desa, pkmNama string) string {
	lines := []string{d.Jenis + " " + d.Nama}
	if pkmNama != "" {
		lines = append(lines, "Wilayah kerja "+pkmNama)
	}
	if th := TahunPenduduk(d.Penduduk, time.Now().In(wib).Year()); th > 0 {
		lines = append(lines, fmt.Sprintf("Penduduk %d: %s jiwa", th, Ribuan(d.Penduduk[th].Jumlah())))
	}
	if s := d.Sarana; s != nil {
		lines = append(lines, fmt.Sprintf("Pustu %s · Poskesdes %s · Polindes %s", angka(s.Pustu), angka(s.Poskesdes), angka(s.Polindes)))
		if s.Posyandu < 0 {
			lines = append(lines, "Posyandu: belum ada data")
		} else {
			lines = append(lines, "Posyandu "+angka(s.Posyandu))
		}
		if s.SD < 0 && s.SMP < 0 && s.SMA < 0 {
			lines = append(lines, "Sekolah: belum ada data")
		} else {
			lines = append(lines, fmt.Sprintf("SD/MI %s · SMP/MTs %s · SMA/MA/SMK %s", angka(s.SD), angka(s.SMP), angka(s.SMA)))
		}
		if s.Status == "contoh" {
			lines = append(lines, "(data sarana contoh)")
		}
	}
	return strings.Join(lines, "\n")
}

func angka(n int) string {
	if n < 0 {
		return "–"
	}
	return strconv.Itoa(n)
}

// loadPenduduk membaca data/wilayah/penduduk-desa.csv (KMK 920/2025). Berkas boleh tidak ada.
func (w *Wilayah) loadPenduduk(fsys fs.FS) error {
	f, err := fsys.Open("data/wilayah/penduduk-desa.csv")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("buka penduduk-desa.csv: %w", err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return fmt.Errorf("baca penduduk-desa.csv: %w", err)
	}
	byKode := map[string]*Desa{}
	for _, k := range w.Kecamatan {
		for _, d := range k.Desa {
			byKode[d.Kode] = d
		}
	}
	for i, r := range rows {
		if i == 0 {
			continue
		}
		if len(r) < 4 {
			return fmt.Errorf("penduduk-desa.csv baris %d: kolom kurang", i+1)
		}
		d, ok := byKode[r[0]]
		if !ok {
			return fmt.Errorf("penduduk-desa.csv baris %d: kode desa %s tidak dikenal", i+1, r[0])
		}
		th, e1 := strconv.Atoi(r[1])
		l, e2 := strconv.Atoi(r[2])
		p, e3 := strconv.Atoi(r[3])
		if e1 != nil || e2 != nil || e3 != nil || l < 0 || p < 0 {
			return fmt.Errorf("penduduk-desa.csv baris %d: angka tidak valid", i+1)
		}
		if d.Penduduk == nil {
			d.Penduduk = map[int]Penduduk{}
		}
		d.Penduduk[th] = Penduduk{LakiLaki: l, Perempuan: p}
	}
	return nil
}

// wib adalah zona waktu tampilan (AGENTS 2: Asia/Jakarta). Bila basis zona tidak tersedia dipakai UTC+7 tetap.
var wib = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return l
	}
	return time.FixedZone("WIB", 7*3600)
}()
