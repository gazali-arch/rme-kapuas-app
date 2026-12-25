package loket_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// TestJejakLoketTanpaNoRM: entri tersimpan untuk pasien baru dan kunjungan baru memuat ID teknis (P-, V-) dan
// nomor antrean, tanpa No. RM.
func TestJejakLoketTanpaNoRM(t *testing.T) {
	s := newStore(t)
	u := s.UnitByID("pkm-mantangai")
	p, err := s.TambahPasien(loket.Pasien{Nama: "Uji Tanpa Isi"}, olehSetuju)
	if err != nil {
		t.Fatal(err)
	}
	k, err := s.DaftarKunjungan(u, p.ID, "UMUM", "dr. Contoh A", "UMUM", "Sakit", olehSetuju)
	if err != nil {
		t.Fatal(err)
	}
	var psn, kun string
	for _, e := range s.Jejak(u.ID, 100) {
		switch e.Aksi {
		case "CREATE pasien":
			psn = e.Target
		case "CREATE kunjungan":
			kun = e.Target
		}
		if strings.Contains(e.Target, "RM-") || strings.Contains(e.Target, p.NoRM) || strings.Contains(e.Target, "Uji") {
			t.Errorf("entri %q memuat identitas: %q", e.Aksi, e.Target)
		}
	}
	if psn != p.ID {
		t.Errorf("target CREATE pasien = %q, want %q", psn, p.ID)
	}
	if want := k.ID + " " + k.Nomor; kun != want {
		t.Errorf("target CREATE kunjungan = %q, want %q", kun, want)
	}
}
