package config

import (
	"strings"
	"testing"
)

func kosongkanEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"APP_ENV", "APP_TOTP_KEY", "DATABASE_URL", "APP_TOTP", "APP_DOKUMEN_KEY", "APP_BRIDGING_KEY", "APP_DEMO_PASSWORD"} {
		t.Setenv(k, "")
	}
}

func TestTanpaAppEnvBerartiProduction(t *testing.T) {
	kosongkanEnv(t)
	c := Load()
	if c.Env != "production" || c.Staging() {
		t.Fatalf("Env = %q, Staging = %v; mau production", c.Env, c.Staging())
	}
	if c.TOTPMode != "wajib" {
		t.Fatalf("TOTPMode = %q, mau wajib", c.TOTPMode)
	}
}

func TestProductionTanpaKunciAtauDBDitolak(t *testing.T) {
	kosongkanEnv(t)
	err := Load().Validasi()
	if err == nil {
		t.Fatal("production tanpa kunci dan DB harus ditolak")
	}
	for _, s := range []string{"APP_TOTP_KEY", "DATABASE_URL"} {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("pesan tidak menyebut %s: %v", s, err)
		}
	}

	t.Setenv("APP_TOTP_KEY", "rahasia-uji-123")
	err = Load().Validasi()
	if err == nil || strings.Contains(err.Error(), "APP_TOTP_KEY") || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("hanya DATABASE_URL yang boleh dikeluhkan: %v", err)
	}
	if strings.Contains(err.Error(), "rahasia-uji-123") {
		t.Fatal("pesan error membocorkan nilai rahasia")
	}

	t.Setenv("DATABASE_URL", "postgres://u:p@h/db")
	if err := Load().Validasi(); err != nil {
		t.Fatalf("production lengkap harus lolos: %v", err)
	}
}

func TestProductionHanyaKunciDBTanpaTOTPKeyDitolak(t *testing.T) {
	kosongkanEnv(t)
	t.Setenv("DATABASE_URL", "postgres://u:p@h/db")
	t.Setenv("APP_DOKUMEN_KEY", "x")
	t.Setenv("APP_BRIDGING_KEY", "y")
	if err := Load().Validasi(); err == nil || !strings.Contains(err.Error(), "APP_TOTP_KEY") {
		t.Fatalf("APP_TOTP_KEY kosong harus ditolak: %v", err)
	}
}

func TestStagingEksplisitBolehTanpaKunci(t *testing.T) {
	kosongkanEnv(t)
	t.Setenv("APP_ENV", "staging")
	c := Load()
	if !c.Staging() || c.TOTPMode != "mati" {
		t.Fatalf("staging: Staging=%v TOTPMode=%q", c.Staging(), c.TOTPMode)
	}
	if err := c.Validasi(); err != nil {
		t.Fatalf("staging tanpa kunci harus lolos: %v", err)
	}
}
