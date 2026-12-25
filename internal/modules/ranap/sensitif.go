package ranap

import (
	"net/http"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Penyamaran diagnosis sensitif (HIV, TB, jiwa berat) pada tampilan rawat inap. Sumber diagnosisnya dua: kunjungan
// rawat jalan/UGD asal (daftar "Menunggu diterima") dan diagnosis ranap itu sendiri (DxMasuk, Pulang.Dx).
//
// Aturan hak (keputusan sementara, lihat docs/catatan-ranap-satusehat-sensitif.md): ranap tidak punya pemeriksa
// rawat jalan, dan DPJP hanya tersimpan sebagai nama bebas (bukan UserID), sehingga tidak ada penanda andal "dokter
// ini DPJP episode ini". Poli TB tidak berlaku di ranap. Karena itu diagnosis sensitif tampil apa adanya HANYA bagi
// sesi dengan peran aktif dokter; perawat, bidan, dokter gigi, nakes Pustu, dan peran lain melihat
// rajal.TeksDxSensitif tanpa kode, nama, atau alias. Tanpa sesi: disamarkan.

// peranDokter adalah satu-satunya peran yang melihat diagnosis sensitif di rawat inap.
const peranDokter = "dokter"

// BolehDxSensitif menyatakan sesi (ok false: tanpa sesi) boleh melihat diagnosis sensitif apa adanya di rawat inap.
func BolehDxSensitif(sess auth.Session, ok bool) bool {
	return ok && sess.Aktif.Peran == peranDokter
}

func (h *Handler) bolehDx(r *http.Request) bool {
	sess, ok := auth.FromContext(r.Context())
	return BolehDxSensitif(sess, ok)
}

// DxSensitif menyatakan satu diagnosis tergolong sensitif: TB (rajal.DxTB), HIV, atau jiwa berat (daftar
// data/klinis/jiwa-berat-kode.csv), memakai definisi laporan.DxSensitif agar sama dengan penyamaran laporan.
func DxSensitif(d rajal.Dx) bool { return laporan.DxSensitif([]rajal.Dx{d}) }

// SamarkanDx mengembalikan salinan diagnosis dengan diagnosis sensitif diganti rajal.TeksDxSensitif tanpa kode.
// Urutan dan jumlah tetap. Data tersimpan tidak diubah.
func SamarkanDx(dx []rajal.Dx) []rajal.Dx {
	out := make([]rajal.Dx, len(dx))
	for i, d := range dx {
		if DxSensitif(d) {
			out[i] = rajal.Dx{Display: rajal.TeksDxSensitif, Kasus: d.Kasus}
			continue
		}
		out[i] = d
	}
	return out
}

// dxTampil mengembalikan dx apa adanya bila boleh, selain itu salinan tersamar.
func dxTampil(dx []rajal.Dx, boleh bool) []rajal.Dx {
	if boleh {
		return dx
	}
	return SamarkanDx(dx)
}

// kodeNonSensitif mengembalikan kode diagnosis yang tidak sensitif (isian awal diagnosis pulang bagi yang tak berhak).
func kodeNonSensitif(dx []rajal.Dx) []string {
	var out []string
	for _, d := range dx {
		if !DxSensitif(d) {
			out = append(out, d.Kode)
		}
	}
	return out
}

// tambahKodeSensitif menambahkan kode diagnosis sensitif dari dx ke kode yang belum memuatnya. Dipakai saat yang
// tak berhak memulangkan: isian diagnosis pulangnya tidak memuat kode sensitif (tak ditampilkan), jadi kode itu
// dibawa dari diagnosis masuk agar resume pulang tidak diam-diam kehilangan diagnosis.
func tambahKodeSensitif(kode []string, dx []rajal.Dx) []string {
	ada := map[string]bool{}
	for _, k := range kode {
		ada[strings.ToUpper(strings.TrimSpace(k))] = true
	}
	for _, d := range dx {
		k := strings.ToUpper(strings.TrimSpace(d.Kode))
		if DxSensitif(d) && !ada[k] {
			kode = append(kode, d.Kode)
			ada[k] = true
		}
	}
	return kode
}

// sudahAdaDx menyatakan kode sudah ada di daftar diagnosis.
func sudahAdaDx(dx []rajal.Dx, kode string) bool {
	for _, d := range dx {
		if d.Kode == kode {
			return true
		}
	}
	return false
}
