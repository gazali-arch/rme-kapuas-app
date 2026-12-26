package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
	"github.com/pquerna/otp/totp"
)

// TestPostgresAlurMasuk menjalankan server dengan PostgreSQL sungguhan (DATABASE_URL_UJI, CI job migrasi):
// akun contoh disalin ke tabel users, masuk dibaca dari database, dan jejak tersimpan di audit_logs.
func TestPostgresAlurMasuk(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL_UJI")
	if dsn == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := db.Buka(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Migrasi turun menolak menghapus Puskesmas yang masih punya penugasan; hapus penugasan dan akun contoh dulu.
		if _, err := pool.Exec(context.Background(), `DELETE FROM user_roles; DELETE FROM users`); err != nil {
			t.Errorf("hapus akun uji: %v", err)
		}
		if err := db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})

	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env, cfg.Version, cfg.DemoPassword = "staging", "uji", "demo"
	cfg.TampilSandiDemo = true
	for i := 0; i < 2; i++ { // dua kali: salin akun contoh harus aman diulang
		if _, err := newHandler(cfg, hasherUji{}, pool); err != nil {
			t.Fatalf("newHandler ke-%d: %v", i+1, err)
		}
	}
	h, err := newHandler(cfg, hasherUji{}, pool)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	var nPasien, nKunjungan int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM patients),
		(SELECT count(*) FROM encounters WHERE visited_at >= now() - interval '1 day')`).Scan(&nPasien, &nKunjungan); err != nil {
		t.Fatal(err)
	}
	if nPasien != 11 || nKunjungan != 4 {
		t.Errorf("data contoh di database: %d pasien, %d kunjungan; want 11 dan 4 (tanpa ganda walau server mulai 3 kali)", nPasien, nKunjungan)
	}

	var nAkun, nPeranKapus, nPeranPustu, nPeranKader int
	var desaPustu, posKader string
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM users WHERE status = 'active'),
		(SELECT count(*) FROM user_roles r JOIN users u ON u.id = r.user_id WHERE u.username = 'kapus1' AND r.revoked_at IS NULL),
		(SELECT count(*) FROM user_roles r JOIN users u ON u.id = r.user_id WHERE u.username = 'pustu1' AND r.revoked_at IS NULL),
		(SELECT coalesce(max(r.desa_kode), '') FROM user_roles r JOIN users u ON u.id = r.user_id WHERE u.username = 'pustu1' AND r.facility_id = 'pkm-mantangai'),
		(SELECT count(*) FROM user_roles r JOIN users u ON u.id = r.user_id WHERE u.username = 'kader1' AND r.revoked_at IS NULL),
		(SELECT coalesce(max(r.posyandu_id), '') FROM user_roles r JOIN users u ON u.id = r.user_id WHERE u.username = 'kader1' AND r.facility_id = 'pkm-mantangai')`).Scan(&nAkun, &nPeranKapus, &nPeranPustu, &desaPustu, &nPeranKader, &posKader); err != nil {
		t.Fatal(err)
	}
	if nAkun != 16 || nPeranKapus != 2*26 {
		t.Errorf("akun aktif %d (want 16: termasuk apoteker1, lab1, dinkes0 (tanpa bidang), dinkes1, dinkes2, admindinkes1, pustu1, kader1, gfk1, labkesda1), penugasan kapus1 %d (want 52)", nAkun, nPeranKapus)
	}
	// Kader contoh ditugaskan di satu Posyandu (Posyandu Anggrek, Desa Pulau Kaladan).
	if nPeranKader != 1 || posKader != "pos-6203092005-01" {
		t.Errorf("penugasan kader1 = %d, Posyandu %q; want 1 di pos-6203092005-01", nPeranKader, posKader)
	}
	// e-Posyandu: catatan dan hasil kunjungan rumah tersimpan di database dan dimuat ulang saat server mulai lagi.
	kk := masuk(t, srv, "kader1")
	_, page, _ := kk.get(t, "/rme/posyandu/catat/BALITA/P-0011", nil)
	mc := reMutasiForm.FindStringSubmatch(page)
	if mc == nil {
		t.Fatal("formulir catat e-Posyandu tanpa client_mutation_id")
	}
	formPos := url.Values{"client_mutation_id": {mc[1]}, "bb": {"8,0"}, "tb": {"78"}, "cara_ukur": {"Berdiri"}}
	for i := 0; i < 2; i++ {
		if code, _ := kk.post(t, "/rme/posyandu/catat/BALITA/P-0011", formPos, nil); code != http.StatusSeeOther {
			t.Fatalf("simpan catatan Posyandu ke-%d = %d", i+1, code)
		}
	}
	_, page, _ = kk.get(t, "/rme/posyandu/kunjungan", nil)
	mk := reMutasiForm.FindStringSubmatch(page)
	if mk == nil {
		t.Fatal("daftar kunjungan rumah kosong setelah catatan perlu dirujuk")
	}
	if code, _ := kk.post(t, "/rme/posyandu/kunjungan/P-0011", url.Values{"client_mutation_id": {mk[1]}, "kode": {"KR-RUJUK"}, "hasil": {"TIDAK_DITEMUI"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan kunjungan rumah = %d", code)
	}
	var nCatPos, nKR int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM posyandu_catatan WHERE visited_at >= now() - interval '1 day'),
		(SELECT count(*) FROM posyandu_kunjungan_rumah WHERE visited_at >= now() - interval '1 day')`).Scan(&nCatPos, &nKR); err != nil {
		t.Fatal(err)
	}
	if nCatPos != 1 || nKR != 1 {
		t.Errorf("e-Posyandu di database: %d catatan, %d kunjungan rumah; want 1 dan 1 (tanpa ganda)", nCatPos, nKR)
	}
	h2, err := newHandler(cfg, hasherUji{}, pool)
	if err != nil {
		t.Fatal(err)
	}
	srv2 := httptest.NewServer(h2)
	defer srv2.Close()
	if _, page, _ = masuk(t, srv2, "kader1").get(t, "/rme/posyandu/kunjungan", nil); !strings.Contains(page, "Aisyah Balita Dummy") || !strings.Contains(page, "Tidak ditemui di rumah") {
		t.Error("setelah server mulai ulang, daftar kunjungan rumah harus dimuat dari database")
	}
	// Nakes Pustu contoh hanya ditugaskan di satu Puskesmas dan satu desa, tanpa ganda walau server mulai 3 kali.
	if nPeranPustu != 1 || desaPustu != "62.03.09.2005" {
		t.Errorf("penugasan pustu1 = %d, desa %q; want 1 di Pulau Kaladan", nPeranPustu, desaPustu)
	}

	k := tamu(t, srv)
	if code, _, _ := k.masukCoba(t, "nonaktif1", "demo"); code != http.StatusUnauthorized {
		t.Errorf("akun nonaktif di database: %d, want 401", code)
	}
	if code, _, _ := k.masukCoba(t, "Admin1", "salah"); code != http.StatusUnauthorized {
		t.Errorf("sandi salah: %d, want 401", code)
	}
	ka := masuk(t, srv, "admin1")
	_, body, _ := ka.get(t, "/rme/admin/jejak", nil)
	if !strings.Contains(body, "FAILED_LOGIN") || !strings.Contains(body, "admin_puskesmas") {
		t.Error("jejak dari database tidak tampil di Administrasi")
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action = 'LOGIN' AND target = 'admin1' AND active_role = 'admin_puskesmas'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("baris LOGIN admin1 di audit_logs = %d, want 1", n)
	}
	kl := masuk(t, srv, "loket1")
	// Server ketiga memuat kunjungan dari database (bukan data contoh di memori).
	for _, path := range []string{"/rme/loket/antrean", "/rme/loket/kasir/V-0002", "/rme/loket/pasien/P-0001"} {
		if code, body, _ := kl.get(t, path, nil); code != http.StatusOK || strings.Contains(body, "Terjadi gangguan") {
			t.Errorf("GET %s dari database = %d", path, code)
		}
	}
	// Akun asli dibuat Tim IT (perintah akun): hanya boleh masuk ke Puskesmas penugasannya.
	if err := auth.BuatAkun(ctx, pool, hasherUji{}, "perawat.palingkau", "Perawat Palingkau Contoh", "sandi-uji-panjang", "perawat", "pkm-palingkau"); err != nil {
		t.Fatal(err)
	}
	if err := auth.BuatAkun(ctx, pool, hasherUji{}, "perawat.palingkau", "Ganda", "sandi-uji-panjang", "perawat", "pkm-palingkau"); err == nil {
		t.Error("nama pengguna ganda harus ditolak")
	}
	if err := auth.BuatAkun(ctx, pool, hasherUji{}, "x.peran.salah", "Uji", "sandi-uji-panjang", "bukan_peran", "pkm-palingkau"); err == nil {
		t.Error("kode peran yang tidak ada di katalog harus ditolak")
	}
	kp := tamu(t, srv)
	code, j, _ := kp.do(t, kp.tahan, http.MethodPost, "/login/rme", url.Values{"username": {"perawat.palingkau"}, "password": {"sandi-uji-panjang"}, "unit": {"Puskesmas Mantangai"}}, nil)
	// Pilihan Puskesmas di luar penugasan diabaikan tanpa jawaban berbeda (tidak membocorkan kata sandi benar).
	if code != http.StatusOK {
		t.Errorf("masuk dengan pilihan Puskesmas lain = %d (%s), want 200", code, j)
	}
	if _, hlm, _ := kp.get(t, "/rme/pengaturan/preferensi", nil); !strings.Contains(hlm, `<span class="brand-title">Puskesmas Palingkau</span>`) {
		t.Error("akun harus bekerja di Puskesmas penugasannya (Palingkau), bukan pilihan di layar masuk")
	}
	kp = tamu(t, srv)
	code, body, _ = kp.do(t, kp.tahan, http.MethodPost, "/login/rme", url.Values{"username": {"perawat.palingkau"}, "password": {"sandi-uji-panjang"}, "unit": {"Puskesmas Palingkau"}}, nil)
	if code != http.StatusOK || !strings.Contains(body, `"next":"/rme/sandi"`) {
		t.Fatalf("masuk ke Puskesmas sendiri = %d %s (akun baru wajib ganti sandi)", code, body)
	}
	// Sebelum mengganti kata sandi sementara, halaman lain dialihkan ke halaman ganti sandi.
	if code, _, h := kp.getTahan(t, "/rme/poli"); code != http.StatusSeeOther || h.Get("Location") != "/rme/sandi" {
		t.Errorf("sandi sementara: /rme/poli = %d ke %q, want 303 ke /rme/sandi", code, h.Get("Location"))
	}
	if code, _ := kp.post(t, "/rme/sandi", url.Values{"lama": {"sandi-uji-panjang"}, "baru": {"sungai kapuas pagi"}, "ulangi": {"sungai kapuas pagi"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("ganti sandi = %d", code)
	}
	if code, _, _ := kp.get(t, "/rme/poli", nil); code != http.StatusOK {
		t.Errorf("setelah ganti sandi /rme/poli = %d", code)
	}
	if code, _, _ := kp.get(t, "/rme/unit?u=pkm-mantangai&ke=/rme/poli", nil); code != http.StatusForbidden {
		t.Errorf("ganti ke Puskesmas lain = %d, want 403", code)
	}
	if err := auth.GantiSandi(ctx, pool, hasherUji{}, "perawat.palingkau", "sandi-baru-panjang"); err != nil {
		t.Fatal(err)
	}
	if err := auth.Nonaktifkan(ctx, pool, "perawat.palingkau"); err != nil {
		t.Fatal(err)
	}
	kn := tamu(t, srv)
	if code, _, _ := kn.do(t, kn.tahan, http.MethodPost, "/login/rme", url.Values{"username": {"perawat.palingkau"}, "password": {"sandi-baru-panjang"}, "unit": {"Puskesmas Palingkau"}}, nil); code != http.StatusUnauthorized {
		t.Errorf("akun nonaktif masuk = %d, want 401", code)
	}
	if err := auth.Nonaktifkan(ctx, pool, "sistem.it"); err == nil {
		t.Error("akun sistem tidak boleh diubah lewat perintah akun")
	}

	if code, _, _ := masuk(t, srv, "kapus1").get(t, "/rme/admin/jadwal", nil); code != http.StatusOK {
		t.Errorf("kapus1 (peran pertama kapus) membuka Administrasi = %d", code)
	}
}

// TestPostgresTOTPKapus: akun Kapus baru wajib memasang TOTP, menyimpan kode pemulihan, lalu mengganti sandi sementara.
func TestPostgresTOTPKapus(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL_UJI")
	if dsn == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := db.Buka(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM totp_kode_pasang; DELETE FROM user_recovery_codes; DELETE FROM user_roles; DELETE FROM users`); err != nil {
			t.Errorf("hapus akun uji: %v", err)
		}
		if err := db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env, cfg.Version, cfg.DemoPassword = "production", "uji", ""
	cfg.TOTPMode, cfg.TOTPKey = "wajib", "dWppdWppdWppdWppdWppdWppdWppdWppdWppdWppdWo="
	h, err := newHandler(cfg, hasherUji{}, pool)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	if err := auth.BuatAkun(ctx, pool, hasherUji{}, "kapus.mantangai", "Kapus Contoh", "sementara-uji-1", "kapus", "pkm-mantangai"); err != nil {
		t.Fatal(err)
	}
	k := tamu(t, srv)
	_, body, _ := k.do(t, k.tahan, http.MethodPost, "/login/rme", url.Values{"username": {"kapus.mantangai"}, "password": {"sementara-uji-1"}, "unit": {"Puskesmas Mantangai"}}, nil)
	if !strings.Contains(body, `"next":"/rme/totp"`) {
		t.Fatalf("Kapus harus diarahkan ke TOTP: %s", body)
	}
	if code, _, hd := k.getTahan(t, "/rme/admin/jadwal"); code != http.StatusSeeOther || hd.Get("Location") != "/rme/totp" {
		t.Errorf("sebelum TOTP, Administrasi = %d ke %q", code, hd.Get("Location"))
	}
	// Pemasangan pertama butuh kode pasang dari Tim IT: tanpa itu tidak ada rahasia dan QR.
	_, page, _ := k.get(t, "/rme/totp", nil)
	if strings.Contains(page, "data:image/png") || strings.Contains(page, "Kode rahasia") || !strings.Contains(page, "Masukkan kode pemasangan") {
		t.Fatalf("sebelum kode pasang, halaman TOTP tidak boleh menampilkan QR atau rahasia")
	}
	kunciTOTP, err := auth.KunciDariBase64(cfg.TOTPKey)
	if err != nil {
		t.Fatal(err)
	}
	kodePasang, _, err := auth.TerbitkanKodePasang(ctx, pool, hasherUji{}, kunciTOTP, "kapus.mantangai", "tim-it", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := k.post(t, "/rme/totp", url.Values{"kode": {"00000000"}}, nil); code != http.StatusBadRequest {
		t.Errorf("kode pasang salah = %d, want 400", code)
	}
	if code, _ := k.post(t, "/rme/totp", url.Values{"kode": {kodePasang}}, nil); code != http.StatusOK && code != http.StatusSeeOther {
		t.Fatalf("kode pasang benar = %d", code)
	}
	_, page, _ = k.get(t, "/rme/totp", nil)
	m := regexp.MustCompile(`Kode rahasia: <code class="mono">([A-Z2-7]+)</code>`).FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("halaman pasang TOTP tanpa kode rahasia")
	}
	if !strings.Contains(page, `src="data:image/png;base64,`) {
		t.Error("halaman pasang TOTP harus menampilkan kode QR")
	}
	kode, err := totp.GenerateCode(m[1], time.Now())
	if err != nil {
		t.Fatal(err)
	}
	code, page := k.post(t, "/rme/totp", url.Values{"kode": {kode}}, nil)
	if code != http.StatusOK || strings.Count(page, "<li>") < 8 {
		t.Fatalf("konfirmasi TOTP = %d, kode pemulihan tidak tampil", code)
	}
	var terenkripsi bool
	if err := pool.QueryRow(ctx, `SELECT totp_secret IS NOT NULL AND position($1::bytea in totp_secret) = 0 FROM users WHERE username = 'kapus.mantangai'`, []byte(m[1])).Scan(&terenkripsi); err != nil || !terenkripsi {
		t.Errorf("rahasia TOTP harus tersimpan terenkripsi (err %v)", err)
	}
	// Setelah TOTP, sandi sementara wajib diganti.
	if code, _, hd := k.getTahan(t, "/rme/admin/jadwal"); code != http.StatusSeeOther || hd.Get("Location") != "/rme/sandi" {
		t.Errorf("setelah TOTP, sandi sementara: %d ke %q", code, hd.Get("Location"))
	}
}
