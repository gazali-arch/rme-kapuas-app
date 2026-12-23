package auth

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

type catatanAudit struct{ peran, aksi, target string }

// penghitungUsers membungkus UserStore, menghitung panggilan Cari, dan dapat dipaksa gagal.
type penghitungUsers struct {
	UserStore
	cari  int
	galat error
}

func (p *penghitungUsers) Cari(id string) (User, bool, error) {
	p.cari++
	if p.galat != nil {
		return User{}, false, p.galat
	}
	u, ok, err := p.UserStore.Cari(id)
	if err != nil {
		return u, ok, fmt.Errorf("cari akun uji: %w", err)
	}
	return u, ok, nil
}

func layananUjiGagal(t *testing.T) (*Service, *[]catatanAudit, *penghitungUsers) {
	t.Helper()
	demo, err := DemoUsers(cepat{}, "rahasia")
	if err != nil {
		t.Fatal(err)
	}
	users := &penghitungUsers{UserStore: demo}
	svc, err := NewService(users, cepat{}, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	var jejak []catatanAudit
	svc.Audit = func(oleh audit.Pelaku, aksi, target string) {
		jejak = append(jejak, catatanAudit{oleh.Peran, aksi, target})
	}
	return svc, &jejak, users
}

func TestFailedLoginUsernameDikenalDicatat(t *testing.T) {
	svc, jejak, _ := layananUjiGagal(t)
	if _, err := svc.Masuk(Permintaan{Username: " Dokter1 ", Password: "salah", IP: "1.1.1.1"}); err != ErrKredensial {
		t.Fatalf("err = %v, want ErrKredensial", err)
	}
	if len(*jejak) != 1 || (*jejak)[0].aksi != "FAILED_LOGIN" || (*jejak)[0].target != "dokter1" {
		t.Errorf("jejak = %+v, want FAILED_LOGIN target dokter1", *jejak)
	}
}

func TestFailedLoginIdentitasNIPDanEmailDipetakanKeUsername(t *testing.T) {
	users := NewMemUsers(User{ID: "u1", Username: "siti.uji", Nama: "Siti", NIP: "199001012020122001", Email: "siti@contoh.go.id",
		PasswordHash: "h:benar", Aktif: true, Penugasan: []Penugasan{{Peran: "perawat"}}})
	svc, err := NewService(users, cepat{}, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	var jejak []catatanAudit
	svc.Audit = func(oleh audit.Pelaku, aksi, target string) {
		jejak = append(jejak, catatanAudit{oleh.Peran, aksi, target})
	}
	for i, id := range []string{"199001012020122001", "SITI@contoh.go.id"} {
		if _, err := svc.Masuk(Permintaan{Username: id, Password: "salah", IP: "5.5.5." + string(rune('1'+i))}); err != ErrKredensial {
			t.Fatalf("err = %v, want ErrKredensial", err)
		}
	}
	if len(jejak) != 2 {
		t.Fatalf("jejak = %+v", jejak)
	}
	for _, c := range jejak {
		if c.aksi != "FAILED_LOGIN" || c.target != "siti.uji" {
			t.Errorf("catatan = %+v, want target siti.uji (bukan NIP atau email)", c)
		}
	}
}

func TestFailedLoginUsernameTakDikenalTidakDisimpan(t *testing.T) {
	svc, jejak, _ := layananUjiGagal(t)
	mirip := "KataSandiRahasia!2024"
	if _, err := svc.Masuk(Permintaan{Username: mirip, Password: "x", IP: "1.1.1.1"}); err != ErrKredensial {
		t.Fatalf("err = %v, want ErrKredensial", err)
	}
	if len(*jejak) != 1 || (*jejak)[0].target != TargetTakDikenal {
		t.Fatalf("jejak = %+v, want target tepat %q (tanpa sidik)", *jejak, TargetTakDikenal)
	}
}

func TestFailedLoginCariErrorMemakaiPenandaTetap(t *testing.T) {
	svc, jejak, users := layananUjiGagal(t)
	// Gangguan hanya pada Cari awal: akun dikenal tetapi tidak terbaca, jalur Masuk mengembalikan galat tanpa audit.
	boom := errors.New("db mati")
	users.galat = boom
	_, err := svc.Masuk(Permintaan{Username: "dokter1", Password: "rahasia", IP: "6.6.6.6"})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want membungkus galat Cari (%%w)", err)
	}
	if len(*jejak) != 0 {
		t.Errorf("galat Cari tanpa keputusan lolos/gagal tidak boleh diaudit: %+v", *jejak)
	}
	// Cabang captcha dengan Cari gagal: target memakai penanda tetap, bukan teks yang diketik.
	users.galat = nil
	for i := 0; i < AmbangCaptcha; i++ {
		_, _ = svc.Masuk(Permintaan{Username: "hantu-x", Password: "x", IP: "6.6.6.7"})
	}
	users.galat = boom
	*jejak = nil
	if _, err := svc.Masuk(Permintaan{Username: "hantu-x", Password: "x", IP: "6.6.6.7"}); !errors.Is(err, ErrCaptcha) {
		t.Fatalf("err = %v, want ErrCaptcha", err)
	}
	if len(*jejak) != 1 || (*jejak)[0].target != "captcha "+TargetTakDikenal {
		t.Errorf("jejak = %+v, want captcha %s", *jejak, TargetTakDikenal)
	}
}

func TestFailedLoginCabangDiblokirDanCaptchaTidakBocor(t *testing.T) {
	svc, jejak, _ := layananUjiGagal(t)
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
		captcha = captcha || c.target == "captcha "+TargetTakDikenal
		blokir = blokir || c.target == "diblokir "+TargetTakDikenal
	}
	if !captcha || !blokir {
		t.Errorf("cabang captcha=%v diblokir=%v harus tercatat dengan penanda tetap: %+v", captcha, blokir, *jejak)
	}
}

func TestFailedLoginDiblokirUsernameDikenal(t *testing.T) {
	svc, jejak, _ := layananUjiGagal(t)
	for i := 0; i < 5; i++ {
		_, _ = svc.Masuk(Permintaan{Username: "dokter1", Password: "salah", IP: "7.7.7.7"})
	}
	*jejak = nil
	if _, err := svc.Masuk(Permintaan{Username: "Dokter1", Password: "rahasia", IP: "7.7.7.7"}); err != ErrDiblokir {
		t.Fatalf("err = %v, want ErrDiblokir", err)
	}
	if len(*jejak) != 1 || (*jejak)[0].target != "diblokir dokter1" {
		t.Errorf("jejak = %+v, want diblokir dokter1", *jejak)
	}
}

// Galat dan entri audit untuk akun dikenal dan tak dikenal tidak boleh dapat dibedakan selain kolom target.
func TestFailedLoginJalurDikenalDanTakDikenalSerupa(t *testing.T) {
	svc, jejak, _ := layananUjiGagal(t)
	_, e1 := svc.Masuk(Permintaan{Username: "dokter1", Password: "salah", IP: "2.2.2.2", UnitID: "u1"})
	_, e2 := svc.Masuk(Permintaan{Username: "tidak-ada-sama-sekali", Password: "salah", IP: "2.2.2.3", UnitID: "u1"})
	if e1 != e2 || e1 != ErrKredensial || e1.Error() != e2.Error() {
		t.Errorf("galat berbeda: %v | %v", e1, e2)
	}
	if len(*jejak) != 2 {
		t.Fatalf("jejak = %+v", *jejak)
	}
	a, b := (*jejak)[0], (*jejak)[1]
	if a.peran != b.peran || a.aksi != b.aksi {
		t.Errorf("entri audit berbeda selain target: %+v | %+v", a, b)
	}
	if a.target == b.target {
		t.Errorf("target harus berbeda (username akun vs penanda tetap): %+v", a)
	}
}

// Satu Masuk memanggil Users.Cari tepat sekali pada setiap jalur (PgUsers.Cari = 2 kueri).
func TestFailedLoginJumlahCariPerMasuk(t *testing.T) {
	gagal := func(svc *Service, ip string, n int) {
		for i := 0; i < n; i++ {
			_, _ = svc.Masuk(Permintaan{Username: "dokter1", Password: "salah", IP: ip})
		}
	}
	kasus := []struct {
		nama    string
		siap    func(svc *Service)
		sandi   string
		wantErr error
	}{
		{"gagal sandi", func(*Service) {}, "salah", ErrKredensial},
		{"sukses", func(*Service) {}, "rahasia", nil},
		{"captcha", func(svc *Service) { gagal(svc, "10.0.0.1", AmbangCaptcha) }, "rahasia", ErrCaptcha},
		{"diblokir", func(svc *Service) { gagal(svc, "10.0.0.1", 5) }, "rahasia", ErrDiblokir},
	}
	for _, k := range kasus {
		t.Run(k.nama, func(t *testing.T) {
			svc, _, users := layananUjiGagal(t)
			k.siap(svc)
			users.cari = 0
			_, err := svc.Masuk(Permintaan{Username: "dokter1", Password: k.sandi, IP: "10.0.0.1"})
			if err != k.wantErr {
				t.Fatalf("err = %v, want %v", err, k.wantErr)
			}
			if users.cari != 1 {
				t.Errorf("Cari dipanggil %d kali, want 1", users.cari)
			}
		})
	}
}

func TestFailedLoginLimiterTetapMemblokirLimaKali(t *testing.T) {
	svc, _, _ := layananUjiGagal(t)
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
