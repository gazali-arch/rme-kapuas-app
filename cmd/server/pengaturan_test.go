package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPengaturanDanAdminOtorisasiLengkap memeriksa otorisasi lintas peran pada rute pengaturan pribadi,
// administrasi Puskesmas, akun, kop surat, kredensial bridging, dan perpindahan peran aktif (tanpa union izin).
func TestPengaturanDanAdminOtorisasiLengkap(t *testing.T) {
	srv := testServer(t)

	// Rute yang boleh diakses semua akun login (pengaturan pribadi).
	ruteUmum := []string{
		"/rme/pengaturan/preferensi",
		"/rme/pengaturan/pin",
		"/rme/pengaturan/panduan",
		"/rme/sandi",
		"/rme/keluar",
	}

	// Rute administrasi Puskesmas.
	ruteAdminGet := []string{
		"/rme/admin/jadwal",
		"/rme/admin/fitur",
		"/rme/admin/pegawai",
		"/rme/admin/akun",
		"/rme/admin/kop",
		"/rme/admin/kop-logo/pkm-mantangai",
		"/rme/admin/jejak",
		"/rme/admin/kredensial",
	}

	// Tamu diarahkan ke /login/rme?next=.
	anon := tamu(t, srv)
	for _, p := range append(append([]string{}, ruteUmum...), ruteAdminGet...) {
		code, _, h := anon.getTahan(t, p)
		if code != http.StatusSeeOther || !strings.HasPrefix(h.Get("Location"), "/login/rme?next=") {
			t.Errorf("tamu GET %s = %d loc=%q, want 303 ke /login/rme", p, code, h.Get("Location"))
		}
	}
	for _, p := range []string{
		"/rme/pengaturan/pin",
		"/rme/sandi",
		"/rme/admin/akun/buat",
		"/rme/admin/kop/pkm-mantangai",
		"/rme/admin/kredensial/satusehat",
		"/rme/admin/kredensial/satusehat/uji",
	} {
		code, _, h := anon.do(t, anon.tahan, http.MethodPost, p, url.Values{}, nil)
		if code != http.StatusSeeOther || !strings.HasPrefix(h.Get("Location"), "/login/rme?next=") {
			t.Errorf("tamu POST %s = %d loc=%q, want 303 ke /login/rme", p, code, h.Get("Location"))
		}
	}

	// Seluruh peran non-admin: boleh rute pengaturan pribadi, ditolak 403 di seluruh rute admin.
	nonAdmin := []string{
		"loket1", "dokter1", "perawat1", "bidan1", "apoteker1", "lab1",
		"dinkes1", "admindinkes1", "dinkes0", "gfk1", "pustu1", "kader1",
	}
	for _, user := range nonAdmin {
		k := masuk(t, srv, user)
		for _, p := range ruteUmum {
			if code, _, _ := k.getTahan(t, p); code != http.StatusOK {
				t.Errorf("%s GET %s = %d, want 200", user, p, code)
			}
		}
		for _, p := range ruteAdminGet {
			if code, _, _ := k.getTahan(t, p); code != http.StatusForbidden {
				t.Errorf("%s GET %s = %d, want 403", user, p, code)
			}
		}
		for _, aksi := range []string{"buat", "identitas", "tugaskan", "desa", "posyandu", "cabut", "lepas", "reset"} {
			if code, _ := k.post(t, "/rme/admin/akun/"+aksi, url.Values{"username": {"x"}}, nil); code != http.StatusForbidden {
				t.Errorf("%s POST /rme/admin/akun/%s = %d, want 403", user, aksi, code)
			}
		}
		if code, _ := k.post(t, "/rme/admin/kop/pkm-mantangai", url.Values{}, nil); code != http.StatusForbidden {
			t.Errorf("%s POST kop = %d, want 403", user, code)
		}
		if code, _ := k.post(t, "/rme/admin/kredensial/satusehat", url.Values{}, nil); code != http.StatusForbidden {
			t.Errorf("%s POST kredensial = %d, want 403", user, code)
		}
	}

	// labkesda1: boleh pengaturan pribadi, dialihkan ke /labkesda untuk GET /rme/admin/*, ditolak 403 untuk POST /rme/admin/*.
	lk := masuk(t, srv, "labkesda1")
	for _, p := range []string{"/rme/pengaturan/preferensi", "/rme/sandi", "/rme/keluar"} {
		if code, _, _ := lk.getTahan(t, p); code != http.StatusOK {
			t.Errorf("labkesda1 GET %s = %d, want 200", p, code)
		}
	}
	for _, p := range []string{"/rme/admin/jadwal", "/rme/admin/jejak", "/rme/admin/kredensial"} {
		code, _, h := lk.getTahan(t, p)
		if code != http.StatusSeeOther || h.Get("Location") != "/labkesda" {
			t.Errorf("labkesda1 GET %s = %d loc=%q, want 303 /labkesda", p, code, h.Get("Location"))
		}
	}
	for _, p := range []string{"/rme/admin/akun/buat", "/rme/admin/kop/pkm-mantangai", "/rme/admin/kredensial/satusehat"} {
		if code, _ := lk.post(t, p, url.Values{}, nil); code != http.StatusForbidden {
			t.Errorf("labkesda1 POST %s = %d, want 403", p, code)
		}
	}

	// Admin Puskesmas menyiapkan logo agar pengecekan GET kop-logo oleh kapus bisa mengharapkan 200.
	adm := masuk(t, srv, "admin1")
	if code, _, _ := kirimKop(t, adm, "/rme/admin/kop/pkm-mantangai", isianKop("pemerintah"), logoUji(t, false)); code != http.StatusSeeOther {
		t.Fatalf("seed kop mantangai = %d", code)
	}

	// kapus1: hanya boleh baca halaman admin umum (termasuk kop & logo), ditolak 403 pada kredensial, simpan kop, dan seluruh aksi akun.
	kapus := masuk(t, srv, "kapus1")
	for _, p := range []string{"/rme/admin/jadwal", "/rme/admin/pegawai", "/rme/admin/akun", "/rme/admin/kop", "/rme/admin/jejak", "/rme/admin/kop-logo/pkm-mantangai"} {
		if code, _, _ := kapus.getTahan(t, p); code != http.StatusOK {
			t.Errorf("kapus1 GET %s = %d, want 200", p, code)
		}
	}
	if code, _, _ := kapus.getTahan(t, "/rme/admin/kredensial"); code != http.StatusForbidden {
		t.Errorf("kapus1 GET kredensial = %d, want 403", code)
	}
	if code, _ := kapus.post(t, "/rme/admin/kredensial/satusehat", url.Values{}, nil); code != http.StatusForbidden {
		t.Errorf("kapus1 POST kredensial = %d, want 403", code)
	}
	if code, _ := kapus.post(t, "/rme/admin/kredensial/satusehat/uji", url.Values{}, nil); code != http.StatusForbidden {
		t.Errorf("kapus1 POST kredensial uji = %d, want 403", code)
	}
	if code, _, _ := kirimKop(t, kapus, "/rme/admin/kop/pkm-mantangai", isianKop("sederhana"), nil); code != http.StatusForbidden {
		t.Errorf("kapus1 POST kop = %d, want 403", code)
	}
	for _, aksi := range []string{"buat", "identitas", "tugaskan", "desa", "posyandu", "cabut", "lepas", "reset"} {
		if code, _ := kapus.post(t, "/rme/admin/akun/"+aksi, url.Values{"username": {"dokter1"}}, nil); code != http.StatusForbidden {
			t.Errorf("kapus1 POST /rme/admin/akun/%s = %d, want 403", aksi, code)
		}
	}

	// Perpindahan peran aktif: setelah kapus1 berpindah ke peran aktif dokter, /rme/admin/* harus 403 (tidak union izin).
	if code, _, _ := kapus.do(t, kapus.tahan, http.MethodPost, "/rme/peran", url.Values{"peran": {"dokter"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("kapus1 switch peran dokter = %d", code)
	}
	for _, p := range []string{"/rme/admin/jadwal", "/rme/admin/jejak"} {
		if code, _, _ := kapus.getTahan(t, p); code != http.StatusForbidden {
			t.Errorf("kapus1 (aktif=dokter) GET %s = %d, want 403", p, code)
		}
	}
}

// TestPengaturanPINDanSandiHTTP menguji alur penuh PIN tanda tangan, ganti kata sandi, proteksi no-store,
// ketiadaan kebocoran rahasia pada audit/HTML, serta penolakan lintas-origin (CSRF).
func TestPengaturanPINDanSandiHTTP(t *testing.T) {
	srv := testServer(t)
	dok := masuk(t, srv, "dokter1")

	// Cross-origin ditolak 403.
	adm := masuk(t, srv, "admin1")
	asalAsing := map[string]string{"Origin": "https://jahat.contoh"}
	for _, tc := range []struct {
		k    *klien
		path string
		form url.Values
	}{
		{dok, "/rme/pengaturan/pin", url.Values{"sandi": {"demo"}, "pin": {"839204"}, "ulangi": {"839204"}}},
		{dok, "/rme/sandi", url.Values{"lama": {"demo"}, "baru": {"sandi baru aman 123"}, "ulangi": {"sandi baru aman 123"}}},
		{adm, "/rme/admin/kop/pkm-mantangai", url.Values{"model": {"sederhana"}}},
		{adm, "/rme/admin/kredensial/satusehat", url.Values{"konfirmasi": {"demo"}}},
	} {
		if code, body := tc.k.post(t, tc.path, tc.form, asalAsing); code != http.StatusForbidden || !strings.Contains(body, "Permintaan ditolak") {
			t.Errorf("lintas-origin POST %s = %d, want 403", tc.path, code)
		}
	}

	// PIN tanda tangan.
	const pinBaru = "839204"
	code, body, h := dok.do(t, dok.tahan, http.MethodPost, "/rme/pengaturan/pin", url.Values{
		"sandi": {"demo"}, "pin": {"123456"}, "ulangi": {"123456"},
	}, nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "6 digit") || !strings.Contains(h.Get("Cache-Control"), "no-store") {
		t.Errorf("PIN lemah = %d cc=%q", code, h.Get("Cache-Control"))
	}
	code, body, h = dok.do(t, dok.tahan, http.MethodPost, "/rme/pengaturan/pin", url.Values{
		"sandi": {"demo"}, "pin": {pinBaru}, "ulangi": {pinBaru},
	}, nil)
	if code != http.StatusOK || !strings.Contains(body, "PIN tanda tangan tersimpan") || !strings.Contains(h.Get("Cache-Control"), "no-store") || strings.Contains(body, pinBaru) {
		t.Errorf("PIN sah = %d cc=%q", code, h.Get("Cache-Control"))
	}

	// Ganti kata sandi.
	const sandiBaru = "sungai kapuas sejuk 2027"
	code, _, h = dok.do(t, dok.tahan, http.MethodPost, "/rme/sandi", url.Values{
		"lama": {"demo"}, "baru": {sandiBaru}, "ulangi": {sandiBaru},
	}, nil)
	if code != http.StatusSeeOther || h.Get("Location") != auth.Landing("dokter") {
		t.Fatalf("ganti sandi sah = %d loc=%q", code, h.Get("Location"))
	}
	if c, j, _ := tamu(t, srv).masukCoba(t, "dokter1", "demo"); c != http.StatusUnauthorized || j.OK {
		t.Errorf("login dengan sandi lama = %d %+v, want 401", c, j)
	}
	if c, j, _ := tamu(t, srv).masukCoba(t, "dokter1", sandiBaru); c != http.StatusOK || !j.OK {
		t.Errorf("login dengan sandi baru = %d %+v, want 200", c, j)
	}

	// Jejak aktivitas mencatat tanpa membocorkan PIN maupun kata sandi.
	_, jejak, _ := adm.get(t, "/rme/admin/jejak", nil)
	for _, want := range []string{"UPDATE pin_ttd", "UPDATE sandi"} {
		if !strings.Contains(jejak, want) {
			t.Errorf("jejak tidak memuat %q", want)
		}
	}
	for _, bocor := range []string{pinBaru, sandiBaru} {
		if strings.Contains(jejak, bocor) {
			t.Errorf("jejak membocorkan %q", bocor)
		}
	}
}

// TestPostgresPengaturanIsolasiAkunDesaPosyandu menguji isolasi lintas Puskesmas pada seluruh aksi /rme/admin/akun/*,
// termasuk penugasan desa Pustu dan Posyandu kader serta pengabaian cookie rme-unit palsu.
func TestPostgresPengaturanIsolasiAkunDesaPosyandu(t *testing.T) {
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
		if _, err := pool.Exec(context.Background(), `DELETE FROM totp_kode_pasang; DELETE FROM user_recovery_codes; DELETE FROM user_roles; DELETE FROM users`); err != nil {
			t.Errorf("hapus akun uji: %v", err)
		}
		if err := db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})

	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	unitA := lk.UnitByID("pkm-mantangai")
	unitB := lk.UnitByID("pkm-palingkau")
	var desaA, desaB string
	for _, d := range lk.Desa {
		if desaA == "" && d.Puskesmas == unitA.Nama {
			desaA = d.Kode
		}
		if desaB == "" && d.Puskesmas == unitB.Nama {
			desaB = d.Kode
		}
	}
	var posA, posB string
	if p := lk.PosyanduUnit(unitA); len(p) > 0 {
		posA = p[0].ID
	}
	if p := lk.PosyanduUnit(unitB); len(p) > 0 {
		posB = p[0].ID
	}
	if desaA == "" || desaB == "" || posA == "" || posB == "" {
		t.Fatalf("data desa/posyandu uji tidak lengkap: desaA=%q desaB=%q posA=%q posB=%q", desaA, desaB, posA, posB)
	}

	const (
		sandiPG      = "sandi-pg-uji-panjang"
		sandiPGAktif = "sandi-pg-aktif-baru-2027"
	)
	for _, a := range []struct{ user, nama, peran, unit string }{
		{"admin.a", "Admin A", "admin_puskesmas", unitA.ID},
		{"pegawai.b", "Pegawai B", "perawat", unitB.ID},
		{"nakes.a", "Nakes Pustu A", "nakes_pustu", unitA.ID},
		{"kader.a", "Kader Posyandu A", "kader_posyandu", unitA.ID},
	} {
		if err := auth.BuatAkun(ctx, pool, hasherUji{}, a.user, a.nama, sandiPG, a.peran, a.unit); err != nil {
			t.Fatalf("BuatAkun %s: %v", a.user, err)
		}
	}

	var hashAwalB string
	if err := pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE username = 'pegawai.b'`).Scan(&hashAwalB); err != nil {
		t.Fatalf("baca hash awal pegawai.b: %v", err)
	}

	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env, cfg.Version, cfg.DemoPassword = "staging", "uji", "demo"
	cfg.TOTPMode = "mati"
	cfg.TampilSandiDemo = true
	h, err := newHandler(cfg, hasherUji{}, pool)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	adm := tamu(t, srv)
	if code, j, _ := adm.masukCoba(t, "admin.a", sandiPG); code != http.StatusOK || !j.OK || j.Next != auth.JalurSandi {
		t.Fatalf("masuk admin.a = %d %+v, want ok dengan next=%s", code, j, auth.JalurSandi)
	}
	// Akun hasil auth.BuatAkun wajib mengganti kata sandi sementara sebelum middleware mengizinkan /rme/admin/*.
	if code, _, hd := adm.do(t, adm.tahan, http.MethodPost, auth.JalurSandi, url.Values{
		"lama": {sandiPG}, "baru": {sandiPGAktif}, "ulangi": {sandiPGAktif},
	}, nil); code != http.StatusSeeOther || hd.Get("Location") != auth.Landing("admin_puskesmas") {
		t.Fatalf("ganti sandi wajib admin.a = %d loc=%q, want 303 ke %q", code, hd.Get("Location"), auth.Landing("admin_puskesmas"))
	}

	// Coba memalsukan cookie rme-unit ke unit B: harus tetap terkunci ke unit A.
	setUnitCookie(t, adm, unitB.ID)

	if code, daftar, hd := adm.getTahan(t, "/rme/admin/akun"); code != http.StatusOK {
		t.Fatalf("GET /rme/admin/akun = %d loc=%q, want 200", code, hd.Get("Location"))
	} else {
		if !strings.Contains(daftar, "nakes.a") || !strings.Contains(daftar, "kader.a") {
			t.Errorf("GET /rme/admin/akun tidak memuat pegawai unit A (nakes.a, kader.a)")
		}
		if strings.Contains(daftar, "pegawai.b") {
			t.Errorf("GET /rme/admin/akun membocorkan pegawai unit B (pegawai.b)")
		}
	}

	postAksi := func(aksi string, form url.Values) (int, string, http.Header) {
		t.Helper()
		return adm.do(t, adm.tahan, http.MethodPost, "/rme/admin/akun/"+aksi, form, nil)
	}

	// Seluruh aksi lintas unit terhadap pegawai.b harus ditolak 422.
	for _, tc := range []struct {
		aksi string
		form url.Values
	}{
		{"identitas", url.Values{"username": {"pegawai.b"}, "nip": {"199101012020121001"}, "email": {"b@contoh.go.id"}}},
		{"cabut", url.Values{"username": {"pegawai.b"}, "peran": {"perawat"}}},
		{"lepas", url.Values{"username": {"pegawai.b"}}},
		{"reset", url.Values{"username": {"pegawai.b"}}},
		{"desa", url.Values{"username": {"pegawai.b"}, "desa": {desaA}}},
		{"posyandu", url.Values{"username": {"pegawai.b"}, "posyandu": {posA}}},
	} {
		if code, _, hd := postAksi(tc.aksi, tc.form); code != http.StatusUnprocessableEntity {
			t.Errorf("aksi lintas unit %s = %d loc=%q, want 422", tc.aksi, code, hd.Get("Location"))
		}
	}

	// Pastikan state DB pegawai.b tidak berubah sama sekali setelah seluruh percobaan lintas unit.
	var statusB, nipB, emailB, hashB string
	if err := pool.QueryRow(ctx, `SELECT status, coalesce(nip, ''), coalesce(email, ''), password_hash FROM users WHERE username = 'pegawai.b'`).Scan(&statusB, &nipB, &emailB, &hashB); err != nil {
		t.Fatalf("baca state pegawai.b: %v", err)
	}
	if statusB != "active" || nipB != "" || emailB != "" || hashB != hashAwalB {
		t.Errorf("state users pegawai.b berubah: status=%q nip=%q email=%q hashSama=%v", statusB, nipB, emailB, hashB == hashAwalB)
	}
	var peranAktifB int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM user_roles r JOIN users u ON u.id = r.user_id
		WHERE u.username = 'pegawai.b' AND r.facility_id = $1 AND r.role_kode = 'perawat' AND r.revoked_at IS NULL
		AND r.desa_kode = '' AND r.posyandu_id = ''`, unitB.ID).Scan(&peranAktifB); err != nil || peranAktifB != 1 {
		t.Errorf("peran aktif pegawai.b di %s berubah: count=%d err=%v, want 1", unitB.ID, peranAktifB, err)
	}

	// Penugasan desa/Posyandu unit B kepada pegawai unit A harus ditolak 422.
	if code, _, hd := postAksi("desa", url.Values{"username": {"nakes.a"}, "desa": {desaB}}); code != http.StatusUnprocessableEntity {
		t.Errorf("tetapkan desa unit B ke nakes unit A = %d loc=%q, want 422", code, hd.Get("Location"))
	}
	if code, _, hd := postAksi("posyandu", url.Values{"username": {"kader.a"}, "posyandu": {posB}}); code != http.StatusUnprocessableEntity {
		t.Errorf("tetapkan posyandu unit B ke kader unit A = %d loc=%q, want 422", code, hd.Get("Location"))
	}

	// Pastikan desa_kode nakes.a dan posyandu_id kader.a masih kosong di DB.
	var desaNakes, posKader string
	if err := pool.QueryRow(ctx, `SELECT r.desa_kode FROM user_roles r JOIN users u ON u.id = r.user_id
		WHERE u.username = 'nakes.a' AND r.facility_id = $1 AND r.role_kode = 'nakes_pustu' AND r.revoked_at IS NULL`, unitA.ID).Scan(&desaNakes); err != nil || desaNakes != "" {
		t.Errorf("desa_kode nakes.a setelah ditolak = %q err=%v, want kosong", desaNakes, err)
	}
	if err := pool.QueryRow(ctx, `SELECT r.posyandu_id FROM user_roles r JOIN users u ON u.id = r.user_id
		WHERE u.username = 'kader.a' AND r.facility_id = $1 AND r.role_kode = 'kader_posyandu' AND r.revoked_at IS NULL`, unitA.ID).Scan(&posKader); err != nil || posKader != "" {
		t.Errorf("posyandu_id kader.a setelah ditolak = %q err=%v, want kosong", posKader, err)
	}

	// Penugasan desa/Posyandu sah di unit A berhasil 200 dan tersimpan di DB.
	if code, _, hd := postAksi("desa", url.Values{"username": {"nakes.a"}, "desa": {desaA}}); code != http.StatusOK {
		t.Errorf("tetapkan desa sah = %d loc=%q, want 200", code, hd.Get("Location"))
	}
	if code, _, hd := postAksi("posyandu", url.Values{"username": {"kader.a"}, "posyandu": {posA}}); code != http.StatusOK {
		t.Errorf("tetapkan posyandu sah = %d loc=%q, want 200", code, hd.Get("Location"))
	}
	if err := pool.QueryRow(ctx, `SELECT r.desa_kode FROM user_roles r JOIN users u ON u.id = r.user_id
		WHERE u.username = 'nakes.a' AND r.facility_id = $1 AND r.role_kode = 'nakes_pustu' AND r.revoked_at IS NULL`, unitA.ID).Scan(&desaNakes); err != nil || desaNakes != desaA {
		t.Errorf("desa_kode nakes.a setelah simpan sah = %q err=%v, want %q", desaNakes, err, desaA)
	}
	if err := pool.QueryRow(ctx, `SELECT r.posyandu_id FROM user_roles r JOIN users u ON u.id = r.user_id
		WHERE u.username = 'kader.a' AND r.facility_id = $1 AND r.role_kode = 'kader_posyandu' AND r.revoked_at IS NULL`, unitA.ID).Scan(&posKader); err != nil || posKader != posA {
		t.Errorf("posyandu_id kader.a setelah simpan sah = %q err=%v, want %q", posKader, err, posA)
	}

	// Aksi tidak dikenal -> 404.
	if code, _, hd := postAksi("hapus", url.Values{"username": {"nakes.a"}}); code != http.StatusNotFound {
		t.Errorf("aksi akun tidak dikenal = %d loc=%q, want 404", code, hd.Get("Location"))
	}
}
