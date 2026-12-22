package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func duaPenugasan() auth.Session {
	pen := []auth.Penugasan{{Peran: "dokter", FacilityID: "pkm-a"}, {Peran: "kapus", FacilityID: "pkm-b"}}
	return auth.Session{UserID: "u-1", Penugasan: pen, Aktif: pen[0]}
}

func TestUnitMengikutiPeranAktif(t *testing.T) {
	s := duaPenugasan()
	if !s.BolehUnit("pkm-a") || s.BolehUnit("pkm-b") {
		t.Fatal("aktif dokter@A: hanya unit A yang boleh")
	}
	r := httptest.NewRequest(http.MethodGet, "/rme/loket", nil)
	r.AddCookie(&http.Cookie{Name: auth.CookieUnit, Value: "pkm-b"})
	r = r.WithContext(auth.WithSession(context.Background(), s))
	if got := auth.UnitID(r); got != "pkm-a" {
		t.Errorf("cookie unit B harus diabaikan saat aktif dokter@A, dapat %q", got)
	}
	s.Aktif = s.Penugasan[1]
	if !s.BolehUnit("pkm-b") || s.BolehUnit("pkm-a") {
		t.Fatal("aktif kapus@B: hanya unit B yang boleh")
	}
	r = httptest.NewRequest(http.MethodGet, "/rme/loket", nil)
	r.AddCookie(&http.Cookie{Name: auth.CookieUnit, Value: "pkm-b"})
	r = r.WithContext(auth.WithSession(context.Background(), s))
	if got := auth.UnitID(r); got != "pkm-b" {
		t.Errorf("setelah ganti ke kapus@B, unit B harus dipakai, dapat %q", got)
	}
}

func TestUnitTanpaPuskesmas(t *testing.T) {
	klinis := auth.Session{UserID: "u-2", Aktif: auth.Penugasan{Peran: "dokter"}}
	auth.IzinkanKlinisTanpaUnit(false)
	if klinis.BolehUnit("pkm-a") {
		t.Error("produksi: peran klinis tanpa Puskesmas harus ditolak")
	}
	auth.IzinkanKlinisTanpaUnit(true)
	t.Cleanup(func() { auth.IzinkanKlinisTanpaUnit(false) })
	if !klinis.BolehUnit("pkm-a") {
		t.Error("staging: akun contoh tanpa Puskesmas harus tetap bebas memilih unit")
	}
	dinkes := auth.Session{UserID: "u-3", Aktif: auth.Penugasan{Peran: "dinkes_bidang"}}
	if !dinkes.BolehUnit("pkm-a") {
		t.Error("peran non-klinis lingkup kabupaten tetap tidak dibatasi")
	}
}
