package workspace

import "github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"

// Ubin adalah satu tujuan pada panel ikon di bawah bilah menu atas.
type Ubin struct {
	Nama string
	Ikon string
	Href string
	// Ringkas adalah keterangan satu baris di bawah nama ubin.
	Ringkas string
	// Bagian adalah judul kelompok di dalam panel (kosong bila grup tidak dibagi).
	Bagian string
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
	grup   string
	ubin   Ubin
	bagian string    // judul kelompok di dalam panel grup
	izin   auth.Izin // kosong bila tidak ada syarat izin
	peran  []string  // bila terisi, hanya untuk peran-peran ini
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
	{grup: "loket", izin: auth.IzinLoket, ubin: Ubin{Nama: "Antrean dan pendaftaran", Ikon: "list-ordered", Href: "/rme/loket", Ringkas: "Daftar dan panggil pasien"}},
	{grup: "loket", izin: auth.IzinLoket, ubin: Ubin{Nama: "Master pasien", Ikon: "users", Href: "/rme/loket/pasien", Ringkas: "Cari dan daftarkan pasien"}},
	{grup: "loket", izin: auth.IzinKasir, ubin: Ubin{Nama: "Kasir", Ikon: "receipt", Href: "/rme/loket/kasir", Ringkas: "Retribusi dan kuitansi"}},

	{grup: "pelayanan", izin: auth.IzinAntreanPoli, ubin: Ubin{Nama: "Rawat jalan", Ikon: "stethoscope", Href: "/rme/poli", Ringkas: "Poli umum, gigi, KIA, dan lainnya"}},
	{grup: "pelayanan", izin: auth.IzinPustu, ubin: Ubin{Nama: "Pustu / UPKDK", Ikon: "house", Href: "/rme/pustu", Ringkas: "Layanan di titik layanan desa"}},
	{grup: "pelayanan", izin: auth.IzinPosyandu, ubin: Ubin{Nama: "e-Posyandu", Ikon: "baby", Href: "/rme/posyandu", Ringkas: "Timbang dan ukur sasaran Posyandu"}},
	{grup: "pelayanan", izin: auth.IzinIGD, ubin: Ubin{Nama: "UGD, Rawat Inap, PONED", Ikon: "ambulance", Href: "/rme/igd", Ringkas: "Layanan 24 jam, terpisah dari rawat jalan"}},

	{grup: "penunjang", izin: auth.IzinApotek, ubin: Ubin{Nama: "Apotek", Ikon: "pill", Href: "/rme/apotek", Ringkas: "Resep, penyerahan, stok"}},
	{grup: "penunjang", izin: auth.IzinLab, ubin: Ubin{Nama: "Laboratorium", Ikon: "flask-conical", Href: "/rme/lab", Ringkas: "Worklist dan hasil"}},

	{grup: "laporan", izin: auth.IzinLaporan, ubin: Ubin{Nama: "Dasbor", Ikon: "layout-dashboard", Href: "/rme/dasbor", Ringkas: "Ringkasan unit"}},
	{grup: "laporan", izin: auth.IzinLaporan, ubin: Ubin{Nama: "Laporan PMK 31/2019", Ikon: "chart-column", Href: "/rme/laporan/pmk", Ringkas: "Formulir 1–20 dan tutup buku"}},
	{grup: "laporan", izin: auth.IzinLaporan, ubin: Ubin{Nama: "Laporan Klaster", Ikon: "heart-pulse", Href: "/rme/laporan/klaster", Ringkas: "PWS KIA, KB, Lansia, SPM"}},
	{grup: "laporan", izin: auth.IzinLaporan, ubin: Ubin{Nama: "Data sarana", Ikon: "building", Href: "/rme/laporan/sarana", Ringkas: "Sarana dan tenaga Puskesmas"}},
	{grup: "laporan", izin: auth.IzinLaporan, ubin: Ubin{Nama: "Rekap Pustu / UPKDK", Ikon: "house", Href: "/rme/laporan/jejaring", Ringkas: "Per titik layanan desa"}},
	{grup: "laporan", izin: auth.IzinLaporan, ubin: Ubin{Nama: "Rekap Posyandu", Ikon: "baby", Href: "/rme/laporan/posyandu", Ringkas: "Catatan kader per Posyandu"}},
	{grup: "laporan", izin: auth.IzinLaporan, ubin: Ubin{Nama: "Kualitas data", Ikon: "badge-check", Href: "/rme/laporan/kualitas-data", Ringkas: "Keunikan, kelengkapan, akurasi, validitas"}},
	{grup: "laporan", izin: auth.IzinLaporan, ubin: Ubin{Nama: "PWS per desa", Ikon: "chart-column", Href: "/rme/laporan/pws", Ringkas: "Capaian layanan per desa"}},
	{grup: "laporan", izin: auth.IzinLaporanOrang, ubin: Ubin{Nama: "Kunjungan rumah", Ikon: "house", Href: "/rme/laporan/kunjungan-rumah", Ringkas: "Rekap mingguan kunjungan rumah nakes"}},
	{grup: "laporan", izin: auth.IzinLaporan, ubin: Ubin{Nama: "Rekap wilayah", Ikon: "map-pin", Href: "/rme/laporan/wilayah", Ringkas: "Per desa dan per Puskesmas"}},

	{grup: "manajemen", izin: auth.IzinManajemen,
		ubin: Ubin{Nama: "P1 Perencanaan", Ikon: "clipboard-list", Href: "/rme/manajemen/p1", Ringkas: "Prioritas, akar penyebab, RUK"}},
	{grup: "manajemen", izin: auth.IzinManajemen,
		ubin: Ubin{Nama: "P2 Lokakarya Mini", Ikon: "users", Href: "/rme/manajemen/p2", Ringkas: "Notulen, RTL, pemantauan"}},

	{grup: "admin", bagian: "Organisasi", izin: auth.IzinAdmin, ubin: Ubin{Nama: "Jadwal dan poli", Ikon: "clock", Href: "/rme/admin/jadwal", Ringkas: "Jam pelayanan dan poli aktif"}},
	{grup: "admin", bagian: "Organisasi", izin: auth.IzinAdmin, ubin: Ubin{Nama: "Fitur Puskesmas", Ikon: "toggle-right", Href: "/rme/admin/fitur", Ringkas: "Saklar modul sesuai kemampuan"}},
	{grup: "admin", bagian: "Organisasi", izin: auth.IzinAdmin, ubin: Ubin{Nama: "Data pegawai", Ikon: "users", Href: "/rme/admin/pegawai", Ringkas: "Kelompok tenaga, NIP, IHS"}},
	{grup: "admin", bagian: "Organisasi", izin: auth.IzinAdmin, ubin: Ubin{Nama: "Akun dan peran", Ikon: "key-round", Href: "/rme/admin/akun", Ringkas: "Akun petugas dan penugasan peran"}},
	{grup: "admin", bagian: "Organisasi", izin: auth.IzinAdmin, ubin: Ubin{Nama: "Ruang dan bed", Ikon: "building-2", Href: "/rme/admin/ruang", Ringkas: "Ruang perawatan dan tempat tidur"}},
	{grup: "admin", bagian: "Master data", izin: auth.IzinAdmin, ubin: Ubin{Nama: "Diagnosa", Ikon: "database", Href: "/rme/admin/diagnosa", Ringkas: "ICD-10 dan 144 diagnosis FKTP"}},
	{grup: "admin", bagian: "Master data", izin: auth.IzinAdmin, ubin: Ubin{Nama: "Tindakan dan tarif", Ikon: "receipt", Href: "/rme/admin/tindakan", Ringkas: "Tarif retribusi Perda"}},
	{grup: "admin", bagian: "Master data", izin: auth.IzinAdmin, ubin: Ubin{Nama: "Obat", Ikon: "pill", Href: "/rme/admin/obat", Ringkas: "Fornas dengan kode KFA"}},
	{grup: "admin", bagian: "Master data", izin: auth.IzinAdmin, ubin: Ubin{Nama: "Wilayah kerja dan sarana", Ikon: "map-pin", Href: "/rme/admin/wilayah", Ringkas: "Desa, Posyandu, sekolah"}},
	{grup: "admin", bagian: "Master data", izin: auth.IzinAdmin, ubin: Ubin{Nama: "Profil Puskesmas", Ikon: "hospital", Href: "/rme/admin/puskesmas", Ringkas: "Profil Puskesmas ini"}},
	{grup: "admin", bagian: "Master data", izin: auth.IzinAdmin, ubin: Ubin{Nama: "Master lain", Ikon: "archive", Href: "/rme/admin/lainnya", Ringkas: "Lab, imunisasi, asuransi"}},
	{grup: "admin", bagian: "Monitoring", izin: auth.IzinAdmin, ubin: Ubin{Nama: "Monitoring bridging", Ikon: "activity", Href: "/rme/admin/bridging", Ringkas: "Pengiriman gagal dan perbaikan"}},
	{grup: "admin", bagian: "Monitoring", izin: auth.IzinKlaimJKN, ubin: Ubin{Nama: "Klaim JKN non-kapitasi", Ikon: "receipt", Href: "/rme/klaim", Ringkas: "ANC, nifas, KB peserta BPJS"}},
	{grup: "admin", bagian: "Monitoring", izin: auth.IzinKredensial, ubin: Ubin{Nama: "Akun bridging", Ikon: "key-round", Href: "/rme/admin/kredensial", Ringkas: "PCare, SATUSEHAT, SISRUTE Puskesmas ini"}},
	{grup: "admin", bagian: "Monitoring", izin: auth.IzinAdmin, ubin: Ubin{Nama: "Status koneksi", Ikon: "plug", Href: "/rme/admin/koneksi", Ringkas: "SATUSEHAT, BPJS, SISRUTE, CKG"}},
	{grup: "admin", bagian: "Monitoring", izin: auth.IzinAdmin, ubin: Ubin{Nama: "Jejak aktivitas", Ikon: "history", Href: "/rme/admin/jejak", Ringkas: "Cuplikan audit log"}},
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
				u := b.ubin
				u.Bagian = b.bagian
				g.Ubin = append(g.Ubin, u)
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
