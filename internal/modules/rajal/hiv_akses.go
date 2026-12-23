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

// isianTBHIV adalah isian bagian TB yang memuat status HIV. Hanya yang lolos bolehHIV boleh melihat dan mengubahnya.
var isianTBHIV = []string{"tb_hiv", "tb_hiv_edukasi_tgl"}

// TetapkanPemeriksa mencatat dokter yang menekan Mulai sebagai pemeriksa kunjungan. Hanya peran dokter yang
// menetapkan, dan pemeriksa yang sudah ada tidak diganti. Pemeriksaan dan penulisan terjadi dalam satu kunci, jadi dua
// dokter yang menekan Mulai bersamaan menghasilkan satu pemeriksa. Satu-satunya jalan penetapan: simpan bagian
// formulir tidak menetapkan pemeriksa. Penetapan masuk jejak audit (tanpa isi pemeriksaan).
func (s *Store) TetapkanPemeriksa(vid string, oleh audit.Pelaku) error {
	if !bisaMenetapkan(oleh) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.enc[vid]
	if !ok {
		e = newEncounter(vid)
	}
	if e.Selesai {
		return ErrTerkunci
	}
	if e.PemeriksaID != "" {
		return nil
	}
	baru := salinEnc(e)
	baru.PemeriksaID = oleh.UserID
	if err := s.simpanEnc(baru); err != nil {
		return err
	}
	s.enc[vid] = &baru
	s.Lk.Catat(oleh, "UPDATE pemeriksa", vid)
	return nil
}

func bisaMenetapkan(oleh audit.Pelaku) bool {
	return oleh.Peran == peranPemeriksaHIV && oleh.UserID != ""
}
