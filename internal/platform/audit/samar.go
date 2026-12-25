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
	// kfaPola: deret 8 digit atau lebih (kode KFA, NIK). Hanya disamarkan bila berdiri sendiri, yaitu tidak menempel pada
	// "/" atau "-": segmen kode desa di nomor setoran "ST/MANTANGAI/6203092005/20250101-150405" dan ID Posyandu
	// "pos-6203092005-01" adalah ID teknis dan dibiarkan.
	kfaPola = regexp.MustCompile(`[0-9]{8,}`)
)

// Samarkan mengganti pola isi klinis atau identitas yang tercatat pada jejak lama dengan Penanda: No. RM, kode ICD-10,
// dan deret 8 digit atau lebih (KFA, NIK). ID teknis (V-, P-, R-, U-), nomor kuitansi, nomor SBBK, dan tanggal tidak
// diubah. Hanya untuk tampilan; entri tersimpan tidak pernah diubah.
func Samarkan(s string) string {
	s = rmPola.ReplaceAllString(s, Penanda)
	s = icdPola.ReplaceAllString(s, Penanda)
	return samarkanKFA(s)
}

// samarkanKFA mengganti deret 8 digit atau lebih yang berdiri sendiri (dibatasi awal/akhir teks atau karakter selain
// huruf, angka, "/", "-", "_", ".").
func samarkanKFA(s string) string {
	idx := kfaPola.FindAllStringIndex(s, -1)
	if idx == nil {
		return s
	}
	tempel := func(c byte) bool {
		return c == '/' || c == '-' || c == '_' || c == '.' || (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
	}
	var b []byte
	akhir := 0
	for _, r := range idx {
		if (r[0] > 0 && tempel(s[r[0]-1])) || (r[1] < len(s) && tempel(s[r[1]])) {
			continue
		}
		b = append(b, s[akhir:r[0]]...)
		b = append(b, Penanda...)
		akhir = r[1]
	}
	return string(append(b, s[akhir:]...))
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
