package pustu

import (
	"net/http"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pws"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// pwsDesa menampilkan ringkasan PWS sederhana untuk desa penugasan nakes Pustu (lihat internal/modules/pws).
func (h *Handler) pwsDesa(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "PWS desa")
	if d.AdaDesa && h.Rj != nil {
		awal, _, pil := bulan(r.URL.Query().Get("bulan"), d.Now)
		// Data kunjungan di memori mencakup 90 hari: hanya tiga bulan terakhir yang dapat dipilih.
		ini := time.Date(d.Now.In(loket.WIB).Year(), d.Now.In(loket.WIB).Month(), 1, 0, 0, 0, 0, loket.WIB)
		if awal.Before(ini.AddDate(0, -2, 0)) {
			awal = ini
		}
		if len(pil) > 3 {
			pil = pil[:3]
		}
		hs := pws.Hitung(h.lk, h.Rj, d.Unit, []loket.DesaOpsi{d.Desa}, awal, h.Sasaran)
		d.PWS, d.Periode, d.Bulan, d.Pilihan = &hs.Desa[0], labelBulan(awal), awal.Format("2006-01"), pil
		d.PWSTahun = hs.Tahun
		h.lk.Catat(auth.PelakuDari(r, ""), "VIEW PWS desa Pustu", d.Unit.ID+" "+d.Desa.Kode+" "+d.Bulan)
	}
	h.render(w, http.StatusOK, "pustu_pws", d)
}
