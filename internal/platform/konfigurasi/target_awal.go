package konfigurasi

// TargetAwal adalah satu target indikator yang tertulis eksplisit pada peraturan resmi, dimuat sebagai nilai awal jenis
// "target_mutu". Angka dan sumber diambil langsung dari teks peraturan di repositori referensi:
//   - Permenkes 30/2022 tentang Indikator Nasional Mutu, Profil Indikator Mutu di Puskesmas;
//   - Permenkes 6/2024 tentang Standar Teknis Pemenuhan Standar Pelayanan Minimal Kesehatan: Pasal 2 ayat (4) memuat 12
//     jenis pelayanan dasar kabupaten/kota, dan Pasal 3 ayat (3) menyatakan standar teknis ditujukan untuk pencapaian 100%
//     setiap tahun.
//
// Target kinerja klaster ILP, target PWS, dan target program lain tidak ada pada peraturan itu dan harus ditetapkan Dinkes
// atau SK Kepala Puskesmas; sengaja tidak diisi di sini.
type TargetAwal struct{ Kunci, Nama, Kelompok, Target, Satuan, Sumber string }

const (
	kelompokINM = "INM Puskesmas"
	kelompokSPM = "SPM Kabupaten/Kota"
)

func inm(kunci, nama, target, satuan string) TargetAwal {
	return TargetAwal{kunci, nama, kelompokINM, target, satuan, "Permenkes 30/2022, Profil Indikator Mutu di Puskesmas, kolom Target"}
}

func spm(kunci, nama, huruf string) TargetAwal {
	return TargetAwal{kunci, nama, kelompokSPM, "100", "persen", "Permenkes 6/2024 Pasal 2 ayat (4) huruf " + huruf + " dan Pasal 3 ayat (3): pencapaian 100% setiap tahun"}
}

// DaftarTargetAwal berisi 6 indikator mutu Puskesmas dan 12 jenis pelayanan dasar SPM kabupaten/kota.
var DaftarTargetAwal = []TargetAwal{
	inm("inm_kebersihan_tangan", "Kepatuhan kebersihan tangan", "85", "persen"),
	inm("inm_apd", "Kepatuhan penggunaan alat pelindung diri (APD)", "100", "persen"),
	inm("inm_identifikasi_pasien", "Kepatuhan identifikasi pasien", "100", "persen"),
	inm("inm_tb_so", "Keberhasilan pengobatan pasien TB semua kasus sensitif obat (SO)", "90", "persen"),
	inm("inm_anc_standar", "Ibu hamil yang mendapatkan pelayanan ANC sesuai standar", "100", "persen"),
	inm("inm_kepuasan_pasien", "Kepuasan pasien", "76.61", "skor"),
	spm("spm_ibu_hamil", "Pelayanan kesehatan ibu hamil", "a"),
	spm("spm_ibu_bersalin", "Pelayanan kesehatan ibu bersalin", "b"),
	spm("spm_bayi_baru_lahir", "Pelayanan kesehatan bayi baru lahir", "c"),
	spm("spm_balita", "Pelayanan kesehatan balita", "d"),
	spm("spm_usia_pendidikan_dasar", "Pelayanan kesehatan pada usia pendidikan dasar", "e"),
	spm("spm_usia_produktif", "Pelayanan kesehatan pada usia produktif", "f"),
	spm("spm_usia_lanjut", "Pelayanan kesehatan pada usia lanjut", "g"),
	spm("spm_hipertensi", "Pelayanan kesehatan penderita hipertensi", "h"),
	spm("spm_diabetes_melitus", "Pelayanan kesehatan penderita diabetes melitus", "i"),
	spm("spm_odgj_berat", "Pelayanan kesehatan orang dengan gangguan jiwa berat", "j"),
	spm("spm_terduga_tb", "Pelayanan kesehatan orang terduga tuberkulosis", "k"),
	spm("spm_risiko_hiv", "Pelayanan kesehatan orang dengan risiko terinfeksi HIV", "l"),
}

// Masukan menyusun isian konfigurasi untuk target ini. Semua target adalah batas minimal (capaian sama atau lebih baik).
func (t TargetAwal) Masukan() Masukan {
	return Masukan{Jenis: "target_mutu", Kunci: t.Kunci, BerlakuMulai: "2026-01-01", Oleh: "seed",
		Nilai:  map[string]string{"nama": t.Nama, "kelompok": t.Kelompok, "target": t.Target, "satuan": t.Satuan, "arah": "minimal", "sumber": t.Sumber},
		Alasan: "Target tertulis pada peraturan resmi (" + t.Sumber + "); nilai awal Desember 2026"}
}
