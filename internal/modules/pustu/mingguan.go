package pustu

import (
	"net/http"
	"sort"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Rekap mingguan kunjungan rumah khusus oleh nakes Pustu di desa penugasan. Pedoman Kerja Pustu 2024 hlm. 380 meminta
// rekap hasil tindak lanjut setiap minggu: keluarga berisiko yang dikunjungi Pustu, yang diberi pelayanan dan edukasi,
// dan yang dirujuk ke Puskesmas atau fasyankes. Rekap diambil dari kunjungan layanan "Kunjungan rumah" yang sudah selesai.

// BarisMinggu adalah satu kunjungan rumah dalam rekap.
type BarisMinggu struct {
	VID, Nama, NoRM, Titik, Alasan, Hasil, Tindak string
	Tanggal                                       time.Time
}

// HitungHasil adalah jumlah kunjungan per hasil.
type HitungHasil struct {
	Teks   string
	Jumlah int
}

// RekapMinggu adalah ringkasan kunjungan rumah satu minggu (Senin sampai Minggu, WIB).
type RekapMinggu struct {
	Awal, Akhir time.Time // Akhir eksklusif (Senin berikutnya)
	Dikunjungi  int
	Edukasi     int // kunjungan dengan kegiatan edukasi
	Rujuk       int // kunjungan dengan tindak lanjut rujuk
	PerHasil    []HitungHasil
	Baris       []BarisMinggu
}

// awalMinggu mengembalikan Senin 00.00 WIB dari minggu yang memuat t.
func awalMinggu(t time.Time) time.Time {
	t = t.In(loket.WIB)
	h := (int(t.Weekday()) + 6) % 7
	return time.Date(t.Year(), t.Month(), t.Day()-h, 0, 0, 0, 0, loket.WIB)
}

// pilihanMinggu memberi 12 minggu terakhir (terbaru dulu) dan memilih minggu dari ?minggu=YYYY-MM-DD (hari apa saja
// dalam 12 minggu terakhir); bawaan minggu berjalan.
func pilihanMinggu(q string, now time.Time) (awal time.Time, pil []pilihanBulan) {
	ini := awalMinggu(now)
	awal = ini
	for i := 0; i < 12; i++ {
		t := ini.AddDate(0, 0, -7*i)
		akhir := t.AddDate(0, 0, 6)
		pil = append(pil, pilihanBulan{t.Format("2006-01-02"), t.Format("02/01/2006") + " – " + akhir.Format("02/01/2006")})
		if tq, err := time.ParseInLocation("2006-01-02", q, loket.WIB); err == nil && awalMinggu(tq).Equal(t) {
			awal = t
		}
	}
	return awal, pil
}

// RekapKunjunganRumah menyusun rekap mingguan dari kunjungan layanan Kunjungan rumah yang selesai di desa.
func RekapKunjunganRumah(lk *loket.Store, rj *rajal.Store, u loket.Unit, desa string, awal time.Time) RekapMinggu {
	r := RekapMinggu{Awal: awal, Akhir: awal.AddDate(0, 0, 7)}
	cat := rj.Cat.KR
	hitung := map[string]int{}
	for _, b := range lk.KunjunganPeriode(u, r.Awal, r.Akhir) {
		if b.K.Layanan != loket.LayananKunjunganRumah {
			continue
		}
		t, ok := lk.TitikByID(b.K.TitikLayanan)
		if !ok || t.KodeDesa != desa {
			continue
		}
		e := rj.Get(b.K.ID)
		if !e.Selesai {
			continue
		}
		r.Dikunjungi++
		for _, k := range e.Multi["kr_kegiatan"] {
			if k == rajal.KRKegiatanEdukasi {
				r.Edukasi++
				break
			}
		}
		if e.Fields["kr_tindak"] == rajal.KRTindakRujuk {
			r.Rujuk++
		}
		hitung[e.Fields["kr_hasil"]]++
		r.Baris = append(r.Baris, BarisMinggu{VID: b.K.ID, Nama: b.P.Nama, NoRM: b.P.NoRM, Titik: t.Nama, Tanggal: b.K.Daftar.In(loket.WIB),
			Alasan: cat.TeksAlasan(e.Fields["kr_alasan"]), Hasil: cat.TeksHasil(e.Fields["kr_hasil"]), Tindak: cat.TeksTindak(e.Fields["kr_tindak"])})
	}
	for _, p := range cat.Hasil {
		r.PerHasil = append(r.PerHasil, HitungHasil{Teks: p.Teks, Jumlah: hitung[p.Kode]})
	}
	sort.SliceStable(r.Baris, func(i, j int) bool { return r.Baris[i].Tanggal.Before(r.Baris[j].Tanggal) })
	return r
}

// mingguan menampilkan rekap mingguan kunjungan rumah desa penugasan nakes Pustu.
func (h *Handler) mingguan(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "Rekap mingguan kunjungan rumah")
	if d.AdaDesa && h.Rj != nil {
		awal, pil := pilihanMinggu(r.URL.Query().Get("minggu"), d.Now)
		rk := RekapKunjunganRumah(h.lk, h.Rj, d.Unit, d.Desa.Kode, awal)
		d.Minggu, d.Mgg, d.PilMinggu = &rk, awal.Format("2006-01-02"), pil
		h.lk.Catat(auth.PelakuDari(r, ""), "VIEW rekap mingguan kunjungan rumah Pustu", d.Unit.ID+" "+d.Desa.Kode+" "+d.Mgg)
	}
	h.render(w, http.StatusOK, "pustu_mingguan", d)
}
