package publicportal_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/manajemen"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

func cekQRDengan(t *testing.T, env string) string {
	t.Helper()
	funcs := publicportal.Funcs(rmekapuas.Assets)
	for _, f := range []map[string]any{loket.Funcs(), rajal.Funcs(), ranap.Funcs(), manajemen.Funcs()} {
		for k, v := range f {
			funcs[k] = v
		}
	}
	funcs["persen"] = laporan.TeksPersen
	funcs["menuAtas"] = workspace.MenuAtas
	funcs["izin"] = workspace.Boleh
	rend, err := web.NewRenderer(rmekapuas.Assets, funcs)
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	w, pkm := muat(t)
	h := publicportal.New(config.Config{Env: env}, rend, w, pkm)
	mux := http.NewServeMux()
	h.Routes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/public/cek-qr?kode=DEMO-123456", nil))
	return rec.Body.String()
}

func TestKodeDemoQRHanyaDiStaging(t *testing.T) {
	if b := cekQRDengan(t, "staging"); !strings.Contains(b, "Dokumen sah (contoh)") {
		t.Errorf("staging harus menerima kode demo: %s", b)
	}
	if b := cekQRDengan(t, "production"); strings.Contains(b, "Dokumen sah") || !strings.Contains(b, "Kode tidak ditemukan") {
		t.Errorf("produksi harus menolak kode demo: %s", b)
	}
}
