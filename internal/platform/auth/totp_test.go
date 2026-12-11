package auth

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/pquerna/otp/totp"
)

func kunciUji(t *testing.T) *Kunci {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	k, err := KunciDariBase64(base64.StdEncoding.EncodeToString(b))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestKunciTerikatAkun(t *testing.T) {
	k := kunciUji(t)
	enc, err := k.Enkripsi([]byte("RAHASIA"), "akun-a")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := k.Dekripsi(enc, "akun-a"); err != nil || string(got) != "RAHASIA" {
		t.Fatalf("dekripsi = %q %v", got, err)
	}
	if _, err := k.Dekripsi(enc, "akun-b"); err == nil {
		t.Error("rahasia akun A tidak boleh terbuka untuk akun B")
	}
	if _, err := KunciDariBase64("pendek"); err == nil {
		t.Error("kunci bukan 32 byte harus ditolak")
	}
}

func TestAlurTOTP(t *testing.T) {
	users := NewMemUsers(User{ID: "u-kapus", Username: "kapus.uji", Nama: "Kapus", PasswordHash: "h:sandi-kapus-123", Aktif: true,
		Penugasan: []Penugasan{{Peran: "kapus", FacilityID: "pkm-mantangai"}}},
		User{ID: "u-perawat", Username: "perawat.uji", Nama: "Perawat", PasswordHash: "h:sandi-perawat-1", Aktif: true,
			Penugasan: []Penugasan{{Peran: "perawat", FacilityID: "pkm-mantangai"}}})
	svc, _ := NewService(users, cepat{}, 30*time.Minute)
	svc.TOTP = NewTOTP(kunciUji(t), "SIKDA-RME Kapuas")
	oleh := audit.Sebagai("kapus")

	if s, _ := svc.Masuk(Permintaan{Username: "perawat.uji", Password: "sandi-perawat-1", IP: "1.1.1.1"}); s.Tahap != "" {
		t.Errorf("perawat tidak wajib TOTP, tahap = %q", s.Tahap)
	}
	sess, err := svc.Masuk(Permintaan{Username: "kapus.uji", Password: "sandi-kapus-123", IP: "1.1.1.1"})
	if err != nil || sess.Tahap != TahapDaftarTOTP {
		t.Fatalf("kapus pertama kali: %q %v", sess.Tahap, err)
	}
	rahasia, _, err := svc.MulaiDaftarTOTP(sess)
	if err != nil || rahasia == "" {
		t.Fatalf("mulai daftar: %v", err)
	}
	if r2, _, _ := svc.MulaiDaftarTOTP(sess); r2 != rahasia {
		t.Error("memuat ulang halaman tidak boleh mengganti rahasia")
	}
	if _, err := svc.KonfirmasiDaftarTOTP(sess, oleh, "000000"); !errors.Is(err, ErrKodeTOTP) {
		t.Errorf("kode salah saat pasang: %v", err)
	}
	kode, _ := totp.GenerateCode(rahasia, time.Now())
	pulih, err := svc.KonfirmasiDaftarTOTP(sess, oleh, kode)
	if err != nil || len(pulih) != 8 {
		t.Fatalf("konfirmasi: %d kode, %v", len(pulih), err)
	}
	if s, _ := svc.Sessions.Get(sess.ID); s.Tahap != "" {
		t.Error("setelah pasang, sesi menjadi penuh")
	}

	// Masuk berikutnya: wajib kode.
	sess2, _ := svc.Masuk(Permintaan{Username: "kapus.uji", Password: "sandi-kapus-123", IP: "1.1.1.1"})
	if sess2.Tahap != TahapKodeTOTP {
		t.Fatalf("masuk kedua: tahap %q", sess2.Tahap)
	}
	if err := svc.VerifikasiTOTP(sess2, oleh, kode); !errors.Is(err, ErrKodeTOTP) {
		t.Errorf("kode yang sudah dipakai tidak boleh diterima lagi: %v", err)
	}
	if err := svc.VerifikasiTOTP(sess2, oleh, pulih[0]); err != nil {
		t.Fatalf("kode pemulihan: %v", err)
	}
	sess3, _ := svc.Masuk(Permintaan{Username: "kapus.uji", Password: "sandi-kapus-123", IP: "1.1.1.1"})
	if err := svc.VerifikasiTOTP(sess3, oleh, pulih[0]); !errors.Is(err, ErrKodeTOTP) {
		t.Errorf("kode pemulihan hanya sekali pakai: %v", err)
	}
	for i := 0; i < batasKodeSalah-1; i++ {
		_ = svc.VerifikasiTOTP(sess3, oleh, "111111")
	}
	if _, ada := svc.Sessions.Get(sess3.ID); ada {
		t.Error("setelah 5 kali salah sesi harus diakhiri")
	}
}
