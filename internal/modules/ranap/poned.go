package ranap

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// PONED dan persalinan (PRD 4.C Tab 5): partograf WHO, catatan persalinan kala I–IV, pemantauan kala IV, bayi baru
// lahir (APGAR, perawatan esensial), Keterangan Lahir, bukti pengambilan sampel SHK, dan kunjungan nifas. Sumber:
// Panduan Medik 3.1 Partograf, Buku KIA 2024 (hlm. 112–121), Postman SATUSEHAT INC, PNC, Neonatus, SHK, Data Kelahiran.

// Persalinan adalah data persalinan satu episode rawat inap kebidanan.
type Persalinan struct {
	Isian     map[string]string `json:"isian,omitempty"`
	Partograf []TitikPartograf  `json:"partograf,omitempty"`
	KalaIV    []BarisKalaIV     `json:"kala_iv,omitempty"`
	Bayi      []Bayi            `json:"bayi,omitempty"`
	Nifas     []KunjunganNifas  `json:"nifas,omitempty"`
}

// Nilai mengembalikan isian catatan persalinan (aman dipanggil pada nilai kosong).
func (p Persalinan) Nilai(kode string) string { return p.Isian[kode] }

// TitikPartograf adalah satu pemeriksaan pada partograf. Nilai kosong (nil) berarti tidak diperiksa saat itu.
type TitikPartograf struct {
	Waktu     time.Time `json:"waktu"`
	DJJ       *int      `json:"djj,omitempty"`
	Ketuban   string    `json:"ketuban,omitempty"`
	Molase    string    `json:"molase,omitempty"`
	Pembukaan *int      `json:"pembukaan_cm,omitempty"`
	Penurunan *int      `json:"penurunan_per5,omitempty"`
	Kontraksi *int      `json:"kontraksi_per10menit,omitempty"`
	Durasi    string    `json:"durasi_kontraksi,omitempty"`
	Oksitosin string    `json:"oksitosin,omitempty"`
	Obat      string    `json:"obat_cairan,omitempty"`
	Nadi      *int      `json:"nadi,omitempty"`
	Sistolik  *int      `json:"sistolik,omitempty"`
	Diastolik *int      `json:"diastolik,omitempty"`
	Suhu      *int      `json:"suhu_persepuluhan,omitempty"`
	Protein   string    `json:"urin_protein,omitempty"`
	Aseton    string    `json:"urin_aseton,omitempty"`
	Volume    *int      `json:"urin_volume_ml,omitempty"`
	Oleh      string    `json:"oleh"`
}

// SuhuTeks menampilkan suhu partograf.
func (t TitikPartograf) SuhuTeks() string {
	if t.Suhu == nil {
		return ""
	}
	return fmt.Sprintf("%d,%d", *t.Suhu/10, *t.Suhu%10)
}

// BarisKalaIV adalah satu baris pemantauan kala IV (tiap 15 menit pada jam pertama, tiap 30 menit pada jam kedua).
type BarisKalaIV struct {
	JamKe        int       `json:"jam_ke"`
	Waktu        time.Time `json:"waktu"`
	Sistolik     *int      `json:"sistolik,omitempty"`
	Diastolik    *int      `json:"diastolik,omitempty"`
	Nadi         *int      `json:"nadi,omitempty"`
	Suhu         *int      `json:"suhu_persepuluhan,omitempty"`
	TFU          string    `json:"tfu,omitempty"`
	Kontraksi    string    `json:"kontraksi,omitempty"`
	KandungKemih string    `json:"kandung_kemih,omitempty"`
	Perdarahan   *int      `json:"perdarahan_ml,omitempty"`
	Oleh         string    `json:"oleh"`
}

// SuhuTeks menampilkan suhu kala IV.
func (b BarisKalaIV) SuhuTeks() string { return TitikPartograf{Suhu: b.Suhu}.SuhuTeks() }

// SKL adalah Keterangan Lahir yang sudah diterbitkan.
type SKL struct {
	No     string    `json:"no"`
	Terbit time.Time `json:"terbit"`
	TTD    *TTD      `json:"tanda_tangan,omitempty"`
}

// SHK adalah pengambilan sampel Skrining Hipotiroid Kongenital (dried blood spot) dan tindak lanjutnya.
type SHK struct {
	Diambil    time.Time         `json:"diambil"`
	UmurJam    int               `json:"umur_jam"`
	Lokasi     string            `json:"lokasi"`
	Pendukung  map[string]string `json:"pendukung,omitempty"`
	Isian      map[string]string `json:"isian,omitempty"` // data sampel dan hasil (data/poned/shk-isian.csv)
	Urutan     int               `json:"urutan"`
	NoSpesimen string            `json:"no_spesimen,omitempty"`
	Lab        string            `json:"lab_tujuan,omitempty"`
	Status     string            `json:"status"`
	Hasil      string            `json:"hasil,omitempty"`
	Oleh       string            `json:"oleh"`
	Diubah     time.Time         `json:"diubah"`
}

// Bayi adalah satu bayi yang lahir pada persalinan ini.
type Bayi struct {
	Urut     int                  `json:"urut"`
	PasienID string               `json:"patient_id,omitempty"`
	Lahir    time.Time            `json:"lahir"`
	JK       string               `json:"jk"`
	Jenis    string               `json:"jenis_kelahiran"`
	AnakKe   int                  `json:"anak_ke"`
	Gestasi  int                  `json:"usia_gestasi_minggu"`
	BB       int                  `json:"berat_gram"`
	PB       int                  `json:"panjang_cm"`
	LK       int                  `json:"lingkar_kepala_cm"`
	Keadaan  string               `json:"keadaan"`
	Apgar    map[string]Penilaian `json:"apgar,omitempty"`
	Isian    map[string]string    `json:"isian,omitempty"`
	SKL      *SKL                 `json:"skl,omitempty"`
	SHK      *SHK                 `json:"shk,omitempty"`
	Oleh     string               `json:"oleh"`
}

// Hidup menyatakan bayi lahir hidup.
func (b Bayi) Hidup() bool { return b.Keadaan == "HIDUP" }

// NilaiApgar mengembalikan penilaian APGAR pada menit tertentu untuk template (nil bila belum).
func (b Bayi) NilaiApgar(menit string) *Penilaian {
	if p, ok := b.Apgar[menit]; ok {
		return &p
	}
	return nil
}

// KunjunganNifas adalah satu kunjungan nifas (KF1 sampai KF4).
type KunjunganNifas struct {
	Waktu      time.Time `json:"waktu"`
	Ke         string    `json:"ke"`
	Layanan    []string  `json:"layanan,omitempty"`
	Sistolik   *int      `json:"sistolik,omitempty"`
	Diastolik  *int      `json:"diastolik,omitempty"`
	Nadi       *int      `json:"nadi,omitempty"`
	Suhu       *int      `json:"suhu_persepuluhan,omitempty"`
	RR         *int      `json:"rr,omitempty"`
	Perdarahan *int      `json:"perdarahan_ml,omitempty"`
	Lokhia     string    `json:"lokhia,omitempty"`
	Catatan    string    `json:"catatan,omitempty"`
	Oleh       string    `json:"oleh"`
}

// SuhuTeks menampilkan suhu kunjungan nifas.
func (k KunjunganNifas) SuhuTeks() string { return TitikPartograf{Suhu: k.Suhu}.SuhuTeks() }

// MenitApgar adalah menit penilaian APGAR (Postman Neonatus 05).
var MenitApgar = []string{"1", "5", "10"}

// Galat PONED.
var (
	ErrBukanKebidanan = errors.New("pasien ini tidak ditandai kasus kebidanan")
	ErrBayi           = errors.New("isi waktu lahir, jenis kelamin, jenis kelahiran, keadaan, dan berat lahir")
	ErrSKLTerbit      = errors.New("keterangan lahir sudah diterbitkan; data lahir dan data keterangan lahir terkunci")
	ErrSKLData        = errors.New("lengkapi berat, panjang, dan nama ayah sebelum menerbitkan keterangan lahir")
	ErrBayiMati       = errors.New("keterangan lahir dan SHK hanya untuk bayi lahir hidup")
	ErrSHKWaktu       = errors.New("isi waktu pengambilan sampel SHK setelah waktu lahir")
	ErrSHKBelum       = errors.New("catat dulu bukti pengambilan sampel SHK sebelum mengisi data sampel dan hasil")
	ErrSHKUrutan      = errors.New("urutan waktu SHK tidak masuk akal: ambil, kirim, terima, periksa, lalu hasil keluar")
	ErrKosong         = errors.New("isi paling sedikit satu nilai")
)

// angkaOpsional membaca bilangan bulat dalam rentang; kosong menghasilkan nil.
func angkaOpsional(v string, lo, hi int) (*int, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		return nil, false
	}
	return &n, true
}

func suhuOpsional(v string) (*int, bool) {
	if strings.TrimSpace(v) == "" {
		return nil, true
	}
	n, ok := rajal.Persepuluhan(v)
	if !ok || n < 300 || n > 450 {
		return nil, false
	}
	return &n, true
}

// waktuIsian membaca isian datetime-local sebagai WIB; kosong menghasilkan waktu sekarang.
func waktuIsian(v string, now time.Time) (time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return now, nil
	}
	t, err := time.ParseInLocation(FormatWaktu, v, loket.WIB)
	if err != nil {
		return time.Time{}, ErrWaktu
	}
	if t.After(now.Add(5 * time.Minute)) {
		return time.Time{}, ErrWaktu
	}
	return t, nil
}

func (s *Store) editPersalinan(ctx context.Context, id, unit string, oleh audit.Pelaku, aksi string, fn func(r *Rawat, p *Persalinan, now time.Time) error) error {
	return s.edit(ctx, id, unit, oleh, aksi, func(r *Rawat, now time.Time) error {
		if !r.Kebidanan {
			return ErrBukanKebidanan
		}
		if r.Persalinan == nil {
			r.Persalinan = &Persalinan{}
		}
		if r.Persalinan.Isian == nil {
			r.Persalinan.Isian = map[string]string{}
		}
		return fn(r, r.Persalinan, now)
	})
}

// SimpanCatatan menyimpan isian catatan persalinan.
func (s *Store) SimpanCatatan(ctx context.Context, id, unit string, form map[string][]string, oleh audit.Pelaku) error {
	isi, err := saringIsian(s.M.Catatan, form)
	if err != nil {
		return err
	}
	return s.editPersalinan(ctx, id, unit, oleh, "UPDATE persalinan catatan", func(_ *Rawat, p *Persalinan, _ time.Time) error {
		for k, v := range isi {
			if v == "" {
				delete(p.Isian, k)
			} else {
				p.Isian[k] = v
			}
		}
		return nil
	})
}

// IsianPartograf adalah nilai formulir satu titik partograf.
type IsianPartograf struct {
	Waktu, DJJ, Ketuban, Molase, Pembukaan, Penurunan, Kontraksi, Durasi, Oksitosin, Obat string
	Nadi, Sistolik, Diastolik, Suhu, Protein, Aseton, Volume                              string
}

// TambahPartograf mencatat satu pemeriksaan partograf.
func (s *Store) TambahPartograf(ctx context.Context, id, unit string, in IsianPartograf, nama string, oleh audit.Pelaku) error {
	t := TitikPartograf{Ketuban: in.Ketuban, Molase: in.Molase, Durasi: in.Durasi, Oksitosin: potong(in.Oksitosin, maksBaris),
		Obat: potong(in.Obat, maksBaris), Protein: potong(in.Protein, 20), Aseton: potong(in.Aseton, 20), Oleh: nama}
	var ok [9]bool
	t.DJJ, ok[0] = angkaOpsional(in.DJJ, 50, 250)
	t.Pembukaan, ok[1] = angkaOpsional(in.Pembukaan, 0, 10)
	t.Penurunan, ok[2] = angkaOpsional(in.Penurunan, 0, 5)
	t.Kontraksi, ok[3] = angkaOpsional(in.Kontraksi, 0, 5)
	t.Nadi, ok[4] = angkaOpsional(in.Nadi, 30, 250)
	t.Sistolik, ok[5] = angkaOpsional(in.Sistolik, 40, 300)
	t.Diastolik, ok[6] = angkaOpsional(in.Diastolik, 20, 200)
	t.Suhu, ok[7] = suhuOpsional(in.Suhu)
	t.Volume, ok[8] = angkaOpsional(in.Volume, 0, 5000)
	for _, x := range ok {
		if !x {
			return ErrTTV
		}
	}
	for _, p := range []struct{ kel, v string }{{"ketuban", t.Ketuban}, {"molase", t.Molase}, {"durasi_kontraksi", t.Durasi}} {
		if _, ok := s.M.OpsiPoned(p.kel, p.v); p.v != "" && !ok {
			return ErrPilihan
		}
	}
	if t.DJJ == nil && t.Pembukaan == nil && t.Penurunan == nil && t.Kontraksi == nil && t.Nadi == nil && t.Sistolik == nil && t.Suhu == nil &&
		t.Ketuban == "" && t.Molase == "" && t.Oksitosin == "" && t.Obat == "" && t.Volume == nil && t.Protein == "" && t.Aseton == "" {
		return ErrKosong
	}
	return s.editPersalinan(ctx, id, unit, oleh, "CREATE persalinan partograf", func(_ *Rawat, p *Persalinan, now time.Time) error {
		w, err := waktuIsian(in.Waktu, now)
		if err != nil {
			return err
		}
		t.Waktu = w.Truncate(time.Minute)
		i := len(p.Partograf)
		for i > 0 && p.Partograf[i-1].Waktu.After(t.Waktu) {
			i--
		}
		p.Partograf = append(p.Partograf[:i], append([]TitikPartograf{t}, p.Partograf[i:]...)...)
		return nil
	})
}

// IsianKalaIV adalah nilai formulir satu baris pemantauan kala IV.
type IsianKalaIV struct {
	JamKe, Waktu, Sistolik, Diastolik, Nadi, Suhu, TFU, Kontraksi, KandungKemih, Perdarahan string
}

// TambahKalaIV mencatat satu baris pemantauan kala IV.
func (s *Store) TambahKalaIV(ctx context.Context, id, unit string, in IsianKalaIV, nama string, oleh audit.Pelaku) error {
	b := BarisKalaIV{TFU: potong(in.TFU, maksBaris), Kontraksi: in.Kontraksi, KandungKemih: in.KandungKemih, Oleh: nama}
	jam, okJam := angkaOpsional(in.JamKe, 1, 2)
	var ok [5]bool
	b.Sistolik, ok[0] = angkaOpsional(in.Sistolik, 40, 300)
	b.Diastolik, ok[1] = angkaOpsional(in.Diastolik, 20, 200)
	b.Nadi, ok[2] = angkaOpsional(in.Nadi, 30, 250)
	b.Suhu, ok[3] = suhuOpsional(in.Suhu)
	b.Perdarahan, ok[4] = angkaOpsional(in.Perdarahan, 0, 5000)
	if !okJam || jam == nil {
		return ErrWajib
	}
	for _, x := range ok {
		if !x {
			return ErrTTV
		}
	}
	b.JamKe = *jam
	for _, p := range []struct{ kel, v string }{{"kontraksi_uterus", b.Kontraksi}, {"kandung_kemih", b.KandungKemih}} {
		if _, ok := s.M.OpsiPoned(p.kel, p.v); p.v != "" && !ok {
			return ErrPilihan
		}
	}
	return s.editPersalinan(ctx, id, unit, oleh, "CREATE persalinan kala IV", func(_ *Rawat, p *Persalinan, now time.Time) error {
		w, err := waktuIsian(in.Waktu, now)
		if err != nil {
			return err
		}
		b.Waktu = w.Truncate(time.Minute)
		p.KalaIV = append(p.KalaIV, b)
		return nil
	})
}

// IsianBayi adalah data lahir satu bayi.
type IsianBayi struct {
	Lahir, JK, Jenis, AnakKe, Gestasi, BB, PB, LK, Keadaan string
}

func (s *Store) uraiBayi(in IsianBayi, now time.Time) (Bayi, error) {
	b := Bayi{JK: in.JK, Jenis: in.Jenis, Keadaan: in.Keadaan}
	if (b.JK != "L" && b.JK != "P") || strings.TrimSpace(in.Lahir) == "" {
		return Bayi{}, ErrBayi
	}
	if _, ok := s.M.OpsiPoned("jenis_kelahiran", b.Jenis); !ok {
		return Bayi{}, ErrBayi
	}
	if _, ok := s.M.OpsiPoned("keadaan_bayi", b.Keadaan); !ok {
		return Bayi{}, ErrBayi
	}
	lahir, err := waktuIsian(in.Lahir, now)
	if err != nil {
		return Bayi{}, err
	}
	b.Lahir = lahir.Truncate(time.Minute)
	bb, ok1 := angkaOpsional(in.BB, 200, 7000)
	pb, ok2 := angkaOpsional(in.PB, 20, 70)
	lk, ok3 := angkaOpsional(in.LK, 15, 50)
	anak, ok4 := angkaOpsional(in.AnakKe, 1, 30)
	ges, ok5 := angkaOpsional(in.Gestasi, 20, 45)
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || bb == nil {
		return Bayi{}, ErrBayi
	}
	b.BB = *bb
	for _, p := range []struct {
		src *int
		dst *int
	}{{pb, &b.PB}, {lk, &b.LK}, {anak, &b.AnakKe}, {ges, &b.Gestasi}} {
		if p.src != nil {
			*p.dst = *p.src
		}
	}
	return b, nil
}

// TambahBayi mencatat kelahiran satu bayi. Bayi lahir hidup didaftarkan sebagai pasien baru (nama "By. Ny. <ibu>")
// agar pelayanan neonatal dan imunisasi berikutnya tercatat; NIK menyusul dari Disdukcapil.
func (s *Store) TambahBayi(ctx context.Context, id, unit string, in IsianBayi, nama string, oleh audit.Pelaku) error {
	return s.editPersalinan(ctx, id, unit, oleh, "CREATE persalinan bayi lahir", func(r *Rawat, p *Persalinan, now time.Time) error {
		b, err := s.uraiBayi(in, now)
		if err != nil {
			return err
		}
		if b.Lahir.Before(r.Masuk.Add(-48 * time.Hour)) {
			return ErrWaktu
		}
		b.Urut, b.Oleh, b.Isian, b.Apgar = len(p.Bayi)+1, nama, map[string]string{}, map[string]Penilaian{}
		if b.Hidup() {
			ibu, ok := s.Lk.PasienByID(r.PasienID)
			if !ok {
				return ErrPasienTakAda
			}
			lahir := b.Lahir.In(loket.WIB)
			np, err := s.Lk.TambahPasien(loket.Pasien{Nama: "By. Ny. " + ibu.Nama, JK: b.JK, TempatLahir: s.Lk.UnitByID(unit).Nama,
				TglLahir: time.Date(lahir.Year(), lahir.Month(), lahir.Day(), 0, 0, 0, 0, time.UTC), Alamat: ibu.Alamat, Desa: ibu.Desa,
				Telepon: ibu.Telepon, WAOptIn: ibu.WAOptIn, StatusBPJS: "-", Verifikasi: "Bayi baru lahir; NIK menyusul (Data Kelahiran SATUSEHAT–SIAK)"}, oleh)
			if err != nil {
				return fmt.Errorf("daftarkan bayi sebagai pasien: %w", err)
			}
			b.PasienID = np.ID
		}
		p.Bayi = append(p.Bayi, b)
		return nil
	})
}

func bayiKe(p *Persalinan, idx int) (*Bayi, error) {
	if idx < 0 || idx >= len(p.Bayi) {
		return nil, ErrIndeks
	}
	return &p.Bayi[idx], nil
}

// bagianSKL adalah bagian isian bayi yang terkunci setelah Keterangan Lahir terbit.
const bagianSKL = "skl"

// SimpanBayi menyimpan isian bayi baru lahir (perawatan esensial, data Keterangan Lahir).
func (s *Store) SimpanBayi(ctx context.Context, id, unit string, idx int, form map[string][]string, oleh audit.Pelaku) error {
	isi, err := saringIsian(s.M.BayiIsian, form)
	if err != nil {
		return err
	}
	kunci := map[string]bool{}
	for _, b := range s.M.BayiIsian {
		if b.Kode == bagianSKL {
			for _, f := range b.Field {
				kunci[f.Kode] = true
			}
		}
	}
	return s.editPersalinan(ctx, id, unit, oleh, "UPDATE persalinan bayi "+strconv.Itoa(idx+1), func(_ *Rawat, p *Persalinan, _ time.Time) error {
		b, err := bayiKe(p, idx)
		if err != nil {
			return err
		}
		if b.Isian == nil {
			b.Isian = map[string]string{}
		}
		for k, v := range isi {
			if b.SKL != nil && kunci[k] && b.Isian[k] != v {
				return ErrSKLTerbit
			}
			if v == "" {
				delete(b.Isian, k)
			} else {
				b.Isian[k] = v
			}
		}
		return nil
	})
}

// NilaiApgar mencatat skor APGAR bayi pada menit 1, 5, atau 10.
func (s *Store) NilaiApgar(ctx context.Context, id, unit string, idx int, menit string, jawaban map[string]int, oleh audit.Pelaku) error {
	if !punya(MenitApgar, menit) {
		return ErrPilihan
	}
	pn, err := s.M.Skala.Nilai(InstrApgar, jawaban)
	if err != nil {
		return err
	}
	return s.editPersalinan(ctx, id, unit, oleh, "CREATE persalinan APGAR menit "+menit, func(_ *Rawat, p *Persalinan, _ time.Time) error {
		b, err := bayiKe(p, idx)
		if err != nil {
			return err
		}
		if b.Apgar == nil {
			b.Apgar = map[string]Penilaian{}
		}
		b.Apgar[menit] = pn
		return nil
	})
}

// NomorSKL menyusun nomor Keterangan Lahir yang unik: kode Puskesmas, nomor rawat inap, urut bayi, tahun.
func NomorSKL(kodeUnit string, r Rawat, b Bayi) string {
	return fmt.Sprintf("SKL/%s/%04d-%d/%d", kodeUnit, r.Nomor, b.Urut, b.Lahir.In(loket.WIB).Year())
}

// sklIsian adalah isian bayi yang tercetak pada Keterangan Lahir dan terkunci setelah terbit.
var sklIsian = []string{"nama_bayi", "nama_ayah", "nik_ayah", "pekerjaan", "saksi1", "saksi2"}

// sidikSKL menghitung sidik SHA-256 isi Keterangan Lahir (hanya data yang tercetak; perubahan SHK atau perawatan
// esensial sesudahnya tidak membatalkan tanda tangan).
func sidikSKL(no string, b Bayi) string {
	isi := map[string]string{}
	for _, k := range sklIsian {
		isi[k] = b.Isian[k]
	}
	return sidik(struct {
		No              string
		Lahir           string
		JK, Jenis       string
		AnakKe, Gestasi int
		BB, PB, LK      int
		Isian           map[string]string
	}{no, b.Lahir.UTC().Format(time.RFC3339), b.JK, b.Jenis, b.AnakKe, b.Gestasi, b.BB, b.PB, b.LK, isi})
}

// TerbitkanSKL menerbitkan Keterangan Lahir dengan tanda tangan penolong; data lahir terkunci sesudahnya.
func (s *Store) TerbitkanSKL(ctx context.Context, id, unit string, idx int, ttd *TTD, oleh audit.Pelaku) error {
	kode := s.Lk.UnitByID(unit).Kode
	return s.editPersalinan(ctx, id, unit, oleh, "PRINT_CERT Keterangan Lahir bayi "+strconv.Itoa(idx+1), func(r *Rawat, p *Persalinan, now time.Time) error {
		b, err := bayiKe(p, idx)
		if err != nil {
			return err
		}
		if !b.Hidup() {
			return ErrBayiMati
		}
		if b.SKL != nil {
			return ErrSKLTerbit
		}
		if b.BB == 0 || b.PB == 0 || strings.TrimSpace(b.Isian["nama_ayah"]) == "" {
			return ErrSKLData
		}
		k := &SKL{No: NomorSKL(kode, *r, *b), Terbit: now}
		if ttd != nil {
			t := *ttd
			t.Waktu = now
			t.Sidik = sidikSKL(k.No, *b)
			k.TTD = &t
		}
		b.SKL = k
		return nil
	})
}

// IsianSHK adalah nilai formulir pengambilan sampel SHK.
type IsianSHK struct {
	Diambil, Lokasi, Urutan, NoSpesimen, Lab, Status, Hasil string
	Pendukung                                               map[string]string
}

// PendukungSHK adalah informasi pendukung rujukan spesimen SHK (Postman SHK 02A); jawaban Ya/Tidak.
var PendukungSHK = []struct{ Kode, Label string }{
	{"transfusi", "Riwayat transfusi darah"}, {"kelainan", "Riwayat kelainan bawaan"}, {"mongoloid", "Wajah mongoloid"},
	{"sakit", "Bayi sakit"}, {"minum_obat", "Bayi minum obat"}, {"ibu_antitiroid", "Ibu konsumsi obat anti tiroid"},
}

// urutanWaktuSHK memeriksa waktu SHK yang terisi tidak mundur menurut urutan alur: diambil, dikirim, diterima lab,
// diperiksa, hasil keluar, hasil konfirmasi. Isian yang kosong dilewati.
func urutanWaktuSHK(diambil time.Time, isi map[string]string) bool {
	akhir := diambil
	for _, k := range []string{"tgl_kirim", "tgl_terima", "tsh_tgl_periksa", "tsh_tgl_hasil", "konf_tgl_hasil"} {
		v := isi[k]
		if v == "" {
			continue
		}
		t, err := time.ParseInLocation(FormatWaktu, v, loket.WIB)
		if err != nil || t.Before(akhir) {
			return false
		}
		akhir = t
	}
	return true
}

// SimpanSHKIsian menyimpan data sampel dan hasil SHK satu bayi (isian dari data/poned/shk-isian.csv). Bukti pengambilan sampel
// harus sudah dicatat. Aplikasi mencatat hasil dan interpretasi dari laboratorium; ambang nilai rujukan tidak ditetapkan di sini.
func (s *Store) SimpanSHKIsian(ctx context.Context, id, unit string, idx int, form map[string][]string, nama string, oleh audit.Pelaku) error {
	isi, err := saringIsian(s.M.SHKIsian, form)
	if err != nil {
		return err
	}
	return s.editPersalinan(ctx, id, unit, oleh, "UPDATE persalinan SHK hasil bayi "+strconv.Itoa(idx+1), func(_ *Rawat, p *Persalinan, now time.Time) error {
		b, err := bayiKe(p, idx)
		if err != nil {
			return err
		}
		if b.SHK == nil {
			return ErrSHKBelum
		}
		baru := map[string]string{}
		for k, v := range b.SHK.Isian {
			baru[k] = v
		}
		for k, v := range isi {
			if v == "" {
				delete(baru, k)
			} else {
				baru[k] = v
			}
		}
		if !urutanWaktuSHK(b.SHK.Diambil, baru) {
			return ErrSHKUrutan
		}
		b.SHK.Isian, b.SHK.Diubah, b.SHK.Oleh = baru, now, nama
		return nil
	})
}

// SimpanSHK mencatat atau memperbarui pengambilan sampel SHK satu bayi.
func (s *Store) SimpanSHK(ctx context.Context, id, unit string, idx int, in IsianSHK, nama string, oleh audit.Pelaku) error {
	if _, ok := s.M.OpsiPoned("shk_status", in.Status); !ok {
		return ErrPilihan
	}
	urut, ok := angkaOpsional(in.Urutan, 1, 9)
	if !ok {
		return ErrAngka
	}
	pend := map[string]string{}
	for _, p := range PendukungSHK {
		v := in.Pendukung[p.Kode]
		if v != "" && v != "Ya" && v != "Tidak" {
			return ErrPilihan
		}
		if v != "" {
			pend[p.Kode] = v
		}
	}
	return s.editPersalinan(ctx, id, unit, oleh, "UPDATE persalinan SHK bayi "+strconv.Itoa(idx+1), func(_ *Rawat, p *Persalinan, now time.Time) error {
		b, err := bayiKe(p, idx)
		if err != nil {
			return err
		}
		if !b.Hidup() {
			return ErrBayiMati
		}
		diambil, err := waktuIsian(in.Diambil, now)
		if err != nil || diambil.Before(b.Lahir) {
			return ErrSHKWaktu
		}
		x := SHK{Diambil: diambil.Truncate(time.Minute), Lokasi: potong(in.Lokasi, maksBaris), Pendukung: pend, Urutan: 1,
			NoSpesimen: potong(in.NoSpesimen, 60), Lab: potong(in.Lab, maksBaris), Status: in.Status, Hasil: potong(in.Hasil, maksBaris), Oleh: nama, Diubah: now}
		if b.SHK != nil {
			x.Isian = b.SHK.Isian // data sampel dan hasil tidak hilang saat bukti pengambilan diperbarui
		}
		if urut != nil {
			x.Urutan = *urut
		}
		if x.Lokasi == "" {
			x.Lokasi = "Tumit"
		}
		x.UmurJam = int(x.Diambil.Sub(b.Lahir).Hours())
		b.SHK = &x
		return nil
	})
}

// IsianNifas adalah nilai formulir satu kunjungan nifas.
type IsianNifas struct {
	Waktu, Ke, Sistolik, Diastolik, Nadi, Suhu, RR, Perdarahan, Lokhia, Catatan string
	Layanan                                                                     []string
}

// TambahNifas mencatat satu kunjungan nifas.
func (s *Store) TambahNifas(ctx context.Context, id, unit string, in IsianNifas, nama string, oleh audit.Pelaku) error {
	k := KunjunganNifas{Ke: in.Ke, Lokhia: in.Lokhia, Catatan: potong(in.Catatan, maksTeks), Oleh: nama}
	if _, ok := s.M.OpsiPoned("kunjungan_nifas", k.Ke); !ok {
		return ErrPilihan
	}
	if _, ok := s.M.OpsiPoned("lokhia", k.Lokhia); k.Lokhia != "" && !ok {
		return ErrPilihan
	}
	for _, l := range in.Layanan {
		ada := false
		for _, o := range s.M.Nifas {
			ada = ada || o.Kode == l
		}
		if !ada {
			return ErrPilihan
		}
		k.Layanan = append(k.Layanan, l)
	}
	var ok [6]bool
	k.Sistolik, ok[0] = angkaOpsional(in.Sistolik, 40, 300)
	k.Diastolik, ok[1] = angkaOpsional(in.Diastolik, 20, 200)
	k.Nadi, ok[2] = angkaOpsional(in.Nadi, 30, 250)
	k.Suhu, ok[3] = suhuOpsional(in.Suhu)
	k.RR, ok[4] = angkaOpsional(in.RR, 5, 80)
	k.Perdarahan, ok[5] = angkaOpsional(in.Perdarahan, 0, 5000)
	for _, x := range ok {
		if !x {
			return ErrTTV
		}
	}
	return s.editPersalinan(ctx, id, unit, oleh, "CREATE persalinan kunjungan nifas "+k.Ke, func(_ *Rawat, p *Persalinan, now time.Time) error {
		w, err := waktuIsian(in.Waktu, now)
		if err != nil {
			return err
		}
		k.Waktu = w.Truncate(time.Minute)
		p.Nifas = append(p.Nifas, k)
		return nil
	})
}

var namaHari = [...]string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}

// Hari mengembalikan nama hari lahir (WIB) untuk Keterangan Lahir.
func (b Bayi) Hari() string { return namaHari[b.Lahir.In(loket.WIB).Weekday()] }

// JKLabel mengembalikan teks jenis kelamin bayi.
func (b Bayi) JKLabel() string {
	if b.JK == "L" {
		return "Laki-laki"
	}
	return "Perempuan"
}

// SidikSKL menghitung sidik isi Keterangan Lahir (untuk dokumen PDF dan verifikasi QR).
func SidikSKL(no string, b Bayi) string { return sidikSKL(no, b) }
