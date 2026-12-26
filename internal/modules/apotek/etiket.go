package apotek

import (
	"net/http"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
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
	e.Etiket = h.susunEtiket(baris, d.Serah != nil)
	e.Title = "Etiket obat"
	h.render(w, http.StatusOK, "etiket_obat", e)
}

// susunEtiket membentuk etiket dari baris penyerahan atau rencana. Baris tanpa jumlah dan baris bahan racikan dilewati:
// racikan berlabel satu kali lewat baris induknya. sudahSerah menentukan apakah jumlah yang tercetak adalah yang diberi.
func (h *Handler) susunEtiket(baris []BarisSerah, sudahSerah bool) []Etiket {
	var out []Etiket
	for _, b := range baris {
		if b.TanpaJumlah() || b.BahanRacik { // bahan racikan tidak berlabel sendiri; etiketnya milik racikan
			continue
		}
		if b.Racikan && sudahSerah && b.Diberi == 0 && !b.TebusLuar { // racikan tidak jadi dibuat (stok bahan kurang)
			continue
		}
		x := Etiket{Nama: b.Nama, Dosis: b.Dosis, Aturan: b.Aturan, Jumlah: b.Diberi}
		if !sudahSerah || b.TebusLuar {
			x.Jumlah = b.Diminta
		}
		x.TebusLuar = b.TebusLuar
		if b.Racikan {
			x.Satuan, x.Luar = rajal.SatuanRacikan(b.Bentuk)
		} else if o, ok := h.s.rj.Cat.Obat(b.KFA); ok {
			x.Satuan, x.Luar = strings.ToLower(o.Satuan), ObatLuar(o.Bentuk)
		}
		if len(b.Alokasi) > 0 {
			x.Batch, x.ED = b.Alokasi[0].Batch, b.Alokasi[0].ED
		}
		out = append(out, x)
	}
	return out
}
