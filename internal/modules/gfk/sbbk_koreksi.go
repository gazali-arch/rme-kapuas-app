package gfk

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
)

func pesanKoreksiSBBK(err error) string {
	for _, aman := range []error{
		apotek.ErrAlasan, apotek.ErrSBBKTidak, apotek.ErrSBBKSudahDikoreksi,
		apotek.ErrSBBKKoreksiStok, apotek.ErrSBBKKosong, apotek.ErrEDBeda, apotek.ErrBatasJumlah,
	} {
		if errors.Is(err, aman) {
			return kapital(aman.Error()) + "."
		}
	}
	log.Printf("gfk: koreksi SBBK: %v", err)
	return "Koreksi SBBK belum tersimpan karena gangguan. Coba lagi."
}

func (h *Handler) sbbkKoreksi(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	nomor := strings.TrimSpace(r.PostFormValue("nomor"))
	sb, ok := h.s.SBBKByNomor(nomor)
	if !ok {
		http.NotFound(w, r)
		return
	}
	alasan := strings.TrimSpace(r.PostFormValue("alasan"))
	if _, err := h.s.KoreksiSBBK(r.Context(), sb.Nomor, alasan, h.olehNama(r), h.oleh(r)); err != nil {
		p := h.base(r, "SBBK", "sbbk")
		p.Surat = sb
		for _, u := range h.lk.Units {
			if u.ID == sb.Tujuan {
				p.NamaTj = u.Nama
			}
		}
		if p.NamaTj == "" {
			p.NamaTj = sb.Tujuan
		}
		if kor, ada := h.s.SBBKKoreksiBySBBK(sb.Nomor); ada {
			p.KoreksiSBBK, p.AdaKoreksi = kor, true
		}
		p.AlasanKoreksi = alasan
		p.KoreksiGagal = true
		p.Pesan = pesanKoreksiSBBK(err)
		h.render(w, http.StatusUnprocessableEntity, "gfk_sbbk_cetak", p)
		return
	}
	http.Redirect(w, r, Awalan+"/sbbk/cetak?nomor="+url.QueryEscape(sb.Nomor)+"&ok=koreksi", http.StatusSeeOther)
}
