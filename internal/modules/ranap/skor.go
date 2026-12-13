package ranap

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
)

// Skala penilaian rawat inap (PRD 4.C Tab 2 dan 3). Butir, skor, kategori, dan pita EWS dibaca dari data/ranap
// berversi; kode Go tidak menyimpan angka skor. Koreksi atas formulir contoh Puskesmas Lamunti dicatat di
// docs/catatan-rawat-inap.md.

// Pilihan adalah satu jawaban butir.
type Pilihan struct {
	Urut  int
	Label string
	Skor  int
}

// Butir adalah satu pertanyaan instrumen.
type Butir struct {
	Kode, Label string
	Pilihan     []Pilihan
}

// Instrumen adalah satu alat penilaian (Morse, VIP, Norton, nyeri).
type Instrumen struct {
	Kode  string
	Butir []Butir
}

// Kategori adalah rentang skor total dengan tindakan.
type Kategori struct {
	Min, Max int
	Nama     string
	Tindakan string
	Alert    bool
}

// Pita adalah rentang nilai TTV dengan skor EWS.
type Pita struct{ Min, Max, Skor int }

// Skala memuat seluruh instrumen, kategori, dan pita EWS satu versi.
type Skala struct {
	Versi     string
	Instrumen map[string]*Instrumen
	Kategori  map[string][]Kategori
	Pita      map[string][]Pita
}

// Nama instrumen yang dipakai layar.
const (
	InstrMorse     = "morse"
	InstrVIP       = "vip"
	InstrNorton    = "norton"
	InstrNyeri     = "nyeri"
	InstrKatz      = "katz"
	InstrApgar     = "apgar"
	InstrKesadaran = "ews_kesadaran"
	katEWS         = "ews"
	katEWSParam    = "ews_parameter"
)

// LabelInstrumen untuk judul layar.
var LabelInstrumen = map[string]string{
	InstrMorse:  "Risiko jatuh (Morse Fall Scale)",
	InstrVIP:    "Phlebitis (VIP Score)",
	InstrNorton: "Risiko dekubitus (Skala Norton)",
	InstrNyeri:  "Skala nyeri (0–10)",
	InstrKatz:   "Perawatan diri (Indeks Katz, RM 11f)",
}

// UrutInstrumen adalah urutan instrumen penilaian di Tab 2.
var UrutInstrumen = []string{InstrMorse, InstrVIP, InstrNorton, InstrNyeri, InstrKatz}

func bacaCSV(fsys fs.FS, nama string, kolom int) ([][]string, error) {
	f, err := fsys.Open(nama)
	if err != nil {
		return nil, fmt.Errorf("buka %s: %w", nama, err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", nama, err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("%s kosong", nama)
	}
	for i, r := range rows {
		if len(r) != kolom {
			return nil, fmt.Errorf("%s baris %d: %d kolom, harus %d", nama, i+1, len(r), kolom)
		}
	}
	return rows[1:], nil
}

func angka(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0, fmt.Errorf("angka %q: %w", s, err)
	}
	return n, nil
}

// MuatSkala membaca dan memeriksa instrumen.csv, kategori.csv, dan ews-pita.csv.
func MuatSkala(fsys fs.FS) (*Skala, error) {
	s := &Skala{Instrumen: map[string]*Instrumen{}, Kategori: map[string][]Kategori{}, Pita: map[string][]Pita{}}
	versi := func(v, nama string, baris int) error {
		if s.Versi == "" {
			s.Versi = v
		}
		if v != s.Versi {
			return fmt.Errorf("%s baris %d: versi %q berbeda dengan %q", nama, baris, v, s.Versi)
		}
		return nil
	}
	rows, err := bacaCSV(fsys, "data/ranap/instrumen.csv", 7)
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		if err := versi(r[0], "instrumen.csv", i+2); err != nil {
			return nil, err
		}
		urut, err := angka(r[4])
		if err != nil {
			return nil, fmt.Errorf("instrumen.csv baris %d: %w", i+2, err)
		}
		skor, err := angka(r[6])
		if err != nil {
			return nil, fmt.Errorf("instrumen.csv baris %d: %w", i+2, err)
		}
		in := s.Instrumen[r[1]]
		if in == nil {
			in = &Instrumen{Kode: r[1]}
			s.Instrumen[r[1]] = in
		}
		if len(in.Butir) == 0 || in.Butir[len(in.Butir)-1].Kode != r[2] {
			for _, b := range in.Butir {
				if b.Kode == r[2] {
					return nil, fmt.Errorf("instrumen.csv baris %d: butir %s tidak berurutan", i+2, r[2])
				}
			}
			in.Butir = append(in.Butir, Butir{Kode: r[2], Label: r[3]})
		}
		b := &in.Butir[len(in.Butir)-1]
		if urut != len(b.Pilihan)+1 {
			return nil, fmt.Errorf("instrumen.csv baris %d: urut %d, harus %d", i+2, urut, len(b.Pilihan)+1)
		}
		b.Pilihan = append(b.Pilihan, Pilihan{Urut: urut, Label: r[5], Skor: skor})
	}
	rows, err = bacaCSV(fsys, "data/ranap/kategori.csv", 7)
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		if err := versi(r[0], "kategori.csv", i+2); err != nil {
			return nil, err
		}
		lo, err1 := angka(r[2])
		hi, err2 := angka(r[3])
		if err := errors.Join(err1, err2); err != nil || lo > hi || (r[6] != "0" && r[6] != "1") || r[4] == "" {
			return nil, fmt.Errorf("kategori.csv baris %d tidak valid", i+2)
		}
		s.Kategori[r[1]] = append(s.Kategori[r[1]], Kategori{Min: lo, Max: hi, Nama: r[4], Tindakan: r[5], Alert: r[6] == "1"})
	}
	rows, err = bacaCSV(fsys, "data/ranap/ews-pita.csv", 5)
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		if err := versi(r[0], "ews-pita.csv", i+2); err != nil {
			return nil, err
		}
		lo, err1 := angka(r[2])
		hi, err2 := angka(r[3])
		sk, err3 := angka(r[4])
		if err := errors.Join(err1, err2, err3); err != nil || lo > hi {
			return nil, fmt.Errorf("ews-pita.csv baris %d tidak valid", i+2)
		}
		s.Pita[r[1]] = append(s.Pita[r[1]], Pita{Min: lo, Max: hi, Skor: sk})
	}
	return s, s.periksa()
}

// periksa memastikan kategori tiap instrumen menutup seluruh rentang skor tanpa celah atau tumpang tindih, dan pita
// EWS bersambung.
func (s *Skala) periksa() error {
	for _, k := range append(append([]string(nil), UrutInstrumen...), InstrKesadaran) {
		if s.Instrumen[k] == nil {
			return fmt.Errorf("instrumen %s tidak ada di instrumen.csv", k)
		}
	}
	if s.Instrumen[InstrApgar] == nil {
		return errors.New("instrumen apgar tidak ada di instrumen.csv")
	}
	for _, k := range append(append([]string(nil), UrutInstrumen...), InstrApgar) {
		lo, hi := s.rentang(k)
		if err := periksaKategori(k, s.Kategori[k], lo, hi); err != nil {
			return err
		}
	}
	maksParam := 0
	for _, p := range []string{"rr", "sistolik", "nadi"} {
		pt := s.Pita[p]
		if len(pt) == 0 {
			return fmt.Errorf("pita EWS %s tidak ada", p)
		}
		sort.Slice(pt, func(i, j int) bool { return pt[i].Min < pt[j].Min })
		for i := range pt {
			if i > 0 && pt[i].Min != pt[i-1].Max+1 {
				return fmt.Errorf("pita EWS %s tidak bersambung pada %d", p, pt[i].Min)
			}
			maksParam = max(maksParam, pt[i].Skor)
		}
		if pt[0].Min != 0 {
			return fmt.Errorf("pita EWS %s harus mulai dari 0", p)
		}
	}
	_, kes := s.rentang(InstrKesadaran)
	maksParam = max(maksParam, kes)
	if err := periksaKategori(katEWSParam, s.Kategori[katEWSParam], 0, maksParam); err != nil {
		return err
	}
	if k := s.Kategori[katEWS]; len(k) == 0 || k[0].Min != 0 {
		return errors.New("kategori ews harus mulai dari 0")
	}
	if err := periksaKategori(katEWS, s.Kategori[katEWS], 0, s.Kategori[katEWS][len(s.Kategori[katEWS])-1].Max); err != nil {
		return err
	}
	for _, k := range s.Kategori[katEWS] {
		if s.peringkat(k.Nama) < 0 {
			return fmt.Errorf("zona ews %q tidak ada di ews_parameter", k.Nama)
		}
	}
	return nil
}

func periksaKategori(nama string, ks []Kategori, lo, hi int) error {
	if len(ks) == 0 {
		return fmt.Errorf("kategori %s tidak ada", nama)
	}
	sort.SliceStable(ks, func(i, j int) bool { return ks[i].Min < ks[j].Min })
	if ks[0].Min > lo || ks[len(ks)-1].Max < hi {
		return fmt.Errorf("kategori %s tidak menutup skor %d–%d", nama, lo, hi)
	}
	for i := 1; i < len(ks); i++ {
		if ks[i].Min != ks[i-1].Max+1 {
			return fmt.Errorf("kategori %s bercelah atau tumpang tindih pada %d", nama, ks[i].Min)
		}
	}
	return nil
}

// rentang mengembalikan skor total terendah dan tertinggi instrumen.
func (s *Skala) rentang(kode string) (lo, hi int) {
	for _, b := range s.Instrumen[kode].Butir {
		mn, mx := b.Pilihan[0].Skor, b.Pilihan[0].Skor
		for _, p := range b.Pilihan {
			mn, mx = min(mn, p.Skor), max(mx, p.Skor)
		}
		lo, hi = lo+mn, hi+mx
	}
	return lo, hi
}

func kategoriUntuk(ks []Kategori, skor int) (Kategori, bool) {
	for _, k := range ks {
		if skor >= k.Min && skor <= k.Max {
			return k, true
		}
	}
	return Kategori{}, false
}

// peringkat zona EWS menurut urutan ews_parameter (Putih terendah, Merah tertinggi); -1 bila tidak dikenal.
func (s *Skala) peringkat(zona string) int {
	for i, k := range s.Kategori[katEWSParam] {
		if k.Nama == zona {
			return i
		}
	}
	return -1
}

// Label mengembalikan judul instrumen.
func (s *Skala) Label(kode string) string {
	if l, ok := LabelInstrumen[kode]; ok {
		return l
	}
	return kode
}

// LabelKesadaran mengembalikan teks tingkat kesadaran menurut urut pilihan.
func (s *Skala) LabelKesadaran(urut int) string {
	in := s.Instrumen[InstrKesadaran]
	if in == nil || len(in.Butir) == 0 || urut < 1 || urut > len(in.Butir[0].Pilihan) {
		return "—"
	}
	return in.Butir[0].Pilihan[urut-1].Label
}

// Penilaian adalah hasil satu instrumen pada satu waktu.
type Penilaian struct {
	Instrumen string         `json:"instrumen"`
	Versi     string         `json:"versi"`
	Jawaban   map[string]int `json:"jawaban"` // kode butir -> urut pilihan
	Total     int            `json:"total"`
	Kategori  string         `json:"kategori"`
	Tindakan  string         `json:"tindakan,omitempty"`
	Alert     bool           `json:"alert,omitempty"`
}

// ErrJawaban menandai jawaban instrumen yang belum lengkap atau tidak dikenal.
var ErrJawaban = errors.New("jawab semua butir penilaian dengan pilihan yang tersedia")

// Nilai menghitung skor total dan kategori satu instrumen. jawaban berisi urut pilihan per butir.
func (s *Skala) Nilai(kode string, jawaban map[string]int) (Penilaian, error) {
	in := s.Instrumen[kode]
	if in == nil {
		return Penilaian{}, fmt.Errorf("instrumen %q: %w", kode, ErrJawaban)
	}
	p := Penilaian{Instrumen: kode, Versi: s.Versi, Jawaban: map[string]int{}}
	for _, b := range in.Butir {
		u, ok := jawaban[b.Kode]
		if !ok || u < 1 || u > len(b.Pilihan) {
			return Penilaian{}, ErrJawaban
		}
		p.Jawaban[b.Kode] = u
		p.Total += b.Pilihan[u-1].Skor
	}
	k, ok := kategoriUntuk(s.Kategori[kode], p.Total)
	if !ok {
		return Penilaian{}, fmt.Errorf("skor %d %s di luar kategori: %w", p.Total, kode, ErrJawaban)
	}
	p.Kategori, p.Tindakan, p.Alert = k.Nama, k.Tindakan, k.Alert
	return p, nil
}

// EWS adalah skor peringatan dini satu observasi.
type EWS struct {
	Versi     string `json:"versi"`
	RR        int    `json:"rr"`
	Sistolik  int    `json:"sistolik"`
	Nadi      int    `json:"nadi"`
	Kesadaran int    `json:"kesadaran"`
	Total     int    `json:"total"`
	Zona      string `json:"zona"`
	Tindakan  string `json:"tindakan,omitempty"`
	Alert     bool   `json:"alert,omitempty"`
}

// Kelas mengembalikan kelas CSS zona.
func (e EWS) Kelas() string { return "zona-" + strings.ToLower(e.Zona) }

func (s *Skala) skorPita(param string, v int) (int, error) {
	for _, p := range s.Pita[param] {
		if v >= p.Min && v <= p.Max {
			return p.Skor, nil
		}
	}
	return 0, fmt.Errorf("nilai %s %d di luar pita EWS", param, v)
}

// HitungEWS menghitung skor EWS dari laju napas, sistolik, nadi, dan urut pilihan kesadaran. Zona adalah zona
// tertinggi antara zona skor total dan zona skor parameter tunggal tertinggi (legenda warna lembar RM 8).
func (s *Skala) HitungEWS(rr, sistolik, nadi, kesadaran int) (EWS, error) {
	e := EWS{Versi: s.Versi}
	var err1, err2, err3 error
	e.RR, err1 = s.skorPita("rr", rr)
	e.Sistolik, err2 = s.skorPita("sistolik", sistolik)
	e.Nadi, err3 = s.skorPita("nadi", nadi)
	if err := errors.Join(err1, err2, err3); err != nil {
		return EWS{}, err
	}
	kes := s.Instrumen[InstrKesadaran].Butir[0]
	if kesadaran < 1 || kesadaran > len(kes.Pilihan) {
		return EWS{}, errors.New("pilih tingkat kesadaran")
	}
	e.Kesadaran = kes.Pilihan[kesadaran-1].Skor
	e.Total = e.RR + e.Sistolik + e.Nadi + e.Kesadaran
	kt, ok := kategoriUntuk(s.Kategori[katEWS], e.Total)
	if !ok {
		kt = s.Kategori[katEWS][len(s.Kategori[katEWS])-1]
	}
	kp, _ := kategoriUntuk(s.Kategori[katEWSParam], max(e.RR, e.Sistolik, e.Nadi, e.Kesadaran))
	e.Zona, e.Tindakan, e.Alert = kt.Nama, kt.Tindakan, kt.Alert || kp.Alert
	if s.peringkat(kp.Nama) > s.peringkat(kt.Nama) {
		e.Zona = kp.Nama
		for _, k := range s.Kategori[katEWS] {
			if k.Nama == kp.Nama {
				e.Tindakan = k.Tindakan
				break
			}
		}
	}
	return e, nil
}
