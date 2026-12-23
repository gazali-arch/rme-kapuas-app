package rajal

import "strings"

// Skrining dan pencatatan sementara terduga TB serta kasus TB. Pencatatan resmi kasus TB dilakukan pengelola program di
// SITB (Sistem Informasi Tuberkulosis); RME hanya mencatat pasien TB yang berkunjung ke Puskesmas dan belum terhubung ke
// SITB (bridging direncanakan kemudian). Mengikuti Pedoman Nasional Pelayanan Kedokteran (PNPK) Tata Laksana
// Tuberkulosis 2019 (repo referensi juknis/tb), hlm. 14-24 (nomor cetak halaman). Aplikasi hanya mencatat dan
// mengingatkan: tidak menetapkan diagnosis TB, klasifikasi, rejimen obat, ataupun dosis OAT. Dosis dan rejimen (termasuk
// TB anak dan TB RO) mengikuti juknis dan keputusan dokter.

// ButirTB adalah satu gejala pada skrining TB paru (PNPK hlm. 14).
type ButirTB struct{ Kode, Nama string }

// GejalaTB adalah gejala klinis TB paru. Lima gejala pertama adalah gejala utama, sisanya gejala lain.
var GejalaTB = []ButirTB{
	{"batuk2m", "Batuk 2 minggu atau lebih"}, {"dahak", "Batuk berdahak"}, {"darah", "Dahak bercampur darah"},
	{"nyeri", "Nyeri dada"}, {"sesak", "Sesak napas"},
	{"malaise", "Malaise"}, {"bb", "Penurunan berat badan"}, {"nafsu", "Nafsu makan menurun"},
	{"menggigil", "Menggigil"}, {"demam", "Demam"}, {"keringat", "Berkeringat di malam hari"},
}

// Pilihan isian TB.
var (
	OpsiPeriksaTB    = []string{"Belum diperiksa", "TCM TB", "Mikroskopis BTA", "Dirujuk untuk TCM", "Biakan"}
	OpsiHasilTCM     = []string{"MTB tidak terdeteksi", "MTB terdeteksi, rifampisin sensitif", "MTB terdeteksi, rifampisin resistan", "MTB terdeteksi, rifampisin indeterminate", "Tidak ada hasil, error, atau invalid"}
	OpsiHasilBTA     = []string{"Negatif", "Positif"}
	OpsiHIVTB        = []string{"Belum ditawarkan", "Tes HIV dilakukan, hasil negatif", "Tes HIV dilakukan, hasil positif", "Menolak tes", "Hasil negatif dalam 2 bulan terakhir"}
	OpsiKlasifikasiB = []string{"Terkonfirmasi bakteriologis", "Terdiagnosis klinis"}
	// Riwayat pengobatan menurut PNPK TB 2019 hlm. 16-17 (kasus baru, lalu kasus dengan riwayat pengobatan).
	OpsiRiwayatTB  = []string{"Kasus baru (belum pernah mendapat OAT 1 bulan atau lebih)", "Kambuh", "Pengobatan setelah gagal", "Setelah loss to follow up", "Kasus lain-lain", "Riwayat pengobatan tidak diketahui"}
	OpsiLokasiTB   = []string{"TB paru", "TB ekstra paru"}
	OpsiYaTidakTB  = []string{"Ya", "Tidak", "Tidak diketahui"}
	OpsiHamilTB    = []string{"Hamil", "Tidak hamil", "Tidak berlaku"}
	OpsiTuberkulin = []string{"Positif", "Negatif", "Tidak dilakukan"}
	// Hasil pengobatan menurut PNPK TB 2019 Tabel 3.3.
	OpsiHasilAkhirTB = []string{"Sembuh", "Pengobatan lengkap", "Pengobatan gagal", "Meninggal", "Putus obat", "Tidak dievaluasi"}
)

const (
	hasilTCMResistan      = "MTB terdeteksi, rifampisin resistan"
	hasilTCMIndeterminate = "MTB terdeteksi, rifampisin indeterminate"
)

// KodeTB mengembalikan seluruh isian bagian TB (daftar putih penyimpanan).
func (c *Catalog) KodeTB() []string {
	out := []string{"tb_kontak", "tb_periksa", "tb_hasil_tcm", "tb_hasil_bta", "tb_foto", "tb_hiv", "tb_klasifikasi", "tb_sitb", "tb_catatan",
		// Variabel Modul Tuberkulosis SATUSEHAT yang dicatat sementara di RME (playbook TB, Tabel 2).
		"tb_riwayat", "tb_lokasi", "tb_dm", "tb_hamil", "tb_tcm_kode", "tb_tuberkulin", "tb_skor_anak", "tb_bcg",
		"tb_hiv_edukasi_tgl", "tb_oat_panduan", "tb_oat_mulai", "tb_hasil_akhir", "tb_hasil_akhir_tgl"}
	for _, g := range GejalaTB {
		out = append(out, "tb_g_"+g.Kode)
	}
	return out
}

// DxTB menyatakan apakah ada diagnosis tuberkulosis (ICD-10 A15 sampai A19).
func DxTB(dx []Dx) bool {
	for _, d := range dx {
		switch KategoriICD(d.Kode) {
		case "A15", "A16", "A17", "A18", "A19":
			return true
		}
	}
	return false
}

// TBTerisi menyatakan ada isian TB yang diisi petugas (termasuk status HIV).
func TBTerisi(f map[string]string) bool { return TBTerisiAkses(f, true) }

// TBTerisiAkses seperti TBTerisi; bila hiv false (pemakai tidak berhak atas data HIV), isian status HIV
// (isianTBHIV) tidak dihitung. Kunjungan yang hanya berisi status HIV tidak dianggap berisi bagian TB bagi mereka,
// sehingga keberadaan status HIV tidak bocor lewat bagian TB yang terbuka, daftar TB, peringatan, atau audit.
func TBTerisiAkses(f map[string]string, hiv bool) bool {
	for k, v := range f {
		if !strings.HasPrefix(k, "tb_") || strings.TrimSpace(v) == "" {
			continue
		}
		if !hiv && contains(isianTBHIV, k) {
			continue
		}
		return true
	}
	return false
}

// GejalaUtamaTB menghitung gejala utama TB paru yang ditandai (lima gejala pertama).
func GejalaUtamaTB(f map[string]string) int {
	n := 0
	for _, g := range GejalaTB[:5] {
		if f["tb_g_"+g.Kode] == "ya" {
			n++
		}
	}
	return n
}

// PeringatanTB memeriksa bagian TB (lunak): pemeriksaan bakteriologis, hasil TCM yang perlu tindak lanjut, status HIV,
// dan pencatatan register. Hanya berlaku bila ada diagnosis TB atau bagian TB sudah diisi.
func PeringatanTB(e Encounter) []Peringatan { return PeringatanTBAkses(e, true) }

// PeringatanTBAkses seperti PeringatanTB; bila hiv false (pemakai tidak berhak atas data HIV), peringatan yang
// menyangkut status HIV tidak disertakan.
func PeringatanTBAkses(e Encounter, hiv bool) []Peringatan {
	f := e.Fields
	dx := DxTB(e.Dx)
	if !dx && !TBTerisiAkses(f, hiv) {
		return nil
	}
	var w []Peringatan
	periksa := f["tb_periksa"]
	if periksa == "" || periksa == "Belum diperiksa" {
		w = append(w, Peringatan{"tb-bakteri", "Terduga atau pasien TB: pemeriksaan bakteriologis (TCM TB, mikroskopis BTA, atau biakan) belum dicatat. PNPK TB: semua terduga TB menjalani pemeriksaan bakteriologis; diagnosis tidak dibenarkan hanya dari foto toraks atau pemeriksaan serologis.", "tb"})
	}
	switch f["tb_hasil_tcm"] {
	case hasilTCMResistan:
		w = append(w, Peringatan{"tb-rr", "Hasil TCM rifampisin resistan: ikuti alur TB resistan obat (rujuk ke fasilitas TB RO). Bila pasien bukan kriteria terduga TB RO, ulangi TCM dan gunakan hasil terakhir (PNPK TB hlm. 23-24).", "tb"})
	case hasilTCMIndeterminate:
		w = append(w, Peringatan{"tb-indet", "Hasil TCM indeterminate: ulangi TCM. Bila hasil tetap sama, berikan OAT lini 1 serta lakukan biakan dan uji kepekaan (PNPK TB hlm. 24).", "tb"})
	}
	if hiv && dx && (f["tb_hiv"] == "" || f["tb_hiv"] == "Belum ditawarkan") {
		w = append(w, Peringatan{"tb-hiv", "Status HIV pasien TB belum dicatat. PNPK TB (Standar 14): konseling dan tes HIV untuk semua pasien TB atau terduga TB, kecuali ada hasil negatif dalam dua bulan terakhir.", "tb"})
	}
	if dx && f["tb_klasifikasi"] == "" {
		w = append(w, Peringatan{"tb-klasifikasi", "Klasifikasi kasus TB (terkonfirmasi bakteriologis atau terdiagnosis klinis) belum dipilih.", "tb"})
	}
	if dx && (f["tb_riwayat"] == "" || f["tb_lokasi"] == "") {
		w = append(w, Peringatan{"tb-registrasi", "Data registrasi TB belum lengkap: riwayat pengobatan dan lokasi anatomis (paru atau ekstra paru) diperlukan untuk pencatatan di SITB.", "tb"})
	}
	if dx && f["tb_sitb"] != "ya" {
		w = append(w, Peringatan{"tb-sitb", "Kasus TB belum ditandai sudah dicatat di SITB (Sistem Informasi Tuberkulosis). RME hanya pencatat sementara; pencatatan resmi kasus TB ada di SITB.", "tb"})
	}
	return w
}

// halamanTB adalah data bagian TB pada layar pemeriksaan.
type halamanTB struct {
	Gejala, Lain                                  []ButirTB
	Aktif                                         bool // ada diagnosis TB atau isian TB: bagian dibuka
	Periksa, HasilTCM, HasilBTA, HIV, Klasifikasi []string
	Riwayat, Lokasi, YaTidak, Hamil, Tuberkulin   []string
	HasilAkhir                                    []string
	Utama                                         int
	BolehHIV                                      bool // isian status HIV di bagian TB hanya tampil bagi yang berhak
}

func halamanTBDari(e Encounter, bolehHIV bool) *halamanTB {
	return &halamanTB{BolehHIV: bolehHIV, Gejala: GejalaTB[:5], Lain: GejalaTB[5:], Aktif: DxTB(e.Dx) || TBTerisiAkses(e.Fields, bolehHIV),
		Periksa: OpsiPeriksaTB, HasilTCM: OpsiHasilTCM, HasilBTA: OpsiHasilBTA, HIV: OpsiHIVTB, Klasifikasi: OpsiKlasifikasiB,
		Riwayat: OpsiRiwayatTB, Lokasi: OpsiLokasiTB, YaTidak: OpsiYaTidakTB, Hamil: OpsiHamilTB, Tuberkulin: OpsiTuberkulin,
		HasilAkhir: OpsiHasilAkhirTB, Utama: GejalaUtamaTB(e.Fields)}
}
