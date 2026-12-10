// Command geoprep menyiapkan data batas wilayah Kab. Kapuas dari GeoJSON provinsi.
//
// Penggunaan:
//
//	go run ./cmd/geoprep -kec "<KECAMATAN.geojson>" -desa "<KEL_DESA.geojson>" -out data/wilayah [-pulau "<pulau.geojson>"]
//
// Keluaran: kecamatan.geojson dan desa.geojson berisi hanya Kab. Kapuas, konteks.geojson berisi
// kecamatan kabupaten sekitar (disederhanakan kuat, hanya untuk latar peta), dan opsional
// pulau.geojson (siluet pulau/provinsi sekitar). Koordinat 2D dibulatkan 5 desimal dan
// disederhanakan (Douglas-Peucker) agar ringan dilayani.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

type srcFeature struct {
	Properties map[string]any `json:"properties"`
	Geometry   struct {
		Type        string          `json:"type"`
		Coordinates json.RawMessage `json:"coordinates"`
	} `json:"geometry"`
}

type srcCollection struct {
	Features []srcFeature `json:"features"`
}

type outFeature struct {
	Type       string         `json:"type"`
	Properties map[string]any `json:"properties"`
	Geometry   outGeometry    `json:"geometry"`
}

type outGeometry struct {
	Type        string          `json:"type"`
	Coordinates [][][][]float64 `json:"coordinates"`
}

type outCollection struct {
	Type     string       `json:"type"`
	Features []outFeature `json:"features"`
}

func main() {
	kecPath := flag.String("kec", "", "berkas GeoJSON kecamatan provinsi")
	desaPath := flag.String("desa", "", "berkas GeoJSON kelurahan/desa provinsi")
	outDir := flag.String("out", "data/wilayah", "folder keluaran")
	kab := flag.String("kab", "Kapuas", "nilai kolom kab_kota yang dipertahankan")
	epsKec := flag.Float64("eps-kec", 0.0004, "toleransi penyederhanaan kecamatan (derajat)")
	epsDesa := flag.Float64("eps-desa", 0.0002, "toleransi penyederhanaan desa (derajat)")
	epsKonteks := flag.Float64("eps-konteks", 0.004, "toleransi penyederhanaan kabupaten sekitar (derajat)")
	pulauPath := flag.String("pulau", "", "GeoJSON opsional siluet pulau/provinsi sekitar (pisahkan beberapa berkas dengan koma)")
	latarPath := flag.String("latar", "", "GeoJSON opsional pulau-pulau lain sebagai latar redup (provinsi ber-nama KALIMANTAN dibuang)")
	epsPulau := flag.Float64("eps-pulau", 0.01, "toleransi penyederhanaan siluet pulau (derajat)")
	flag.Parse()

	if *kecPath == "" || *desaPath == "" {
		fmt.Fprintln(os.Stderr, "-kec dan -desa wajib diisi")
		os.Exit(2)
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fatal(err)
	}
	if err := process(*kecPath, filepath.Join(*outDir, "kecamatan.geojson"), *kab, *epsKec, func(p map[string]any) map[string]any {
		return map[string]any{"kode": str(p["kode_kec"]), "nama": str(p["kecamatan"])}
	}); err != nil {
		fatal(err)
	}
	if err := processKonteks(*kecPath, filepath.Join(*outDir, "konteks.geojson"), *kab, *epsKonteks); err != nil {
		fatal(err)
	}
	if *pulauPath != "" {
		if err := processPulau(strings.Split(*pulauPath, ","), *latarPath, filepath.Join(*outDir, "pulau.geojson"), *epsPulau); err != nil {
			fatal(err)
		}
	}
	if err := process(*desaPath, filepath.Join(*outDir, "desa.geojson"), *kab, *epsDesa, func(p map[string]any) map[string]any {
		return map[string]any{
			"kode": str(p["kode_kd"]), "nama": str(p["kel_desa"]),
			"kec_kode": str(p["kode_kec"]), "jenis": str(p["jenis_kd"]),
		}
	}); err != nil {
		fatal(err)
	}
}

func process(in, out, kab string, eps float64, props func(map[string]any) map[string]any) error {
	raw, err := os.ReadFile(in)
	if err != nil {
		return fmt.Errorf("baca %s: %w", in, err)
	}
	var src srcCollection
	if err := json.Unmarshal(raw, &src); err != nil {
		return fmt.Errorf("urai %s: %w", in, err)
	}
	res := outCollection{Type: "FeatureCollection"}
	for _, f := range src.Features {
		if str(f.Properties["kab_kota"]) != kab || f.Geometry.Type != "MultiPolygon" {
			continue
		}
		var mp [][][][]float64
		if err := json.Unmarshal(f.Geometry.Coordinates, &mp); err != nil {
			return fmt.Errorf("geometri %v: %w", f.Properties["kode_kec"], err)
		}
		var polys [][][][]float64
		for _, poly := range mp {
			var rings [][][]float64
			for _, ring := range poly {
				if s := simplifyRing(ring, eps); len(s) >= 4 {
					rings = append(rings, s)
				}
			}
			if len(rings) > 0 {
				polys = append(polys, rings)
			}
		}
		res.Features = append(res.Features, outFeature{
			Type: "Feature", Properties: props(f.Properties),
			Geometry: outGeometry{Type: "MultiPolygon", Coordinates: polys},
		})
	}
	b, err := json.Marshal(res)
	if err != nil {
		return fmt.Errorf("serialisasi %s: %w", out, err)
	}
	if err := os.WriteFile(out, b, 0o644); err != nil {
		return fmt.Errorf("tulis %s: %w", out, err)
	}
	fmt.Printf("%s: %d fitur, %d byte\n", out, len(res.Features), len(b))
	return nil
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func round5(v float64) float64 { return math.Round(v*1e5) / 1e5 }

// simplifyRing membuang dimensi Z, membulatkan, dan menyederhanakan ring tertutup.
func simplifyRing(ring [][]float64, eps float64) [][]float64 {
	pts := make([][]float64, 0, len(ring))
	for _, p := range ring {
		if len(p) >= 2 {
			pts = append(pts, []float64{p[0], p[1]})
		}
	}
	if len(pts) < 4 {
		return nil
	}
	body := pts[:len(pts)-1] // buang titik penutup, ditambahkan lagi di akhir
	keep := make([]bool, len(body))
	keep[0], keep[len(body)-1] = true, true
	dp(body, 0, len(body)-1, eps, keep)
	out := make([][]float64, 0, len(body)+1)
	for i, p := range body {
		if keep[i] {
			out = append(out, []float64{round5(p[0]), round5(p[1])})
		}
	}
	out = append(out, out[0])
	return out
}

func dp(pts [][]float64, a, b int, eps float64, keep []bool) {
	if b <= a+1 {
		return
	}
	maxD, idx := 0.0, -1
	for i := a + 1; i < b; i++ {
		if d := perpDist(pts[i], pts[a], pts[b]); d > maxD {
			maxD, idx = d, i
		}
	}
	if maxD > eps {
		keep[idx] = true
		dp(pts, a, idx, eps, keep)
		dp(pts, idx, b, eps, keep)
	}
}

func perpDist(p, a, b []float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	if dx == 0 && dy == 0 {
		return math.Hypot(p[0]-a[0], p[1]-a[1])
	}
	t := ((p[0]-a[0])*dx + (p[1]-a[1])*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(p[0]-(a[0]+t*dx), p[1]-(a[1]+t*dy))
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

// processKonteks mengambil kecamatan di luar kabupaten kab untuk latar peta.
func processKonteks(in, out, kab string, eps float64) error {
	raw, err := os.ReadFile(in)
	if err != nil {
		return fmt.Errorf("baca %s: %w", in, err)
	}
	var src srcCollection
	if err := json.Unmarshal(raw, &src); err != nil {
		return fmt.Errorf("urai %s: %w", in, err)
	}
	res := outCollection{Type: "FeatureCollection"}
	for _, f := range src.Features {
		if str(f.Properties["kab_kota"]) == kab || f.Geometry.Type != "MultiPolygon" {
			continue
		}
		var mp [][][][]float64
		if err := json.Unmarshal(f.Geometry.Coordinates, &mp); err != nil {
			return fmt.Errorf("geometri konteks: %w", err)
		}
		polys := simplifyPolys(mp, eps)
		if len(polys) == 0 {
			continue
		}
		res.Features = append(res.Features, outFeature{
			Type:       "Feature",
			Properties: map[string]any{"kab_kode": str(f.Properties["kode_kk"]), "kab_nama": str(f.Properties["kab_kota"])},
			Geometry:   outGeometry{Type: "MultiPolygon", Coordinates: polys},
		})
	}
	return writeCollection(out, res)
}

// processPulau membaca satu atau beberapa GeoJSON bebas (Polygon/MultiPolygon) untuk siluet pulau.
// Nama diambil dari kolom provinsi/WADMPR/NAME_1/nama/name bila ada. Berkas latar (opsional)
// ditandai latar=1 dan hanya menyisakan wilayah di luar Kalimantan.
func processPulau(paths []string, latar, out string, eps float64) error {
	res := outCollection{Type: "FeatureCollection"}
	add := func(path string, isLatar bool) error {
		raw, err := os.ReadFile(strings.TrimSpace(path))
		if err != nil {
			return fmt.Errorf("baca %s: %w", path, err)
		}
		var src srcCollection
		if err := json.Unmarshal(raw, &src); err != nil {
			return fmt.Errorf("urai %s: %w", path, err)
		}
		for _, f := range src.Features {
			nama := ""
			for _, k := range []string{"provinsi", "Propinsi", "WADMPR", "NAME_1", "nama", "name"} {
				if v := str(f.Properties[k]); v != "" {
					nama = v
					break
				}
			}
			if isLatar && strings.Contains(strings.ToUpper(nama), "KALIMANTAN") {
				continue
			}
			var mp [][][][]float64
			switch f.Geometry.Type {
			case "MultiPolygon":
				if err := json.Unmarshal(f.Geometry.Coordinates, &mp); err != nil {
					return fmt.Errorf("geometri %s: %w", path, err)
				}
			case "Polygon":
				var poly [][][]float64
				if err := json.Unmarshal(f.Geometry.Coordinates, &poly); err != nil {
					return fmt.Errorf("geometri %s: %w", path, err)
				}
				mp = [][][][]float64{poly}
			default:
				continue
			}
			polys := simplifyPolys(mp, eps)
			if len(polys) == 0 {
				continue
			}
			props := map[string]any{"nama": nama}
			if isLatar {
				props["latar"] = "1"
			}
			res.Features = append(res.Features, outFeature{
				Type: "Feature", Properties: props,
				Geometry: outGeometry{Type: "MultiPolygon", Coordinates: polys},
			})
		}
		return nil
	}
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		if err := add(p, false); err != nil {
			return err
		}
	}
	if latar != "" {
		if err := add(latar, true); err != nil {
			return err
		}
	}
	return writeCollection(out, res)
}

func simplifyPolys(mp [][][][]float64, eps float64) [][][][]float64 {
	var polys [][][][]float64
	for _, poly := range mp {
		var rings [][][]float64
		for _, ring := range poly {
			if s := simplifyRing(ring, eps); len(s) >= 4 {
				rings = append(rings, s)
			}
		}
		if len(rings) > 0 {
			polys = append(polys, rings)
		}
	}
	return polys
}

func writeCollection(out string, res outCollection) error {
	b, err := json.Marshal(res)
	if err != nil {
		return fmt.Errorf("serialisasi %s: %w", out, err)
	}
	if err := os.WriteFile(out, b, 0o644); err != nil {
		return fmt.Errorf("tulis %s: %w", out, err)
	}
	fmt.Printf("%s: %d fitur, %d byte\n", out, len(res.Features), len(b))
	return nil
}
