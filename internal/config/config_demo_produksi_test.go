package config

import (
	"strings"
	"testing"
)

func TestProduksiDenganDemoPasswordDitolak(t *testing.T) {
	kosongkanEnv(t)
	t.Setenv("APP_DEMO_PASSWORD", "rahasia-demo-123")
	t.Setenv("APP_TOTP_KEY", "kunci-uji")
	t.Setenv("DATABASE_URL", "postgres://u:p@h/db")
	err := Load().Validasi()
	if err == nil {
		t.Fatal("produksi dengan APP_DEMO_PASSWORD harus ditolak")
	}
	if !strings.Contains(err.Error(), "APP_DEMO_PASSWORD") || !strings.Contains(err.Error(), "APP_ENV=staging") {
		t.Errorf("pesan harus menyebut variabel dan jalan keluarnya: %v", err)
	}
	if strings.Contains(err.Error(), "rahasia-demo-123") {
		t.Fatal("pesan membocorkan nilai APP_DEMO_PASSWORD")
	}
}

func TestProduksiTanpaDemoPasswordLolos(t *testing.T) {
	kosongkanEnv(t)
	t.Setenv("APP_TOTP_KEY", "kunci-uji")
	t.Setenv("DATABASE_URL", "postgres://u:p@h/db")
	if err := Load().Validasi(); err != nil {
		t.Fatalf("produksi lengkap tanpa APP_DEMO_PASSWORD harus lolos: %v", err)
	}
}

func TestStagingDenganDemoPasswordDiterima(t *testing.T) {
	kosongkanEnv(t)
	t.Setenv("APP_ENV", "staging")
	t.Setenv("APP_DEMO_PASSWORD", "demo")
	if err := Load().Validasi(); err != nil {
		t.Fatalf("staging harus tetap menerima APP_DEMO_PASSWORD: %v", err)
	}
}
