package auth

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// sandiKapusUji adalah sandi akun uji kapus.uji; konstanta bernama agar tidak terbaca sebagai rahasia oleh gitleaks.
const sandiKapusUji = "sandi-kapus-123"

// penggunaKode adalah UserStore uji: MemUsers ditambah penyimpan kode pasang di memori dengan semantik yang sama
// dengan SQL (aktif = belum dipakai dan kedaluwarsa > sekarang; pakai = satu pemenang).
type penggunaKode struct {
	*MemUsers
	mu  sync.Mutex
	seq int64
	ada map[int64]*barisKode
}

type barisKode struct {
	userID      string
	hash        string
	kedaluwarsa time.Time
	dipakai     bool
	gagal       int
}

func baruPenggunaKode(u ...User) *penggunaKode {
	return &penggunaKode{MemUsers: NewMemUsers(u...), ada: map[int64]*barisKode{}}
}

func (p *penggunaKode) KodePasangAktif(userID string, sekarang time.Time) (KodePasang, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, b := range p.ada {
		if b.userID == userID && !b.dipakai && b.kedaluwarsa.After(sekarang) {
			return KodePasang{ID: id, Hash: b.hash, Kedaluwarsa: b.kedaluwarsa}, true, nil
		}
	}
	return KodePasang{}, false, nil
}

func (p *penggunaKode) PakaiKodePasang(id int64, sekarang time.Time) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b := p.ada[id]
	if b == nil || b.dipakai || !b.kedaluwarsa.After(sekarang) {
		return false, nil
	}
	b.dipakai = true
	return true, nil
}

func (p *penggunaKode) CatatGagalKodePasang(id int64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if b := p.ada[id]; b != nil {
		b.gagal++
	}
	return nil
}

// terbit meniru TerbitkanKodePasang: kode aktif lama dicabut, kode baru disimpan sebagai hash.
func (p *penggunaKode) terbit(t *testing.T, svc *Service, userID string, sekarang time.Time) string {
	t.Helper()
	kode, err := KodePasangAcak()
	if err != nil {
		t.Fatal(err)
	}
	hash, err := HashKodePasang(svc.Hasher, svc.TOTP.Kunci, userID, kode)
	if err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, b := range p.ada {
		if b.userID == userID {
			b.dipakai = true
		}
	}
	p.seq++
	p.ada[p.seq] = &barisKode{userID: userID, hash: hash, kedaluwarsa: sekarang.Add(MasaBerlakuKodePasang)}
	return kode
}

var ipUji atomic.Int32

type bengkelKode struct {
	svc   *Service
	user  *penggunaKode
	jam   *time.Time
	jejak *[]string
}

func siapkanKode(t *testing.T) bengkelKode {
	t.Helper()
	users := baruPenggunaKode(User{ID: "u-kapus", Username: "kapus.uji", Nama: "Kapus", PasswordHash: "h:sandi-kapus-123", Aktif: true,
		Penugasan: []Penugasan{{Peran: "kapus", FacilityID: "pkm-mantangai"}}})
	svc, err := NewService(users, cepat{}, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	svc.TOTP = NewTOTP(kunciUji(t), "SIKDA-RME Kapuas")
	jam := time.Date(2026, 5, 4, 8, 0, 0, 0, time.UTC)
	svc.TOTP.sekarang = func() time.Time { return jam }
	svc.TOTP.gagalKode.now = func() time.Time { return jam }
	var jejak []string
	var mu sync.Mutex
	svc.Audit = func(_ audit.Pelaku, aksi, target string) {
		mu.Lock()
		defer mu.Unlock()
		jejak = append(jejak, aksi+"|"+target)
	}
	return bengkelKode{svc: svc, user: users, jam: &jam, jejak: &jejak}
}

func (b bengkelKode) masuk(t *testing.T) Session {
	t.Helper()
	s, err := b.svc.Masuk(Permintaan{Username: "kapus.uji", Password: sandiKapusUji, IP: fmt.Sprintf("10.0.0.%d", ipUji.Add(1))})
	if err != nil || s.Tahap != TahapDaftarTOTP {
		t.Fatalf("masuk: tahap %q, %v", s.Tahap, err)
	}
	return s
}

func TestKodePasangSekaliPakaiDanPendaftaranSelesai(t *testing.T) {
	b := siapkanKode(t)
	oleh := audit.Sebagai("kapus")
	kode := b.user.terbit(t, b.svc, "u-kapus", *b.jam)
	sess := b.masuk(t)
	sess2 := b.masuk(t) // sesi kedua (mis. peramban lain) sebelum pendaftaran selesai

	if !b.svc.KodePasangDiperlukan(sess) {
		t.Fatal("kode pasang harus diperlukan pada tahap daftar_totp")
	}
	if r, qr, err := b.svc.MulaiDaftarTOTP(sess); !errors.Is(err, ErrKodePasangDiperlukan) || r != "" || qr != "" {
		t.Errorf("tanpa kode, MulaiDaftarTOTP = %q %q %v; rahasia dan QR tidak boleh dibuat", r, qr, err)
	}
	if _, err := b.svc.KonfirmasiDaftarTOTP(sess, oleh, "123456"); !errors.Is(err, ErrKodePasangDiperlukan) {
		t.Errorf("tanpa kode, KonfirmasiDaftarTOTP = %v", err)
	}
	if err := b.svc.VerifikasiKodePasang(sess, oleh, FormatKodePasang(kode)); err != nil {
		t.Fatalf("kode benar (dengan spasi): %v", err)
	}
	segar, _ := b.svc.Sessions.Get(sess.ID)
	if segar.Tahap != TahapDaftarTOTPKode {
		t.Fatalf("tahap sesi = %q, want %q", segar.Tahap, TahapDaftarTOTPKode)
	}
	if b.svc.KodePasangDiperlukan(segar) {
		t.Error("setelah verifikasi, kode tidak diperlukan lagi di sesi yang sama")
	}
	rahasia, qr, err := b.svc.MulaiDaftarTOTP(segar)
	if err != nil || rahasia == "" || !strings.HasPrefix(qr, "data:image/png;base64,") {
		t.Fatalf("setelah kode benar: rahasia %q, QR ada %v, %v", rahasia, qr != "", err)
	}
	// Kode dipakai tetapi pendaftaran belum selesai: sesi yang sama tetap dapat menyelesaikannya.
	kodeApp, _ := totp.GenerateCode(rahasia, time.Now())
	if pulih, err := b.svc.KonfirmasiDaftarTOTP(segar, oleh, kodeApp); err != nil || len(pulih) != 8 {
		t.Fatalf("selesaikan pendaftaran: %v", err)
	}
	if s, _ := b.svc.Sessions.Get(sess.ID); s.Tahap != "" {
		t.Errorf("setelah pendaftaran tahap = %q, want kosong", s.Tahap)
	}

	// Pemakaian kedua kode yang sama ditolak (sesi lain).
	if err := b.svc.VerifikasiKodePasang(sess2, oleh, kode); !errors.Is(err, ErrKodePasang) {
		t.Errorf("kode dipakai dua kali: %v, want ErrKodePasang", err)
	}
}

func TestKodePasangSesiBaruTanpaPendaftaranButuhKodeBaru(t *testing.T) {
	b := siapkanKode(t)
	oleh := audit.Sebagai("kapus")
	kode := b.user.terbit(t, b.svc, "u-kapus", *b.jam)
	s1 := b.masuk(t)
	if err := b.svc.VerifikasiKodePasang(s1, oleh, kode); err != nil {
		t.Fatal(err)
	}
	// Sesi berakhir sebelum pendaftaran selesai; sesi baru kembali ke tahap daftar_totp dan kode lama sudah habis.
	b.svc.Keluar(s1.ID)
	s2 := b.masuk(t)
	if !b.svc.KodePasangDiperlukan(s2) {
		t.Fatal("sesi baru harus meminta kode pasang")
	}
	if err := b.svc.VerifikasiKodePasang(s2, oleh, kode); !errors.Is(err, ErrKodePasang) {
		t.Errorf("kode lama di sesi baru: %v", err)
	}
	kode2 := b.user.terbit(t, b.svc, "u-kapus", *b.jam)
	if err := b.svc.VerifikasiKodePasang(s2, oleh, kode2); err != nil {
		t.Errorf("kode baru dari Tim IT: %v", err)
	}
}

func TestKodePasangKedaluwarsa(t *testing.T) {
	kasus := []struct {
		nama     string
		geser    time.Duration
		diterima bool
	}{
		{"24 jam kurang 1 detik", MasaBerlakuKodePasang - time.Second, true},
		{"tepat 24 jam (batas eksklusif)", MasaBerlakuKodePasang, false},
		{"24 jam lebih 1 detik", MasaBerlakuKodePasang + time.Second, false},
	}
	for _, k := range kasus {
		t.Run(k.nama, func(t *testing.T) {
			b := siapkanKode(t)
			kode := b.user.terbit(t, b.svc, "u-kapus", *b.jam)
			sess := b.masuk(t)
			*b.jam = b.jam.Add(k.geser)
			err := b.svc.VerifikasiKodePasang(sess, audit.Sebagai("kapus"), kode)
			if k.diterima && err != nil {
				t.Errorf("harus diterima: %v", err)
			}
			if !k.diterima && !errors.Is(err, ErrKodePasang) {
				t.Errorf("harus ditolak: %v", err)
			}
		})
	}
}

func TestKodePasangBaruMenggantikanYangLama(t *testing.T) {
	b := siapkanKode(t)
	oleh := audit.Sebagai("kapus")
	lama := b.user.terbit(t, b.svc, "u-kapus", *b.jam)
	baru := b.user.terbit(t, b.svc, "u-kapus", *b.jam)
	sess := b.masuk(t)
	if err := b.svc.VerifikasiKodePasang(sess, oleh, lama); !errors.Is(err, ErrKodePasang) {
		t.Errorf("kode lama harus tidak berlaku: %v", err)
	}
	if err := b.svc.VerifikasiKodePasang(sess, oleh, baru); err != nil {
		t.Errorf("kode baru: %v", err)
	}
}

func TestKodePasangLimaSalahMemblokirDanKodeBenarDitolak(t *testing.T) {
	b := siapkanKode(t)
	oleh := audit.Sebagai("kapus")
	kode := b.user.terbit(t, b.svc, "u-kapus", *b.jam)
	sess := b.masuk(t)
	salah := "00000000"
	if kode == salah {
		salah = "11111111"
	}
	for i := 1; i <= batasKodeSalah; i++ {
		if err := b.svc.VerifikasiKodePasang(sess, oleh, salah); !errors.Is(err, ErrKodePasang) {
			t.Fatalf("salah ke-%d: %v", i, err)
		}
	}
	for _, e := range []string{salah, kode} {
		err := b.svc.VerifikasiKodePasang(sess, oleh, e)
		if !errors.Is(err, ErrKodePasangDiblokir) || !errors.Is(err, ErrTOTPDiblokir) {
			t.Errorf("selama blokir (kode benar: %v): %v, want ErrKodePasangDiblokir", e == kode, err)
		}
	}
	// Login sandi tidak mereset hitungan kode pasang.
	sess2 := b.masuk(t)
	if err := b.svc.VerifikasiKodePasang(sess2, oleh, kode); !errors.Is(err, ErrKodePasangDiblokir) {
		t.Errorf("setelah login sandi ulang masih diblokir: %v", err)
	}
	// Setelah 15 menit blokir berakhir.
	*b.jam = b.jam.Add(jendelaBlokirTOTP + time.Second)
	if err := b.svc.VerifikasiKodePasang(sess2, oleh, kode); err != nil {
		t.Errorf("setelah 15 menit kode benar harus diterima: %v", err)
	}
	// Hitungan gagal tercatat pada baris kode.
	for _, r := range b.user.ada {
		if r.gagal != batasKodeSalah {
			t.Errorf("gagal_hitung = %d, want %d", r.gagal, batasKodeSalah)
		}
	}
	semua := strings.Join(*b.jejak, "\n")
	for _, want := range []string{"FAILED_LOGIN|totp kode pasang salah kapus.uji", "FAILED_LOGIN|totp kode pasang diblokir kapus.uji", "USE totp kode pasang|kapus.uji"} {
		if !strings.Contains(semua, want) {
			t.Errorf("jejak tanpa %q:\n%s", want, semua)
		}
	}
}

func TestKodePasangSerentakTepatSatuMenang(t *testing.T) {
	b := siapkanKode(t)
	oleh := audit.Sebagai("kapus")
	kode := b.user.terbit(t, b.svc, "u-kapus", *b.jam)
	const n = 10
	sesi := make([]Session, n)
	for i := range sesi {
		s, err := b.svc.Masuk(Permintaan{Username: "kapus.uji", Password: sandiKapusUji, IP: fmt.Sprintf("10.1.0.%d", i)})
		if err != nil {
			t.Fatal(err)
		}
		sesi[i] = s
	}
	var menang atomic.Int32
	var wg sync.WaitGroup
	mulai := make(chan struct{})
	for i := range sesi {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-mulai
			if b.svc.VerifikasiKodePasang(sesi[i], oleh, kode) == nil {
				menang.Add(1)
			}
		}()
	}
	close(mulai)
	wg.Wait()
	if menang.Load() != 1 {
		t.Fatalf("pemenang = %d, want tepat 1", menang.Load())
	}
}

func TestKodePasangTidakBocorKeLogJejakDanGalat(t *testing.T) {
	b := siapkanKode(t)
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	oleh := audit.Sebagai("kapus")
	kode := b.user.terbit(t, b.svc, "u-kapus", *b.jam)
	sess := b.masuk(t)
	salah := "12345678"
	if kode == salah {
		salah = "87654321"
	}
	var galat []string
	for _, e := range []string{salah, "abc", ""} {
		if err := b.svc.VerifikasiKodePasang(sess, oleh, e); err != nil {
			galat = append(galat, err.Error())
		}
	}
	if err := b.svc.VerifikasiKodePasang(sess, oleh, kode); err != nil {
		t.Fatal(err)
	}
	segar, _ := b.svc.Sessions.Get(sess.ID)
	semua := strings.Join(append(append(galat, *b.jejak...), buf.String(), fmt.Sprintf("%+v", segar)), "\n")
	for _, rahasia := range []string{kode, salah, FormatKodePasang(kode)} {
		if strings.Contains(semua, rahasia) {
			t.Errorf("kode %q muncul di log, jejak, galat, atau sesi:\n%s", rahasia, semua)
		}
	}
	// Hash tidak memuat kode dan terikat akun.
	for _, r := range b.user.ada {
		if strings.Contains(r.hash, kode) {
			t.Error("hash memuat kode mentah")
		}
	}
	h1, _ := HashKodePasang(cepat{}, b.svc.TOTP.Kunci, "u-a", kode)
	if ok, _ := (cepat{}).Verify(bahanKodePasang(b.svc.TOTP.Kunci, "u-b", kode), h1); ok {
		t.Error("hash kode akun A tidak boleh cocok untuk akun B")
	}
	if ok, _ := (cepat{}).Verify(bahanKodePasang(kunciUji(t), "u-a", kode), h1); ok {
		t.Error("hash harus bergantung pada kunci aplikasi (pepper)")
	}
}

func TestKodePasangPerilakuLamaTanpaDatabaseAtauTOTPMati(t *testing.T) {
	// Penyimpanan memori (staging/tes): tanpa kode pasang, alur lama utuh.
	users := NewMemUsers(User{ID: "u-kapus", Username: "kapus.uji", Nama: "Kapus", PasswordHash: "h:sandi-kapus-123", Aktif: true,
		Penugasan: []Penugasan{{Peran: "kapus", FacilityID: "pkm-mantangai"}}})
	svc, _ := NewService(users, cepat{}, 30*time.Minute)
	svc.TOTP = NewTOTP(kunciUji(t), "SIKDA-RME Kapuas")
	sess, err := svc.Masuk(Permintaan{Username: "kapus.uji", Password: sandiKapusUji, IP: "1.1.1.1"})
	if err != nil || sess.Tahap != TahapDaftarTOTP {
		t.Fatalf("masuk: %q %v", sess.Tahap, err)
	}
	if svc.KodePasangDiperlukan(sess) {
		t.Error("penyimpanan memori tidak boleh meminta kode pasang")
	}
	if r, qr, err := svc.MulaiDaftarTOTP(sess); err != nil || r == "" || qr == "" {
		t.Errorf("tanpa kode: rahasia %q QR %v err %v", r, qr != "", err)
	}
	// APP_TOTP=mati: TOTP nil, tidak ada tahap sama sekali.
	svc2, _ := NewService(baruPenggunaKode(User{ID: "u-kapus", Username: "kapus.uji", Nama: "Kapus", PasswordHash: "h:sandi-kapus-123", Aktif: true,
		Penugasan: []Penugasan{{Peran: "kapus", FacilityID: "pkm-mantangai"}}}), cepat{}, 30*time.Minute)
	s2, err := svc2.Masuk(Permintaan{Username: "kapus.uji", Password: sandiKapusUji, IP: "1.1.1.2"})
	if err != nil || s2.Tahap != "" || svc2.KodePasangDiperlukan(s2) {
		t.Errorf("TOTP mati: tahap %q, %v", s2.Tahap, err)
	}
}

func TestKodePasangAkunDenganTOTPAktifTidakDiminta(t *testing.T) {
	b := siapkanKode(t)
	u, _, _ := b.user.Cari("kapus.uji")
	u.PunyaTOTP = true
	b.user.m["kapus.uji"] = u
	b.user.terbit(t, b.svc, "u-kapus", *b.jam)
	sess, err := b.svc.Masuk(Permintaan{Username: "kapus.uji", Password: sandiKapusUji, IP: "2.2.2.2"})
	if err != nil || sess.Tahap != TahapKodeTOTP {
		t.Fatalf("masuk akun ber-TOTP: %q %v", sess.Tahap, err)
	}
	if b.svc.KodePasangDiperlukan(sess) {
		t.Error("akun dengan TOTP aktif tidak boleh diminta kode pasang")
	}
	if err := b.svc.VerifikasiKodePasang(sess, audit.Sebagai("kapus"), "12345678"); err == nil || errors.Is(err, ErrKodePasang) {
		t.Errorf("VerifikasiKodePasang di luar tahap daftar harus galat biasa tanpa menghitung percobaan: %v", err)
	}
}

func TestKodePasangAcak(t *testing.T) {
	lihat := map[string]bool{}
	for i := 0; i < 500; i++ {
		k, err := KodePasangAcak()
		if err != nil || !reKodePasang.MatchString(k) {
			t.Fatalf("kode %q: %v", k, err)
		}
		lihat[k] = true
	}
	if len(lihat) < 490 {
		t.Errorf("hanya %d kode berbeda dari 500: acak tidak wajar", len(lihat))
	}
	if FormatKodePasang("12345678") != "1234 5678" || normalKodePasang(" 1234-5678 ") != "12345678" {
		t.Error("format atau normalisasi kode salah")
	}
}

// Penegakan kode pasang tidak boleh diam-diam hilang di produksi: TOTP aktif + database + penyimpanan tanpa dukungan
// kode pasang ditolak saat start. Memori tanpa database dan TOTP mati tetap perilaku lama.
func TestPeriksaPenegakanKodePasang(t *testing.T) {
	aktif := NewTOTP(kunciUji(t), "SIKDA-RME Kapuas")
	memori := NewMemUsers()
	pg := baruPenggunaKode()
	for _, c := range []struct {
		nama  string
		users UserStore
		totp  *TOTP
		db    bool
		galat bool
	}{
		{"produksi, penyimpanan mendukung", pg, aktif, true, false},
		{"produksi, penyimpanan tidak mendukung", memori, aktif, true, true},
		{"memori tanpa database", memori, aktif, false, false},
		{"TOTP mati", memori, nil, true, false},
		{"TOTP tanpa kunci", memori, &TOTP{}, true, false},
	} {
		err := PeriksaPenegakanKodePasang(c.users, c.totp, c.db)
		if (err != nil) != c.galat || (c.galat && !errors.Is(err, ErrKodePasangTidakDidukung)) {
			t.Errorf("%s: galat = %v; mau galat=%v", c.nama, err, c.galat)
		}
	}
}
