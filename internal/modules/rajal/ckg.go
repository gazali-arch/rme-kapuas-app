package rajal

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/lansia"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Mode Kunjungan CKG (PRD 4.A.3) untuk dewasa dan lansia: pemeriksaan yang dikerjakan nakes dan klasifikasi
// hasilnya menurut KMK HK.01.07/MENKES/84/2026. Kuesioner mandiri (merokok, aktivitas fisik, kesehatan jiwa, TB,
// hepatitis, kanker usus) diisi peserta di SATUSEHAT Mobile atau Chatbot WA, sehingga tidak diulang di sini.

// Ambang adalah satu baris tabel ambang berversi. Min dan Max dalam persepuluhan satuan (bilangan bulat).
type Ambang struct {
	Versi, Pemeriksaan, Hasil, TindakLanjut string
	Urut, Min, Max                          int
	Abnormal                                bool
}

// HasilCKG adalah klasifikasi satu pemeriksaan.
type HasilCKG struct {
	Pemeriksaan, Nilai, Hasil, TindakLanjut string
	Abnormal                                bool
}

// UsiaMinCKGDewasa adalah usia terendah paket dewasa; di bawahnya memakai paket balita atau CKG Sekolah.
const UsiaMinCKGDewasa = 18

// ModeCKG menyatakan apakah kunjungan memakai layar CKG.
func ModeCKG(k loket.Kunjungan) bool { return k.Jenis == "CKG" }

func loadAmbang(fsys fs.FS) (map[string][]Ambang, error) {
	rows, err := readCSV(fsys, "data/klinis/ambang-ckg.csv")
	if err != nil {
		return nil, err
	}
	out := map[string][]Ambang{}
	for i, r := range rows {
		urut, e1 := strconv.Atoi(r["urut"])
		mn, e2 := strconv.Atoi(r["min"])
		mx, e3 := strconv.Atoi(r["max"])
		if e1 != nil || e2 != nil || e3 != nil || mn > mx || r["hasil"] == "" {
			return nil, fmt.Errorf("ambang-ckg.csv baris %d tidak valid", i+2)
		}
		out[r["pemeriksaan"]] = append(out[r["pemeriksaan"]], Ambang{Versi: r["versi"], Pemeriksaan: r["pemeriksaan"], Hasil: r["hasil"],
			TindakLanjut: r["tindak_lanjut"], Urut: urut, Min: mn, Max: mx, Abnormal: r["abnormal"] == "ya"})
	}
	for k, v := range out {
		sort.Slice(v, func(i, j int) bool { return v[i].Min < v[j].Min })
		for i := 1; i < len(v); i++ {
			if v[i].Min != v[i-1].Max+1 {
				return nil, fmt.Errorf("ambang-ckg.csv: rentang %s tidak bersambung di %q", k, v[i].Hasil)
			}
		}
	}
	return out, nil
}

// Persepuluhan membaca angka desimal (koma atau titik, satu angka di belakang koma) menjadi persepuluhan bulat,
// mis. "18,5" -> 185, "120" -> 1200. Tidak memakai float (AGENTS 12.3).
func Persepuluhan(s string) (int, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	if s == "" {
		return 0, false
	}
	bulat, pecah, ada := strings.Cut(s, ".")
	if len(pecah) > 1 || (ada && pecah == "") {
		return 0, false
	}
	b, err := strconv.Atoi(bulat)
	if err != nil || b < 0 {
		return 0, false
	}
	p := 0
	if pecah != "" {
		if p, err = strconv.Atoi(pecah); err != nil {
			return 0, false
		}
	}
	return b*10 + p, true
}

func teksPersepuluhan(n int) string {
	if n%10 == 0 {
		return strconv.Itoa(n / 10)
	}
	return strconv.Itoa(n/10) + "," + strconv.Itoa(n%10)
}

func (c *Catalog) cariAmbang(jenis string, n int) (Ambang, bool) {
	for _, a := range c.Ambang[jenis] {
		if n >= a.Min && n <= a.Max {
			return a, true
		}
	}
	return Ambang{}, false
}

// imtPersepuluhan menghitung IMT dalam persepuluhan, dibulatkan: BB (kg) / TB (m)^2 dengan aritmetika bulat.
func imtPersepuluhan(bb, tb int) int {
	if tb <= 0 {
		return 0
	}
	// bb dan tb dalam persepuluhan: IMT*10 = bb/10 / (tb/1000)^2 * 10 = bb*1e6 / tb^2
	num, den := bb*1_000_000, tb*tb
	return (num + den/2) / den
}

// TDDipakai mengembalikan tekanan darah yang dinilai: rerata dua pengukuran bila pengukuran pertama ≥140/90,
// sesuai juknis. ok false bila pengukuran ulang dibutuhkan tetapi belum diisi.
func TDDipakai(f map[string]string) (sis, dia int, perluUlang, ok bool) {
	s1, a := Persepuluhan(f["td_sis"])
	d1, b := Persepuluhan(f["td_dia"])
	if !a || !b {
		return 0, 0, false, false
	}
	if s1 < 1400 && d1 < 900 {
		return s1, d1, false, true
	}
	s2, c := Persepuluhan(f["td_sis2"])
	d2, d := Persepuluhan(f["td_dia2"])
	if !c || !d {
		return s1, d1, true, false
	}
	return (s1 + s2 + 1) / 2, (d1 + d2 + 1) / 2, true, true
}

// GDSDipakai mengembalikan GDS yang dinilai: pemeriksaan ulang bila pemeriksaan pertama ≥140 mg/dL.
func GDSDipakai(f map[string]string) (n int, perluUlang, ok bool) {
	g1, a := Persepuluhan(f["gds"])
	if !a {
		return 0, false, false
	}
	if g1 < 1400 {
		return g1, false, true
	}
	g2, b := Persepuluhan(f["gds2"])
	if !b {
		return g1, true, false
	}
	return g2, true, true
}

// pemeriksaanFisikCKG adalah pemeriksaan nakes dengan hasil Normal/Tidak normal.
var pemeriksaanFisikCKG = []struct{ Kode, Nama, TindakLanjut string }{
	{"mata", "Mata (tajam penglihatan)", "Tidak normal: koreksi dan rujukan sesuai juknis."},
	{"telinga", "Telinga (otoskop dan tes pendengaran)", "Tidak normal: tata laksana serumen atau infeksi, rujuk bila perlu."},
	{"gigi", "Gigi dan mulut", "Tidak normal: rujuk ke Poli Gigi."},
	{"kulit", "Kulit (kusta, skabies, frambusia)", "Ada temuan: periksa dokter dan tata laksana sesuai pedoman program."},
}

// KlasifikasiCKG mengklasifikasikan isian CKG. jk adalah "L" atau "P".
func (c *Catalog) KlasifikasiCKG(f map[string]string, jk string) []HasilCKG {
	var out []HasilCKG
	tambah := func(nama, nilai string, a Ambang) {
		out = append(out, HasilCKG{Pemeriksaan: nama, Nilai: nilai, Hasil: a.Hasil, TindakLanjut: a.TindakLanjut, Abnormal: a.Abnormal})
	}
	bb, okB := Persepuluhan(f["bb"])
	tb, okT := Persepuluhan(f["tb"])
	if okB && okT && tb > 0 {
		imt := imtPersepuluhan(bb, tb)
		if a, ok := c.cariAmbang("imt", imt); ok {
			tambah("Indeks massa tubuh", teksPersepuluhan(imt)+" kg/m²", a)
		}
	}
	if lp, ok := Persepuluhan(f["lp"]); ok && (jk == "L" || jk == "P") {
		if a, ok := c.cariAmbang("lp_"+jk, lp); ok {
			tambah("Lingkar perut", teksPersepuluhan(lp)+" cm", a)
		}
	}
	if sis, dia, ulang, ok := TDDipakai(f); ok {
		as, ok1 := c.cariAmbang("td_sis", sis)
		ad, ok2 := c.cariAmbang("td_dia", dia)
		if ok1 && ok2 {
			a := as
			if ad.Urut > as.Urut {
				a = ad
			}
			nilai := teksPersepuluhan(sis) + "/" + teksPersepuluhan(dia) + " mmHg"
			if ulang {
				nilai += " (rerata 2 pengukuran)"
			}
			tambah("Tekanan darah", nilai, a)
		}
	}
	if g, ulang, ok := GDSDipakai(f); ok {
		if a, ok := c.cariAmbang("gds", g); ok {
			nilai := teksPersepuluhan(g) + " mg/dL"
			if ulang {
				nilai += " (pemeriksaan ulang)"
			}
			tambah("Gula darah sewaktu", nilai, a)
		}
	}
	if g, ok := Persepuluhan(f["gdp"]); ok {
		if a, ok := c.cariAmbang("gdp", g); ok {
			tambah("Gula darah puasa", teksPersepuluhan(g)+" mg/dL", a)
		}
	}
	if hb, ok := Persepuluhan(f["hb"]); ok {
		if a, ok := c.cariAmbang("hb", hb); ok {
			tambah("Hemoglobin", teksPersepuluhan(hb)+" g/dL", a)
		}
	}
	for _, p := range pemeriksaanFisikCKG {
		switch f[p.Kode] {
		case "Normal":
			out = append(out, HasilCKG{Pemeriksaan: p.Nama, Hasil: "Normal"})
		case "Tidak normal":
			out = append(out, HasilCKG{Pemeriksaan: p.Nama, Hasil: "Tidak normal", TindakLanjut: p.TindakLanjut, Abnormal: true})
		}
	}
	return out
}

// AdaAbnormal menyatakan apakah ada hasil yang perlu dilihat dokter.
func AdaAbnormal(h []HasilCKG) bool {
	for _, x := range h {
		if x.Abnormal {
			return true
		}
	}
	return false
}

// UmurTahun menghitung umur dalam tahun pada tanggal tertentu; -1 bila tidak diketahui.
func UmurTahun(p loket.Pasien, now time.Time) int {
	if p.TglLahir.IsZero() {
		if p.UmurPerkiraan > 0 {
			return p.UmurPerkiraan
		}
		return -1
	}
	y := now.Year() - p.TglLahir.Year()
	if now.YearDay() < p.TglLahir.YearDay() {
		y--
	}
	return y
}

// SyaratSelesaiCKG mengembalikan isian wajib paket CKG dewasa/lansia yang belum lengkap.
func SyaratSelesaiCKG(f map[string]string) []string {
	var out []string
	if _, ok := Persepuluhan(f["tb"]); !ok {
		out = append(out, "Tinggi badan belum diisi.")
	}
	if _, ok := Persepuluhan(f["bb"]); !ok {
		out = append(out, "Berat badan belum diisi.")
	}
	if _, ok := Persepuluhan(f["lp"]); !ok {
		out = append(out, "Lingkar perut belum diisi.")
	}
	switch _, _, ulang, ok := TDDipakai(f); {
	case !ok && ulang:
		out = append(out, "Tekanan darah pertama ≥140/90 mmHg: ukur ulang setelah 3–5 menit dan isi pengukuran kedua.")
	case !ok:
		out = append(out, "Tekanan darah belum diisi.")
	}
	switch _, ulang, ok := GDSDipakai(f); {
	case !ok && ulang:
		out = append(out, "GDS pertama ≥140 mg/dL: periksa ulang setelah 30 menit–1 jam dan isi hasilnya.")
	case !ok:
		out = append(out, "Gula darah sewaktu belum diisi.")
	}
	return out
}

// ErrBukanDewasa dikembalikan bila paket CKG dewasa dipakai untuk peserta di bawah 18 tahun.
var ErrBukanDewasa = errors.New("paket CKG di RME baru untuk dewasa dan lansia; balita dan anak sekolah memakai paketnya masing-masing")

var batasCKG = map[string]rentang{
	"lp": {30, 250, "Lingkar perut"}, "td_sis2": {40, 300, "Tekanan darah sistolik ulang"}, "td_dia2": {20, 200, "Tekanan darah diastolik ulang"},
	"gds": {10, 1000, "Gula darah sewaktu"}, "gdp": {10, 1000, "Gula darah puasa"}, "gds2": {10, 1000, "Gula darah sewaktu ulang"}, "hb": {2, 25, "Hemoglobin"},
}

// ValidasiCKG memeriksa rentang wajar isian CKG (tanda vital, antropometri, PoCT).
func ValidasiCKG(f map[string]string) map[string]string {
	out := Validasi(f)
	for k, r := range batasCKG {
		v := strings.TrimSpace(f[k])
		if v == "" {
			continue
		}
		n, ok := Persepuluhan(v)
		switch {
		case !ok:
			out[k] = r.label + " harus berupa angka (satu angka di belakang koma)."
		case n < int(r.min*10) || n > int(r.max*10):
			out[k] = fmt.Sprintf("%s di luar rentang wajar (%g–%g).", r.label, r.min, r.max)
		}
	}
	return out
}

// GeriatriCKG adalah hasil skrining geriatri lansia (SKILAS dan AKS).
type GeriatriCKG struct {
	Positif       []lansia.DomainPositif
	SKILASLengkap bool
	SkorAKS       int
	KategoriAKS   string
	AKSAbnormal   bool
	AKSLengkap    bool
}

// Geriatri menilai SKILAS dan AKS dari isian.
func (c *Catalog) Geriatri(f map[string]string) GeriatriCKG {
	var g GeriatriCKG
	if c.Lansia == nil {
		return g
	}
	g.Positif, g.SKILASLengkap = c.Lansia.HasilSKILAS(f)
	if skor, k, err := c.Lansia.SkorAKS(f); err == nil {
		g.SkorAKS, g.KategoriAKS, g.AKSAbnormal, g.AKSLengkap = skor, k.Hasil, k.Abnormal, true
	}
	return g
}

// Abnormal menyatakan apakah skrining geriatri perlu tindak lanjut dokter.
func (g GeriatriCKG) Abnormal() bool { return len(g.Positif) > 0 || g.AKSAbnormal }

// HasilCKGKunjungan mengklasifikasikan CKG satu kunjungan menurut umur peserta pada tanggal kunjungan, sama dengan
// layar CKG. abnormal true bila ada hasil yang perlu dilihat dokter (termasuk skrining geriatri lansia). paket false
// bila umur peserta tidak termasuk paket CKG di RME.
func (s *Store) HasilCKGKunjungan(row loket.Baris, e Encounter) (hs []HasilCKG, abnormal, paket bool) {
	t := row.K.Daftar
	umur := UmurTahun(row.P, t)
	switch {
	case ModeBalita(umur):
		hs = s.Cat.KlasifikasiBalita(e.Fields, row.P.JK, UmurBulan(row.P, t))
		return hs, AdaAbnormal(hs), true
	case ModeSekolah(umur):
		hs = s.Cat.KlasifikasiSekolah(e.Fields, row.P.JK, UmurBulan(row.P, t))
		return hs, AdaAbnormal(hs), true
	case umur >= 0 && umur < UsiaMinCKGDewasa:
		return nil, false, false
	}
	hs = s.Cat.KlasifikasiCKG(e.Fields, row.P.JK)
	abnormal = AdaAbnormal(hs)
	if umur >= 60 {
		abnormal = abnormal || s.Cat.Geriatri(e.Fields).Abnormal()
	}
	return hs, abnormal, true
}

// NomorSKS menyusun nomor Surat Keterangan Sehat dari kunjungan CKG: kode Puskesmas, nomor kunjungan, tahun.
func NomorSKS(u loket.Unit, b loket.Baris) string {
	kode := u.Kode
	if kode == "" {
		kode = u.ID
	}
	return fmt.Sprintf("SKS/%s/%s/%d", kode, b.K.ID, b.K.Daftar.In(loket.WIB).Year())
}
