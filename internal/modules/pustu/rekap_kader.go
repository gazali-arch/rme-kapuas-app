package pustu

import (
	"net/http"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/posyandu"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// BarisKader adalah status laporan mingguan satu Posyandu. Angka TBC atau malaria tidak ada di sini: hanya tampil sebagai
// jumlah desa (AGENTS 11.7).
type BarisKader struct {
	Pos                                 loket.PosyanduOpsi
	Sudah                               bool
	Waktu                               string
	Oleh                                string
	TidakAkses, TidakPatuh, TandaBahaya int
}

// RekapKader adalah ringkasan laporan mingguan kader untuk satu desa.
type RekapKader struct {
	Baris                                         []BarisKader
	Sudah, Jumlah                                 int
	TidakAkses, TidakPatuh, TandaBahaya, GejalaTB int
}

// rekapKader menampilkan laporan mingguan kader Posyandu di desa penugasan nakes Pustu (Pedoman Kerja Pustu 2024 hlm. 380).
func (h *Handler) rekapKader(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "Rekap mingguan kader")
	if d.AdaDesa && h.Posyandu != nil {
		awal, pil := posyandu.PilihanMingguRekap(r.URL.Query().Get("minggu"), d.Now)
		var ids []string
		var pos []loket.PosyanduOpsi
		for _, p := range h.lk.PosyanduUnit(d.Unit) {
			if p.KodeDesa == d.Desa.Kode {
				pos, ids = append(pos, p), append(ids, p.ID)
			}
		}
		hasil := h.Posyandu.RekapPerPosyandu(d.Unit.ID, ids, awal)
		rk := RekapKader{Jumlah: len(pos)}
		for _, p := range pos {
			b := BarisKader{Pos: p}
			if x, ok := hasil[p.ID]; ok {
				b.Sudah, b.Oleh, b.Waktu = true, x.Oleh, x.Waktu.In(loket.WIB).Format("02/01/2006 15.04")
				b.TidakAkses, b.TidakPatuh, b.TandaBahaya = x.TidakAkses, x.TidakPatuh, x.TandaBahaya
				rk.Sudah++
				rk.TidakAkses += x.TidakAkses
				rk.TidakPatuh += x.TidakPatuh
				rk.TandaBahaya += x.TandaBahaya
				rk.GejalaTB += x.GejalaTBMalaria
			}
			rk.Baris = append(rk.Baris, b)
		}
		d.Kader, d.Mgg = &rk, awal.Format("2006-01-02")
		for _, x := range pil {
			d.PilKader = append(d.PilKader, pilihanBulan{x.Nilai, x.Label})
		}
		h.lk.Catat(auth.PelakuDari(r, ""), "VIEW rekap mingguan kader Pustu", d.Unit.ID+" "+d.Desa.Kode+" "+d.Mgg)
	}
	h.render(w, http.StatusOK, "pustu_rekap_kader", d)
}
