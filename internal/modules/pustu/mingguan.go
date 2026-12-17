package pustu

import (
	"net/http"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pws"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// mingguan menampilkan rekap mingguan kunjungan rumah desa penugasan nakes Pustu (Pedoman Kerja Pustu 2024 hlm. 380).
// Perhitungannya ada di internal/modules/pws dan dipakai juga oleh rekap Puskesmas.
func (h *Handler) mingguan(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "Rekap mingguan kunjungan rumah")
	if d.AdaDesa && h.Rj != nil {
		awal, pil := pws.PilihanMinggu(r.URL.Query().Get("minggu"), d.Now)
		rk := pws.RekapKunjunganRumah(h.lk, h.Rj, d.Unit, []loket.DesaOpsi{d.Desa}, awal, false)
		d.Minggu, d.Mgg, d.PilMinggu = &rk, awal.Format("2006-01-02"), pil
		h.lk.Catat(auth.PelakuDari(r, ""), "VIEW rekap mingguan kunjungan rumah Pustu", d.Unit.ID+" "+d.Desa.Kode+" "+d.Mgg)
	}
	h.render(w, http.StatusOK, "pustu_mingguan", d)
}
