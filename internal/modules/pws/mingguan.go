package pws

import (
	"sort"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// Rekap mingguan kunjungan rumah khusus oleh nakes (Pedoman Kerja Pustu 2024 hlm. 380: rekap hasil tindak lanjut setiap
// minggu). Kunjungan rumah dicatat di Pustu (layanan Kunjungan rumah) atau di Puskesmas (sub-layanan Kunjungan rumah
// pada Kunjungan Sehat). Hanya kunjungan yang sudah selesai dihitung.

// Pilihan adalah satu pilihan minggu.
type Pilihan struct{ Nilai, Label string }

// BarisMinggu adalah satu kunjungan rumah dalam rekap.
type BarisMinggu struct {
	VID, Nama, NoRM, Desa, Titik, Alasan, Hasil, Tindak string
	// PasienID tidak dirender; dipakai paket laporan untuk menelusuri riwayat sensitif. Dikosongkan oleh SamarkanRekap.
	PasienID string
	Tanggal  time.Time
	// AlasanKode adalah kode alasan katalog (kosong setelah disamarkan). Sensitif menandai baris terkait TB, jiwa,
	// atau HIV; penanda katalog dihitung di RekapKunjunganRumah, penanda riwayat pasien ditambahkan paket laporan,
	// dan SamarkanRekap hanya memakai nilai akhirnya.
	AlasanKode string
	Sensitif   bool
}

// HitungHasil adalah jumlah kunjungan per hasil.
type HitungHasil struct {
	Teks   string
	Jumlah int
}

// HitungDesa adalah ringkasan satu desa dalam rekap Puskesmas.
type HitungDesa struct {
	Nama                       string
	Dikunjungi, Edukasi, Rujuk int
}

// RekapMinggu adalah ringkasan kunjungan rumah satu minggu (Senin sampai Minggu, WIB).
type RekapMinggu struct {
	Awal, Akhir time.Time // Akhir eksklusif (Senin berikutnya)
	Dikunjungi  int
	Edukasi     int // kunjungan dengan kegiatan edukasi
	Rujuk       int // kunjungan dengan tindak lanjut rujuk
	PerHasil    []HitungHasil
	PerDesa     []HitungDesa // satu baris per desa; "Desa lain" memuat pasien di luar daftar desa
	Baris       []BarisMinggu
}

// AwalMinggu mengembalikan Senin 00.00 WIB dari minggu yang memuat t.
func AwalMinggu(t time.Time) time.Time {
	t = t.In(loket.WIB)
	h := (int(t.Weekday()) + 6) % 7
	return time.Date(t.Year(), t.Month(), t.Day()-h, 0, 0, 0, 0, loket.WIB)
}

// PilihanMinggu memberi 12 minggu terakhir (terbaru dulu) dan memilih minggu dari ?minggu=YYYY-MM-DD (hari apa saja
// dalam 12 minggu terakhir); bawaan minggu berjalan.
func PilihanMinggu(q string, now time.Time) (awal time.Time, pil []Pilihan) {
	ini := AwalMinggu(now)
	awal = ini
	for i := 0; i < 12; i++ {
		t := ini.AddDate(0, 0, -7*i)
		pil = append(pil, Pilihan{t.Format("2006-01-02"), t.Format("02/01/2006") + " – " + t.AddDate(0, 0, 6).Format("02/01/2006")})
		if tq, err := time.ParseInLocation("2006-01-02", q, loket.WIB); err == nil && AwalMinggu(tq).Equal(t) {
			awal = t
		}
	}
	return awal, pil
}

// RekapKunjunganRumah menyusun rekap mingguan kunjungan rumah yang selesai pada unit untuk desa-desa tertentu. Kunjungan di
// titik layanan dihitung menurut desa titik; kunjungan di gedung menurut desa tempat tinggal pasien. Rekap Puskesmas
// (puskesmas true) memuat keduanya dan menampung pasien di luar daftar desa sebagai "Desa lain". Rekap Pustu (false)
// hanya memuat kunjungan di titik layanan desa itu.
func RekapKunjunganRumah(lk *loket.Store, rj *rajal.Store, u loket.Unit, desa []loket.DesaOpsi, awal time.Time, puskesmas bool) RekapMinggu {
	r := RekapMinggu{Awal: awal, Akhir: awal.AddDate(0, 0, 7)}
	cat := rj.Cat.KR
	hitung := map[string]int{}
	perDesa := map[string]*HitungDesa{}
	var urut []string
	for _, d := range desa {
		perDesa[d.Nama] = &HitungDesa{Nama: d.Nama}
		urut = append(urut, d.Nama)
	}
	sort.Strings(urut)
	const lain = "Desa lain"
	for _, b := range lk.KunjunganPeriode(u, r.Awal, r.Akhir) {
		e := rj.Get(b.K.ID)
		if !e.Selesai || !rajal.KRAktif(b.K, e) {
			continue
		}
		if b.K.TitikLayanan == "" && !puskesmas {
			continue
		}
		nama, titik := b.P.Desa, ""
		if b.K.TitikLayanan != "" {
			t, ok := lk.TitikByID(b.K.TitikLayanan)
			if !ok {
				continue
			}
			titik = t.Nama
			if d, ok := lk.DesaByKode(t.KodeDesa); ok {
				nama = d.Nama
			}
		}
		dd, ada := perDesa[nama]
		if !ada {
			if !puskesmas {
				continue
			}
			if perDesa[lain] == nil {
				perDesa[lain] = &HitungDesa{Nama: lain}
			}
			dd = perDesa[lain]
		}
		edu := false
		for _, k := range e.Multi["kr_kegiatan"] {
			edu = edu || k == rajal.KRKegiatanEdukasi
		}
		rujuk := e.Fields["kr_tindak"] == rajal.KRTindakRujuk
		r.Dikunjungi++
		dd.Dikunjungi++
		if edu {
			r.Edukasi++
			dd.Edukasi++
		}
		if rujuk {
			r.Rujuk++
			dd.Rujuk++
		}
		hitung[e.Fields["kr_hasil"]]++
		r.Baris = append(r.Baris, BarisMinggu{AlasanKode: e.Fields["kr_alasan"], Sensitif: krSensitif(b, e), VID: b.K.ID, PasienID: b.K.PasienID, Nama: b.P.Nama, NoRM: b.P.NoRM, Desa: nama, Titik: titik, Tanggal: b.K.Daftar.In(loket.WIB),
			Alasan: cat.TeksAlasan(e.Fields["kr_alasan"]), Hasil: cat.TeksHasil(e.Fields["kr_hasil"]), Tindak: cat.TeksTindak(e.Fields["kr_tindak"])})
	}
	for _, p := range cat.Hasil {
		r.PerHasil = append(r.PerHasil, HitungHasil{Teks: p.Teks, Jumlah: hitung[p.Kode]})
	}
	for _, n := range urut {
		r.PerDesa = append(r.PerDesa, *perDesa[n])
	}
	if x := perDesa[lain]; x != nil {
		r.PerDesa = append(r.PerDesa, *x)
	}
	sort.SliceStable(r.Baris, func(i, j int) bool { return r.Baris[i].Tanggal.Before(r.Baris[j].Tanggal) })
	return r
}
