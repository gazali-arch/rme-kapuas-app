package loket

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Galat pendaftaran di titik jejaring desa. Pesannya aman ditampilkan kepada petugas.
var (
	ErrTitikTidakAda  = errors.New("titik layanan tidak dikenal")
	ErrTitikLuarDesa  = errors.New("titik layanan ini bukan di desa penugasan Anda")
	ErrDesaLuarUnit   = errors.New("desa penugasan bukan wilayah kerja Puskesmas ini")
	ErrSudahTerdaftar = errors.New("pasien sudah terdaftar dan belum selesai dilayani hari ini")
	ErrNakesKosong    = errors.New("nama nakes pemeriksa kosong")
	ErrPenjaminTakSah = errors.New("penjamin tidak dikenal")
	ErrBPJSTidakAktif = errors.New("kepesertaan BPJS tidak aktif; daftarkan sebagai Umum")
	ErrPasienTidakAda = errors.New("pasien tidak ditemukan")
)

// kunciNomor adalah kunci urutan nomor antrean: per unit, poli, dan tanggal; titik jejaring punya urutan sendiri.
func kunciNomor(unitID, poli, titik, tgl string) string {
	if titik != "" {
		return unitID + "|" + poli + "|" + titik + "|" + tgl
	}
	return unitID + "|" + poli + "|" + tgl
}

// TitikByID mengembalikan titik layanan jejaring menurut ID. Titik tidak berubah setelah dimuat, jadi aman dibaca
// tanpa kunci.
func (s *Store) TitikByID(id string) (TitikLayanan, bool) {
	for _, t := range s.Titik {
		if t.ID == id {
			return t, true
		}
	}
	return TitikLayanan{}, false
}

// TitikDesa mengembalikan titik layanan pada satu desa, urut nama.
func (s *Store) TitikDesa(kodeDesa string) []TitikLayanan {
	var out []TitikLayanan
	for _, t := range s.Titik {
		if t.KodeDesa == kodeDesa {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Nama < out[j].Nama })
	return out
}

// DesaByKode mengembalikan desa wilayah kerja menurut kode.
func (s *Store) DesaByKode(kode string) (DesaOpsi, bool) {
	for _, d := range s.Desa {
		if d.Kode == kode {
			return d, true
		}
	}
	return DesaOpsi{}, false
}

// DesaDiUnit menyatakan desa termasuk wilayah kerja unit.
func (s *Store) DesaDiUnit(kode string, u Unit) bool {
	d, ok := s.DesaByKode(kode)
	return ok && d.Puskesmas == u.Nama
}

// JejaringHariIni mengembalikan kunjungan hari ini di titik layanan satu desa pada unit, menurut urutan daftar.
func (s *Store) JejaringHariIni(u Unit, kodeDesa string) []Baris {
	s.mu.Lock()
	defer s.mu.Unlock()
	tgl := s.Now().Format("2006-01-02")
	var out []Baris
	for _, id := range s.urutan {
		k := s.kunjungan[id]
		if s.unitOf[id] != u.ID || k.Tanggal != tgl || k.TitikLayanan == "" {
			continue
		}
		if t, ok := s.TitikByID(k.TitikLayanan); !ok || t.KodeDesa != kodeDesa {
			continue
		}
		if b, ok := s.baris(id); ok {
			out = append(out, b)
		}
	}
	return out
}

// DaftarKunjunganJejaring mendaftarkan kunjungan sakit di titik jejaring desa oleh nakes Pustu sendiri (tanpa
// Loket). Titik harus berada di desa penugasan, dan desa harus wilayah kerja unit. Retribusi tidak dipungut di
// sini karena tarif titik jejaring tidak ada di data Perda (perlu konfirmasi); kunjungan BPJS ditanggung JKN.
func (s *Store) DaftarKunjunganJejaring(u Unit, desa, pasienID, titikID, nakes, penjamin string, oleh audit.Pelaku) (Kunjungan, error) {
	t, ok := s.TitikByID(titikID)
	switch {
	case !ok:
		return Kunjungan{}, ErrTitikTidakAda
	case t.KodeDesa != desa:
		return Kunjungan{}, ErrTitikLuarDesa
	case !s.DesaDiUnit(desa, u):
		return Kunjungan{}, ErrDesaLuarUnit
	case nakes == "":
		return Kunjungan{}, ErrNakesKosong
	case penjamin != "UMUM" && penjamin != "BPJS":
		return Kunjungan{}, ErrPenjaminTakSah
	}
	poli, ok := PoliByKode("PUSTU")
	if !ok {
		return Kunjungan{}, errors.New("poli jejaring tidak terdaftar")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.Now().Truncate(time.Microsecond) // presisi timestamptz PostgreSQL; juga kunci partisi
	tgl := now.Format("2006-01-02")
	for _, id := range s.urutan {
		k := s.kunjungan[id]
		if k.PasienID == pasienID && k.TitikLayanan != "" && k.Tanggal == tgl && s.unitOf[id] == u.ID && k.Aktif() {
			return Kunjungan{}, ErrSudahTerdaftar
		}
	}
	p, ok := s.pasien[pasienID]
	if !ok {
		return Kunjungan{}, ErrPasienTidakAda
	}
	if penjamin == "BPJS" && p.StatusBPJS != "AKTIF" {
		return Kunjungan{}, ErrBPJSTidakAktif
	}
	kunci := kunciNomor(u.ID, poli.Kode, t.ID, tgl)
	s.seqNomor[kunci]++
	s.seqKun++
	k := &Kunjungan{
		ID: fmt.Sprintf("V-%04d", s.seqKun), PasienID: pasienID, PoliKode: poli.Kode, Nakes: nakes,
		Penjamin: penjamin, Jenis: "Sakit", Tanggal: tgl, Daftar: now, Status: "MENUNGGU",
		Nomor: fmt.Sprintf("%s-%03d", poli.Prefix, s.seqNomor[kunci]), TitikLayanan: t.ID,
		Bayar: Pembayaran{Status: "TANPA_RETRIBUSI"},
	}
	if penjamin == "BPJS" {
		k.Bayar = Pembayaran{Status: "DITANGGUNG_JKN"}
	}
	s.unitOf[k.ID] = u.ID
	if err := s.simpanKunjungan(*k); err != nil {
		delete(s.unitOf, k.ID)
		s.seqNomor[kunci]--
		s.seqKun--
		return Kunjungan{}, err
	}
	s.kunjungan[k.ID] = k
	s.urutan = append(s.urutan, k.ID)
	s.catat(oleh, "CREATE kunjungan Pustu", k.ID+" "+t.Nama)
	return *k, nil
}
