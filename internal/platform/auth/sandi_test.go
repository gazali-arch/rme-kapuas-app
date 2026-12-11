package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestCaptchaSetelahTigaGagal(t *testing.T) {
	users, _ := DemoUsers(cepat{}, "rahasia")
	svc, err := NewService(users, cepat{}, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	p := Permintaan{Username: "dokter1", Password: "salah", IP: "10.0.0.1"}
	for i := 0; i < AmbangCaptcha; i++ {
		if svc.PerluCaptcha(p.IP, p.Username) {
			t.Fatalf("Captcha muncul terlalu cepat (gagal ke-%d)", i)
		}
		if _, err := svc.Masuk(p); !errors.Is(err, ErrKredensial) {
			t.Fatalf("gagal ke-%d: %v", i+1, err)
		}
	}
	if !svc.PerluCaptcha(p.IP, p.Username) {
		t.Fatal("setelah 3 kali gagal Captcha wajib")
	}
	// Sandi benar tanpa Captcha tetap ditolak.
	p.Password = "rahasia"
	if _, err := svc.Masuk(p); !errors.Is(err, ErrCaptcha) {
		t.Fatalf("tanpa Captcha: %v, want ErrCaptcha", err)
	}
	id, gambar, err := svc.Captcha.Buat()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(gambar, "data:image/svg+xml;base64,") {
		t.Errorf("gambar Captcha = %.40s", gambar)
	}
	jawab := svc.Captcha.m[id].jawab
	p.CaptchaID, p.Captcha = id, strings.ToLower(jawab)
	if _, err := svc.Masuk(p); err != nil {
		t.Fatalf("Captcha dan sandi benar: %v", err)
	}
	if svc.Captcha.Cocok(id, jawab) {
		t.Error("Captcha harus sekali pakai")
	}
	if svc.PerluCaptcha(p.IP, p.Username) {
		t.Error("setelah berhasil masuk hitungan gagal direset")
	}
}

func TestCaptchaKedaluwarsa(t *testing.T) {
	c := NewCaptcha()
	now := time.Now()
	c.now = func() time.Time { return now }
	id, _, _ := c.Buat()
	jawab := c.m[id].jawab
	now = now.Add(6 * time.Minute)
	if c.Cocok(id, jawab) {
		t.Error("Captcha lewat 5 menit harus ditolak")
	}
}

func TestWajibGantiSandiSementara(t *testing.T) {
	u := User{ID: "u-1", Username: "siti.uji", Nama: "Siti", PasswordHash: "h:sementara-123", Aktif: true, WajibGantiSandi: true,
		Penugasan: []Penugasan{{Peran: "perawat", FacilityID: "pkm-mantangai"}}}
	users := NewMemUsers(u)
	svc, _ := NewService(users, cepat{}, 30*time.Minute)
	var jejak []string
	svc.Audit = func(oleh audit.Pelaku, aksi, target string) { jejak = append(jejak, aksi) }
	sess, err := svc.Masuk(Permintaan{Username: "siti.uji", Password: "sementara-123", IP: "1.1.1.1"})
	if err != nil || !sess.WajibGantiSandi {
		t.Fatalf("masuk dengan sandi sementara: %+v %v", sess, err)
	}
	for _, c := range []struct{ lama, baru string }{
		{"salah", "kalimat panjang baru"}, {"sementara-123", "pendek"}, {"sementara-123", "sementara-123"}, {"sementara-123", "SITI.UJI-rahasia-2027"},
	} {
		if err := svc.GantiSandiSendiri(sess, audit.Sebagai("perawat"), c.lama, c.baru); err == nil {
			t.Errorf("ganti %q -> %q harus ditolak", c.lama, c.baru)
		}
	}
	if err := svc.GantiSandiSendiri(sess, audit.Sebagai("perawat"), "sementara-123", "sungai kapuas pagi hari"); err != nil {
		t.Fatal(err)
	}
	if s2, _ := svc.Sessions.Get(sess.ID); s2.WajibGantiSandi {
		t.Error("kewajiban ganti sandi harus dicabut dari sesi")
	}
	if _, err := svc.Masuk(Permintaan{Username: "siti.uji", Password: "sementara-123", IP: "1.1.1.2"}); err == nil {
		t.Error("sandi sementara tidak boleh dipakai lagi")
	}
	s3, err := svc.Masuk(Permintaan{Username: "siti.uji", Password: "sungai kapuas pagi hari", IP: "1.1.1.2"})
	if err != nil || s3.WajibGantiSandi {
		t.Fatalf("masuk dengan sandi baru: %+v %v", s3, err)
	}
	if !strings.Contains(strings.Join(jejak, ","), "UPDATE sandi") {
		t.Errorf("ganti sandi harus tercatat: %v", jejak)
	}
}
