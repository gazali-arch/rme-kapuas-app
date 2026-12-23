package kualitas

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// lingkupKab: hanya peran lingkup kabupaten tanpa izin identitas yang agregat; tanpa sesi fail-closed.
func TestLingkupKab(t *testing.T) {
	for _, c := range []struct {
		peran string
		want  bool
	}{
		{"dinkes_bidang", true},
		{"kapus", false},
		{"admin_puskesmas", false},
		{"pj_klaster", false},
		{"dokter", false},
		{"", true}, // tanpa sesi
	} {
		r := httptest.NewRequest(http.MethodGet, "/rme/laporan/kualitas-data", nil)
		if c.peran != "" {
			r = r.WithContext(auth.WithSession(r.Context(), auth.Session{Aktif: auth.Penugasan{Peran: c.peran}}))
		}
		if got := lingkupKab(r); got != c.want {
			t.Errorf("lingkupKab(%q) = %v, want %v", c.peran, got, c.want)
		}
	}
}
