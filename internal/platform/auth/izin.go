package auth

// Izin adalah satu kemampuan yang dapat diberikan kepada peran.
type Izin string

// Daftar izin pada prototipe. Izin dihitung dari SATU peran aktif saja, tidak dari gabungan semua peran (AGENTS 3.6).
const (
	IzinLoket         Izin = "loket"               // pendaftaran dan antrean loket
	IzinKasir         Izin = "kasir"               // retribusi dan kuitansi
	IzinIdentitas     Izin = "pasien.identitas"    // melihat identitas dasar pasien
	IzinAntreanPoli   Izin = "poli.antrean"        // melihat antrean poli
	IzinPeriksa       Izin = "periksa"             // mengisi dan melihat isi pemeriksaan (SOAP, diagnosis, resep)
	IzinAdmin         Izin = "admin.puskesmas"     // Administrasi Puskesmas
	IzinPengaturan    Izin = "pengaturan"          // pengaturan pribadi
	IzinApotek        Izin = "apotek"              // antrean resep, penyerahan obat, stok obat Puskesmas
	IzinLab           Izin = "lab"                 // worklist, pengisian, dan validasi hasil laboratorium Puskesmas
	IzinLaporan       Izin = "laporan"             // laporan agregat Puskesmas (LB-1) dan rute agregat lain; daftar per orang butuh IzinLaporanOrang
	IzinLaporanKab    Izin = "laporan.kabupaten"   // laporan agregat seluruh Puskesmas (Dinkes), tanpa identitas pasien
	IzinLaporanOrang  Izin = "laporan.orang"       // daftar laporan per orang (F15, F19, kunjungan rumah); bukan untuk Dinkes (angka agregat saja)
	IzinIsiLaporan    Izin = "laporan.isi"         // mengisi angka laporan yang belum tercatat di RME (Puskesmas sendiri)
	IzinSahkanLaporan Izin = "laporan.sahkan"      // mengesahkan laporan bulanan Puskesmas (tutup buku), hanya Kapus
	IzinKelolaAkun    Izin = "akun.kelola"         // membuat akun dan menugaskan peran di Puskesmas sendiri (AGENTS 3.6 Lapis 2)
	IzinKinerja       Izin = "kinerja.mandiri"     // melihat dan mengunduh rekap kinerja milik akun sendiri
	IzinIGD           Izin = "igd"                 // UGD, Rawat Inap, dan PONED (layanan 24 jam di gedung Puskesmas)
	IzinPustu         Izin = "pustu"               // layanan titik jejaring desa (Pustu/UPKDK), terbatas pada desa penugasan
	IzinManajemen     Izin = "manajemen"           // P1–P2–P3 Klaster 1 Manajemen (AGENTS 8.1): Kapus, PJ Klaster, Admin
	IzinPosyandu      Izin = "posyandu"            // e-Posyandu: pencatatan kader di Posyandu penugasan (PRD 3.3)
	IzinDinkes        Izin = "dinkes"              // ruang kerja A-Dinkes (/dinkes): pantauan lintas Puskesmas, hanya peran Dinkes
	IzinLabkesda      Izin = "labkesda"            // ruang kerja Labkesda (/labkesda); selain izin, petugas wajib bertugas di Labkesda
	IzinGFK           Izin = "gfk"                 // ruang kerja GFK Kabupaten (/gfk): stok pusat, LPLPO, SBBK. Tanpa data pasien
	IzinGFKRekap      Izin = "gfk.rekap"           // ringkasan agregat pengajuan obat (LPLPO) untuk GFK dan Dinkes, tanpa data pasien
	IzinPersalinan    Izin = "persalinan"          // catatan persalinan (PONED): peran rawat inap dan nakes Pustu (hanya persalinan di titik layanannya)
	IzinKlaimJKN      Izin = "klaim.jkn"           // daftar kerja klaim non-kapitasi JKN (nama dan nomor kartu peserta, tanpa diagnosis)
	IzinKredensial    Izin = "bridging.kredensial" // mengisi kredensial bridging PCare/SATUSEHAT/SISRUTE Puskesmas sendiri (AGENTS 14)
	IzinKopSurat      Izin = "kop.surat"           // mengubah kop surat Puskesmas sendiri (model, teks, logo); Kapus hanya melihat
)

// matriks memetakan kode peran (katalog AGENTS 3.6) ke izin. Loket dan Kasir sengaja tidak memegang IzinPeriksa:
// peran itu dilarang melihat SOAP, diagnosis, atau hasil lab (AGENTS Bagian 3 nomor 2).
var matriks = map[string][]Izin{
	"loket_kasir": {IzinLoket, IzinKasir, IzinIdentitas, IzinPengaturan},
	"dokter":      {IzinAntreanPoli, IzinPeriksa, IzinIGD, IzinPersalinan, IzinIdentitas, IzinPengaturan, IzinKinerja},
	"dokter_gigi": {IzinAntreanPoli, IzinPeriksa, IzinIGD, IzinPersalinan, IzinIdentitas, IzinPengaturan, IzinKinerja},
	"perawat":     {IzinAntreanPoli, IzinPeriksa, IzinIGD, IzinPersalinan, IzinIdentitas, IzinPengaturan, IzinKinerja},
	"bidan":       {IzinAntreanPoli, IzinPeriksa, IzinIGD, IzinPersalinan, IzinIdentitas, IzinPengaturan, IzinKinerja},
	// nakes_pustu memeriksa pasien di titik layanan desanya. Isi pemeriksaan dibuka lewat layar Rawat Jalan yang
	// sama, tetapi hanya untuk kunjungan di desa penugasannya (dicek di modul rajal). Tanpa antrean poli dan UGD.
	"nakes_pustu":         {IzinPustu, IzinPeriksa, IzinPersalinan, IzinIdentitas, IzinPengaturan, IzinKinerja},
	"kapus":               {IzinAdmin, IzinKlaimJKN, IzinLaporan, IzinLaporanOrang, IzinIsiLaporan, IzinSahkanLaporan, IzinManajemen, IzinIdentitas, IzinPengaturan},
	"admin_puskesmas":     {IzinAdmin, IzinKelolaAkun, IzinKredensial, IzinKopSurat, IzinKlaimJKN, IzinLaporan, IzinLaporanOrang, IzinIsiLaporan, IzinManajemen, IzinPengaturan},
	"apoteker_unit":       {IzinApotek, IzinIdentitas, IzinPengaturan, IzinKinerja},
	"lab_analyst":         {IzinLab, IzinLabkesda, IzinIdentitas, IzinPengaturan, IzinKinerja},
	"pj_klaster":          {IzinLaporan, IzinLaporanOrang, IzinIsiLaporan, IzinManajemen, IzinPengaturan},
	"koordinator_program": {IzinPengaturan},
	// Kader hanya mencatat kegiatan Posyandunya. Tanpa izin periksa, identitas lengkap, atau laporan (AGENTS 3.2, 11.7).
	"kader_posyandu": {IzinPosyandu, IzinPengaturan},
	"dinkes_bidang":  {IzinLaporan, IzinLaporanKab, IzinDinkes, IzinGFKRekap, IzinPengaturan},
	// gfk: Zero Patient Data (AGENTS 3.2). Tanpa izin identitas, periksa, laporan klinis, maupun layar Puskesmas.
	"gfk": {IzinGFK, IzinGFKRekap, IzinPengaturan},
}

// Boleh menyatakan apakah peran memegang izin. Peran tidak dikenal tidak memegang izin apa pun.
func Boleh(peran string, izin Izin) bool {
	for _, i := range matriks[peran] {
		if i == izin {
			return true
		}
	}
	return false
}

// landingPeran menimpa halaman awal untuk peran tertentu (Kepala Puskesmas langsung ke dasbor unit).
var landingPeran = map[string]string{"kapus": "/rme/dasbor", "dinkes_bidang": "/dinkes", "gfk": "/gfk"}

// Landing mengembalikan halaman awal setelah masuk atau berganti peran.
func Landing(peran string) string {
	if p, ok := landingPeran[peran]; ok {
		return p
	}
	switch {
	case Boleh(peran, IzinPustu):
		return "/rme/pustu"
	case Boleh(peran, IzinPosyandu):
		return "/rme/posyandu"
	case Boleh(peran, IzinLoket):
		return "/rme/loket"
	case Boleh(peran, IzinApotek):
		return "/rme/apotek"
	case Boleh(peran, IzinLab):
		return "/rme/lab"
	case Boleh(peran, IzinAntreanPoli):
		return "/rme/poli"
	case Boleh(peran, IzinAdmin):
		return "/rme/admin/jadwal"
	}
	return "/rme/pengaturan/preferensi"
}
