package publicportal_test

import (
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
)

// TipFasyankes memuat angka fasilitas kecamatan, tidak memuat nama atau alamat fasilitas, dan kosong untuk kode tanpa data.
func TestTipFasyankes(t *testing.T) {
	w, err := publicportal.LoadWilayah(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	got := w.TipFasyankes("62.03.01")
	for _, want := range []string{"Fasilitas kesehatan Kec. Selat (2026)", "Rumah sakit 1 · Rumah bersalin 51", "Puskesmas 4 · Apotek 29", "Dokter 16 · Paramedis 65 · Apoteker 4", "belum diverifikasi"} {
		if !strings.Contains(got, want) {
			t.Errorf("tooltip tidak memuat %q:\n%s", want, got)
		}
	}
	if w.TipFasyankes("00.00.00") != "" || w.TipFasyankes("") != "" {
		t.Error("kode tanpa data harus menghasilkan teks kosong")
	}
}
