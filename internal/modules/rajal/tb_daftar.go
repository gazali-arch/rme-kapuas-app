package rajal

import (
	"net/http"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Daftar pasien TB yang berkunjung ke Puskesmas. RME hanya pencatat sementara; pencatatan resmi kasus TB dilakukan
// pengelola program di SITB, sehingga daftar ini membantu petugas menyalin kunjungan yang belum ditandai tercatat di SITB.
// Data TB sensitif (AGENTS 3.2): hanya peran pemeriksa (IzinPeriksa), terbatas pada Puskesmas sendiri, dan setiap
// pembukaan daftar dicatat pada audit.

// BarisTB adalah satu kunjungan terduga atau pasien TB pada daftar.
type BarisTB struct {
	B        loket.Baris
	Dx       string // diagnosis TB pertama, kosong bila hanya bagian TB yang diisi
	Klasif   string
	TCM, BTA string
	HIV      string
	SITB     bool
}

type tbDaftarPage struct {
	pageBase
	Dari, Sampai string // YYYY-MM-DD (sampai inklusif)
	Baris        []BarisTB
	BelumSITB    int
	Galat        string
}

// batasRentangTB membatasi rentang daftar agar tetap ringan (dalam hari).
const batasRentangTB = 366

func tglIsian(s string, bawaan time.Time) (time.Time, bool) {
	if s == "" {
		return bawaan, true
	}
	t, err := time.ParseInLocation("2006-01-02", s, loket.WIB)
	return t, err == nil
}

// BarisPasienTB menyaring kunjungan yang memuat diagnosis TB atau bagian TB yang diisi.
func (s *Store) BarisPasienTB(baris []loket.Baris) []BarisTB {
	var out []BarisTB
	for _, b := range baris {
		e := s.Get(b.K.ID)
		if !DxTB(e.Dx) && !TBTerisi(e.Fields) {
			continue
		}
		r := BarisTB{B: b, Klasif: e.Fields["tb_klasifikasi"], TCM: e.Fields["tb_hasil_tcm"], BTA: e.Fields["tb_hasil_bta"],
			HIV: e.Fields["tb_hiv"], SITB: e.Fields["tb_sitb"] == "ya"}
		for _, d := range e.Dx {
			if DxTB([]Dx{d}) {
				r.Dx = d.Kode + " " + d.Display
				break
			}
		}
		out = append(out, r)
	}
	return out
}

func (h *Handler) daftarTB(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Pasien TB")
	b.Tab = "tb"
	hari := b.Now.In(loket.WIB)
	awalBulan := time.Date(hari.Year(), hari.Month(), 1, 0, 0, 0, 0, loket.WIB)
	d := tbDaftarPage{pageBase: b}
	dari, ok1 := tglIsian(r.URL.Query().Get("dari"), awalBulan)
	sampai, ok2 := tglIsian(r.URL.Query().Get("sampai"), time.Date(hari.Year(), hari.Month(), hari.Day(), 0, 0, 0, 0, loket.WIB))
	switch {
	case !ok1 || !ok2:
		d.Galat = "Tanggal tidak dapat dibaca. Gunakan format tahun-bulan-tanggal."
		dari, sampai = awalBulan, awalBulan
	case sampai.Before(dari):
		d.Galat = "Tanggal akhir tidak boleh sebelum tanggal awal."
		dari, sampai = awalBulan, awalBulan
	case sampai.Sub(dari) > batasRentangTB*24*time.Hour:
		d.Galat = "Rentang tanggal paling lama 366 hari."
		dari, sampai = awalBulan, awalBulan
	}
	d.Dari, d.Sampai = dari.Format("2006-01-02"), sampai.Format("2006-01-02")
	if d.Galat == "" {
		for _, x := range h.s.BarisPasienTB(h.s.Lk.KunjunganPeriode(b.Unit, dari, sampai.AddDate(0, 0, 1))) {
			if !h.bolehKunjungan(r, x.B.K) {
				continue
			}
			if !h.bolehHIVReq(r, x.B, h.s.Get(x.B.K.ID)) {
				x.HIV = "" // kolom status HIV disamarkan: sama dengan sel kosong
			}
			if !x.SITB {
				d.BelumSITB++
			}
			d.Baris = append(d.Baris, x)
		}
		h.s.Lk.Catat(h.oleh(r), "VIEW daftar pasien TB", b.Unit.ID)
	}
	status := http.StatusOK
	if d.Galat != "" {
		status = http.StatusUnprocessableEntity
	}
	h.render(w, status, "rajal_tb", "layout", d)
}
