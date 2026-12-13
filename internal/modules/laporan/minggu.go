package laporan

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Minggu epidemiologi untuk Formulir 17 (W2): satu minggu dimulai hari Minggu dan berakhir hari Sabtu (Buku Pedoman
// SKDR). Minggu ke-1 adalah minggu Minggu–Sabtu yang memuat 4 Januari, sehingga minggu pertama paling sedikit berisi
// empat hari tahun itu (aturan minggu epidemiologi MMWR; nomor minggu perlu dicocokkan dengan aplikasi SKDR nasional).
// Periode disimpan sebagai "YYYY-WW".

// JendelaMinggu adalah jumlah minggu yang dapat dipilih (minggu berjalan dan sebelumnya).
const JendelaMinggu = 12

func awalMingguSatu(tahun int) time.Time {
	j4 := time.Date(tahun, 1, 4, 0, 0, 0, 0, loket.WIB)
	return j4.AddDate(0, 0, -int(j4.Weekday()))
}

// MingguEpid mengembalikan tahun dan nomor minggu epidemiologi tanggal t, serta hari Minggu awal minggu itu.
func MingguEpid(t time.Time) (tahun, minggu int, awal time.Time) {
	t = t.In(loket.WIB)
	hari := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loket.WIB)
	tahun = hari.Year()
	if hari.Before(awalMingguSatu(tahun)) {
		tahun--
	} else if !hari.Before(awalMingguSatu(tahun + 1)) {
		tahun++
	}
	a1 := awalMingguSatu(tahun)
	minggu = int(hari.Sub(a1).Hours()/24)/7 + 1
	return tahun, minggu, a1.AddDate(0, 0, (minggu-1)*7)
}

// JumlahMinggu mengembalikan banyaknya minggu epidemiologi pada tahun (52 atau 53).
func JumlahMinggu(tahun int) int {
	return int(awalMingguSatu(tahun+1).Sub(awalMingguSatu(tahun)).Hours()/24) / 7
}

// KunciMinggu menulis periode minggu yang dimulai pada awal ("YYYY-WW").
func KunciMinggu(awal time.Time) string {
	th, mg, _ := MingguEpid(awal)
	return fmt.Sprintf("%04d-%02d", th, mg)
}

var namaBulanPendek = []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

func tanggalPendek(t time.Time) string {
	return strconv.Itoa(t.Day()) + " " + namaBulanPendek[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

// LabelMinggu menulis label minggu, mis. "Minggu ke-50 2026 (6 Des 2026 – 12 Des 2026)".
func LabelMinggu(awal time.Time) string {
	th, mg, a := MingguEpid(awal)
	return fmt.Sprintf("Minggu ke-%d %d (%s – %s)", mg, th, tanggalPendek(a), tanggalPendek(a.AddDate(0, 0, 6)))
}

// MingguLaporan membaca periode "YYYY-WW" dalam jendela pilihan; selain itu minggu lalu (laporan W2 dikirim pada
// awal minggu berikutnya).
func MingguLaporan(q string, now time.Time) time.Time {
	_, _, ini := MingguEpid(now)
	if a, b, ok := strings.Cut(q, "-"); ok {
		th, e1 := strconv.Atoi(a)
		mg, e2 := strconv.Atoi(b)
		if e1 == nil && e2 == nil && mg >= 1 && mg <= JumlahMinggu(th) {
			t := awalMingguSatu(th).AddDate(0, 0, (mg-1)*7)
			if !t.After(ini) && !t.Before(ini.AddDate(0, 0, -7*(JendelaMinggu-1))) {
				return t
			}
		}
	}
	return ini.AddDate(0, 0, -7)
}

// PilihanMinggu mengembalikan pilihan minggu: minggu berjalan dan JendelaMinggu-1 minggu sebelumnya.
func PilihanMinggu(now time.Time) []struct{ Nilai, Label string } {
	_, _, ini := MingguEpid(now)
	var out []struct{ Nilai, Label string }
	for i := 0; i < JendelaMinggu; i++ {
		a := ini.AddDate(0, 0, -7*i)
		out = append(out, struct{ Nilai, Label string }{KunciMinggu(a), LabelMinggu(a)})
	}
	return out
}
