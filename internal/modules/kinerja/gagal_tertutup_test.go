package kinerja

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

type pencatatGagal struct{}

func (pencatatGagal) Catat(context.Context, audit.Entri) error {
	return errors.New("tabel audit sakit")
}
func (pencatatGagal) Terbaru(context.Context, string, int) ([]audit.Entri, error) {
	return nil, nil
}

func permintaanXLSX(t *testing.T, p audit.Pencatat) (*httptest.ResponseRecorder, string) {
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
	h := New(config.Config{}, nil, rj, nil, nil)
	h.Audit = p
	mux := http.NewServeMux()
	h.Routes(mux)
	bulan := lk.Now().Format("2006-01")
	r := httptest.NewRequest("GET", "/rme/kinerja.xlsx?bulan="+bulan, nil)
	r = r.WithContext(auth.WithSession(r.Context(), auth.Session{UserID: "u-1", Username: "dokter1", Nama: "dr. Contoh",
		Aktif: auth.Penugasan{Peran: "dokter", FacilityID: "pkm-mantangai"}}))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	return rec, bulan
}

func TestXLSXGagalTertutupBilaJejakGagal(t *testing.T) {
	rec, _ := permintaanXLSX(t, pencatatGagal{})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if got, want := rec.Body.String(), audit.PesanGagalKeras+"\n"; got != want {
		t.Errorf("tubuh = %q, want hanya pesan galat", got)
	}
	if rec.Header().Get("Content-Disposition") != "" || strings.Contains(rec.Header().Get("Content-Type"), "spreadsheetml") {
		t.Errorf("header unduhan tidak boleh ada: %v", rec.Header())
	}
}

func TestXLSXTercatatTepatSekaliBilaJejakNormal(t *testing.T) {
	mem := audit.NewMemori()
	rec, bulan := permintaanXLSX(t, mem)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Disposition"), ".xlsx") || rec.Body.Len() == 0 {
		t.Fatalf("status = %d, perilaku ekspor berubah", rec.Code)
	}
	got, _ := mem.Terbaru(context.Background(), "pkm-mantangai", 10)
	if len(got) != 1 || got[0].Aksi != "EXPORT_DATA jejak layanan" || got[0].Target != "u-1 "+bulan || got[0].Peran != "dokter" {
		t.Fatalf("jejak = %+v", got)
	}
}

func (pencatatGagal) TerbaruPeran(context.Context, string, string, int) ([]audit.Entri, error) {
	return nil, nil
}
