package ranap

import (
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func TestTambahKodeSensitifTanpaGanda(t *testing.T) {
	masuk := []rajal.Dx{{Kode: "B20"}, {Kode: "J06.9"}}
	for _, kirim := range [][]string{{"J06.9"}, {"J06.9", "b20"}, {"J06.9", " B20 "}} {
		got := tambahKodeSensitif(kirim, masuk)
		n := 0
		for _, k := range got {
			if k == "B20" || k == "b20" || k == " B20 " {
				n++
			}
		}
		if n != 1 {
			t.Errorf("kirim %q: kode sensitif muncul %d kali di %q, mau 1", kirim, n, got)
		}
	}
	// Kode yang tidak ada di diagnosis masuk tidak pernah ditambahkan.
	if got := tambahKodeSensitif([]string{"J06.9"}, []rajal.Dx{{Kode: "J06.9"}}); len(got) != 1 {
		t.Errorf("tanpa diagnosis sensitif masuk, hasil = %q", got)
	}
}

func TestSudahAdaDx(t *testing.T) {
	dx := []rajal.Dx{{Kode: "B20"}}
	if !sudahAdaDx(dx, "B20") || sudahAdaDx(dx, "J06.9") {
		t.Error("sudahAdaDx keliru")
	}
}
