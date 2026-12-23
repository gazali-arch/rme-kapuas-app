package rajal

import (
	"errors"
	"net/http"
	"strings"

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

// peranNakesPustu mengerjakan PoCT di titik layanan desa, termasuk PoCT sensitif (Anti-HIV), tanpa menjadi pemeriksa.
const peranNakesPustu = "nakes_pustu"

// bolehLabSensitif menentukan siapa yang melihat dan memesan order lab bertanda Sensitif di layar periksa: yang lolos
// bolehHIV, dan nakes Pustu pada kunjungan titik layanan desa (ia sendiri yang mengerjakan PoCT-nya; tanpa
// pengecualian ini Pustu tidak dapat memesan PoCT Anti-HIV). Hasil sensitifnya tetap "terbatas" baginya (bolehHIV).
func bolehLabSensitif(sess auth.Session, row loket.Baris, enc Encounter) bool {
	if bolehHIV(sess, row, enc) {
		return true
	}
	return sess.Aktif.Peran == peranNakesPustu && auth.Boleh(sess.Aktif.Peran, auth.IzinPeriksa) && row.K.TitikLayanan != ""
}

// bolehLabSensitifReq menerapkan bolehLabSensitif pada sesi permintaan. Tanpa sesi ditolak.
func (h *Handler) bolehLabSensitifReq(r *http.Request, row loket.Baris, enc Encounter) bool {
	sess, ok := auth.FromContext(r.Context())
	return ok && bolehLabSensitif(sess, row, enc)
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

// Teks pengganti pada tampilan yang tidak berhak atas data HIV dan hasil lab sensitif.
const (
	TeksDxSensitif  = "Diagnosis sensitif"
	TeksLabSensitif = "Hasil sensitif (terbatas)"
	TeksResepHIV    = "Obat pada kunjungan ini tidak ditampilkan (terbatas)."
	// SyaratResepTerbatas menggantikan syarat Selesaikan resep bagi yang tak berhak atas obat yang disembunyikan.
	SyaratResepTerbatas = "Ada obat terbatas yang belum lengkap; minta dokter pemeriksa melengkapi."
	// TeksLabSensitifAda menggantikan daftar order lab sensitif yang tersimpan, tanpa nama tes.
	TeksLabSensitifAda = "Ada pemeriksaan sensitif (terbatas)"
)

// DxHIV menyatakan ada diagnosis HIV (kategori ICD-10 B20 sampai B24 dan Z21). Salinan laporan.DxHIV: paket laporan
// mengimpor rajal, jadi rajal tidak dapat memanggilnya (siklus impor). Tes di cmd/server memastikan keduanya sama.
// PERLU KONFIRMASI PEMILIK: daftar kode ini masih sementara.
func DxHIV(dx []Dx) bool {
	for _, d := range dx {
		switch KategoriICD(d.Kode) {
		case "B20", "B21", "B22", "B23", "B24", "Z21":
			return true
		}
	}
	return false
}

// KunjunganHIV menyatakan kunjungan memuat data HIV: diagnosis HIV, isian hiv_*, atau status HIV di bagian TB
// (isianTBHIV). Dipakai untuk menyembunyikan resep bagi yang tidak berhak, karena katalog obat tidak punya penanda
// kelas atau program ARV.
func KunjunganHIV(e Encounter) bool {
	if DxHIV(e.Dx) || HIVTerisi(e) {
		return true
	}
	for _, k := range isianTBHIV {
		if strings.TrimSpace(e.Fields[k]) != "" {
			return true
		}
	}
	return false
}

// SamarkanDxHIV mengembalikan salinan diagnosis dengan diagnosis HIV diganti TeksDxSensitif tanpa kode. Urutan dan
// jumlah tetap, jadi indeks aksi (hapus, jadikan utama) pada layar periksa tidak bergeser. Data tersimpan tidak diubah.
func SamarkanDxHIV(dx []Dx) []Dx {
	out := make([]Dx, len(dx))
	for i, d := range dx {
		if DxHIV([]Dx{d}) {
			out[i] = Dx{Display: TeksDxSensitif, Kasus: d.Kasus}
			continue
		}
		out[i] = d
	}
	return out
}

// SamarkanLabSensitif mengembalikan salinan hasil lab dengan setiap hasil bertanda Sensitif diganti TeksLabSensitif:
// nama, nilai, satuan, rujukan, dan tanda dibuang karena nama tes (mis. Anti-HIV) sudah membuka status.
func SamarkanLabSensitif(hasil []HasilLabRingkas) []HasilLabRingkas {
	if hasil == nil {
		return nil
	}
	out := make([]HasilLabRingkas, len(hasil))
	for i, x := range hasil {
		if x.Sensitif {
			out[i] = HasilLabRingkas{Nama: TeksLabSensitif, Sensitif: true, Terbatas: true}
			continue
		}
		out[i] = x
	}
	return out
}

// AdaSensitifTampil menyatakan ada hasil lab sensitif yang tampil apa adanya (bukan disamarkan).
func AdaSensitifTampil(hasil []HasilLabRingkas) bool {
	for _, x := range hasil {
		if x.Sensitif && !x.Terbatas {
			return true
		}
	}
	return false
}

// ErrHIVTertutup dikembalikan Store bila penjagaan HIV menolak perubahan diagnosis atau resep. Handler menjawabnya
// dengan 403 berpesan netral.
var ErrHIVTertutup = errors.New("perubahan ditolak: data HIV hanya untuk dokter pemeriksa atau petugas Poli TB")

// IzinHIV menilai (di bawah kunci penulisan Store, terhadap salinan pemeriksaan terkini) apakah pemanggil berhak atas
// data HIV kunjungan itu. nil berarti tanpa penjagaan.
type IzinHIV func(e Encounter) bool

// izinHIVReq membentuk IzinHIV dari sesi permintaan dan baris kunjungan.
func (h *Handler) izinHIVReq(r *http.Request, row loket.Baris) IzinHIV {
	return func(e Encounter) bool { return h.bolehHIVReq(r, row, e) }
}

// BolehHIV menerapkan bolehHIV bagi paket lain (mis. dokumen). Tanpa sesi (ok false) ditolak.
func BolehHIV(sess auth.Session, ok bool, row loket.Baris, enc Encounter) bool {
	return ok && bolehHIV(sess, row, enc)
}

// resepTertutup menyatakan perubahan resep ditolak: kunjungan memuat data HIV dan izin menolak.
func resepTertutup(e Encounter, izin IzinHIV) bool {
	return izin != nil && KunjunganHIV(e) && !izin(e)
}

// dxIdxTertutup menyatakan diagnosis pada indeks idx adalah diagnosis HIV dan izin menolak.
func dxIdxTertutup(e *Encounter, idx int, izin IzinHIV) bool {
	return izin != nil && idx >= 0 && idx < len(e.Dx) && DxHIV(e.Dx[idx:idx+1]) && !izin(*e)
}
