package loket

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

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
	wilayah := s.desaWilayahLocked(u)
	pernah := s.pasienBerkunjungLocked(u)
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

// desaWilayahLocked mengembalikan nama desa wilayah kerja u. Pencocokan berdasarkan NAMA desa karena Pasien.Desa
// hanya menyimpan nama; satu fungsi ini dipakai master pasien dan penilaian luar jangkauan agar logikanya sama.
// Pemanggil memegang s.mu.
func (s *Store) desaWilayahLocked(u Unit) map[string]bool {
	out := map[string]bool{}
	for _, d := range s.Desa {
		if d.Puskesmas == u.Nama {
			out[d.Nama] = true
		}
	}
	return out
}

// pasienBerkunjungLocked mengembalikan ID pasien yang punya kunjungan ke u di antara kunjungan yang termuat di
// memori (JendelaMuat, 90 hari). Pemanggil memegang s.mu.
func (s *Store) pasienBerkunjungLocked(u Unit) map[string]bool {
	out := map[string]bool{}
	for id, k := range s.kunjungan {
		if s.unitOf[id] == u.ID {
			out[k.PasienID] = true
		}
	}
	return out
}

// PasienDiLuarJangkauan menyatakan pasien tidak berdomisili di wilayah kerja u (menurut nama desa, logika yang sama
// dengan master pasien) dan tidak punya kunjungan ke u dalam data termuat (90 hari terakhir).
func (s *Store) PasienDiLuarJangkauan(u Unit, p Pasien) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.desaWilayahLocked(u)[p.Desa] {
		return false
	}
	return !s.pasienBerkunjungLocked(u)[p.ID]
}

// Jenis audit pembukaan pasien luar jangkauan.
const (
	AksiBukaPasienLuar = "VIEW detail pasien luar wilayah"
	AksiBukaDaftarLuar = "VIEW formulir daftar pasien luar wilayah"
)

// CatatBukaPasienLuar mencatat pembukaan detail pasien di luar jangkauan unit. Target hanya ID pasien (penilaian
// memakai kunjungan 90 hari terakhir di memori; lihat docs/catatan-loket-lintas.md). aksi adalah salah satu AksiBuka*. Pembukaan berulang oleh
// pelaku yang sama atas pasien dan jenis yang sama diredam selama JendelaAuditBuka. Penulisan ke jejak dilakukan
// di luar kunci s.mu.
func (s *Store) CatatBukaPasienLuar(oleh audit.Pelaku, u Unit, p Pasien, aksi string) {
	if !s.PasienDiLuarJangkauan(u, p) {
		return
	}
	kunci := oleh.UserID + "|" + oleh.Username + "|" + oleh.FacilityID + "|" + p.ID + "|" + aksi
	if !s.redamBuka.perlu(kunci, s.Now()) {
		return
	}
	s.mu.Lock()
	pencatat, e := s.audit, s.entri(oleh, aksi, p.ID)
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := pencatat.Catat(ctx, e); err != nil {
		s.redamBuka.lepas(kunci) // gagal tulis: pembukaan berikutnya tetap dicoba dicatat
		log.Printf("jejak aktivitas tidak tercatat: %v", err)
	}
}
