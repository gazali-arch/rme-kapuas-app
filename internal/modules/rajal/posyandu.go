package rajal

// Pintu ekspor untuk e-Posyandu: penilaian kader memakai tabel dan aturan yang sama dengan CKG agar tidak ada logika
// hitung kedua. Penyaringan yang boleh dilihat kader (tanpa diagnosis dan nama program sensitif) dilakukan di modul
// posyandu.

// NilaiAmbang mencari kategori ambang CKG (data/klinis/ambang-ckg.csv) untuk nilai persepuluhan n.
func (c *Catalog) NilaiAmbang(jenis string, n int) (Ambang, bool) { return c.cariAmbang(jenis, n) }

// NilaiAmbangSekolah mencari kategori ambang CKG Sekolah (data/klinis/ckg-sekolah-ambang.csv) menurut umur (tahun).
func (c *Catalog) NilaiAmbangSekolah(pemeriksaan string, umur int, jk string, n int) (AmbangSekolah, bool) {
	return c.cariAmbangSekolah(pemeriksaan, umur, jk, n)
}

// PertumbuhanAnak menilai status pertumbuhan anak (BB/U, PB/U atau TB/U, BB/PB atau BB/TB, IMT/U) dari isian bb, tb,
// dan cara_ukur, sama dengan CKG balita.
func (c *Catalog) PertumbuhanAnak(f map[string]string, jk string, bulan int) []HasilCKG {
	return c.pertumbuhan(f, jk, bulan)
}

// PertumbuhanRemaja menilai IMT/U anak usia sekolah dan remaja, sama dengan CKG Sekolah.
func (c *Catalog) PertumbuhanRemaja(f map[string]string, jk string, bulan int) []HasilCKG {
	return c.pertumbuhanSekolah(f, jk, bulan)
}

// IMTPersepuluhan menghitung IMT (persepuluhan) dari berat dan tinggi badan dalam persepuluhan.
func IMTPersepuluhan(bb, tb int) int { return imtPersepuluhan(bb, tb) }

// TeksPersepuluhan menulis angka persepuluhan dengan koma desimal ("185" -> "18,5").
func TeksPersepuluhan(n int) string { return teksPersepuluhan(n) }
