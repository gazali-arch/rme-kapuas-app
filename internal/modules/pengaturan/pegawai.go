package pengaturan

import "strings"

// Pegawai adalah satu baris master pegawai Puskesmas. Seluruhnya DATA CONTOH: nama, NIP, dan nomor IHS fiktif.
// Pada sistem sebenarnya nomor IHS Practitioner diambil dari SATUSEHAT oleh bridging yang dikelola A-Dinkes.
type Pegawai struct {
	Kelompok, NIP, IHS, Nama, Akun string
	Aktif                          bool
}

// PegawaiBaris adalah satu baris hasil saringan dengan nomor urut.
type PegawaiBaris struct {
	Pegawai
	No int
}

// Kelompok pegawai mengikuti contoh e-Pus: kelompok tenaga lalu jenisnya.
var kelompokPegawai = []string{
	"TENAGA MEDIS - Dokter",
	"TENAGA MEDIS - Dokter Gigi",
	"TENAGA KEPERAWATAN - Perawat",
	"TENAGA KEPERAWATAN - Bidan",
	"TENAGA KEFARMASIAN - Apoteker",
	"TENAGA KEFARMASIAN - Asisten Apoteker",
	"TENAGA GIZI",
	"TENAGA KESEHATAN MASYARAKAT",
	"TENAGA KESEHATAN LINGKUNGAN",
	"TENAGA TEKNOLOGI LABORATORIUM MEDIK",
	"TENAGA NON-KESEHATAN - Administrasi",
}

var pegawaiContoh = []Pegawai{
	{"TENAGA MEDIS - Dokter", "198001012005011001", "IHS-CONTOH-0001", "dr. Contoh Satu", "kapus1", true},
	{"TENAGA MEDIS - Dokter", "198502022010012002", "IHS-CONTOH-0002", "dr. Contoh Dua", "dokter1", true},
	{"TENAGA MEDIS - Dokter Gigi", "", "", "drg. Contoh Tiga", "", true},
	{"TENAGA KEPERAWATAN - Perawat", "199003032015011003", "IHS-CONTOH-0004", "Perawat Contoh Empat", "perawat1", true},
	{"TENAGA KEPERAWATAN - Perawat", "", "", "Perawat Contoh Lima", "", true},
	{"TENAGA KEPERAWATAN - Bidan", "199204042016012004", "IHS-CONTOH-0006", "Bidan Contoh Enam", "bidan1", true},
	{"TENAGA KEPERAWATAN - Bidan", "", "IHS-CONTOH-0007", "Bidan Contoh Tujuh", "", true},
	{"TENAGA KEFARMASIAN - Asisten Apoteker", "199305052018012005", "", "Asisten Apoteker Contoh Delapan", "", true},
	{"TENAGA GIZI", "199406062019012006", "IHS-CONTOH-0009", "Nutrisionis Contoh Sembilan", "", true},
	{"TENAGA NON-KESEHATAN - Administrasi", "", "", "Petugas Loket Contoh Sepuluh", "loket1", true},
	{"TENAGA NON-KESEHATAN - Administrasi", "", "", "Admin Contoh Sebelas", "admin1", true},
	{"TENAGA KEPERAWATAN - Perawat", "198807072012011007", "IHS-CONTOH-0012", "Perawat Contoh Dua Belas (mutasi)", "nonaktif1", false},
}

// PegawaiFilter menyaring daftar pegawai. Status "" atau "aktif" hanya yang aktif, "nonaktif" yang nonaktif, "semua" keduanya.
func PegawaiFilter(status, kelompok, q string) []PegawaiBaris {
	q = strings.ToLower(strings.TrimSpace(q))
	var out []PegawaiBaris
	for _, p := range pegawaiContoh {
		switch status {
		case "semua":
		case "nonaktif":
			if p.Aktif {
				continue
			}
		default:
			if !p.Aktif {
				continue
			}
		}
		if kelompok != "" && p.Kelompok != kelompok {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(p.Nama+" "+p.NIP+" "+p.IHS), q) {
			continue
		}
		out = append(out, PegawaiBaris{p, len(out) + 1})
	}
	return out
}
