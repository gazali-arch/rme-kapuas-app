package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgresAlurMasuk menjalankan server dengan PostgreSQL sungguhan (DATABASE_URL_UJI, CI job migrasi):
// akun contoh disalin ke tabel users, masuk dibaca dari database, dan jejak tersimpan di audit_logs.
func TestPostgresAlurMasuk(t *testing.T) {
	url := os.Getenv("DATABASE_URL_UJI")
	if url == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := db.Buka(ctx, url)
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

	cfg := config.Load()
	cfg.Env, cfg.Version, cfg.DemoPassword = "staging", "uji", "demo"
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
	if nPasien != 10 || nKunjungan != 4 {
		t.Errorf("data contoh di database: %d pasien, %d kunjungan; want 10 dan 4 (tanpa ganda walau server mulai 3 kali)", nPasien, nKunjungan)
	}

	var nAkun, nPeranKapus int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM users WHERE status = 'active'),
		(SELECT count(*) FROM user_roles r JOIN users u ON u.id = r.user_id WHERE u.username = 'kapus1' AND r.revoked_at IS NULL)`).Scan(&nAkun, &nPeranKapus); err != nil {
		t.Fatal(err)
	}
	if nAkun != 6 || nPeranKapus != 2*26 {
		t.Errorf("akun aktif %d (want 6), penugasan kapus1 %d (want 52)", nAkun, nPeranKapus)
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
	if code, _, _ := masuk(t, srv, "kapus1").get(t, "/rme/admin/jadwal", nil); code != http.StatusOK {
		t.Errorf("kapus1 (peran pertama kapus) membuka Administrasi = %d", code)
	}
}
