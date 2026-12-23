package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func formDaftar(penjamin string, tambah url.Values) url.Values {
	f := url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {penjamin}, "jenis": {"Sakit"}, "lanjut": {"1"}}
	for k, v := range tambah {
		f[k] = v
	}
	return f
}

// TestConsentLoketJKNWajibUmumTidak: pendaftaran JKN tanpa persetujuan ditolak (422) dengan galat per kolom dan isian lain
// tetap; penjamin Umum tidak wajib.
func TestConsentLoketJKNWajibUmumTidak(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")

	code, body, _ := lk.get(t, "/rme/loket/daftar/P-0009", nil)
	if code != http.StatusOK || !strings.Contains(body, "Persetujuan administrasi/asuransi") {
		t.Fatalf("formulir daftar = %d, tanpa isian persetujuan", code)
	}

	// JKN tanpa pilihan: 422, galat di bawah kolom, poli yang dipilih tetap terpilih, tidak ada kunjungan.
	code, body, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0009", formDaftar("BPJS", nil), nil)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("JKN tanpa persetujuan = %d, want 422: %.200s", code, body)
	}
	if !strings.Contains(body, "Pilih dasar persetujuan administrasi/asuransi pasien JKN.") {
		t.Error("galat persetujuan tidak tampil")
	}
	if !strings.Contains(body, `value="UMUM|dr. Contoh A" selected`) || !strings.Contains(body, `value="BPJS" checked`) {
		t.Error("isian poli/penjamin hilang setelah galat")
	}
	if h.Get("Location") != "" {
		t.Errorf("JKN tanpa persetujuan dialihkan ke %q", h.Get("Location"))
	}

	// Pilihan tidak dikenal juga ditolak.
	code, _, _ = lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0009", formDaftar("BPJS", url.Values{"setuju": {"LISAN"}}), nil)
	if code != http.StatusUnprocessableEntity {
		t.Errorf("pilihan tidak dikenal = %d, want 422", code)
	}

	// Umum tanpa persetujuan: diterima.
	code, body, h = lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0009", formDaftar("UMUM", nil), nil)
	if code != http.StatusSeeOther || !regexp.MustCompile(`^/rme/loket/tiket/V-\d+$`).MatchString(h.Get("Location")) {
		t.Fatalf("Umum tanpa persetujuan = %d ke %q: %.200s", code, h.Get("Location"), body)
	}
}

// TestConsentLoketKeluargaWajibHubungan: pilihan keluarga wajib membawa bentuk dan hubungan baku; semua galat tampil
// per kolom dalam satu respons.
func TestConsentLoketKeluargaWajibHubungan(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")

	code, body, _ := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0009", formDaftar("BPJS", url.Values{"setuju": {"KELUARGA"}}), nil)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("keluarga tanpa hubungan = %d, want 422", code)
	}
	for _, want := range []string{"Pilih bentuk persetujuan keluarga: tertulis atau elektronik.", "Pilih hubungan keluarga dengan pasien.", `value="KELUARGA" checked`} {
		if !strings.Contains(body, want) {
			t.Errorf("respons 422 tidak memuat %q", want)
		}
	}

	// Hubungan teks bebas ditolak, hanya kode baku diterima.
	code, _, _ = lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0009", formDaftar("BPJS",
		url.Values{"setuju": {"KELUARGA"}, "setuju_media": {"TERTULIS"}, "setuju_hubungan": {"tetangga sebelah"}}), nil)
	if code != http.StatusUnprocessableEntity {
		t.Errorf("hubungan teks bebas = %d, want 422", code)
	}

	code, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0009", formDaftar("BPJS",
		url.Values{"setuju": {"KELUARGA"}, "setuju_media": {"ELEKTRONIK"}, "setuju_hubungan": {"ORANG_TUA"}}), nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if code != http.StatusSeeOther || m == nil {
		t.Fatalf("keluarga lengkap = %d ke %q", code, h.Get("Location"))
	}
	_, detail, _ := lk.get(t, "/rme/loket/kasir/"+m[1], nil)
	if !strings.Contains(detail, "Keluarga terdekat (pasien tidak cakap), elektronik, hubungan: Orang tua") {
		t.Error("detail kasir tidak menampilkan persetujuan keluarga")
	}
}

// TestConsentLoketDataLamaDanAudit: kunjungan BPJS lama tampil "belum dicatat"; jejak audit hanya memuat kode baku,
// tidak memuat isian tambahan yang dikirim klien.
func TestConsentLoketDataLamaDanAudit(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")

	// V-0001 adalah kunjungan BPJS dari data contoh (dibuat tanpa persetujuan, seperti data lama).
	code, lama, _ := lk.get(t, "/rme/loket/kasir/V-0001", nil)
	if code != http.StatusOK || !strings.Contains(lama, "Belum dicatat") {
		t.Fatalf("kunjungan lama = %d, tanpa teks 'Belum dicatat'", code)
	}

	const bebas = "CATATAN-BEBAS-RAHASIA-XYZ"
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0009", formDaftar("BPJS",
		url.Values{"setuju": {"PASIEN_TERTULIS"}, "setuju_catatan": {bebas}, "catatan": {bebas}}), nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar JKN gagal: %q", h.Get("Location"))
	}
	_, baru, _ := lk.get(t, "/rme/loket/kasir/"+m[1], nil)
	if !strings.Contains(baru, "Pasien sendiri, tertulis") || strings.Contains(baru, bebas) {
		t.Error("detail kunjungan baru salah")
	}

	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	if !strings.Contains(jejak, "persetujuan_admin=PASIEN_TERTULIS") {
		t.Error("jejak tidak memuat dasar persetujuan baku")
	}
	if strings.Contains(jejak, bebas) {
		t.Error("teks bebas masuk jejak audit")
	}
}
