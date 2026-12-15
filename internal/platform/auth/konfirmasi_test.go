package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestKonfirmasiUlangKataSandiTanpaTOTP(t *testing.T) {
	users := NewMemUsers(User{ID: "u-admin", Username: "admin.uji", Nama: "Admin", PasswordHash: "h:sandi-admin-123", Aktif: true,
		Penugasan: []Penugasan{{Peran: "admin_puskesmas", FacilityID: "pkm-mantangai"}}})
	svc, _ := NewService(users, cepat{}, 30*time.Minute)
	var dicatat []string
	svc.Audit = func(_ audit.Pelaku, aksi, target string) { dicatat = append(dicatat, aksi+" "+target) }
	sess := Session{ID: "s1", UserID: "u-admin", Username: "admin.uji"}
	oleh := audit.Sebagai("admin_puskesmas")
	if svc.KonfirmasiPakaiTOTP() {
		t.Fatal("tanpa TOTP konfirmasi memakai kata sandi")
	}
	if err := svc.KonfirmasiUlang(sess, oleh, "sandi-admin-123", "kredensial_bridging"); err != nil {
		t.Fatalf("kata sandi benar: %v", err)
	}
	for i := 0; i < 4; i++ {
		if err := svc.KonfirmasiUlang(sess, oleh, "salah", "kredensial_bridging"); !errors.Is(err, ErrKonfirmasi) {
			t.Fatalf("salah ke-%d: %v", i+1, err)
		}
	}
	if err := svc.KonfirmasiUlang(sess, oleh, "salah", "kredensial_bridging"); !errors.Is(err, ErrKonfirmasiDiblokir) {
		t.Errorf("salah ke-5 harus memblokir: %v", err)
	}
	if err := svc.KonfirmasiUlang(sess, oleh, "sandi-admin-123", "kredensial_bridging"); !errors.Is(err, ErrKonfirmasiDiblokir) {
		t.Errorf("selama diblokir kata sandi benar pun ditolak: %v", err)
	}
	if len(dicatat) != 5 || dicatat[0] != "FAILED_CONFIRM kredensial_bridging admin.uji" {
		t.Errorf("jejak = %v", dicatat)
	}
}

func TestKonfirmasiUlangTOTP(t *testing.T) {
	users := NewMemUsers(User{ID: "u-admin", Username: "admin.uji", Nama: "Admin", PasswordHash: "h:sandi-admin-123", Aktif: true,
		Penugasan: []Penugasan{{Peran: "admin_puskesmas", FacilityID: "pkm-mantangai"}}})
	svc, _ := NewService(users, cepat{}, 30*time.Minute)
	svc.TOTP = NewTOTP(kunciUji(t), "SIKDA-RME Kapuas")
	oleh := audit.Sebagai("admin_puskesmas")
	sess, err := svc.Masuk(Permintaan{Username: "admin.uji", Password: "sandi-admin-123", IP: "1.1.1.1"})
	if err != nil || sess.Tahap != TahapDaftarTOTP {
		t.Fatalf("masuk: %q %v", sess.Tahap, err)
	}
	rahasia, _, err := svc.MulaiDaftarTOTP(sess)
	if err != nil {
		t.Fatal(err)
	}
	kode, _ := totp.GenerateCode(rahasia, time.Now())
	if _, err := svc.KonfirmasiDaftarTOTP(sess, oleh, kode); err != nil {
		t.Fatal(err)
	}
	if !svc.KonfirmasiPakaiTOTP() {
		t.Fatal("dengan TOTP konfirmasi memakai kode TOTP")
	}
	if err := svc.KonfirmasiUlang(sess, oleh, "sandi-admin-123", "kredensial_bridging"); !errors.Is(err, ErrKonfirmasi) {
		t.Errorf("kata sandi tidak berlaku saat TOTP aktif: %v", err)
	}
	if err := svc.KonfirmasiUlang(sess, oleh, kode, "kredensial_bridging"); !errors.Is(err, ErrKonfirmasi) {
		t.Errorf("kode TOTP yang sudah dipakai harus ditolak: %v", err)
	}
	baru, _ := totp.GenerateCode(rahasia, time.Now().Add(30*time.Second))
	if baru == kode {
		baru, _ = totp.GenerateCode(rahasia, time.Now().Add(-30*time.Second))
	}
	if err := svc.KonfirmasiUlang(sess, oleh, baru, "kredensial_bridging"); err != nil {
		t.Errorf("kode TOTP baru: %v", err)
	}
	if err := svc.KonfirmasiUlang(sess, oleh, "PULIH-1234", "kredensial_bridging"); !errors.Is(err, ErrKonfirmasi) {
		t.Errorf("kode pemulihan tidak berlaku untuk konfirmasi ulang: %v", err)
	}
	if s, ok := svc.Sessions.Get(sess.ID); !ok || s.Tahap != "" {
		t.Error("konfirmasi ulang tidak boleh mengubah tahap atau mengakhiri sesi")
	}
}
