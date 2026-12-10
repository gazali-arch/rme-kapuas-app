package web

// Base memuat bidang yang dipakai semua layout (judul, versi, lingkungan uji, batas waktu muat).
type Base struct {
	Version   string
	Title     string
	Staging   bool
	TimeoutMS int
}
