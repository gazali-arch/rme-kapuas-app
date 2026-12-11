package web

// Base memuat bidang yang dipakai semua layout (judul, versi, lingkungan uji, batas waktu muat).
type Base struct {
	Version   string
	Title     string
	Staging   bool
	TimeoutMS int
	// Fokus menyembunyikan menu samping (rail) pada layar kerja; menu dibuka dengan klik di tepi kiri.
	Fokus bool
	// Keterangan pengguna yang sedang masuk (kosong bila tidak ada sesi).
	Pengguna      string
	PeranAktif    string
	PeranTersedia []string
}
