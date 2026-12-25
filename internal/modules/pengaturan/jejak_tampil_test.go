package pengaturan_test

import (
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pengaturan"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// TestJejakTampilMenyamarkanEntriLama: entri lama yang masih memuat kode ICD-10, KFA, dan No. RM disamarkan pada
// tampilan halaman jejak, sedangkan ID teknis dan nomor setoran tetap terbaca.
func TestJejakTampilMenyamarkanEntriLama(t *testing.T) {
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	unit := lk.Units[0].ID
	oleh := audit.Pelaku{UserID: "u-uji", Username: "dokter1", Peran: "dokter", FacilityID: unit}
	lama := map[string]string{
		"CREATE diagnosis B20":  "V-0005",
		"CREATE resep 92004603": "V-0005",
		"CREATE kunjungan":      "V-0005 U-003 (RM-100008)",
		"CREATE setoran":        "ST/MANTANGAI/6203092005/20261224-081500",
	}
	for aksi, target := range lama {
		lk.Catat(oleh, aksi, target)
	}
	var baris []string
	for _, e := range pengaturan.JejakTampil(lk, unit, 30) {
		baris = append(baris, e.Aksi+" | "+e.Target)
	}
	semua := strings.Join(baris, "\n")
	for _, bocor := range []string{"B20", "92004603", "RM-100008"} {
		if strings.Contains(semua, bocor) {
			t.Errorf("tampilan jejak memuat %q:\n%s", bocor, semua)
		}
	}
	for _, harus := range []string{"V-0005 U-003", "ST/MANTANGAI/6203092005/20261224-081500", "CREATE diagnosis " + audit.Penanda} {
		if !strings.Contains(semua, harus) {
			t.Errorf("tampilan jejak tanpa %q:\n%s", harus, semua)
		}
	}
	// Data tersimpan tidak diubah.
	mentah := lk.Jejak(unit, 30)
	ada := false
	for _, e := range mentah {
		if e.Aksi == "CREATE diagnosis B20" {
			ada = true
		}
	}
	if !ada {
		t.Error("entri tersimpan ikut berubah")
	}
}
