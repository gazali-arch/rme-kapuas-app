package labkesda

import (
	"context"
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
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

type bengkel struct {
	mux  http.Handler
	s    *Store
	lk   *loket.Store
	kode string // spesimen contoh
}

func siapkan(t *testing.T) bengkel {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("loket.NewStore: %v", err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	rj := rajal.NewStore(lk, cat)
	s := NewStore(rj)
	tarif, err := MuatTarif(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("MuatTarif: %v", err)
	}
	s.PakaiTarif(tarif)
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
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env = "staging"
	mux := http.NewServeMux()
	New(cfg, rend, s, lk).Routes(mux)

	// Kunjungan contoh dengan permintaan lab, lalu dirujuk ke Labkesda.
	unit := lk.UnitByID("pkm-mantangai")
	pel := audit.Pelaku{UserID: "u1", Peran: "dokter", FacilityID: unit.ID}
	k, err := lk.DaftarKunjungan(unit, "P-0001", "UMUM", "dr. Contoh A", "UMUM", "Sakit", pel)
	if err != nil {
		t.Fatal(err)
	}
	if err := rj.Simpan(k.ID, "penunjang", nil, map[string][]string{"lab": {"GDS"}}, pel); err != nil {
		t.Fatal(err)
	}
	sp, err := s.Rujuk(context.Background(), unit.ID, k.ID, []string{"GDS"}, "Analis", pel)
	if err != nil {
		t.Fatalf("Rujuk: %v", err)
	}
	return bengkel{mux: mux, s: s, lk: lk, kode: sp.Kode}
}

func (b bengkel) get(path string, sess *auth.Session) (int, string) {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	if sess != nil {
		r = r.WithContext(auth.WithSession(r.Context(), *sess))
	}
	w := httptest.NewRecorder()
	b.mux.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func sesi(peran, fasilitas string) *auth.Session {
	p := auth.Penugasan{Peran: peran, FacilityID: fasilitas}
	return &auth.Session{UserID: "u", Username: "u", Nama: "Analis", Penugasan: []auth.Penugasan{p}, Aktif: p}
}

func (b bengkel) jejak() string {
	var out []string
	for _, f := range []string{"", UnitLabkesda, "pkm-mantangai"} {
		for _, a := range b.lk.Jejak(f, 100) {
			out = append(out, a.Aksi+" "+a.Target)
		}
	}
	return strings.Join(out, "\n")
}

// Analis Labkesda membuka daftar dan detail spesimen (tercatat VIEW); analis Puskesmas ditolak dan penolakan tercatat.
func TestHalamanLabkesdaDanPembatasanPeran(t *testing.T) {
	b := siapkan(t)
	lab := sesi(PeranLab, UnitLabkesda)
	if code, body := b.get("/labkesda", lab); code != http.StatusOK || !strings.Contains(body, b.kode) {
		t.Fatalf("beranda Labkesda = %d, harus memuat spesimen %s", code, b.kode)
	}
	if code, body := b.get("/labkesda/spesimen/"+b.kode, lab); code != http.StatusOK || !strings.Contains(body, b.kode) {
		t.Fatalf("detail spesimen = %d", code)
	}
	if code, _ := b.get("/labkesda/spesimen/LAB-1999-0001", lab); code != http.StatusNotFound {
		t.Errorf("spesimen tidak ada = %d, want 404", code)
	}
	pkm := sesi(PeranLab, "pkm-mantangai") // lab_analyst Puskesmas memakai peran yang sama
	for _, path := range []string{"/labkesda", "/labkesda/spesimen/" + b.kode, "/labkesda/cari?kode=" + b.kode} {
		if code, _ := b.get(path, pkm); code != http.StatusForbidden {
			t.Errorf("analis Puskesmas membuka %s = %d, want 403", path, code)
		}
	}
	jejak := b.jejak()
	for _, want := range []string{"VIEW daftar spesimen Labkesda", "VIEW spesimen Labkesda " + b.kode, "DENIED GET /labkesda"} {
		if !strings.Contains(jejak, want) {
			t.Errorf("jejak tidak memuat %q", want)
		}
	}
}
