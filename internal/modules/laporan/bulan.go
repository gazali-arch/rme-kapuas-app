package laporan

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/reporting"
)

// Pemilihan bulan laporan. Laporan dihitung dari kunjungan di memori (loket.JendelaMuat, 90 hari), sehingga hanya
// JendelaBulan bulan terakhir yang dapat dihitung ulang. Bulan yang lebih lama hanya dapat ditampilkan dari
// snapshot tutup buku (Formulir 11). Bulan lama tanpa snapshot tidak pernah ditampilkan sebagai angka 0, karena
// 0 berarti "tidak ada kasus", bukan "data tidak tersedia".

// SumberBulan menyatakan dari mana angka sebuah bulan berasal.
type SumberBulan string

// Sumber angka bulan laporan.
const (
	SumberMemori   SumberBulan = "memori"   // dihitung dari kunjungan di memori (bulan berjalan dan dua bulan sebelumnya)
	SumberSnapshot SumberBulan = "snapshot" // angka resmi saat tutup buku
	SumberTiada    SumberBulan = "tiada"    // belum tersedia untuk bulan itu
)

// JendelaSnapshot adalah jumlah bulan terakhir (termasuk bulan berjalan) yang ditawarkan di pemilih bulan untuk
// formulir yang dapat membaca snapshot. Sama dengan lama muat tutup buku (StoreTutup.PakaiPenyimpan, 24 bulan).
const JendelaSnapshot = 24

// Bawaan adalah bulan yang ditampilkan bila ?bulan= kosong.
type Bawaan int

// Bawaan bulan per formulir.
const (
	// BawaanLalu: laporan resmi yang dikirim (Formulir 11, 13, 14) mengikuti bulan yang sudah selesai.
	BawaanLalu Bawaan = iota
	// BawaanBerjalan: layar kerja harian petugas (Formulir 10 dan dasbor).
	BawaanBerjalan
)

func awalBulanIni(now time.Time) time.Time {
	now = now.In(loket.WIB)
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
}

func bulanBawaan(now time.Time, b Bawaan) time.Time {
	ini := awalBulanIni(now)
	if b == BawaanBerjalan {
		return ini
	}
	return ini.AddDate(0, -1, 0)
}

// uraiBulan membaca YYYY-MM persis. Format lain, bulan 00/13, dan bulan yang belum tiba ditolak (ok false).
func uraiBulan(q string, now time.Time) (time.Time, bool) {
	if len(q) != 7 {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01", q, loket.WIB)
	if err != nil || t.After(awalBulanIni(now)) {
		return time.Time{}, false
	}
	return t, true
}

// selisihBulan menghitung berapa bulan t sebelum bulan berjalan (0 = bulan berjalan).
func selisihBulan(t, now time.Time) int {
	ini := awalBulanIni(now)
	return (ini.Year()-t.Year())*12 + int(ini.Month()-t.Month())
}

// PeriodeDipilih adalah hasil menafsirkan ?bulan=.
type PeriodeDipilih struct {
	Awal    time.Time
	Sumber  SumberBulan
	Ditolak bool  // parameter ada tetapi tidak valid atau belum tiba; Awal berisi bawaan
	Kunci   Kunci // catatan tutup buku, terisi bila Sumber == SumberSnapshot
}

// pilihPeriode menentukan bulan dan sumber angkanya. Parameter tidak valid atau masa depan tidak menimbulkan galat:
// bawaan dipakai dan Ditolak ditandai agar layar memberi tahu petugas. bisaSnapshot menyatakan formulir dapat membaca
// snapshot tutup buku (hanya Formulir 11, hanya lingkup satu Puskesmas).
func (h *Handler) pilihPeriode(q string, now time.Time, bawaan Bawaan, bisaSnapshot bool, u loket.Unit, lk Lingkup) PeriodeDipilih {
	if q == "" {
		return PeriodeDipilih{Awal: bulanBawaan(now, bawaan), Sumber: SumberMemori}
	}
	t, ok := uraiBulan(q, now)
	if !ok {
		return PeriodeDipilih{Awal: bulanBawaan(now, bawaan), Sumber: SumberMemori, Ditolak: true}
	}
	if selisihBulan(t, now) < JendelaBulan {
		return PeriodeDipilih{Awal: t, Sumber: SumberMemori}
	}
	if bisaSnapshot && lk.Kode == "" && h.Tutup != nil {
		if k, ada := h.Tutup.Ambil(u.ID, t.Format("2006-01")); ada {
			return PeriodeDipilih{Awal: t, Sumber: SumberSnapshot, Kunci: k}
		}
	}
	return PeriodeDipilih{Awal: t, Sumber: SumberTiada}
}

// NavBulan memberi layar keterangan posisi bulan terpilih dan tautan ke bulan berjalan atau bulan lalu.
type NavBulan struct {
	Sumber         SumberBulan
	Berjalan       bool   // bulan terpilih adalah bulan berjalan (angka sementara)
	Ditolak        bool   // ?bulan= tidak dikenal atau belum tiba
	DataDiBerjalan bool   // bulan terpilih kosong tetapi bulan berjalan berisi data
	BulanBerjalan  string // YYYY-MM untuk tautan "Lihat bulan berjalan"
	BulanLalu      string // YYYY-MM untuk tautan "Lihat bulan lalu"
}

func navBulan(p PeriodeDipilih, now time.Time) NavBulan {
	return NavBulan{
		Sumber: p.Sumber, Berjalan: p.Awal.Equal(awalBulanIni(now)), Ditolak: p.Ditolak,
		BulanBerjalan: awalBulanIni(now).Format("2006-01"),
		BulanLalu:     bulanBawaan(now, BawaanLalu).Format("2006-01"),
	}
}

// PilihanBulan adalah satu pilihan di pemilih bulan.
type PilihanBulan = struct{ Nilai, Label string }

// labelBulan memberi keterangan jelas bulan berjalan (sementara) dan bulan lalu pada pemilih bulan.
func labelBulan(t, now time.Time) string {
	switch selisihBulan(t, now) {
	case 0:
		return periode(t) + " · bulan berjalan (sementara)"
	case 1:
		return periode(t) + " · bulan lalu"
	}
	return periode(t)
}

// pilihanBulanPeriode menyusun pemilih bulan. Formulir yang dapat membaca snapshot (denganSnapshot) menambah bulan lama
// yang punya angka resmi tutup buku unit, sampai JendelaSnapshot bulan. Bulan terpilih yang lebih lama dari jendela
// selalu ikut ditampilkan, agar pemilih tidak menunjukkan bulan lain dari yang sedang dilihat.
func (h *Handler) pilihanBulanPeriode(now time.Time, u loket.Unit, lk Lingkup, p PeriodeDipilih, denganSnapshot bool) []PilihanBulan {
	out := h.pilihanBulan(now)
	ada := map[string]bool{}
	for _, x := range out {
		ada[x.Nilai] = true
	}
	ini := awalBulanIni(now)
	if denganSnapshot && lk.Kode == "" && h.Tutup != nil {
		for i := JendelaBulan; i < JendelaSnapshot; i++ {
			t := ini.AddDate(0, -i, 0)
			if _, ok := h.Tutup.Ambil(u.ID, t.Format("2006-01")); ok {
				out = append(out, PilihanBulan{t.Format("2006-01"), periode(t) + " · angka resmi tutup buku"})
				ada[t.Format("2006-01")] = true
			}
		}
	}
	if n := p.Awal.Format("2006-01"); !ada[n] {
		out = append(out, PilihanBulan{n, periode(p.Awal) + " · belum tersedia"})
	}
	return out
}

// tolakUnduh menolak unduhan xlsx untuk bulan yang tidak dihitung dari kunjungan (angka resmi snapshot hanya
// memuat total per baris, tanpa rincian umur dan jenis kelamin; bulan tanpa data bukan berkas 0). Mengembalikan true
// bila respons sudah ditulis.
func tolakUnduh(w http.ResponseWriter, p PeriodeDipilih) bool {
	switch p.Sumber {
	case SumberSnapshot:
		http.Error(w, "Bulan ini hanya memiliki angka resmi tutup buku tanpa rincian umur; lihat di layar. Unduhan Excel tersedia untuk bulan yang dihitung dari kunjungan.", http.StatusNotFound)
		return true
	case SumberTiada:
		http.Error(w, "Data bulan ini belum tersedia, jadi belum ada berkas untuk diunduh.", http.StatusNotFound)
		return true
	}
	return false
}

// BarisResmi adalah satu baris Formulir 11 dari snapshot tutup buku (hanya total kasus).
type BarisResmi struct {
	Jenis, No, Nama, Kode string
	Total                 int
	Catatan               string // mis. "dihitung pada baris 6" untuk baris berkode kembar
}

// ResmiF11 adalah Formulir 11 dari snapshot tutup buku, untuk bulan di luar jendela memori.
type ResmiF11 struct {
	Kunjungan, KasusBaru, KasusLama int
	Baris                           []BarisResmi
	Lainnya                         int // kasus di luar daftar formulir (kelompok LAINNYA)
}

// ResmiDariSnapshot menyusun baris Formulir 11 dari snapshot. Seluruh baris daftar tetap tampil, termasuk yang 0
// (Zero Reporting), karena snapshot menyatakan bulan itu datanya lengkap; hanya baris tanpa kasus yang tidak
// tersimpan di snapshot. Kode di snapshot yang tidak ada di daftar dijumlahkan sebagai LAINNYA.
//
// Beberapa kode ICD dipakai dua baris daftar (mis. H40.2). HitungForm memberi kasusnya ke baris pertama yang cocok
// (reporting.CariBaris), sedangkan snapshot menyimpan hitungan per kode. Karena itu nilai snapshot hanya dipasang pada
// baris pertama dengan kode itu; baris kembar berikutnya 0 dengan catatan, sehingga jumlah baris sama dengan jumlah
// Formulir 11 di snapshot.
func ResmiDariSnapshot(s Snapshot, daftar []reporting.DefF11) ResmiF11 {
	out := ResmiF11{Kunjungan: s.Kunjungan, KasusBaru: s.KasusBaru, KasusLama: s.KasusLama}
	dipakai := map[string]string{} // kode -> nomor baris pertama yang memuatnya
	for _, d := range daftar {
		kode := strings.Join(d.Pola, "; ")
		b := BarisResmi{Jenis: d.Jenis, No: d.No, Nama: d.Nama, Kode: kode}
		if kode != "" {
			if no, kembar := dipakai[kode]; kembar {
				b.Catatan = "dihitung pada baris " + no
			} else {
				b.Total = s.Formulir11[kode]
				dipakai[kode] = d.No
			}
		}
		out.Baris = append(out.Baris, b)
	}
	var sisa []string
	for k := range s.Formulir11 {
		if _, ada := dipakai[k]; !ada {
			sisa = append(sisa, k)
		}
	}
	sort.Strings(sisa)
	for _, k := range sisa {
		out.Lainnya += s.Formulir11[k]
	}
	return out
}

// Berkode menyatakan baris menghitung kasus (bukan judul kelompok atau induk).
func (b BarisResmi) Berkode() bool { return b.Jenis != "kelompok" && b.Jenis != "induk" }

// adaKunjungan menyatakan bulan yang dimulai awal memuat kunjungan pada lingkup.
func (h *Handler) adaKunjungan(lk Lingkup, awal time.Time) bool {
	return len(h.kunjungan(lk, awal, awal.AddDate(0, 1, 0))) > 0
}

// dataDiBulanBerjalan menyatakan bulan terpilih (awal) bukan bulan berjalan dan tidak punya kunjungan, sedangkan
// bulan berjalan sudah punya. Layar lalu menampilkan "Data bulan ini ada di bulan berjalan" dengan tautan.
func (h *Handler) dataDiBulanBerjalan(lk Lingkup, awal, now time.Time) bool {
	ini := awalBulanIni(now)
	return !awal.Equal(ini) && !h.adaKunjungan(lk, awal) && h.adaKunjungan(lk, ini)
}
