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
