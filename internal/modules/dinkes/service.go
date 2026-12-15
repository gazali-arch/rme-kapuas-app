package dinkes

import (
	"context"
	"sort"
	"strconv"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/integrations/satusehat"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

var namaBulan = [...]string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

func namaPeriode(t time.Time) string { return namaBulan[t.Month()] + " " + strconv.Itoa(t.Year()) }

// PilihanBulan adalah satu pilihan bulan pada layar tutup buku.
type PilihanBulan struct{ Nilai, Label string }

// pilihanBulan menyusun pilihan dari bulan berjalan mundur sebanyak laporan.JendelaBulan. Data kunjungan yang termuat
// hanya mencakup jendela itu, sehingga bulan yang lebih lama tidak ditawarkan: ringkasan yang dihitung dari data
// sebagian akan menyesatkan.
func pilihanBulan(now time.Time) []PilihanBulan {
	ini := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	out := make([]PilihanBulan, 0, laporan.JendelaBulan)
	for i := 0; i < laporan.JendelaBulan; i++ {
		t := ini.AddDate(0, -i, 0)
		out = append(out, PilihanBulan{Nilai: t.Format("2006-01"), Label: namaPeriode(t)})
	}
	return out
}

// bulanDipilih membaca ?bulan=YYYY-MM. Nilai di luar jendela atau tidak sah memakai bulan lalu (bulan yang sedang
// ditutup), sama dengan layar laporan Puskesmas.
func bulanDipilih(q string, now time.Time) time.Time {
	now = now.In(loket.WIB)
	ini := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	if t, err := time.ParseInLocation("2006-01", q, loket.WIB); err == nil && !t.After(ini) && !t.Before(ini.AddDate(0, -(laporan.JendelaBulan-1), 0)) {
		return t
	}
	return ini.AddDate(0, -1, 0)
}

// BarisTutup adalah status tutup buku satu Puskesmas.
type BarisTutup struct {
	Unit   loket.Unit
	Status string // LIVE_DRAFT, VERIFIED_ON_TIME, atau AUTO_LOCKED_SYSTEM
	Oleh   string
	Waktu  time.Time
	Batas  time.Time
	// Dibuka berisi pembukaan sementara yang sedang berlaku (nil bila tidak ada). Snapshot resmi tidak berubah.
	Dibuka *laporan.Pembukaan
}

// RingkasTutup menghitung Puskesmas menurut status tutup buku.
type RingkasTutup struct{ Disahkan, Otomatis, Draf int }

// susunTutup mengambil status tutup buku seluruh Puskesmas untuk bulan awal. Urutan mengikuti daftar Puskesmas.
func (h *Handler) susunTutup(ctx context.Context, awal, now time.Time) ([]BarisTutup, RingkasTutup) {
	var rg RingkasTutup
	out := make([]BarisTutup, 0, len(h.lk.Units))
	for _, u := range h.lk.Units {
		b := BarisTutup{Unit: u, Status: laporan.StatusDraft, Batas: laporan.BatasSahkan(awal)}
		if h.Tutup != nil {
			k := h.Tutup.StatusPeriode(ctx, u, awal, now)
			b.Status, b.Oleh, b.Waktu = k.Status, k.Oleh, k.Waktu
		}
		if h.Buka != nil {
			if pb, ada := h.Buka.Aktif(u.ID, awal.Format("2006-01"), now); ada {
				b.Dibuka = &pb
			}
		}
		switch b.Status {
		case laporan.StatusDisahkan:
			rg.Disahkan++
		case laporan.StatusOtomatis:
			rg.Otomatis++
		default:
			b.Status = laporan.StatusDraft
			rg.Draf++
		}
		out = append(out, b)
	}
	return out, rg
}

// BarisSinkron adalah jumlah pekerjaan antrean SATUSEHAT satu Puskesmas menurut status. Tanpa isi payload.
type BarisSinkron struct {
	Unit                                                                        loket.Unit
	Menunggu, MenungguKonfigurasi, GagalSementara, Berhasil, DeadLetter, Jumlah int
}

// susunSinkron mengumpulkan jumlah antrean per Puskesmas. Puskesmas dengan antrean macet (DEAD_LETTER, lalu
// GAGAL_SEMENTARA) tampil paling atas; urutan selanjutnya mengikuti daftar Puskesmas. Puskesmas tanpa pekerjaan tetap
// tercantum dengan 0.
func (h *Handler) susunSinkron() ([]BarisSinkron, BarisSinkron) {
	var total BarisSinkron
	out := make([]BarisSinkron, 0, len(h.lk.Units))
	for _, u := range h.lk.Units {
		b := BarisSinkron{Unit: u}
		if h.Antrean != nil {
			m := h.Antrean.Ringkas(u.ID)
			b.Menunggu = m[satusehat.StatusMenunggu]
			b.MenungguKonfigurasi = m[satusehat.StatusMenungguKonfigurasi]
			b.GagalSementara = m[satusehat.StatusGagalSementara]
			b.Berhasil = m[satusehat.StatusBerhasil]
			b.DeadLetter = m[satusehat.StatusDeadLetter]
		}
		b.Jumlah = b.Menunggu + b.MenungguKonfigurasi + b.GagalSementara + b.Berhasil + b.DeadLetter
		total.Menunggu += b.Menunggu
		total.MenungguKonfigurasi += b.MenungguKonfigurasi
		total.GagalSementara += b.GagalSementara
		total.Berhasil += b.Berhasil
		total.DeadLetter += b.DeadLetter
		total.Jumlah += b.Jumlah
		out = append(out, b)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].DeadLetter != out[j].DeadLetter {
			return out[i].DeadLetter > out[j].DeadLetter
		}
		return out[i].GagalSementara > out[j].GagalSementara
	})
	return out, total
}
