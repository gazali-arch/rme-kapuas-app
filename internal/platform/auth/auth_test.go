package auth

import (
	"strings"

	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestArgon2idHashDanVerify(t *testing.T) {
	var h Argon2id
	enc, err := h.Hash("kata-sandi-uji")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(enc, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Errorf("format hash tidak sesuai PHC: %s", enc)
	}
	if strings.Contains(enc, "kata-sandi-uji") {
		t.Error("hash memuat kata sandi asli")
	}
	if ok, err := h.Verify("kata-sandi-uji", enc); err != nil || !ok {
		t.Errorf("kata sandi benar ditolak: %v %v", ok, err)
	}
	if ok, err := h.Verify("salah", enc); err != nil || ok {
		t.Errorf("kata sandi salah diterima: %v %v", ok, err)
	}
	enc2, _ := h.Hash("kata-sandi-uji")
	if enc == enc2 {
		t.Error("garam harus acak: dua hash kata sandi sama tidak boleh identik")
	}
}

func TestArgon2idMenolakHashRusakDanBerbahaya(t *testing.T) {
	var h Argon2id
	for _, enc := range []string{
		"", "plain", "$bcrypt$v=19$m=65536,t=3,p=2$AAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAA",
		"$argon2id$v=19$m=4294967295,t=3,p=2$AAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", // memori sangat besar
		"$argon2id$v=19$m=65536,t=99,p=2$AAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"$argon2id$v=19$m=65536,t=3,p=2$%%%$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"$argon2id$v=18$m=65536,t=3,p=2$AAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
	} {
		if ok, err := h.Verify("x", enc); ok || err == nil {
			t.Errorf("hash %q seharusnya ditolak dengan galat (ok=%v err=%v)", enc, ok, err)
		}
	}
}

func TestBolehMemisahkanPeran(t *testing.T) {
	tests := []struct {
		peran string
		izin  Izin
		want  bool
	}{
		{"loket_kasir", IzinLoket, true},
		{"loket_kasir", IzinKasir, true},
		{"loket_kasir", IzinPeriksa, false}, // dilarang melihat SOAP
		{"loket_kasir", IzinAntreanPoli, false},
		{"dokter", IzinPeriksa, true},
		{"dokter", IzinKasir, false},
		{"dokter", IzinLoket, false},
		{"perawat", IzinPeriksa, true},
		{"bidan", IzinPeriksa, true},
		{"kapus", IzinAdmin, true},
		{"kapus", IzinPeriksa, false},
		{"admin_puskesmas", IzinAdmin, true},
		{"admin_puskesmas", IzinPeriksa, false},
		{"admin_puskesmas", IzinKasir, false},
		{"nakes_pustu", IzinPustu, true},
		{"nakes_pustu", IzinPeriksa, true},
		{"nakes_pustu", IzinIGD, false},         // UGD/Ranap/PONED hanya di gedung Puskesmas
		{"nakes_pustu", IzinAntreanPoli, false}, // tidak membuka antrean poli Puskesmas
		{"nakes_pustu", IzinLoket, false},
		{"dokter", IzinIGD, true},
		{"loket_kasir", IzinPustu, false},
		{"kader_posyandu", IzinPosyandu, true},
		{"kader_posyandu", IzinPeriksa, false},   // dilarang melihat isi pemeriksaan dan riwayat obat
		{"kader_posyandu", IzinIdentitas, false}, // tidak membuka detail pasien Loket
		{"kader_posyandu", IzinLaporan, false},
		{"dokter", IzinPosyandu, false},
		// A-Dinkes (/dinkes): hanya dinkes_bidang. Peran Puskesmas dan superadmin_it tidak (AGENTS 3.2).
		{"dinkes_bidang", IzinDinkes, true},
		{"dinkes_bidang", IzinLaporanKab, true},
		{"dinkes_bidang", IzinPeriksa, false},
		{"kapus", IzinDinkes, false},
		{"admin_puskesmas", IzinDinkes, false},
		{"dokter", IzinDinkes, false},
		{"superadmin_it", IzinDinkes, false},
		// GFK: Zero Patient Data. Hanya izin gfk dan pengaturan pribadi.
		{"lab_analyst", IzinLabkesda, true}, // izin saja; petugas wajib bertugas di Labkesda (dicek di handler)
		{"dokter", IzinLabkesda, false},
		{"kapus", IzinLabkesda, false},
		{"gfk", IzinLabkesda, false},
		{"dinkes_bidang", IzinLabkesda, false},
		{"gfk", IzinGFK, true},
		{"gfk", IzinGFKRekap, true},
		{"dinkes_bidang", IzinGFKRekap, true},
		{"gfk", IzinIdentitas, false},
		{"gfk", IzinPeriksa, false},
		{"gfk", IzinApotek, false},
		{"gfk", IzinLaporan, false},
		{"gfk", IzinDinkes, false},
		{"apoteker_unit", IzinGFK, false},
		{"apoteker_unit", IzinGFKRekap, false},
		{"dinkes_bidang", IzinGFK, false},
		{"kapus", IzinGFK, false},
		{"kapus", IzinGFKRekap, false},
		{"admin_puskesmas", IzinGFKRekap, false},
		{"dokter", IzinGFKRekap, false},
		{"peran_palsu", IzinDinkes, false},
		{"peran_palsu", IzinGFKRekap, false},
		{"peran_palsu", IzinPengaturan, false},
		{"", IzinPengaturan, false},
	}
	for _, tc := range tests {
		if got := Boleh(tc.peran, tc.izin); got != tc.want {
			t.Errorf("Boleh(%q, %q) = %v, want %v", tc.peran, tc.izin, got, tc.want)
		}
	}
	for peran := range matriks {
		if !Boleh(peran, IzinPengaturan) {
			t.Errorf("peran %s harus punya izin pengaturan pribadi", peran)
		}
		if Landing(peran) == "" {
			t.Errorf("peran %s tanpa halaman awal", peran)
		}
	}
}

func TestLandingDanTujuanAmanDinkes(t *testing.T) {
	if got := Landing("dinkes_bidang"); got != "/dinkes" {
		t.Errorf("Landing(dinkes_bidang) = %q, want /dinkes", got)
	}
	if got := Landing("gfk"); got != "/gfk" {
		t.Errorf("Landing(gfk) = %q, want /gfk", got)
	}
	for path, want := range map[string]string{"/dinkes/x": "/login/dinkes", "/gfk": "/login/gfk", "/gfk/sbbk": "/login/gfk", "/gfkx": "/login/rme", "/rme/poli": "/login/rme"} {
		if got := MasukRuang(path); got != want {
			t.Errorf("MasukRuang(%q) = %q, want %q", path, got, want)
		}
	}
	tests := []struct{ ke, want string }{
		{"/dinkes", "/dinkes"},
		{"/gfk", "/gfk"},
		{"/gfk/sbbk/cetak?nomor=SBBK%2FGFK%2F2026%2F0001", "/gfk/sbbk/cetak?nomor=SBBK%2FGFK%2F2026%2F0001"},
		{"/gfkx", "/awal"},
		{"/dinkes/tutup-buku?bulan=2027-01", "/dinkes/tutup-buku?bulan=2027-01"},
		{"/rme/poli", "/rme/poli"},
		{"/dinkesx", "/awal"},         // bukan jalur A-Dinkes
		{"//dinkes/x", "/awal"},       // protokol-relatif
		{"/dinkes/../login", "/awal"}, // naik direktori
		{"/dinkes/\\evil", "/awal"},   // garis miring terbalik
		{"https://evil.test/dinkes", "/awal"},
	}
	for _, tc := range tests {
		if got := TujuanAman(tc.ke, "/awal"); got != tc.want {
			t.Errorf("TujuanAman(%q) = %q, want %q", tc.ke, got, tc.want)
		}
	}
}

func TestSesiBatasDiamDanPeranAktif(t *testing.T) {
	now := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	s := NewSessions(30 * time.Minute)
	s.now = func() time.Time { return now }
	u := User{Username: "kapus1", Nama: "Kapus", Penugasan: []Penugasan{{Peran: "kapus"}, {Peran: "dokter"}}}
	sess, err := s.Create(u)
	if err != nil {
		t.Fatal(err)
	}
	if len(sess.ID) < 40 {
		t.Errorf("ID sesi terlalu pendek: %d", len(sess.ID))
	}
	if sess.Aktif.Peran != "kapus" {
		t.Errorf("peran aktif awal = %s", sess.Aktif.Peran)
	}
	if err := s.SetPeran(sess.ID, "loket_kasir"); err != ErrPeranTidakDimiliki {
		t.Errorf("peran tak ditugaskan: err = %v", err)
	}
	if err := s.SetPeran(sess.ID, "dokter"); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.Get(sess.ID); g.Aktif.Peran != "dokter" {
		t.Errorf("peran aktif = %s, want dokter", g.Aktif.Peran)
	}
	// Aktivitas memperpanjang sesi; diam melewati batas menghapusnya.
	now = now.Add(29 * time.Minute)
	if _, ok := s.Get(sess.ID); !ok {
		t.Fatal("sesi harus masih hidup pada menit ke-29")
	}
	now = now.Add(29 * time.Minute)
	if _, ok := s.Get(sess.ID); !ok {
		t.Fatal("aktivitas harus memperpanjang sesi")
	}
	now = now.Add(31 * time.Minute)
	if _, ok := s.Get(sess.ID); ok {
		t.Fatal("sesi harus berakhir setelah 30 menit tanpa aktivitas")
	}
	if s.Jumlah() != 0 {
		t.Errorf("sesi kedaluwarsa harus terhapus, tersisa %d", s.Jumlah())
	}
	if _, ok := s.Get(""); ok {
		t.Error("ID kosong tidak boleh valid")
	}
	if _, err := s.Create(User{Username: "x"}); err == nil {
		t.Error("pengguna tanpa peran tidak boleh mendapat sesi")
	}
}

func TestLimiter(t *testing.T) {
	now := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	l := NewLimiter(5, 15*time.Minute)
	l.now = func() time.Time { return now }
	for i := 0; i < 4; i++ {
		l.Gagal("k")
	}
	if l.Terblokir("k") {
		t.Error("belum boleh diblokir setelah 4 gagal")
	}
	l.Gagal("k")
	if !l.Terblokir("k") {
		t.Error("harus diblokir setelah 5 gagal")
	}
	if l.Terblokir("lain") {
		t.Error("kunci lain tidak ikut diblokir")
	}
	now = now.Add(16 * time.Minute)
	if l.Terblokir("k") {
		t.Error("blokir harus berakhir setelah 15 menit")
	}
	l.Gagal("k")
	l.Reset("k")
	if l.Gagal("k") != 1 {
		t.Error("Reset harus menghapus hitungan")
	}
}

func TestMasukPesanNetralDanAudit(t *testing.T) {
	var jejak []string
	users, err := DemoUsers(cepat{}, "rahasia")
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(users, cepat{}, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	svc.Audit = func(oleh audit.Pelaku, aksi, target string) { jejak = append(jejak, oleh.Peran+"|"+aksi+"|"+target) }
	for _, c := range [][2]string{{"dokter1", "salah"}, {"tidak-ada", "rahasia"}, {"nonaktif1", "rahasia"}} {
		if _, err := svc.Masuk(Permintaan{Username: c[0], Password: c[1], IP: "1.2.3.4"}); err != ErrKredensial {
			t.Errorf("Masuk(%s) err = %v, want ErrKredensial", c[0], err)
		}
	}
	sess, err := svc.Masuk(Permintaan{Username: " Dokter1 ", Password: "rahasia", IP: "1.2.3.4"})
	if err != nil || sess.Aktif.Peran != "dokter" {
		t.Fatalf("masuk benar gagal: %+v %v", sess, err)
	}
	joined := strings.Join(jejak, "\n")
	for _, want := range []string{"-|FAILED_LOGIN|dokter1", "dokter|LOGIN|dokter1"} {
		if !strings.Contains(joined, want) {
			t.Errorf("audit tanpa %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "rahasia") || strings.Contains(joined, "salah") {
		t.Error("kata sandi tidak boleh masuk jejak audit")
	}
}

// cepat adalah Hasher uji tanpa biaya komputasi.
type cepat struct{}

func (cepat) Hash(p string) (string, error)    { return "h:" + p, nil }
func (cepat) Verify(p, e string) (bool, error) { return e == "h:"+p, nil }

// Masuk dengan NIP atau email menunjuk akun yang sama; penghitung gagal masuk dihitung per akun, sehingga berganti
// identitas tidak menambah jatah percobaan.
func TestMasukDenganNIPAtauEmail(t *testing.T) {
	users := NewMemUsers(User{ID: "u1", Username: "siti.uji", Nama: "Siti", NIP: "199001012020122001", Email: "siti@contoh.go.id",
		PasswordHash: "h:sandi-siti-123", Aktif: true, Penugasan: []Penugasan{{Peran: "perawat"}}})
	svc, err := NewService(users, cepat{}, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"siti.uji", "199001012020122001", "SITI@contoh.go.id"} {
		if s, err := svc.Masuk(Permintaan{Username: id, Password: "sandi-siti-123", IP: "9.9.9.9"}); err != nil || s.Username != "siti.uji" {
			t.Errorf("masuk dengan %q: %+v %v", id, s, err)
		}
	}
	if _, ok, _ := users.Cari("199001012020122002"); ok {
		t.Error("NIP lain tidak boleh cocok")
	}
	for _, id := range []string{"siti.uji", "199001012020122001", "siti@contoh.go.id"} {
		if _, err := svc.Masuk(Permintaan{Username: id, Password: "salah", IP: "8.8.8.8"}); err != ErrKredensial {
			t.Fatalf("gagal masuk %s: %v", id, err)
		}
	}
	if !svc.PerluCaptcha("8.8.8.8", "siti.uji") || !svc.PerluCaptcha("8.8.8.8", "199001012020122001") {
		t.Error("tiga kali gagal lewat identitas berbeda harus memicu Captcha untuk akun yang sama")
	}
}

// TestIzinLaporanOrang: daftar laporan per orang hanya untuk peran Puskesmas yang berwenang; Dinkes tetap agregat
// (IzinLaporan dan IzinLaporanKab) tanpa izin ini (keputusan Zali, butir 24).
func TestIzinLaporanOrang(t *testing.T) {
	ya := []string{"kapus", "admin_puskesmas", "pj_klaster"}
	tidak := []string{"dinkes_bidang", "dokter", "perawat", "loket_kasir", "apoteker_unit", "lab_analyst", "gfk", "kader_posyandu"}
	for _, p := range ya {
		if !Boleh(p, IzinLaporanOrang) {
			t.Errorf("%s harus memegang %s", p, IzinLaporanOrang)
		}
	}
	for _, p := range tidak {
		if Boleh(p, IzinLaporanOrang) {
			t.Errorf("%s tidak boleh memegang %s", p, IzinLaporanOrang)
		}
	}
	if !Boleh("dinkes_bidang", IzinLaporan) || !Boleh("dinkes_bidang", IzinLaporanKab) {
		t.Error("dinkes_bidang harus tetap memegang IzinLaporan dan IzinLaporanKab (agregat)")
	}
	for _, p := range []string{"loket", "dokter", "perawat", "apoteker", "lab", "gfk", "kader"} {
		if Boleh(p, IzinLaporanOrang) {
			t.Errorf("%s tidak boleh memegang %s", p, IzinLaporanOrang)
		}
	}
}
