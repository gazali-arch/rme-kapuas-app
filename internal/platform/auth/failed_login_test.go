package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

type catatanAudit struct{ peran, aksi, target string }

func layananUjiGagal(t *testing.T) (*Service, *[]catatanAudit) {
	t.Helper()
	users, err := DemoUsers(cepat{}, "rahasia")
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(users, cepat{}, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	var jejak []catatanAudit
	svc.Audit = func(oleh audit.Pelaku, aksi, target string) {
		jejak = append(jejak, catatanAudit{oleh.Peran, aksi, target})
	}
	return svc, &jejak
}

func TestFailedLoginUsernameDikenalDicatat(t *testing.T) {
	svc, jejak := layananUjiGagal(t)
	if _, err := svc.Masuk(Permintaan{Username: " Dokter1 ", Password: "salah", IP: "1.1.1.1"}); err != ErrKredensial {
		t.Fatalf("err = %v, want ErrKredensial", err)
	}
	if len(*jejak) != 1 || (*jejak)[0].aksi != "FAILED_LOGIN" || (*jejak)[0].target != "dokter1" {
		t.Errorf("jejak = %+v, want FAILED_LOGIN target dokter1", *jejak)
	}
}

func TestFailedLoginUsernameTakDikenalTidakDisimpan(t *testing.T) {
	svc, jejak := layananUjiGagal(t)
	mirip := "KataSandiRahasia!2024"
	if _, err := svc.Masuk(Permintaan{Username: mirip, Password: "x", IP: "1.1.1.1"}); err != ErrKredensial {
		t.Fatalf("err = %v, want ErrKredensial", err)
	}
	if len(*jejak) != 1 {
		t.Fatalf("jejak = %+v", *jejak)
	}
	tg := (*jejak)[0].target
	if strings.Contains(strings.ToLower(tg), strings.ToLower(mirip)) || strings.Contains(strings.ToLower(tg), "katasandi") {
		t.Errorf("target memuat teks yang diketik: %q", tg)
	}
	if want := TargetTakDikenal + " " + sidikTakDikenal(mirip); tg != want {
		t.Errorf("target = %q, want %q", tg, want)
	}
}

func TestFailedLoginCabangDiblokirDanCaptchaTidakBocor(t *testing.T) {
	svc, jejak := layananUjiGagal(t)
	mirip := "SandiBocor#99"
	for i := 0; i < 8; i++ {
		_, _ = svc.Masuk(Permintaan{Username: mirip, Password: "x", IP: "9.9.9.9"})
	}
	if len(*jejak) < 8 {
		t.Fatalf("jejak kurang: %d", len(*jejak))
	}
	var captcha, blokir bool
	for _, c := range *jejak {
		if c.aksi != "FAILED_LOGIN" {
			t.Errorf("aksi = %q", c.aksi)
		}
		if strings.Contains(strings.ToLower(c.target), "sandibocor") {
			t.Errorf("target bocor: %q", c.target)
		}
		captcha = captcha || strings.HasPrefix(c.target, "captcha "+TargetTakDikenal)
		blokir = blokir || strings.HasPrefix(c.target, "diblokir "+TargetTakDikenal)
	}
	if !captcha || !blokir {
		t.Errorf("cabang captcha=%v diblokir=%v harus tercatat dengan penanda tetap: %+v", captcha, blokir, *jejak)
	}
}

func TestSidikTakDikenal(t *testing.T) {
	a, b := sidikTakDikenal("Abc Def"), sidikTakDikenal("  abc def ")
	if a != b {
		t.Errorf("input setara beda sidik: %q %q", a, b)
	}
	if len(a) != 8 {
		t.Errorf("panjang sidik = %d, want 8", len(a))
	}
	if a == sidikTakDikenal("abc deg") {
		t.Error("input beda menghasilkan sidik sama")
	}
}

func TestFailedLoginPesanNetral(t *testing.T) {
	svc, _ := layananUjiGagal(t)
	_, e1 := svc.Masuk(Permintaan{Username: "dokter1", Password: "salah", IP: "2.2.2.2"})
	_, e2 := svc.Masuk(Permintaan{Username: "tidak-ada-sama-sekali", Password: "salah", IP: "2.2.2.3"})
	if e1 != ErrKredensial || e2 != ErrKredensial || e1.Error() != e2.Error() {
		t.Errorf("pesan berbeda: %v | %v", e1, e2)
	}
}

func TestFailedLoginLimiterTetapMemblokirLimaKali(t *testing.T) {
	svc, _ := layananUjiGagal(t)
	for i := 0; i < 5; i++ {
		if _, err := svc.Masuk(Permintaan{Username: "dokter1", Password: "salah", IP: "3.3.3.3"}); err == ErrDiblokir {
			t.Fatalf("terblokir terlalu dini pada percobaan %d", i+1)
		}
	}
	if _, err := svc.Masuk(Permintaan{Username: "dokter1", Password: "rahasia", IP: "3.3.3.3"}); err != ErrDiblokir {
		t.Errorf("setelah 5 gagal err = %v, want ErrDiblokir", err)
	}
	// Nama tak dikenal: kunci limiter tetap per teks yang diketik.
	for i := 0; i < 5; i++ {
		_, _ = svc.Masuk(Permintaan{Username: "hantu", Password: "x", IP: "4.4.4.4"})
	}
	if _, err := svc.Masuk(Permintaan{Username: "hantu", Password: "x", IP: "4.4.4.4"}); err != ErrDiblokir {
		t.Errorf("tak dikenal setelah 5 gagal err = %v, want ErrDiblokir", err)
	}
}
