package workspace

import "github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"

// Ubin adalah satu tujuan pada panel ikon di bawah bilah menu atas.
type Ubin struct {
	Nama string
	Ikon string
	Href string
	// Ringkas adalah keterangan satu baris di bawah nama ubin.
	Ringkas string
}

// Grup adalah satu tombol pada bilah menu atas beserta ubin-ubinnya.
type Grup struct {
	Slug string
	Nama string
	Ikon string
	Ubin []Ubin
}

// butirMenu adalah satu ubin beserta syarat tampilnya. Menu hanya merapikan tampilan:
// penolakan akses yang sebenarnya tetap dilakukan server per alamat (aturan di main.go).
type butirMenu struct {
	grup  string
	ubin  Ubin
	izin  auth.Izin // kosong bila tidak ada syarat izin
	peran []string  // bila terisi, hanya untuk peran-peran ini
}

var urutanGrup = []Grup{
	{Slug: "loket", Nama: "Loket", Ikon: "list-ordered"},
	{Slug: "pelayanan", Nama: "Pelayanan", Ikon: "stethoscope"},
	{Slug: "penunjang", Nama: "Penunjang", Ikon: "flask-conical"},
	{Slug: "laporan", Nama: "Laporan", Ikon: "chart-column"},
	{Slug: "manajemen", Nama: "Manajemen", Ikon: "clipboard-list"},
	{Slug: "admin", Nama: "Admin", Ikon: "wrench"},
}

// daftarMenu hanya memuat layar yang sudah ada di prototipe. Layar yang belum ada tetap
// ditampilkan sebagai kartu rencana (tanpa izin khusus) supaya cakupan terlihat.
var daftarMenu = []butirMenu{
	{grup: "loket", izin: auth.IzinLoket, ubin: Ubin{"Antrean dan pendaftaran", "list-ordered", "/rme/loket", "Daftar dan panggil pasien"}},
	{grup: "loket", izin: auth.IzinLoket, ubin: Ubin{"Master pasien", "users", "/rme/loket/pasien", "Cari dan daftarkan pasien"}},
	{grup: "loket", izin: auth.IzinKasir, ubin: Ubin{"Kasir", "receipt", "/rme/loket/kasir", "Retribusi dan kuitansi"}},

	{grup: "pelayanan", izin: auth.IzinAntreanPoli, ubin: Ubin{"Rawat jalan", "stethoscope", "/rme/poli", "Poli umum, gigi, KIA, dan lainnya"}},
	{grup: "pelayanan", izin: auth.IzinPeriksa, ubin: Ubin{"UGD, Rawat Inap, PONED", "ambulance", "/rme/igd", "Layanan 24 jam, terpisah dari rawat jalan"}},

	{grup: "penunjang", izin: auth.IzinApotek, ubin: Ubin{"Apotek", "pill", "/rme/apotek", "Resep, penyerahan, stok"}},
	{grup: "penunjang", izin: auth.IzinLab, ubin: Ubin{"Laboratorium", "flask-conical", "/rme/lab", "Worklist dan hasil"}},

	{grup: "laporan", izin: auth.IzinLaporan, ubin: Ubin{"Dasbor", "layout-dashboard", "/rme/dasbor", "Ringkasan unit"}},
	{grup: "laporan", izin: auth.IzinLaporan, ubin: Ubin{"Laporan PMK 31/2019", "chart-column", "/rme/laporan/pmk", "Formulir 1–20 dan tutup buku"}},
	{grup: "laporan", izin: auth.IzinLaporan, ubin: Ubin{"Laporan Klaster", "heart-pulse", "/rme/laporan/klaster", "PWS KIA, KB, Lansia, SPM"}},
	{grup: "laporan", izin: auth.IzinLaporan, ubin: Ubin{"Rekap wilayah", "map-pin", "/rme/laporan/wilayah", "Per desa dan per Puskesmas"}},

	{grup: "manajemen", peran: []string{"kapus", "pj_klaster", "admin_puskesmas"},
		ubin: Ubin{"P1–P2–P3", "clipboard-list", "/rencana/rme#m-manajemen", "Perencanaan, pelaksanaan, pengawasan"}},

	{grup: "admin", izin: auth.IzinAdmin, ubin: Ubin{"Jadwal dan poli", "clock", "/rme/admin/jadwal", "Jam pelayanan"}},
	{grup: "admin", izin: auth.IzinAdmin, ubin: Ubin{"Fitur Puskesmas", "toggle-right", "/rme/admin/fitur", "Saklar modul"}},
	{grup: "admin", izin: auth.IzinAdmin, ubin: Ubin{"Data pegawai", "users", "/rme/admin/pegawai", "NIP dan IHS"}},
	{grup: "admin", izin: auth.IzinAdmin, ubin: Ubin{"Akun dan peran", "key-round", "/rme/admin/akun", "Buat akun, atur peran"}},
	{grup: "admin", izin: auth.IzinAdmin, ubin: Ubin{"Monitoring bridging", "activity", "/rme/admin/bridging", "Antrean kirim SATUSEHAT"}},
	{grup: "admin", izin: auth.IzinAdmin, ubin: Ubin{"Status koneksi", "plug", "/rme/admin/koneksi", "BPJS, SATUSEHAT, lainnya"}},
	{grup: "admin", izin: auth.IzinAdmin, ubin: Ubin{"Master diagnosa", "database", "/rme/admin/diagnosa", "ICD-10"}},
	{grup: "admin", izin: auth.IzinAdmin, ubin: Ubin{"Master obat", "pill", "/rme/admin/obat", "Fornas dan KFA"}},
	{grup: "admin", izin: auth.IzinAdmin, ubin: Ubin{"Tindakan dan tarif", "receipt", "/rme/admin/tindakan", "Retribusi Perda"}},
	{grup: "admin", izin: auth.IzinAdmin, ubin: Ubin{"Wilayah kerja dan sarana", "map-pin", "/rme/admin/wilayah", "Desa, posyandu, sekolah"}},
	{grup: "admin", izin: auth.IzinAdmin, ubin: Ubin{"Jejak aktivitas", "history", "/rme/admin/jejak", "Log audit"}},
}

func tampil(b butirMenu, peran string) bool {
	if peran == "" {
		return true // pratinjau tanpa sesi (halaman rencana): semua ubin
	}
	if len(b.peran) > 0 {
		for _, p := range b.peran {
			if p == peran {
				return true
			}
		}
		return false
	}
	return b.izin == "" || auth.Boleh(peran, b.izin)
}

// MenuAtas menyusun grup dan ubin bilah menu atas untuk satu peran aktif. Izin dihitung dari
// peran aktif saja (AGENTS 3.6). Peran kosong (tanpa sesi) menampilkan seluruh ubin sebagai pratinjau.
// Grup tanpa ubin tidak ditampilkan.
func MenuAtas(peran string) []Grup {
	var out []Grup
	for _, g := range urutanGrup {
		g.Ubin = nil
		for _, b := range daftarMenu {
			if b.grup == g.Slug && tampil(b, peran) {
				g.Ubin = append(g.Ubin, b.ubin)
			}
		}
		if len(g.Ubin) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// Boleh dipakai template untuk menampilkan butir menu menurut izin peran aktif. Peran kosong
// (tanpa sesi, halaman rencana) dianggap boleh agar cakupan terlihat sebagai pratinjau.
func Boleh(peran, izin string) bool {
	return peran == "" || auth.Boleh(peran, auth.Izin(izin))
}
