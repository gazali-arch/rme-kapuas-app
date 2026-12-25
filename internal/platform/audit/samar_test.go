package audit_test

import (
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestSamarkanPositif(t *testing.T) {
	const p = audit.Penanda
	for masuk, want := range map[string]string{
		"CREATE diagnosis B20 V-0005":                 "CREATE diagnosis " + p + " V-0005",
		"CREATE diagnosis J06.9 V-0005":               "CREATE diagnosis " + p + " V-0005",
		"CREATE diagnosis A15.01 V-1":                 "CREATE diagnosis " + p + " V-1",
		"CREATE resep 92004603 V-0005":                "CREATE resep " + p + " V-0005",
		"CREATE resep 92000892 lanjutan resep dokter": "CREATE resep " + p + " lanjutan resep dokter",
		"CREATE resep 92000892":                       "CREATE resep " + p,
		"V-0005 U-003 (RM-100008)":                    "V-0005 U-003 " + p,
		"RM-100001":                                   p,
		"nik 6203010101900001":                        "nik " + p,
		"20250102":                                    p, // batas yang diketahui: tanggal 8 digit tanpa pemisah dianggap KFA (tidak dipakai di jejak)
		"UPDATE template Z00":                         "UPDATE template " + p,
		"a B20 dan C97.1 dan F20.0":                   "a " + p + " dan " + p + " dan " + p,
	} {
		if got := audit.Samarkan(masuk); got != want {
			t.Errorf("Samarkan(%q) = %q, want %q", masuk, got, want)
		}
	}
}

// TestSamarkanNegatif: ID teknis, nomor dokumen, tanggal, dan angka kecil tidak boleh disamarkan.
func TestSamarkanNegatif(t *testing.T) {
	for _, s := range []string{
		"V-0005", "P-0008", "R-0001", "U-003", "V-0005 U-003",
		"CREATE kunjungan V-0005 U-003",
		"pkm-mantangai", "KW/MANTANGAI/2025/01/0001", "V-0005 KW/KAPUAS/2025/01/0012",
		"SBBK/GFK/2025/0001", "SBBK-KOR/GFK/2025/0002", "LAB-2025-0001",
		"ST/MANTANGAI/6203010/20250101-150405",    // cap waktu nomor setoran
		"ST/MANTANGAI/6203092005/20250101-150405", // kode desa asli (62.03.09.2005 tanpa titik) di nomor setoran
		"ASSIGN posyandu kader_posyandu pos-6203092005-01",
		"CREATE setoran ST/MANTANGAI/6203092005/20261224-081500 V-0005",
		// Batas yang diketahui: deret yang menempel pada pemisah dibiarkan (penulis jejak tidak memakai bentuk ini).
		"kfa-92004603", "92004603-01", "resep 92004603.",
		"2025-01-02", "2025-01", "BACKDATE_ENTRY pustu 2025-01-02",
		"DESA 6203.01", "Rp1000000 3 kuitansi", "EXPORT_DATA LPLPO pkm-a 2025-01",
		"1234567", "B2", "B200", "AB20", "B20X", "UPDATE pemeriksaan", "bagian sensitif: HIV",
		"LOGIN", "dokter1", "",
	} {
		if got := audit.Samarkan(s); got != s {
			t.Errorf("Samarkan(%q) = %q, tidak boleh berubah", s, got)
		}
	}
}

func TestSamarkanEntriTidakMengubahAsli(t *testing.T) {
	asli := []audit.Entri{{Aksi: "CREATE diagnosis B20", Target: "V-0005 (RM-100008)", Username: "dokter1"}}
	out := audit.SamarkanDaftar(asli)
	if out[0].Aksi != "CREATE diagnosis "+audit.Penanda || out[0].Target != "V-0005 "+audit.Penanda || out[0].Username != "dokter1" {
		t.Errorf("hasil = %+v", out[0])
	}
	if asli[0].Aksi != "CREATE diagnosis B20" || asli[0].Target != "V-0005 (RM-100008)" {
		t.Errorf("entri asli berubah: %+v", asli[0])
	}
}
