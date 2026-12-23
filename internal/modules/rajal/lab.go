package rajal

import (
	"context"
	"fmt"
	"io/fs"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Pemeriksaan laboratorium dari data/klinis/lab-pemeriksaan.csv (berversi; kode LOINC tidak ditulis di kode, AGENTS 10.3).
// Nilai rujukan dan batas kritis disimpan dalam persepuluhan satuan (bilangan bulat). Rujukan dan batas kritis adalah
// CONTOH yang perlu ditetapkan Laboratorium Puskesmas/Labkesda sesuai alat dan reagen.

// Rentang adalah batas bawah dan atas (persepuluhan); Ada false bila tidak ditetapkan.
type Rentang struct {
	Min, Max       int
	AdaMin, AdaMax bool
}

// LabDef adalah satu pemeriksaan laboratorium yang dapat dipesan.
type LabDef struct {
	Versi, Kode, Nama, LOINC, Satuan string
	Kelompok                         string   // kelompok pemeriksaan Formulir 10 bagian IV (hematologi, kimia_klinik, ...)
	Tarif                            string   // kode tarif retribusi (data/tarif/tarif-puskesmas.csv); kosong bila tidak ditarik
	Pilihan                          []string // tipe pilihan; kosong untuk tipe angka
	Abnormal                         []string // pilihan yang bermakna abnormal (mis. Positif, Reaktif), bertanda TandaAbnormal
	PoCT                             bool     // dapat dikerjakan sendiri di Pustu dengan Point of Care Testing (Pedoman Kerja Pustu 2024 hlm. 346)
	Sensitif                         bool     // hasil sensitif (HIV, sifilis, hepatitis): tidak ditampilkan pada verifikasi QR publik
	RujukanL, RujukanP, Kritis       Rentang
}

// Angka menyatakan apakah hasil berupa angka.
func (d LabDef) Angka() bool { return len(d.Pilihan) == 0 }

// Rujukan mengembalikan rentang rujukan menurut jenis kelamin ("L"/"P"; selain itu memakai laki-laki).
func (d LabDef) Rujukan(jk string) Rentang {
	if jk == "P" {
		return d.RujukanP
	}
	return d.RujukanL
}

// TeksRujukan menampilkan rentang rujukan untuk layar.
func (d LabDef) TeksRujukan(jk string) string {
	r := d.Rujukan(jk)
	switch {
	case !d.Angka():
		return ""
	case r.AdaMin && r.AdaMax && r.Min == 0:
		return "≤ " + teksPersepuluhan(r.Max)
	case r.AdaMin && r.AdaMax:
		return teksPersepuluhan(r.Min) + "–" + teksPersepuluhan(r.Max)
	}
	return ""
}

// Tanda hasil laboratorium.
const (
	TandaNormal       = "N"
	TandaRendah       = "L"
	TandaTinggi       = "H"
	TandaKritisRendah = "LL"
	TandaKritisTinggi = "HH"
	TandaAbnormal     = "A" // hasil kualitatif bermakna abnormal (Positif atau Reaktif)
)

// TandaiHasil menilai hasil terhadap rujukan dan batas kritis. ok false bila nilai tidak sah (bukan angka satu
// desimal atau bukan salah satu pilihan). Nilai kritis: di bawah batas kritis bawah atau di atas batas kritis atas.
func (d LabDef) TandaiHasil(nilai, jk string) (tanda string, ok bool) {
	nilai = strings.TrimSpace(nilai)
	if !d.Angka() {
		for _, p := range d.Pilihan {
			if strings.EqualFold(p, nilai) {
				for _, a := range d.Abnormal {
					if strings.EqualFold(a, p) {
						return TandaAbnormal, true
					}
				}
				return TandaNormal, true
			}
		}
		return "", false
	}
	v, ok := Persepuluhan(nilai)
	if !ok || v > 1_000_000 {
		return "", false
	}
	k, r := d.Kritis, d.Rujukan(jk)
	switch {
	case k.AdaMin && v < k.Min:
		return TandaKritisRendah, true
	case k.AdaMax && v > k.Max:
		return TandaKritisTinggi, true
	case r.AdaMin && v < r.Min:
		return TandaRendah, true
	case r.AdaMax && v > r.Max:
		return TandaTinggi, true
	}
	return TandaNormal, true
}

// NilaiBaku menormalkan nilai sah untuk disimpan: angka ditulis ulang dengan koma desimal ("12.5" menjadi "12,5"),
// pilihan memakai ejaan katalog. Nilai tidak sah dikembalikan apa adanya.
func (d LabDef) NilaiBaku(nilai string) string {
	nilai = strings.TrimSpace(nilai)
	if !d.Angka() {
		for _, p := range d.Pilihan {
			if strings.EqualFold(p, nilai) {
				return p
			}
		}
		return nilai
	}
	if v, ok := Persepuluhan(nilai); ok {
		return teksPersepuluhan(v)
	}
	return nilai
}

// Kritis menyatakan apakah tanda termasuk nilai kritis.
func Kritis(tanda string) bool { return tanda == TandaKritisRendah || tanda == TandaKritisTinggi }

func loadLab(fsys fs.FS) ([]LabDef, error) {
	rows, err := readCSV(fsys, "data/klinis/lab-pemeriksaan.csv")
	if err != nil {
		return nil, err
	}
	rentang := func(r map[string]string, a, b string) (Rentang, error) {
		var x Rentang
		var ok bool
		if v := r[a]; v != "" {
			if x.Min, ok = Persepuluhan(v); !ok {
				return x, fmt.Errorf("kolom %s tidak valid", a)
			}
			x.AdaMin = true
		}
		if v := r[b]; v != "" {
			if x.Max, ok = Persepuluhan(v); !ok {
				return x, fmt.Errorf("kolom %s tidak valid", b)
			}
			x.AdaMax = true
		}
		if x.AdaMin && x.AdaMax && x.Min > x.Max {
			return x, fmt.Errorf("%s lebih besar dari %s", a, b)
		}
		return x, nil
	}
	var out []LabDef
	ada := map[string]bool{}
	for i, r := range rows {
		d := LabDef{Versi: r["versi"], Kode: r["kode"], Nama: r["nama"], LOINC: r["loinc"], Satuan: r["satuan"], Tarif: r["tarif"], Kelompok: r["kelompok_f10"],
			PoCT: r["poct"] == "ya", Sensitif: r["sensitif"] == "ya"}
		if d.Kode == "" || d.Nama == "" || ada[d.Kode] || (r["tipe"] != "angka" && r["tipe"] != "pilihan") {
			return nil, fmt.Errorf("lab-pemeriksaan.csv baris %d tidak valid", i+2)
		}
		ada[d.Kode] = true
		if r["tipe"] == "pilihan" {
			d.Pilihan = strings.Split(r["pilihan"], ";")
			if len(d.Pilihan) < 2 {
				return nil, fmt.Errorf("lab-pemeriksaan.csv baris %d: pilihan kurang", i+2)
			}
			if r["abnormal"] != "" {
				d.Abnormal = strings.Split(r["abnormal"], ";")
				for _, a := range d.Abnormal {
					if !contains(d.Pilihan, a) {
						return nil, fmt.Errorf("lab-pemeriksaan.csv baris %d: abnormal %q bukan salah satu pilihan", i+2, a)
					}
				}
			}
		} else {
			var e1, e2, e3 error
			d.RujukanL, e1 = rentang(r, "rujukan_min_l", "rujukan_max_l")
			d.RujukanP, e2 = rentang(r, "rujukan_min_p", "rujukan_max_p")
			d.Kritis, e3 = rentang(r, "kritis_min", "kritis_max")
			if e1 != nil || e2 != nil || e3 != nil {
				return nil, fmt.Errorf("lab-pemeriksaan.csv baris %d: rentang tidak valid", i+2)
			}
		}
		out = append(out, d)
	}
	return out, nil
}

// LabByKode mengembalikan definisi pemeriksaan.
func (c *Catalog) LabByKode(kode string) (LabDef, bool) {
	for _, d := range c.Lab {
		if d.Kode == kode {
			return d, true
		}
	}
	return LabDef{}, false
}

// HasilLabRingkas adalah satu hasil laboratorium untuk layar pemeriksaan dan rekam medis.
type HasilLabRingkas struct {
	Nama, Nilai, Satuan, Rujukan, Tanda string
	Kritis                              bool
	Sensitif                            bool // dari katalog lab; yang tidak berhak atas data HIV melihat Terbatas (SamarkanLabSensitif)
	Terbatas                            bool // hasil disamarkan untuk tampilan ini; bukan data tersimpan
}

// PengisiPoCT mengisi dan membaca hasil PoCT yang dikerjakan nakes Pustu sendiri (dipenuhi modul lab). Hasil langsung
// tervalidasi atas nama pemeriksa setelah semua pemeriksaan yang diminta terisi.
type PengisiPoCT interface {
	IsiPoCT(ctx context.Context, b loket.Baris, unit string, nilai map[string]string, nama string, oleh audit.Pelaku) (selesai bool, err error)
	NilaiPoCT(vid string) map[string]string
}

// PembacaLab membaca hasil laboratorium yang sudah divalidasi untuk satu kunjungan (dipenuhi modul lab).
type PembacaLab interface {
	HasilTervalidasi(vid string) (hasil []HasilLabRingkas, oleh string, ok bool)
}
