package audit

import "regexp"

// Penanda adalah pengganti isi yang disamarkan pada tampilan jejak.
const Penanda = "[disamarkan]"

var (
	// rmPola: No. RM lama, mis. "RM-100008" atau "(RM-100008)". Kurung ikut dibuang agar tidak tersisa "()".
	rmPola = regexp.MustCompile(`\(?\bRM-[0-9]+\)?`)
	// icdPola: kode ICD-10 lama, satu huruf (A-Z) + 2 digit + opsional ".d" atau ".dd", berdiri sendiri sebagai kata.
	// "U-003", "V-0005", "P-0008" tidak cocok karena ada tanda hubung setelah huruf.
	icdPola = regexp.MustCompile(`\b[A-Z][0-9]{2}(?:\.[0-9]{1,2})?\b`)
	// kfaPola: deret 8 digit atau lebih (kode KFA, NIK) berdiri sendiri. Cap waktu "20250101-150405" pada nomor setoran
	// ikut tertangkap lalu dikembalikan apa adanya oleh ganti.
	kfaPola = regexp.MustCompile(`\b[0-9]{8,}(?:-[0-9]{6})?\b`)
)

// Samarkan mengganti pola isi klinis atau identitas yang tercatat pada jejak lama dengan Penanda: No. RM, kode ICD-10,
// dan deret 8 digit atau lebih (KFA, NIK). ID teknis (V-, P-, R-, U-), nomor kuitansi, nomor SBBK, dan tanggal tidak
// diubah. Hanya untuk tampilan; entri tersimpan tidak pernah diubah.
func Samarkan(s string) string {
	s = rmPola.ReplaceAllString(s, Penanda)
	s = icdPola.ReplaceAllString(s, Penanda)
	return kfaPola.ReplaceAllStringFunc(s, func(m string) string {
		for _, c := range m {
			if c == '-' { // cap waktu nomor setoran, bukan kode obat
				return m
			}
		}
		return Penanda
	})
}

// SamarkanEntri mengembalikan salinan entri dengan Aksi dan Target disamarkan.
func SamarkanEntri(e Entri) Entri {
	e.Aksi = Samarkan(e.Aksi)
	e.Target = Samarkan(e.Target)
	return e
}

// SamarkanDaftar menyamarkan setiap entri pada salinan daftar; daftar asli tidak diubah.
func SamarkanDaftar(xs []Entri) []Entri {
	out := make([]Entri, len(xs))
	for i, e := range xs {
		out[i] = SamarkanEntri(e)
	}
	return out
}
