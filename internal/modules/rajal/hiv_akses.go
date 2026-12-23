package rajal

import (
	"net/http"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// PoliTB adalah kode poli yang seluruh pemegang IzinPeriksa-nya boleh membuka bagian HIV.
const PoliTB = "TB"

// peranPemeriksaHIV adalah satu-satunya peran yang dapat menjadi PemeriksaID (dan karena itu berhak atas bagian HIV di
// poli selain TB). Dokter gigi, perawat, bidan, dan nakes Pustu tidak.
const peranPemeriksaHIV = "dokter"

// bolehHIV menentukan apakah sesi boleh melihat dan mengisi bagian HIV pada kunjungan ini (keputusan Zali):
//   - kunjungan di Poli TB dan peran pemegang IzinPeriksa; atau
//   - peran dokter yang tercatat sebagai pemeriksa kunjungan (PemeriksaID sama dengan UserID sesi).
//
// Selain itu ditolak. Kunjungan tanpa PemeriksaID (data lama) hanya terbuka di Poli TB. UserID kosong tidak pernah
// cocok dengan PemeriksaID kosong.
func bolehHIV(sess auth.Session, row loket.Baris, enc Encounter) bool {
	peran := sess.Aktif.Peran
	if !auth.Boleh(peran, auth.IzinPeriksa) {
		return false
	}
	if row.K.PoliKode == PoliTB {
		return true
	}
	return peran == peranPemeriksaHIV && sess.UserID != "" && enc.PemeriksaID != "" && enc.PemeriksaID == sess.UserID
}

// bolehHIVReq menerapkan bolehHIV pada sesi permintaan. Tanpa sesi ditolak.
func (h *Handler) bolehHIVReq(r *http.Request, row loket.Baris, enc Encounter) bool {
	sess, ok := auth.FromContext(r.Context())
	return ok && bolehHIV(sess, row, enc)
}

// TetapkanPemeriksa mencatat dokter pertama yang memulai atau mengisi kunjungan sebagai pemeriksa. Peran lain tidak
// menetapkan, dan pemeriksa yang sudah ada tidak diganti. Pencatatan masuk jejak audit (tanpa isi pemeriksaan).
func (s *Store) TetapkanPemeriksa(vid string, oleh audit.Pelaku) error {
	if !bisaMenetapkan(oleh) || s.Get(vid).PemeriksaID != "" {
		return nil
	}
	// edit menetapkan PemeriksaID lewat kaitan di dalamnya; fn kosong cukup.
	return s.edit(vid, oleh, "UPDATE pemeriksa", func(*Encounter) error { return nil })
}

func bisaMenetapkan(oleh audit.Pelaku) bool {
	return oleh.Peran == peranPemeriksaHIV && oleh.UserID != ""
}
