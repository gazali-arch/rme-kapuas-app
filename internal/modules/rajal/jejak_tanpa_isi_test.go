package rajal_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// TestJejakRajalTanpaIsi: entri jejak yang ditulis Rawat Jalan (tersimpan, bukan tampilan) hanya memuat jenis aksi dan
// ID teknis. Tidak ada kode ICD-10, kode KFA, kode tindakan, atau No. RM.
func TestJejakRajalTanpaIsi(t *testing.T) {
	lk, s := stores(t)
	u := lk.UnitByID("pkm-mantangai")
	oleh := audit.Pelaku{UserID: "U-uji", Username: "dokter1", Peran: "dokter", FacilityID: u.ID}
	k, err := lk.DaftarKunjungan(u, "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.TambahDx(k.ID, "B20", "", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.TambahResep(k.ID, "92000892", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.TambahTindakan(k.ID, "JAHIT", 1, oleh); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{"CREATE diagnosis": k.ID, "CREATE resep": k.ID, "CREATE tindakan": k.ID}
	got := map[string]string{}
	for _, e := range lk.Jejak(u.ID, 100) {
		got[e.Aksi] = e.Target
		if audit.Samarkan(e.Aksi) != e.Aksi || audit.Samarkan(e.Target) != e.Target {
			t.Errorf("entri tersimpan memuat pola isi: aksi=%q target=%q", e.Aksi, e.Target)
		}
		for _, dilarang := range []string{"B20", "92000892", "JAHIT", "RM-"} {
			if strings.Contains(e.Aksi, dilarang) || strings.Contains(e.Target, dilarang) {
				t.Errorf("entri memuat %q: aksi=%q target=%q", dilarang, e.Aksi, e.Target)
			}
		}
	}
	for aksi, target := range want {
		if got[aksi] != target {
			t.Errorf("target %q = %q, want %q", aksi, got[aksi], target)
		}
	}
	if !regexp.MustCompile(`^V-\d+$`).MatchString(k.ID) {
		t.Fatalf("ID kunjungan tak terduga: %q", k.ID)
	}
}
