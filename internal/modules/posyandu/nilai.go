package posyandu

import (
	"strconv"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// Teks hasil yang boleh dilihat kader. Kader tidak menerima diagnosis atau saran tata laksana klinis (AGENTS 11.7).
const (
	HasilNormal = "Normal"
	HasilRujuk  = "Perlu dirujuk ke nakes"
	TindakRujuk = "Rujuk ke nakes (Pustu/Puskesmas)"
)

// Temuan adalah hasil satu pemeriksaan sederhana untuk kader.
type Temuan struct {
	Pemeriksaan, Nilai, Hasil string
	Rujuk                     bool
}

// Validasi memeriksa isian formulir kelompok untuk jenis kelamin sasaran. Mengembalikan isian bersih (angka ditulis
// dengan koma desimal) dan galat per kolom.
func (m *Master) Validasi(kelompok, jk string, f map[string]string) (map[string]string, map[string]string) {
	bersih, errs := map[string]string{}, map[string]string{}
	for _, x := range m.IsianUntuk(kelompok, jk) {
		v := strings.TrimSpace(f[x.Kode])
		if v == "" {
			if x.Wajib {
				errs[x.Kode] = x.Label + " wajib diisi."
			}
			continue
		}
		switch x.Jenis {
		case "pilihan":
			ok := false
			for _, p := range x.Pilihan {
				ok = ok || p == v
			}
			if !ok {
				errs[x.Kode] = "Pilih " + strings.ToLower(x.Label) + " dari daftar."
				continue
			}
			bersih[x.Kode] = v
		case "bulat":
			n, err := strconv.Atoi(v)
			if err != nil || n*10 < x.Min || n*10 > x.Maks {
				errs[x.Kode] = rentang(x)
				continue
			}
			bersih[x.Kode] = strconv.Itoa(n)
		default:
			n, ok := rajal.Persepuluhan(v)
			if !ok || n < x.Min || n > x.Maks {
				errs[x.Kode] = rentang(x)
				continue
			}
			bersih[x.Kode] = rajal.TeksPersepuluhan(n)
		}
	}
	_, s := bersih["td_sis"]
	_, d := bersih["td_dia"]
	if s != d && errs["td_sis"] == "" && errs["td_dia"] == "" {
		errs["td_dia"] = "Isi tekanan darah sistolik dan diastolik sekaligus, atau kosongkan keduanya."
	}
	return bersih, errs
}

func rentang(x Isian) string {
	return x.Label + " harus angka " + rajal.TeksPersepuluhan(x.Min) + "–" + rajal.TeksPersepuluhan(x.Maks) + " " + x.Satuan + "."
}

// pertumbuhanKader adalah awalan nama pemeriksaan status gizi yang boleh tampil ke kader. Daftar putih: butir lain
// dari penilaian CKG (mis. lanjutan pemeriksaan program tertentu atau gula darah) tidak diteruskan.
var pertumbuhanKader = []string{"Berat badan menurut", "Panjang badan menurut", "Tinggi badan menurut", "Indeks massa tubuh menurut", "Status gizi (IMT/U)"}

func bolehKader(nama string) bool {
	for _, a := range pertumbuhanKader {
		if strings.HasPrefix(nama, a) {
			return true
		}
	}
	return false
}

// Nilai menilai isian bersih satu sasaran. bulan adalah umur dalam bulan penuh.
func (m *Master) Nilai(kelompok, jk string, bulan int, f map[string]string) []Temuan {
	var out []Temuan
	switch kelompok {
	case Balita:
		out = append(out, m.pertumbuhan(m.Klinis.PertumbuhanAnak(f, jk, bulan))...)
	case Remaja:
		out = append(out, m.pertumbuhan(m.Klinis.PertumbuhanRemaja(f, jk, bulan))...)
	case Lansia:
		bb, ok1 := rajal.Persepuluhan(f["bb"])
		tb, ok2 := rajal.Persepuluhan(f["tb"])
		if ok1 && ok2 && tb > 0 {
			imt := rajal.IMTPersepuluhan(bb, tb)
			if a, ok := m.Klinis.NilaiAmbang("imt", imt); ok {
				out = append(out, sederhana("Indeks massa tubuh (IMT)", rajal.TeksPersepuluhan(imt)+" kg/m²", a.Abnormal))
			}
		}
		if lp, ok := rajal.Persepuluhan(f["lp"]); ok && (jk == "L" || jk == "P") {
			if a, ok := m.Klinis.NilaiAmbang("lp_"+jk, lp); ok {
				out = append(out, sederhana("Lingkar perut", rajal.TeksPersepuluhan(lp)+" cm", a.Abnormal))
			}
		}
		out = append(out, m.nilaiLansia(jk, bulan, f)...)
	}
	if n, ok := rajal.Persepuluhan(f["lila"]); ok {
		if a, ok := m.ambang("lila", kelompok, bulan, n); ok {
			out = append(out, sederhana("Lingkar lengan atas (LILA)", rajal.TeksPersepuluhan(n)+" cm", a.Rujuk))
		}
	}
	if t, ok := m.tekananDarah(f, kelompok, jk, bulan); ok {
		out = append(out, t)
	}
	return out
}

// nilaiLansia menilai isian tambahan Posyandu lansia (Buku Kesehatan Lansia 2025 Bab 3): lingkar betis, gula darah
// sewaktu (ambang CKG KMK 84/2026), kolesterol, SKILAS, dan AKS. Kader hanya melihat "Normal" atau "Perlu dirujuk".
func (m *Master) nilaiLansia(jk string, bulan int, f map[string]string) []Temuan {
	var out []Temuan
	if lb, ok := rajal.Persepuluhan(f["lb"]); ok && (jk == "L" || jk == "P") {
		if a, ok := m.ambang("lb_"+jk, Lansia, bulan, lb); ok {
			out = append(out, sederhana("Lingkar betis", rajal.TeksPersepuluhan(lb)+" cm", a.Rujuk))
		}
	}
	if g, err := strconv.Atoi(f["gds"]); err == nil {
		if a, ok := m.Klinis.NilaiAmbang("gds", g*10); ok {
			out = append(out, sederhana("Gula darah sewaktu", f["gds"]+" mg/dL", a.Abnormal))
		}
	}
	if k, err := strconv.Atoi(f["kol"]); err == nil {
		if a, ok := m.ambang("kol", Lansia, bulan, k*10); ok {
			out = append(out, sederhana("Kolesterol total", f["kol"]+" mg/dL", a.Rujuk))
		}
	}
	var diisi, terganggu int
	for _, d := range DomainSKILAS {
		switch f["skilas_"+d] {
		case "":
		case "Tidak terganggu":
			diisi++
		default: // terganggu atau tidak dapat diperiksa: dirujuk untuk asesmen lanjutan di Puskesmas
			diisi++
			terganggu++
		}
	}
	if diisi > 0 {
		out = append(out, sederhana("Skrining lansia sederhana (SKILAS)", strconv.Itoa(diisi)+" dari 6 domain diperiksa", terganggu > 0))
	}
	if s, err := strconv.Atoi(f["aks_skor"]); err == nil && m.Klinis.Lansia != nil {
		for _, k := range m.Klinis.Lansia.Kategori {
			if s >= k.Min && s <= k.Max {
				out = append(out, sederhana("Kemandirian (AKS)", strconv.Itoa(s)+" dari 20", k.Abnormal))
				break
			}
		}
	}
	return out
}

// DomainSKILAS adalah enam domain SKILAS (WHO ICOPE) sebagai akhiran kode isian skilas_*.
var DomainSKILAS = []string{"kognitif", "mobilisasi", "nutrisi", "penglihatan", "pendengaran", "depresi"}

func sederhana(nama, nilai string, rujuk bool) Temuan {
	if rujuk {
		return Temuan{Pemeriksaan: nama, Nilai: nilai, Hasil: HasilRujuk, Rujuk: true}
	}
	return Temuan{Pemeriksaan: nama, Nilai: nilai, Hasil: HasilNormal}
}

// pertumbuhan meneruskan kategori status gizi (nama kategori boleh dilihat kader) tanpa saran tindak lanjut klinis.
func (m *Master) pertumbuhan(hs []rajal.HasilCKG) []Temuan {
	var out []Temuan
	for _, h := range hs {
		if !bolehKader(h.Pemeriksaan) {
			continue
		}
		out = append(out, Temuan{Pemeriksaan: h.Pemeriksaan, Nilai: h.Nilai, Hasil: h.Hasil, Rujuk: h.Abnormal})
	}
	return out
}

// tekananDarah: ambang khusus kelompok dari data/posyandu/ambang.csv bila ada; selain itu ambang CKG Sekolah untuk umur 7–17 tahun, ambang CKG dewasa untuk umur lainnya.
func (m *Master) tekananDarah(f map[string]string, kelompok, jk string, bulan int) (Temuan, bool) {
	s, ok1 := rajal.Persepuluhan(f["td_sis"])
	d, ok2 := rajal.Persepuluhan(f["td_dia"])
	if !ok1 || !ok2 {
		return Temuan{}, false
	}
	nilai := rajal.TeksPersepuluhan(s) + "/" + rajal.TeksPersepuluhan(d) + " mmHg"
	// Ambang khusus kelompok (mis. ibu hamil, Buku KIA 2024) lebih dulu dari ambang CKG.
	if a, ok := m.ambang("td_sis", kelompok, bulan, s); ok {
		if b, ok := m.ambang("td_dia", kelompok, bulan, d); ok {
			return sederhana("Tekanan darah", nilai, a.Rujuk || b.Rujuk), true
		}
	}
	umur := bulan / 12
	var rs, rd, ada1, ada2 bool
	if umur >= 7 && umur <= 17 {
		a, x := m.Klinis.NilaiAmbangSekolah("td_sis", umur, jk, s)
		b, y := m.Klinis.NilaiAmbangSekolah("td_dia", umur, jk, d)
		rs, rd, ada1, ada2 = a.Abnormal, b.Abnormal, x, y
	} else {
		a, x := m.Klinis.NilaiAmbang("td_sis", s)
		b, y := m.Klinis.NilaiAmbang("td_dia", d)
		rs, rd, ada1, ada2 = a.Abnormal, b.Abnormal, x, y
	}
	if !ada1 && !ada2 {
		return Temuan{}, false
	}
	return sederhana("Tekanan darah", nilai, rs || rd), true
}

// AdaRujuk menyatakan ada temuan yang perlu dirujuk.
func AdaRujuk(ts []Temuan) bool {
	for _, t := range ts {
		if t.Rujuk {
			return true
		}
	}
	return false
}
