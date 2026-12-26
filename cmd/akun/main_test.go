package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Penolakan terjadi sebelum koneksi database, jadi uji ini tidak butuh PostgreSQL.
func TestPeranPuskesmasTanpaPuskesmasDitolak(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	for _, args := range [][]string{
		{"tambah", "-u", "dokter.baru", "-nama", "dr. Baru", "-peran", "dokter"},
		{"tambah", "-u", "kapus.baru", "-nama", "dr. Baru", "-peran", "kapus", "-puskesmas", ""},
		{"peran", "-u", "dokter.baru", "-peran", "perawat"},
	} {
		err := jalan(args)
		if !errors.Is(err, auth.ErrPuskesmasWajib) {
			t.Errorf("%v: galat = %v; mau ErrPuskesmasWajib", args, err)
		}
	}
}

func TestPeranKabupatenTanpaPuskesmasLolosValidasi(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	for _, p := range []string{"gfk", "dinkes_bidang", "superadmin_it"} {
		err := jalan([]string{"tambah", "-u", "petugas.kab", "-nama", "Petugas", "-peran", p})
		if err == nil || errors.Is(err, auth.ErrPuskesmasWajib) || !strings.Contains(err.Error(), "DATABASE_URL") {
			t.Errorf("%s: harus lolos validasi dan berhenti di DATABASE_URL, dapat %v", p, err)
		}
	}
	err := jalan([]string{"tambah", "-u", "dokter.baru", "-nama", "dr. Baru", "-peran", "dokter", "-puskesmas", "pkm-mantangai"})
	if err == nil || errors.Is(err, auth.ErrPuskesmasWajib) {
		t.Errorf("peran Puskesmas dengan Puskesmas harus lolos validasi: %v", err)
	}
}

// Perintah yang menerbitkan kode pasang menolak lebih awal tanpa APP_TOTP_KEY, sebelum menyentuh database, sehingga
// akun tidak terlanjur dibuat atau direset tanpa kode. Peran tanpa kewajiban TOTP tidak butuh kunci.
func TestKodePasangButuhKunciTOTP(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://tidak-dipakai.invalid/x")
	t.Setenv("APP_TOTP_KEY", "")
	for _, args := range [][]string{
		{"totp-kode", "-u", "kapus.baru"},
		{"reset-totp", "-u", "kapus.baru"},
		{"tambah", "-u", "kapus.baru", "-nama", "Kapus", "-peran", "kapus", "-puskesmas", "pkm-mantangai"},
	} {
		err := jalan(args)
		if err == nil || !strings.Contains(err.Error(), "APP_TOTP_KEY") {
			t.Errorf("%v: harus menolak karena APP_TOTP_KEY kosong, dapat %v", args, err)
		}
	}
}

// `akun peran` dengan peran wajib TOTP juga butuh APP_TOTP_KEY, dicek sebelum database diubah; peran biasa tidak butuh.
func TestPeranWajibTOTPButuhKunci(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://tidak-dipakai.invalid/x")
	t.Setenv("APP_TOTP_KEY", "")
	for _, p := range []string{"kapus", "admin_puskesmas"} {
		err := jalan([]string{"peran", "-u", "akun.lama", "-peran", p, "-puskesmas", "pkm-mantangai"})
		if err == nil || !strings.Contains(err.Error(), "APP_TOTP_KEY") {
			t.Errorf("peran %s: harus menolak karena APP_TOTP_KEY kosong, dapat %v", p, err)
		}
	}
	for _, p := range []string{"gfk", "dinkes_bidang", "superadmin_it"} {
		err := jalan([]string{"peran", "-u", "akun.lama", "-peran", p})
		if err == nil || !strings.Contains(err.Error(), "APP_TOTP_KEY") {
			t.Errorf("peran %s: harus menolak karena APP_TOTP_KEY kosong, dapat %v", p, err)
		}
	}
	err := jalan([]string{"peran", "-u", "akun.lama", "-peran", "dokter", "-puskesmas", "pkm-mantangai"})
	if err != nil && strings.Contains(err.Error(), "APP_TOTP_KEY") {
		t.Errorf("peran dokter tidak butuh APP_TOTP_KEY: %v", err)
	}
}

func TestPerluKodeSetelahPeran(t *testing.T) {
	for _, c := range []struct {
		peran string
		punya bool
		mau   bool
	}{
		{"kapus", false, true},
		{"kapus", true, false},
		{"gfk", false, true},
		{"superadmin_it", false, true},
		{"dokter", false, false},
		{"perawat", true, false},
	} {
		if got := perluKodeSetelahPeran(c.peran, c.punya); got != c.mau {
			t.Errorf("perluKodeSetelahPeran(%q, %v) = %v; mau %v", c.peran, c.punya, got, c.mau)
		}
	}
}
