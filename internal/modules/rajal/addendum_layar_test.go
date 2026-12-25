package rajal_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/manajemen"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

// layarUji menyusun Handler Rawat Jalan tanpa sesi (unit bawaan) di atas Store s.
func layarUji(t *testing.T, s *rajal.Store) (*rajal.Handler, http.Handler) {
	t.Helper()
	funcs := publicportal.Funcs(rmekapuas.Assets)
	for _, f := range []map[string]any{loket.Funcs(), rajal.Funcs(), ranap.Funcs(), manajemen.Funcs()} {
		for k, v := range f {
			funcs[k] = v
		}
	}
	funcs["persen"] = func(float64) string { return "" }
	funcs["menuAtas"] = workspace.MenuAtas
	funcs["izin"] = workspace.Boleh
	rend, err := web.NewRenderer(rmekapuas.Assets, funcs)
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env = "staging"
	h := rajal.New(cfg, rend, s)
	mux := http.NewServeMux()
	h.Routes(mux)
	return h, mux
}

func lihat(mux http.Handler, method, path string, form url.Values) (int, string) {
	var req *http.Request
	if form != nil {
		req = httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

// TestAddendumSidikTidakCocokTampil: addendum yang isinya berubah di database setelah disimpan ditandai "Sidik tidak
// cocok" di layar periksa dan Rekam Medis; addendum utuh tidak ditandai.
func TestAddendumSidikTidakCocokTampil(t *testing.T) {
	lk, s := stores(t)
	m := &memAddendum{memPeriksa: memPeriksa{isi: map[string]rajal.Encounter{}}}
	if err := s.PakaiPenyimpan(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	vid := kunjunganSelesai(t, lk, s, "J06.9")
	if _, err := s.TambahAddendum(addendumUji(vid), dokterUji, nil); err != nil {
		t.Fatal(err)
	}
	muat := func() http.Handler {
		s2 := rajal.NewStore(lk, s.Cat)
		if err := s2.PakaiPenyimpan(context.Background(), m); err != nil {
			t.Fatal(err)
		}
		_, mux := layarUji(t, s2)
		return mux
	}
	for _, path := range []string{"/rme/poli/periksa/" + vid, "/rme/poli/rm/P-0008"} {
		code, page := lihat(muat(), http.MethodGet, path, nil)
		if code != http.StatusOK || !strings.Contains(page, "Dosis yang benar") {
			t.Fatalf("GET %s = %d, addendum tidak tampil", path, code)
		}
		if strings.Contains(page, "Sidik tidak cocok") {
			t.Errorf("GET %s: addendum utuh ditandai tidak cocok", path)
		}
	}
	m.mu.Lock()
	m.isiAdd[0].Isi = "Dosis diubah lewat database."
	m.mu.Unlock()
	for _, path := range []string{"/rme/poli/periksa/" + vid, "/rme/poli/rm/P-0008"} {
		code, page := lihat(muat(), http.MethodGet, path, nil)
		if code != http.StatusOK || !strings.Contains(page, "Dosis diubah lewat database.") {
			t.Fatalf("GET %s = %d", path, code)
		}
		if !strings.Contains(page, "Sidik tidak cocok") {
			t.Errorf("GET %s: perubahan di database tidak ditandai", path)
		}
	}
}

// arsipUji berpura-pura menyimpan kunjungan lama di database.
type arsipUji struct {
	vid, unit string
}

func (a arsipUji) RiwayatLama(context.Context, string, time.Time, time.Time, int) ([]rajal.ArsipKunjungan, error) {
	return nil, nil
}

func (a arsipUji) UnitKunjunganArsip(_ context.Context, vid string, _ time.Time) (string, bool, error) {
	return a.unit, vid == a.vid, nil
}

// TestAddendumKunjunganArsipPesanJelas: kunjungan di luar jendela memori pada unit aktif dijawab dengan pesan arsip;
// kunjungan arsip unit lain dan ID yang tidak ada tetap "tidak ditemukan".
func TestAddendumKunjunganArsipPesanJelas(t *testing.T) {
	lk, s := stores(t)
	unit := lk.UnitByID("").ID
	h, mux := layarUji(t, s)
	h.Arsip = arsipUji{vid: "V-LAMA", unit: unit}
	form := url.Values{"alasan": {"a"}, "isi": {"b"}, "pin": {"123456"}, "token": {rajal.BaruTokenAddendum()}}

	code, page := lihat(mux, http.MethodPost, "/rme/poli/V-LAMA/addendum", form)
	if code != http.StatusUnprocessableEntity || !strings.Contains(page, "Kunjungan lebih dari 90 hari: addendum belum didukung untuk kunjungan arsip") {
		t.Errorf("kunjungan arsip = %d %.200s", code, page)
	}
	if strings.Contains(page, "tidak ditemukan") {
		t.Error("pesan arsip masih menyebut tidak ditemukan")
	}
	if code, _ := lihat(mux, http.MethodPost, "/rme/poli/V-TIDAK-ADA/addendum", form); code != http.StatusNotFound {
		t.Errorf("kunjungan tidak ada = %d, want 404", code)
	}
	h.Arsip = arsipUji{vid: "V-LAMA", unit: "pkm-lain"}
	if code, _ := lihat(mux, http.MethodPost, "/rme/poli/V-LAMA/addendum", form); code != http.StatusNotFound {
		t.Errorf("kunjungan arsip unit lain = %d, want 404", code)
	}
}
