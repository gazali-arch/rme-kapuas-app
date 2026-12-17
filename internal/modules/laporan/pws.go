package laporan

import (
	"log"
	"net/http"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pws"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

type pwsPage struct {
	pageBase
	Bulan, Periode string
	Pilihan        []struct{ Nilai, Label string }
	Hasil          pws.Hasil
	Indikator      []pws.Indikator
}

// pwsDesa menampilkan ringkasan PWS sederhana per desa wilayah kerja Puskesmas (internal/modules/pws). Sama dengan
// layar PWS desa untuk nakes Pustu, tetapi untuk semua desa wilayah kerja.
func (h *Handler) pwsDesa(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "PWS per desa")
	b.Tab = BagianPMK
	awal := bulanLaporan(r.URL.Query().Get("bulan"), b.Now)
	d := pwsPage{pageBase: b, Bulan: awal.Format("2006-01"), Periode: periode(awal), Pilihan: h.pilihanBulan(b.Now), Indikator: pws.Daftar}
	var desa []loket.DesaOpsi
	for _, x := range h.rj.Lk.Desa {
		if x.Puskesmas == b.Unit.Nama {
			desa = append(desa, x)
		}
	}
	d.Hasil = pws.Hitung(h.rj.Lk, h.rj, b.Unit, desa, awal, h.PWS)
	h.rj.Lk.Catat(auth.PelakuDari(r, PeranLaporan), "VIEW PWS per desa", b.Unit.ID+" "+d.Bulan)
	if err := h.r.Render(w, http.StatusOK, "laporan_pws", "layout", d); err != nil {
		log.Printf("render laporan_pws: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}
