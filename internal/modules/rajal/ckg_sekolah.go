package rajal

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/antropometri"
)

// Paket CKG Sekolah (usia 7–17 tahun), KMK HK.01.07/MENKES/770/2025.
// Status gizi dinilai menggunakan IMT/U 5–18 tahun dari Standar Antropometri Anak (Permenkes 2/2020).
// Seluruh ambang, rentang wajar, dan perhitungan memakai bilangan bulat (tanpa float).

// Batas umur paket CKG Sekolah (tahun penuh).
const (
	UsiaMinSekolah  = 7
	UsiaMaksSekolah = 17
	UsiaMinSMP      = 13
	UsiaMinSMA      = 16
)

// ModeSekolah menyatakan apakah peserta CKG memakai paket anak usia sekolah dan remaja.
func ModeSekolah(umur int) bool { return umur >= UsiaMinSekolah && umur <= UsiaMaksSekolah }

// JenjangSekolah mengembalikan label jenjang pendidikan menurut usia peserta didik.
func JenjangSekolah(umur int) string {
	switch {
	case umur >= UsiaMinSekolah && umur < UsiaMinSMP:
		return "SD/MI (7–12 tahun)"
	case umur >= UsiaMinSMP && umur < UsiaMinSMA:
		return "SMP/MTs (13–15 tahun)"
	case umur >= UsiaMinSMA && umur <= UsiaMaksSekolah:
		return "SMA/SMK/MA (16–17 tahun)"
	default:
		return ""
	}
}

// AmbangSekolah adalah satu rentang ambang numerik (dalam persepuluhan satuan) CKG Sekolah.
type AmbangSekolah struct {
	Versi, Pemeriksaan, JK, Hasil, TindakLanjut string
	UmurMin, UmurMax, Urut, Min, Max            int
	Abnormal                                    bool
}

// OpsiSekolah adalah satu pilihan hasil pemeriksaan sekolah.
type OpsiSekolah struct {
	Pilihan, TindakLanjut string
	Abnormal              bool
}

// ItemSekolah adalah satu pemeriksaan pilihan CKG Sekolah dengan rentang umur dan jenis kelamin.
type ItemSekolah struct {
	Kode, Nama, JK                string
	UmurMin, UmurMax, UmurKecuali int
	Wajib                         bool
	Opsi                          []OpsiSekolah
}

// Berlaku menyatakan apakah pemeriksaan berlaku untuk umur (tahun) dan jenis kelamin ("L"/"P").
func (it ItemSekolah) Berlaku(umur int, jk string) bool {
	if umur < it.UmurMin || umur > it.UmurMax {
		return false
	}
	if it.UmurKecuali > 0 && umur == it.UmurKecuali {
		return false
	}
	return it.JK == "semua" || it.JK == jk
}

func jkSah(jk string) bool { return jk == "semua" || jk == "L" || jk == "P" }

func loadAmbangSekolah(fsys fs.FS) (map[string][]AmbangSekolah, error) {
	rows, err := readCSV(fsys, "data/klinis/ckg-sekolah-ambang.csv")
	if err != nil {
		return nil, err
	}
	out := map[string][]AmbangSekolah{}
	kelompok := map[string][]AmbangSekolah{}
	for i, r := range rows {
		mnU, e1 := strconv.Atoi(r["umur_min"])
		mxU, e2 := strconv.Atoi(r["umur_max"])
		urut, e3 := strconv.Atoi(r["urut"])
		mn, e4 := strconv.Atoi(r["min"])
		mx, e5 := strconv.Atoi(r["max"])
		jk := r["jk"]
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil ||
			mnU > mxU || mn < 0 || mn > mx || !jkSah(jk) ||
			r["pemeriksaan"] == "" || r["hasil"] == "" || r["tindak_lanjut"] == "" {
			return nil, fmt.Errorf("ckg-sekolah-ambang.csv baris %d tidak valid", i+2)
		}
		a := AmbangSekolah{
			Versi: r["versi"], Pemeriksaan: r["pemeriksaan"], JK: jk,
			Hasil: r["hasil"], TindakLanjut: r["tindak_lanjut"],
			UmurMin: mnU, UmurMax: mxU, Urut: urut, Min: mn, Max: mx,
			Abnormal: r["abnormal"] == "ya",
		}
		out[a.Pemeriksaan] = append(out[a.Pemeriksaan], a)
		key := fmt.Sprintf("%s|%d|%d|%s", a.Pemeriksaan, a.UmurMin, a.UmurMax, a.JK)
		kelompok[key] = append(kelompok[key], a)
	}
	for key, v := range kelompok {
		sort.Slice(v, func(i, j int) bool { return v[i].Min < v[j].Min })
		if v[0].Min != 0 {
			return nil, fmt.Errorf("ckg-sekolah-ambang.csv: rentang %s harus mulai dari 0", key)
		}
		for i := 1; i < len(v); i++ {
			if v[i].Min != v[i-1].Max+1 {
				return nil, fmt.Errorf("ckg-sekolah-ambang.csv: rentang %s tidak bersambung di %q", key, v[i].Hasil)
			}
		}
	}
	for _, wajib := range []string{"td_sis", "td_dia", "gds", "hb"} {
		if len(out[wajib]) == 0 {
			return nil, fmt.Errorf("ckg-sekolah-ambang.csv: ambang %s tidak ada", wajib)
		}
	}
	return out, nil
}

func loadItemSekolah(fsys fs.FS) ([]ItemSekolah, error) {
	rows, err := readCSV(fsys, "data/klinis/ckg-sekolah.csv")
	if err != nil {
		return nil, err
	}
	var out []ItemSekolah
	idx := map[string]int{}
	for i, r := range rows {
		mn, e1 := strconv.Atoi(r["umur_min"])
		mx, e2 := strconv.Atoi(r["umur_max"])
		kec := 0
		var e3 error
		if r["umur_kecuali"] != "" {
			kec, e3 = strconv.Atoi(r["umur_kecuali"])
		}
		jk := r["jk"]
		if e1 != nil || e2 != nil || e3 != nil || mn > mx || !jkSah(jk) ||
			r["kode"] == "" || r["pemeriksaan"] == "" || r["pilihan"] == "" || r["tindak_lanjut"] == "" {
			return nil, fmt.Errorf("ckg-sekolah.csv baris %d tidak valid", i+2)
		}
		j, ok := idx[r["kode"]]
		wajib := r["wajib"] == "ya"
		if !ok {
			j = len(out)
			idx[r["kode"]] = j
			out = append(out, ItemSekolah{
				Kode: r["kode"], Nama: r["pemeriksaan"], JK: jk,
				UmurMin: mn, UmurMax: mx, UmurKecuali: kec, Wajib: wajib,
			})
		}
		it := out[j]
		if it.UmurMin != mn || it.UmurMax != mx || it.UmurKecuali != kec || it.JK != jk || it.Nama != r["pemeriksaan"] || it.Wajib != wajib {
			return nil, fmt.Errorf("ckg-sekolah.csv baris %d: data %s tidak konsisten", i+2, r["kode"])
		}
		out[j].Opsi = append(out[j].Opsi, OpsiSekolah{
			Pilihan: r["pilihan"], TindakLanjut: r["tindak_lanjut"], Abnormal: r["abnormal"] == "ya",
		})
	}
	for _, it := range out {
		if len(it.Opsi) < 2 {
			return nil, fmt.Errorf("ckg-sekolah.csv: %s harus punya minimal 2 pilihan", it.Kode)
		}
	}
	return out, nil
}

// isianTetapSekolah adalah isian layar CKG Sekolah selain pemeriksaan pilihan dari CSV.
var isianTetapSekolah = []string{"bb", "tb", "td_sis", "td_dia", "hb", "gds", "catatan_ckg"}

// KodeSekolah mengembalikan seluruh nama isian layar CKG Sekolah (daftar putih penyimpanan).
func (c *Catalog) KodeSekolah() []string {
	out := append([]string(nil), isianTetapSekolah...)
	for _, it := range c.Sekolah {
		out = append(out, it.Kode)
	}
	return out
}

// ItemSekolahUntuk mengembalikan pemeriksaan pilihan yang berlaku untuk umur (tahun) dan jenis kelamin ("L"/"P").
func (c *Catalog) ItemSekolahUntuk(umur int, jk string) []ItemSekolah {
	var out []ItemSekolah
	for _, it := range c.Sekolah {
		if it.Berlaku(umur, jk) {
			out = append(out, it)
		}
	}
	return out
}

// VersiAmbangSekolah mengembalikan versi tabel ambang CKG Sekolah.
func (c *Catalog) VersiAmbangSekolah() string {
	if a := c.AmbangSekolah["td_sis"]; len(a) > 0 {
		return a[0].Versi
	}
	return ""
}

func (c *Catalog) cariAmbangSekolah(pemeriksaan string, umur int, jk string, nilai int) (AmbangSekolah, bool) {
	for _, a := range c.AmbangSekolah[pemeriksaan] {
		if umur >= 0 && (umur < a.UmurMin || umur > a.UmurMax) {
			continue
		}
		if a.JK != "semua" && a.JK != jk {
			continue
		}
		if nilai >= a.Min && nilai <= a.Max {
			return a, true
		}
	}
	return AmbangSekolah{}, false
}

// WajibHbSekolah menyatakan apakah pemeriksaan Hb wajib: kelas 7 (13 tahun) putra/putri dan kelas 10 (16 tahun) putri.
func WajibHbSekolah(umur int, jk string) bool {
	return umur == UsiaMinSMP || (umur == UsiaMinSMA && jk == "P")
}

// WajibGDSSekolah menyatakan apakah GDS wajib: kelas 7 (13 tahun), SMA (16–17 tahun), atau bila ada keluhan/gejala DM.
func WajibGDSSekolah(umur int, f map[string]string) bool {
	return umur == UsiaMinSMP || (umur >= UsiaMinSMA && umur <= UsiaMaksSekolah) || f["dm_gejala"] == "Ada"
}

type rentangBulat struct {
	min, max int // dalam persepuluhan satuan
	label    string
}

var batasSekolah = map[string]rentangBulat{
	"bb":     {10, 3000, "Berat badan"},
	"tb":     {300, 2500, "Tinggi badan"},
	"td_sis": {400, 3000, "Tekanan darah sistolik"},
	"td_dia": {200, 2000, "Tekanan darah diastolik"},
	"hb":     {20, 250, "Hemoglobin"},
	"gds":    {100, 10000, "Gula darah sewaktu"},
}

// ValidasiSekolah memeriksa rentang wajar isian numerik CKG Sekolah dengan aritmetika bilangan bulat.
func ValidasiSekolah(f map[string]string) map[string]string {
	out := map[string]string{}
	for k, r := range batasSekolah {
		v := strings.TrimSpace(f[k])
		if v == "" {
			continue
		}
		n, ok := Persepuluhan(v)
		switch {
		case !ok:
			out[k] = r.label + " harus berupa angka (paling banyak satu angka di belakang koma)."
		case n < r.min || n > r.max:
			out[k] = fmt.Sprintf("%s di luar rentang wajar (%s–%s).", r.label, teksPersepuluhan(r.min), teksPersepuluhan(r.max))
		}
	}
	if out["td_sis"] == "" && out["td_dia"] == "" {
		sis, ok1 := Persepuluhan(f["td_sis"])
		dia, ok2 := Persepuluhan(f["td_dia"])
		if ok1 && ok2 && dia >= sis {
			out["td_dia"] = "Diastolik harus lebih rendah dari sistolik."
		}
	}
	return out
}

// KlasifikasiSekolah mengklasifikasikan isian CKG Sekolah untuk jk ("L"/"P") dan umur dalam bulan penuh.
func (c *Catalog) KlasifikasiSekolah(f map[string]string, jk string, bulan int) []HasilCKG {
	var out []HasilCKG
	umur := -1
	if bulan >= 0 {
		umur = bulan / 12
	}
	out = append(out, c.pertumbuhanSekolah(f, jk, bulan)...)

	if sis, ok1 := Persepuluhan(f["td_sis"]); ok1 {
		if dia, ok2 := Persepuluhan(f["td_dia"]); ok2 && dia < sis {
			as, okS := c.cariAmbangSekolah("td_sis", umur, jk, sis)
			ad, okD := c.cariAmbangSekolah("td_dia", umur, jk, dia)
			if okS && okD {
				a := as
				if ad.Urut > as.Urut {
					a = ad
				}
				out = append(out, HasilCKG{
					Pemeriksaan:  "Tekanan darah",
					Nilai:        teksPersepuluhan(sis) + "/" + teksPersepuluhan(dia) + " mmHg",
					Hasil:        a.Hasil,
					TindakLanjut: a.TindakLanjut,
					Abnormal:     a.Abnormal,
				})
			}
		}
	}

	if g, ok := Persepuluhan(f["gds"]); ok {
		if a, ok := c.cariAmbangSekolah("gds", umur, jk, g); ok {
			out = append(out, HasilCKG{
				Pemeriksaan:  "Gula darah sewaktu",
				Nilai:        teksPersepuluhan(g) + " mg/dL",
				Hasil:        a.Hasil,
				TindakLanjut: a.TindakLanjut,
				Abnormal:     a.Abnormal,
			})
		}
	}

	if hb, ok := Persepuluhan(f["hb"]); ok {
		if a, ok := c.cariAmbangSekolah("hb", umur, jk, hb); ok {
			out = append(out, HasilCKG{
				Pemeriksaan:  "Hemoglobin",
				Nilai:        teksPersepuluhan(hb) + " g/dL",
				Hasil:        a.Hasil,
				TindakLanjut: a.TindakLanjut,
				Abnormal:     a.Abnormal,
			})
			if a.Abnormal && WajibHbSekolah(umur, jk) && f["talasemia_dl"] == "" {
				out = append(out, HasilCKG{
					Pemeriksaan:  "Talasemia (anemia usia sekolah)",
					Hasil:        "Perlu pemeriksaan darah lengkap",
					TindakLanjut: "Anemia pada kelas 7 atau siswi kelas 10 dilanjutkan pemeriksaan Hb, MCV, MCH, dan jumlah eritrosit di Puskesmas untuk skrining talasemia.",
					Abnormal:     true,
				})
			}
		}
	}

	if umur >= 0 {
		for _, it := range c.ItemSekolahUntuk(umur, jk) {
			for _, o := range it.Opsi {
				if f[it.Kode] == o.Pilihan {
					out = append(out, HasilCKG{
						Pemeriksaan:  it.Nama,
						Hasil:        o.Pilihan,
						TindakLanjut: o.TindakLanjut,
						Abnormal:     o.Abnormal,
					})
				}
			}
		}
	}
	return out
}

func (c *Catalog) pertumbuhanSekolah(f map[string]string, jk string, bulan int) []HasilCKG {
	bb, okB := Persepuluhan(f["bb"])
	tb, okT := Persepuluhan(f["tb"])
	if c.Antro == nil || bulan < 0 || (jk != "L" && jk != "P") || !okB || !okT || tb <= 0 {
		return nil
	}
	imt := imtPersepuluhan(bb, tb)
	teks := teksPersepuluhan(imt) + " kg/m²"
	z, err := c.Antro.ZonaNilai(antropometri.IMTU, jk, bulan, imt)
	if errors.Is(err, antropometri.ErrDiLuarTabel) {
		return []HasilCKG{{
			Pemeriksaan:  "Status gizi (IMT/U)",
			Nilai:        teks,
			Hasil:        "Di luar rentang tabel",
			TindakLanjut: "Periksa kembali pengukuran berat dan tinggi badan serta konsultasikan ke dokter.",
			Abnormal:     true,
		}}
	}
	if err != nil {
		return nil
	}
	k, ok := c.kategoriGizi("imt_u_anak", z)
	if !ok {
		return nil
	}
	out := []HasilCKG{{
		Pemeriksaan:  "Status gizi (IMT/U)",
		Nilai:        teks,
		Hasil:        k.Hasil,
		TindakLanjut: k.TindakLanjut,
		Abnormal:     k.Abnormal,
	}}
	if z >= antropometri.Plus2Plus3 && f["gds"] == "" {
		out = append(out, HasilCKG{
			Pemeriksaan:  "Gula darah sewaktu (indikasi obesitas)",
			Hasil:        "Perlu pemeriksaan GDS",
			TindakLanjut: "Obesitas dilanjutkan dengan pemeriksaan Gula Darah Sewaktu (GDS) sesuai KMK 770/2025.",
			Abnormal:     true,
		})
	}
	return out
}

// SyaratSelesaiSekolah mengembalikan isian wajib paket CKG Sekolah yang belum lengkap atau tidak valid.
func (c *Catalog) SyaratSelesaiSekolah(f map[string]string, jk string, bulan int) []string {
	var out []string
	if bulan < 0 {
		out = append(out, "Tanggal lahir peserta didik belum tercatat di Loket; umur dalam bulan diperlukan untuk menilai status gizi.")
	}
	errs := ValidasiSekolah(f)
	for _, k := range []string{"bb", "tb", "td_sis", "td_dia", "hb", "gds"} {
		if errs[k] != "" {
			out = append(out, errs[k])
		}
	}
	for _, x := range []struct{ kode, teks string }{
		{"bb", "Berat badan belum diisi."},
		{"tb", "Tinggi badan belum diisi."},
		{"td_sis", "Tekanan darah sistolik belum diisi."},
		{"td_dia", "Tekanan darah diastolik belum diisi."},
	} {
		if errs[x.kode] == "" {
			if _, ok := Persepuluhan(f[x.kode]); !ok {
				out = append(out, x.teks)
			}
		}
	}
	if bulan >= 0 {
		umur := bulan / 12
		if WajibHbSekolah(umur, jk) && errs["hb"] == "" {
			if _, ok := Persepuluhan(f["hb"]); !ok {
				out = append(out, "Hemoglobin wajib diperiksa pada peserta didik kelas 7 (usia 13 tahun) dan siswi kelas 10 (usia 16 tahun).")
			}
		}
		if WajibGDSSekolah(umur, f) && errs["gds"] == "" {
			if _, ok := Persepuluhan(f["gds"]); !ok {
				out = append(out, "Gula darah sewaktu wajib diperiksa pada usia 13 dan 16–17 tahun, atau bila ada keluhan/gejala DM.")
			}
		}
		for _, it := range c.ItemSekolahUntuk(umur, jk) {
			if it.Wajib && f[it.Kode] == "" {
				out = append(out, it.Nama+" belum diisi.")
			}
		}
	}
	return out
}
