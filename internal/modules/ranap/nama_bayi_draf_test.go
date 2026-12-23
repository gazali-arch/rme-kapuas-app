package ranap_test

import (
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
)

// TestNamaBayiDrafVarian: varian penulisan draf pendaftaran yang ditemukan penguji harus tertangkap, sedangkan
// nama sungguhan yang mirip tidak boleh terblokir.
func TestNamaBayiDrafVarian(t *testing.T) {
	for n, want := range map[string]bool{
		"Bayi Ny Sari": true, "By. Nyonya Sari": true, "Baby Ny. Sari": true, "Bayi Ibu Sari": true, "Bayinya Ny. Sari": true,
		"By Ny. Sari": true, "BY.NY.SARI": true, "bayi  ibu   sari": true, "By Mrs Sari": true,
		"Bayu Nyoman": false, "Ibu Sari": false, "Bayinya": false, "Bayi": false, "Nyonya Sari": false, "Byan Nyoman": false, "Aisyah Putri": false,
	} {
		if got := ranap.NamaBayiDraf(n); got != want {
			t.Errorf("NamaBayiDraf(%q) = %v, want %v", n, got, want)
		}
	}
}
