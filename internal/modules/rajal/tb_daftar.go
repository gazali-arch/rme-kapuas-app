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
	BolehHIV bool // pemakai berhak atas status HIV pada baris ini (tidak ditampilkan ke templat)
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

// BarisPasienTB menyaring kunjungan yang memuat diagnosis TB atau bagian TB yang diisi. boleh menentukan per
// kunjungan apakah pemakai berhak atas status HIV: bila tidak, isian status HIV tidak dihitung sebagai isian TB (kunjungan
// yang hanya berisi status HIV tidak ikut daftar) dan kolom HIV dikosongkan. boleh nil berarti berhak.
func (s *Store) BarisPasienTB(baris []loket.Baris, boleh func(loket.Baris, Encounter) bool) []BarisTB {
	var out []BarisTB
	for _, b := range baris {
		e := s.Get(b.K.ID)
		hiv := boleh == nil || boleh(b, e)
		if !DxTB(e.Dx) && !TBTerisiAkses(e.Fields, hiv) {
			continue
		}
		r := BarisTB{B: b, Klasif: e.Fields["tb_klasifikasi"], TCM: e.Fields["tb_hasil_tcm"], BTA: e.Fields["tb_hasil_bta"],
			SITB: e.Fields["tb_sitb"] == "ya", BolehHIV: hiv}
		if hiv {
			r.HIV = e.Fields["tb_hiv"]
		}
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
		bolehBaris := func(row loket.Baris, e Encounter) bool { return h.bolehHIVReq(r, row, e) }
		hivTampil := false
		for _, x := range h.s.BarisPasienTB(h.s.Lk.KunjunganPeriode(b.Unit, dari, sampai.AddDate(0, 0, 1)), bolehBaris) {
			if !h.bolehKunjungan(r, x.B.K) {
				continue
			}
			hivTampil = hivTampil || x.BolehHIV
			if !x.SITB {
				d.BelumSITB++
			}
			d.Baris = append(d.Baris, x)
		}
		pelaku := h.oleh(r)
		h.s.Lk.Catat(pelaku, "VIEW daftar pasien TB", b.Unit.ID)
		// Kolom status HIV tampil bagi yang berhak: satu entri tanpa isi, diredam seperti VIEW sensitif lain.
		if hivTampil {
			id := pelaku.UserID
			if id == "" {
				id = pelaku.Username
			}
			if h.redamView.perlu("daftarTB|" + id + "|" + b.Unit.ID + "|HIV") {
				h.s.Lk.Catat(pelaku, "VIEW daftar pasien TB, kolom status HIV", b.Unit.ID)
			}
		}
	}
	status := http.StatusOK
	if d.Galat != "" {
		status = http.StatusUnprocessableEntity
	}
	h.render(w, status, "rajal_tb", "layout", d)
}
