package dinkes

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/konfigurasi"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// Peringatan Dini dan GIS (PRD Workspace 6): kasus mingguan penyakit potensial KLB (W2/SKDR, Formulir 17) dari 26
// Puskesmas dengan peringatan menurut ambang berversi, peta sebaran per kecamatan, dan capaian SPM Usia Produktif. Hanya
// agregat per Puskesmas dan kecamatan; peta ini hanya untuk petugas internal dan tidak tampil di portal publik.

// PantauanLaporan menyediakan agregat laporan per Puskesmas (dipenuhi *laporan.Handler).
type PantauanLaporan interface {
	KasusW2(u loket.Unit, awal time.Time) []laporan.KasusPenyakit
	CapaianSPMUsiaProduktif(u loket.Unit, awal time.Time) laporan.CapaianSPM
}

// Ambang adalah ambang peringatan satu penyakit per Puskesmas per minggu; nol berarti belum ditetapkan.
type Ambang struct{ Kasus, Meninggal int }

// BarisPenyakit adalah ringkasan kabupaten satu penyakit pada satu minggu.
type BarisPenyakit struct {
	Kode, Nama       string
	Kasus, Meninggal int
	Pelapor          int // Puskesmas yang mengisi angka untuk penyakit ini
	Ambang           Ambang
	Status           string // "peringatan", "tanpa_ambang", "normal", atau "nihil"
}

// Peringatan adalah satu penyakit di satu Puskesmas yang mencapai ambangnya.
type Peringatan struct {
	Kode, Nama       string
	Unit             loket.Unit
	Kasus, Meninggal int
	Alasan           string
	Usulan           bool // aturan SKDR belum diverifikasi Dinkes
}

// Evaluasi menjumlahkan kasus per penyakit dan mencari Puskesmas yang mencapai ambang. kasus berisi hasil KasusW2 per
// Puskesmas (urut daftar Puskesmas). Peringatan muncul bila kasus >= ambang kasus, atau meninggal >= ambang meninggal
// (hanya bila ambangnya ditetapkan). Penyakit tanpa ambang tidak pernah memicu peringatan; statusnya "tanpa_ambang" bila ada kasus.
func Evaluasi(units []loket.Unit, kasus map[string][]laporan.KasusPenyakit, ambang func(kode string) Ambang) ([]BarisPenyakit, []Peringatan) {
	var urut []string
	agregat := map[string]*BarisPenyakit{}
	var notif []Peringatan
	for _, u := range units {
		for _, k := range kasus[u.ID] {
			b := agregat[k.Kode]
			if b == nil {
				b = &BarisPenyakit{Kode: k.Kode, Nama: k.Nama, Ambang: ambang(k.Kode)}
				agregat[k.Kode] = b
				urut = append(urut, k.Kode)
			}
			if !k.Ada {
				continue
			}
			b.Kasus += k.Kasus
			b.Meninggal += k.Meninggal
			b.Pelapor++
			a := b.Ambang
			switch {
			case a.Kasus > 0 && k.Kasus >= a.Kasus:
				notif = append(notif, Peringatan{Kode: k.Kode, Nama: k.Nama, Unit: u, Kasus: k.Kasus, Meninggal: k.Meninggal, Alasan: "kasus mencapai ambang"})
			case a.Meninggal > 0 && k.Meninggal >= a.Meninggal:
				notif = append(notif, Peringatan{Kode: k.Kode, Nama: k.Nama, Unit: u, Kasus: k.Kasus, Meninggal: k.Meninggal, Alasan: "kematian mencapai ambang"})
			}
		}
	}
	out := make([]BarisPenyakit, 0, len(urut))
	adaNotif := map[string]bool{}
	for _, n := range notif {
		adaNotif[n.Kode] = true
	}
	for _, kode := range urut {
		b := *agregat[kode]
		switch {
		case adaNotif[kode]:
			b.Status = "peringatan"
		case b.Kasus+b.Meninggal == 0:
			b.Status = "nihil"
		case b.Ambang.Kasus == 0 && b.Ambang.Meninggal == 0:
			b.Status = "tanpa_ambang"
		default:
			b.Status = "normal"
		}
		out = append(out, b)
	}
	return out, notif
}

// SebaranKecamatan menjumlahkan kasus per kecamatan (menurut kecamatan Puskesmas) untuk satu penyakit, atau semua penyakit
// bila kode kosong.
func SebaranKecamatan(units []loket.Unit, kasus map[string][]laporan.KasusPenyakit, kode string) map[string]int {
	out := map[string]int{}
	for _, u := range units {
		for _, k := range kasus[u.ID] {
			if k.Ada && (kode == "" || k.Kode == kode) {
				out[kunciKecamatan(u.Kecamatan)] += k.Kasus
			}
		}
	}
	return out
}

func kunciKecamatan(nama string) string {
	return strings.ToLower(strings.Join(strings.Fields(nama), " "))
}

// Tingkat memetakan jumlah kasus ke tingkat warna 0..4: 0 untuk nol, lalu empat tingkat sama lebar sampai nilai tertinggi.
func Tingkat(n, maks int) int {
	if n <= 0 || maks <= 0 {
		return 0
	}
	return min(4, (n*4+maks-1)/maks)
}

// BentukKecamatan adalah satu kecamatan pada peta sebaran.
type BentukKecamatan struct {
	Nama, D, Kode string
	Kasus         int
	Tingkat       int
	LX, LY        float64 // titik label (pusat kecamatan)
}

// BarisSPM adalah capaian SPM Usia Produktif satu Puskesmas.
type BarisSPM struct {
	Unit loket.Unit
	C    laporan.CapaianSPM
}

type halamanDini struct {
	Minggu, MingguLabel string
	PilihanMinggu       []struct{ Nilai, Label string }
	Bulan, BulanLabel   string
	PilihanBulan        []PilihanBulan
	Penyakit            string
	NamaPenyakit        string
	Baris               []BarisPenyakit
	Notif               []Peringatan
	Bentuk              []BentukKecamatan
	ViewBox             string
	Maks                int
	AdaPeta             bool
	SPM                 []BarisSPM
	TanpaAmbang         int
	Dasar               string // "osm" bila peta dasar OpenStreetMap dipilih
	Ubin                []publicportal.Ubin
	Titik               []TitikPuskesmas
	RTitik, FLabel      float64 // jari-jari bulatan Puskesmas dan ukuran huruf nama kecamatan (satuan SVG)
}

// TitikPuskesmas adalah satu Puskesmas pada peta; Waspada bila mencapai ambang peringatan minggu itu.
type TitikPuskesmas struct {
	Nama    string
	X, Y    float64
	Waspada bool
}

// titikPuskesmas menempatkan Puskesmas yang berkoordinat sah di peta. Koordinat tidak sah dilewati, tidak ditebak.
func (d *halamanDini) titikPuskesmas(w *publicportal.Wilayah, units []loket.Unit) {
	if w == nil || !d.AdaPeta {
		return
	}
	waspada := map[string]bool{}
	for _, n := range d.Notif {
		waspada[n.Unit.ID] = true
	}
	for _, u := range units {
		lat, e1 := strconv.ParseFloat(u.Lat, 64)
		lon, e2 := strconv.ParseFloat(u.Lon, 64)
		if e1 != nil || e2 != nil || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
			continue
		}
		x, y := w.Proj.XY(publicportal.Pt{Lon: lon, Lat: lat})
		d.Titik = append(d.Titik, TitikPuskesmas{Nama: u.Nama, X: x, Y: y, Waspada: waspada[u.ID]})
	}
}

func (h *Handler) ambangSKDR(kode string, tgl time.Time) Ambang {
	if h.Konfig == nil {
		return Ambang{}
	}
	v, ok := h.Konfig.Aktif("ambang_skdr", "skdr_"+strings.ToLower(kode), tgl)
	if !ok {
		return Ambang{}
	}
	return Ambang{Kasus: bulatKonf(v, "kasus"), Meninggal: bulatKonf(v, "meninggal")}
}

func bulatKonf(v konfigurasi.Versi, bidang string) int {
	n := 0
	for _, c := range v.Nilai[bidang] {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
		if n > 1_000_000 {
			return 0
		}
	}
	return n
}

func (h *Handler) peringatanDini(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "Peringatan Dini dan GIS", "peringatan")
	d := &halamanDini{}
	awal := laporan.MingguLaporan(r.URL.Query().Get("minggu"), p.Now)
	d.Minggu, d.MingguLabel, d.PilihanMinggu = laporan.KunciMinggu(awal), laporan.LabelMinggu(awal), laporan.PilihanMinggu(p.Now)
	bulan := bulanDipilih(r.URL.Query().Get("bulan"), p.Now)
	d.Bulan, d.BulanLabel, d.PilihanBulan = bulan.Format("2006-01"), namaPeriode(bulan), pilihanBulan(p.Now)

	kasus := map[string][]laporan.KasusPenyakit{}
	if h.Pantauan != nil {
		for _, u := range h.lk.Units {
			kasus[u.ID] = h.Pantauan.KasusW2(u, awal)
		}
	}
	d.Baris, d.Notif = Evaluasi(h.lk.Units, kasus, func(kode string) Ambang { return h.ambangSKDR(kode, awal) })
	d.Notif = append(d.Notif, h.peringatanAturan(awal, kasus, d.Notif)...)
	for _, b := range d.Baris {
		if b.Status == "tanpa_ambang" {
			d.TanpaAmbang++
		}
		if b.Kode == r.URL.Query().Get("penyakit") {
			d.Penyakit, d.NamaPenyakit = b.Kode, b.Nama
		}
	}
	d.bangunPeta(h.Peta, h.lk.Units, kasus)
	if h.Pantauan != nil {
		for _, u := range h.lk.Units {
			d.SPM = append(d.SPM, BarisSPM{Unit: u, C: h.Pantauan.CapaianSPMUsiaProduktif(u, bulan)})
		}
		sort.SliceStable(d.SPM, func(i, j int) bool {
			a, b := d.SPM[i].C, d.SPM[j].C
			if a.Ada != b.Ada {
				return a.Ada
			}
			return a.Persepuluhan < b.Persepuluhan
		})
	}
	d.titikPuskesmas(h.Peta, h.lk.Units)
	if r.URL.Query().Get("dasar") == "osm" && d.AdaPeta {
		d.Dasar = "osm"
		// Kanvas dilebarkan ke bentuk lanskap agar peta dasar mengisi sisi kiri dan kanan wilayah yang tinggi dan sempit.
		luas := h.Peta.Proj.PerluasLanskap(h.Peta.Levels[0], 1.6)
		d.ViewBox = h.Peta.Proj.BoxFor(luas)
		d.Ubin = h.Peta.Proj.UbinOSM(luas, 64)
		if len(d.Ubin) > 0 {
			web.BukaGambarLuar(w, publicportal.UbinHost)
		}
	}
	p.Dini = d
	h.catat(r, "VIEW A-Dinkes peringatan dini", d.Minggu+" "+d.Penyakit)
	h.render(w, "dinkes_peringatan", p)
}

func (d *halamanDini) bangunPeta(w *publicportal.Wilayah, units []loket.Unit, kasus map[string][]laporan.KasusPenyakit) {
	if w == nil || len(w.Levels) == 0 {
		return
	}
	sebaran := SebaranKecamatan(units, kasus, d.Penyakit)
	for _, n := range sebaran {
		d.Maks = max(d.Maks, n)
	}
	d.ViewBox, d.AdaPeta = w.Proj.BoxFor(w.Levels[0]), true
	for _, k := range w.Kecamatan {
		n := sebaran[kunciKecamatan(k.Nama)]
		lx, ly := w.Proj.XY(k.Centroid)
		d.Bentuk = append(d.Bentuk, BentukKecamatan{Kode: k.Kode, Nama: k.Nama, D: w.Proj.PathD(k.Polys), Kasus: n, Tingkat: Tingkat(n, d.Maks), LX: lx, LY: ly})
	}
	tinggi := w.Proj.TinggiSVG(w.Levels[0])
	d.RTitik, d.FLabel = tinggi*0.006, tinggi*0.011
}

// peringatanAturan menambah peringatan dari aturan SKDR (naik atau satu kasus) untuk Puskesmas dan penyakit yang belum
// tercatat pada daftar peringatan ambang tetap. Pembanding "periode sebelumnya" adalah minggu sebelumnya.
func (h *Handler) peringatanAturan(awal time.Time, kini map[string][]laporan.KasusPenyakit, ada []Peringatan) []Peringatan {
	if h.Pantauan == nil || len(h.Aturan) == 0 {
		return nil
	}
	lalu := map[string][]laporan.KasusPenyakit{}
	for _, u := range h.lk.Units {
		lalu[u.ID] = h.Pantauan.KasusW2(u, awal.AddDate(0, 0, -7))
	}
	sudah := map[string]bool{}
	for _, n := range ada {
		sudah[n.Unit.ID+"|"+n.Kode] = true
	}
	var out []Peringatan
	for _, n := range EvaluasiAturan(h.lk.Units, kini, lalu, h.Aturan) {
		if !sudah[n.Unit.ID+"|"+n.Kode] {
			out = append(out, n)
		}
	}
	return out
}
