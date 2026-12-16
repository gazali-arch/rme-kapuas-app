package rajal_test

import (
	"testing"
	"time"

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
		if d.Tarif == "" && d.PoCT {
			continue // PoCT tanpa butir tarif yang sepadan di Perda 1/2024 (mis. anti-HCV, leptospira, rotavirus): tidak ditagih
		}
		if d.Tarif == "" || !ada[d.Tarif] {
			t.Errorf("lab %s: kode tarif %q tidak ada di master tarif", d.Kode, d.Tarif)
		}
	}
	for _, d := range cat.Tindakan {
		if d.Tarif == "" || !ada[d.Tarif] {
			t.Errorf("tindakan %s: kode tarif %q tidak ada di master tarif", d.Kode, d.Tarif)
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

func TestTindakanTerstruktur(t *testing.T) {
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
	if err := s.TambahTindakan(k.ID, "TIDAK_ADA", 1, dok); err == nil {
		t.Error("tindakan tidak dikenal harus ditolak")
	}
	if err := s.TambahTindakan(k.ID, "JAHIT", 0, dok); err == nil {
		t.Error("jumlah 0 harus ditolak")
	}
	for _, kode := range []string{"JAHIT", "JAHIT", "PASANG_IMPLAN", "RAWAT_LUKA_KECIL"} {
		if err := s.TambahTindakan(k.ID, kode, 1, dok); err != nil {
			t.Fatal(err)
		}
	}
	e := s.Get(k.ID)
	if len(e.Tindakan) != 3 || e.Tindakan[0].Qty != 2 || e.Tindakan[0].ICD9 != "86.59" || e.Tindakan[0].KPTL == "" || e.Tindakan[0].Versi == "" {
		t.Fatalf("tindakan = %+v; want jahit x2 dengan ICD-9-CM, KPTL, dan versi tersalin", e.Tindakan)
	}
	if got := rajal.TindakanTanpaKode(e); len(got) != 1 {
		t.Errorf("tindakan tanpa kode = %v, want implan saja", got)
	}
	w := rajal.Kesiapan(e, loket.Pasien{NIK: "9999000000000008"}, "UMUM")
	ada := false
	for _, x := range w {
		ada = ada || x.Bagian == "tatalaksana"
	}
	if !ada {
		t.Error("tindakan tanpa ICD-9-CM harus memberi peringatan lunak di Tatalaksana")
	}
	if err := s.HapusTindakan(k.ID, 2, dok); err != nil {
		t.Fatal(err)
	}
	if err := lk.UbahStatus(k.ID, "DIPERIKSA", dok); err != nil {
		t.Fatal(err)
	}
	if err := s.SelesaiTTD(k.ID, nil, dok, nil); err != nil {
		t.Fatal(err)
	}
	us, _ := s.UsulanTagihan(k.ID)
	got := map[string]int{}
	for _, u := range us {
		got[u.Kode] = u.Qty
	}
	if got["B.6"] != 2 || got["B.16"] != 1 || got["B.11.a"] != 0 {
		t.Errorf("usulan tindakan = %v; want B.6 x2, B.16 x1, tanpa B.11.a yang dihapus", got)
	}
	if err := s.TambahTindakan(k.ID, "JAHIT", 1, dok); err == nil {
		t.Error("tindakan setelah selesai harus ditolak (terkunci)")
	}
}

// TestSidikTanpaTindakanTetap: pemeriksaan tanpa tindakan terstruktur menghasilkan sidik yang sama seperti sebelum
// kolom tindakan ada, sehingga tanda tangan lama tetap sah.
func TestSidikTanpaTindakanTetap(t *testing.T) {
	e := rajal.Encounter{VID: "V-1", Fields: map[string]string{"a": "b"}}
	a := rajal.SidikIsi(e, "P-1")
	e.Tindakan = []rajal.Tindakan{}
	if b := rajal.SidikIsi(e, "P-1"); a != b {
		t.Error("slice tindakan kosong mengubah sidik")
	}
	e.Tindakan = []rajal.Tindakan{{Kode: "JAHIT", Qty: 1}}
	if c := rajal.SidikIsi(e, "P-1"); c == a {
		t.Error("tindakan harus ikut dalam sidik isi")
	}
}

// TestKasusBaruLama (Tabel 14 PMK 31/2019): sakit yang belum pernah didiagnosis pada kunjungan sebelumnya diisi kasus
// baru; kategori ICD-10 yang pernah didiagnosis diisi kasus lama tanpa batas jendela waktu; pemeriksa dapat mengubahnya.
func TestKasusBaruLama(t *testing.T) {
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	s := rajal.NewStore(lk, cat)
	u := lk.UnitByID("pkm-mantangai")
	dok, lkt := audit.Sebagai("dokter"), audit.Sebagai("loket_kasir")
	k1, err := lk.DaftarKunjungan(u, "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", lkt)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.TambahDx(k1.ID, "I10", "", dok); err != nil {
		t.Fatal(err)
	}
	if d := s.Get(k1.ID).Dx[0]; d.Kasus != rajal.KasusBaru {
		t.Errorf("diagnosis pertama = %q, want baru", d.Kasus)
	}
	lk.Now = func() time.Time { return time.Now().AddDate(0, 7, 0) }
	k2, err := lk.DaftarKunjungan(u, "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", lkt)
	if err != nil {
		t.Fatal(err)
	}
	for _, kode := range []string{"I10", "J06.9"} {
		if err := s.TambahDx(k2.ID, kode, "", dok); err != nil {
			t.Fatal(err)
		}
	}
	dx := s.Get(k2.ID).Dx
	if dx[0].Kasus != rajal.KasusLama || dx[1].Kasus != rajal.KasusBaru {
		t.Errorf("kunjungan kedua: I10=%q J06.9=%q, want lama dan baru", dx[0].Kasus, dx[1].Kasus)
	}
	if err := s.UbahKasusDx(k2.ID, 0, rajal.KasusBaru, dok); err != nil {
		t.Fatal(err)
	}
	if err := s.UbahKasusDx(k2.ID, 0, "X", dok); err == nil {
		t.Error("status kasus tidak sah harus ditolak")
	}
	if d := s.Get(k2.ID).Dx[0]; d.Kasus != rajal.KasusBaru {
		t.Errorf("setelah diubah = %q, want baru", d.Kasus)
	}
}
