package laporan

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/reporting"
)

// Dasbor Kepala Puskesmas: angka agregat unit (tanpa identitas pasien) dari modul yang sudah ada. Bagian yang gagal
// dibaca ditampilkan sebagai "belum tersedia", tidak menggagalkan seluruh dasbor.

// RingkasStok membaca jumlah peringatan stok obat unit (dipasok modul Apotek): batch kedaluwarsa, ED kritis, dan
// obat di bawah stok pengaman.
type RingkasStok func(ctx context.Context, unit string) (kedaluwarsa, kritis, menipis int, err error)

// RingkasRetribusi membaca penerimaan retribusi unit pada satu tanggal (dipasok modul Loket): total LUNAS rupiah dan
// jumlah kuitansi sah.
type RingkasRetribusi func(u loket.Unit, tanggal time.Time) (total, kuitansi int, ok bool)

// BarisPoli adalah kunjungan hari ini pada satu poli.
type BarisPoli struct {
	Nama                                string
	Total, Menunggu, Diperiksa, Selesai int
}

// Dasbor adalah isi dasbor satu unit.
type Dasbor struct {
	HariIni, Menunggu, Diperiksa, Selesai int
	Umum, BPJS                            int
	Sakit, Sehat, CKG, Lainnya            int
	Poli                                  []BarisPoli
	BulanIni, BulanSelesai                int
	Teratas                               []BarisPeringkat
	TotalKasus                            int
	StokAda                               bool
	StokKedaluwarsa, StokKritis, Menipis  int
	RetribusiAda                          bool
	Retribusi, Kuitansi                   int
}

// HitungDasbor menyusun dasbor unit pada waktu now.
func (h *Handler) HitungDasbor(ctx context.Context, u loket.Unit, now time.Time) Dasbor {
	var d Dasbor
	now = now.In(loket.WIB)
	hari := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loket.WIB)
	poli := map[string]*BarisPoli{}
	var urut []string
	for _, b := range h.rj.Lk.KunjunganPeriode(u, hari, hari.AddDate(0, 0, 1)) {
		d.HariIni++
		p := poli[b.K.PoliKode]
		if p == nil {
			p = &BarisPoli{Nama: b.Poli.Nama}
			poli[b.K.PoliKode] = p
			urut = append(urut, b.K.PoliKode)
		}
		p.Total++
		switch b.K.Status {
		case "SELESAI":
			d.Selesai++
			p.Selesai++
		case "DIPERIKSA":
			d.Diperiksa++
			p.Diperiksa++
		default:
			d.Menunggu++
			p.Menunggu++
		}
		if b.K.Penjamin == "BPJS" {
			d.BPJS++
		} else {
			d.Umum++
		}
		switch b.K.Jenis {
		case "Sakit":
			d.Sakit++
		case "Sehat":
			d.Sehat++
		case "CKG":
			d.CKG++
		default:
			d.Lainnya++
		}
	}
	for _, k := range urut {
		d.Poli = append(d.Poli, *poli[k])
	}
	awal := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	for _, b := range h.rj.Lk.KunjunganPeriode(u, awal, awal.AddDate(0, 1, 0)) {
		d.BulanIni++
		if h.rj.Get(b.K.ID).Selesai {
			d.BulanSelesai++
		}
	}
	baris, l := h.peringkat(SatuUnit(u), awal)
	if len(baris) > 5 {
		baris = baris[:5]
	}
	d.Teratas, d.TotalKasus = baris, reporting.TotalKasus(l)
	if h.Stok != nil {
		ed, kritis, menipis, err := h.Stok(ctx, u.ID)
		if err != nil {
			log.Printf("dasbor stok %s: %v", u.ID, err)
		} else {
			d.StokAda, d.StokKedaluwarsa, d.StokKritis, d.Menipis = true, ed, kritis, menipis
		}
	}
	if h.Retribusi != nil {
		d.Retribusi, d.Kuitansi, d.RetribusiAda = h.Retribusi(u, hari)
	}
	return d
}

type dasborPage struct {
	pageBase
	D Dasbor
	// BulanIni adalah YYYY-MM bulan berjalan (WIB) untuk tautan ke Formulir 11 dan 14, yang bawaannya bulan lalu.
	BulanIni string
}

func (h *Handler) dasbor(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Dasbor Kepala Puskesmas")
	b.Tab = "dasbor"
	d := dasborPage{pageBase: b, D: h.HitungDasbor(r.Context(), b.Unit, b.Now), BulanIni: awalBulanIni(b.Now).Format("2006-01")}
	if err := h.r.Render(w, http.StatusOK, "laporan_dasbor", "layout", d); err != nil {
		log.Printf("render laporan_dasbor: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}
