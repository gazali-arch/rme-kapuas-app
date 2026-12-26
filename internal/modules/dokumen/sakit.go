package dokumen

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// Surat Keterangan Sakit/Istirahat. Diterbitkan dokter (atau dokter gigi) dari pemeriksaan rawat jalan yang sudah selesai
// dan ditandatangani. Lama istirahat dan tanggal mulai diisi dokter saat terbit, lalu tersimpan permanen (append-only).
// Diagnosis TIDAK dicantumkan secara bawaan; hanya bila pasien meminta (centang eksplisit) dan tidak sensitif.

// JenisSuratSakit adalah kode jenis dokumen Surat Keterangan Sakit pada kode verifikasi. Bukan "SKS": kode itu milik
// Surat Keterangan Sehat.
const JenisSuratSakit = "SKI"

// VersiTemplatSakit adalah versi template templates/typst/surat_sakit.typ.
const VersiTemplatSakit = "surat_sakit 2026.1"

// Batas isian formulir surat sakit (butir keputusan Zali di docs/catatan-cetak-dokumen.md).
const (
	MaksHariSakit          = 14 // lama istirahat paling lama dalam satu surat
	MaksMulaiSetelahDaftar = 7  // tanggal mulai paling lambat 7 hari setelah tanggal kunjungan
)

// PeranPenerbitSakit adalah peran aktif yang boleh menerbitkan surat sakit. Sama dengan rajal.PeranPerujuk (dokter dan
// dokter gigi); perawat dan bidan tidak berwenang menyatakan sakit/istirahat.
var PeranPenerbitSakit = map[string]bool{"dokter": true, "dokter_gigi": true}

// SuratSakit adalah catatan penerbitan surat. Tidak memuat isi klinis.
type SuratSakit struct {
	Nomor       string
	Unit        string
	Tahun       int
	Urut        int
	VID         string
	PasienID    string
	Kunjungan   time.Time // waktu daftar kunjungan (salinan untuk filter tanggal di database)
	LamaHari    int
	Mulai       time.Time // tanggal saja (00.00 UTC)
	CantumDx    bool
	DokterID    string
	DokterNama  string
	DokterPeran string
	Terbit      time.Time
	Sidik       string
}

// SidikSuratSakit menghitung SHA-256 atas semua isian yang menentukan isi surat. Terbit dibulatkan ke mikrodetik (presisi
// kolom timestamptz) agar sidik sama setelah dimuat dari database.
func SidikSuratSakit(s SuratSakit) string {
	j, err := json.Marshal(struct {
		Nomor, Unit, VID, PasienID, Mulai, DokterID, DokterNama, DokterPeran, Terbit string
		Lama                                                                         int
		CantumDx                                                                     bool
	}{s.Nomor, s.Unit, s.VID, s.PasienID, s.Mulai.UTC().Format("2006-01-02"), s.DokterID, s.DokterNama, s.DokterPeran,
		s.Terbit.UTC().Format("2006-01-02T15:04:05.000000Z"), s.LamaHari, s.CantumDx})
	if err != nil {
		return ""
	}
	h := sha256.Sum256(j)
	return hex.EncodeToString(h[:])
}

// Sah menyatakan sidik tersimpan masih cocok dengan isian surat.
func (s SuratSakit) Sah() bool { return s.Sidik != "" && s.Sidik == SidikSuratSakit(s) }

// Sampai adalah tanggal terakhir istirahat (mulai ditambah lama dikurangi satu hari).
func (s SuratSakit) Sampai() time.Time { return s.Mulai.AddDate(0, 0, s.LamaHari-1) }

// tglPanjangUTC memformat tanggal kalender (00.00 UTC) tanpa bergeser zona waktu.
func tglPanjangUTC(t time.Time) string {
	t = t.UTC()
	return fmt.Sprintf("%d %s %d", t.Day(), namaBulan[t.Month()], t.Year())
}

// PenyimpanSuratSakit menyimpan surat sakit permanen. Penulisan dilakukan lebih dulu; memori berubah bila berhasil.
type PenyimpanSuratSakit interface {
	TambahSuratSakit(ctx context.Context, s SuratSakit) error
	MuatSuratSakit(ctx context.Context) ([]SuratSakit, error)
}

// SuratSakitStore menyimpan surat sakit dan membagikan nomor berurutan per Puskesmas per tahun.
type SuratSakitStore struct {
	Now func() time.Time

	mu     sync.Mutex
	perVID map[string]SuratSakit
	urut   map[string]int // "unit|tahun" -> nomor urut terakhir
	simpan PenyimpanSuratSakit
}

// NewSuratSakitStore membuat Store kosong.
func NewSuratSakitStore(now func() time.Time) *SuratSakitStore {
	return &SuratSakitStore{Now: now, perVID: map[string]SuratSakit{}, urut: map[string]int{}}
}

// PakaiPenyimpan memuat surat tersimpan lalu memasang penyimpan. Galat memuat dikembalikan agar server tidak start dengan
// penomoran yang bisa mengulang nomor lama.
func (s *SuratSakitStore) PakaiPenyimpan(ctx context.Context, p PenyimpanSuratSakit) error {
	daftar, err := p.MuatSuratSakit(ctx)
	if err != nil {
		return fmt.Errorf("muat surat sakit: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range daftar {
		s.perVID[x.VID] = x
		k := kunciUrut(x.Unit, x.Tahun)
		s.urut[k] = max(s.urut[k], x.Urut)
	}
	s.simpan = p
	return nil
}

func kunciUrut(unit string, tahun int) string { return unit + "|" + strconv.Itoa(tahun) }

// Get mengembalikan surat sakit satu kunjungan.
func (s *SuratSakitStore) Get(vid string) (SuratSakit, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	x, ok := s.perVID[vid]
	return x, ok
}

// Semua mengembalikan salinan seluruh surat, berurutan nomor (untuk pencarian kode verifikasi).
func (s *SuratSakitStore) Semua() []SuratSakit {
	s.mu.Lock()
	out := make([]SuratSakit, 0, len(s.perVID))
	for _, x := range s.perVID {
		out = append(out, x)
	}
	s.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Nomor < out[j].Nomor })
	return out
}

// NomorSuratSakit menyusun nomor: SKI/kode Puskesmas/urut 4 digit/tahun.
func NomorSuratSakit(u loket.Unit, urut, tahun int) string {
	kode := u.Kode
	if kode == "" {
		kode = u.ID
	}
	return fmt.Sprintf("%s/%s/%04d/%d", JenisSuratSakit, kode, urut, tahun)
}

// Dokter adalah penerbit surat (dari sesi).
type Dokter struct{ ID, Nama, Peran string }

// FormSakit adalah isian formulir terbit yang sudah divalidasi.
type FormSakit struct {
	Lama     int
	Mulai    time.Time
	CantumDx bool
}

// ErrSakitSyarat dibungkus galat validasi isian surat sakit yang aman ditampilkan ke pengguna.
var ErrSakitSyarat = errors.New("isian surat sakit tidak memenuhi syarat")

// ParseFormSakit memvalidasi isian: lama 1..MaksHariSakit, tanggal mulai (YYYY-MM-DD) dari tanggal kunjungan sampai
// MaksMulaiSetelahDaftar hari sesudahnya. cantum "1" berarti pasien meminta diagnosis dicantumkan.
func ParseFormSakit(lama, mulai, cantum string, daftar time.Time) (FormSakit, error) {
	n, err := strconv.Atoi(strings.TrimSpace(lama))
	if err != nil || n < 1 || n > MaksHariSakit {
		return FormSakit{}, fmt.Errorf("%w: lama istirahat 1 sampai %d hari", ErrSakitSyarat, MaksHariSakit)
	}
	m, err := time.Parse("2006-01-02", strings.TrimSpace(mulai))
	if err != nil {
		return FormSakit{}, fmt.Errorf("%w: tanggal mulai tidak valid", ErrSakitSyarat)
	}
	d := daftar.In(loket.WIB)
	hariDaftar := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
	if m.Before(hariDaftar) || m.After(hariDaftar.AddDate(0, 0, MaksMulaiSetelahDaftar)) {
		return FormSakit{}, fmt.Errorf("%w: tanggal mulai dari tanggal kunjungan sampai %d hari sesudahnya", ErrSakitSyarat, MaksMulaiSetelahDaftar)
	}
	return FormSakit{Lama: n, Mulai: m, CantumDx: cantum == "1"}, nil
}

// DxSensitifSurat menyatakan kunjungan memuat diagnosis atau data sensitif (HIV, TB, jiwa berat) sehingga diagnosis tidak
// boleh dicantumkan pada surat sakit. Lebih ketat daripada penyamaran per pengunduh: surat dibawa pasien ke pihak lain.
func DxSensitifSurat(b loket.Baris, e rajal.Encounter) bool {
	return b.Poli.Sensitif || rajal.KunjunganHIV(e) || laporan.DxSensitif(e.Dx)
}

// AlasanTanpaSurat menjelaskan mengapa pemeriksaan belum dapat dibuatkan dokumen resmi; kosong bila dapat. Dipakai resume
// dan surat sakit: pemeriksaan selesai, ditandatangani, tanda tangan sah, dan bukan kunjungan Sehat atau CKG (formulirnya
// berbeda dan tidak memuat keluhan sakit).
func AlasanTanpaSurat(b loket.Baris, e rajal.Encounter) string {
	switch {
	case rajal.ModeCKG(b.K) || rajal.ModeSehat(b.K):
		return "Dokumen ini diterbitkan dari kunjungan berobat (sakit), bukan kunjungan Sehat atau CKG."
	case !e.Selesai || e.TTD == nil:
		return "Pemeriksaan belum selesai dan ditandatangani."
	case !rajal.TTDSah(e):
		return "Tanda tangan pemeriksaan tidak sah (isi berubah setelah ditandatangani)."
	}
	return ""
}

// Terbitkan menerbitkan surat sakit untuk kunjungan b. Satu surat per kunjungan: pemanggilan ulang (klik ganda, kiriman
// ulang) mengembalikan surat yang sudah terbit tanpa nomor baru (baru=false). Nomor dibagikan di bawah kunci yang sama
// dengan penyimpanan, sehingga dua dokter yang menerbitkan bersamaan tidak pernah mendapat nomor sama. Bila penulisan
// database gagal, nomor tidak terpakai.
func (s *SuratSakitStore) Terbitkan(ctx context.Context, u loket.Unit, b loket.Baris, f FormSakit, d Dokter) (SuratSakit, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x, ok := s.perVID[b.K.ID]; ok {
		return x, false, nil
	}
	now := s.Now().In(loket.WIB).Truncate(time.Microsecond)
	tahun := now.Year()
	k := kunciUrut(u.ID, tahun)
	x := SuratSakit{Unit: u.ID, Tahun: tahun, Urut: s.urut[k] + 1, VID: b.K.ID, PasienID: b.P.ID, Kunjungan: b.K.Daftar,
		LamaHari: f.Lama, Mulai: f.Mulai, CantumDx: f.CantumDx, DokterID: d.ID, DokterNama: d.Nama, DokterPeran: d.Peran, Terbit: now}
	x.Nomor = NomorSuratSakit(u, x.Urut, tahun)
	x.Sidik = SidikSuratSakit(x)
	if s.simpan != nil {
		if err := s.simpan.TambahSuratSakit(ctx, x); err != nil {
			return SuratSakit{}, false, fmt.Errorf("simpan surat sakit: %w", err)
		}
	}
	s.perVID[x.VID] = x
	s.urut[k] = x.Urut
	return x, true, nil
}

// DataSuratSakit adalah isi data.json template surat_sakit.typ.
type DataSuratSakit struct {
	Versi   string `json:"versi"`
	Dicetak string `json:"dicetak"`
	KopSurat
	Unit           DataUnit   `json:"unit"`
	No             string     `json:"no"`
	Pasien         DataPasien `json:"pasien"`
	TTL            string     `json:"ttl"`
	Alamat         string     `json:"alamat"`
	Tanggal        string     `json:"tanggal"`
	Lama           string     `json:"lama"`
	Mulai          string     `json:"mulai"`
	Sampai         string     `json:"sampai"`
	Diagnosa       []string   `json:"diagnosa"`
	Dokter         string     `json:"dokter"`
	Ditandatangani string     `json:"ditandatangani"`
	Sidik          string     `json:"sidik"`
	VerifikasiURL  string     `json:"verifikasi_url"`
	PIN            string     `json:"pin"`
}

// DataSakit menyusun isi surat sakit. Diagnosis tercetak hanya bila surat diterbitkan dengan centang dan kunjungan tidak
// sensitif (diperiksa ulang di sini sebagai lapis kedua); selain itu daftar diagnosis kosong dan templat tidak
// menampilkan bagian diagnosis.
func DataSakit(u loket.Unit, b loket.Baris, e rajal.Encounter, sk SuratSakit, now time.Time) DataSuratSakit {
	d := DataSuratSakit{
		Versi: VersiTemplatSakit, Dicetak: tglPanjang(now) + " " + now.In(loket.WIB).Format("15.04"),
		KopSurat: KopBawaan(u), Unit: DataUnit{Nama: u.Nama, Alamat: atauStrip(u.Alamat), Kode: atauStrip(u.Kode)}, No: sk.Nomor,
		Pasien:  DataPasien{Nama: b.P.Nama, NoRM: b.P.NoRM, NIK: atauStrip(b.P.NIKMask()), JK: b.P.JKLabel(), Umur: b.P.Umur(b.K.Daftar)},
		Alamat:  atauStrip(b.P.Alamat),
		Tanggal: tglPanjang(b.K.Daftar), Lama: strconv.Itoa(sk.LamaHari), Mulai: tglPanjangUTC(sk.Mulai), Sampai: tglPanjangUTC(sk.Sampai()),
		Dokter: sk.DokterNama, Sidik: SidikPendek(sk.Sidik), Diagnosa: []string{}, // [] bukan null: template memanggil .len()
		Ditandatangani: tglPanjang(sk.Terbit) + " " + sk.Terbit.In(loket.WIB).Format("15.04") + " WIB",
	}
	if b.P.Desa != "" {
		d.Alamat += ", Desa/Kel. " + b.P.Desa
	}
	d.TTL = atauStrip(b.P.TempatLahir)
	if !b.P.TglLahir.IsZero() {
		d.TTL += ", " + tglPanjang(b.P.TglLahir)
	}
	if sk.CantumDx && !DxSensitifSurat(b, e) {
		for _, x := range e.Dx {
			d.Diagnosa = append(d.Diagnosa, strings.TrimSpace(x.Kode+" "+x.Display))
		}
	}
	return d
}

type temuanSakit struct {
	B  loket.Baris
	E  rajal.Encounter
	U  loket.Unit
	SK SuratSakit
}

func (p *Pemeriksa) cariSakit(kode string) (temuanSakit, bool) {
	if p.Rj == nil || p.Sakit == nil || len(kode) != 22 {
		return temuanSakit{}, false
	}
	for _, sk := range p.Sakit.Semua() {
		if !p.Pen.Cocok(JenisSuratSakit, sk.Nomor, kode) {
			continue
		}
		b, ok := p.Lk.KunjunganByID(sk.VID)
		if !ok {
			return temuanSakit{}, false
		}
		return temuanSakit{B: b, E: p.Rj.Get(sk.VID), U: p.Lk.UnitByID(sk.Unit), SK: sk}, true
	}
	return temuanSakit{}, false
}

func infoSakit(t temuanSakit, kode string) Info {
	return Info{Kode: kode, Jenis: "Surat Keterangan Sakit", Nomor: t.SK.Nomor, Faskes: t.U.Nama, NamaSamar: Samarkan(t.B.P.Nama),
		Ditandatangani: true, Penandatangan: t.SK.DokterNama, Peran: t.SK.DokterPeran, Waktu: t.SK.Terbit, SidikSah: t.SK.Sah()}
}

// rincianSakit: isi yang dibuka dengan PIN. Tidak pernah memuat diagnosis, juga bila surat mencantumkannya.
func rincianSakit(t temuanSakit) []Pasangan {
	tgl := "—"
	if !t.B.P.TglLahir.IsZero() {
		tgl = tglAngka(t.B.P.TglLahir)
	}
	return []Pasangan{{"Nama pasien", t.B.P.Nama}, {"Tanggal lahir", tgl}, {"Tanggal pemeriksaan", tglPanjang(t.B.K.Daftar)},
		{"Lama istirahat", strconv.Itoa(t.SK.LamaHari) + " hari"},
		{"Mulai", tglPanjangUTC(t.SK.Mulai)}, {"Sampai", tglPanjangUTC(t.SK.Sampai())}, {"Dokter", t.SK.DokterNama}}
}

// tanggalUTC menormalkan kolom date ke 00.00 UTC.
func tanggalUTC(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
