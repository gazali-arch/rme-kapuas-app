package auth

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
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

// siapTOTPUji menyiapkan layanan dengan dua akun wajib TOTP yang sudah terdaftar dan jam limiter yang disuntik.
func siapTOTPUji(t *testing.T) (svc *Service, rahasia map[string]string, jam *time.Time, jejak *[]string) {
	t.Helper()
	users := NewMemUsers(
		User{ID: "u-a", Username: "kapus.a", Nama: "A", PasswordHash: "h:sandi-a-12345", Aktif: true, Penugasan: []Penugasan{{Peran: "kapus", FacilityID: "pkm-mantangai"}}},
		User{ID: "u-b", Username: "kapus.b", Nama: "B", PasswordHash: "h:sandi-b-12345", Aktif: true, Penugasan: []Penugasan{{Peran: "kapus", FacilityID: "pkm-mantangai"}}},
	)
	svc, _ = NewService(users, cepat{}, 30*time.Minute)
	svc.TOTP = NewTOTP(kunciUji(t), "uji")
	now := time.Now()
	jam = &now
	svc.TOTP.gagal.now = func() time.Time { return *jam }
	jejak = &[]string{}
	svc.Audit = func(_ audit.Pelaku, aksi, target string) { *jejak = append(*jejak, aksi+"|"+target) }
	rahasia = map[string]string{}
	for _, n := range []string{"a", "b"} {
		sess, err := svc.Masuk(Permintaan{Username: "kapus." + n, Password: "sandi-" + n + "-12345", IP: "1.1.1.1"})
		if err != nil {
			t.Fatal(err)
		}
		r, _, err := svc.MulaiDaftarTOTP(sess)
		if err != nil {
			t.Fatal(err)
		}
		kode, _ := totp.GenerateCode(r, time.Now())
		if _, err := svc.KonfirmasiDaftarTOTP(sess, audit.Sebagai("kapus"), kode); err != nil {
			t.Fatal(err)
		}
		rahasia[n] = r
	}
	return svc, rahasia, jam, jejak
}

func masukKode(t *testing.T, svc *Service, n string) Session {
	t.Helper()
	sess, err := svc.Masuk(Permintaan{Username: "kapus." + n, Password: "sandi-" + n + "-12345", IP: "1.1.1.1"})
	if err != nil || sess.Tahap != TahapKodeTOTP {
		t.Fatalf("masuk %s: tahap %q err %v", n, sess.Tahap, err)
	}
	return sess
}

// kodeBaru menghasilkan kode sah yang berbeda dari kode terpakai, dengan menggeser waktu satu langkah.
func kodeBaru(t *testing.T, rahasia string, langkah int) string {
	t.Helper()
	k, err := totp.GenerateCode(rahasia, time.Now().Add(time.Duration(langkah)*30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestTOTPHitunganPerAkunTidakResetOlehLoginSandi(t *testing.T) {
	svc, rahasia, _, jejak := siapTOTPUji(t)
	oleh := audit.Sebagai("kapus")
	sess := masukKode(t, svc, "a")
	for i := 0; i < 4; i++ {
		if err := svc.VerifikasiTOTP(sess, oleh, "111111"); !errors.Is(err, ErrKodeTOTP) {
			t.Fatalf("salah ke-%d: %v", i+1, err)
		}
	}
	sess = masukKode(t, svc, "a") // login sandi berhasil tidak boleh mereset
	if err := svc.VerifikasiTOTP(sess, oleh, "222222"); !errors.Is(err, ErrKodeTOTP) {
		t.Fatalf("salah ke-5: %v", err)
	}
	sess = masukKode(t, svc, "a")
	if err := svc.VerifikasiTOTP(sess, oleh, "333333"); !errors.Is(err, ErrTOTPDiblokir) {
		t.Fatalf("harus terblokir: %v", err)
	}
	// Kode benar saat diblokir tetap ditolak.
	if err := svc.VerifikasiTOTP(sess, oleh, kodeBaru(t, rahasia["a"], 1)); !errors.Is(err, ErrTOTPDiblokir) {
		t.Fatalf("kode benar saat diblokir harus ditolak: %v", err)
	}
	if s, _ := svc.Sessions.Get(sess.ID); s.Tahap != TahapKodeTOTP {
		t.Error("sesi tidak boleh lolos saat diblokir")
	}
	var gagal, blokir int
	for _, j := range *jejak {
		if strings.HasPrefix(j, "FAILED_LOGIN|") {
			gagal++
			if strings.Contains(j, "111111") || strings.Contains(j, "222222") || strings.Contains(j, "333333") {
				t.Errorf("audit memuat kode yang diketik: %s", j)
			}
			if strings.Contains(j, "diblokir") {
				blokir++
			}
		}
	}
	if gagal < 5 || blokir < 2 {
		t.Errorf("audit FAILED_LOGIN (totp) kurang: gagal=%d blokir=%d jejak=%v", gagal, blokir, *jejak)
	}
}

func TestTOTPKodeBenarMeresetHitungan(t *testing.T) {
	svc, rahasia, _, _ := siapTOTPUji(t)
	oleh := audit.Sebagai("kapus")
	sess := masukKode(t, svc, "a")
	for i := 0; i < 4; i++ {
		_ = svc.VerifikasiTOTP(sess, oleh, "111111")
	}
	if err := svc.VerifikasiTOTP(sess, oleh, kodeBaru(t, rahasia["a"], 1)); err != nil {
		t.Fatalf("kode benar sebelum batas: %v", err)
	}
	if n := svc.TOTP.gagal.Jumlah("u-a"); n != 0 {
		t.Errorf("hitungan harus direset, = %d", n)
	}
	sess = masukKode(t, svc, "a")
	for i := 0; i < 4; i++ {
		if err := svc.VerifikasiTOTP(sess, oleh, "111111"); errors.Is(err, ErrTOTPDiblokir) {
			t.Fatalf("belum boleh diblokir pada salah ke-%d", i+1)
		}
	}
}

func TestTOTPBlokirBerakhirMenurutJam(t *testing.T) {
	svc, rahasia, jam, _ := siapTOTPUji(t)
	oleh := audit.Sebagai("kapus")
	sess := masukKode(t, svc, "a")
	for i := 0; i < batasKodeSalah; i++ {
		_ = svc.VerifikasiTOTP(sess, oleh, "111111")
	}
	sess = masukKode(t, svc, "a")
	if err := svc.VerifikasiTOTP(sess, oleh, "111111"); !errors.Is(err, ErrTOTPDiblokir) {
		t.Fatalf("harus terblokir: %v", err)
	}
	*jam = jam.Add(14 * time.Minute)
	if err := svc.VerifikasiTOTP(sess, oleh, "111111"); !errors.Is(err, ErrTOTPDiblokir) {
		t.Fatalf("14 menit: masih terblokir, got %v", err)
	}
	*jam = jam.Add(16 * time.Minute)
	if err := svc.VerifikasiTOTP(sess, oleh, kodeBaru(t, rahasia["a"], 1)); err != nil {
		t.Fatalf("setelah jendela lewat kode benar harus diterima: %v", err)
	}
}

func TestTOTPAkunBerbedaTidakSalingMemblokir(t *testing.T) {
	svc, rahasia, _, _ := siapTOTPUji(t)
	oleh := audit.Sebagai("kapus")
	sa := masukKode(t, svc, "a")
	for i := 0; i < batasKodeSalah; i++ {
		_ = svc.VerifikasiTOTP(sa, oleh, "111111")
	}
	sb := masukKode(t, svc, "b")
	if err := svc.VerifikasiTOTP(sb, oleh, kodeBaru(t, rahasia["b"], 1)); err != nil {
		t.Fatalf("akun B tidak boleh terdampak blokir akun A: %v", err)
	}
}

func TestPesanTOTPDiblokirNetral(t *testing.T) {
	if PesanTOTPDiblokir != "Terlalu banyak percobaan. Coba lagi nanti." {
		t.Errorf("pesan = %q", PesanTOTPDiblokir)
	}
}
