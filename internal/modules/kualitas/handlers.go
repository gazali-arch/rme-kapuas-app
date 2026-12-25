package kualitas

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sort"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/posyandu"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// Handler melayani halaman kualitas data individu (izin laporan, awalan /rme/laporan).
type Handler struct {
	cfg    config.Config
	r      *web.Renderer
	lk     *loket.Store
	pos    *posyandu.Store
	ambang Ambang
	// Audit, bila diisi, membuat tampilan penuh (No. RM per individu) gagal-tertutup bila jejak tidak tertulis.
	Audit audit.Pencatat
}

// New membuat Handler. pos boleh nil (tanpa catatan e-Posyandu).
func New(cfg config.Config, r *web.Renderer, lk *loket.Store, pos *posyandu.Store, a Ambang) *Handler {
	return &Handler{cfg: cfg, r: r, lk: lk, pos: pos, ambang: a}
}

// Routes mendaftarkan rute.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/laporan/kualitas-data", h.halaman)
}

type pilihanBulan struct{ Nilai, Label string }

var namaBulan = [...]string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

func labelBulan(t time.Time) string { return fmt.Sprintf("%s %d", namaBulan[t.Month()], t.Year()) }

func bulan(q string, now time.Time) (awal, akhir time.Time, pil []pilihanBulan) {
	now = now.In(loket.WIB)
	ini := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB)
	awal = ini
	for i := 0; i < 12; i++ {
		t := ini.AddDate(0, -i, 0)
		pil = append(pil, pilihanBulan{t.Format("2006-01"), labelBulan(t)})
		if t.Format("2006-01") == q {
			awal = t
		}
	}
	return awal, awal.AddDate(0, 1, 0), pil
}

type page struct {
	web.Base
	WS      *workspace.Workspace
	All     []*workspace.Workspace
	Unit    loket.Unit
	Now     time.Time
	Periode string
	Bulan   string
	Pilihan []pilihanBulan
	H       Hasil
	Ambang  Ambang
	// Masalah dikelompokkan per individu untuk tabel perbaikan.
	Perbaikan []barisPerbaikan
	Boleh     bool // peran aktif boleh membuka data pasien di Loket
	// Agregat dipakai peran lingkup kabupaten (Dinkes): per jenis temuan, tanpa No. RM.
	Agregat []barisAgregat
	Kab     bool
}

type barisAgregat struct {
	Dimensi, Jenis string
	Jumlah         int
}

// lingkupKab: peran lingkup kabupaten (Dinkes) tanpa izin identitas hanya melihat agregat tanpa No. RM.
// Tanpa sesi dianggap agregat (fail-closed) agar No. RM tidak pernah tampil tanpa peran yang jelas.
// Yang dinilai tetap satu unit (auth.UnitID); "agregat" hanya menunjuk bentuk tampilan.
func lingkupKab(r *http.Request) bool {
	sess, ok := auth.FromContext(r.Context())
	if !ok {
		return true
	}
	return auth.Boleh(sess.Aktif.Peran, auth.IzinLaporanKab) && !auth.Boleh(sess.Aktif.Peran, auth.IzinIdentitas)
}

type barisPerbaikan struct {
	PasienID, NoRM string
	Uraian         []string
}

// Kumpulkan menyusun individu yang mendapat layanan di unit pada [dari, sampai).
func Kumpulkan(lk *loket.Store, pos *posyandu.Store, u loket.Unit, dari, sampai time.Time) []Individu {
	idx := map[string]int{}
	var xs []Individu
	ambil := func(pid string) *Individu {
		if i, ok := idx[pid]; ok {
			return &xs[i]
		}
		p, ok := lk.PasienByID(pid)
		if !ok {
			return nil
		}
		idx[pid] = len(xs)
		xs = append(xs, Individu{P: p})
		return &xs[len(xs)-1]
	}
	for _, b := range lk.KunjunganPeriode(u, dari, sampai) {
		if x := ambil(b.K.PasienID); x != nil {
			x.Layanan = append(x.Layanan, b.K.Daftar)
		}
	}
	if pos != nil {
		for _, c := range pos.CatatanUnit(u.ID, dari, sampai) {
			if x := ambil(c.PasienID); x != nil {
				x.Layanan = append(x.Layanan, c.Waktu)
				if c.Kelompok == posyandu.Balita {
					x.UkurBalita = append(x.UkurBalita, c.Waktu)
				}
			}
		}
	}
	return xs
}

func (h *Handler) halaman(w http.ResponseWriter, r *http.Request) {
	u := h.lk.UnitByID(auth.UnitID(r))
	d := page{
		Base: web.Base{Version: h.cfg.Version, Title: "Kualitas data individu", Staging: h.cfg.Staging(), TimeoutMS: h.cfg.FragmentTimeoutMS, Fokus: true},
		WS:   workspace.BySlug("rme"), All: workspace.Catalog, Unit: u, Now: h.lk.Now(), Ambang: h.ambang,
	}
	auth.IsiBase(r.Context(), &d.Base)
	if sess, ok := auth.FromContext(r.Context()); ok {
		d.Boleh = auth.Boleh(sess.Aktif.Peran, auth.IzinIdentitas)
	}
	awal, akhir, pil := bulan(r.URL.Query().Get("bulan"), d.Now)
	d.Periode, d.Bulan, d.Pilihan = labelBulan(awal), awal.Format("2006-01"), pil
	d.H = Nilai(Kumpulkan(h.lk, h.pos, u, awal, akhir), h.ambang, d.Now)
	kab := lingkupKab(r)
	tampilan := "penuh"
	if kab {
		tampilan = "agregat"
	}
	// Target jejak: id unit yang dinilai, bentuk tampilan, dan bulan saja (tanpa No. RM, nama, atau NIK).
	aksi, target := "VIEW laporan kualitas data", u.ID+" tampilan="+tampilan+" "+d.Bulan
	switch {
	case !kab && h.Audit != nil:
		// Tampilan penuh memuat No. RM per individu: gagal-tertutup (keputusan Zali no. 31).
		if err := audit.CatatKeras(context.WithoutCancel(r.Context()), h.Audit, pelakuUnit(r, u.ID), aksi, target, h.lk.Now()); err != nil {
			log.Printf("jejak aktivitas tidak tercatat, permintaan dibatalkan: %v", err)
			http.Error(w, audit.PesanGagalKeras, http.StatusInternalServerError)
			return
		}
	default:
		h.lk.Catat(pelakuUnit(r, u.ID), aksi, target)
	}
	if kab {
		d.Kab = true
		agg := map[[2]string]*barisAgregat{}
		for _, m := range d.H.Masalah {
			k := [2]string{m.Dimensi, m.JenisTemuan()}
			if agg[k] == nil {
				agg[k] = &barisAgregat{Dimensi: m.Dimensi, Jenis: m.JenisTemuan()}
			}
			agg[k].Jumlah++
		}
		for _, b := range agg {
			d.Agregat = append(d.Agregat, *b)
		}
		sort.Slice(d.Agregat, func(i, j int) bool {
			if d.Agregat[i].Dimensi != d.Agregat[j].Dimensi {
				return d.Agregat[i].Dimensi < d.Agregat[j].Dimensi
			}
			return d.Agregat[i].Jenis < d.Agregat[j].Jenis
		})
		d.H.Masalah = nil
	}
	per := map[string]*barisPerbaikan{}
	for _, m := range d.H.Masalah {
		b, ok := per[m.PasienID]
		if !ok {
			b = &barisPerbaikan{PasienID: m.PasienID, NoRM: m.NoRM}
			per[m.PasienID] = b
		}
		b.Uraian = append(b.Uraian, m.Uraian)
	}
	for _, b := range per {
		d.Perbaikan = append(d.Perbaikan, *b)
	}
	sort.Slice(d.Perbaikan, func(i, j int) bool { return d.Perbaikan[i].NoRM < d.Perbaikan[j].NoRM })
	w.Header().Set("Cache-Control", "no-store")
	if err := h.r.Render(w, http.StatusOK, "laporan_kualitas", "layout", d); err != nil {
		log.Printf("render laporan_kualitas: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

// pelakuUnit membentuk pelaku jejak dengan FacilityID = unit yang datanya dinilai, bukan cookie mentah.
func pelakuUnit(r *http.Request, unitID string) audit.Pelaku {
	p := auth.PelakuDari(r, "laporan")
	p.FacilityID = unitID
	return p
}
