package apotek

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Resep rawat inap: dokter menulis permintaan obat di rawat inap (ranap.PermintaanObat); Apotek menelaah dan menyerahkannya
// dengan alur yang sama seperti resep rawat jalan (telaah, FEFO, mutasi stok). Kunci penyerahan adalah ranap.KunciSerah
// (R-0001/O1), bukan ID kunjungan. Setelah stok terpotong, permintaan ditandai DISERAHKAN di rawat inap.

// SetRanap memasang penyimpan rawat inap. nil: antrean dan layar resep rawat inap tidak aktif.
func (h *Handler) SetRanap(s *ranap.Store) { h.ranap = s }

// BarisAntreanRanap adalah satu permintaan obat rawat inap di antrean Apotek.
type BarisAntreanRanap struct {
	A     ranap.AntreanObat
	P     loket.Pasien
	Serah *Penyerahan
}

type ranapResepPage struct {
	pageBase
	A        ranap.AntreanObat
	P        loket.Pasien
	Rencana  []BarisSerah
	Kurang   bool
	Serah    *Penyerahan
	Telaah   []struct{ Kode, Nama, Ket string }
	Dipilih  map[string]bool
	Penerima string
	Catatan  string
	// TandaBelum: stok sudah terpotong (penyerahan tercatat) tetapi penandaan DISERAHKAN di rawat inap belum selesai.
	TandaBelum bool
}

// antreanRanap menyusun baris antrean rawat inap untuk halaman Apotek.
func (h *Handler) antreanRanap(unit string, now time.Time) (baris []BarisAntreanRanap, menunggu, sudah int) {
	if h.ranap == nil {
		return nil, 0, 0
	}
	wib := now.In(loket.WIB)
	awalHari := time.Date(wib.Year(), wib.Month(), wib.Day(), 0, 0, 0, 0, loket.WIB)
	for _, a := range h.ranap.PermintaanObatUnit(unit, awalHari) {
		p, _ := h.s.rj.Lk.PasienByID(a.PasienID)
		row := BarisAntreanRanap{A: a, P: p}
		if s, ok := h.s.Penyerahan(ranap.KunciSerah(a.RawatID, a.Q.ID)); ok {
			row.Serah = &s
		}
		if a.Q.Status == ranap.ObatDiserahkan {
			sudah++
		} else {
			menunggu++
		}
		baris = append(baris, row)
	}
	return baris, menunggu, sudah
}

func (h *Handler) muatRanap(w http.ResponseWriter, r *http.Request) (ranapResepPage, bool) {
	b := h.base(r, "Telaah resep rawat inap", "antrean")
	if h.ranap == nil {
		b.Pesan = "Resep rawat inap belum aktif."
		h.render(w, http.StatusNotFound, "apotek", antreanPage{pageBase: b})
		return ranapResepPage{}, false
	}
	a, ok := h.ranap.CariPermintaanObat(b.Unit.ID, r.PathValue("rid"), r.PathValue("pid"))
	if !ok || a.Q.Status == ranap.ObatBatal {
		b.Pesan = "Permintaan obat rawat inap tidak ditemukan pada Puskesmas ini atau sudah dibatalkan."
		h.render(w, http.StatusNotFound, "apotek", antreanPage{pageBase: b})
		return ranapResepPage{}, false
	}
	p, _ := h.s.rj.Lk.PasienByID(a.PasienID)
	d := ranapResepPage{pageBase: b, A: a, P: p, Telaah: TelaahResep, Dipilih: map[string]bool{}}
	if s, ok := h.s.Penyerahan(ranap.KunciSerah(a.RawatID, a.Q.ID)); ok {
		d.Serah = &s
		d.TandaBelum = a.Q.Status == ranap.ObatMenunggu
	} else if a.Q.Status == ranap.ObatMenunggu {
		d.Rencana = h.s.Rencana(b.Unit.ID, a.Q.Item)
		for _, x := range d.Rencana {
			d.Kurang = d.Kurang || x.Kurang() > 0
		}
	}
	return d, true
}

func (h *Handler) resepRanap(w http.ResponseWriter, r *http.Request) {
	d, ok := h.muatRanap(w, r)
	if !ok {
		return
	}
	h.render(w, http.StatusOK, "apotek_ranap_resep", d)
}

func (h *Handler) serahkanRanap(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	d, ok := h.muatRanap(w, r)
	if !ok {
		return
	}
	ctx, oleh := r.Context(), h.oleh(r)
	q := Permintaan{Unit: d.Unit.ID, VID: ranap.KunciSerah(d.A.RawatID, d.A.Q.ID), VisitedAt: d.A.Q.Waktu, Resep: d.A.Q.Item,
		Telaah: r.PostForm["telaah"], Penerima: r.PostFormValue("penerima"), Catatan: r.PostFormValue("catatan")}
	if sess, ok := auth.FromContext(ctx); ok {
		q.OlehID, q.Nama, q.Peran = sess.UserID, sess.Nama, sess.Aktif.Peran
	}
	var err error
	if d.A.Q.Status != ranap.ObatMenunggu {
		err = ranap.ErrPermintaanSelesai
	} else {
		err = h.serahRanap(ctx, q, d, oleh)
	}
	if err != nil {
		for _, t := range q.Telaah {
			d.Dipilih[t] = true
		}
		d.Penerima, d.Catatan = q.Penerima, q.Catatan
		d.Pesan = pesanRanap(err)
		h.render(w, http.StatusUnprocessableEntity, "apotek_ranap_resep", d)
		return
	}
	http.Redirect(w, r, "/rme/apotek/ranap/"+d.A.RawatID+"/"+d.A.Q.ID, http.StatusSeeOther) // #nosec G710 -- ID dari data rawat inap unit ini
}

// Galat khusus penyerahan rawat inap.
var (
	errBatalSetelahSerah = errors.New("permintaan dibatalkan dokter saat obat diserahkan")
	errPasienPulang      = errors.New("pasien dipulangkan saat obat diserahkan")
)

// serahRanap memotong stok lalu menandai permintaan DISERAHKAN. Urutannya stok dulu, penandaan kedua. Bila penyerahan sudah
// tercatat tetapi penandaan belum (gangguan di antara keduanya), hanya penandaan yang diselesaikan, tanpa memotong stok dua
// kali dan tanpa meminta telaah atau penerima lagi.
func (h *Handler) serahRanap(ctx context.Context, q Permintaan, d ranapResepPage, oleh audit.Pelaku) error {
	p, sudah := h.s.Penyerahan(q.VID)
	if !sudah {
		var err error
		if p, err = h.s.Serahkan(ctx, q, oleh); err != nil && !errors.Is(err, ErrSudahDiserahkan) {
			return err
		}
	}
	err := h.ranap.TandaiObatDiserahkan(ctx, d.A.RawatID, d.Unit.ID, d.A.Q.ID, p.Penerima, p.OlehNama, kurangObat(p), oleh)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ranap.ErrTerkunci):
		return errPasienPulang
	case errors.Is(err, ranap.ErrPermintaanSelesai):
		// Sudah ditandai (mis. oleh panggilan lain) bukan galat; dibatalkan dokter di tengah proses adalah galat nyata.
		if a, ok := h.ranap.CariPermintaanObat(d.Unit.ID, d.A.RawatID, d.A.Q.ID); ok && a.Q.Status == ranap.ObatDiserahkan {
			return nil
		}
		return errBatalSetelahSerah
	}
	return fmt.Errorf("tandai permintaan obat rawat inap: %w", err)
}

// kurangObat mengembalikan nama obat yang stoknya tidak mencukupi pada penyerahan (kosong bila lengkap).
func kurangObat(p Penyerahan) []string {
	var out []string
	for _, b := range p.Baris {
		if b.Kurang() > 0 && !b.BahanRacik {
			out = append(out, b.Nama)
		}
	}
	return out
}

func pesanRanap(err error) string {
	switch {
	case errors.Is(err, ranap.ErrPermintaanSelesai):
		return "Permintaan ini sudah diserahkan atau dibatalkan."
	case errors.Is(err, errPasienPulang):
		return "Pasien dipulangkan saat obat diserahkan. Stok sudah terpotong dan penyerahan tercatat di Apotek, tetapi permintaan tidak dapat ditandai lagi di rawat inap."
	case errors.Is(err, errBatalSetelahSerah):
		return "Dokter membatalkan permintaan ini saat obat diserahkan. Stok sudah terpotong dan penyerahan tercatat di Apotek; hubungi dokter dan perawat ruangan."
	}
	if p := pesan(err); p != "Penyerahan belum tersimpan karena gangguan. Coba lagi." {
		return p
	}
	log.Printf("serahkan obat rawat inap: %v", err)
	return "Penyerahan belum tersimpan karena gangguan. Coba lagi."
}
