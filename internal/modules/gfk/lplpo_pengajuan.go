package gfk

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
)

func pesanLPLPO(err error) string {
	for _, aman := range []error{
		apotek.ErrLPLPOBulan, apotek.ErrLPLPOKosong, apotek.ErrLPLPOSudahDisetujui,
		apotek.ErrLPLPOBelumDiajukan, apotek.ErrLPLPOJumlahSetuju, apotek.ErrBatasJumlah, apotek.ErrSBBKTujuan,
	} {
		if errors.Is(err, aman) {
			return kapital(aman.Error()) + "."
		}
	}
	log.Printf("gfk: persetujuan LPLPO: %v", err)
	return "Persetujuan LPLPO belum tersimpan karena gangguan. Coba lagi."
}

func (h *Handler) lplpoSetujui(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	p := h.base(r, "LPLPO Puskesmas", "lplpo")
	id := r.PathValue("unit")
	for _, u := range h.lk.Units {
		if u.ID == id {
			p.Unit = u
			break
		}
	}
	if p.Unit.ID == "" {
		http.NotFound(w, r)
		return
	}
	bulan := strings.TrimSpace(r.PostFormValue("bulan"))
	awal, pil := bulanDipilih(bulan, p.Now)
	p.Bulan, p.Pilihan = awal.Format("2006-01"), pil

	disetujui := map[string]int{}
	nilaiSetuju := map[string]string{}
	catatanGFK := strings.TrimSpace(r.PostFormValue("catatan_gfk"))
	var err error
	for k, v := range r.PostForm {
		kfa, ok := strings.CutPrefix(k, "setuju_")
		if !ok || strings.TrimSpace(kfa) == "" || len(v) == 0 {
			continue
		}
		mentah := strings.TrimSpace(v[0])
		if mentah == "" {
			continue
		}
		nilaiSetuju[kfa] = mentah
		n, aerr := strconv.Atoi(mentah)
		if aerr != nil {
			err = apotek.ErrLPLPOJumlahSetuju
			continue
		}
		disetujui[kfa] = n
	}
	if err == nil {
		_, err = h.s.SetujuiLPLPO(r.Context(), id, bulan, disetujui, catatanGFK, h.olehNama(r), h.oleh(r))
	}
	if err != nil {
		p.Pesan = pesanLPLPO(err)
		p.NilaiSetuju = nilaiSetuju
		p.CatatanGFK = catatanGFK
		p.StokGFKPerKFA = h.petaStokGFK(p.Now)
		h.isiRiwayatSBBKUnit(&p, id)
		if l, lerr := h.s.LPLPO(r.Context(), id, awal); lerr == nil {
			p.Detail, p.Tersedia = l, true
		}
		if pg, ok := h.s.PengajuanLPLPO(id, p.Bulan); ok {
			p.Pengajuan, p.AdaPengajuan = pg, true
		}
		h.render(w, http.StatusUnprocessableEntity, "gfk_lplpo_unit", p)
		return
	}
	http.Redirect(w, r, Awalan+"/lplpo/"+url.PathEscape(id)+"?bulan="+url.QueryEscape(p.Bulan)+"&ok=setuju", http.StatusSeeOther)
}
