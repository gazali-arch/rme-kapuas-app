// Package workspace memuat katalog ruang kerja dan modul yang direncanakan (disusun dari PRD.md).
package workspace

// Data statis "Rencana Isi Aplikasi", disusun dari PRD.md. Fase mengikuti PRD Bagian 7 dan
// Bagian 12; yang tidak disebut di PRD ditandai "Belum dijadwalkan". Ini bukan fungsi aplikasi,
// hanya peta rencana agar tim dapat meninjau cakupan.

// Modul adalah satu menu/fitur yang direncanakan.
type Modul struct {
	Slug    string
	Nama    string
	Ikon    string
	Ringkas string
	Fase    string // "0", "1A", "1B", "2", "1A–1B", atau "-"
	Status  string // "prototipe" atau "rencana"
	Rujuk   string
	Rincian []string
	Badge   string // jumlah contoh pada rail (dummy)
	Href    string // tautan ke layar yang sudah ada di prototipe (kosong bila baru rencana)
}

// Link mengembalikan tautan menu pada rail: layar prototipe bila ada, jika tidak kartu rencana.
func (m Modul) Link(wsSlug string) string {
	if m.Href != "" {
		return m.Href
	}
	return "/rencana/" + wsSlug + "#m-" + m.Slug
}

// Tersedia menyatakan apakah modul sudah punya layar di prototipe.
func (m Modul) Tersedia() bool { return m.Href != "" }

// FaseLabel mengembalikan teks fase yang ramah dibaca.
func (m Modul) FaseLabel() string {
	if m.Fase == "-" {
		return "Belum dijadwalkan"
	}
	return "Fase " + m.Fase
}

// FaseClass mengembalikan kelas CSS untuk chip fase.
func (m Modul) FaseClass() string {
	switch m.Fase {
	case "0":
		return "f0"
	case "1A":
		return "f1a"
	case "1B":
		return "f1b"
	case "2":
		return "f2"
	case "1A–1B":
		return "f1a"
	}
	return "fx"
}

// Workspace adalah satu ruang kerja beserta menunya.
type Workspace struct {
	Slug    string
	Nama    string
	Ikon    string
	Ringkas string
	Peran   []string
	Menu    []Modul
}

// Catalog adalah daftar seluruh ruang kerja beserta menunya.
var Catalog = []*Workspace{
	{
		Slug: "rme", Nama: "RME Puskesmas", Ikon: "hospital",
		Ringkas: "26 Puskesmas, berbasis 5 klaster ILP. Satu layar satu fokus; maksimal 4–5 menu utama per peran saat dipakai (daftar di bawah adalah seluruh cakupan, bukan menu satu peran).",
		Peran:   []string{"kapus", "dokter", "perawat", "bidan", "apoteker_unit", "lab_analyst", "loket_kasir", "admin_puskesmas", "pj_klaster"},
		Menu: []Modul{
			{"dasbor", "Dasbor Kepala Puskesmas", "layout-dashboard", "KPI unit untuk Kapus dan Admin: 10 besar penyakit, peringatan W2/SKDR, capaian SPM, meteran KBK BPJS, antrean dan waktu tunggu, kelengkapan RME 24 jam, stok kritis/ED, alarm SIP/STR.", "1A", "prototipe", "PRD 3.1", []string{"Matriks kesiapan laporan desa dan tutup buku bulanan", "Action list wilayah kerja: TB mangkir, Bumil Risti, gizi buruk, PRB", "Alarm SIP/STR 3 bulan sebelum habis dan kalibrasi alkes"}, "", "/rme/dasbor"},
			{"antrean", "Antrean dan Loket", "list-ordered", "Pendaftaran, antrean, status BPJS, kasir retribusi dan QRIS. Loket tidak boleh melihat SOAP, diagnosis, atau hasil lab.", "1A", "prototipe", "PRD 3.1, 4.D.1", []string{"Pencarian cepat dan registrasi pasien baru (verifikasi Dukcapil/IHS, tanpa menyalin database penduduk)", "Kiosk mandiri dengan filter red flag (Fase 1B)", "TV ruang tunggu dengan suara, tanpa pita warna P2M", "Kasir: retribusi, QRIS Bank Kalteng, kunci surat keterangan"}, "12", "/rme/loket"},
			{"pasien", "Master Pasien", "users", "Pencarian lintas Puskesmas dengan drawer detail di sisi kanan.", "1A", "prototipe", "PRD 4.B", []string{"Cari by Nama, NIK, No. RM, No. BPJS, tanggal lahir", "Riwayat 10 kunjungan terakhir", "Resume lintas Puskesmas hanya dengan consent dan tercatat di audit log", "Soft-merge pasien darurat dan duplikat"}, "", "/rme/loket/pasien"},
			{"kunjungan", "Kunjungan Rawat Jalan", "stethoscope", "Empat mode layar otomatis dengan SOAP, TTV, e-resep, order lab, dan rujukan.", "1A", "prototipe", "PRD 4.A", []string{"Mode Kunjungan Sakit, Sehat, CKG, dan Lainnya", "Antropometri Z-Score WHO, askep SDKI/SLKI/SIKI, odontogram", "Peringatan klinis: alergi, Bumil Risti, TB mangkir", "Pre-flight check lokal non-blokir sebelum selesai", "Bridging otomatis ke SATUSEHAT dan P-Care"}, "", "/rme/poli"},
			{"igd", "UGD, Rawat Inap, dan PONED", "ambulance", "Enam tab terpadu untuk layanan 24 jam, termasuk mode jaga malam.", "1A", "prototipe", "PRD 4.C, 8B.E", []string{"Triase, persetujuan, SPR, serah terima IGD ke Ranap", "Asesmen medis dan keperawatan, risiko jatuh, EWS otomatis", "CPPT lintas shift dan e-MAR", "Partograf WHO, bukti sampel SHK, SKL", "Resume pulang dan paket klaim BPJS non-kapitasi", "Registrasi darurat malam, open billing, sub-stok lemari emergensi"}, "", "/rme/igd"},
			{"klaster", "Program per Klaster ILP", "heart-pulse", "Layanan program menurut siklus hidup.", "1A", "prototipe", "PRD 3.1, 4.D.4", []string{"Klaster 2: ANC, INC/PNC, bayi dan balita, SDIDTK, imunisasi, UKS", "Klaster 3: PTM, Prolanis, geriatri", "Klaster 4: TB, HIV, malaria, jiwa, SKDR W2, kegiatan luar gedung", "Impor Excel kegiatan luar gedung dengan pratinjau dry-run"}, "", "/rme/laporan/klaster"},
			{"farmasi", "Farmasi Puskesmas", "pill", "Antrean e-resep, telaah, stok unit dan Pustu (FEFO), LPLPO otomatis.", "1A", "prototipe", "PRD 3.1, 8.2", []string{"Etiket thermal 1 klik, racikan, obat kosong/tebus luar", "Peringatan alergi lintas kelas", "Guardrail penggunaan obat rasional (POR)", "Retur obat rawat inap"}, "5", "/rme/apotek"},
			{"lab", "Laboratorium", "flask-conical", "Worklist order, validasi LOINC cepat, rujuk sampel ke Labkesda.", "1A", "prototipe", "PRD 3.1", []string{"Hasil terkirim ke RME", "Pemetaan LOINC"}, "3", "/rme/lab"},
			{"laporan", "Laporan dan PWS", "chart-column", "Pelaporan wajib berjenjang dan pemantauan wilayah.", "1A–1B", "prototipe", "PRD 4.D.5–7, 12", []string{"20 Form SIP PMK 31/2019 dengan aturan zero reporting (lengkap di Fase 1B)", "PWS KIA Form 1–4 (Fase 1A); PWS Klaster 3 dan 4 (Fase 1B)", "PWS per desa dan per Posyandu dengan 4 kuadran dan garis target", "Tutup buku tgl 1–5 dan auto-lock tgl 5 pukul 23:59 WIB", "Ekspor bukti SPM ter-masking (Fase 1B)"}, "", "/rme/laporan/pmk"},
			{"manajemen", "Manajemen P1–P2–P3", "clipboard-list", "Siklus perencanaan, pelaksanaan, dan pengawasan Klaster 1.", "-", "prototipe", "PRD 9", []string{"Pengingat P1 dan Gap Analyzer per desa", "SMD otomatis (agregat tanpa identitas) dan MMD", "Kalkulator sasaran 3 lapis", "Asisten Lokmin dan RTL/PDCA", "Status keterlaksanaan ke e-PKP (integrasi e-PKP: Fase 2)"}, "", "/rme/manajemen/p1"},
			{"kinerja", "e-Kinerja Mandiri", "badge-check", "Rekap bukti kinerja per pegawai untuk e-Kinerja BKD, tanpa identitas pasien.", "1B", "prototipe", "PRD 3.1, 8.4", []string{"Unduh xlsx/PDF per periode", "Tanpa NIK, nama pasien, alamat, atau diagnosis sensitif"}, "", "/rme/kinerja"},
			{"admin", "Administrasi Puskesmas", "wrench", "Pengaturan operasional kontekstual dan akun bridging Puskesmas (PCare, SATUSEHAT, SISRUTE).", "1A", "prototipe", "PRD 3.1, 10", []string{"Akun dan penugasan role dari katalog", "Jadwal poli dan shift, ruang dan bed", "Saklar modul per Puskesmas", "Trusted Device dan delegasi Plh", "Monitoring bridging unit dengan Perbaiki dan Kirim Ulang", "Akun bridging milik Puskesmas, terenkripsi, hanya Admin Puskesmas (AGENTS 14)"}, "", "/rme/admin/akun"},
		},
	},
	{
		Slug: "pustu", Nama: "Pustu / UPKDK", Ikon: "house",
		Ringkas: "Jejaring 231 desa/kelurahan. Tablet atau HP lebih dulu, PWA offline-first.",
		Peran:   []string{"nakes_pustu"},
		Menu: []Modul{
			{"layanan", "Layanan Desa Tanpa Sinyal", "smartphone", "Catat kunjungan rumah dan kunjungan baru di HP saat sinyal lambat atau hilang; terkirim saat tersambung.", "1A", "prototipe", "PRD 3.2", []string{"PWA dengan antrean IndexedDB dan client_mutation_id", "Draf disahkan dengan PIN setelah online", "Pemeriksaan, resep, dan retribusi tetap harus online", "Biner Go dan SQLite untuk PC ditunda"}, "", "/rme/pustu/luring"},
			{"pws", "PWS Desa", "chart-column", "Capaian layanan per desa wilayah binaan dari kunjungan yang tercatat.", "1A", "prototipe", "PRD 11", []string{"Sembilan indikator ringkas, pasien unik per bulan", "Bukan PWS resmi: belum ada target dan kuadran"}, "", "/rme/pustu/pws"},
			{"mingguan", "Rekap Mingguan", "calendar-days", "Rekap kunjungan dan kegiatan desa per minggu.", "1A", "prototipe", "PRD 3.2", []string{"Dasar laporan mingguan ke Puskesmas"}, "", "/rme/pustu/mingguan"},
			{"stok", "Sub-stok Obat Desa", "package", "Stok obat desa terhubung ke Puskesmas induk.", "1A", "prototipe", "PRD 3.2", []string{"Pemakaian obat memotong sub-stok desa", "Riwayat pasien terpadu dengan Puskesmas induk"}, "", "/rme/pustu#h-obat"},
			{"laporan", "Konfirmasi Laporan Desa", "file-text", "Pre-check data offline tertunda dan konfirmasi selesai bulan ini (tgl 1–3).", "1A", "rencana", "PRD 4.D.7", []string{"Rekap gabungan desa", "Tombol Konfirmasi Selesai Bulan Ini"}, "", ""},
			{"impor", "Impor Excel", "file-text", "Unggah rekap kegiatan luar gedung dari template resmi.", "1A", "rencana", "PRD 4.D.4", []string{"Pratinjau hijau/kuning/merah", "Anti-duplikasi"}, "", ""},
			{"tindak", "Rekap Kader dan Pemantauan", "clipboard-list", "Rekap kegiatan kader dan pemantauan dari Pustu ke kader per Posyandu.", "1A–1B", "prototipe", "PRD 12.5", []string{"Daftar tindak lanjut memakai kode generik, tanpa diagnosis (AGENTS 11.7)", "Daftar sasaran belum terlayani otomatis dari mesin PWS lengkap menyusul"}, "", "/rme/pustu/rekap-kader"},
		},
	},
	{
		Slug: "posyandu", Nama: "e-Posyandu", Ikon: "baby",
		Ringkas: "Untuk kader balita, lansia, dan remaja. Sangat sederhana, tanpa diagnosis klinis.",
		Peran:   []string{"kader_posyandu"},
		Menu: []Modul{
			{"aksi", "Aksi Utama Kader", "hand-heart", "Empat tombol aksi besar untuk pencatatan cepat.", "1A", "prototipe", "PRD 3.3", []string{"Tidak menampilkan riwayat pengobatan atau diagnosis sensitif"}, "", "/rme/posyandu"},
			{"offline", "Penyimpanan Offline dan Cadangan", "wifi-off", "PWA dengan IndexedDB dan tombol Unduh Cadangan Data Offline.", "1A", "prototipe", "PRD 3.3", []string{"Unduhan .json/.xlsx", "Pengguna iOS memakai input manual cepat atau impor Excel"}, "", "/rme/posyandu/luring"},
			{"impor", "Impor BNBA dan Template Excel", "file-text", "Impor BNBA ASIK/SSI agar kader tidak kerja ganda.", "1A", "prototipe", "PRD 3.3", []string{"Template Excel resmi aplikasi"}, "", "/rme/posyandu/impor"},
			{"timbangan", "Timbangan Bluetooth", "scan-line", "Pembacaan timbangan standar pada Chrome Android/desktop.", "1B", "rencana", "PRD 3.3, 4.D.2", []string{"Hanya mengisi form (human-in-the-loop)", "Safari iOS tidak mendukung Web Bluetooth"}, "", ""},
			{"kunjungan", "Daftar Kunjungan Rumah", "users", "Daftar tindak lanjut generik (nama, alamat, tindakan) tanpa kondisi sensitif.", "1A–1B", "prototipe", "PRD 12.6", []string{"Daftar offline dibatasi dan kedaluwarsa", "Akses dan unduhan tercatat di audit log"}, "", "/rme/posyandu/kunjungan"},
		},
	},
	{
		Slug: "gfk", Nama: "GFK Kabupaten", Ikon: "pill",
		Ringkas: "Gudang Farmasi Kabupaten. Tanpa data pasien sama sekali.",
		Peran:   []string{"gfk"},
		Menu: []Modul{
			{"stok", "Stok Pusat", "warehouse", "Batch, ED, dan FEFO.", "1A", "prototipe", "PRD 3.4", []string{"Radar ED dan stok kritis GFK", "Radar 26 Puskesmas menyusul"}, "", "/gfk/stok"},
			{"lplpo", "LPLPO 26 Puskesmas", "clipboard-list", "Permintaan dan pelaporan obat dari Puskesmas.", "1A", "prototipe", "PRD 3.4", []string{"Rekap permintaan 26 Puskesmas dari stok unit"}, "", "/gfk/lplpo"},
			{"sbbk", "SBBK dan Distribusi", "truck", "SBBK PDF otomatis yang langsung menambah stok Puskesmas dan Pustu.", "1A", "prototipe", "PRD 3.4", []string{"Cetak HTML; PDF ber-QR via Typst menyusul"}, "", "/gfk/sbbk"},
			{"radar", "Radar Kedaluwarsa", "triangle-alert", "Batch obat kedaluwarsa, kritis, dan mendekati ED di Apotek 26 Puskesmas.", "1A", "prototipe", "PRD 3.4", []string{"Hanya angka obat, tanpa data pasien", "Ambang dari parameter LPLPO berversi"}, "", "/gfk/radar"},
			{"smile", "Integrasi SSL-SMILE", "refresh-cw", "Pertukaran data logistik obat nasional.", "2", "rencana", "PRD 3.4, 7", []string{}, "", ""},
		},
	},
	{
		Slug: "labkesda", Nama: "Labkesda", Ikon: "microscope",
		Ringkas: "Laboratorium kesehatan daerah menerima rujukan sampel dari 26 Puskesmas.",
		Peran:   []string{"lab_analyst"},
		Menu: []Modul{
			{"spesimen", "Pelacakan Spesimen", "scan-line", "Diterima, Diperiksa, Validasi PJ, Selesai dengan kode spesimen.", "1A", "prototipe", "PRD 3.5", []string{"Parameter LOINC", "Pemindai barcode perangkat keras menyusul"}, "", "/labkesda"},
			{"hasil", "Hasil dan Cetak", "file-text", "PDF ber-QR via Typst dan kirim otomatis ke RME pengirim.", "1A", "prototipe", "PRD 3.5", []string{"Hasil terkirim otomatis ke RME pengirim", "PDF ber-QR via Typst dan cek keaslian QR menyusul"}, "", "/labkesda"},
			{"mandiri", "Pasien Mandiri", "user-round", "Pasien datang sendiri tanpa rujukan: daftar, retribusi tunai, ambil sampel, hasil, validasi.", "1A", "prototipe", "PRD 3.5", []string{"Tarif Labkesda menurut Perda 9/2025", "Kondisi spesimen, nilai rujukan, dan daftar periksa validasi (KMK 2011/2022)", "Cetak PDF hasil dan kirim WhatsApp menyusul"}, "", "/labkesda/mandiri"},
			{"lis", "Integrasi Alat (LIS)", "server", "Disiapkan untuk pengembangan lanjutan.", "-", "rencana", "PRD 3.5", []string{}, "", ""},
		},
	},
	{
		Slug: "dinkes", Nama: "A-Dinkes", Ikon: "shield-check",
		Ringkas: "Admin dan pimpinan Dinas, lintas bidang. Akses VPN/IP kantor dan wajib TOTP.",
		Peran:   []string{"dinkes_bidang", "superadmin_it"},
		Menu: []Modul{
			{"dasbor", "Peringatan Dini dan GIS", "map", "SKDR/KLB, 12 indikator SPM, stunting, peta sebaran penyakit (hanya internal).", "1A", "prototipe", "PRD 3.6, 8B.G", []string{"Peta choropleth, tidak tampil di portal publik", "Tahap 1: W2/SKDR dan SPM Usia Produktif; indikator SPM lain dan stunting menunggu sumber data"}, "", "/dinkes/peringatan"},
			{"petadesa", "Peta Desa", "map", "Batas 231 desa per kecamatan dengan tema penduduk, Posyandu, UPKDK, sekolah, dan capaian PWS.", "1A", "prototipe", "PRD 3.6", []string{"Peta dasar OpenStreetMap opsional", "Angka kecil pada tema PWS disamarkan", "Tidak ada data pasien"}, "", "/dinkes/peta-desa"},
			{"sync", "Sync Monitoring Bridging", "refresh-cw", "Pantauan SATUSEHAT dan P-Care dengan tombol Kirim Ulang.", "1A", "prototipe", "PRD 3.6, 10", []string{"Tahap 1: jumlah antrean SATUSEHAT per Puskesmas, hanya baca", "Kirim Ulang dan P-Care menyusul"}, "", "/dinkes/sinkron"},
			{"tutupbuku", "Tutup Buku 26 Puskesmas", "calendar-days", "Status VERIFIED_ON_TIME atau AUTO_LOCKED_SYSTEM.", "1A", "prototipe", "PRD 4.D.7", []string{"Status per Puskesmas", "Buka kunci sementara (1–7 hari, alasan wajib) hanya oleh Admin A-Dinkes dan tercatat"}, "", "/dinkes/tutup-buku"},
			{"bridging", "Konfigurasi Bridging dan API", "key-round", "Kredensial tingkat kabupaten (Dukcapil). Akun PCare, SATUSEHAT, dan SISRUTE diisi Admin Puskesmas; statusnya di Sync Monitoring.", "1A", "rencana", "PRD 14, AGENTS 14", []string{"Token dienkripsi AES-256-GCM", "A-Dinkes hanya melihat status kredensial Puskesmas"}, "", ""},
			{"brankas", "Brankas Arsip Terpadu", "archive", "Laporan terkunci, rekap absen, KAK/TOR/RAB BOK, dengan batas pandang per bidang.", "1A", "prototipe", "PRD 8B.A", []string{"Tanpa akun bersama", "Akun peninjau sementara untuk Inspektorat/BPK menyusul"}, "", "/dinkes/brankas"},
			{"konfigurasi", "Konfigurasi Berversi", "settings", "Terminologi, rasio sasaran dan CBR, indikator dan target PWS, bank pertanyaan SMD.", "1A", "prototipe", "PRD 11, 12", []string{"Tidak ditulis tetap di kode", "Modul laporan dan manajemen membacanya bertahap"}, "", "/dinkes/konfigurasi"},
			{"sistem", "Panel Kesehatan Sistem", "server", "Query lambat, antrean gagal (DLQ), kapasitas disk, uji restore backup.", "1A", "prototipe", "PRD 6.6", []string{"Peringatan partisi bulan depan belum ada", "Kapasitas disk hanya terbaca di server Linux"}, "", "/dinkes/sistem"},
		},
	},
	{
		Slug: "publik", Nama: "Portal Publik dan Pasien", Ikon: "map-pin",
		Ringkas: "Halaman terbuka untuk masyarakat dan portal akses mandiri pasien.",
		Peran:   []string{"umum", "pasien"},
		Menu: []Modul{
			{"beranda", "Beranda dan Peta Wilayah", "map", "Peta kabupaten dengan zoom bertingkat dan drill-down ke kecamatan.", "0", "prototipe", "PRD 4.E", []string{"Data batas dari GeoJSON", "Profil Puskesmas dengan 4 tab (isi masih kosong)"}, "", ""},
			{"qr", "Cek Keaslian QR", "qr-code", "Lapis 1 publik menampilkan status dan nama ter-masking.", "0", "prototipe", "PRD 8B.D", []string{"Prototipe: hanya kode contoh"}, "", ""},
			{"login", "Layar Masuk Split-screen", "lock", "Per portal, dengan bingkai berpendar.", "0", "prototipe", "PRD 4.E.3", []string{"Prototipe: simulasi, bukan autentikasi"}, "", ""},
			{"kiosk", "Kiosk Antrean Mandiri", "list-ordered", "Chromium kiosk dengan cetak thermal otomatis.", "1B", "rencana", "PRD 4.D.1", []string{}, "", ""},
			{"pasien", "Portal Pasien KIA dan Lansia", "baby", "Buku KIA dan Buku Lansia digital, baca saja, login 3 faktor.", "1B", "rencana", "PRD 4.F", []string{"Hasil sensitif ditahan (Pasal 33 UU PDP)", "Kode akses hangus saat kunjungan baru"}, "", ""},
		},
	},
}

// BySlug mengembalikan ruang kerja menurut slug, atau nil.
func BySlug(slug string) *Workspace {
	for _, w := range Catalog {
		if w.Slug == slug {
			return w
		}
	}
	return nil
}

// layarPrototipe memetakan modul yang sudah punya layar di prototipe (slug ruang kerja, slug modul, tautan).
var layarPrototipe = []struct{ ws, modul, href string }{
	{"rme", "antrean", "/rme/loket"},
	{"rme", "kunjungan", "/rme/poli"},
	{"rme", "farmasi", "/rme/apotek"},
	{"rme", "lab", "/rme/lab"},
	{"rme", "igd", "/rme/igd"},
	{"rme", "laporan", "/rme/laporan/pmk"},
	{"rme", "dasbor", "/rme/dasbor"},
	{"rme", "pasien", "/rme/loket/pasien"},
	{"rme", "admin", "/rme/admin/jadwal"},
}

func init() {
	for _, l := range layarPrototipe {
		if w := BySlug(l.ws); w != nil {
			for i := range w.Menu {
				if w.Menu[i].Slug == l.modul {
					w.Menu[i].Href = l.href
					w.Menu[i].Status = "prototipe"
				}
			}
		}
	}
}
