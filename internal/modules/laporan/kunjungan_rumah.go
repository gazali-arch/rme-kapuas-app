package laporan

import (
	"log"
	"net/http"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pws"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

type kunjunganRumahPage struct {
	pageBase
	Mgg     string
	Pilihan []pws.Pilihan
	Rekap   pws.RekapMinggu
}

// kunjunganRumah menampilkan rekap mingguan kunjungan rumah khusus seluruh desa wilayah kerja Puskesmas, dari
// kunjungan di titik layanan (Pustu) maupun di gedung Puskesmas (Pedoman Kerja Pustu 2024 hlm. 380).
func (h *Handler) kunjunganRumah(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Rekap mingguan kunjungan rumah")
	b.Tab = BagianPMK
	awal, pil := pws.PilihanMinggu(r.URL.Query().Get("minggu"), b.Now)
	var desa []loket.DesaOpsi
	for _, x := range h.rj.Lk.Desa {
		if x.Puskesmas == b.Unit.Nama {
			desa = append(desa, x)
		}
	}
	d := kunjunganRumahPage{pageBase: b, Mgg: awal.Format("2006-01-02"), Pilihan: pil, Rekap: pws.RekapKunjunganRumah(h.rj.Lk, h.rj, b.Unit, desa, awal, true)}
	h.rj.Lk.Catat(auth.PelakuDari(r, PeranLaporan), "VIEW rekap mingguan kunjungan rumah", b.Unit.ID+" "+d.Mgg)
	if err := h.r.Render(w, http.StatusOK, "laporan_kunjungan_rumah", "layout", d); err != nil {
		log.Printf("render laporan_kunjungan_rumah: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}
