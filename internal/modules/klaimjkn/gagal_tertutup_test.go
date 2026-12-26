package klaimjkn

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

type pencatatGagal struct{}

func (pencatatGagal) Catat(context.Context, audit.Entri) error {
	return errors.New("tabel audit sakit")
}
func (pencatatGagal) Terbaru(context.Context, string, int) ([]audit.Entri, error) {
	return nil, nil
}

// Renderer sengaja nil: bila jejak gagal, handler harus berhenti sebelum merender (bila tidak, uji ini panik).
func TestKlaimGagalTertutupBilaJejakGagal(t *testing.T) {
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	h := New(config.Config{}, nil, rajal.NewStore(lk, cat))
	h.Audit = pencatatGagal{}
	mux := http.NewServeMux()
	h.Routes(mux)
	bulan := lk.Now().Format("2006-01")
	for _, rute := range []string{
		"/rme/klaim?bulan=" + bulan,
		"/rme/klaim/cetak?bulan=" + bulan + "&jenis=" + DaftarJenis[0].Kode,
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", rute, nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("%s: status = %d, want 500", rute, rec.Code)
		}
		if got, want := rec.Body.String(), audit.PesanGagalKeras+"\n"; got != want {
			t.Errorf("%s: tubuh = %q, want hanya pesan galat", rute, got)
		}
	}
}

func (pencatatGagal) TerbaruPeran(context.Context, string, string, int) ([]audit.Entri, error) {
	return nil, nil
}
