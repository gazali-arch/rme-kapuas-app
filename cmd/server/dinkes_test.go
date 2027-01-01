package main

import (
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

var layarDinkes = []string{"/dinkes", "/dinkes/tutup-buku", "/dinkes/sinkron", "/dinkes/sistem", "/dinkes/konfigurasi", "/dinkes/peringatan"}

// masukDinkes masuk lewat portal A-Dinkes (/login/dinkes) dan mengembalikan jawaban masuk.
func masukDinkes(t *testing.T, k *klien, user, sandi string, tambah url.Values) (int, jawabMasuk) {
	t.Helper()
	form := url.Values{"username": {user}, "password": {sandi}}
	for key, v := range tambah {
		form[key] = v
	}
	code, body, _ := k.do(t, k.tahan, http.MethodPost, "/login/dinkes", form, nil)
	var j jawabMasuk
	if err := json.Unmarshal([]byte(body), &j); err != nil {
		t.Fatalf("jawaban masuk bukan JSON: %v (%s)", err, body)
	}
	return code, j
}

// TestDinkesLoginDanLanding: portal A-Dinkes memakai akun dan sesi sungguhan; dinkes_bidang mendarat di /dinkes;
// tujuan ?next hanya jalur internal.
func TestDinkesLoginDanLanding(t *testing.T) {
	srv := testServer(t)
	if code, j := masukDinkes(t, tamu(t, srv), "dinkes1", "salah", nil); code != http.StatusUnauthorized || j.OK {
		t.Errorf("kata sandi salah = %d %+v, want 401", code, j)
	}
	k := tamu(t, srv)
	code, j := masukDinkes(t, k, "dinkes1", "demo", nil)
	if code != http.StatusOK || !j.OK || j.Next != "/dinkes" {
		t.Fatalf("masuk dinkes1 = %d %+v, want OK dan Next /dinkes", code, j)
	}
	for next, want := range map[string]string{
		"/dinkes/sinkron":         "/dinkes/sinkron",
		"/dinkes/tutup-buku?a=b":  "/dinkes/tutup-buku?a=b",
		"//evil.test/dinkes":      "/dinkes",
		"https://evil.test":       "/dinkes",
		"/dinkes/../login/rme":    "/dinkes",
		"/dinkesx":                "/dinkes",
		"/dinkes/\\evil.test/abc": "/dinkes",
	} {
		_, j := masukDinkes(t, tamu(t, srv), "dinkes1", "demo", url.Values{"next": {next}})
		if j.Next != want {
			t.Errorf("next=%q menghasilkan %q, want %q", next, j.Next, want)
		}
	}
	_, page, _ := tamu(t, srv).get(t, "/login/dinkes", nil)
	if !strings.Contains(page, "<code>dinkes1</code>") || strings.Contains(page, "<code>loket1</code>") || strings.Contains(page, "<code>admin1</code>") {
		t.Error("layar masuk A-Dinkes hanya boleh menyebut akun contoh dinkes1")
	}
}

// TestDinkesAkses: hanya dinkes_bidang yang membuka /dinkes; peran Puskesmas ditolak (403); tanpa sesi diarahkan ke
// portal A-Dinkes; dinkes_bidang tetap tidak boleh membuka layar klinis.
func TestDinkesAkses(t *testing.T) {
	srv := testServer(t)
	for _, path := range layarDinkes {
		code, _, h := tamu(t, srv).getTahan(t, path)
		if code != http.StatusSeeOther || !strings.HasPrefix(h.Get("Location"), "/login/dinkes?next="+url.QueryEscape(path)) {
			t.Errorf("tanpa sesi GET %s = %d %q, want 303 ke /login/dinkes", path, code, h.Get("Location"))
		}
	}
	for _, user := range []string{"kapus1", "admin1", "dokter1", "perawat1", "loket1", "apoteker1", "lab1", "pustu1"} {
		k := masuk(t, srv, user)
		for _, path := range layarDinkes {
			if code, _, _ := k.get(t, path, nil); code != http.StatusForbidden {
				t.Errorf("%s membuka %s = %d, want 403", user, path, code)
			}
		}
	}
	dk := masuk(t, srv, "dinkes1")
	for _, path := range layarDinkes {
		if code, page, _ := dk.get(t, path, nil); code != http.StatusOK || !strings.Contains(page, "A-Dinkes") || strings.Contains(page, "Terjadi gangguan") {
			t.Errorf("dinkes1 membuka %s = %d", path, code)
		}
	}
	for _, path := range []string{"/rme/poli", "/rme/loket", "/rme/apotek", "/rme/lab", "/rme/igd", "/rme/pustu", "/rme/admin/jadwal"} {
		if code, _, _ := dk.get(t, path, nil); code != http.StatusForbidden {
			t.Errorf("dinkes1 membuka %s = %d, want 403", path, code)
		}
	}
	// Awalan mirip tidak membuka apa pun dan tidak melewati pemeriksaan sesi.
	if code, _, _ := tamu(t, srv).getTahan(t, "/dinkesx"); code != http.StatusSeeOther {
		t.Errorf("/dinkesx tanpa sesi = %d, want 303", code)
	}
}

// TestDinkesTutupBuku: bulan lalu pada layar kabupaten. Setelah tanggal 5 semua Puskesmas dikunci sistem; sampai
// tanggal 5 masih draf berjalan. Bulan di luar jendela diganti bulan lalu; layar tidak memuat identitas pasien.
func TestDinkesTutupBuku(t *testing.T) {
	srv := testServer(t)
	dk := masuk(t, srv, "dinkes1")
	now := time.Now().In(loket.WIB)
	lalu := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, loket.WIB)
	code, page, _ := dk.get(t, "/dinkes/tutup-buku?bulan="+lalu.Format("2006-01"), nil)
	if code != http.StatusOK {
		t.Fatalf("tutup buku = %d", code)
	}
	if now.Day() > 5 {
		if !strings.Contains(page, "Dikunci sistem") || strings.Contains(page, "Draf berjalan</span>") {
			t.Error("setelah tanggal 5 semua Puskesmas harus tampil Dikunci sistem")
		}
	} else if now.Day() < 5 && !strings.Contains(page, "Draf berjalan") {
		t.Error("sampai tanggal 5 bulan lalu masih Draf berjalan")
	}
	if !strings.Contains(page, "Puskesmas Mantangai") {
		t.Error("daftar harus memuat Puskesmas Mantangai")
	}
	// Bulan jauh di masa lalu dan bulan depan diganti bulan lalu.
	for _, q := range []string{"2000-01", lalu.AddDate(0, 2, 0).Format("2006-01"), "ngawur"} {
		_, p, _ := dk.get(t, "/dinkes/tutup-buku?bulan="+url.QueryEscape(q), nil)
		if !strings.Contains(p, `value="`+lalu.Format("2006-01")+`" selected`) {
			t.Errorf("bulan %q harus diganti bulan lalu %s", q, lalu.Format("2006-01"))
		}
	}
	// Catatan menu A-Dinkes menunjuk layar yang sudah ada.
	_, rencana, _ := tamu(t, srv).get(t, "/rencana/dinkes", nil)
	for _, href := range []string{"/dinkes/tutup-buku", "/dinkes/sinkron"} {
		if !strings.Contains(rencana, `href="`+href+`"`) {
			t.Errorf("/rencana/dinkes tidak menautkan %s", href)
		}
	}
}

// TestDinkesSinkronTanpaPasien: layar sinkron dan beranda hanya memuat jumlah.
func TestDinkesSinkronTanpaPasien(t *testing.T) {
	srv := testServer(t)
	dk := masuk(t, srv, "dinkes1")
	for _, path := range []string{"/dinkes", "/dinkes/sinkron"} {
		_, page, _ := dk.get(t, path, nil)
		for _, terlarang := range []string{"payload", "resourceType", "NIK"} {
			if strings.Contains(page, terlarang) {
				t.Errorf("%s memuat %q", path, terlarang)
			}
		}
	}
	_, page, _ := dk.get(t, "/dinkes/sinkron", nil)
	if !strings.Contains(page, "Jumlah kabupaten") || !strings.Contains(page, "Puskesmas Mantangai") {
		t.Error("layar sinkron harus memuat baris jumlah kabupaten dan daftar Puskesmas")
	}
}

// TestDinkesKesehatanSistem: panel dapat dibuka dinkes_bidang, uji restore dapat dicatat, dan peran lain ditolak (juga POST).
func TestDinkesKesehatanSistem(t *testing.T) {
	srv := testServer(t)
	dk := masuk(t, srv, "dinkes1")
	_, page, _ := dk.get(t, "/dinkes/sistem", nil)
	for _, want := range []string{"Kesehatan Sistem", "Antrean pengiriman", "Memori aplikasi", "Loket — Pasien", "Uji restore backup", "Query lambat"} {
		if !strings.Contains(page, want) {
			t.Errorf("panel tidak memuat %q", want)
		}
	}
	hari := time.Now().In(loket.WIB).Format("2006-01-02")
	// Uji restore hanya untuk Admin A-Dinkes (bidang admin); dinkes1 (perencanaan) kini ditolak.
	if code, _ := dk.post(t, "/dinkes/sistem/uji-restore", url.Values{"diuji_pada": {hari}, "hasil": {"BERHASIL"}, "catatan": {"x"}}, nil); code != http.StatusForbidden {
		t.Errorf("perencanaan mencatat uji restore = %d, want 403", code)
	}
	dk = masuk(t, srv, "admindinkes1")
	if code, _ := dk.post(t, "/dinkes/sistem/uji-restore", url.Values{"diuji_pada": {hari}, "hasil": {"BERHASIL"}, "catatan": {"backup dipulihkan di server uji"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("catat uji restore = %d", code)
	}
	if _, page, _ := dk.get(t, "/dinkes/sistem", nil); !strings.Contains(page, "backup dipulihkan di server uji") {
		t.Error("catatan uji restore harus tampil")
	}
	if code, _ := dk.post(t, "/dinkes/sistem/uji-restore", url.Values{"diuji_pada": {hari}, "hasil": {"BERHASIL"}, "catatan": {"x"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("catatan pendek = %d, want 422", code)
	}
	for _, user := range []string{"kapus1", "admin1", "gfk1", "labkesda1", "apoteker1"} {
		k := masuk(t, srv, user)
		if code, _ := k.post(t, "/dinkes/sistem/uji-restore", url.Values{"diuji_pada": {hari}, "hasil": {"BERHASIL"}, "catatan": {"backup dipulihkan"}}, nil); code != http.StatusForbidden {
			t.Errorf("%s mencatat uji restore = %d, want 403", user, code)
		}
	}
}

// TestDinkesKonfigurasiBerversi: pratinjau tidak menyimpan, simpan membuat versi baru, riwayat tetap, dan peran lain ditolak.
func TestDinkesKonfigurasiBerversi(t *testing.T) {
	srv := testServer(t)
	dk := masuk(t, srv, "dinkes1")
	_, page, _ := dk.get(t, "/dinkes/konfigurasi?jenis=sasaran", nil)
	if !strings.Contains(page, "Rasio sasaran dan CBR") || !strings.Contains(page, "persen_bumil_risti") {
		t.Error("layar konfigurasi harus memuat jenis sasaran dan nilai bawaan Bumil Risti")
	}
	mulai := time.Now().In(loket.WIB).AddDate(0, 0, 1).Format("2006-01-02")
	form := func(aksi, nilai string) url.Values {
		return url.Values{"jenis": {"sasaran"}, "kunci": {"cbr"}, "mulai": {mulai}, "n_nilai": {nilai}, "n_satuan": {"per 1.000"}, "alasan": {"SK Bupati contoh nomor 1"}, "aksi": {aksi}}
	}
	code, body := dk.post(t, "/dinkes/konfigurasi", form("pratinjau", "17.5"), nil)
	if code != http.StatusOK || !strings.Contains(body, "Pratinjau perubahan") || !strings.Contains(body, "17.5") {
		t.Fatalf("pratinjau = %d", code)
	}
	if _, p, _ := dk.get(t, "/dinkes/konfigurasi?jenis=sasaran&kunci=cbr", nil); strings.Contains(p, "SK Bupati contoh") {
		t.Error("pratinjau tidak boleh menyimpan")
	}
	if code, _ := dk.post(t, "/dinkes/konfigurasi", form("simpan", "17.5"), nil); code != http.StatusSeeOther {
		t.Fatalf("simpan = %d", code)
	}
	_, p, _ := dk.get(t, "/dinkes/konfigurasi?jenis=sasaran&kunci=cbr", nil)
	if !strings.Contains(p, "SK Bupati contoh nomor 1") || !strings.Contains(p, "Riwayat") {
		t.Error("riwayat versi harus tampil")
	}
	for nama, f := range map[string]url.Values{"nilai sama": form("simpan", "17.5"), "nilai bukan angka": form("pratinjau", "abc"), "nilai di atas batas": form("simpan", "100001")} {
		if code, _ := dk.post(t, "/dinkes/konfigurasi", f, nil); code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d, want 422", nama, code)
		}
	}
	for _, user := range []string{"kapus1", "admin1", "gfk1", "labkesda1"} {
		k := masuk(t, srv, user)
		if code, _ := k.post(t, "/dinkes/konfigurasi", form("simpan", "20"), nil); code != http.StatusForbidden {
			t.Errorf("%s mengubah konfigurasi = %d, want 403", user, code)
		}
		if code, _, _ := k.get(t, "/dinkes/konfigurasi", nil); code != http.StatusForbidden {
			t.Errorf("%s membuka konfigurasi = %d, want 403", user, code)
		}
	}
}

// TestDinkesPeringatanDini: isian W2 Puskesmas (Formulir 17) tampil di pantauan kabupaten; ambang berversi memicu
// peringatan; tanpa ambang hanya dicatat belum ditetapkan; peran lain ditolak.
func TestDinkesPeringatanDini(t *testing.T) {
	srv := testServer(t)
	now := time.Now().In(loket.WIB)
	per := laporan.KunciMinggu(laporan.MingguLaporan("", now))
	kp := masuk(t, srv, "kapus1")
	_, hal, _ := kp.get(t, "/rme/laporan/formulir-17?periode="+per, nil)
	m := regexp.MustCompile(`name="(v_A\.1#1@[^"]+)"`).FindStringSubmatch(hal)
	if m == nil {
		t.Fatal("kolom isian kasus diare Formulir 17 tidak ditemukan")
	}
	nama := html.UnescapeString(m[1])
	if code, _ := kp.post(t, "/rme/laporan/formulir-17", url.Values{"periode": {per}, nama: {"9"}}, nil); code != http.StatusSeeOther && code != http.StatusOK {
		t.Fatalf("isi Formulir 17 = %d", code)
	}
	dk := masuk(t, srv, "dinkes1")
	_, p, _ := dk.get(t, "/dinkes/peringatan?minggu="+per, nil)
	for _, want := range []string{"Diare Akut", "Ambang belum ditetapkan", "Peta sebaran kasus", "<svg"} {
		if !strings.Contains(p, want) {
			t.Errorf("pantauan tidak memuat %q", want)
		}
	}
	if strings.Contains(p, "kasus mencapai ambang") {
		t.Error("tanpa ambang tidak boleh ada peringatan")
	}
	form := url.Values{"jenis": {"ambang_skdr"}, "kunci": {"skdr_a"}, "mulai": {"2026-01-01"}, "n_kasus": {"9"}, "alasan": {"Ambang uji dari SK contoh"}, "aksi": {"simpan"}}
	if code, _ := dk.post(t, "/dinkes/konfigurasi", form, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan ambang = %d", code)
	}
	_, p, _ = dk.get(t, "/dinkes/peringatan?minggu="+per+"&penyakit=A", nil)
	if !strings.Contains(p, "kasus mencapai ambang") || !strings.Contains(p, "Puskesmas Mantangai") || !strings.Contains(p, "gl4") {
		t.Error("kasus 9 pada ambang 9 harus memicu peringatan dan mewarnai kecamatannya")
	}
	form["n_kasus"] = []string{"10"}
	form["mulai"] = []string{time.Now().In(loket.WIB).AddDate(0, 0, 1).Format("2006-01-02")}
	if code, _ := dk.post(t, "/dinkes/konfigurasi", form, nil); code != http.StatusSeeOther {
		t.Fatalf("ambang versi 2 = %d", code)
	}
	if _, p, _ = dk.get(t, "/dinkes/peringatan?minggu="+per, nil); !strings.Contains(p, "kasus mencapai ambang") {
		t.Error("versi ambang yang baru berlaku besok tidak boleh dipakai untuk minggu lalu")
	}
	for _, user := range []string{"kapus1", "admin1", "gfk1", "labkesda1"} {
		if code, _, _ := masuk(t, srv, user).get(t, "/dinkes/peringatan", nil); code != http.StatusForbidden {
			t.Errorf("%s membuka peringatan dini = %d, want 403", user, code)
		}
	}
}

// TestDinkesBukaKunci: hanya Admin A-Dinkes (bidang admin) yang membuka kunci bulan terkunci, dengan alasan dan batas
// 1-7 hari; selama dibuka isian Puskesmas boleh diubah; tutup kembali mengunci lagi; semuanya tercatat di jejak.
func TestDinkesBukaKunci(t *testing.T) {
	srv := testServer(t)
	now := time.Now().In(loket.WIB)
	if now.Day() <= 5 {
		t.Skip("bulan lalu belum terkunci sistem sampai tanggal 5")
	}
	lalu := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, loket.WIB).Format("2006-01")
	buka := func(unit, bulan, alasan, hari string) url.Values {
		return url.Values{"unit": {unit}, "bulan": {bulan}, "alasan": {alasan}, "hari": {hari}}
	}
	sah := buka("pkm-mantangai", lalu, "Koreksi angka kunjungan atas permintaan Kapus", "3")
	isian := url.Values{"bulan": {lalu}, "b_I.7": {"3"}}
	kp := masuk(t, srv, "kapus1")
	if code, _ := kp.post(t, "/rme/laporan/formulir-10/isian", isian, nil); code != http.StatusConflict {
		t.Fatalf("isian bulan terkunci = %d, want 409", code)
	}
	for _, user := range []string{"dinkes1", "dinkes2", "kapus1", "admin1", "gfk1"} {
		if code, _ := masuk(t, srv, user).post(t, "/dinkes/tutup-buku/buka", sah, nil); code != http.StatusForbidden {
			t.Errorf("%s membuka kunci = %d, want 403", user, code)
		}
	}
	ad := masuk(t, srv, "admindinkes1")
	for nama, f := range map[string]url.Values{
		"alasan pendek":    buka("pkm-mantangai", lalu, "singkat", "3"),
		"hari nol":         buka("pkm-mantangai", lalu, sah.Get("alasan"), "0"),
		"hari delapan":     buka("pkm-mantangai", lalu, sah.Get("alasan"), "8"),
		"hari bukan angka": buka("pkm-mantangai", lalu, sah.Get("alasan"), "abc"),
		"unit asing":       buka("pkm-asing", lalu, sah.Get("alasan"), "3"),
		"bulan jauh":       buka("pkm-mantangai", "2000-01", sah.Get("alasan"), "3"),
	} {
		if code, _ := ad.post(t, "/dinkes/tutup-buku/buka", f, nil); code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d, want 422", nama, code)
		}
	}
	if code, _ := ad.post(t, "/dinkes/tutup-buku/buka", sah, nil); code != http.StatusSeeOther {
		t.Fatalf("buka kunci = %d, want 303", code)
	}
	if code, _ := ad.post(t, "/dinkes/tutup-buku/buka", sah, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("buka ganda = %d, want 422", code)
	}
	if code, _ := kp.post(t, "/rme/laporan/formulir-10/isian", isian, nil); code == http.StatusConflict {
		t.Error("selama dibuka, isian tidak boleh ditolak 409")
	}
	_, page, _ := ad.get(t, "/dinkes/tutup-buku?bulan="+lalu, nil)
	if !strings.Contains(page, "Dibuka sementara") || !strings.Contains(page, "Dikunci sistem") {
		t.Error("layar harus menampilkan Dibuka sementara dan status Dikunci sistem")
	}
	tutup := url.Values{"unit": {"pkm-mantangai"}, "bulan": {lalu}}
	if code, _ := ad.post(t, "/dinkes/tutup-buku/tutup-kembali", tutup, nil); code != http.StatusSeeOther {
		t.Fatalf("tutup kembali = %d, want 303", code)
	}
	if code, _ := kp.post(t, "/rme/laporan/formulir-10/isian", isian, nil); code != http.StatusConflict {
		t.Errorf("isian setelah ditutup kembali = %d, want 409", code)
	}
	if code, _ := ad.post(t, "/dinkes/tutup-buku/tutup-kembali", tutup, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("tutup kembali dua kali = %d, want 422", code)
	}
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	for _, aksi := range []string{"UNLOCK_REPORT_PERIOD", "DENIED UNLOCK_REPORT_PERIOD", "RELOCK_REPORT_PERIOD"} {
		if !strings.Contains(jejak, aksi) {
			t.Errorf("jejak harus memuat %s", aksi)
		}
	}
}
