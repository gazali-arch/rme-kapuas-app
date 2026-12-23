package pws

import (
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// Penyamaran rekap kunjungan rumah untuk peran tanpa izin periksa (keputusan pemilik; lihat
// docs/catatan-penyamaran-kunjungan-rumah.md).

// Kode katalog kunjungan rumah (data/klinis/kunjungan-rumah.csv) yang menandai data sensitif. Kode ini tidak dikarang:
// ketiganya ada di katalog. PANTAU_OBAT pada alasan dan kegiatan menyebut TB, gangguan jiwa, dan HIV; TBC adalah
// kelompok sasaran. PERLU KONFIRMASI PEMILIK: penandaan semua baris "pantau minum obat" (termasuk hipertensi dan
// diabetes) sebagai sensitif karena katalog tidak membedakan penyakitnya.
const (
	KRAlasanPantauObat   = "PANTAU_OBAT"
	KRKegiatanPantauObat = "PANTAU_OBAT"
	KRKelompokTBC        = "TBC"
)

// TeksAlasanGenerik menggantikan alasan "pantau minum obat" yang menyebut nama penyakit pada baris tersamar.
const TeksAlasanGenerik = "Pantauan pengobatan"

// TeksNoRMDisembunyikan tampil pada kolom No. RM untuk peran tanpa izin periksa.
const TeksNoRMDisembunyikan = "—"

// krSensitif menyatakan kunjungan rumah ini sendiri terkait TB (atau data katalog) menurut data yang ada: alasan atau kegiatan
// pantau minum obat, kelompok sasaran TBC, diagnosis TB, atau poli sensitif.
func krSensitif(b loket.Baris, e rajal.Encounter) bool {
	if e.Fields["kr_alasan"] == KRAlasanPantauObat || b.Poli.Sensitif || rajal.DxTB(e.Dx) {
		return true
	}
	for _, k := range e.Multi["kr_kegiatan"] {
		if k == KRKegiatanPantauObat {
			return true
		}
	}
	for _, k := range e.Multi["kr_kelompok"] {
		if k == KRKelompokTBC {
			return true
		}
	}
	return false
}

// SamarkanRekap mengembalikan salinan rekap untuk peran tanpa izin periksa. No. RM disembunyikan di semua baris.
// Baris sensitif: nama memakai loket.SamarkanNamaAwal (3 karakter awal; nama pendek tetap tertutup sebagian), alasan
// "pantau minum obat" diganti teks generik. Baris lain: nama lengkap bila identitas (Kapus), selain itu penyamaran
// lama (inisial). Ringkasan jumlah, urutan, dan banyak baris tidak berubah, sehingga tidak ada angka khusus baris
// tersamar. VID dan PasienID dikosongkan. Sensitif harus sudah dihitung pemanggil (termasuk riwayat pasien; HIV dan jiwa berat tidak
// bisa dinilai di sini karena laporan.DxHIV dan laporan.DxJiwaBerat ada di paket yang mengimpor pws). Rekap asli tidak diubah.
func SamarkanRekap(r RekapMinggu, identitas bool) RekapMinggu {
	baris := make([]BarisMinggu, len(r.Baris))
	for i, b := range r.Baris {
		switch {
		case b.Sensitif:
			b.Nama = loket.SamarkanNamaAwal(b.Nama)
			if b.AlasanKode == KRAlasanPantauObat {
				b.Alasan = TeksAlasanGenerik
			}
		case !identitas:
			b.Nama = loket.Pasien{Nama: b.Nama}.NamaSamar()
		}
		b.NoRM = TeksNoRMDisembunyikan
		b.AlasanKode = ""
		b.VID = ""
		b.PasienID = ""
		baris[i] = b
	}
	r.Baris = baris
	return r
}
