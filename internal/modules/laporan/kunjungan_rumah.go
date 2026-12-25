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
	rekap := pws.RekapKunjunganRumah(h.rj.Lk, h.rj, b.Unit, desa, awal, true)
	rekap = h.rekapUntukPeran(r, rekap, b.Unit)
	d := kunjunganRumahPage{pageBase: b, Mgg: awal.Format("2006-01-02"), Pilihan: pil, Rekap: rekap}
	if !h.catatKeras(w, r, auth.PelakuDari(r, PeranLaporan), "VIEW rekap mingguan kunjungan rumah", b.Unit.ID+" "+d.Mgg) {
		return
	}
	if err := h.r.Render(w, http.StatusOK, "laporan_kunjungan_rumah", "layout", d); err != nil {
		log.Printf("render laporan_kunjungan_rumah: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

// bolehIdentitas menyatakan peran aktif punya izin identitas (mis. Kapus). Tanpa sesi dianggap tidak punya.
func bolehIdentitas(r *http.Request) bool {
	sess, ok := auth.FromContext(r.Context())
	return ok && auth.Boleh(sess.Aktif.Peran, auth.IzinIdentitas)
}

// tandaiRiwayatSensitif menandai baris Sensitif bila pasiennya pernah punya kunjungan sensitif (TB, HIV, poli
// sensitif; lihat kunjunganSensitif) di Puskesmas mana pun, bukan hanya unit yang sedang dilihat. Hasilnya hanya
// boolean untuk menyamarkan nama; tidak ada isi kunjungan unit lain yang ditampilkan. Penyamaran adalah arah aman,
// jadi riwayat lintas Puskesmas sengaja dipakai. Kunjungan batal tidak dihitung (RiwayatPasien membuangnya).
// Riwayat dihitung sekali per pasien unik (cache) dan penelusuran berhenti pada riwayat sensitif pertama. Slice
// masukan tidak diubah.
func (h *Handler) tandaiRiwayatSensitif(rekap pws.RekapMinggu) pws.RekapMinggu {
	cache := map[string]bool{}
	baris := make([]pws.BarisMinggu, len(rekap.Baris))
	for i, b := range rekap.Baris {
		if !b.Sensitif && b.PasienID != "" {
			sens, ok := cache[b.PasienID]
			if !ok {
				for _, x := range h.rj.Lk.RiwayatPasien(b.PasienID) {
					if h.kunjunganSensitif(x.Baris) {
						sens = true
						break
					}
				}
				cache[b.PasienID] = sens
			}
			b.Sensitif = sens
		}
		baris[i] = b
	}
	rekap.Baris = baris
	return rekap
}

// rekapUntukPeran menyamarkan rekap bagi peran tanpa izin periksa. Penyamaran ditentukan di server sebelum data
// sampai ke templat; peran dengan izin periksa menerima rekap apa adanya.
func (h *Handler) rekapUntukPeran(r *http.Request, rekap pws.RekapMinggu, _ loket.Unit) pws.RekapMinggu {
	if !samarkanSensitif(r) {
		return rekap
	}
	rekap = h.tandaiRiwayatSensitif(rekap)
	return pws.SamarkanRekap(rekap, bolehIdentitas(r))
}
