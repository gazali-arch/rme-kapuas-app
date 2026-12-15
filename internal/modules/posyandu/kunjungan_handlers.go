package posyandu

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// BarisTL adalah satu baris daftar kunjungan rumah di layar kader: nama, alamat, dan tindakan generik saja.
type BarisTL struct {
	T      TindakLanjut
	Nama   string
	Alamat string
	Mutasi string
}

// terlayani: sasaran tercatat berkunjung (pendaftaran apa pun, tidak batal) ke Puskesmas ini atau jejaringnya
// setelah waktu tertentu. Hanya keberadaan kunjungan yang dipakai, bukan isi pemeriksaannya.
func (h *Handler) terlayani(u loket.Unit) Terlayani {
	return func(pid string, sejak time.Time) bool {
		for _, b := range h.lk.RiwayatPasien(pid) {
			if b.UnitID == u.ID && b.K.Daftar.After(sejak) {
				return true
			}
		}
		return false
	}
}

// alamatSingkat: alamat dan desa saja (AGENTS 11.7: nama, alamat, kode tindakan generik).
func alamatSingkat(p loket.Pasien) string {
	a := strings.TrimSpace(p.Alamat)
	if p.Desa != "" {
		if a != "" {
			a += ", "
		}
		a += "Desa " + p.Desa
	}
	return a
}

func (h *Handler) barisTL(d page) ([]BarisTL, error) {
	var out []BarisTL
	for _, t := range h.s.DaftarTindakLanjut(d.Unit.ID, d.Pos.ID, d.Now, h.terlayani(d.Unit)) {
		p, ok := h.lk.PasienByID(t.PasienID)
		if !ok {
			continue
		}
		id, err := idMutasi()
		if err != nil {
			return nil, err
		}
		out = append(out, BarisTL{T: t, Nama: p.Nama, Alamat: alamatSingkat(p), Mutasi: id})
	}
	return out, nil
}

func (h *Handler) kunjungan(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "Kunjungan rumah · e-Posyandu")
	if !d.Ada {
		http.Redirect(w, r, "/rme/posyandu", http.StatusSeeOther)
		return
	}
	tl, err := h.barisTL(d)
	if err != nil {
		log.Printf("daftar kunjungan rumah: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
		return
	}
	d.TL = tl
	if h.s.Audit != nil {
		h.s.Audit(sess.Pelaku(d.Unit.ID), "VIEW daftar kunjungan rumah posyandu", d.Pos.ID)
	}
	q := r.URL.Query()
	if q.Get("ok") == "1" {
		d.Berhasil = "Hasil kunjungan rumah tersimpan."
	}
	if g := q.Get("galat"); g != "" && len(g) < 200 {
		d.Pesan = g
	}
	h.render(w, http.StatusOK, "posyandu_kunjungan", d)
}

func (h *Handler) kunjunganSimpan(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "Kunjungan rumah · e-Posyandu")
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil || !d.Ada {
		http.Redirect(w, r, "/rme/posyandu", http.StatusSeeOther)
		return
	}
	p, ok := h.lk.PasienByID(r.PathValue("pid"))
	if !ok || !h.diWilayah(d.Unit, p) {
		http.Redirect(w, r, "/rme/posyandu/kunjungan?galat="+urlQuery("Sasaran tidak ditemukan di wilayah kerja Puskesmas."), http.StatusSeeOther)
		return
	}
	k := KunjunganRumah{MutasiID: r.PostFormValue("client_mutation_id"), Unit: d.Unit.ID, Posyandu: d.Pos.ID, PasienID: p.ID,
		Kode: r.PostFormValue("kode"), Hasil: r.PostFormValue("hasil"), Oleh: sess.Nama, OlehID: sess.UserID}
	if _, err := h.s.SimpanKunjunganRumah(r.Context(), k, h.terlayani(d.Unit), sess.Pelaku(d.Unit.ID)); err != nil {
		pesan := ""
		for _, aman := range []error{ErrMutasi, ErrHasilKR, ErrBukanDaftar} {
			if errors.Is(err, aman) {
				m := aman.Error()
				pesan = strings.ToUpper(m[:1]) + m[1:] + "."
			}
		}
		if pesan == "" {
			log.Printf("simpan kunjungan rumah: %v", err)
			pesan = "Hasil kunjungan belum tersimpan karena gangguan. Coba lagi."
		}
		http.Redirect(w, r, "/rme/posyandu/kunjungan?galat="+urlQuery(pesan), http.StatusSeeOther) // #nosec G710 -- jalur lokal, pesan disandikan
		return
	}
	http.Redirect(w, r, "/rme/posyandu/kunjungan?ok=1", http.StatusSeeOther)
}
