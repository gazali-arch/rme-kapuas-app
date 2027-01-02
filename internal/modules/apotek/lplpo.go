package apotek

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// LPLPO (Laporan Pemakaian dan Lembar Permintaan Obat) bulanan per Puskesmas, dihitung dari mutasi stok.
// Sisa stok akhir bulan dihitung mundur dari stok sekarang dikurangi mutasi sesudah bulan itu, sehingga laporan bulan
// lalu tetap benar walau stok sudah bergerak. Semua angka bilangan bulat.

// ParameterLPLPO adalah parameter LPLPO dan peringatan stok berversi (data/farmasi/lplpo-parameter.csv).
type ParameterLPLPO struct {
	Versi              string
	BerlakuSejak       time.Time
	WaktuTunggu        int // bulan
	PengamanPersen     int
	AmbangEDHari       int
	AmbangEDKritisHari int
}

// MuatParameterLPLPO membaca parameter LPLPO berversi.
func MuatParameterLPLPO(fsys fs.FS) ([]ParameterLPLPO, error) {
	const nama = "data/farmasi/lplpo-parameter.csv"
	f, err := fsys.Open(nama)
	if err != nil {
		return nil, fmt.Errorf("buka %s: %w", nama, err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", nama, err)
	}
	var out []ParameterLPLPO
	for i, r := range rows {
		if i == 0 {
			continue
		}
		if len(r) < 7 {
			return nil, fmt.Errorf("%s baris %d: kolom kurang", nama, i+1)
		}
		t, e1 := time.ParseInLocation("2006-01-02", r[1], loket.WIB)
		tunggu, e2 := strconv.Atoi(r[2])
		aman, e3 := strconv.Atoi(r[3])
		ambangED, e4 := strconv.Atoi(r[5])
		ambangEDKritis, e5 := strconv.Atoi(r[6])
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil ||
			strings.TrimSpace(r[0]) == "" || tunggu < 0 || tunggu > 12 || aman < 0 || aman > 200 ||
			ambangEDKritis < 0 || ambangED < ambangEDKritis || ambangED > 3650 {
			return nil, fmt.Errorf("%s baris %d tidak valid", nama, i+1)
		}
		out = append(out, ParameterLPLPO{
			Versi: strings.TrimSpace(r[0]), BerlakuSejak: t, WaktuTunggu: tunggu, PengamanPersen: aman,
			AmbangEDHari: ambangED, AmbangEDKritisHari: ambangEDKritis,
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s kosong", nama)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].BerlakuSejak.Before(out[j].BerlakuSejak) })
	for i := 1; i < len(out); i++ {
		if !out[i].BerlakuSejak.After(out[i-1].BerlakuSejak) {
			return nil, fmt.Errorf("%s baris %d: tanggal berlaku harus unik dan berurutan", nama, i+2)
		}
	}
	return out, nil
}

// parameterUntuk memilih parameter yang berlaku pada awal periode.
func parameterUntuk(p []ParameterLPLPO, awal time.Time) (ParameterLPLPO, bool) {
	var pilih ParameterLPLPO
	ok := false
	for _, x := range p {
		if !x.BerlakuSejak.After(awal) {
			pilih, ok = x, true
		}
	}
	return pilih, ok
}

// RekapMutasi adalah jumlah mutasi bertanda (positif masuk, negatif keluar) satu obat.
type RekapMutasi struct {
	KFA, Nama                                         string
	Masuk, KeluarResep, KeluarED, Koreksi, MasukRetur int // di dalam periode
	Sesudah                                           int // sesudah periode
}

// BarisLPLPO adalah satu baris laporan.
type BarisLPLPO struct {
	KFA, Nama                 string
	Awal, Terima, Persediaan  int
	Pakai, Rusak, Koreksi     int
	Sisa, Optimum, Permintaan int
}

// LPLPO adalah laporan satu Puskesmas untuk satu bulan.
type LPLPO struct {
	Unit      string
	Bulan     time.Time // awal bulan (WIB)
	Berjalan  bool      // bulan belum selesai: angka sementara
	Parameter ParameterLPLPO
	Baris     []BarisLPLPO
}

// Galat LPLPO.
var ErrParameterLPLPO = errors.New("parameter LPLPO belum berlaku untuk bulan ini")

// HitungLPLPO menyusun baris laporan dari stok sekarang per obat dan rekap mutasi. Rumus:
// sisa = stok sekarang − mutasi sesudah periode; stok awal = sisa − (masuk + keluar + koreksi + retur dalam periode);
// pemakaian adalah pemakaian bersih: obat keluar untuk resep dikurangi obat layak yang kembali lewat retur rawat inap
// (MASUK_RETUR) pada periode yang sama, jadi bernilai negatif bila retur awal bulan atas penyerahan bulan lalu melebihi
// pemakaian bulan ini (angka bertanda supaya rumus tetap seimbang lintas bulan; perhitungan stok optimum memakai paling kecil 0);
// stok optimum = pemakaian × (1 + waktu tunggu) ditambah stok pengaman (persen, dibulatkan ke atas);
// permintaan = stok optimum − sisa, paling kecil 0.
func HitungLPLPO(sekarang map[string]int, nama map[string]string, rekap []RekapMutasi, p ParameterLPLPO) []BarisLPLPO {
	r := map[string]RekapMutasi{}
	for _, x := range rekap {
		r[x.KFA] = x
		if nama[x.KFA] == "" {
			nama[x.KFA] = x.Nama
		}
	}
	kfa := map[string]bool{}
	for k := range sekarang {
		kfa[k] = true
	}
	for k := range r {
		kfa[k] = true
	}
	out := make([]BarisLPLPO, 0, len(kfa))
	for k := range kfa {
		x := r[k]
		sisa := sekarang[k] - x.Sesudah
		b := BarisLPLPO{KFA: k, Nama: nama[k], Terima: x.Masuk, Pakai: -(x.KeluarResep + x.MasukRetur), Rusak: -x.KeluarED, Koreksi: x.Koreksi, Sisa: sisa}
		b.Awal = sisa - (x.Masuk + x.KeluarResep + x.KeluarED + x.Koreksi + x.MasukRetur)
		b.Persediaan = b.Awal + b.Terima
		kerja := max(b.Pakai, 0) * (1 + p.WaktuTunggu)
		b.Optimum = kerja + (kerja*p.PengamanPersen+99)/100
		b.Permintaan = max(0, b.Optimum-b.Sisa)
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Nama != out[j].Nama {
			return out[i].Nama < out[j].Nama
		}
		return out[i].KFA < out[j].KFA
	})
	return out
}

// AwalBulan mengembalikan awal bulan WIB yang memuat t.
func AwalBulan(t time.Time) time.Time {
	y, m, _ := t.In(loket.WIB).Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, loket.WIB)
}

// LPLPO menyusun laporan bulan yang dimulai pada awal (awal bulan WIB).
func (s *Store) LPLPO(ctx context.Context, unit string, awal time.Time) (LPLPO, error) {
	awal = AwalBulan(awal)
	akhir := awal.AddDate(0, 1, 0)
	lap := LPLPO{Unit: unit, Bulan: awal, Berjalan: s.Now().Before(akhir)}
	p, ok := parameterUntuk(s.Param, awal)
	if !ok {
		return lap, ErrParameterLPLPO
	}
	lap.Parameter = p
	s.mu.Lock()
	sekarang, nama := map[string]int{}, map[string]string{}
	for _, b := range s.stok[unit] {
		sekarang[b.KFA] += b.Jumlah
		nama[b.KFA] = b.Nama
	}
	pg := s.simpan
	var rekap []RekapMutasi
	if pg == nil {
		idx := map[string]int{}
		for _, m := range s.mutasi {
			if m.Unit != unit || m.Waktu.Before(awal) {
				continue
			}
			i, ada := idx[m.KFA]
			if !ada {
				i = len(rekap)
				idx[m.KFA] = i
				rekap = append(rekap, RekapMutasi{KFA: m.KFA, Nama: m.Nama})
			}
			x := &rekap[i]
			if !m.Waktu.Before(akhir) {
				x.Sesudah += m.Jumlah
				continue
			}
			switch m.Jenis {
			case JenisMasuk:
				x.Masuk += m.Jumlah
			case JenisKeluarResep:
				x.KeluarResep += m.Jumlah
			case JenisKeluarED:
				x.KeluarED += m.Jumlah
			case JenisMasukRetur:
				x.MasukRetur += m.Jumlah
			case JenisPindah:
				// perpindahan antarlokasi: jumlahnya nol untuk Puskesmas
			case JenisKoreksi:
				x.Koreksi += m.Jumlah
			}
		}
	}
	s.mu.Unlock()
	if pg != nil {
		var err error
		if rekap, err = pg.RekapMutasi(ctx, unit, awal, akhir); err != nil {
			return lap, fmt.Errorf("rekap mutasi: %w", err)
		}
	}
	lap.Baris = HitungLPLPO(sekarang, nama, rekap, p)
	return lap, nil
}
