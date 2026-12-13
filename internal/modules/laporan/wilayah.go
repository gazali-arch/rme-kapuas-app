package laporan

import (
	"log"
	"net/http"
)

// Rekap wilayah: ringkasan berjenjang. Puskesmas melihat baris per desa wilayah kerja ditambah pasien luar wilayah;
// Dinkes (lingkup kabupaten) melihat baris per Puskesmas. Baris JUMLAH dihitung dari mesin yang sama untuk lingkup
// atasnya, sehingga selalu sama dengan penjumlahan baris.

// BarisWilayah adalah satu baris rekap wilayah.
type BarisWilayah struct {
	Nama, Lingkup                            string
	Kunjungan, Selesai, KasusBaru, KasusLama int
	Rujuk                                    int
	Tutup                                    Kunci // status tutup buku (lingkup kabupaten)
}

func (h *Handler) rekapBaris(nama string, l Lingkup, bulan string) BarisWilayah {
	awal := bulanLaporan(bulan, h.rj.Lk.Now())
	b := BarisWilayah{Nama: nama, Lingkup: l.Kode}
	for _, x := range h.kunjungan(l, awal, awal.AddDate(0, 1, 0)) {
		b.Kunjungan++
		e := h.rj.Get(x.K.ID)
		if !e.Selesai {
			continue
		}
		b.Selesai++
		if e.Fields["rtl"] == "Rujuk ke FKRTL" || e.Fields["rtl"] == "Rujuk ke rawat inap" {
			b.Rujuk++
		}
	}
	for _, x := range h.HitungForm(h.f11(), l, awal).Baris {
		jb := x.JumlahBaru()
		b.KasusBaru += jb[0] + jb[1]
		b.KasusLama += x.Lama[0] + x.Lama[1]
	}
	return b
}

type wilayahPage struct {
	pageBase
	Lingkup        Lingkup
	Lingkups       []PilihanLingkup
	Kab            bool
	Baris          []BarisWilayah
	Jumlah         BarisWilayah
	Bulan, Periode string
	Pilihan        []struct{ Nilai, Label string }
}

func (h *Handler) wilayah(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Rekap wilayah")
	b.Tab = BagianPMK
	awal := bulanLaporan(r.URL.Query().Get("bulan"), b.Now)
	d := wilayahPage{pageBase: b, Bulan: awal.Format("2006-01"), Periode: periode(awal), Pilihan: h.pilihanBulan(b.Now)}
	d.Lingkup, d.Lingkups = h.lingkup(r, b.Unit)
	if d.Lingkup.Kode == "kab" {
		d.Kab = true
		for _, u := range h.rj.Lk.Units {
			x := h.rekapBaris(u.Nama, SatuUnit(u), d.Bulan)
			x.Tutup = h.StatusPeriode(r.Context(), u, awal, b.Now)
			d.Baris = append(d.Baris, x)
		}
		d.Jumlah = h.rekapBaris("Kabupaten Kapuas", d.Lingkup, d.Bulan)
	} else {
		u := b.Unit
		for _, desa := range h.DesaWilayah(u) {
			d.Baris = append(d.Baris, h.rekapBaris(desa, Lingkup{Kode: "desa:" + desa, Units: d.Lingkup.Units, Desa: desa}, d.Bulan))
		}
		d.Baris = append(d.Baris, h.rekapBaris("Luar wilayah kerja", Lingkup{Kode: "luar", Units: d.Lingkup.Units, Luar: true}, d.Bulan))
		d.Lingkup = SatuUnit(u)
		d.Jumlah = h.rekapBaris(u.Nama, d.Lingkup, d.Bulan)
	}
	if err := h.r.Render(w, http.StatusOK, "laporan_wilayah", "layout", d); err != nil {
		log.Printf("render laporan_wilayah: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}
