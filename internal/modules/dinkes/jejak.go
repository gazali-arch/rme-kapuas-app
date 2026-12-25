package dinkes

import (
	"context"
	"log"
	"net/http"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Layar jejak A-Dinkes: aksi peran dinkes_bidang lintas unit, hanya untuk bidang Admin. Admin Puskesmas
// dan Kapus melihat jejak unitnya sendiri di /rme/admin/jejak; layar ini melengkapinya untuk sisi Dinkes.

const (
	// PeranJejak adalah peran aktif yang jejaknya ditampilkan.
	PeranJejak = "dinkes_bidang"
	// BatasBarisJejak adalah jumlah entri terbaru yang ditampilkan.
	BatasBarisJejak = 200
	// maksAwalanAksi adalah panjang maksimum filter ?aksi=.
	maksAwalanAksi = 40
)

// SumberJejak membaca jejak menurut peran (dipenuhi audit.Pencatat).
type SumberJejak interface {
	TerbaruPeran(ctx context.Context, peran, awalan string, n int) ([]audit.Entri, error)
}

// BarisJejak adalah satu baris layar jejak. Tanpa Detail dan tanpa identitas pasien.
type BarisJejak struct {
	Waktu, Username, Aksi, Unit, Target string
}

// awalanAksiSah menerima filter berupa huruf, angka, spasi, garis bawah, titik, dan tanda hubung (<= 40 karakter).
func awalanAksiSah(s string) bool {
	if s == "" || len(s) > maksAwalanAksi {
		return false
	}
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == ' ', c == '_', c == '.', c == '-':
		default:
			return false
		}
	}
	return true
}

// namaUnit memberi nama Puskesmas dari ID; ID kosong berarti lingkup kabupaten.
func namaUnit(units []loket.Unit, id string) string {
	if id == "" {
		return "Kabupaten"
	}
	for _, u := range units {
		if u.ID == id {
			return u.Nama
		}
	}
	return id
}

func (h *Handler) jejak(w http.ResponseWriter, r *http.Request) {
	if h.tolakBidang(w, r, func(b string) bool { return b == BidangAdmin }, "VIEW A-Dinkes jejak", "",
		"Jejak aktivitas A-Dinkes hanya untuk Admin A-Dinkes.") {
		return
	}
	p := h.base(r, "Jejak A-Dinkes", "jejak")
	filter := strings.TrimSpace(r.URL.Query().Get("aksi"))
	pakai := awalanAksiSah(filter)
	if pakai {
		p.AksiFilter = filter
	}
	p.FilterDitolak = filter != "" && !pakai
	switch {
	case h.Jejak == nil:
		p.Pesan = "Pembaca jejak belum tersambung."
	default:
		ctx, cancel := context.WithTimeout(r.Context(), audit.BatasCatatKeras)
		defer cancel()
		// filter aksi dijalankan di sumber data (awalan sudah lolos daftar putih awalanAksiSah)
		es, err := h.Jejak.TerbaruPeran(ctx, PeranJejak, p.AksiFilter, audit.BatasTerbaruPeran)
		if err != nil {
			log.Printf("baca jejak A-Dinkes: %v", err)
			p.Pesan = "Jejak belum dapat dibaca. Coba lagi."
		}
		// samarkan deret 8+ digit dan pola No. RM pada target sebelum tampil (seperti /rme/admin/jejak)
		for _, e := range audit.SamarkanDaftar(es) {
			if len(p.Jejak) >= BatasBarisJejak {
				break
			}
			p.Jejak = append(p.Jejak, BarisJejak{
				Waktu: e.Waktu.In(loket.WIB).Format("02-01-2006 15:04:05"), Username: e.Username, Aksi: e.Aksi,
				Unit: namaUnit(h.lk.Units, e.FacilityID), Target: potongRune(e.Target, MaksTargetAudit),
			})
		}
	}
	h.catat(r, "VIEW A-Dinkes jejak", "")
	h.render(w, "dinkes_jejak", p)
}
