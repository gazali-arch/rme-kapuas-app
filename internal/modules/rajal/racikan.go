package rajal

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// Resep racikan (AGENTS 10.4, SATUSEHAT Playbook Pelayanan Kefarmasian bagian peresepan racikan).
//
// Seluruh hitungan memakai bilangan rasional tepat (math/big), tidak ada float. Dua jenis:
//   - d.t.d. (da tales doses): dokter menulis dosis zat per satuan jadi (mis. 125 mg per kapsul) dan jumlah satuan jadi
//     (mis. 20 kapsul). Sediaan yang dibutuhkan = dosis x jumlah jadi / kekuatan sediaan (125 x 20 / 500 = 5 tablet).
//   - non-d.t.d.: dokter menulis jumlah sediaan yang dibagi (mis. 10 tablet dibuat 30 kapsul).
//
// Aturan pembulatan: narkotika tidak dibulatkan, jadi kebutuhan yang tidak bulat ditolak (stok tercatat dalam satuan
// bulat). Non-narkotika dibulatkan ke atas untuk stok yang dipotong. Nilai tepat tetap dihitung dan ditampilkan.

// Jenis racikan.
const (
	RacikanDTD    = "dtd"
	RacikanNonDTD = "non_dtd"
)

// Batas masukan.
const (
	MaksBahanRacikan = 6
	maksDesimal      = 4       // angka di belakang koma yang diterima
	maksDigitBulat   = 7       // angka di depan koma yang diterima
	maksStokRacikan  = 100_000 // batas wajar kebutuhan satu bahan dalam satu racikan
)

// OpsiBentukRacikan adalah bentuk akhir racikan. Kunci disimpan, Nama ditampilkan.
var OpsiBentukRacikan = []struct{ Kode, Nama string }{
	{"kapsul", "Kapsul"},
	{"bungkus", "Bungkus (puyer)"},
	{"pot", "Pot (salep atau krim)"},
}

// BahanRacik adalah satu bahan racikan: satu produk induk KFA (kode 92) dari daftar Fornas.
type BahanRacik struct {
	Kfa  string `json:"kfa"`
	Nama string `json:"nama"`
	// Narkotika ditandai pemeriksa. Aplikasi belum memuat daftar narkotika resmi (lihat docs/catatan-resep-racikan.md).
	Narkotika bool `json:"narkotika,omitempty"`
	// d.t.d.: DosisPerJadi (mis. "125") dalam SatuanDosis dan KekuatanSediaan (mis. "500") dalam SatuanKekuatan. Kedua
	// satuan boleh berbeda (mg, g, mcg); hitungan mengonversinya.
	DosisPerJadi    string `json:"dosis_per_jadi,omitempty"`
	SatuanDosis     string `json:"satuan_dosis,omitempty"`
	KekuatanSediaan string `json:"kekuatan_sediaan,omitempty"`
	SatuanKekuatan  string `json:"satuan_kekuatan,omitempty"`
	// non-d.t.d.: JumlahSediaan yang dibagi (mis. "7,5" tablet).
	JumlahSediaan string `json:"jumlah_sediaan,omitempty"`
}

// Racikan melekat pada satu baris Resep. Jumlah satuan jadi memakai Resep.Jumlah.
type Racikan struct {
	Jenis  string       `json:"jenis"`
	Bentuk string       `json:"bentuk"`
	Bahan  []BahanRacik `json:"bahan"`
}

// KebutuhanBahan adalah hasil hitung satu bahan.
type KebutuhanBahan struct {
	Kfa       string
	Nama      string
	Narkotika bool
	// Tepat adalah kebutuhan sediaan menurut perhitungan tepat. Awalan "±" bila tidak habis dibagi pada 4 desimal.
	Tepat string
	// Stok adalah jumlah sediaan yang dipotong dari stok (bulat). Sama dengan Tepat bila Tepat bilangan bulat.
	Stok int
	// Rincian menuliskan masukan yang dipakai agar dokter dan apoteker dapat memeriksa angkanya.
	Rincian string
}

// parseDesimal membaca bilangan desimal positif ("125", "0,5", "7.5") sebagai rasional tepat. Notasi ilmiah, tanda,
// pecahan, dan angka berlebih ditolak.
func parseDesimal(s string) (*big.Rat, error) {
	raw := strings.TrimSpace(s)
	s = strings.ReplaceAll(raw, ",", ".")
	if s == "" {
		return nil, errors.New("belum diisi")
	}
	bulat, pecah, ada := strings.Cut(s, ".")
	if strings.Contains(raw, ".") && len(pecah) == 3 {
		return nil, errors.New("memakai titik dengan tiga angka di belakangnya sehingga bisa berarti ribuan; tulis desimal dengan koma (mis. 0,125) dan angka bulat tanpa pemisah ribuan (mis. 1000)")
	}
	if bulat == "" || !hanyaAngka(bulat) || (ada && (pecah == "" || !hanyaAngka(pecah))) {
		return nil, errors.New("harus berupa angka desimal, mis. 125 atau 0,5")
	}
	if len(bulat) > maksDigitBulat || len(pecah) > maksDesimal {
		return nil, fmt.Errorf("terlalu panjang (maksimal %d angka bulat dan %d angka di belakang koma)", maksDigitBulat, maksDesimal)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, errors.New("harus berupa angka desimal, mis. 125 atau 0,5")
	}
	if r.Sign() <= 0 {
		return nil, errors.New("harus lebih besar dari nol")
	}
	return r, nil
}

// tampilDesimal menulis rasional dengan koma desimal, tanpa nol di belakang. Awalan "±" bila dibulatkan pada tampilan.
func tampilDesimal(r *big.Rat) string {
	skala := new(big.Rat).Mul(r, new(big.Rat).SetInt64(10_000))
	tepat := skala.IsInt()
	s := r.FloatString(maksDesimal)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	s = strings.ReplaceAll(s, ".", ",")
	if !tepat {
		return "±" + s
	}
	return s
}

// langitBulat membulatkan rasional positif ke atas menjadi bilangan bulat.
func langitBulat(r *big.Rat) *big.Int {
	q, m := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
	if m.Sign() != 0 {
		q.Add(q, big.NewInt(1))
	}
	return q
}

// faktorMikrogram mengubah satuan massa menjadi mikrogram supaya dosis dan kekuatan sediaan dapat berbeda satuan.
func faktorMikrogram(satuan string) (*big.Rat, bool) {
	switch satuan {
	case "mcg":
		return big.NewRat(1, 1), true
	case "mg":
		return big.NewRat(1000, 1), true
	case "g":
		return big.NewRat(1_000_000, 1), true
	}
	return nil, false
}

// kebutuhanBahan menghitung kebutuhan sediaan satu bahan untuk jumlah satuan jadi. Galat tanpa nomor bahan; pemanggil
// menambahkannya.
func kebutuhanBahan(jenis string, b BahanRacik, jumlahJadi int) (*big.Rat, error) {
	switch jenis {
	case RacikanDTD:
		dosis, err := parseDesimal(b.DosisPerJadi)
		if err != nil {
			return nil, fmt.Errorf("dosis per satuan jadi %w", err)
		}
		kuat, err := parseDesimal(b.KekuatanSediaan)
		if err != nil {
			return nil, fmt.Errorf("kekuatan sediaan %w", err)
		}
		fd, ok := faktorMikrogram(b.SatuanDosis)
		if !ok {
			return nil, errors.New("satuan dosis harus mg, g, atau mcg")
		}
		fk, ok := faktorMikrogram(b.SatuanKekuatan)
		if !ok {
			return nil, errors.New("satuan kekuatan sediaan harus mg, g, atau mcg")
		}
		total := new(big.Rat).Mul(dosis, fd)
		total.Mul(total, new(big.Rat).SetInt64(int64(jumlahJadi)))
		return total.Quo(total, new(big.Rat).Mul(kuat, fk)), nil
	case RacikanNonDTD:
		n, err := parseDesimal(b.JumlahSediaan)
		if err != nil {
			return nil, fmt.Errorf("jumlah sediaan %w", err)
		}
		return n, nil
	}
	return nil, errors.New("jenis racikan tidak dikenal")
}

// rincianBahan menuliskan masukan bahan (sudah divalidasi) untuk ditampilkan.
func rincianBahan(jenis string, b BahanRacik, jumlahJadi int, bentuk string) string {
	if jenis == RacikanDTD {
		return fmt.Sprintf("dosis %s %s per satuan jadi x %d, kekuatan sediaan %s %s", strings.TrimSpace(b.DosisPerJadi), b.SatuanDosis,
			jumlahJadi, strings.TrimSpace(b.KekuatanSediaan), b.SatuanKekuatan)
	}
	return fmt.Sprintf("%s sediaan dibagi menjadi %d %s", strings.TrimSpace(b.JumlahSediaan), jumlahJadi, strings.ToLower(namaBentukRacikan(bentuk)))
}

// Hitung menghitung kebutuhan seluruh bahan resep racikan. Galat berbahasa Indonesia dan menyebut nomor bahan.
func (r Resep) Hitung() ([]KebutuhanBahan, error) {
	if r.Racikan == nil {
		return nil, errors.New("bukan resep racikan")
	}
	rc := r.Racikan
	if rc.Jenis != RacikanDTD && rc.Jenis != RacikanNonDTD {
		return nil, errors.New("jenis racikan harus salah satu dari d.t.d. dan non-d.t.d")
	}
	if r.Jumlah < 1 || r.Jumlah > 999 {
		return nil, errors.New("jumlah satuan jadi racikan harus antara 1 dan 999")
	}
	if len(rc.Bahan) == 0 {
		return nil, errors.New("racikan belum punya bahan")
	}
	out := make([]KebutuhanBahan, 0, len(rc.Bahan))
	for i, b := range rc.Bahan {
		kb, err := kebutuhanBahan(rc.Jenis, b, r.Jumlah)
		if err != nil {
			return nil, fmt.Errorf("bahan %d (%s): %w", i+1, b.Nama, err)
		}
		stok := langitBulat(kb)
		if b.Narkotika && !kb.IsInt() {
			return nil, fmt.Errorf("bahan %d (%s): narkotika tidak dibulatkan, tetapi kebutuhannya %s sediaan. Ubah dosis atau jumlah agar kebutuhan bulat", i+1, b.Nama, tampilDesimal(kb))
		}
		if !stok.IsInt64() || stok.Int64() > maksStokRacikan {
			return nil, fmt.Errorf("bahan %d (%s): kebutuhan terlalu besar (maksimal %d sediaan)", i+1, b.Nama, maksStokRacikan)
		}
		out = append(out, KebutuhanBahan{Kfa: b.Kfa, Nama: b.Nama, Narkotika: b.Narkotika, Tepat: tampilDesimal(kb), Stok: int(stok.Int64()),
			Rincian: rincianBahan(rc.Jenis, b, r.Jumlah, rc.Bentuk)})
	}
	return out, nil
}

// RingkasBahan menjelaskan tiap bahan untuk layar dan cetak. Bila perhitungan gagal, baris galat dikembalikan.
func (r Resep) RingkasBahan() []string {
	if r.Racikan == nil {
		return nil
	}
	kb, err := r.Hitung()
	if err != nil {
		return []string{err.Error()}
	}
	out := make([]string, 0, len(kb))
	for _, k := range kb {
		s := fmt.Sprintf("%s (%s): %s sediaan", k.Nama, k.Rincian, k.Tepat)
		if strings.HasPrefix(k.Tepat, "±") || fmt.Sprint(k.Stok) != k.Tepat {
			s += fmt.Sprintf(", stok dipotong %d (dibulatkan ke atas)", k.Stok)
		}
		if k.Narkotika {
			s += " [narkotika]"
		}
		out = append(out, s)
	}
	return out
}

// NamaRacikan menyusun nama baris resep dari bentuk dan nama bahan.
func NamaRacikan(rc Racikan) string {
	nama := make([]string, 0, len(rc.Bahan))
	for _, b := range rc.Bahan {
		nama = append(nama, b.Nama)
	}
	return "Racikan " + strings.ToLower(namaBentukRacikan(rc.Bentuk)) + ": " + strings.Join(nama, " + ")
}

// BentukResepRacikan adalah isi Resep.Bentuk. Pot memuat kata "salep" supaya aturan paket obat (sediaan salep) berlaku.
func BentukResepRacikan(kode string) string {
	switch kode {
	case "pot":
		return "Racikan salep (pot)"
	case "kapsul", "bungkus":
		return "Racikan " + kode
	}
	return ""
}

// SatuanRacikan menurunkan satuan etiket dan jenis obat luar dari Resep.Bentuk racikan.
func SatuanRacikan(bentuk string) (satuan string, luar bool) {
	switch bentuk {
	case "Racikan kapsul":
		return "kapsul", false
	case "Racikan bungkus":
		return "bungkus", false
	case "Racikan salep (pot)":
		return "pot", true
	}
	return "", false
}

func namaBentukRacikan(kode string) string {
	for _, o := range OpsiBentukRacikan {
		if o.Kode == kode {
			return o.Nama
		}
	}
	return ""
}

// MasukanBahan adalah isian formulir satu bahan sebelum divalidasi. Obat berisi kode KFA atau nama obat.
type MasukanBahan struct {
	Obat                            string
	Narkotika                       bool
	DosisPerJadi, SatuanDosis       string
	KekuatanSediaan, SatuanKekuatan string
	JumlahSediaan                   string
}

// MasukanRacikan adalah isian formulir resep racikan.
type MasukanRacikan struct {
	Jenis, Bentuk string
	Jumlah        int
	Dosis, Aturan string
	Bahan         []MasukanBahan
}

// cariObatRacikan menerjemahkan isian (kode KFA atau nama) menjadi satu obat Fornas. Isian ambigu ditolak dengan
// daftar kandidat supaya pemeriksa memilih kodenya.
func (c *Catalog) cariObatRacikan(isian string) (Obat, error) {
	isian = strings.TrimSpace(isian)
	if o, ok := c.Obat(isian); ok {
		return o, nil
	}
	if len([]rune(isian)) < 3 {
		return Obat{}, errors.New("ketik kode KFA atau nama obat (minimal 3 huruf)")
	}
	cocok := c.CariObat(isian, 6)
	for _, o := range cocok {
		if strings.EqualFold(o.Nama, isian) {
			return o, nil
		}
	}
	switch len(cocok) {
	case 0:
		return Obat{}, errors.New("obat tidak ditemukan di daftar Fornas")
	case 1:
		return cocok[0], nil
	}
	var kandidat []string
	for i, o := range cocok {
		if i == 5 {
			break
		}
		kandidat = append(kandidat, fmt.Sprintf("%s [%s]", o.Nama, o.Kode))
	}
	return Obat{}, fmt.Errorf("nama obat cocok dengan beberapa obat, ketik kode KFA-nya: %s", strings.Join(kandidat, "; "))
}

// BangunRacikan memvalidasi isian dan menyusun baris resep racikan. Nama dan kode bahan diambil dari katalog, bukan
// dari formulir.
func (c *Catalog) BangunRacikan(m MasukanRacikan) (Resep, error) {
	if namaBentukRacikan(m.Bentuk) == "" {
		return Resep{}, errors.New("bentuk racikan: pilih kapsul, bungkus, atau pot")
	}
	if m.Jenis != RacikanDTD && m.Jenis != RacikanNonDTD {
		return Resep{}, errors.New("jenis racikan: pilih salah satu dari d.t.d. dan non-d.t.d")
	}
	if len(m.Bahan) == 0 {
		return Resep{}, errors.New("racikan: isi minimal satu bahan")
	}
	if len(m.Bahan) > MaksBahanRacikan {
		return Resep{}, fmt.Errorf("racikan: maksimal %d bahan", MaksBahanRacikan)
	}
	if len([]rune(strings.TrimSpace(m.Dosis))) > 200 || len([]rune(strings.TrimSpace(m.Aturan))) > 200 {
		return Resep{}, errors.New("dosis dan aturan pakai racikan maksimal 200 karakter")
	}
	rc := Racikan{Jenis: m.Jenis, Bentuk: m.Bentuk}
	sudah := map[string]bool{}
	for i, mb := range m.Bahan {
		o, err := c.cariObatRacikan(mb.Obat)
		if err != nil {
			return Resep{}, fmt.Errorf("bahan %d: %w", i+1, err)
		}
		if sudah[o.Kode] {
			return Resep{}, fmt.Errorf("bahan %d (%s): obat yang sama sudah ada di racikan ini", i+1, o.Nama)
		}
		sudah[o.Kode] = true
		b := BahanRacik{Kfa: o.Kode, Nama: o.Nama, Narkotika: mb.Narkotika}
		if m.Jenis == RacikanDTD {
			b.DosisPerJadi, b.SatuanDosis = strings.TrimSpace(mb.DosisPerJadi), strings.TrimSpace(mb.SatuanDosis)
			b.KekuatanSediaan, b.SatuanKekuatan = strings.TrimSpace(mb.KekuatanSediaan), strings.TrimSpace(mb.SatuanKekuatan)
		} else {
			b.JumlahSediaan = strings.TrimSpace(mb.JumlahSediaan)
		}
		rc.Bahan = append(rc.Bahan, b)
	}
	r := Resep{Nama: NamaRacikan(rc), Bentuk: BentukResepRacikan(m.Bentuk),
		Dosis: strings.TrimSpace(m.Dosis), Aturan: strings.TrimSpace(m.Aturan), Jumlah: m.Jumlah, Racikan: &rc}
	if _, err := r.Hitung(); err != nil {
		return Resep{}, err
	}
	return r, nil
}
