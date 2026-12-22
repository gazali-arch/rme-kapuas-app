package manajemen

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

var pesanLokmin = []error{ErrTerkunci, ErrTidakAda, ErrIsian, ErrJenisLokmin, ErrWaktuLokmin, ErrNotulenKurang, ErrBukanKapus, ErrPIN, ErrTautan}

func pesanAmanLokmin(err error) string {
	if errors.Is(err, auth.ErrPINKosong) {
		return "Isi PIN tanda tangan."
	}
	for _, a := range pesanLokmin {
		if errors.Is(err, a) {
			m := a.Error()
			return strings.ToUpper(m[:1]) + m[1:] + "."
		}
	}
	log.Printf("lokakarya mini: %v", err)
	return "Perubahan belum tersimpan karena gangguan. Coba lagi."
}

// p2Daftar menampilkan notulen lokakarya mini satu tahun dan formulir notulen baru.
func (h *Handler) p2Daftar(w http.ResponseWriter, r *http.Request) {
	d := h.base(r, "P2 Lokakarya Mini")
	y := d.Now.In(loket.WIB).Year()
	t, err := strconv.Atoi(r.URL.Query().Get("tahun"))
	if err != nil || t < y-1 || t > y {
		t = y
	}
	d.Tahun, d.Pilihan, d.Daftar = t, []int{y, y - 1}, h.Lokmin.Daftar(d.Unit.ID, t)
	if g := r.URL.Query().Get("galat"); g != "" && len(g) < 200 {
		d.Pesan = g
	}
	h.render(w, http.StatusOK, "manajemen_p2", d)
}

// p2Buat membuat notulen baru dari jenis dan waktu pelaksanaan.
func (h *Handler) p2Buat(w http.ResponseWriter, r *http.Request) {
	d := h.base(r, "P2 Lokakarya Mini")
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/rme/manajemen/p2", http.StatusSeeOther)
		return
	}
	waktu, err := time.ParseInLocation("2006-01-02T15:04", r.PostFormValue("waktu"), loket.WIB)
	if err != nil {
		waktu = time.Time{}
	}
	sess, _ := auth.FromContext(r.Context())
	l, err := h.Lokmin.Buat(r.Context(), d.Unit.ID, r.PostFormValue("jenis"), waktu, sess.Nama, sess.Pelaku(d.Unit.ID))
	if err != nil {
		http.Redirect(w, r, "/rme/manajemen/p2?galat="+url.QueryEscape(pesanAmanLokmin(err)), http.StatusSeeOther) // #nosec G710 -- jalur lokal, pesan disandikan
		return
	}
	http.Redirect(w, r, "/rme/manajemen/p2/"+l.ID, http.StatusSeeOther) // #nosec G710 -- ID dari sistem
}

func (h *Handler) muatLokmin(w http.ResponseWriter, r *http.Request, title string) (page, bool) {
	d := h.base(r, title)
	l, ok := h.Lokmin.Get(d.Unit.ID, r.PathValue("id"))
	if !ok {
		http.Redirect(w, r, "/rme/manajemen/p2?galat="+url.QueryEscape("Notulen tidak ditemukan di Puskesmas ini."), http.StatusSeeOther)
		return d, false
	}
	d.L, d.Status = l, StatusRTL
	d.JenisL, _ = h.s.M.JenisLokminByKode(l.Jenis)
	return d, true
}

func (h *Handler) p2Detail(w http.ResponseWriter, r *http.Request) {
	d, ok := h.muatLokmin(w, r, "Notulen lokakarya mini")
	if !ok {
		return
	}
	q := r.URL.Query()
	if q.Get("ok") != "" {
		d.Berhasil = "Perubahan tersimpan sebagai revisi baru."
	}
	if g := q.Get("galat"); g != "" && len(g) < 200 {
		d.Pesan = g
	}
	h.render(w, http.StatusOK, "manajemen_lokmin", d)
}

func (h *Handler) p2Notulen(w http.ResponseWriter, r *http.Request) {
	d, ok := h.muatLokmin(w, r, "Notulen lokakarya mini")
	if !ok {
		return
	}
	h.render(w, http.StatusOK, "manajemen_notulen", d)
}

func (h *Handler) p2Aksi(w http.ResponseWriter, r *http.Request) {
	d := h.base(r, "Notulen lokakarya mini")
	id := r.PathValue("id")
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/rme/manajemen/p2", http.StatusSeeOther)
		return
	}
	sess, _ := auth.FromContext(r.Context())
	oleh, nama, unit, ctx := sess.Pelaku(d.Unit.ID), sess.Nama, d.Unit.ID, r.Context()
	f := r.PostFormValue
	var err error
	switch r.PathValue("aksi") {
	case "umum":
		err = h.Lokmin.SimpanUmum(ctx, unit, id, IsianUmum{Tempat: f("tempat"), Pemimpin: f("pemimpin"), Kesimpulan: f("kesimpulan"),
			Dokumentasi: f("dokumentasi"), Tautan: f("tautan"), Peserta: strings.Split(f("peserta"), "\n"), Agenda: r.PostForm["agenda"]}, nama, oleh)
	case "pembahasan":
		err = h.Lokmin.TambahPembahasan(ctx, unit, id, Pembahasan{Klaster: f("klaster"), Masalah: f("masalah"), Usulan: f("usulan")}, nama, oleh)
	case "rtl":
		tg, e := time.ParseInLocation("2006-01-02", f("tenggat"), loket.WIB)
		if e != nil {
			err = ErrIsian
			break
		}
		err = h.Lokmin.TambahRTL(ctx, unit, id, RTL{Kegiatan: f("kegiatan"), PJ: f("pj"), Tenggat: tg}, nama, oleh)
	case "pantau":
		err = h.Lokmin.Pantau(ctx, unit, id, f("asal"), f("rtl"), f("status"), f("catatan"), nama, oleh)
	case "batal":
		err = h.Lokmin.BatalBaris(ctx, unit, id, f("baris"), nama, oleh)
	case "tetapkan":
		switch {
		case !d.BolehSah:
			err = ErrBukanKapus
		case h.PIN != nil:
			if e := h.PIN.CekPIN(sess, oleh, f("pin")); e != nil {
				err = fmt.Errorf("%w: %w", ErrPIN, e)
			}
		}
		if err == nil {
			err = h.Lokmin.Tetapkan(ctx, unit, id, Penetapan{UserID: sess.UserID, Nama: nama}, oleh)
		}
	default:
		http.NotFound(w, r)
		return
	}
	tujuan := "/rme/manajemen/p2/" + url.PathEscape(id)
	if err != nil {
		http.Redirect(w, r, tujuan+"?galat="+url.QueryEscape(pesanAmanLokmin(err)), http.StatusSeeOther) // #nosec G710 -- jalur lokal, pesan disandikan
		return
	}
	http.Redirect(w, r, tujuan+"?ok=1#"+r.PathValue("aksi"), http.StatusSeeOther) // #nosec G710 -- jalur lokal; aksi sudah dicocokkan
}
