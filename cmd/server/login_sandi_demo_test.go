package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// serverLoginDemo membuat server dengan akun contoh yang sandinya nilai uji acak.
func serverLoginDemo(t *testing.T, env string, tampil bool, sandi string) *httptest.Server {
	t.Helper()
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env, cfg.Version, cfg.DemoPassword, cfg.TampilSandiDemo = env, "uji", sandi, tampil
	if env == "production" {
		cfg.TOTPMode, cfg.TOTPKey = "wajib", "dWppdWppdWppdWppdWppdWppdWppdWppdWppdWppdWo="
	}
	h, err := newHandler(cfg, hasherUji{}, nil)
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestLoginSandiDemoTampilHanyaBilaStagingDanDiaktifkan(t *testing.T) {
	const sandi = "Uji-Zq83xk-placeholder"
	kasus := []struct {
		nama   string
		env    string
		tampil bool
		muncul bool
	}{
		{"staging, mati (bawaan)", "staging", false, false},
		{"staging, aktif", "staging", true, true},
		{"produksi, flag ya diabaikan", "production", true, false},
		{"produksi, mati", "production", false, false},
	}
	for _, k := range kasus {
		t.Run(k.nama, func(t *testing.T) {
			srv := serverLoginDemo(t, k.env, k.tampil, sandi)
			for _, jalur := range []string{"/login/rme", "/login/dinkes", "/login/pustu", "/login/posyandu", "/login/labkesda", "/login/gfk"} {
				code, page, _ := tamu(t, srv).get(t, jalur, nil)
				if code != 200 {
					t.Fatalf("%s: status %d", jalur, code)
				}
				ada := strings.Contains(page, "<code>")
				if ada != k.muncul {
					t.Errorf("%s: blok akun demo muncul=%v, mau %v", jalur, ada, k.muncul)
				}
				if got := strings.Contains(page, sandi); got != k.muncul {
					t.Errorf("%s: sandi demo muncul=%v, mau %v", jalur, got, k.muncul)
				}
				if got := strings.Contains(page, auth.DemoPIN); got != k.muncul {
					t.Errorf("%s: PIN demo muncul=%v, mau %v", jalur, got, k.muncul)
				}
				if !k.muncul && strings.Contains(page, "Kata sandi:") {
					t.Errorf("%s: tersisa teks 'Kata sandi:' kosong", jalur)
				}
			}
		})
	}
}

func TestConfigTampilSandiDemoHanyaYa(t *testing.T) {
	for nilai, mau := range map[string]bool{"ya": true, "true": false, "YA": false, "1": false, "": false} {
		t.Setenv("APP_TAMPIL_SANDI_DEMO", nilai)
		if got := config.Load().TampilSandiDemo; got != mau {
			t.Errorf("APP_TAMPIL_SANDI_DEMO=%q: %v, mau %v", nilai, got, mau)
		}
	}
}
