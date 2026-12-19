package rajal

import (
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/antropometri"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Paket CKG balita dan anak prasekolah (usia 1–6 tahun), KMK HK.01.07/MENKES/84/2026 Bab II.D.2 dan Tabel 5.2.
// Status gizi dinilai terhadap Standar Antropometri Anak (Permenkes 2/2020). M-CHAT-R/F tidak dimuat karena
// memerlukan lisensi pemegang hak cipta untuk dipakai di RME lintas Puskesmas.

// Batas umur paket balita (tahun penuh).
const (
	UsiaMinBalita  = 1
	UsiaMaksBalita = 6
)

// KategoriGizi adalah satu rentang zona SD dalam satu kelompok kategori status gizi.
type KategoriGizi struct {
	Versi, Kelompok, Hasil, TindakLanjut string
	ZonaMin, ZonaMax                     antropometri.Zona
	Abnormal                             bool
}

// OpsiBalita adalah satu pilihan hasil pemeriksaan balita.
type OpsiBalita struct {
	Pilihan, TindakLanjut string
	Abnormal              bool
}

// ItemBalita adalah satu pemeriksaan balita dengan hasil pilihan.
type ItemBalita struct {
	Kode, Nama       string
	UmurMin, UmurMax int
	Wajib            bool
	Opsi             []OpsiBalita
}

// Berlaku menyatakan apakah pemeriksaan berlaku untuk umur (tahun).
func (it ItemBalita) Berlaku(umur int) bool { return umur >= it.UmurMin && umur <= it.UmurMax }

func loadGiziAnak(fsys fs.FS) (map[string][]KategoriGizi, error) {
	rows, err := readCSV(fsys, "data/klinis/status-gizi-anak.csv")
	if err != nil {
		return nil, err
	}
	out := map[string][]KategoriGizi{}
	for i, r := range rows {
		mn, e1 := strconv.Atoi(r["zona_min"])
		mx, e2 := strconv.Atoi(r["zona_max"])
		if e1 != nil || e2 != nil || mn > mx || r["hasil"] == "" {
			return nil, fmt.Errorf("status-gizi-anak.csv baris %d tidak valid", i+2)
		}
		out[r["kelompok"]] = append(out[r["kelompok"]], KategoriGizi{Versi: r["versi"], Kelompok: r["kelompok"], Hasil: r["hasil"],
			TindakLanjut: r["tindak_lanjut"], ZonaMin: antropometri.Zona(mn), ZonaMax: antropometri.Zona(mx), Abnormal: r["abnormal"] == "ya"})
	}
	for _, k := range []string{"bb_u", "pb_u", "bb_pb", "imt_u_balita", "imt_u_anak"} {
		for _, z := range antropometri.SemuaZona {
			n := 0
			for _, c := range out[k] {
				if z >= c.ZonaMin && z <= c.ZonaMax {
					n++
				}
			}
			if n != 1 {
				return nil, fmt.Errorf("status-gizi-anak.csv: kelompok %s zona %d tercakup %d kali, harus tepat 1", k, z, n)
			}
		}
	}
	return out, nil
}

func loadItemBalita(fsys fs.FS) ([]ItemBalita, error) {
	rows, err := readCSV(fsys, "data/klinis/ckg-balita.csv")
	if err != nil {
		return nil, err
	}
	var out []ItemBalita
	idx := map[string]int{}
	for i, r := range rows {
		mn, e1 := strconv.Atoi(r["umur_min"])
		mx, e2 := strconv.Atoi(r["umur_max"])
		if e1 != nil || e2 != nil || mn > mx || r["kode"] == "" || r["pilihan"] == "" {
			return nil, fmt.Errorf("ckg-balita.csv baris %d tidak valid", i+2)
		}
		j, ok := idx[r["kode"]]
		if !ok {
			j = len(out)
			idx[r["kode"]] = j
			out = append(out, ItemBalita{Kode: r["kode"], Nama: r["pemeriksaan"], UmurMin: mn, UmurMax: mx, Wajib: r["wajib"] == "ya"})
		}
		if it := out[j]; it.UmurMin != mn || it.UmurMax != mx || it.Nama != r["pemeriksaan"] {
			return nil, fmt.Errorf("ckg-balita.csv baris %d: data %s tidak konsisten", i+2, r["kode"])
		}
		out[j].Opsi = append(out[j].Opsi, OpsiBalita{Pilihan: r["pilihan"], TindakLanjut: r["tindak_lanjut"], Abnormal: r["abnormal"] == "ya"})
	}
	for _, it := range out {
		if len(it.Opsi) < 2 {
			return nil, fmt.Errorf("ckg-balita.csv: %s harus punya minimal 2 pilihan", it.Kode)
		}
	}
	return out, nil
}

// isianTetapBalita adalah isian layar balita selain pemeriksaan pilihan.
var isianTetapBalita = []string{"bb", "tb", "cara_ukur", "lk", "kpsp_ya", "hb", "gds", "catatan_ckg"}

// KodeBalita mengembalikan seluruh isian layar balita (untuk daftar putih penyimpanan).
func (c *Catalog) KodeBalita() []string {
	out := append([]string(nil), isianTetapBalita...)
	for _, it := range c.Balita {
		out = append(out, it.Kode)
	}
	return out
}

// ItemBalitaUmur mengembalikan pemeriksaan pilihan yang berlaku untuk umur (tahun).
func (c *Catalog) ItemBalitaUmur(umur int) []ItemBalita {
	var out []ItemBalita
	for _, it := range c.Balita {
		if it.Berlaku(umur) {
			out = append(out, it)
		}
	}
	return out
}

// ModeBalita menyatakan apakah peserta CKG memakai paket balita dan anak prasekolah.
func ModeBalita(umur int) bool { return umur >= UsiaMinBalita && umur <= UsiaMaksBalita }

// UmurBulan menghitung umur dalam bulan penuh; -1 bila tanggal lahir tidak diketahui.
func UmurBulan(p loket.Pasien, now time.Time) int {
	if p.TglLahir.IsZero() {
		return -1
	}
	l := p.TglLahir
	m := (now.Year()-l.Year())*12 + int(now.Month()) - int(l.Month())
	if now.Day() < l.Day() {
		m--
	}
	return m
}

// PanjangDinilai mengembalikan panjang/tinggi badan (persepuluhan cm) setelah koreksi cara ukur, Permenkes 2/2020:
// umur <24 bulan diukur berdiri ditambah 0,7 cm; umur ≥24 bulan diukur telentang dikurangi 0,7 cm.
func PanjangDinilai(tb, bulan int, caraUkur string) int {
	switch {
	case bulan < 24 && caraUkur == "Berdiri":
		return tb + 7
	case bulan >= 24 && caraUkur == "Telentang":
		return tb - 7
	}
	return tb
}

func (c *Catalog) kategoriGizi(kelompok string, z antropometri.Zona) (KategoriGizi, bool) {
	for _, k := range c.GiziAnak[kelompok] {
		if z >= k.ZonaMin && z <= k.ZonaMax {
			return k, true
		}
	}
	return KategoriGizi{}, false
}

// ErrTanpaTglLahir dikembalikan bila status gizi anak tidak dapat dinilai karena tanggal lahir tidak diketahui.
var ErrTanpaTglLahir = errors.New("tanggal lahir anak belum tercatat; umur dalam bulan diperlukan untuk menilai status gizi")

// KlasifikasiBalita mengklasifikasikan isian CKG balita. jk "L"/"P", bulan adalah umur dalam bulan penuh.
func (c *Catalog) KlasifikasiBalita(f map[string]string, jk string, bulan int) []HasilCKG {
	var out []HasilCKG
	umur := bulan / 12
	out = append(out, c.pertumbuhan(f, jk, bulan)...)
	if n, err := strconv.Atoi(f["kpsp_ya"]); err == nil && n >= 0 && n <= 10 {
		// Ambang KPSP disimpan dalam persepuluhan seperti ambang lain (9 jawaban Ya = 90).
		if a, ok := c.cariAmbang("kpsp", n*10); ok {
			out = append(out, HasilCKG{Pemeriksaan: "Perkembangan (KPSP)", Nilai: strconv.Itoa(n) + " jawaban Ya", Hasil: a.Hasil, TindakLanjut: a.TindakLanjut, Abnormal: a.Abnormal})
		}
	}
	if hb, ok := Persepuluhan(f["hb"]); ok {
		if a, ok := c.cariAmbang("hb_anak", hb); ok {
			out = append(out, HasilCKG{Pemeriksaan: "Hemoglobin", Nilai: teksPersepuluhan(hb) + " g/dL", Hasil: a.Hasil, TindakLanjut: a.TindakLanjut, Abnormal: a.Abnormal})
		}
	}
	if g, ok := Persepuluhan(f["gds"]); ok {
		if a, ok := c.cariAmbang("gds_anak", g); ok {
			out = append(out, HasilCKG{Pemeriksaan: "Gula darah sewaktu", Nilai: teksPersepuluhan(g) + " mg/dL", Hasil: a.Hasil, TindakLanjut: a.TindakLanjut, Abnormal: a.Abnormal})
		}
	}
	for _, it := range c.ItemBalitaUmur(umur) {
		for _, o := range it.Opsi {
			if f[it.Kode] == o.Pilihan {
				out = append(out, HasilCKG{Pemeriksaan: it.Nama, Hasil: o.Pilihan, TindakLanjut: o.TindakLanjut, Abnormal: o.Abnormal})
			}
		}
	}
	return out
}

func (c *Catalog) pertumbuhan(f map[string]string, jk string, bulan int) []HasilCKG {
	bb, okB := Persepuluhan(f["bb"])
	tb, okT := Persepuluhan(f["tb"])
	if c.Antro == nil || bulan < 0 || (jk != "L" && jk != "P") || (!okB && !okT) {
		return nil
	}
	var out []HasilCKG
	malnutrisi := false
	nilai := func(kelompok, nama, teks string, z antropometri.Zona, err error) (antropometri.Zona, bool) {
		if errors.Is(err, antropometri.ErrDiLuarTabel) {
			out = append(out, HasilCKG{Pemeriksaan: nama, Nilai: teks, Hasil: "Di luar rentang tabel", Abnormal: true,
				TindakLanjut: "Periksa kembali pengukuran; nilai dengan grafik Buku KIA dan konsultasikan ke dokter."})
			return 0, false
		}
		if err != nil {
			return 0, false
		}
		k, ok := c.kategoriGizi(kelompok, z)
		if !ok {
			return 0, false
		}
		out = append(out, HasilCKG{Pemeriksaan: nama, Nilai: teks, Hasil: k.Hasil, TindakLanjut: k.TindakLanjut, Abnormal: k.Abnormal})
		if z <= antropometri.Min3Min2 && kelompok != "imt_u_balita" {
			malnutrisi = true
		}
		return z, true
	}
	pj := PanjangDinilai(tb, bulan, f["cara_ukur"])
	teksPj := teksPersepuluhan(pj) + " cm"
	if pj != tb {
		teksPj += " (terkoreksi)"
	}
	if bulan > 60 {
		if okB && okT && pj > 0 {
			imt := imtPersepuluhan(bb, pj)
			z, err := c.Antro.ZonaNilai(antropometri.IMTU, jk, bulan, imt)
			nilai("imt_u_anak", "Status gizi (IMT/U)", teksPersepuluhan(imt)+" kg/m²", z, err)
		}
	} else {
		var zBBU, zBBPB, zPBU antropometri.Zona
		var adaBBU, adaBBPB, adaPBU bool
		if okB {
			z, err := c.Antro.ZonaNilai(antropometri.BBU, jk, bulan, bb)
			zBBU, adaBBU = nilai("bb_u", "Berat badan menurut umur (BB/U)", teksPersepuluhan(bb)+" kg", z, err)
		}
		if okT {
			ind, nama := antropometri.PBU, "Panjang badan menurut umur (PB/U)"
			if bulan >= 24 {
				ind, nama = antropometri.TBU, "Tinggi badan menurut umur (TB/U)"
			}
			z, err := c.Antro.ZonaNilai(ind, jk, bulan, pj)
			zPBU, adaPBU = nilai("pb_u", nama, teksPj, z, err)
		}
		if okB && okT {
			ind, nama := antropometri.BBPB, "Berat badan menurut panjang badan (BB/PB)"
			if bulan >= 24 {
				ind, nama = antropometri.BBTB, "Berat badan menurut tinggi badan (BB/TB)"
			}
			z, err := c.Antro.ZonaNilai(ind, jk, pj, bb)
			zBBPB, adaBBPB = nilai("bb_pb", nama, teksPersepuluhan(bb)+" kg; "+teksPj, z, err)
			// Juknis: risiko berat badan lebih atau berisiko gizi lebih dilanjutkan dengan IMT/U.
			if (adaBBU && zBBU >= antropometri.Plus1Plus2) || (adaBBPB && zBBPB >= antropometri.Plus1Plus2) {
				imt := imtPersepuluhan(bb, pj)
				z, err := c.Antro.ZonaNilai(antropometri.IMTU, jk, bulan, imt)
				nilai("imt_u_balita", "Indeks massa tubuh menurut umur (IMT/U)", teksPersepuluhan(imt)+" kg/m²", z, err)
			}
		}
		out = append(out, PenapisanPMTBalita(bulan, zBBU, adaBBU, zBBPB, adaBBPB, zPBU, adaPBU)...)
	}
	if malnutrisi {
		out = append(out, HasilCKG{Pemeriksaan: "Tuberkulosis (status malnutrisi)", Hasil: "Perlu pemeriksaan TB", Abnormal: true,
			TindakLanjut: "Status malnutrisi (berat badan kurang, gizi kurang, gizi buruk, atau pendek) dilanjutkan dengan pemeriksaan TB sesuai juknis."})
	}
	return out
}

// SyaratSelesaiBalita mengembalikan isian wajib paket balita yang belum lengkap. bulan -1 bila tanggal lahir tidak diketahui.
func (c *Catalog) SyaratSelesaiBalita(f map[string]string, bulan int) []string {
	var out []string
	if bulan < 0 {
		out = append(out, "Tanggal lahir anak belum tercatat di Loket; umur dalam bulan diperlukan untuk menilai status gizi.")
	}
	for _, x := range []struct{ kode, teks string }{
		{"bb", "Berat badan belum diisi."}, {"tb", "Panjang/tinggi badan belum diisi."}, {"lk", "Lingkar kepala belum diisi."},
	} {
		if _, ok := Persepuluhan(f[x.kode]); !ok {
			out = append(out, x.teks)
		}
	}
	if n, err := strconv.Atoi(f["kpsp_ya"]); err != nil || n < 0 || n > 10 {
		out = append(out, "Jumlah jawaban Ya pada KPSP belum diisi.")
	}
	if f["cara_ukur"] == "" {
		out = append(out, "Cara ukur panjang/tinggi badan (telentang atau berdiri) belum dipilih.")
	}
	umur := bulan / 12
	if bulan >= 0 && umur == 2 {
		if _, ok := Persepuluhan(f["hb"]); !ok {
			out = append(out, "Hemoglobin wajib diperiksa pada anak usia 2 tahun.")
		}
		if _, ok := Persepuluhan(f["gds"]); !ok {
			out = append(out, "Gula darah sewaktu wajib diperiksa pada anak usia 2 tahun.")
		}
	}
	if bulan >= 0 {
		for _, it := range c.ItemBalitaUmur(umur) {
			if it.Wajib && f[it.Kode] == "" {
				out = append(out, it.Nama+" belum diisi.")
			}
		}
	}
	return out
}

var batasBalita = map[string]rentang{"lk": {20, 70, "Lingkar kepala"}}

// ValidasiBalita memeriksa rentang wajar isian balita.
func ValidasiBalita(f map[string]string) map[string]string {
	out := ValidasiCKG(f)
	for k, r := range batasBalita {
		if f[k] == "" {
			continue
		}
		n, ok := Persepuluhan(f[k])
		switch {
		case !ok:
			out[k] = r.label + " harus berupa angka (satu angka di belakang koma)."
		case n < int(r.min*10) || n > int(r.max*10):
			out[k] = fmt.Sprintf("%s di luar rentang wajar (%g–%g).", r.label, r.min, r.max)
		}
	}
	if v := f["kpsp_ya"]; v != "" {
		if n, err := strconv.Atoi(v); err != nil || n < 0 || n > 10 {
			out["kpsp_ya"] = "Jumlah jawaban Ya pada KPSP berupa bilangan bulat 0–10."
		}
	}
	if v := f["cara_ukur"]; v != "" && v != "Telentang" && v != "Berdiri" {
		out["cara_ukur"] = "Pilih telentang atau berdiri."
	}
	return out
}
