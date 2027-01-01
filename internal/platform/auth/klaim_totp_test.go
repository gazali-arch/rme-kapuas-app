package auth

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/pquerna/otp/totp"
)

// Masa klaim harus menutupi seluruh masa berlaku satu kode: pustaka menerima kode periode ini dan satu periode ke kiri
// dan kanan (3 x 30 detik). Bila masa klaim lebih pendek, kode yang masih sah dapat dipakai ulang.
func TestMasaKlaimKodeLebihPanjangDariMasaBerlakuKode(t *testing.T) {
	if masaKlaimKode < 3*30*time.Second {
		t.Fatalf("masaKlaimKode = %v, harus minimal 90 detik", masaKlaimKode)
	}
}

// Rentang waktu sebenarnya yang diterima pustaka untuk satu kode (bukan angka yang diasumsikan): pemakaian ulang kode dapat
// terjadi sepanjang rentang itu, jadi masaKlaimKode harus lebih panjang darinya.
func TestMasaKlaimKodeMenutupiRentangDiterimaPustaka(t *testing.T) {
	rahasia := "JBSWY3DPEHPK3PXP"
	t0 := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC) // awal sebuah periode 30 detik
	kode, err := totp.GenerateCode(rahasia, t0)
	if err != nil {
		t.Fatal(err)
	}
	opsi := totp.ValidateOpts{Period: 30, Skew: 1, Digits: 6}
	var pertama, terakhir time.Duration
	ada := false
	for d := -3 * time.Minute; d <= 3*time.Minute; d += time.Second {
		if ok, _ := totp.ValidateCustom(kode, rahasia, t0.Add(d), opsi); ok {
			if !ada {
				pertama, ada = d, true
			}
			terakhir = d
		}
	}
	if !ada {
		t.Fatal("kode tidak pernah diterima; tes rusak")
	}
	rentang := terakhir - pertama + time.Second
	if masaKlaimKode < rentang {
		t.Errorf("masaKlaimKode %v lebih pendek dari rentang kode diterima pustaka %v", masaKlaimKode, rentang)
	}
	if rentang < 85*time.Second || rentang > 95*time.Second {
		t.Errorf("rentang diterima pustaka = %v, want sekitar 90 detik (periode 30 detik, toleransi 1)", rentang)
	}
}

// Kata sandi akun uji palsu pada tes unit (bukan rahasia; tidak dipakai di server mana pun).
const (
	sandiKlaimK = "sandi-k-12345"
	sandiKlaimC = "sandi-c-12345"
	sandiKlaimD = "sandi-d-12345"
)

func totpDenganJam(t *testing.T, simpan PenyimpanPercobaan, jam *time.Time) *TOTP {
	t.Helper()
	tt := NewTOTP(kunciUji(t), "uji")
	if simpan != nil {
		tt.PakaiPenyimpanPercobaan(simpan)
	}
	tt.sekarang = func() time.Time { return *jam }
	return tt
}

// Dua pemakai kode yang sama secara serentak: tepat satu yang menang, baik dengan penyimpan bersama (PostgreSQL) maupun
// tanpa (memori). Dua TOTP yang berbagi penyimpan meniru dua proses.
func TestKlaimKodeSerentakTepatSatuPemenang(t *testing.T) {
	for nama, bagi := range map[string]bool{"penyimpan bersama": true, "memori": false} {
		t.Run(nama, func(t *testing.T) {
			jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
			var simpan PenyimpanPercobaan
			if bagi {
				simpan = baruSimpanPalsu()
			}
			a, b := totpDenganJam(t, simpan, &jam), totpDenganJam(t, simpan, &jam)
			if !bagi {
				b = a // tanpa penyimpan bersama hanya satu proses yang berarti
			}
			var wg sync.WaitGroup
			var mu sync.Mutex
			menang := 0
			for i := 0; i < 20; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					x := a
					if i%2 == 1 {
						x = b
					}
					ok, err := x.klaimKode("u-a", "123456")
					if err != nil {
						t.Errorf("klaimKode: %v", err)
						return
					}
					if ok {
						mu.Lock()
						menang++
						mu.Unlock()
					}
				}()
			}
			wg.Wait()
			if menang != 1 {
				t.Fatalf("pemenang = %d, want tepat 1", menang)
			}
			// Akun lain dengan kode yang sama, dan akun yang sama dengan kode lain, tidak terpengaruh.
			if ok, _ := a.klaimKode("u-b", "123456"); !ok {
				t.Error("akun lain tidak boleh terkena klaim akun pertama")
			}
			if ok, _ := a.klaimKode("u-a", "654321"); !ok {
				t.Error("kode lain milik akun yang sama tidak boleh terkena klaim")
			}
		})
	}
}

// Baris klaim yang jendelanya sudah lewat mulai lagi dari 1: kode yang sama yang kebetulan muncul lagi jauh kemudian
// (sebelum pembersihan berjalan) diterima, bukan ditolak. Pakai ulang yang terjadi di dalam jendela memperpanjang jendela.
func TestKlaimKodeJendelaLewatMulaiLagiDariSatu(t *testing.T) {
	for nama, bagi := range map[string]bool{"penyimpan bersama": true, "memori": false} {
		t.Run(nama, func(t *testing.T) {
			jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
			var simpan *simpanPalsu
			var p PenyimpanPercobaan
			if bagi {
				simpan = baruSimpanPalsu()
				p = simpan
			}
			tt := totpDenganJam(t, p, &jam)
			if ok, _ := tt.klaimKode("u-a", "123456"); !ok {
				t.Fatal("klaim pertama harus berhasil")
			}
			jam = jam.Add(time.Minute)
			if ok, _ := tt.klaimKode("u-a", "123456"); ok {
				t.Fatal("kode yang sama di dalam jendela harus ditolak")
			}
			// Pakai ulang tadi (menit ke-1) memperpanjang jendela sampai menit ke-3; tanpa perpanjangan jendela asli
			// (menit ke-2) sudah lewat di menit ke-2,5.
			jam = jam.Add(time.Minute + 30*time.Second) // menit ke-2,5
			if ok, _ := tt.klaimKode("u-a", "123456"); ok {
				t.Fatal("jendela yang diperpanjang pakai ulang masih berlaku di menit ke-2,5")
			}
			// Pakai ulang di menit ke-2,5 memperpanjang sampai menit ke-4,5; satu detik sesudahnya jendela sudah lewat.
			jam = jam.Add(2*time.Minute + time.Second)
			if ok, err := tt.klaimKode("u-a", "123456"); err != nil || !ok {
				t.Fatalf("kode yang sama setelah jendela lewat = %v %v, want diterima", ok, err)
			}
			if bagi {
				// Penyimpan menghitung ulang dari 1 (bukan 2 atau lebih): baris tunggal, jumlah 1.
				if n := jumlahBaris(simpan, jenisKlaimKode, "u-a\x00123456"); n != 1 {
					t.Errorf("jumlah pada baris klaim setelah jendela lewat = %d, want 1", n)
				}
			}
			// Klaim tanpa pakai ulang: kedaluwarsa tepat setelah masaKlaimKode.
			jam = jam.Add(masaKlaimKode + time.Second)
			if ok, _ := tt.klaimKode("u-a", "123456"); !ok {
				t.Error("setelah masaKlaimKode tanpa pakai ulang, kode harus diterima lagi")
			}
		})
	}
}

func jumlahBaris(s *simpanPalsu, jenis, kunci string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if b := s.baris[kunciHash(jenis, kunci)]; b != nil {
		return b.n
	}
	return -1
}

// Kode benar tetapi klaim tidak dapat ditulis: login ditolak (gagal-tertutup) dengan galat yang dapat dibedakan dari kode
// salah, sesi tetap menunggu kode, dan setelah penyimpan pulih kode yang sama (belum pernah terklaim) diterima.
func TestVerifikasiTOTPKlaimGagalTertutup(t *testing.T) {
	svc, rahasia, _, jejak := siapTOTPUji(t)
	simpan := baruSimpanPalsu()
	svc.TOTP.PakaiPenyimpanPercobaan(simpan)
	oleh := audit.Sebagai("kapus")
	sess := masukKode(t, svc, "a")
	kode := kodeBaru(t, rahasia["a"], 1)

	simpan.mu.Lock()
	simpan.galatTulis = errors.New("replika hanya-baca")
	simpan.mu.Unlock()
	if err := svc.VerifikasiTOTP(sess, oleh, kode); !errors.Is(err, ErrTOTPSementara) {
		t.Fatalf("kode benar saat klaim gagal ditulis = %v, want ErrTOTPSementara", err)
	}
	if errors.Is(ErrTOTPSementara, ErrKodeTOTP) {
		t.Fatal("ErrTOTPSementara tidak boleh dikira kode salah")
	}
	if s, ada := svc.Sessions.Get(sess.ID); !ada || s.Tahap != TahapKodeTOTP {
		t.Fatal("sesi tidak boleh lolos tanpa klaim tertulis")
	}
	ada := false
	for _, j := range *jejak {
		if strings.Contains(j, "totp klaim kode gagal") {
			ada = true
		}
		if strings.Contains(j, kode) {
			t.Errorf("jejak memuat kode TOTP: %s", j)
		}
	}
	if !ada {
		t.Errorf("jejak tidak mencatat klaim gagal: %v", *jejak)
	}

	simpan.mu.Lock()
	simpan.galatTulis = nil
	simpan.mu.Unlock()
	if err := svc.VerifikasiTOTP(sess, oleh, kode); err != nil {
		t.Fatalf("kode yang sama setelah penyimpan pulih = %v, want diterima", err)
	}
}

// Kode TOTP yang sudah dipakai ditolak dan tercatat sebagai pakai ulang (bukan kode salah); kode yang dipakai pemasangan
// tidak dapat dipakai login; kode pemulihan tidak terpengaruh galat penyimpan klaim.
func TestVerifikasiTOTPPakaiUlangPemasanganDanPemulihan(t *testing.T) {
	users := NewMemUsers(User{ID: "u-k", Username: "kapus.k", Nama: "K", PasswordHash: "h:sandi-k-12345", Aktif: true, Penugasan: []Penugasan{{Peran: "kapus", FacilityID: "pkm-mantangai"}}})
	svc, _ := NewService(users, cepat{}, 30*time.Minute)
	svc.TOTP = NewTOTP(kunciUji(t), "uji")
	simpan := baruSimpanPalsu()
	svc.TOTP.PakaiPenyimpanPercobaan(simpan)
	var jejak []string
	svc.Audit = func(_ audit.Pelaku, aksi, target string) { jejak = append(jejak, aksi+"|"+target) }
	oleh := audit.Sebagai("kapus")

	sess, err := svc.Masuk(Permintaan{Username: "kapus.k", Password: sandiKlaimK, IP: "1.1.1.1"})
	if err != nil {
		t.Fatal(err)
	}
	rahasia, _, err := svc.MulaiDaftarTOTP(sess)
	if err != nil {
		t.Fatal(err)
	}
	kode, _ := totp.GenerateCode(rahasia, time.Now())
	pulih, err := svc.KonfirmasiDaftarTOTP(sess, oleh, kode)
	if err != nil {
		t.Fatal(err)
	}
	sess2 := masukKodeUntuk(t, svc, "kapus.k", sandiKlaimK)
	if err := svc.VerifikasiTOTP(sess2, oleh, kode); !errors.Is(err, ErrKodeTOTP) {
		t.Fatalf("kode yang dipakai untuk memasang dipakai lagi untuk login = %v, want ErrKodeTOTP", err)
	}
	// Konfirmasi ulang memakai klaim yang sama: kode terpakai ditolak.
	if err := svc.KonfirmasiUlang(sess2, oleh, kode, "uji"); !errors.Is(err, ErrKonfirmasi) {
		t.Errorf("konfirmasi ulang dengan kode terpakai = %v, want ErrKonfirmasi", err)
	}
	baru := kodeBaru(t, rahasia, 1)
	if err := svc.VerifikasiTOTP(sess2, oleh, baru); err != nil {
		t.Fatalf("kode baru: %v", err)
	}
	sess3 := masukKodeUntuk(t, svc, "kapus.k", sandiKlaimK)
	if err := svc.VerifikasiTOTP(sess3, oleh, baru); !errors.Is(err, ErrKodeTOTP) {
		t.Fatalf("kode baru dipakai ulang = %v, want ErrKodeTOTP", err)
	}
	ulang := 0
	for _, j := range jejak {
		if strings.Contains(j, "totp kode dipakai ulang") {
			ulang++
		}
		if strings.Contains(j, baru) || strings.Contains(j, kode) {
			t.Errorf("jejak memuat kode TOTP: %s", j)
		}
	}
	if ulang == 0 {
		t.Errorf("pakai ulang tidak tercatat sebagai 'totp kode dipakai ulang': %v", jejak)
	}

	// Penyimpan klaim rusak: kode pemulihan tetap berfungsi (atomik di penyimpan akun, bukan di klaim).
	simpan.mu.Lock()
	simpan.galatTulis = errors.New("tulis gagal")
	simpan.mu.Unlock()
	sess4 := masukKodeUntuk(t, svc, "kapus.k", sandiKlaimK)
	if err := svc.VerifikasiTOTP(sess4, oleh, pulih[0]); err != nil {
		t.Errorf("kode pemulihan saat penyimpan klaim rusak = %v, want diterima", err)
	}
}

func masukKodeUntuk(t *testing.T, svc *Service, username, sandi string) Session {
	t.Helper()
	sess, err := svc.Masuk(Permintaan{Username: username, Password: sandi, IP: "1.1.1.1"})
	if err != nil || sess.Tahap != TahapKodeTOTP {
		t.Fatalf("masuk %s: tahap %q err %v", username, sess.Tahap, err)
	}
	return sess
}

// Permintaan serentak dengan kode benar yang sama lewat VerifikasiTOTP: tepat satu sesi yang lolos.
func TestVerifikasiTOTPSerentakKodeSamaSatuLolos(t *testing.T) {
	svc, rahasia, _, _ := siapTOTPUji(t)
	svc.TOTP.PakaiPenyimpanPercobaan(baruSimpanPalsu())
	svc.Audit = func(audit.Pelaku, string, string) {} // pencatat bawaan helper tidak aman untuk goroutine
	oleh := audit.Sebagai("kapus")
	var sesi []Session
	for i := 0; i < 4; i++ { // empat sesi: tetap di bawah batas 5 kode salah per akun
		sesi = append(sesi, masukKode(t, svc, "a"))
	}
	kode := kodeBaru(t, rahasia["a"], 1)
	hasil := make([]error, len(sesi))
	var wg sync.WaitGroup
	for i := range sesi {
		wg.Add(1)
		go func() {
			defer wg.Done()
			hasil[i] = svc.VerifikasiTOTP(sesi[i], oleh, kode)
		}()
	}
	wg.Wait()
	lolos := 0
	for i, err := range hasil {
		switch {
		case err == nil:
			lolos++
		case !errors.Is(err, ErrKodeTOTP):
			t.Errorf("sesi %d: %v, want nil atau ErrKodeTOTP", i, err)
		}
	}
	if lolos != 1 {
		t.Fatalf("sesi yang lolos = %d, want tepat 1", lolos)
	}
}

// Kunci calon yang tidak pernah dikonfirmasi (sesi berakhir) dibuang saat pemasangan lain dimulai lewat masaCalonTOTP, dan
// calon yang sudah lewat umurnya tidak dapat dikonfirmasi lagi.
func TestCalonTOTPKedaluwarsaDibuang(t *testing.T) {
	users := NewMemUsers(
		User{ID: "u-c", Username: "kapus.c", Nama: "C", PasswordHash: "h:sandi-c-12345", Aktif: true, Penugasan: []Penugasan{{Peran: "kapus", FacilityID: "pkm-mantangai"}}},
		User{ID: "u-d", Username: "kapus.d", Nama: "D", PasswordHash: "h:sandi-d-12345", Aktif: true, Penugasan: []Penugasan{{Peran: "kapus", FacilityID: "pkm-mantangai"}}})
	svc, _ := NewService(users, cepat{}, 30*time.Minute)
	jam := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	svc.TOTP = totpDenganJam(t, nil, &jam)
	oleh := audit.Sebagai("kapus")

	sc, err := svc.Masuk(Permintaan{Username: "kapus.c", Password: sandiKlaimC, IP: "1.1.1.1"})
	if err != nil {
		t.Fatal(err)
	}
	rc, _, err := svc.MulaiDaftarTOTP(sc)
	if err != nil {
		t.Fatal(err)
	}
	jam = jam.Add(10 * time.Minute)
	if r2, _, _ := svc.MulaiDaftarTOTP(sc); r2 != rc {
		t.Error("memuat ulang dalam umur calon tidak boleh mengganti rahasia")
	}
	jam = jam.Add(masaCalonTOTP) // sudah lewat umur sejak dibuat (memuat ulang tidak memperpanjang)
	sd, err := svc.Masuk(Permintaan{Username: "kapus.d", Password: sandiKlaimD, IP: "1.1.1.1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.MulaiDaftarTOTP(sd); err != nil {
		t.Fatal(err)
	}
	svc.TOTP.mu.Lock()
	_, masihC := svc.TOTP.calon[sc.ID]
	n := len(svc.TOTP.calon)
	svc.TOTP.mu.Unlock()
	if masihC || n != 1 {
		t.Errorf("calon kedaluwarsa tidak dibuang: masih ada %v, jumlah %d", masihC, n)
	}
	kode, _ := totp.GenerateCode(rc, time.Now())
	if _, err := svc.KonfirmasiDaftarTOTP(sc, oleh, kode); !errors.Is(err, ErrKodeTOTP) {
		t.Errorf("konfirmasi calon kedaluwarsa = %v, want ErrKodeTOTP", err)
	}
	// Setelah kedaluwarsa, memuat halaman pemasangan membuat rahasia baru.
	if r3, _, err := svc.MulaiDaftarTOTP(sc); err != nil || r3 == rc {
		t.Errorf("rahasia baru setelah kedaluwarsa: %v sama=%v", err, r3 == rc)
	}
}
