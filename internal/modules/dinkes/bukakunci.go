package dinkes

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Buka kunci tutup buku (PRD 4.D.7): hanya Admin A-Dinkes (peran dinkes_bidang dengan bidang "admin"), dengan alasan wajib,
// jangka waktu terbatas (1 sampai 7 hari), dan tercatat di jejak aktivitas. Snapshot resmi tidak berubah.

// BidangAdmin adalah ruang lingkup bidang Admin A-Dinkes.
const BidangAdmin = "admin"

// BidangPerencanaan adalah ruang lingkup bidang perencanaan.
const BidangPerencanaan = "perencanaan"

// SumberPembukaan menyimpan pembukaan sementara laporan terkunci (dipenuhi *laporan.StorePembukaan).
type SumberPembukaan interface {
	Aktif(unit, periode string, now time.Time) (laporan.Pembukaan, bool)
	Buka(ctx context.Context, unit, periode, alasan string, hari int, oleh string, now time.Time) (laporan.Pembukaan, error)
	Tutup(ctx context.Context, unit, periode, oleh string, now time.Time) error
	Daftar(batas int) []laporan.Pembukaan
}

// ErrBukaBukanAdmin menandai petugas yang bukan Admin A-Dinkes.
var ErrBukaBukanAdmin = errors.New("hanya Admin A-Dinkes yang dapat membuka kunci laporan")

// ErrBukaUnit menandai Puskesmas yang tidak dikenal.
var ErrBukaUnit = errors.New("pilih Puskesmas")

func pesanBuka(err error) string {
	for _, aman := range []error{laporan.ErrBukaPeriode, laporan.ErrBukaAlasan, laporan.ErrBukaHari, laporan.ErrBukaDraf, laporan.ErrSudahDibuka, laporan.ErrTidakDibuka, ErrBukaUnit, ErrBukaBukanAdmin} {
		if errors.Is(err, aman) {
			m := aman.Error()
			return strings.ToUpper(m[:1]) + m[1:] + "."
		}
	}
	log.Printf("dinkes: buka kunci: %v", err)
	return "Perubahan belum tersimpan karena gangguan. Coba lagi."
}

func (h *Handler) adminDinkes(r *http.Request) bool { return bidangSesi(r) == BidangAdmin }

// unitByID mengembalikan Puskesmas menurut ID (tanpa fallback ke Puskesmas lain).
func (h *Handler) unitByID(id string) (loket.Unit, bool) {
	for _, u := range h.lk.Units {
		if u.ID == id {
			return u, true
		}
	}
	return loket.Unit{}, false
}

func (h *Handler) bukaKunci(w http.ResponseWriter, r *http.Request) {
	h.ubahKunci(w, r, "UNLOCK_REPORT_PERIOD", func(u loket.Unit, bulan time.Time, now time.Time) error {
		if h.Tutup == nil || h.Tutup.StatusPeriode(r.Context(), u, bulan, now).Status == laporan.StatusDraft {
			return laporan.ErrBukaDraf
		}
		hari, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("hari")))
		if err != nil {
			return laporan.ErrBukaHari
		}
		_, err = h.Buka.Buka(r.Context(), u.ID, bulan.Format("2006-01"), r.PostFormValue("alasan"), hari, namaPetugas(r), now)
		if err != nil {
			return fmt.Errorf("buka kunci: %w", err)
		}
		return nil
	})
}

func (h *Handler) tutupKembali(w http.ResponseWriter, r *http.Request) {
	h.ubahKunci(w, r, "RELOCK_REPORT_PERIOD", func(u loket.Unit, bulan time.Time, now time.Time) error {
		return h.Buka.Tutup(r.Context(), u.ID, bulan.Format("2006-01"), namaPetugas(r), now)
	})
}

// ubahKunci memeriksa Admin A-Dinkes, Puskesmas, dan bulan, menjalankan aksi, mencatat jejak, lalu kembali ke layar tutup buku.
func (h *Handler) ubahKunci(w http.ResponseWriter, r *http.Request, aksi string, f func(u loket.Unit, bulan, now time.Time) error) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	if !h.adminDinkes(r) {
		// Target hanya dari nilai tervalidasi: unit dikenal dan bulan berformat 2006-01; selain itu "unit tidak sah"
		// atau "bulan tidak sah". Input form mentah tidak pernah masuk jejak. FacilityID hanya unit yang dikenal.
		denda, okUnit := h.unitByID(r.PostFormValue("unit"))
		unitT, bulanT := "unit tidak sah", "bulan tidak sah"
		if okUnit {
			unitT = denda.ID
		}
		if t, err := time.ParseInLocation("2006-01", r.PostFormValue("bulan"), loket.WIB); err == nil && t.Format("2006-01") == r.PostFormValue("bulan") {
			bulanT = t.Format("2006-01")
		}
		h.catatUnit(r, denda.ID, "DENIED "+aksi, unitT+" "+bulanT)
		http.Error(w, ErrBukaBukanAdmin.Error()+".", http.StatusForbidden)
		return
	}
	now := h.lk.Now()
	bulan := bulanDipilih(r.PostFormValue("bulan"), now)
	gagal := func(err error) {
		p := h.halamanTutup(r, bulan)
		p.Pesan = pesanBuka(err)
		h.render422(w, "dinkes_tutupbuku", p)
	}
	u, ok := h.unitByID(r.PostFormValue("unit"))
	switch {
	case h.Buka == nil:
		gagal(errors.New("pembukaan belum tersedia"))
	case !ok:
		gagal(ErrBukaUnit)
	case bulan.Format("2006-01") != r.PostFormValue("bulan"):
		gagal(laporan.ErrBukaPeriode)
	default:
		if err := f(u, bulan, now); err != nil {
			gagal(err)
			return
		}
		// alasan tersimpan pada pembukaan, bukan di jejak
		h.catatUnit(r, u.ID, aksi, u.ID+" "+bulan.Format("2006-01"))
		http.Redirect(w, r, Awalan+"/tutup-buku?bulan="+bulan.Format("2006-01")+"&ok=1", http.StatusSeeOther) // #nosec G710 -- tujuan tetap di /dinkes, bulan dibentuk ulang dari tanggal sah
	}
}

// halamanTutup menyusun halaman tutup buku untuk bulan tertentu (dipakai GET dan penampilan galat POST).
func (h *Handler) halamanTutup(r *http.Request, bulan time.Time) page {
	p := h.base(r, "Tutup Buku 26 Puskesmas", "tutup-buku")
	p.Bulan, p.BulanNama, p.Pilihan = bulan.Format("2006-01"), namaPeriode(bulan), pilihanBulan(p.Now)
	p.Tutup, p.RingkasTb = h.susunTutup(r.Context(), bulan, p.Now)
	p.AdminBuka = h.adminDinkes(r)
	if h.Buka != nil {
		p.Pembukaan = h.Buka.Daftar(20)
	}
	return p
}
