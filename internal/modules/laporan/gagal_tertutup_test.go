package laporan

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/reporting"
)

// pencatatGagal adalah pencatat uji yang selalu gagal menulis jejak.
type pencatatGagal struct{}

func (pencatatGagal) Catat(context.Context, audit.Entri) error {
	return errors.New("tabel audit sakit")
}
func (pencatatGagal) Terbaru(context.Context, string, int) ([]audit.Entri, error) {
	return nil, nil
}

func handlerGagalTertutup(t *testing.T, p audit.Pencatat) *http.ServeMux {
	t.Helper()
	h, _, _ := siapkanHandler(t)
	var err error
	if h.F11, err = reporting.MuatFormulir11(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	if h.F13, err = reporting.MuatDaftar(rmekapuas.Assets, "data/laporan/formulir-13.csv"); err != nil {
		t.Fatal(err)
	}
	if h.F10, err = MuatFormulir10(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	if h.FormIsian, err = FormIsianBaku(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	h.Audit = p
	mux := http.NewServeMux()
	h.Routes(mux)
	return mux
}

// Rute ekspor (XLSX) dan aksi jejak yang dicatat. Formulir isian pertama dipakai untuk rute isian.
func ruteEkspor(t *testing.T) []struct{ rute, aksi string } {
	t.Helper()
	forms, err := FormIsianBaku(rmekapuas.Assets)
	if err != nil || len(forms) == 0 {
		t.Fatalf("FormIsianBaku: %v", err)
	}
	f := forms[0]
	return []struct{ rute, aksi string }{
		{f.Rute + ".xlsx", "EXPORT_DATA " + f.No},
		{"/rme/laporan/formulir-5.xlsx", "EXPORT_DATA Formulir 5"},
		{"/rme/laporan/formulir-10.xlsx", "EXPORT_DATA Formulir 10"},
		{"/rme/laporan/formulir-11.xlsx", "EXPORT_DATA Formulir 11"},
		{"/rme/laporan/formulir-13.xlsx", "EXPORT_DATA Formulir 13"},
		{"/rme/laporan/formulir-14.xlsx", "EXPORT_DATA Formulir 14"},
		{"/rme/laporan/formulir-15.xlsx", "EXPORT_DATA Formulir 15 data kematian (samar)"},
		{"/rme/laporan/formulir-19.xlsx", "EXPORT_DATA Formulir 19 data kelahiran (samar)"},
	}
}

// Rute bacaan per orang: gagal jejak harus 500 tanpa data. Keberhasilan dirender di tes cmd/server.
var ruteBacaPerOrang = []string{
	"/rme/laporan/formulir-15",
	"/rme/laporan/formulir-19",
	"/rme/laporan/kunjungan-rumah",
}

func periksaTanpaData(t *testing.T, rute string, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("%s: status = %d, want 500", rute, rec.Code)
	}
	if got, want := rec.Body.String(), audit.PesanGagalKeras+"\n"; got != want {
		t.Errorf("%s: tubuh = %q, want hanya pesan galat", rute, got)
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != "" {
		t.Errorf("%s: Content-Disposition = %q, want kosong", rute, cd)
	}
	if ct := rec.Header().Get("Content-Type"); strings.Contains(ct, "spreadsheetml") {
		t.Errorf("%s: Content-Type = %q, bukan xlsx", rute, ct)
	}
}

func TestEksporGagalTertutupBilaJejakGagal(t *testing.T) {
	mux := handlerGagalTertutup(t, pencatatGagal{})
	semua := []string{}
	for _, c := range ruteEkspor(t) {
		semua = append(semua, c.rute)
	}
	semua = append(semua, ruteBacaPerOrang...)
	for _, rute := range semua {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", rute, nil))
		periksaTanpaData(t, rute, rec)
	}
}

func TestEksporTercatatTepatSekaliBilaJejakNormal(t *testing.T) {
	mem := audit.NewMemori()
	mux := handlerGagalTertutup(t, mem)
	for i, c := range ruteEkspor(t) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", c.rute, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Disposition"), ".xlsx") || rec.Body.Len() == 0 {
			t.Fatalf("%s: status %d, perilaku ekspor berubah", c.rute, rec.Code)
		}
		// Lingkup tampilan satu unit: FacilityID = unit yang dibaca (token pertama target). Lingkup kabupaten
		// ("kab", token terakhir target): FacilityID kosong karena membaca semua unit.
		got, _ := mem.TerbaruPeran(context.Background(), PeranLaporan, "", 1000)
		if len(got) != i+1 || got[0].Aksi != c.aksi {
			t.Fatalf("%s: jejak = %+v, want %d entri dengan aksi terbaru %q", c.rute, got, i+1, c.aksi)
		}
		f := strings.Fields(got[0].Target)
		if len(f) > 0 && f[len(f)-1] == "kab" {
			if got[0].FacilityID != "" {
				t.Errorf("%s: lingkup kab FacilityID = %q, want kosong", c.rute, got[0].FacilityID)
			}
			continue
		}
		if got[0].FacilityID == "" || len(f) == 0 || got[0].FacilityID != f[0] {
			t.Errorf("%s: FacilityID = %q, want unit yang dibaca (%q)", c.rute, got[0].FacilityID, got[0].Target)
		}
	}
}

func TestTanpaAuditMemakaiPencatatanLama(t *testing.T) {
	mux := handlerGagalTertutup(t, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/rme/laporan/formulir-5.xlsx", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func (pencatatGagal) TerbaruPeran(context.Context, string, string, int) ([]audit.Entri, error) {
	return nil, nil
}
