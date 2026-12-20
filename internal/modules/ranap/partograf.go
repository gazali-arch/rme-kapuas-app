package ranap

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Grafik partograf WHO (Panduan Medik 3.1): sumbu waktu 0–16 jam fase aktif, garis waspada dari pembukaan 4 cm pada
// jam 0 sampai 10 cm pada jam 6, garis bertindak 4 jam di kanannya. Temuan pertama fase aktif (pembukaan ≥ 4 cm)
// diletakkan di garis waspada; pemeriksaan berikutnya mengikuti jam sebenarnya.

// Ukuran grafik (piksel SVG).
const (
	gKiri    = 40
	gPerJam  = 30
	gJam     = 16
	gAtas    = 10
	gPerCm   = 20
	gDJJMin  = 80
	gDJJMaks = 200
)

// Titik adalah satu titik pada grafik.
type Titik struct{ X, Y int }

// Grafik adalah data gambar partograf untuk template.
type Grafik struct {
	Ada            bool
	Lebar          int
	TinggiDJJ      int
	TinggiBuka     int
	DJJ            string // titik polyline "x,y x,y"
	DJJTitik       []Titik
	Buka, Turun    []Titik
	BukaGaris      string
	Waspada        [4]int
	Bertindak      [4]int
	Jam            []Titik // garis vertikal per jam (X) dan label (Y = jam ke)
	CmGaris        []Titik // garis horizontal per cm (Y) dan label (X = cm)
	DJJGaris       []Titik // garis horizontal per 10 x/menit (Y) dan label (X = nilai)
	BatasAtas      int
	BatasBawah     int
	Mulai          time.Time
	Lewat          string // "", "WASPADA", atau "BERTINDAK"
	DJJLuar        int    // jumlah DJJ di luar rentang normal
	BatasDJJ       Batas
	PembukaanAkhir int
}

func xJam(jam float64) int { return gKiri + int(jam*gPerJam+0.5) }
func yCm(cm int) int       { return gAtas + (10-cm)*gPerCm }
func yDJJ(v int) int {
	v = min(max(v, gDJJMin), gDJJMaks)
	return gAtas + (gDJJMaks - v)
}

// GrafikPartograf menyusun grafik dari titik partograf.
func (m *Master) GrafikPartograf(p *Persalinan) Grafik {
	g := Grafik{Lebar: xJam(gJam) + 10, TinggiDJJ: gAtas*2 + (gDJJMaks - gDJJMin), TinggiBuka: gAtas*2 + 10*gPerCm, BatasDJJ: m.Batas["djj"]}
	g.BatasAtas, g.BatasBawah = yDJJ(g.BatasDJJ.Max), yDJJ(g.BatasDJJ.Min)
	g.Waspada = [4]int{xJam(0), yCm(4), xJam(6), yCm(10)}
	g.Bertindak = [4]int{xJam(4), yCm(4), xJam(10), yCm(10)}
	for j := 0; j <= gJam; j++ {
		g.Jam = append(g.Jam, Titik{X: xJam(float64(j)), Y: j})
	}
	for c := 0; c <= 10; c++ {
		g.CmGaris = append(g.CmGaris, Titik{X: c, Y: yCm(c)})
	}
	for v := gDJJMin; v <= gDJJMaks; v += 10 {
		g.DJJGaris = append(g.DJJGaris, Titik{X: v, Y: yDJJ(v)})
	}
	if p == nil {
		return g
	}
	geser := 0.0
	for _, t := range p.Partograf {
		if t.Pembukaan != nil && *t.Pembukaan >= 4 {
			g.Mulai, geser = t.Waktu, float64(*t.Pembukaan-4)
			break
		}
	}
	if g.Mulai.IsZero() {
		return g
	}
	g.Ada = true
	var djj, buka []string
	for _, t := range p.Partograf {
		jam := geser + t.Waktu.Sub(g.Mulai).Hours()
		if jam < 0 || jam > gJam {
			continue
		}
		x := xJam(jam)
		if t.DJJ != nil {
			pt := Titik{X: x, Y: yDJJ(*t.DJJ)}
			g.DJJTitik = append(g.DJJTitik, pt)
			djj = append(djj, fmt.Sprintf("%d,%d", pt.X, pt.Y))
			if *t.DJJ < g.BatasDJJ.Min || *t.DJJ > g.BatasDJJ.Max {
				g.DJJLuar++
			}
		}
		if t.Pembukaan != nil {
			pt := Titik{X: x, Y: yCm(*t.Pembukaan)}
			g.Buka = append(g.Buka, pt)
			buka = append(buka, fmt.Sprintf("%d,%d", pt.X, pt.Y))
			g.PembukaanAkhir = *t.Pembukaan
			cm := float64(*t.Pembukaan)
			const toleransi = 0.05
			switch {
			case *t.Pembukaan < 10 && jam > cm+toleransi:
				g.Lewat = "BERTINDAK"
			case *t.Pembukaan < 10 && jam > cm-4+toleransi && g.Lewat == "":
				g.Lewat = "WASPADA"
			}
		}
		if t.Penurunan != nil {
			g.Turun = append(g.Turun, Titik{X: x, Y: yCm(*t.Penurunan)})
		}
	}
	g.DJJ, g.BukaGaris = strings.Join(djj, " "), strings.Join(buka, " ")
	return g
}

// saranCatatan mengisi awal catatan persalinan yang masih kosong.
func (s *Store) saranCatatan(r Rawat, nama, peran string) map[string]string {
	out := map[string]string{}
	p := r.Persalinan
	isi := map[string]string{}
	if p != nil {
		isi = p.Isian
	}
	g := s.M.GrafikPartograf(p)
	u := s.Lk.UnitByID(r.Unit)
	for _, b := range s.M.Catatan {
		for _, f := range b.Field {
			if f.Sumber == "" || isi[f.Kode] != "" {
				continue
			}
			jenis, kolom, _ := strings.Cut(f.Sumber, ":")
			v := ""
			switch jenis {
			case "tetap":
				v = kolom
			case "sesi":
				switch kolom {
				case "nama":
					v = nama
				case "penolong":
					switch peran {
					case "dokter":
						v = "Dokter"
					case "bidan":
						v = "Bidan"
					}
				}
			case "unit":
				v = strings.TrimSpace(u.Alamat + ", Kec. " + u.Kecamatan)
			case "partograf":
				if kolom == "mulai" && g.Ada {
					v = g.Mulai.In(loket.WIB).Format(FormatWaktu)
				}
				if kolom == "waspada" && g.Ada {
					v = "Tidak"
					if g.Lewat != "" {
						v = "Ya"
					}
				}
			case "bayi":
				if p != nil && len(p.Bayi) > 0 {
					v = p.Bayi[0].Lahir.In(loket.WIB).Format(FormatWaktu)
				}
			case "hitung":
				a, e1 := time.Parse(FormatWaktu, pilihIsian(isi, out, "mulai_kala3"))
				b, e2 := time.Parse(FormatWaktu, pilihIsian(isi, out, "mulai_kala4"))
				if e1 == nil && e2 == nil && !b.Before(a) {
					v = strconv.Itoa(int(b.Sub(a).Minutes()))
				}
			}
			if v != "" {
				out[f.Kode] = v
			}
		}
	}
	return out
}

func pilihIsian(isi, saran map[string]string, k string) string {
	if v := isi[k]; v != "" {
		return v
	}
	return saran[k]
}

// Syarat adalah satu butir kelengkapan.
type Syarat struct {
	Nama string
	Ok   bool
	Ket  string
}

// KelengkapanKlaim memeriksa kelengkapan berkas persalinan untuk klaim non-kapitasi JKN (PMK 3/2023: bukti SHK wajib)
// dan pelaporan. Ini daftar periksa, bukan penentu kelayakan klaim.
func (s *Store) KelengkapanKlaim(r Rawat) []Syarat {
	p := r.Persalinan
	if p == nil {
		p = &Persalinan{}
	}
	g := s.M.GrafikPartograf(p)
	out := []Syarat{
		{"Partograf fase aktif", g.Ada, fmt.Sprintf("%d pemeriksaan", len(p.Partograf))},
		{"Catatan persalinan (cara, penolong, keadaan ibu)", p.Isian["cara"] != "" && p.Isian["penolong"] != "" && p.Isian["keadaan_ibu"] != "", ""},
		{"Pemantauan kala IV", len(p.KalaIV) >= 6, fmt.Sprintf("%d dari 6 baris", len(p.KalaIV))},
		{"Data bayi baru lahir", len(p.Bayi) > 0, fmt.Sprintf("%d bayi", len(p.Bayi))},
	}
	for _, b := range p.Bayi {
		if !b.Hidup() {
			continue
		}
		label := fmt.Sprintf("bayi %d", b.Urut)
		out = append(out,
			Syarat{"Bukti pengambilan sampel SHK " + label, b.SHK != nil, ketSHK(b)},
			Syarat{"Keterangan Lahir " + label, b.SKL != nil, ketSKL(b)},
		)
	}
	adaKF := false
	for _, k := range p.Nifas {
		adaKF = adaKF || k.Ke == "KF1"
	}
	out = append(out, Syarat{"Kunjungan nifas KF 1", adaKF, ""})
	if r.TitikLayanan == "" { // persalinan di Pustu tidak punya resume pulang rawat inap
		out = append(out, Syarat{"Resume pulang ditandatangani", r.Pulang != nil && r.Pulang.TTD != nil, ""})
	}
	return out
}

func ketSHK(b Bayi) string {
	if b.SHK == nil {
		return "Belum diambil"
	}
	return fmt.Sprintf("Diambil umur %d jam", b.SHK.UmurJam)
}

func ketSKL(b Bayi) string {
	if b.SKL == nil {
		return "Belum diterbitkan"
	}
	return b.SKL.No
}

// PeringatanBayi menyusun peringatan klinis satu bayi (BBLR, APGAR, waktu SHK).
func (m *Master) PeringatanBayi(b Bayi, now time.Time) []string {
	var out []string
	if bb := m.Batas["bblr_gram"]; b.BB > 0 && b.BB <= bb.Max {
		out = append(out, fmt.Sprintf("BBLR (%d gram): pertimbangkan perawatan metode kanguru", b.BB))
	}
	for _, mn := range MenitApgar {
		if p, ok := b.Apgar[mn]; ok && p.Alert {
			out = append(out, fmt.Sprintf("APGAR menit ke-%s: %d (%s)", mn, p.Total, p.Kategori))
		}
	}
	if !b.Hidup() {
		return out
	}
	shk := m.Batas["shk_umur_jam"]
	if b.SHK == nil {
		umur := int(now.Sub(b.Lahir).Hours())
		switch {
		case umur >= shk.Min && umur <= shk.Max:
			out = append(out, fmt.Sprintf("Waktu pengambilan sampel SHK: bayi berumur %d jam (anjuran %d–%d jam)", umur, shk.Min, shk.Max))
		case umur > shk.Max:
			out = append(out, fmt.Sprintf("Sampel SHK belum diambil dan bayi sudah berumur %d jam (anjuran %d–%d jam)", umur, shk.Min, shk.Max))
		}
	} else if b.SHK.UmurJam < shk.Min || b.SHK.UmurJam > shk.Max {
		out = append(out, fmt.Sprintf("Sampel SHK diambil pada umur %d jam, di luar anjuran %d–%d jam", b.SHK.UmurJam, shk.Min, shk.Max))
	}
	if b.SHK != nil {
		out = append(out, peringatanHasilSHK(b.SHK)...)
	}
	return out
}

// peringatanHasilSHK menyusun peringatan dari data sampel dan hasil SHK. Interpretasi (normal, tinggi, rendah) berasal dari
// laboratorium; aplikasi tidak membandingkan nilai dengan ambang.
func peringatanHasilSHK(x *SHK) []string {
	var out []string
	i := x.Isian
	if i["kelayakan"] == "Tidak layak" {
		out = append(out, "Sampel SHK tidak layak: ambil sampel ulang dan catat pengirimannya (urutan pengiriman berikutnya)")
	}
	if (i["tsh_nilai"] != "" && i["tsh_interp"] == "") || (i["tsh_nilai"] == "" && i["tsh_interp"] != "") {
		out = append(out, "Hasil TSH skrining belum lengkap: isi nilai dan interpretasi laboratorium")
	}
	if i["tsh_interp"] == "Tinggi" && i["konf_tsh_nilai"] == "" && i["konf_ft4_nilai"] == "" {
		out = append(out, "TSH skrining tinggi: rujuk bayi untuk tes konfirmasi (TSH dan Free T4 serum) dan tata laksana oleh spesialis anak (KMK 84/2026 Juknis CKG)")
	}
	if i["diagnosis"] == "Hipotiroid kongenital" {
		out = append(out, "Diagnosis hipotiroid kongenital tercatat: pastikan bayi dalam tata laksana spesialis anak")
	}
	return out
}
