package rajal_test

import (
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestPaketObat(t *testing.T) {
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		resep []rajal.Resep
		want  string
	}{
		{nil, ""},
		{[]rajal.Resep{{Nama: "Paracetamol 500 mg Tablet", Bentuk: "Tablet"}}, "P.1"},
		{[]rajal.Resep{{Nama: "Paracetamol 500 mg Tablet", Bentuk: "Tablet"}, {Nama: "Amoxicillin 500 mg Kapsul", Bentuk: "Kapsul"}}, "P.2"},
		{[]rajal.Resep{{Nama: "Gentamicin Sulfate 0,1% Salep", Bentuk: "Salep"}}, "P.2"},
		{[]rajal.Resep{{Nama: "Chloramphenicol Tetes Mata", Bentuk: "Tetes Mata"}}, "P.2"},
		{[]rajal.Resep{{Nama: "Ketoconazole 200 mg Tablet", Bentuk: "Tablet"}}, "P.2"},
		{[]rajal.Resep{{Nama: "Asam Salisilat 2% Serbuk Tabur", Bentuk: "Serbuk Obat Luar / Serbuk Tabur"}}, "P.2"},
	}
	for _, tc := range tests {
		if got := cat.PaketObat(tc.resep); got != tc.want {
			t.Errorf("PaketObat(%v) = %q, want %q", tc.resep, got, tc.want)
		}
	}
}

// TestTarifLabDanPaketAdaDiMaster: setiap kode tarif pada katalog lab dan aturan paket obat ada di master tarif.
func TestTarifLabDanPaketAdaDiMaster(t *testing.T) {
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	ada := map[string]bool{}
	for _, x := range lk.Tarif {
		ada[x.Kode] = true
	}
	for _, d := range cat.Lab {
		if d.Tarif == "" || !ada[d.Tarif] {
			t.Errorf("lab %s: kode tarif %q tidak ada di master tarif", d.Kode, d.Tarif)
		}
	}
	for _, a := range cat.AturanPaket {
		if !ada[a.Paket] {
			t.Errorf("aturan paket %q tidak ada di master tarif", a.Paket)
		}
	}
}

func TestUsulanTagihanSetelahSelesai(t *testing.T) {
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	s := rajal.NewStore(lk, cat)
	k, err := lk.DaftarKunjungan(lk.UnitByID("pkm-mantangai"), "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	dok := audit.Sebagai("dokter")
	if err := lk.UbahStatus(k.ID, "DIPERIKSA", dok); err != nil {
		t.Fatal(err)
	}
	if err := s.Simpan(k.ID, "penunjang", nil, map[string][]string{"lab": {"GDS", "GDP", "HB"}}, dok); err != nil {
		t.Fatal(err)
	}
	if _, siap := s.UsulanTagihan(k.ID); siap {
		t.Error("usulan belum boleh final sebelum pemeriksaan selesai")
	}
	if err := s.SelesaiTTD(k.ID, nil, dok, nil); err != nil {
		t.Fatal(err)
	}
	us, siap := s.UsulanTagihan(k.ID)
	if !siap || len(us) != 2 || us[0].Kode != "I.1.a" || us[1].Kode != "I.4.a" || us[1].Qty != 2 {
		t.Errorf("usulan = %+v siap %v; want I.1.a x1 dan I.4.a x2 (GDS+GDP)", us, siap)
	}
}
