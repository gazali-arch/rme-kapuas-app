package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func TestUnitMenurutPenugasan(t *testing.T) {
	pen := auth.Penugasan{Peran: "perawat", FacilityID: "pkm-palingkau"}
	s := auth.Session{Penugasan: []auth.Penugasan{pen}, Aktif: pen}
	if !s.BolehUnit("pkm-palingkau") || s.BolehUnit("pkm-mantangai") {
		t.Fatal("BolehUnit harus mengikuti penugasan")
	}
	minta := func(cookie string, sess *auth.Session) string {
		r := httptest.NewRequest(http.MethodGet, "/rme/loket", nil)
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: auth.CookieUnit, Value: cookie})
		}
		if sess != nil {
			r = r.WithContext(auth.WithSession(context.Background(), *sess))
		}
		return auth.UnitID(r)
	}
	if got := minta("pkm-mantangai", &s); got != "pkm-palingkau" {
		t.Errorf("cookie Puskesmas lain harus diabaikan, dapat %q", got)
	}
	if got := minta("", &s); got != "pkm-palingkau" {
		t.Errorf("tanpa cookie harus memakai Puskesmas penugasan, dapat %q", got)
	}
	auth.IzinkanKlinisTanpaUnit(true)
	t.Cleanup(func() { auth.IzinkanKlinisTanpaUnit(false) })
	bebas := auth.Session{UserID: "demo-dokter1", Penugasan: []auth.Penugasan{{Peran: "dokter"}}, Aktif: auth.Penugasan{Peran: "dokter"}}
	if got := minta("pkm-mantangai", &bebas); got != "pkm-mantangai" {
		t.Errorf("akun tanpa batas Puskesmas memakai pilihan cookie, dapat %q", got)
	}
}
