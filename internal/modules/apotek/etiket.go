package apotek

import (
	"net/http"
	"strings"
	"time"
)

// VersiEtiket adalah versi template etiket obat baku (templates/thermal/etiket_obat.html).
const VersiEtiket = "2026.1"

// bentukObatLuar menandai bentuk sediaan yang memakai etiket biru (obat luar). Selain itu etiket putih (obat dalam).
var bentukObatLuar = []string{"krim", "salep", "gel", "lotion", "tetes mata", "tetes telinga", "tetes hidung", "supositoria",
	"ovula", "obat luar", "patch", "bedak", "shampo", "sabun"}

// ObatLuar menyatakan apakah bentuk sediaan termasuk obat luar.
func ObatLuar(bentuk string) bool {
	b := strings.ToLower(bentuk)
	for _, x := range bentukObatLuar {
		if strings.Contains(b, x) {
			return true
		}
	}
	return false
}

// Etiket adalah isi satu etiket obat.
type Etiket struct {
	Nama, Dosis, Aturan, Satuan string
	Jumlah                      int
	Batch                       string
	ED                          time.Time
	Luar                        bool
	TebusLuar                   bool // dokter menandai: ditebus di luar (stok kosong)
}

type etiketPage struct {
	resepPage
	Etiket   []Etiket
	Tanggal  time.Time
	Versi    string
	Apoteker string
}

// etiket menampilkan etiket semua obat resep untuk dicetak di printer thermal 58 mm. Batch dan ED diambil dari
// penyerahan bila sudah diserahkan, atau dari rencana FEFO bila belum.
func (h *Handler) etiket(w http.ResponseWriter, r *http.Request) {
	d, ok := h.muat(w, r)
	if !ok {
		return
	}
	baris := d.Rencana
	e := etiketPage{resepPage: d, Tanggal: d.Now, Versi: VersiEtiket, Apoteker: h.olehNama(r)}
	if d.Serah != nil {
		baris, e.Tanggal, e.Apoteker = d.Serah.Baris, d.Serah.Waktu, d.Serah.OlehNama
	}
	for _, b := range baris {
		if b.TanpaJumlah() {
			continue
		}
		x := Etiket{Nama: b.Nama, Dosis: b.Dosis, Aturan: b.Aturan, Jumlah: b.Diberi}
		if d.Serah == nil || b.TebusLuar {
			x.Jumlah = b.Diminta
		}
		x.TebusLuar = b.TebusLuar
		if o, ok := h.s.rj.Cat.Obat(b.KFA); ok {
			x.Satuan, x.Luar = strings.ToLower(o.Satuan), ObatLuar(o.Bentuk)
		}
		if len(b.Alokasi) > 0 {
			x.Batch, x.ED = b.Alokasi[0].Batch, b.Alokasi[0].ED
		}
		e.Etiket = append(e.Etiket, x)
	}
	e.Title = "Etiket obat"
	h.render(w, http.StatusOK, "etiket_obat", e)
}
