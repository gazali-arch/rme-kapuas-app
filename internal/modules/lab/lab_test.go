package lab_test

import (
	"context"
	"errors"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/lab"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// penyimpanUji mencatat penulisan dan meniru trigger database yang menolak perubahan hasil tervalidasi.
type penyimpanUji struct{ tulis []lab.Hasil }

func (p *penyimpanUji) Simpan(_ context.Context, h lab.Hasil, _ time.Time) error {
	if n := len(p.tulis); n > 0 && p.tulis[n-1].VID == h.VID && p.tulis[n-1].Valid {
		return errors.New("hasil lab sudah divalidasi dan terkunci")
	}
	p.tulis = append(p.tulis, h)
	return nil
}

func (p *penyimpanUji) Muat(context.Context, time.Time) ([]lab.Hasil, error) { return nil, nil }

func siapkan(t *testing.T, order ...string) (*lab.Store, loket.Baris, *penyimpanUji) {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	rj := rajal.NewStore(lk, cat)
	oleh := audit.Sebagai("loket_kasir")
	k, err := lk.DaftarKunjungan(lk.UnitByID("pkm-mantangai"), "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if len(order) > 0 {
		if err := rj.Simpan(k.ID, "penunjang", nil, map[string][]string{"lab": order}, audit.Sebagai("dokter")); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := lk.KunjunganByID(k.ID)
	s := lab.NewStore(rj)
	p := &penyimpanUji{}
	if err := s.PakaiPenyimpan(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	return s, b, p
}

func TestTandaiHasilBatas(t *testing.T) {
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	hb, _ := cat.LabByKode("HB")
	gds, _ := cat.LabByKode("GDS")
	abo, _ := cat.LabByKode("ABO")
	mal, _ := cat.LabByKode("MAL")
	dengue, _ := cat.LabByKode("DENGAM")
	tests := []struct {
		d          rajal.LabDef
		nilai, jk  string
		want       string
		wantSah    bool
		wantKritis bool
	}{
		{hb, "12,9", "L", rajal.TandaRendah, true, false},
		{hb, "13", "L", rajal.TandaNormal, true, false},
		{hb, "17", "L", rajal.TandaNormal, true, false},
		{hb, "17.1", "L", rajal.TandaTinggi, true, false},
		{hb, "12.5", "P", rajal.TandaNormal, true, false}, // rujukan perempuan 12–15
		{hb, "15.1", "P", rajal.TandaTinggi, true, false},
		{hb, "7", "P", rajal.TandaRendah, true, false}, // tepat di batas kritis: belum kritis
		{hb, "6.9", "P", rajal.TandaKritisRendah, true, true},
		{hb, "20.1", "L", rajal.TandaKritisTinggi, true, true},
		{gds, "50", "L", rajal.TandaRendah, true, false},
		{gds, "49", "L", rajal.TandaKritisRendah, true, true},
		{gds, "400", "L", rajal.TandaTinggi, true, false},
		{gds, "401", "L", rajal.TandaKritisTinggi, true, true},
		{gds, "12.34", "L", "", false, false},
		{gds, "abc", "L", "", false, false},
		{gds, "-5", "L", "", false, false},
		{abo, "o", "L", rajal.TandaNormal, true, false},
		{abo, "Z", "L", "", false, false},
		{mal, "positif", "L", rajal.TandaAbnormal, true, false},
		{mal, "Negatif", "L", rajal.TandaNormal, true, false},
		{mal, "mungkin", "L", "", false, false},
		{dengue, "IgM dan IgG reaktif", "P", rajal.TandaAbnormal, true, false},
		{dengue, "Non-reaktif", "P", rajal.TandaNormal, true, false},
	}
	for _, tc := range tests {
		got, ok := tc.d.TandaiHasil(tc.nilai, tc.jk)
		if got != tc.want || ok != tc.wantSah || rajal.Kritis(got) != tc.wantKritis {
			t.Errorf("%s %q (%s) = %q %v, want %q %v", tc.d.Kode, tc.nilai, tc.jk, got, ok, tc.want, tc.wantSah)
		}
	}
	if r := hb.TeksRujukan("P"); r != "12–15" {
		t.Errorf("rujukan Hb perempuan = %q", r)
	}
	kol, _ := cat.LabByKode("KOL")
	if r := kol.TeksRujukan("L"); r != "≤ 199" {
		t.Errorf("rujukan kolesterol = %q", r)
	}
}

func TestIsiValidasiDanKunci(t *testing.T) {
	s, b, p := siapkan(t, "GDS", "HB", "ABO")
	ctx, oleh := context.Background(), audit.Sebagai(lab.PeranLab)
	if _, err := s.Isi(ctx, b, "pkm-mantangai", map[string]string{"GDS": "abc"}, "", "ATLM", oleh); !errors.As(err, new(lab.ErrNilai)) {
		t.Errorf("nilai tidak sah = %v, want ErrNilai", err)
	}
	h, err := s.Isi(ctx, b, "pkm-mantangai", map[string]string{"GDS": "45", "ABO": "o"}, "sampel baik", "ATLM", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if x, _ := h.Nilai("GDS"); x.Tanda != rajal.TandaKritisRendah {
		t.Errorf("GDS 45 bertanda %q, want LL", x.Tanda)
	}
	if x, _ := h.Nilai("ABO"); x.Nilai != "O" {
		t.Errorf("ABO tersimpan %q, want ejaan katalog O", x.Nilai)
	}
	if _, err := s.Validasi(ctx, b, "ATLM", oleh); !errors.Is(err, lab.ErrBelumLengkap) {
		t.Errorf("validasi sebelum Hb terisi = %v, want ErrBelumLengkap", err)
	}
	if _, _, ok := s.HasilTervalidasi(b.K.ID); ok {
		t.Error("hasil belum tervalidasi tidak boleh tampil di layar dokter")
	}
	if _, err := s.Isi(ctx, b, "pkm-mantangai", map[string]string{"GDS": "45", "HB": "12,5", "ABO": "O"}, "", "ATLM", oleh); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Validasi(ctx, b, "ATLM Contoh I", oleh); err != nil {
		t.Fatal(err)
	}
	ring, olehV, ok := s.HasilTervalidasi(b.K.ID)
	if !ok || olehV != "ATLM Contoh I" || len(ring) != 3 || !ring[0].Kritis || ring[1].Nilai != "12,5" || ring[1].Tanda != rajal.TandaRendah {
		t.Errorf("ringkasan tervalidasi = %+v oleh %q", ring, olehV)
	}
	if _, err := s.Isi(ctx, b, "pkm-mantangai", map[string]string{"GDS": "100"}, "", "ATLM", oleh); !errors.Is(err, lab.ErrTervalidasi) {
		t.Errorf("ubah setelah validasi = %v, want ErrTervalidasi", err)
	}
	if _, err := s.Validasi(ctx, b, "ATLM", oleh); !errors.Is(err, lab.ErrTervalidasi) {
		t.Errorf("validasi ulang = %v, want ErrTervalidasi", err)
	}
	if n := len(p.tulis); n != 3 || !p.tulis[n-1].Valid {
		t.Errorf("penulisan ke database = %d, terakhir valid %v; want 3 dan valid", n, n > 0 && p.tulis[n-1].Valid)
	}
}

func TestValidasiMenyimpanUserIDValidasi(t *testing.T) {
	s, b, _ := siapkan(t, "GDS")
	ctx := context.Background()
	oleh := audit.Pelaku{UserID: "lab-user-1", Username: "lab1", Peran: "lab_analyst", FacilityID: "pkm-mantangai"}
	if _, err := s.Isi(ctx, b, "pkm-mantangai", map[string]string{"GDS": "95"}, "", "ATLM", oleh); err != nil {
		t.Fatal(err)
	}
	h, err := s.Validasi(ctx, b, "ATLM", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if h.ValidOlehID != "lab-user-1" {
		t.Errorf("ValidOlehID = %q, want lab-user-1", h.ValidOlehID)
	}
}

func TestTanpaOrderDitolak(t *testing.T) {
	s, b, _ := siapkan(t)
	if _, err := s.Isi(context.Background(), b, "pkm-mantangai", map[string]string{"GDS": "100"}, "", "ATLM", audit.Sebagai(lab.PeranLab)); !errors.Is(err, lab.ErrTanpaOrder) {
		t.Errorf("isi tanpa order = %v", err)
	}
	if _, err := s.Validasi(context.Background(), b, "ATLM", audit.Sebagai(lab.PeranLab)); !errors.Is(err, lab.ErrTanpaOrder) {
		t.Errorf("validasi tanpa order = %v", err)
	}
}

// Katalog PoCT Pustu: 18 pemeriksaan bertanda PoCT (Pedoman Kerja Pustu 2024 hlm. 346) dengan LOINC hanya yang tercantum
// di Postman SATUSEHAT; hasil sensitif bertanda; semua pilihan abnormal adalah salah satu pilihan.
func TestKatalogPoCT(t *testing.T) {
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	var poct, sensitif []string
	for _, d := range cat.Lab {
		if d.PoCT {
			poct = append(poct, d.Kode)
		}
		if d.Sensitif {
			sensitif = append(sensitif, d.Kode)
			if !d.PoCT {
				t.Errorf("%s sensitif tetapi bukan PoCT", d.Kode)
			}
		}
	}
	if len(poct) != 20 { // 18 butir pedoman; glukosa dihitung dua (sewaktu dan puasa), golongan darah dua (ABO dan Rhesus)
		t.Errorf("jumlah PoCT = %d (%v)", len(poct), poct)
	}
	for _, k := range []string{"AHIV", "HIVSIF", "HBSAG", "AHCV", "TPHA"} {
		d, ok := cat.LabByKode(k)
		if !ok || !d.Sensitif {
			t.Errorf("%s harus bertanda sensitif", k)
		}
	}
	if len(sensitif) != 5 {
		t.Errorf("hasil sensitif = %v", sensitif)
	}
	if d, _ := cat.LabByKode("TG"); d.PoCT {
		t.Error("trigliserida bukan PoCT Pustu")
	}
}
