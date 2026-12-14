// Package kinerja menyusun "Jejak Layanan Saya": rekap layanan yang ditandatangani atau dicatat oleh akun
// sendiri, untuk bukti e-Kinerja dan perpanjangan SIP, tanpa identitas pasien.
package kinerja

import (
	"fmt"
	"sort"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/lab"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// BarisRingkas adalah jumlah satu jenis layanan atau tindakan terstruktur.
type BarisRingkas struct {
	Jenis  string
	Jumlah int
}

// BarisHarian adalah agregat harian tanpa data identitas pasien.
type BarisHarian struct {
	Tanggal     time.Time
	Sakit       int
	Sehat       int
	CKG         int
	Tindakan    int
	Penyerahan  int
	LabValidasi int
	// Ranap menghitung layanan UGD, Rawat Inap, dan PONED (triase, CPPT, resume pulang, SKL, verifikasi instruksi).
	Ranap int
}

// Butir adalah satu layanan tambahan milik akun dari modul lain (UGD, Rawat Inap, PONED). Hanya waktu dan jenis
// layanan; tidak membawa identitas pasien.
type Butir struct {
	Waktu time.Time
	Jenis string
}

// JendelaBulan adalah jumlah bulan terakhir (termasuk bulan berjalan) yang dapat dipilih. Dua belas bulan agar
// rekap dapat dipakai untuk bukti praktik saat perpanjangan SIP. Masa yang diminta dinas perizinan perlu dikonfirmasi.
const JendelaBulan = 12

// Rekap adalah hasil agregasi bulanan milik satu akun pada satu unit.
type Rekap struct {
	Ringkas []BarisRingkas
	Harian  []BarisHarian
	// Tempat adalah jumlah kunjungan yang ditandatangani menurut tempat layanan: gedung Puskesmas atau titik
	// jejaring desa (Pustu, Polindes, Poskesdes). Berguna sebagai bukti praktik di jejaring untuk perpanjangan SIP.
	Tempat []BarisRingkas
}

// ValidAwalBulan mengembalikan awal bulan WIB dan memastikan bulan ada dalam jendela JendelaBulan.
func ValidAwalBulan(now time.Time, bulan string) (time.Time, bool) {
	now = now.In(loket.WIB)
	awalSekarang := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	allowed := map[string]bool{}
	for i := 0; i < JendelaBulan; i++ {
		x := awalSekarang.AddDate(0, -i, 0)
		allowed[x.Format("2006-01")] = true
	}
	if bulan == "" {
		return awalSekarang, true
	}
	t, err := time.ParseInLocation("2006-01", bulan, loket.WIB)
	if err != nil || !allowed[bulan] {
		return time.Time{}, false
	}
	return t, true
}

// Agregasi menghitung rekap milik userID pada unit dalam rentang [awal, akhir).
func Agregasi(rj *rajal.Store, farmasi *apotek.Store, labor *lab.Store, unit loket.Unit, userID string, awal, akhir time.Time) Rekap {
	return AgregasiLengkap(rj, farmasi, labor, unit, userID, awal, akhir, nil)
}

// AgregasiLengkap seperti Agregasi, ditambah layanan UGD, Rawat Inap, dan PONED milik akun. Butir di luar rentang
// diabaikan di sini juga, sehingga penyedia yang longgar tidak membocorkan bulan lain.
func AgregasiLengkap(rj *rajal.Store, farmasi *apotek.Store, labor *lab.Store, unit loket.Unit, userID string, awal, akhir time.Time, tambahan []Butir) Rekap {
	rekap := Rekap{}
	ringkas := map[string]int{}
	tempat := map[string]int{}
	hari := map[string]*BarisHarian{}

	dapatHari := func(t time.Time) *BarisHarian {
		t = t.In(loket.WIB)
		kunci := t.Format("2006-01-02")
		b, ok := hari[kunci]
		if !ok {
			b = &BarisHarian{Tanggal: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loket.WIB)}
			hari[kunci] = b
		}
		return b
	}

	for _, kun := range rj.Lk.KunjunganPeriode(unit, awal, akhir) {
		e := rj.Get(kun.K.ID)
		if !e.Selesai || e.TTD == nil || e.TTD.UserID != userID {
			continue
		}
		waktu := kun.K.Daftar.In(loket.WIB)
		b := dapatHari(waktu)
		lokasi := unit.Nama
		if t, ok := rj.Lk.TitikByID(kun.K.TitikLayanan); ok {
			lokasi = t.Nama
		}
		tempat[lokasi]++
		switch kun.K.Jenis {
		case "Sakit":
			b.Sakit++
			ringkas["Kunjungan Sakit"]++
		case "Sehat":
			b.Sehat++
			ringkas["Kunjungan Sehat"]++
		case "CKG":
			b.CKG++
			ringkas["Kunjungan CKG"]++
		}
		for _, tindakan := range e.Tindakan {
			nama := tindakan.Nama
			if nama == "" {
				nama = "Tindakan " + tindakan.Kode
			}
			b.Tindakan += tindakan.Qty
			ringkas[nama] += tindakan.Qty
		}
	}

	if farmasi != nil {
		for _, p := range farmasi.PenyerahanPeriode(unit.ID, awal, akhir) {
			if p.OlehID != userID {
				continue
			}
			b := dapatHari(p.Waktu)
			b.Penyerahan++
			ringkas["Penyerahan resep"]++
		}
	}
	if labor != nil {
		for _, h := range labor.HasilPeriode(unit.ID, awal, akhir) {
			if h.ValidOlehID != userID {
				continue
			}
			if b, ok := rj.Lk.KunjunganByID(h.VID); ok {
				harian := dapatHari(b.K.Daftar)
				harian.LabValidasi++
				ringkas["Validasi laboratorium"]++
			}
		}
	}

	for _, x := range tambahan {
		if x.Waktu.Before(awal) || !x.Waktu.Before(akhir) || x.Jenis == "" {
			continue
		}
		dapatHari(x.Waktu).Ranap++
		ringkas[x.Jenis]++
	}

	for nama, jumlah := range ringkas {
		rekap.Ringkas = append(rekap.Ringkas, BarisRingkas{Jenis: nama, Jumlah: jumlah})
	}
	sort.Slice(rekap.Ringkas, func(i, j int) bool {
		if rekap.Ringkas[i].Jenis == rekap.Ringkas[j].Jenis {
			return false
		}
		return rekap.Ringkas[i].Jenis < rekap.Ringkas[j].Jenis
	})
	for nama, jumlah := range tempat {
		rekap.Tempat = append(rekap.Tempat, BarisRingkas{Jenis: nama, Jumlah: jumlah})
	}
	sort.Slice(rekap.Tempat, func(i, j int) bool { return rekap.Tempat[i].Jenis < rekap.Tempat[j].Jenis })
	kunci := make([]string, 0, len(hari))
	for k := range hari {
		kunci = append(kunci, k)
	}
	sort.Strings(kunci)
	for _, k := range kunci {
		rekap.Harian = append(rekap.Harian, *hari[k])
	}
	return rekap
}

// BulanLabel mengembalikan nama bulan untuk judul laporan.
func BulanLabel(t time.Time) string {
	nama := [...]string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	return fmt.Sprintf("%s %d", nama[t.Month()], t.Year())
}
