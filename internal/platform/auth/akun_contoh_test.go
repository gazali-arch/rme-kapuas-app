package auth_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/jackc/pgx/v5"
)

type hasherCepat struct{}

func (hasherCepat) Hash(p string) (string, error) { return "h$" + p, nil }
func (hasherCepat) Verify(p, enc string) (bool, error) {
	return enc == "h$"+p, nil
}

type akunPalsu struct {
	row map[string]kueri.CariAkunRow
	pin map[string]string // id -> hash PIN
	err error
}

func (a akunPalsu) CariAkun(_ context.Context, u string) (kueri.CariAkunRow, error) {
	if a.err != nil {
		return kueri.CariAkunRow{}, a.err
	}
	r, ok := a.row[u]
	if !ok {
		return kueri.CariAkunRow{}, pgx.ErrNoRows
	}
	return r, nil
}

func (a akunPalsu) HashPINTTD(_ context.Context, id string) (string, error) {
	if p, ok := a.pin[id]; ok {
		return p, nil
	}
	return "", pgx.ErrNoRows
}

func TestNamaAkunContohDariDemoUsers(t *testing.T) {
	nama, err := auth.NamaAkunContoh()
	if err != nil {
		t.Fatal(err)
	}
	m, err := auth.DemoUsers(hasherCepat{}, "x")
	if err != nil {
		t.Fatal(err)
	}
	if len(nama) != len(m.Semua()) {
		t.Fatalf("NamaAkunContoh %d nama, DemoUsers punya %d akun", len(nama), len(m.Semua()))
	}
	ada := false
	for i, n := range nama {
		if n == "nonaktif1" {
			ada = true // akun contoh nonaktif ikut diperiksa: di database bisa diaktifkan kembali
		}
		if i > 0 && nama[i-1] > n {
			t.Fatalf("nama tidak terurut: %q sebelum %q", nama[i-1], n)
		}
	}
	if !ada {
		t.Error("nonaktif1 harus ikut diperiksa")
	}
}

func TestAkunContohAktifTerdeteksi(t *testing.T) {
	h := hasherCepat{}
	q := akunPalsu{
		row: map[string]kueri.CariAkunRow{
			"dokter1":      {ID: "1", Username: "dokter1", Status: "active", PasswordHash: "h$acak-lain"},      // PIN contoh
			"admindinkes1": {ID: "2", Username: "admindinkes1", Status: "active", PasswordHash: "h$demo"},      // sandi contoh
			"kapus1":       {ID: "3", Username: "kapus1", Status: "inactive", PasswordHash: "h$demo"},          // sudah nonaktif
			"admin1":       {ID: "4", Username: "admin1", Status: "active", PasswordHash: "h$sandi-sungguhan"}, // akun sungguhan senama
		},
		pin: map[string]string{"1": "h$" + auth.DemoPIN, "4": "h$pin-sungguhan"},
	}
	got, err := auth.AkunContohAktif(context.Background(), q, h)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "dokter1,admindinkes1" && strings.Join(got, ",") != "admindinkes1,dokter1" {
		t.Fatalf("terdeteksi %v; mau dokter1 dan admindinkes1 saja", got)
	}
	msg := auth.PesanAkunContohDiProduksi(got).Error()
	for _, s := range []string{"akun nonaktif -u dokter1", "akun nonaktif -u admindinkes1"} {
		if !strings.Contains(msg, s) {
			t.Errorf("pesan tidak memuat %q: %s", s, msg)
		}
	}
}

func TestAkunContohAktifKosongDanGalat(t *testing.T) {
	got, err := auth.AkunContohAktif(context.Background(), akunPalsu{}, hasherCepat{})
	if err != nil || len(got) != 0 {
		t.Fatalf("DB tanpa akun contoh: got=%v err=%v", got, err)
	}
	boom := errors.New("koneksi putus")
	if _, err := auth.AkunContohAktif(context.Background(), akunPalsu{err: boom}, hasherCepat{}); !errors.Is(err, boom) {
		t.Fatalf("galat DB harus diteruskan (gagal tertutup): %v", err)
	}
}

func TestValidasiPenugasan(t *testing.T) {
	for _, p := range []string{"loket_kasir", "dokter", "dokter_gigi", "perawat", "bidan", "apoteker_unit", "lab_analyst",
		"pj_klaster", "koordinator_program", "kapus", "admin_puskesmas", "nakes_pustu", "kader_posyandu"} {
		if err := auth.ValidasiPenugasan(p, ""); !errors.Is(err, auth.ErrPuskesmasWajib) {
			t.Errorf("%s tanpa Puskesmas harus ditolak, dapat %v", p, err)
		}
		if err := auth.ValidasiPenugasan(p, "  "); !errors.Is(err, auth.ErrPuskesmasWajib) {
			t.Errorf("%s dengan Puskesmas spasi harus ditolak, dapat %v", p, err)
		}
		if err := auth.ValidasiPenugasan(p, "pkm-mantangai"); err != nil {
			t.Errorf("%s dengan Puskesmas harus lolos: %v", p, err)
		}
	}
	for _, p := range []string{"gfk", "dinkes_bidang", "superadmin_it"} {
		if err := auth.ValidasiPenugasan(p, ""); err != nil {
			t.Errorf("peran kabupaten %s harus boleh tanpa Puskesmas: %v", p, err)
		}
	}
}

func TestPengelolaTolakPeranPuskesmasTanpaPuskesmas(t *testing.T) {
	p := &auth.Pengelola{Hasher: hasherCepat{}} // tanpa Pool: penolakan harus terjadi sebelum menyentuh DB
	if _, err := p.Buat(context.Background(), audit.Pelaku{}, "", "pegawai.baru", "Pegawai Baru", "dokter"); !errors.Is(err, auth.ErrPuskesmasWajib) {
		t.Errorf("Buat tanpa Puskesmas = %v", err)
	}
	if err := p.TugaskanPeran(context.Background(), audit.Pelaku{}, "", "pegawai.baru", "perawat"); !errors.Is(err, auth.ErrPuskesmasWajib) {
		t.Errorf("TugaskanPeran tanpa Puskesmas = %v", err)
	}
	if err := auth.TambahPeran(context.Background(), nil, "pegawai.baru", "bidan", ""); !errors.Is(err, auth.ErrPuskesmasWajib) {
		t.Errorf("TambahPeran tanpa Puskesmas = %v", err)
	}
	if err := auth.BuatAkun(context.Background(), nil, hasherCepat{}, "pegawai.baru", "Pegawai Baru", "sandi-panjang-1", "kapus", ""); !errors.Is(err, auth.ErrPuskesmasWajib) {
		t.Errorf("BuatAkun tanpa Puskesmas = %v", err)
	}
}
