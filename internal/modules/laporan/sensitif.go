package laporan

import (
	"net/http"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Penyamaran data sensitif (HIV, TB, jiwa berat) pada laporan per orang. Keputusan pemilik: peran non-klinis (Kapus,
// Admin, Dinkes) hanya melihat 2-3 karakter awal NIK, nama, dan alamat. Peran pemeriksa (izin periksa) tetap lengkap.
// Lihat docs/catatan-penyamaran-sensitif.md.

// teksDiagnosisSensitif menggantikan diagnosis pada baris sensitif di tampilan yang disamarkan.
const teksDiagnosisSensitif = "Diagnosis sensitif"

// DxHIV menyatakan ada diagnosis HIV. PERLU KONFIRMASI PEMILIK: repo belum punya daftar kode HIV, sehingga dipakai
// kategori ICD-10 B20 sampai B24 dan Z21.
func DxHIV(dx []rajal.Dx) bool {
	for _, d := range dx {
		switch rajal.KategoriICD(d.Kode) {
		case "B20", "B21", "B22", "B23", "B24", "Z21":
			return true
		}
	}
	return false
}

// DxSensitif menyatakan diagnosis TB (rajal.DxTB) atau HIV. Jiwa berat belum tercakup: repo belum punya daftar
// kodenya dan daftar baru tidak dikarang (perlu keputusan pemilik).
func DxSensitif(dx []rajal.Dx) bool { return rajal.DxTB(dx) || DxHIV(dx) }

// samarkanSensitif menyatakan peran aktif harus melihat baris sensitif secara tersamar: semua peran tanpa izin
// periksa. Tanpa sesi (uji unit) dianggap non-klinis.
func samarkanSensitif(r *http.Request) bool {
	sess, ok := auth.FromContext(r.Context())
	return !ok || !auth.Boleh(sess.Aktif.Peran, auth.IzinPeriksa)
}

// kunjunganSensitif menyatakan kunjungan ini sensitif: diagnosis TB/HIV atau berobat di poli sensitif.
func (h *Handler) kunjunganSensitif(b loket.Baris) bool {
	return b.Poli.Sensitif || DxSensitif(h.rj.Get(b.K.ID).Dx)
}

// pasienSensitif mengumpulkan ID pasien yang pernah punya kunjungan sensitif pada unit lingkup sebelum batas waktu.
func (h *Handler) pasienSensitif(l Lingkup, sampai time.Time) map[string]bool {
	out := map[string]bool{}
	for _, u := range l.Units {
		for _, b := range h.rj.Lk.KunjunganPeriode(u, time.Time{}, sampai) {
			if !out[b.K.PasienID] && h.kunjunganSensitif(b) {
				out[b.K.PasienID] = true
			}
		}
	}
	return out
}
