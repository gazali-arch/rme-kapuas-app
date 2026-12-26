package labkesda

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// mandiri menampilkan pencarian pasien dan formulir pemeriksaan untuk pasien yang datang sendiri ke Labkesda.
func (h *Handler) mandiri(w http.ResponseWriter, r *http.Request) {
	if !h.labkesda(w, r) {
		return
	}
	p := h.base(r, "Pasien mandiri", "mandiri")
	p.Tarif = h.s.DaftarTarif()
	p.Q = strings.TrimSpace(r.URL.Query().Get("q"))
	if rs := []rune(p.Q); len(rs) > 80 {
		p.Q = string(rs[:80])
	}
	if p.Q != "" {
		h.lk.Catat(h.oleh(r), "VIEW cari pasien mandiri Labkesda", "labkesda") // isi pencarian (NIK) tidak dicatat
		p.Hasil, _ = h.lk.Cari(loket.Query{Q: p.Q})
		if len(p.Hasil) == 0 {
			p.Pesan = "Pasien tidak ditemukan. Periksa NIK atau nomor RM, atau daftarkan sebagai pasien baru."
		}
	}
	h.render(w, http.StatusOK, "labkesda_mandiri", p)
}

// mandiriDaftar membuat spesimen pasien mandiri dari pasien terpilih dan pemeriksaan yang dipilih.
func (h *Handler) mandiriDaftar(w http.ResponseWriter, r *http.Request) {
	if !h.labkesda(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	pas, ok := h.lk.PasienByID(r.PostFormValue("pasien"))
	var err error
	if !ok {
		err = ErrPasienMandiri
	} else {
		var sp Spesimen
		sp, err = h.s.Mandiri(r.Context(), pas, r.PostFormValue("pengirim"), r.PostForm["tes"], h.olehNama(r), h.oleh(r))
		if err == nil {
			http.Redirect(w, r, Awalan+"/spesimen/"+url.PathEscape(sp.Kode)+"?ok=1", http.StatusSeeOther) // #nosec G710 -- kode dari sistem
			return
		}
	}
	p := h.base(r, "Pasien mandiri", "mandiri")
	p.Tarif = h.s.DaftarTarif()
	p.Pesan = pesan(err)
	p.MandiriPengirim = r.PostFormValue("pengirim")
	p.MandiriTes = map[string]bool{}
	for _, k := range r.PostForm["tes"] {
		p.MandiriTes[k] = true
	}
	if ok {
		p.Hasil = []loket.Pasien{pas}
	}
	h.render(w, http.StatusUnprocessableEntity, "labkesda_mandiri", p)
}

func (h *Handler) mandiriBaruForm(w http.ResponseWriter, r *http.Request) {
	if !h.labkesda(w, r) {
		return
	}
	p := h.base(r, "Pasien baru", "mandiri")
	p.F, p.Err, p.DesaPil = map[string]string{}, map[string]string{}, h.lk.Desa
	h.render(w, http.StatusOK, "labkesda_baru", p)
}

// mandiriBaruSimpan mendaftarkan pasien baru (formulir dan aturan sama dengan Loket dan Pustu) lalu kembali ke pencarian.
func (h *Handler) mandiriBaruSimpan(w http.ResponseWriter, r *http.Request) {
	if !h.labkesda(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	p := h.base(r, "Pasien baru", "mandiri")
	p.DesaPil = h.lk.Desa
	p.F = loket.IsianPasienBaru(r)
	calon, errs := loket.ValidasiPasienBaru(p.F, p.Now, func(nama string) bool {
		for _, x := range h.lk.Desa {
			if x.Nama == nama {
				return true
			}
		}
		return false
	})
	p.Err = errs
	if len(errs) > 0 {
		h.render(w, http.StatusUnprocessableEntity, "labkesda_baru", p)
		return
	}
	pas, err := h.lk.TambahPasien(calon, h.oleh(r))
	if errors.Is(err, loket.ErrNIKGanda) {
		p.Err["nik"] = "NIK ini sudah terdaftar atas nama " + pas.Nama + ". Cari pasien itu di halaman Pasien mandiri, jangan buat data ganda."
		h.render(w, http.StatusConflict, "labkesda_baru", p)
		return
	}
	if err != nil {
		log.Printf("tambah pasien Labkesda: %v", err)
		p.Pesan = "Data belum tersimpan. Coba lagi."
		h.render(w, http.StatusInternalServerError, "labkesda_baru", p)
		return
	}
	http.Redirect(w, r, Awalan+"/mandiri?q="+url.QueryEscape(pas.NoRM), http.StatusSeeOther) // #nosec G710 -- nomor RM dari sistem
}

// bayar mencatat penerimaan retribusi tunai pasien mandiri.
func (h *Handler) bayar(w http.ResponseWriter, r *http.Request) {
	h.aksi(w, r, func(kode string) error {
		_, err := h.s.Bayar(r.Context(), kode, h.olehNama(r), h.oleh(r))
		return err
	}, nil)
}
