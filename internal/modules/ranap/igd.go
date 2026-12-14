package ranap

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Triase UGD (PRD 4.C Tab 1, Postman SATUSEHAT "03 IGD" bagian 03): sarana transportasi kedatangan, surat pengantar
// rujukan, kondisi tiba, keluhan utama, penilaian ABCDE, dan kategori triase warna (merah/kuning/hijau/hitam, sesuai
// yang dipakai Puskesmas dan RS di Kab. Kapuas). Triase ulang menambah baris; yang berlaku adalah yang terbaru.

// KategoriHitam adalah kategori triase untuk pasien meninggal saat tiba.
const KategoriHitam = "HITAM"

// Triase adalah satu penilaian triase.
type Triase struct {
	Waktu        time.Time `json:"waktu"`
	Transportasi string    `json:"transportasi,omitempty"`
	Rujukan      string    `json:"rujukan,omitempty"`
	AsalRujukan  string    `json:"asal_rujukan,omitempty"`
	KondisiTiba  string    `json:"kondisi_tiba,omitempty"`
	Keluhan      string    `json:"keluhan"`
	A            string    `json:"airway,omitempty"`
	B            string    `json:"breathing,omitempty"`
	C            string    `json:"circulation,omitempty"`
	D            string    `json:"disability,omitempty"`
	E            string    `json:"exposure,omitempty"`
	Kategori     string    `json:"kategori"`
	Catatan      string    `json:"catatan,omitempty"`
	Oleh         string    `json:"oleh"`
	OlehID       string    `json:"oleh_id,omitempty"`
}

// Kelas mengembalikan kelas CSS kategori triase (warna selalu disertai label teks).
func (t Triase) Kelas() string { return "triase-" + strings.ToLower(t.Kategori) }

// ABCDE mengembalikan isian satu huruf penilaian (a sampai e) untuk formulir.
func (t Triase) ABCDE(k string) string {
	switch k {
	case "a":
		return t.A
	case "b":
		return t.B
	case "c":
		return t.C
	case "d":
		return t.D
	case "e":
		return t.E
	}
	return ""
}

// CatatTriase adalah seluruh triase satu kunjungan UGD.
type CatatTriase struct {
	VID     string   `json:"vid"`
	Unit    string   `json:"facility_id"`
	Riwayat []Triase `json:"riwayat"`
}

// Terakhir mengembalikan triase terbaru.
func (c CatatTriase) Terakhir() *Triase {
	if len(c.Riwayat) == 0 {
		return nil
	}
	t := c.Riwayat[len(c.Riwayat)-1]
	return &t
}

// Galat triase.
var (
	ErrBukanUGD       = errors.New("kunjungan ini bukan kunjungan UGD")
	ErrUGDSelesai     = errors.New("pemeriksaan UGD sudah selesai; triase terkunci")
	ErrKategoriTriase = errors.New("pilih kategori triase")
	ErrKeluhan        = errors.New("isi keluhan utama")
)

// UGD menyatakan kunjungan pada poli UGD (poli khusus Puskesmas Rawat Inap).
func UGD(b loket.Baris) bool { return b.Poli.HanyaRanap }

// CatatanTriase mengembalikan triase kunjungan.
func (s *Store) CatatanTriase(vid string) (CatatTriase, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.triase[vid]
	if !ok {
		return CatatTriase{}, false
	}
	cp := *c
	cp.Riwayat = append([]Triase(nil), c.Riwayat...)
	return cp, true
}

// SimpanTriase menambah satu triase pada kunjungan UGD unit.
func (s *Store) SimpanTriase(ctx context.Context, u loket.Unit, vid string, t Triase, oleh audit.Pelaku) error {
	b, ok := s.Lk.KunjunganByID(vid)
	if !ok || s.Lk.UnitKunjungan(vid) != u.ID {
		return ErrBukanUnitAsal
	}
	if !UGD(b) {
		return ErrBukanUGD
	}
	if s.Rj.Get(vid).Selesai {
		return ErrUGDSelesai
	}
	if _, ok := s.M.OpsiTriase("kategori", t.Kategori); !ok {
		return ErrKategoriTriase
	}
	for _, p := range []struct{ kel, kode string }{{"transportasi", t.Transportasi}, {"rujukan", t.Rujukan}, {"kondisi_tiba", t.KondisiTiba}} {
		if _, ok := s.M.OpsiTriase(p.kel, p.kode); p.kode != "" && !ok {
			return ErrPilihan
		}
	}
	t.Keluhan, t.AsalRujukan, t.Catatan = potong(t.Keluhan, maksTeks), potong(t.AsalRujukan, maksBaris), potong(t.Catatan, maksTeks)
	t.A, t.B, t.C, t.D, t.E = potong(t.A, maksTeks), potong(t.B, maksTeks), potong(t.C, maksTeks), potong(t.D, maksTeks), potong(t.E, maksTeks)
	if t.Keluhan == "" && t.Kategori != KategoriHitam {
		return ErrKeluhan
	}
	if t.Rujukan != "YA" {
		t.AsalRujukan = ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := CatatTriase{VID: vid, Unit: u.ID}
	if lama, ada := s.triase[vid]; ada {
		c.Riwayat = append([]Triase(nil), lama.Riwayat...)
	}
	t.Waktu = s.Lk.Now().Truncate(time.Microsecond)
	c.Riwayat = append(c.Riwayat, t)
	if s.simpan != nil {
		if err := s.simpan.SimpanTriase(ctx, c, b.K.Daftar); err != nil {
			return fmt.Errorf("triase belum tersimpan, coba lagi: %w", err)
		}
	}
	s.triase[vid] = &c
	s.Lk.Catat(oleh, "CREATE triase UGD "+t.Kategori, vid)
	return nil
}

// BarisUGD adalah satu pasien di antrean UGD.
type BarisUGD struct {
	B        loket.Baris
	T        *Triase
	Kategori Opsi
	Tunggu   int // menit dari daftar sampai triase pertama (atau sampai sekarang bila belum ditriase)
	Selesai  bool
	RawatID  string
	urut     int
}

// Aktif menyatakan pasien masih dilayani di UGD.
func (b BarisUGD) Aktif() bool {
	return !b.Selesai && b.B.K.Status != "BATAL" && b.B.K.Status != "SELESAI"
}

// AntreanUGD mengembalikan kunjungan UGD 24 jam terakhir: merah lebih dulu, lalu yang belum ditriase, kuning, hijau,
// hitam; pasien yang sudah selesai di bawah. Urutan sama diurutkan menurut waktu datang.
func (s *Store) AntreanUGD(u loket.Unit) []BarisUGD {
	now := s.Lk.Now()
	rank := map[string]int{}
	for i, k := range s.M.Triase["kategori"] {
		rank[k.Kode] = i + 1
		if i == 0 {
			rank[k.Kode] = 0
		}
	}
	var out []BarisUGD
	for _, b := range s.Lk.KunjunganPeriode(u, now.Add(-24*time.Hour), now.Add(time.Hour)) {
		if !UGD(b) {
			continue
		}
		x := BarisUGD{B: b, Selesai: s.Rj.Get(b.K.ID).Selesai, urut: 1}
		akhir := now
		if c, ok := s.CatatanTriase(b.K.ID); ok && len(c.Riwayat) > 0 {
			x.T = c.Terakhir()
			x.Kategori, _ = s.M.OpsiTriase("kategori", x.T.Kategori)
			x.urut = rank[x.T.Kategori]
			akhir = c.Riwayat[0].Waktu
		}
		x.Tunggu = max(0, int(akhir.Sub(b.K.Daftar).Minutes()))
		x.RawatID, _ = s.DariKunjungan(b.K.ID)
		if !x.Aktif() {
			x.urut = 100
		}
		out = append(out, x)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].urut != out[j].urut {
			return out[i].urut < out[j].urut
		}
		return out[i].B.K.Daftar.Before(out[j].B.K.Daftar)
	})
	return out
}

// LayananOleh mengembalikan layanan UGD, Rawat Inap, dan PONED yang dicatat atau ditandatangani userID pada unit
// dalam rentang [dari, sampai): triase UGD, catatan CPPT, verifikasi instruksi lisan, resume pulang, dan Surat
// Keterangan Lahir. Hanya waktu dan jenis layanan; tidak membawa identitas pasien (Jejak Layanan Saya).
func (s *Store) LayananOleh(unit, userID string, dari, sampai time.Time) []Layanan {
	if userID == "" {
		return nil
	}
	dalam := func(t time.Time) bool { return !t.Before(dari) && t.Before(sampai) }
	var out []Layanan
	tambah := func(t time.Time, jenis string) {
		if dalam(t) {
			out = append(out, Layanan{Waktu: t, Jenis: jenis})
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.triase {
		if c.Unit != unit {
			continue
		}
		for _, t := range c.Riwayat {
			if t.OlehID == userID {
				tambah(t.Waktu, "Triase UGD")
			}
		}
	}
	for _, r := range s.rawat {
		if r.Unit != unit {
			continue
		}
		for _, c := range r.CPPT {
			if c.OlehID == userID {
				tambah(c.Waktu, "Catatan CPPT rawat inap")
			}
			if c.Verif != nil && c.Verif.UserID == userID {
				tambah(c.Verif.Waktu, "Verifikasi instruksi lisan")
			}
		}
		if r.Pulang != nil && r.Pulang.TTD != nil && r.Pulang.TTD.UserID == userID {
			tambah(r.Pulang.TTD.Waktu, "Resume pulang rawat inap")
		}
		if r.Persalinan != nil {
			for _, b := range r.Persalinan.Bayi {
				if b.SKL != nil && b.SKL.TTD != nil && b.SKL.TTD.UserID == userID {
					tambah(b.SKL.TTD.Waktu, "Surat Keterangan Lahir")
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Waktu.Before(out[j].Waktu) })
	return out
}

// Layanan adalah satu layanan milik akun (waktu dan jenis saja).
type Layanan struct {
	Waktu time.Time
	Jenis string
}
