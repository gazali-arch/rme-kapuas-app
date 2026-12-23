package config

import (
	"strings"
	"testing"
)

func TestValidasiTOTPMode(t *testing.T) {
	tabel := []struct {
		nama, env, totp string
		setTOTP         bool
		galat           bool
	}{
		{"produksi mati ditolak", "production", "mati", true, true},
		{"produksi wajib lolos", "production", "wajib", true, false},
		{"produksi kosong mengikuti bawaan wajib", "production", "", false, false},
		{"staging mati lolos", "staging", "mati", true, false},
		{"staging tanpa isi lolos", "staging", "", false, false},
		{"produksi 'Wajib ' ditolak", "production", "Wajib ", true, true},
		{"produksi off ditolak", "production", "off", true, true},
		{"env lain mati ditolak", "dev", "mati", true, true},
	}
	for _, tc := range tabel {
		t.Run(tc.nama, func(t *testing.T) {
			kosongkanEnv(t)
			t.Setenv("APP_ENV", tc.env)
			t.Setenv("APP_TOTP_KEY", "rahasia-uji-123")
			t.Setenv("DATABASE_URL", "postgres://u:p@h/db")
			if tc.setTOTP {
				t.Setenv("APP_TOTP", tc.totp)
			}
			err := Load().Validasi()
			if (err != nil) != tc.galat {
				t.Fatalf("galat = %v, mau galat = %v", err, tc.galat)
			}
			if err != nil {
				if !strings.Contains(err.Error(), "APP_TOTP") || !strings.Contains(err.Error(), "wajib") {
					t.Errorf("pesan harus menyebut APP_TOTP dan wajib: %v", err)
				}
				if strings.Contains(err.Error(), "rahasia-uji-123") || strings.Contains(err.Error(), "postgres://") {
					t.Errorf("pesan membocorkan rahasia: %v", err)
				}
			}
		})
	}
}
