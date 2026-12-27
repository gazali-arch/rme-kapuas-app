package dinkes

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/konfigurasi"
)

// kirimSebagai menjalankan permintaan dengan sesi dinkes_bidang berbidang tertentu (kosong = belum ditetapkan).
func kirimSebagai(mux http.Handler, bidang, metode, path string, f url.Values) (int, string) {
	var r *http.Request
	if f != nil {
		r = httptest.NewRequest(metode, path, strings.NewReader(f.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		r = httptest.NewRequest(metode, path, nil)
	}
	r = r.WithContext(auth.WithSession(r.Context(), auth.Session{Nama: "Uji", Aktif: auth.Penugasan{Peran: "dinkes_bidang", Bidang: bidang}}))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func formKonfig(mulai, kunci, nilai string) url.Values {
	return url.Values{"jenis": {"sasaran"}, "kunci": {kunci}, "mulai": {mulai}, "n_nilai": {nilai}, "n_satuan": {"per 1.000"},
		"alasan": {"SK Bupati contoh nomor 1"}, "aksi": {"simpan"}}
}

func adaJejak(lk *loket.Store, aksi string) bool {
	for _, e := range lk.Jejak("", 100) {
		if e.Aksi == aksi {
			return true
		}
	}
	return false
}

// TestBidangKonfigurasiDanUjiRestore: konfigurasi hanya perencanaan dan admin; uji restore hanya admin; bidang lain dan
// bidang kosong 403 dengan jejak DENIED; GET tetap 200 untuk semua.
func TestBidangKonfigurasiDanUjiRestore(t *testing.T) {
	h, lk, mux := siapkan(t)
	h.Konfig = konfigurasi.NewStore(lk.Now)
	h.Sistem = &SistemMemori{}
	hari := lk.Now().In(loket.WIB).Format("2006-01-02")
	uji := url.Values{"diuji_pada": {hari}, "hasil": {"BERHASIL"}, "catatan": {"backup dipulihkan di server uji"}}
	tests := []struct {
		bidang              string
		konfigOK, restoreOK bool
	}{
		{"kepegawaian", false, false}, {"perencanaan", true, false}, {"logistik", false, false}, {"admin", true, true}, {"", false, false},
	}
	for i, tc := range tests {
		nama := tc.bidang
		if nama == "" {
			nama = "kosong"
		}
		kunci := "k" + string(rune('a'+i)) + "x"
		code, _ := kirimSebagai(mux, tc.bidang, http.MethodPost, "/dinkes/konfigurasi", formKonfig(hari, kunci, "17.5"))
		if want := map[bool]int{true: http.StatusSeeOther, false: http.StatusForbidden}[tc.konfigOK]; code != want {
			t.Errorf("%s: POST konfigurasi = %d, want %d", nama, code, want)
		}
		if got := len(h.Konfig.Riwayat("sasaran", kunci)) > 0; got != tc.konfigOK {
			t.Errorf("%s: versi konfigurasi tersimpan = %v, want %v", nama, got, tc.konfigOK)
		}
		code, _ = kirimSebagai(mux, tc.bidang, http.MethodPost, "/dinkes/sistem/uji-restore", uji)
		if want := map[bool]int{true: http.StatusSeeOther, false: http.StatusForbidden}[tc.restoreOK]; code != want {
			t.Errorf("%s: POST uji-restore = %d, want %d", nama, code, want)
		}
		for _, p := range []string{"/dinkes/konfigurasi", "/dinkes/sistem"} {
			if code, _ := kirimSebagai(mux, tc.bidang, http.MethodGet, p, nil); code != http.StatusOK {
				t.Errorf("%s: GET %s = %d, want 200", nama, p, code)
			}
		}
		// Tampilan: form hanya muncul bagi yang berwenang.
		_, kb := kirimSebagai(mux, tc.bidang, http.MethodGet, "/dinkes/konfigurasi", nil)
		if got := strings.Contains(kb, `action="/dinkes/konfigurasi"`); got != tc.konfigOK {
			t.Errorf("%s: form konfigurasi tampil = %v, want %v", nama, got, tc.konfigOK)
		}
		_, sb := kirimSebagai(mux, tc.bidang, http.MethodGet, "/dinkes/sistem", nil)
		if got := strings.Contains(sb, `action="/dinkes/sistem/uji-restore"`); got != tc.restoreOK {
			t.Errorf("%s: form uji restore tampil = %v, want %v", nama, got, tc.restoreOK)
		}
	}
	if !adaJejak(lk, "DENIED UPDATE_CONFIG") || !adaJejak(lk, "DENIED CREATE_RESTORE_TEST") {
		t.Error("penolakan harus tercatat sebagai DENIED di jejak")
	}
	if u, _ := h.Sistem.UjiRestoreTerbaru(t.Context(), 10); len(u) != 1 {
		t.Errorf("uji restore tersimpan = %d, want 1 (hanya admin)", len(u))
	}
}

// TestBidangKosongBrankas: akun tanpa bidang ditolak 403 pada POST brankas dan pembatalan.
func TestBidangKosongBrankas(t *testing.T) {
	_, lk, mux := siapkan(t)
	for _, p := range []string{"/dinkes/brankas", "/dinkes/brankas/abc/batal"} {
		if code, _ := kirimSebagai(mux, "", http.MethodPost, p, url.Values{"alasan": {"alasan uji"}}); code != http.StatusForbidden {
			t.Errorf("POST %s bidang kosong = %d, want 403", p, code)
		}
	}
	if !adaJejak(lk, "DENIED UPLOAD_VAULT_DOC") || !adaJejak(lk, "DENIED CANCEL_VAULT_DOC") {
		t.Error("penolakan brankas harus tercatat")
	}
}

// TestBatasMulaiKonfigurasi: tepat 400 hari (WIB) diterima, 401 hari ditolak 422 dan tidak tersimpan.
func TestBatasMulaiKonfigurasi(t *testing.T) {
	h, lk, mux := siapkan(t)
	h.Konfig = konfigurasi.NewStore(lk.Now)
	hariIni := lk.Now().In(loket.WIB)
	tgl := func(n int) string { return hariIni.AddDate(0, 0, n).Format("2006-01-02") }
	for _, aksi := range []string{"pratinjau", "simpan"} {
		f := formKonfig(tgl(401), "batas_a", "17.5")
		f.Set("aksi", aksi)
		code, body := kirimSebagai(mux, "perencanaan", http.MethodPost, "/dinkes/konfigurasi", f)
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, "tidak boleh lebih dari 400 hari") {
			t.Errorf("401 hari (%s) = %d, want 422 dengan pesan batas", aksi, code)
		}
	}
	if len(h.Konfig.Riwayat("sasaran", "batas_a")) != 0 {
		t.Error("tanggal 401 hari tidak boleh tersimpan")
	}
	if code, _ := kirimSebagai(mux, "perencanaan", http.MethodPost, "/dinkes/konfigurasi", formKonfig("2999-01-01", "batas_b", "17.5")); code != http.StatusUnprocessableEntity {
		t.Errorf("tahun 2999 = %d, want 422", code)
	}
	if code, _ := kirimSebagai(mux, "perencanaan", http.MethodPost, "/dinkes/konfigurasi", formKonfig(tgl(400), "batas_c", "17.5")); code != http.StatusSeeOther {
		t.Errorf("400 hari = %d, want 303", code)
	}
}

// TestMulaiTerlalujauhTepiHari: batas dihitung menurut hari kalender WIB, bukan UTC. Pukul 00:30 WIB masih hari
// sebelumnya menurut UTC, sehingga implementasi yang memakai now.UTC() bergeser satu hari.
func TestMulaiTerlalujauhTepiHari(t *testing.T) {
	tgl := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }
	kasus := []struct {
		nama    string
		now     time.Time
		mulai   time.Time
		terlalu bool
	}{
		// 23:59 WIB 15 Mar 2027 (UTC: 16:59 hari yang sama): batas 400 hari = 18 Apr 2028.
		{"23:59 WIB, 400 hari", time.Date(2027, 3, 15, 23, 59, 0, 0, loket.WIB), tgl(2028, 4, 18), false},
		{"23:59 WIB, 401 hari", time.Date(2027, 3, 15, 23, 59, 0, 0, loket.WIB), tgl(2028, 4, 19), true},
		// 00:30 WIB 16 Mar 2027 = 17:30 UTC 15 Mar 2027: hari ini WIB = 16 Mar, batas = 19 Apr 2028.
		{"00:30 WIB, 400 hari", time.Date(2027, 3, 16, 0, 30, 0, 0, loket.WIB), tgl(2028, 4, 19), false},
		{"00:30 WIB, 401 hari", time.Date(2027, 3, 16, 0, 30, 0, 0, loket.WIB), tgl(2028, 4, 20), true},
		// Instan yang sama dinyatakan dalam UTC harus memberi hasil sama.
		{"00:30 WIB (zona UTC), 400 hari", time.Date(2027, 3, 16, 0, 30, 0, 0, loket.WIB).UTC(), tgl(2028, 4, 19), false},
		{"00:30 WIB (zona UTC), 401 hari", time.Date(2027, 3, 16, 0, 30, 0, 0, loket.WIB).UTC(), tgl(2028, 4, 20), true},
	}
	for _, k := range kasus {
		if got := mulaiTerlalujauh(k.mulai, k.now); got != k.terlalu {
			t.Errorf("%s: mulaiTerlalujauh = %v, want %v", k.nama, got, k.terlalu)
		}
	}
}

// TestJenisTakDikenal: jenis di luar katalog menghasilkan 422 tanpa nilai mentah di respons maupun jejak; GET
// mencatat kode katalog bila valid dan target kosong bila tidak; target audit dipotong 200 rune.
func TestJenisTakDikenal(t *testing.T) {
	h, lk, mux := siapkan(t)
	h.Konfig = konfigurasi.NewStore(lk.Now)
	hari := lk.Now().In(loket.WIB).Format("2006-01-02")
	mentah := "JENIS-LIAR-" + strings.Repeat("z", 300)
	for _, bidang := range []string{"perencanaan", "admin"} {
		f := formKonfig(hari, "kunci_a", "17.5")
		f.Set("jenis", mentah)
		code, body := kirimSebagai(mux, bidang, http.MethodPost, "/dinkes/konfigurasi", f)
		if code != http.StatusUnprocessableEntity {
			t.Errorf("POST jenis tak dikenal (%s) = %d, want 422", bidang, code)
		}
		if strings.Contains(body, "JENIS-LIAR") {
			t.Errorf("POST jenis tak dikenal (%s): nilai mentah tampil di respons", bidang)
		}
	}
	for _, e := range lk.Jejak("", 100) {
		if strings.Contains(e.Target, "JENIS-LIAR") || strings.Contains(e.Aksi, "JENIS-LIAR") {
			t.Errorf("nilai mentah masuk jejak: aksi=%q target=%q", e.Aksi, e.Target)
		}
	}
	const aksiLihat = "VIEW A-Dinkes konfigurasi berversi"
	targetLihat := func() []string {
		var out []string
		for _, e := range lk.Jejak("", 100) {
			if e.Aksi == aksiLihat {
				out = append(out, e.Target)
			}
		}
		return out
	}
	if n := len(targetLihat()); n != 0 {
		t.Fatalf("sebelum GET sudah ada %d jejak lihat", n)
	}
	if code, _ := kirimSebagai(mux, "perencanaan", http.MethodGet, "/dinkes/konfigurasi?jenis=sasaran", nil); code != http.StatusOK {
		t.Errorf("GET jenis valid = %d, want 200", code)
	}
	if got := targetLihat(); len(got) != 1 || got[0] != "sasaran" {
		t.Errorf("target jejak GET jenis valid = %q, want [sasaran]", got)
	}
	awal := targetLihat()
	if code, body := kirimSebagai(mux, "perencanaan", http.MethodGet, "/dinkes/konfigurasi?jenis="+url.QueryEscape(mentah), nil); code != http.StatusOK {
		t.Errorf("GET jenis tak dikenal = %d, want 200", code)
	} else if strings.Contains(body, "JENIS-LIAR") {
		t.Error("GET jenis tak dikenal: nilai mentah tampil di respons")
	}
	// Urutan jejak tidak diasumsikan: harus ada tepat satu entri baru dan targetnya kosong.
	if got := targetLihat(); len(got) != 2 || (got[0] != "" && got[1] != "") || (got[0] == "" && got[1] == "") {
		t.Errorf("target jejak setelah GET jenis tak dikenal = %q (sebelumnya %q), want satu entri baru bertarget kosong", got, awal)
	}
	// Pemotongan target pada pencatat.
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	h.catat(r, "UJI_POTONG", strings.Repeat("é", 500))
	for _, e := range lk.Jejak("", 100) {
		if e.Aksi == "UJI_POTONG" && len([]rune(e.Target)) != MaksTargetAudit {
			t.Errorf("panjang target = %d rune, want %d", len([]rune(e.Target)), MaksTargetAudit)
		}
	}
}

// TestJenisKonfigurasiDihapusDitolak: jenis P1-P3 yang sudah dihapus dari katalog ditolak 422 dan tidak tersimpan.
func TestJenisKonfigurasiDihapusDitolak(t *testing.T) {
	h, lk, mux := siapkan(t)
	h.Konfig = konfigurasi.NewStore(lk.Now)
	for _, jenis := range []string{"jadwal_p1", "smd_pertanyaan"} {
		f := formKonfig("2027-04-01", "siklus_p1", "17.5")
		f.Set("jenis", jenis)
		if code, _ := kirimSebagai(mux, "perencanaan", http.MethodPost, "/dinkes/konfigurasi", f); code != http.StatusUnprocessableEntity {
			t.Errorf("POST jenis %s = %d, want 422", jenis, code)
		}
		if n := len(h.Konfig.Riwayat(jenis, "siklus_p1")); n != 0 {
			t.Errorf("jenis %s tersimpan %d versi", jenis, n)
		}
	}
}
