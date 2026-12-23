package loket

// SamarkanAwal menampilkan n karakter (rune) awal dan mengganti sisanya dengan "*". Panjang hasil (dalam rune)
// sama dengan masukan. String kosong tetap kosong. n negatif dianggap 0. Bila masukan tidak lebih panjang dari n,
// satu karakter terakhir tetap ditutup supaya nilai pendek tidak tampil utuh.
func SamarkanAwal(s string, n int) string {
	r := []rune(s)
	if len(r) == 0 {
		return ""
	}
	if n < 0 {
		n = 0
	}
	if n >= len(r) {
		n = len(r) - 1
	}
	for i := n; i < len(r); i++ {
		r[i] = '*'
	}
	return string(r)
}

// Jumlah karakter awal yang tampil pada identitas sensitif untuk peran non-klinis (keputusan pemilik).
const (
	AwalNIK  = 2
	AwalNama = 3
)

// SamarkanNIKAwal menyamarkan NIK dengan 2 karakter awal (mis. "31**************"). Tidak mengubah NIKMask.
func SamarkanNIKAwal(nik string) string { return SamarkanAwal(nik, AwalNIK) }

// SamarkanNamaAwal menyamarkan nama dengan 3 karakter awal (mis. "Sar***").
func SamarkanNamaAwal(nama string) string { return SamarkanAwal(nama, AwalNama) }

// SamarkanAlamatAwal menyamarkan alamat dengan 3 karakter awal.
func SamarkanAlamatAwal(alamat string) string { return SamarkanAwal(alamat, AwalNama) }
