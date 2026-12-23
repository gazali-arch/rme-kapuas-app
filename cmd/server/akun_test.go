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
)

// TestPostgresKelolaAkunOlehAdmin: Admin Puskesmas Mantangai membuat dan mengelola akun petugas lewat layar.
func TestPostgresKelolaAkunOlehAdmin(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL_UJI")
	if dsn == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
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
		if _, err := pool.Exec(context.Background(), `DELETE FROM user_recovery_codes; DELETE FROM user_roles; DELETE FROM users`); err != nil {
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
	h, err := newHandler(cfg, hasherUji{}, pool)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	admin := masuk(t, srv, "admin1") // bertugas di Mantangai
	aksi := func(nama string, form url.Values) (int, string) {
		t.Helper()
		return admin.post(t, "/rme/admin/akun/"+nama, form, nil)
	}
	code, page := aksi("buat", url.Values{"username": {"Siti.Mantangai"}, "nama": {"Siti Contoh, A.Md.Kep"}, "peran": {"perawat"}})
	sandi := regexp.MustCompile(`<p class="mono kode-besar">([A-Za-z0-9]{12})</p>`).FindStringSubmatch(page)
	if code != http.StatusOK || sandi == nil {
		t.Fatalf("buat akun = %d, kata sandi sementara tidak tampil", code)
	}
	if code, _ := aksi("buat", url.Values{"username": {"siti.mantangai"}, "nama": {"Ganda"}, "peran": {"perawat"}}); code != http.StatusUnprocessableEntity {
		t.Errorf("nama pengguna ganda = %d, want 422", code)
	}
	for _, peran := range []string{"kapus", "admin_puskesmas", "superadmin_it", "gfk"} {
		if code, _ := aksi("tugaskan", url.Values{"username": {"siti.mantangai"}, "peran": {peran}}); code != http.StatusUnprocessableEntity {
			t.Errorf("Admin menugaskan %s = %d, want ditolak", peran, code)
		}
	}
	if code, _ := aksi("tugaskan", url.Values{"username": {"admin1"}, "peran": {"dokter"}}); code != http.StatusUnprocessableEntity {
		t.Errorf("menugaskan peran ke diri sendiri = %d, want ditolak", code)
	}
	if code, _ := aksi("tugaskan", url.Values{"username": {"siti.mantangai"}, "peran": {"bidan"}}); code != http.StatusOK {
		t.Errorf("tambah peran bidan = %d", code)
	}
	var oleh string
	if err := pool.QueryRow(ctx, `SELECT a.username FROM user_roles r JOIN users u ON u.id = r.user_id JOIN users a ON a.id = r.assigned_by
		WHERE u.username = 'siti.mantangai' AND r.role_kode = 'bidan'`).Scan(&oleh); err != nil || oleh != "admin1" {
		t.Errorf("pemberi peran = %q (%v), want admin1", oleh, err)
	}
	// Petugas baru bisa masuk dan wajib mengganti sandi sementara.
	kp := tamu(t, srv)
	_, body, _ := kp.do(t, kp.tahan, http.MethodPost, "/login/rme", url.Values{"username": {"siti.mantangai"}, "password": {sandi[1]}, "unit": {"Puskesmas Mantangai"}}, nil)
	if !strings.Contains(body, `"next":"/rme/sandi"`) {
		t.Errorf("akun baru masuk: %s", body)
	}
	// NIP dan email sebagai identitas masuk tambahan.
	if code, page := aksi("identitas", url.Values{"username": {"siti.mantangai"}, "nip": {"199001012020122001"}, "email": {"Siti@Contoh.go.id"}}); code != http.StatusOK {
		t.Fatalf("simpan NIP/email = %d: %s", code, page)
	}
	for _, id := range []string{"199001012020122001", "siti@contoh.go.id", "SITI@CONTOH.GO.ID"} {
		kp := tamu(t, srv)
		_, body, _ := kp.do(t, kp.tahan, http.MethodPost, "/login/rme", url.Values{"username": {id}, "password": {sandi[1]}}, nil)
		if !strings.Contains(body, `"ok":true`) {
			t.Errorf("masuk dengan %s: %s", id, body)
		}
	}
	for _, bad := range []url.Values{{"nip": {"12345"}}, {"email": {"bukan-email"}}} {
		bad.Set("username", "siti.mantangai")
		if code, _ := aksi("identitas", bad); code != http.StatusUnprocessableEntity {
			t.Errorf("identitas tidak valid %v = %d, want 422", bad, code)
		}
	}
	if code, page := aksi("buat", url.Values{"username": {"rina.mantangai"}, "nama": {"Rina"}, "peran": {"bidan"}, "nip": {"199001012020122001"}}); code != http.StatusOK || !strings.Contains(page, "sudah dipakai akun lain") {
		t.Errorf("NIP ganda saat buat akun = %d, want akun dibuat dengan peringatan NIP", code)
	}
	// Akun Puskesmas lain tidak bisa disentuh Admin Mantangai.
	if err := auth.BuatAkun(ctx, pool, hasherUji{}, "budi.palingkau", "Budi", "sandi-uji-panjang", "perawat", "pkm-palingkau"); err != nil {
		t.Fatal(err)
	}
	if code, _ := aksi("reset", url.Values{"username": {"budi.palingkau"}}); code != http.StatusUnprocessableEntity {
		t.Errorf("reset akun Puskesmas lain = %d, want ditolak", code)
	}
	// Akun yang juga bertugas di Puskesmas lain: boleh ditambah peran, tetapi reset sandi lewat Tim IT.
	if code, _ := aksi("tugaskan", url.Values{"username": {"budi.palingkau"}, "peran": {"perawat"}}); code != http.StatusOK {
		t.Errorf("tambah peran ke akun Puskesmas lain = %d", code)
	}
	if code, page := aksi("reset", url.Values{"username": {"budi.palingkau"}}); code != http.StatusUnprocessableEntity || !strings.Contains(page, "Puskesmas lain") {
		t.Errorf("reset akun lintas Puskesmas = %d, want ditolak", code)
	}
	_, daftar, _ := admin.get(t, "/rme/admin/akun", nil)
	for _, want := range []string{"siti.mantangai", "budi.palingkau", "juga bertugas di tempat lain", "Sandi sementara"} {
		if !strings.Contains(daftar, want) {
			t.Errorf("daftar akun tanpa %q", want)
		}
	}
	// Sesi bertahan saat aplikasi dinyalakan ulang (sesi di database).
	h2, err := newHandler(cfg, hasherUji{}, pool)
	if err != nil {
		t.Fatal(err)
	}
	srv2 := httptest.NewServer(h2)
	defer srv2.Close()
	admin.srv = srv2
	if code, _, _ := admin.get(t, "/rme/admin/akun", nil); code != http.StatusOK {
		t.Errorf("setelah mulai ulang, admin masih masuk = %d, want 200", code)
	}
	var nSesi int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM sesi WHERE length(id_hash) = 64`).Scan(&nSesi); err != nil || nSesi == 0 {
		t.Errorf("sesi tersimpan di database = %d (%v)", nSesi, err)
	}
	// Reset sandi tatap muka, cabut peran, lalu lepas dari Puskesmas: akun menjadi nonaktif, tidak dihapus.
	if code, _ := aksi("reset", url.Values{"username": {"siti.mantangai"}}); code != http.StatusOK {
		t.Errorf("reset sandi = %d", code)
	}
	if code, _ := aksi("cabut", url.Values{"username": {"siti.mantangai"}, "peran": {"bidan"}}); code != http.StatusOK {
		t.Errorf("cabut peran = %d", code)
	}
	if code, _ := aksi("lepas", url.Values{"username": {"siti.mantangai"}}); code != http.StatusOK {
		t.Errorf("lepas dari Puskesmas = %d", code)
	}
	var sisa int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM sesi s JOIN users u ON u.id = s.user_id WHERE u.username = 'siti.mantangai'`).Scan(&sisa); err != nil || sisa != 0 {
		t.Errorf("sesi akun yang dilepas = %d (%v), want 0", sisa, err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM users WHERE username = 'siti.mantangai'`).Scan(&status); err != nil || status != "inactive" {
		t.Errorf("akun setelah dilepas = %q (%v), want inactive", status, err)
	}
	if code, _ := aksi("lepas", url.Values{"username": {"budi.palingkau"}}); code != http.StatusOK {
		t.Errorf("lepas akun lintas Puskesmas = %d", code)
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM users WHERE username = 'budi.palingkau'`).Scan(&status); err != nil || status != "active" {
		t.Errorf("akun yang masih bertugas di Palingkau harus tetap aktif: %q (%v)", status, err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE occurred_at >= now() - interval '1 day'
		AND facility_id = 'pkm-mantangai' AND user_id IS NOT NULL AND (action LIKE 'CREATE akun%' OR action LIKE 'ASSIGN peran%' OR action LIKE 'REVOKE peran%' OR action = 'RESET sandi' OR action LIKE 'DEACTIVATE%')`).Scan(&n); err != nil || n < 6 {
		t.Errorf("jejak kelola akun = %d (%v), want >= 6", n, err)
	}
}
