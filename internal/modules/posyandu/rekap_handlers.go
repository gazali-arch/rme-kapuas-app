package posyandu

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// PilihanMinggu adalah satu minggu yang dapat dipilih kader.
type PilihanMinggu struct{ Nilai, Label string }

// LabelMinggu menulis rentang Senin sampai Minggu.
func LabelMinggu(awal time.Time) string {
	return awal.Format("02/01/2006") + " – " + awal.AddDate(0, 0, 6).Format("02/01/2006")
}

// PilihanMingguRekap mengembalikan JendelaRekap minggu terakhir (terbaru dulu) dan minggu terpilih dari ?minggu=.
func PilihanMingguRekap(q string, now time.Time) (awal time.Time, pil []PilihanMinggu) {
	ini := AwalMingguRekap(now)
	awal = ini
	for i := 0; i < JendelaRekap; i++ {
		t := ini.AddDate(0, 0, -7*i)
		pil = append(pil, PilihanMinggu{t.Format("2006-01-02"), LabelMinggu(t)})
		if tq, err := time.ParseInLocation("2006-01-02", q, loket.WIB); err == nil && tq.Equal(t) {
			awal = t
		}
	}
	return awal, pil
}

func (h *Handler) rekapMingguan(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "Rekap mingguan · e-Posyandu")
	if !d.Ada {
		http.Redirect(w, r, "/rme/posyandu", http.StatusSeeOther)
		return
	}
	q := r.URL.Query()
	awal, pil := PilihanMingguRekap(q.Get("minggu"), d.Now)
	id, err := idMutasi()
	if err != nil {
		log.Printf("rekap mingguan: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
		return
	}
	d.MingguRM, d.PilMingguRM, d.Mutasi = awal.Format("2006-01-02"), pil, id
	if x, ok := h.s.RekapTerakhir(d.Unit.ID, d.Pos.ID, awal); ok {
		d.RM = &x
	}
	if q.Get("ok") == "1" {
		d.Berhasil = "Rekap mingguan tersimpan dan dapat dilihat nakes Pustu."
	}
	if g := q.Get("galat"); g != "" && len(g) < 200 {
		d.Pesan = g
	}
	h.render(w, http.StatusOK, "posyandu_rekap_mingguan", d)
}

func (h *Handler) rekapMingguanSimpan(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "Rekap mingguan · e-Posyandu")
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil || !d.Ada {
		http.Redirect(w, r, "/rme/posyandu", http.StatusSeeOther)
		return
	}
	minggu := r.PostFormValue("minggu")
	tm, errTgl := time.ParseInLocation("2006-01-02", minggu, loket.WIB)
	angka := func(k string) int {
		n, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue(k)))
		if err != nil {
			return -1
		}
		return n
	}
	rm := RekapMingguan{MutasiID: r.PostFormValue("client_mutation_id"), Unit: d.Unit.ID, Posyandu: d.Pos.ID, Minggu: tm,
		TidakAkses: angka("tidak_akses"), TidakPatuh: angka("tidak_patuh"), TandaBahaya: angka("tanda_bahaya"), GejalaTBMalaria: angka("gejala_tb_malaria"),
		Oleh: sess.Nama, OlehID: sess.UserID}
	var err error
	if errTgl != nil {
		err = ErrMingguRekap
	} else {
		_, err = h.s.SimpanRekapMingguan(r.Context(), rm, sess.Pelaku(d.Unit.ID))
	}
	if err != nil {
		pesan := ""
		for _, aman := range []error{ErrMutasi, ErrMingguRekap, ErrJumlahRekap} {
			if errors.Is(err, aman) {
				m := aman.Error()
				pesan = strings.ToUpper(m[:1]) + m[1:] + "."
			}
		}
		if pesan == "" {
			log.Printf("simpan rekap mingguan: %v", err)
			pesan = "Rekap belum tersimpan karena gangguan. Coba lagi."
		}
		http.Redirect(w, r, "/rme/posyandu/rekap-mingguan?minggu="+urlQuery(minggu)+"&galat="+urlQuery(pesan), http.StatusSeeOther) // #nosec G710 -- jalur lokal, nilai disandikan
		return
	}
	http.Redirect(w, r, "/rme/posyandu/rekap-mingguan?minggu="+urlQuery(minggu)+"&ok=1", http.StatusSeeOther) // #nosec G710 -- jalur lokal, nilai disandikan
}
