package rajal

import (
	"strconv"

	"github.com/gazali-arch/rme-kapuas-app/internal/antropometri"
)

// Penapisan sasaran PMT (Pemberian Makanan Tambahan) berbahan pangan lokal bagi ibu hamil dan balita bermasalah gizi,
// menurut Keputusan Dirjen Kesehatan Primer dan Komunitas HK.02.02/B/576/2025 (repo referensi juknis/gizi). Fungsi di sini
// hanya menandai sasaran dan lama PMT dari ukuran yang sudah dicatat. Aplikasi tidak menetapkan diagnosis, tidak
// memutuskan rujukan, dan tidak mengganti pemeriksaan red flag atau penyakit penyerta oleh dokter.

// Lama PMT lokal balita menurut masalah gizi (juknis hlm. 39): BB tidak naik 14 hari, BB kurang 28 hari, gizi kurang 56 hari.
// Ibu hamil KEK atau risiko KEK: minimal 120 hari (hlm. 16).
const (
	HariPMTBBTidakNaik = 14
	HariPMTBBKurang    = 28
	HariPMTGiziKurang  = 56
	HariPMTIbuHamil    = 120
)

// Batas ukuran sasaran ibu hamil (juknis hlm. 11), dalam persepuluhan: IMT pra hamil atau trimester 1 < 18,5 kg/m²
// (KEK) dan LiLA < 23,5 cm (risiko KEK).
const (
	BatasIMTKEK  = 185
	BatasLiLAKEK = 235
)

// Usia balita sasaran PMT lokal: 6 sampai 59 bulan (juknis hlm. 7).
const (
	BulanMinPMT  = 6
	BulanMaksPMT = 59
)

const pemeriksaanPMT = "Sasaran PMT pangan lokal (Kepdirjen 576/2025)"

// PenapisanPMTBalita menandai sasaran PMT lokal balita dari zona SD hasil konfirmasi antropometri. Urutan mengikuti alur
// konfirmasi juknis hlm. 30: gizi buruk (BB/PB atau BB/TB di bawah -3 SD) bukan sasaran PMT lokal; gizi kurang (-3 SD
// sampai kurang dari -2 SD) 56 hari; BB kurang (BB/U kurang dari -2 SD) 28 hari. Balita yang BB-nya tidak naik pada
// penimbangan rutin (14 hari) tidak dapat dinilai di sini karena kenaikan BB antar bulan tidak tercatat pada layar ini.
// Stunting (PB/U atau TB/U kurang dari -2 SD) menambah catatan rujukan setelah satu siklus PMT.
func PenapisanPMTBalita(bulan int, zBBU antropometri.Zona, adaBBU bool, zBBPB antropometri.Zona, adaBBPB bool, zPBU antropometri.Zona, adaPBU bool) []HasilCKG {
	if bulan < BulanMinPMT || bulan > BulanMaksPMT {
		return nil
	}
	stunting := adaPBU && zPBU <= antropometri.Min3Min2
	var h HasilCKG
	switch {
	case adaBBPB && zBBPB == antropometri.BawahMin3:
		h = HasilCKG{Hasil: "Gizi buruk: bukan sasaran PMT lokal", Abnormal: true,
			TindakLanjut: "Tata laksana gizi buruk mengikuti Pedoman Pencegahan dan Tata Laksana Gizi Buruk pada Balita yang berlaku (juknis hlm. 21)."}
	case adaBBPB && zBBPB == antropometri.Min3Min2:
		h = HasilCKG{Hasil: "Gizi kurang: sasaran PMT lokal " + strconv.Itoa(HariPMTGiziKurang) + " hari", Abnormal: true,
			TindakLanjut: tindakPMTBalita(HariPMTGiziKurang)}
	case adaBBU && zBBU <= antropometri.Min3Min2:
		hasil := "Berat badan kurang: sasaran PMT lokal " + strconv.Itoa(HariPMTBBKurang) + " hari"
		tl := tindakPMTBalita(HariPMTBBKurang)
		if !adaBBPB {
			hasil += " bila hasil BB/PB atau BB/TB bukan gizi kurang atau buruk"
			tl = "Konfirmasi dahulu dengan BB/PB atau BB/TB. " + tl
		}
		h = HasilCKG{Hasil: hasil, Abnormal: true, TindakLanjut: tl}
	default:
		if stunting {
			return []HasilCKG{{Pemeriksaan: pemeriksaanPMT, Hasil: "Stunting tanpa masalah gizi akut: bukan sasaran PMT lokal", Abnormal: true,
				TindakLanjut: "Rujuk ke RS untuk tata laksana stunting (juknis hlm. 29)."}}
		}
		return nil
	}
	h.Pemeriksaan = pemeriksaanPMT
	if stunting && !(adaBBPB && zBBPB == antropometri.BawahMin3) {
		h.TindakLanjut += " Disertai stunting: rujuk ke RS untuk tata laksana stunting setelah selesai satu siklus PMT lokal."
	}
	return []HasilCKG{h}
}

func tindakPMTBalita(hari int) string {
	return "Pemeriksaan red flag atau penyakit penyerta oleh dokter; PMT lokal " + strconv.Itoa(hari) +
		" hari kaya protein hewani; stimulasi perkembangan, edukasi dan konseling pemberian makan serta pencegahan infeksi; timbang BB setiap minggu (target naik minimal 50 g per kg BB per minggu); bila BB tidak naik dalam 2 minggu rujuk ke RS."
}

// PenapisanPMTIbuHamil menandai sasaran PMT lokal ibu hamil dari LiLA dan IMT yang tercatat pada Kunjungan Sehat.
// IMT hanya dipakai bila usia kehamilan kurang dari 12 minggu, sesuai definisi KEK (IMT pra hamil atau trimester 1).
func PenapisanPMTIbuHamil(f map[string]string) []HasilCKG {
	var kek, risiko bool
	var nilai string
	if uk, err := strconv.Atoi(f["anc_uk"]); err == nil && uk >= 0 && uk < 12 {
		bb, okB := Persepuluhan(f["bb"])
		tb, okT := Persepuluhan(f["tb"])
		if okB && okT && tb > 300 {
			if imt := imtPersepuluhan(bb, tb); imt > 0 && imt < BatasIMTKEK {
				kek, nilai = true, "IMT "+teksPersepuluhan(imt)+" kg/m² (usia kehamilan "+f["anc_uk"]+" minggu)"
			}
		}
	}
	if lila, ok := Persepuluhan(f["lila"]); ok && lila > 0 && lila < BatasLiLAKEK {
		risiko = true
		if nilai != "" {
			nilai += "; "
		}
		nilai += "LiLA " + teksPersepuluhan(lila) + " cm"
	}
	if !kek && !risiko {
		return nil
	}
	hasil := "Ibu hamil risiko KEK: sasaran PMT lokal minimal " + strconv.Itoa(HariPMTIbuHamil) + " hari"
	if kek {
		hasil = "Ibu hamil KEK: sasaran PMT lokal minimal " + strconv.Itoa(HariPMTIbuHamil) + " hari"
	}
	return []HasilCKG{{Pemeriksaan: pemeriksaanPMT, Nilai: nilai, Hasil: hasil, Abnormal: true,
		TindakLanjut: "Pemeriksaan oleh dokter; PMT lokal setiap hari minimal 120 hari disertai edukasi dan konseling gizi; ANC rutin; pantau kenaikan BB setiap bulan terhadap Tabel 1.1 atau grafik Buku KIA; periksa kadar Hb (anemia ringan Hb 10-10,9 g/dL: TTD; Hb di bawah 10: rujuk ke RS); bila ada penyakit atau komplikasi kehamilan yang tidak dapat ditangani di Puskesmas, rujuk ke RS."}}
}
