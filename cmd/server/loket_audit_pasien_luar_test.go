package main

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

const (
	aksiDetailLuar = "VIEW detail pasien luar wilayah"
	aksiDaftarLuar = "VIEW formulir daftar pasien luar wilayah"
)

// barisLuar adalah satu baris halaman jejak aktivitas (aksi dan target).
type barisLuar struct{ Aksi, Target string }

var (
	reBarisLuar = regexp.MustCompile(`<tr><td[^>]*>[^<]*</td><td[^>]*>[^<]*</td><td[^>]*>[^<]*</td><td[^>]*>([^<]*)</td><td[^>]*>([^<]*)</td></tr>`)
	reTrLuar    = regexp.MustCompile(`<tr>`)
)

// jejakLuar membaca halaman jejak unit sebagai admin1 dan memastikan halaman tidak terpotong: pengaturan menampilkan
// 30 entri terakhir, jadi asersi negatif hanya sah bila jumlah baris masih di bawah batas itu.
func jejakLuar(t *testing.T, k *klien, unit string) []barisLuar {
	t.Helper()
	k.get(t, "/rme/unit?u="+unit, nil)
	code, body, _ := k.get(t, "/rme/admin/jejak", nil)
	if code != http.StatusOK {
		t.Fatalf("jejak %s = %d", unit, code)
	}
	if n := len(reTrLuar.FindAllString(body, -1)) - 1; n >= 30 { // dikurangi baris judul
		t.Fatalf("halaman jejak %s penuh (%d baris), asersi negatif tidak sah", unit, n)
	}
	var out []barisLuar
	for _, m := range reBarisLuar.FindAllStringSubmatch(body, -1) {
		out = append(out, barisLuar{html.UnescapeString(m[1]), html.UnescapeString(m[2])})
	}
	if len(out) == 0 {
		t.Fatalf("tidak ada baris jejak terbaca di %s", unit)
	}
	return out
}

// hitung menghitung baris dengan aksi tepat dan target tepat (target diawali pid, sisanya penanda 90 hari).
func hitungLuar(baris []barisLuar, aksi, pid string) int {
	n := 0
	for _, b := range baris {
		if b.Aksi == aksi && strings.HasPrefix(b.Target, pid) {
			n++
		}
	}
	return n
}

func TestAuditDaftarFormPasienLuarWilayah(t *testing.T) {
	srv := testServer(t)
	adm := masuk(t, srv, "admin1")

	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-barimba", nil)
	code, body, _ := lk.get(t, "/rme/loket/daftar/P-0001", nil)
	if code != http.StatusOK {
		t.Fatalf("daftarForm lintas unit = %d, perilaku tidak boleh berubah", code)
	}
	if strings.Contains(body, "Pasien tidak ditemukan") {
		t.Error("formulir tidak tampil")
	}
	j := jejakLuar(t, adm, "pkm-barimba")
	if n := hitungLuar(j, aksiDaftarLuar, "P-0001"); n != 1 {
		t.Errorf("entri %q P-0001 = %d, want 1", aksiDaftarLuar, n)
	}
	for _, b := range j {
		if b.Aksi == aksiDaftarLuar && b.Target != "P-0001 (90 hari)" {
			t.Errorf("target audit = %q, want ID pasien + penanda 90 hari tanpa data pasien", b.Target)
		}
	}

	// Di wilayah sendiri tidak tercatat.
	asal := masuk(t, srv, "loket1")
	asal.get(t, "/rme/unit?u=pkm-mantangai", nil)
	if code, _, _ := asal.get(t, "/rme/loket/daftar/P-0001", nil); code != http.StatusOK {
		t.Fatalf("daftarForm unit asal = %d", code)
	}
	j = jejakLuar(t, adm, "pkm-mantangai")
	if n := hitungLuar(j, aksiDaftarLuar, "P-0001"); n != 0 {
		t.Errorf("pembukaan di wilayah sendiri tercatat %d kali", n)
	}
}

func TestAuditPasienLuarDenganKunjunganTidakTercatat(t *testing.T) {
	srv := testServer(t)
	adm := masuk(t, srv, "admin1")

	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-barimba", nil)
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0002", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	if !strings.HasPrefix(h.Get("Location"), "/rme/loket/tiket/") {
		t.Skipf("pendaftaran di Barimba tidak tersedia pada data uji: %q", h.Get("Location"))
	}
	for _, path := range []string{"/rme/loket/pasien/P-0002", "/rme/loket/daftar/P-0002"} {
		if code, _, _ := lk.get(t, path, nil); code != http.StatusOK {
			t.Fatalf("GET %s = %d", path, code)
		}
	}
	j := jejakLuar(t, adm, "pkm-barimba")
	if n := hitungLuar(j, aksiDetailLuar, "P-0002") + hitungLuar(j, aksiDaftarLuar, "P-0002"); n != 0 {
		t.Errorf("pasien yang punya kunjungan ke unit tercatat %d kali sebagai luar wilayah", n)
	}
}

func TestAuditPasienLuarBerulangDiredam(t *testing.T) {
	srv := testServer(t)
	adm := masuk(t, srv, "admin1")

	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-barimba", nil)
	for i := 0; i < 4; i++ {
		lk.get(t, "/rme/loket/pasien/P-0001", nil)
		lk.get(t, "/rme/loket/daftar/P-0001", nil)
	}
	j := jejakLuar(t, adm, "pkm-barimba")
	if n := hitungLuar(j, aksiDetailLuar, "P-0001"); n != 1 {
		t.Errorf("detail dibuka berulang tercatat %d, want 1", n)
	}
	if n := hitungLuar(j, aksiDaftarLuar, "P-0001"); n != 1 {
		t.Errorf("formulir dibuka berulang tercatat %d, want 1", n)
	}
	// Pasien lain tetap tercatat sendiri: peredam per pasien.
	lk.get(t, "/rme/loket/pasien/P-0003", nil)
	j = jejakLuar(t, adm, "pkm-barimba")
	if n := hitungLuar(j, aksiDetailLuar, "P-0003"); n != 1 {
		t.Errorf("pasien lain tercatat %d, want 1", n)
	}
}

// Peran: detail pasien memakai izin identitas (peran klinis boleh, route terdaftar di main.go), formulir pendaftaran
// hanya Loket (403 untuk dokter/apoteker). Tamu dialihkan ke login (303) pada kedua rute.
func TestAuditPasienLuarPeran(t *testing.T) {
	srv := testServer(t)
	for _, user := range []string{"dokter1", "apoteker1"} {
		k := masuk(t, srv, user)
		k.get(t, "/rme/unit?u=pkm-barimba", nil)
		if code, _, _ := k.do(t, k.tahan, http.MethodGet, "/rme/loket/daftar/P-0001", nil, nil); code != http.StatusForbidden {
			t.Errorf("%s GET daftar = %d, want 403", user, code)
		}
		if code, _, _ := k.do(t, k.tahan, http.MethodGet, "/rme/loket/pasien/P-0001", nil, nil); code != http.StatusOK {
			t.Errorf("%s GET detail = %d, want 200 (izin identitas)", user, code)
		}
	}
	tm := tamu(t, srv)
	for _, path := range []string{"/rme/loket/pasien/P-0001", "/rme/loket/daftar/P-0001"} {
		if code, _, _ := tm.do(t, tm.tahan, http.MethodGet, path, nil, nil); code != http.StatusSeeOther {
			t.Errorf("tamu GET %s = %d, want 303", path, code)
		}
	}
	// Pasien yang tidak ada: 404 tepat, tanpa entri.
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-barimba", nil)
	for _, path := range []string{"/rme/loket/pasien/P-9999", "/rme/loket/daftar/P-9999"} {
		if code, _, _ := lk.get(t, path, nil); code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, code)
		}
	}
	j := jejakLuar(t, masuk(t, srv, "admin1"), "pkm-barimba")
	if n := hitungLuar(j, aksiDetailLuar, "P-9999") + hitungLuar(j, aksiDaftarLuar, "P-9999"); n != 0 {
		t.Errorf("pasien tidak ada tercatat %d kali", n)
	}
}

// Kunjungan yang tidak ada dan kunjungan unit lain memakai pesan 404 yang sama (tanpa selisih).
func TestTiketTidakAdaPesanNetral(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-barimba", nil)
	code, body, _ := lk.get(t, "/rme/loket/tiket/V-9999", nil)
	if code != http.StatusNotFound || !strings.Contains(body, "Kunjungan tidak ditemukan pada unit ini.") {
		t.Errorf("tiket tidak ada = %d, pesan netral hilang", code)
	}
}
