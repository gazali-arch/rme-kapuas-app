package loket

import (
	"fmt"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Master pasien: daftar pasien yang dapat ditelusuri oleh Loket, dibatasi pada pasien wilayah kerja Puskesmas aktif
// (desa domisili termasuk wilayah kerja) atau pasien yang pernah berkunjung ke Puskesmas itu. NIK tetap disamarkan.

// FilterPasien adalah saringan daftar master pasien.
type FilterPasien struct {
	Nama   string // sebagian nama, minimal 3 huruf
	Q      string // NIK, No. RM, atau No. BPJS (cocok persis)
	Desa   string
	JK     string // "L", "P", atau kosong
	Status string // "", "tanpa_nik", "bpjs_aktif", "belum_verifikasi", "perlu_dilengkapi", "darurat"
	Hal    int    // halaman, mulai 1
}

// PerHalaman adalah jumlah baris master pasien per halaman.
const PerHalaman = 25

// MinHurufNama adalah panjang minimal penggalan nama pada pencarian master pasien.
const MinHurufNama = 3

// RingkasPasien adalah hitungan kartu ringkas master pasien dalam lingkup Puskesmas.
type RingkasPasien struct {
	Total, NIKLengkap, BPJSAktif, Terverifikasi, PerluDilengkapi int
}

// HasilMaster adalah satu halaman master pasien.
type HasilMaster struct {
	Baris          []Pasien
	Total          int // jumlah setelah disaring
	Hal, JumlahHal int
	Ringkas        RingkasPasien
	Pesan          string
}

func nikLengkap(p *Pasien) bool { return reDigits16.MatchString(p.NIK) }

// perluDilengkapi menandai data pasien yang belum lengkap untuk bridging (tanpa NIK, tanggal lahir, atau desa).
func perluDilengkapi(p *Pasien) bool {
	return !nikLengkap(p) || p.TglLahir.IsZero() || p.Desa == "" || p.JK == ""
}

func cocokStatus(p *Pasien, st string) bool {
	switch st {
	case "tanpa_nik":
		return !nikLengkap(p)
	case "bpjs_aktif":
		return p.StatusBPJS == "AKTIF"
	case "belum_verifikasi":
		return p.Verifikasi == ""
	case "darurat":
		return p.Darurat
	case "perlu_dilengkapi":
		return perluDilengkapi(p)
	}
	return true
}

// MasterPasien mengembalikan satu halaman master pasien Puskesmas u menurut saringan f. Setiap penelusuran dicatat
// di jejak aktivitas (siapa, Puskesmas, saringan, jumlah hasil), tanpa isi data pasien.
func (s *Store) MasterPasien(u Unit, f FilterPasien, oleh audit.Pelaku) HasilMaster {
	out := s.masterPasien(u, f)
	s.catat(oleh, "VIEW daftar pasien", fmt.Sprintf("unit=%s hal=%d hasil=%d saring=%t", u.ID, out.Hal, out.Total,
		f.Nama != "" || f.Q != "" || f.Desa != "" || f.JK != "" || f.Status != ""))
	return out
}

func (s *Store) masterPasien(u Unit, f FilterPasien) HasilMaster {
	s.mu.Lock()
	defer s.mu.Unlock()
	wilayah := map[string]bool{}
	for _, d := range s.Desa {
		if d.Puskesmas == u.Nama {
			wilayah[d.Nama] = true
		}
	}
	pernah := map[string]bool{}
	for id, k := range s.kunjungan {
		if s.unitOf[id] == u.ID {
			pernah[k.PasienID] = true
		}
	}
	var out HasilMaster
	nama := strings.ToLower(strings.Join(strings.Fields(f.Nama), " "))
	if nama != "" && len([]rune(nama)) < MinHurufNama {
		out.Pesan = "Ketik minimal 3 huruf nama."
		nama = ""
	}
	kunci := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(f.Q), " ", ""))
	var cocok []Pasien
	for _, p := range s.urutPasien() {
		if !wilayah[p.Desa] && !pernah[p.ID] {
			continue
		}
		out.Ringkas.Total++
		if nikLengkap(p) {
			out.Ringkas.NIKLengkap++
		}
		if p.StatusBPJS == "AKTIF" {
			out.Ringkas.BPJSAktif++
		}
		if p.Verifikasi != "" {
			out.Ringkas.Terverifikasi++
		}
		if perluDilengkapi(p) {
			out.Ringkas.PerluDilengkapi++
		}
		switch {
		case kunci != "" && p.NIK != kunci && strings.ToUpper(p.NoRM) != kunci && (p.NoBPJS == "" || p.NoBPJS != kunci):
			continue
		case nama != "" && !strings.Contains(strings.ToLower(p.Nama), nama):
			continue
		case f.Desa != "" && p.Desa != f.Desa:
			continue
		case f.JK != "" && p.JK != f.JK:
			continue
		case !cocokStatus(p, f.Status):
			continue
		}
		cocok = append(cocok, *p)
	}
	out.Total = len(cocok)
	out.JumlahHal = max(1, (out.Total+PerHalaman-1)/PerHalaman)
	out.Hal = min(max(1, f.Hal), out.JumlahHal)
	awal := (out.Hal - 1) * PerHalaman
	out.Baris = cocok[awal:min(awal+PerHalaman, out.Total)]
	return out
}

// PasienDiLuarJangkauan menyatakan pasien tidak berdomisili di wilayah kerja u (menurut nama desa, sama dengan
// master pasien) dan belum pernah berkunjung ke u.
func (s *Store) PasienDiLuarJangkauan(u Unit, p Pasien) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.Desa {
		if d.Puskesmas == u.Nama && d.Nama == p.Desa {
			return false
		}
	}
	for id, k := range s.kunjungan {
		if s.unitOf[id] == u.ID && k.PasienID == p.ID {
			return false
		}
	}
	return true
}

// CatatBukaPasienLuar mencatat VIEW pembukaan detail pasien di luar jangkauan unit. Target hanya ID pasien.
func (s *Store) CatatBukaPasienLuar(oleh audit.Pelaku, u Unit, p Pasien) {
	if s.PasienDiLuarJangkauan(u, p) {
		s.Catat(oleh, "VIEW detail pasien luar wilayah", p.ID)
	}
}
