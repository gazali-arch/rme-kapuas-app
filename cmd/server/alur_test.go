package main

import (
	"bytes"
	"context"
	"fmt"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
	"github.com/xuri/excelize/v2"
)

// TestPostgresAlurLengkapSatuPuskesmas adalah Fase 0 langkah 9: satu pasien baru melewati Loket, Poli, dan Kasir di
// Puskesmas Mantangai lewat layar yang sama dengan petugas, lalu server dinyalakan ulang dan semua data harus utuh.
func TestPostgresAlurLengkapSatuPuskesmas(t *testing.T) {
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
	nyalakan := func() *httptest.Server {
		h, err := newHandler(cfg, hasherUji{}, pool)
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(h)
		t.Cleanup(srv.Close)
		return srv
	}
	srv := nyalakan()
	vid, noKw := jalankanAlur(t, srv)

	// 5. Isi database.
	var status, bayar string
	var selesai bool
	if err := pool.QueryRow(ctx, `SELECT e.status, e.pembayaran->>'status', p.selesai
		FROM encounters e JOIN pemeriksaan p ON p.encounter_id = e.id
		WHERE e.id = $1 AND e.visited_at >= now() - interval '1 day'`, vid).Scan(&status, &bayar, &selesai); err != nil {
		t.Fatal(err)
	}
	if status != "SELESAI" || bayar != "LUNAS" || !selesai {
		t.Errorf("database: kunjungan %s, pembayaran %s, pemeriksaan selesai %v", status, bayar, selesai)
	}
	var tanpaPelaku int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs
		WHERE occurred_at >= now() - interval '1 day' AND action IN ('CREATE pasien', 'CREATE kunjungan', 'SIGN pemeriksaan', 'UPDATE pembayaran', 'CANCEL kuitansi')
		  AND (user_id IS NULL OR facility_id IS DISTINCT FROM 'pkm-mantangai')`).Scan(&tanpaPelaku); err != nil {
		t.Fatal(err)
	}
	if tanpaPelaku != 0 {
		t.Errorf("%d jejak aksi alur tanpa akun atau Puskesmas", tanpaPelaku)
	}

	// 6. Server dinyalakan ulang: semua data dibaca kembali dari database.
	srv2 := nyalakan()
	dokter2 := masuk(t, srv2, "dokter1")
	_, periksa, _ := dokter2.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"Batuk pilek 3 hari", "J06.9", "Paracetamol"} {
		if !strings.Contains(periksa, want) {
			t.Errorf("setelah mulai ulang, pemeriksaan tanpa %q", want)
		}
	}
	loket2 := masuk(t, srv2, "loket1")
	if _, kw2, _ := loket2.get(t, "/rme/loket/kuitansi/"+vid, nil); !strings.Contains(kw2, noKw) {
		t.Errorf("setelah mulai ulang, kuitansi %s hilang", noKw)
	}
	if _, admin, _ := masuk(t, srv2, "admin1").get(t, "/rme/admin/jejak", nil); !strings.Contains(admin, "SIGN pemeriksaan") || !strings.Contains(admin, "dokter1") {
		t.Error("jejak alur tidak tampil di Administrasi setelah mulai ulang")
	}
}

// jalankanAlur memerankan Loket, dokter, dan kasir untuk satu pasien baru. Mengembalikan ID kunjungan dan nomor kuitansi.
func jalankanAlur(t *testing.T, srv *httptest.Server) (vid, noKw string) {
	t.Helper()
	lokasi := func(h http.Header) string { return h.Get("Location") }

	// 1. Loket: pasien baru (data dummy).
	loket := masuk(t, srv, "loket1")
	code, body, h := loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/pasien-baru", url.Values{
		"nama": {"Pasien Alur Dummy"}, "jk": {"P"}, "tempat_lahir": {"Mantangai"}, "tgl_lahir": {"1991-05-17"},
		"nik": {"9999000000007777"}, "alamat": {"Jl. Contoh Alur No. 1"}, "desa": {"Mantangai Hilir"},
	}, nil)
	m := regexp.MustCompile(`^/rme/loket/daftar/(P-\d+)$`).FindStringSubmatch(lokasi(h))
	if code != http.StatusSeeOther || m == nil {
		t.Fatalf("pasien baru = %d ke %q: %.300s", code, lokasi(h), body)
	}
	pid := m[1]

	// 2. Loket: daftar ke Poli Umum, penjamin Umum.
	code, body, h = loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/daftar/"+pid, url.Values{
		"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"},
	}, nil)
	m = regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(lokasi(h))
	if code != http.StatusSeeOther || m == nil {
		t.Fatalf("daftar kunjungan = %d ke %q: %.300s", code, lokasi(h), body)
	}
	vid = m[1]

	// 3. Poli: dokter memeriksa, mendiagnosis, meresepkan, lalu menyelesaikan.
	dokter := masuk(t, srv, "dokter1")
	auto := map[string]string{"X-Autosave": "1"}
	langkah := []struct {
		path string
		form url.Values
		hdr  map[string]string
		want int
	}{
		{"/rme/poli/" + vid + "/mulai", nil, nil, http.StatusSeeOther},
		{"/rme/poli/" + vid + "/simpan/anamnesis", url.Values{"keluhan_utama": {"Batuk pilek 3 hari"}}, auto, http.StatusOK},
		{"/rme/poli/" + vid + "/simpan/fisik", url.Values{"td_sis": {"120"}, "td_dia": {"80"}, "suhu": {"37.8"}, "nadi": {"88"}}, auto, http.StatusOK},
		{"/rme/poli/" + vid + "/dx", url.Values{"kode": {"J06.9"}}, nil, http.StatusSeeOther},
		{"/rme/poli/" + vid + "/resep", url.Values{"kfa": {"92001092"}}, nil, http.StatusSeeOther},
		{"/rme/poli/" + vid + "/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil, http.StatusUnprocessableEntity}, // resep tanpa dosis/jumlah
		{"/rme/poli/" + vid + "/resep/0/ubah", url.Values{"dosis": {"3 x 1 tablet"}, "aturan": {"Sesudah makan"}, "jumlah": {"10"}}, nil, http.StatusSeeOther},
		{"/rme/poli/" + vid + "/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil, http.StatusSeeOther},
	}
	for _, l := range langkah {
		if code, body := dokter.post(t, l.path, l.form, l.hdr); code != l.want {
			t.Fatalf("POST %s = %d, want %d: %.300s", l.path, code, l.want, body)
		}
	}

	// 4. Kasir: tambah tindakan, bayar tunai, cetak kuitansi.
	if code, body := loket.post(t, "/rme/loket/kasir/"+vid+"/item", url.Values{"kode": {"A.3"}, "qty": {"1"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("tambah rincian = %d: %.300s", code, body)
	}
	if code, body := loket.post(t, "/rme/loket/kasir/"+vid+"/bayar", url.Values{"metode": {"Tunai"}, "usulan": {"tanpa"}, "alasan": {"LAINNYA"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("bayar = %d: %.300s", code, body)
	}
	_, kw, _ := loket.get(t, "/rme/loket/kuitansi/"+vid, nil)
	noLama := regexp.MustCompile(`KW/MANTANGAI/\d{4}/\d{2}/\d{4}`).FindString(kw)
	if noLama == "" {
		t.Fatal("kuitansi tanpa nomor")
	}
	alasan := "Kasir salah memilih rincian tarif"
	if code, body := dokter.post(t, "/rme/loket/kasir/"+vid+"/batal", url.Values{"alasan": {alasan}, "konfirmasi": {"ya"}}, nil); code != http.StatusForbidden {
		t.Errorf("dokter membatalkan kuitansi = %d, want 403: %.300s", code, body)
	}
	if code, body := loket.post(t, "/rme/loket/kasir/"+vid+"/batal", url.Values{"alasan": {alasan}, "konfirmasi": {"ya"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("batalkan kuitansi = %d: %.300s", code, body)
	}
	if code, body, _ := loket.get(t, "/rme/loket/kuitansi/"+vid, nil); code != http.StatusNotFound {
		t.Fatalf("kuitansi batal dapat dicetak = %d: %.300s", code, body)
	}
	_, detailBatal, _ := loket.get(t, "/rme/loket/kasir/"+vid, nil)
	if !strings.Contains(detailBatal, noLama) || !strings.Contains(detailBatal, alasan) || !strings.Contains(detailBatal, "Riwayat kuitansi dibatalkan") {
		t.Fatal("halaman kasir tidak menampilkan kuitansi batal beserta alasan")
	}
	if code, body := loket.post(t, "/rme/loket/kasir/"+vid+"/item/1/hapus", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("perbaiki rincian batal = %d: %.300s", code, body)
	}
	if code, body := loket.post(t, "/rme/loket/kasir/"+vid+"/bayar", url.Values{"metode": {"Tunai"}, "usulan": {"tanpa"}, "alasan": {"LAINNYA"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("bayar ulang = %d: %.300s", code, body)
	}
	_, kw, _ = loket.get(t, "/rme/loket/kuitansi/"+vid, nil)
	noKw = regexp.MustCompile(`KW/MANTANGAI/\d{4}/\d{2}/\d{4}`).FindString(kw)
	if noKw == "" || noKw == noLama {
		t.Fatalf("kuitansi setelah bayar ulang = %q, want nomor baru setelah %q", noKw, noLama)
	}
	// Loket tidak boleh membuka isi pemeriksaan (AGENTS 3.2).
	if code, _, _ := loket.get(t, "/rme/poli/periksa/"+vid, nil); code != http.StatusForbidden {
		t.Errorf("loket membuka pemeriksaan = %d, want 403", code)
	}

	return vid, noKw
}

// TestAlurLengkapSatuPuskesmas menjalankan alur yang sama tanpa database (data di memori).
func TestAlurLengkapSatuPuskesmas(t *testing.T) {
	srv := testServer(t)
	vid, noKw := jalankanAlur(t, srv)
	if vid == "" || noKw == "" {
		t.Fatal("alur tidak menghasilkan kunjungan dan kuitansi")
	}
}

func TestRekapHarianKasirXLSXPrivasiTanggalDanIzin(t *testing.T) {
	srv := testServer(t)
	loket := masuk(t, srv, "loket1")
	_, kasirPage, _ := loket.get(t, "/rme/loket/kasir", nil)
	if !strings.Contains(kasirPage, `href="/rme/loket/kasir/rekap"`) || !strings.Contains(kasirPage, "Rekap harian") {
		t.Fatal("tautan rekap harian tidak tampil pada halaman kasir")
	}
	_, pasien, _ := loket.get(t, "/rme/loket/pasien/P-0008", nil)
	if !strings.Contains(pasien, "Paulus Dummy") {
		t.Fatal("data demo untuk uji privasi tidak ditemukan")
	}
	noRM := regexp.MustCompile(`RM-\d{6}`).FindString(pasien)
	if noRM == "" {
		t.Fatal("No. RM pasien demo tidak ditemukan untuk pemeriksaan privasi")
	}
	code, _, h := loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{
		"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"},
	}, nil)
	match := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if code != http.StatusSeeOther || match == nil {
		t.Fatalf("kunjungan Paulus Dummy = %d ke %q", code, h.Get("Location"))
	}
	if code, body := loket.post(t, "/rme/loket/kasir/"+match[1]+"/bayar", url.Values{"metode": {"Tunai"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("pembayaran Paulus Dummy = %d: %s", code, body)
	}
	_, kuitansiAwal, _ := loket.get(t, "/rme/loket/kuitansi/"+match[1], nil)
	noLama := regexp.MustCompile(`KW/MANTANGAI/\d{4}/\d{2}/\d{4}`).FindString(kuitansiAwal)
	alasanBatal := "Salah rincian saat menerima pembayaran"
	if code, body := loket.post(t, "/rme/loket/kasir/"+match[1]+"/batal", url.Values{
		"alasan": {alasanBatal}, "konfirmasi": {"ya"},
	}, nil); code != http.StatusSeeOther {
		t.Fatalf("pembatalan kuitansi rekap = %d: %s", code, body)
	}
	if code, _, _ := loket.get(t, "/rme/loket/kuitansi/"+match[1], nil); code != http.StatusNotFound {
		t.Fatalf("kuitansi batal masih dapat dicetak = %d, want 404", code)
	}
	if code, body := loket.post(t, "/rme/loket/kasir/"+match[1]+"/bayar", url.Values{"metode": {"Tunai"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("pembayaran ulang rekap = %d: %s", code, body)
	}
	_, kuitansiBaru, _ := loket.get(t, "/rme/loket/kuitansi/"+match[1], nil)
	noBaru := regexp.MustCompile(`KW/MANTANGAI/\d{4}/\d{2}/\d{4}`).FindString(kuitansiBaru)
	if noLama == "" || noBaru == "" || noLama == noBaru {
		t.Fatalf("nomor kuitansi lama/baru = %q/%q", noLama, noBaru)
	}

	wib := time.FixedZone("WIB", 7*60*60)
	today := time.Now().In(wib).Format("2006-01-02")
	_, page, _ := loket.get(t, "/rme/loket/kasir/rekap?tanggal="+today, nil)
	if strings.Contains(page, "Paulus Dummy") || strings.Contains(page, noRM) {
		t.Fatal("halaman rekap membocorkan nama atau No. RM pasien")
	}
	if !strings.Contains(page, "Rekap retribusi harian") || !strings.Contains(page, "Total penerimaan LUNAS") ||
		!strings.Contains(page, "Kuitansi dibatalkan") || !strings.Contains(page, noLama) || !strings.Contains(page, alasanBatal) {
		t.Fatal("halaman rekap tidak menampilkan ringkasan penerimaan")
	}

	code, body, headers := loket.get(t, "/rme/loket/kasir/rekap.xlsx?tanggal="+today, nil)
	if code != http.StatusOK {
		t.Fatalf("unduh rekap XLSX = %d: %.300s", code, body)
	}
	if !strings.Contains(headers.Get("Content-Type"), "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet") ||
		headers.Get("Cache-Control") != "no-store" ||
		headers.Get("Content-Disposition") != `attachment; filename="rekap-retribusi-pkm-mantangai-`+today+`.xlsx"` {
		t.Errorf("header XLSX tidak sesuai: %v", headers)
	}
	wb, err := excelize.OpenReader(bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatalf("excelize gagal membuka rekap: %v", err)
	}
	defer func() { _ = wb.Close() }()
	wantSheets := []string{"Ringkasan", "Per tarif", "Kuitansi", "Batal"}
	sheets := wb.GetSheetList()
	if strings.Join(sheets, "|") != strings.Join(wantSheets, "|") {
		t.Fatalf("sheet = %v, want %v", sheets, wantSheets)
	}
	for _, sheet := range sheets {
		rows, err := wb.GetRows(sheet)
		if err != nil {
			t.Fatalf("baca sheet %s: %v", sheet, err)
		}
		for _, row := range rows {
			for _, cell := range row {
				if strings.Contains(cell, "Paulus Dummy") || strings.Contains(cell, noRM) {
					t.Fatalf("sheet %s membocorkan identitas pasien", sheet)
				}
			}
		}
	}
	batalRows, err := wb.GetRows("Batal")
	if err != nil {
		t.Fatalf("baca sheet Batal: %v", err)
	}
	if len(batalRows) < 2 || batalRows[1][0] != noLama || batalRows[1][3] != alasanBatal {
		t.Fatalf("data sheet Batal = %v, want kuitansi %s dan alasan", batalRows, noLama)
	}
	_, auditPage, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	if !strings.Contains(auditPage, "EXPORT_DATA rekap retribusi") || !strings.Contains(auditPage, "pkm-mantangai "+today) ||
		!strings.Contains(auditPage, "CANCEL kuitansi") || !strings.Contains(auditPage, noLama) {
		t.Error("audit unduhan rekap atau pembatalan tidak mencatat aksi dan target")
	}

	for _, tc := range []struct {
		tanggal string
		pesan   string
	}{
		{time.Now().In(wib).AddDate(0, 0, 1).Format("2006-01-02"), "Tanggal masa depan"},
		{time.Now().In(wib).AddDate(0, 0, -32).Format("2006-01-02"), "31 hari terakhir"},
	} {
		code, body, _ := loket.get(t, "/rme/loket/kasir/rekap?tanggal="+tc.tanggal, nil)
		if code != http.StatusBadRequest || !strings.Contains(body, tc.pesan) {
			t.Errorf("tanggal %s = %d, want 400 dan pesan %q", tc.tanggal, code, tc.pesan)
		}
		code, body, _ = loket.get(t, "/rme/loket/kasir/rekap.xlsx?tanggal="+tc.tanggal, nil)
		if code != http.StatusBadRequest || !strings.Contains(body, tc.pesan) {
			t.Errorf("XLSX tanggal %s = %d, want 400 dan pesan %q", tc.tanggal, code, tc.pesan)
		}
	}

	for _, user := range []string{"dokter1", "apoteker1"} {
		klien := masuk(t, srv, user)
		for _, path := range []string{
			"/rme/loket/kasir/rekap?tanggal=" + today,
			"/rme/loket/kasir/rekap.xlsx?tanggal=" + today,
		} {
			if code, _, _ := klien.get(t, path, nil); code != http.StatusForbidden {
				t.Errorf("%s membuka %s = %d, want 403", user, path, code)
			}
		}
	}
}

// TestKunjunganSehatImunisasi: pasien didaftarkan ke Layanan Sehat; perawat memakai layar ringkas tanpa diagnosis,
// dan imunisasi tidak dapat diselesaikan tanpa batch dan tanggal kedaluwarsa yang masih berlaku.
func TestKunjunganSehatImunisasi(t *testing.T) {
	srv := testServer(t)
	loket := masuk(t, srv, "loket1")
	_, _, h := loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/daftar/P-0002", url.Values{
		"poli": {"SEHAT|Ns. Contoh E"}, "penjamin": {"UMUM"}, "jenis": {"Sehat"}, "lanjut": {"1"},
	}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar Layanan Sehat gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	p := masuk(t, srv, "perawat1")
	if code, _ := p.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("mulai = %d", code)
	}
	_, page, _ := p.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "Kunjungan Sehat") || strings.Contains(page, "Diagnosis ICD-10") {
		t.Fatal("layanan sehat harus memakai layar ringkas tanpa diagnosis")
	}
	if code, _ := p.post(t, "/rme/poli/"+vid+"/selesai", nil, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("selesai tanpa layanan = %d, want 422", code)
	}
	auto := map[string]string{"X-Autosave": "1"}
	isian := url.Values{"layanan": {"imunisasi"}, "bb": {"9.5"}, "tb": {"76"}, "imun_vaksin": {"MR"}, "imun_batch": {"MR-26-118"}, "imun_ed": {"2020-01-31"}}
	code, body := p.post(t, "/rme/poli/"+vid+"/simpan/sehat", isian, auto)
	if code != http.StatusOK || !strings.Contains(body, "kedaluwarsa") {
		t.Fatalf("simpan otomatis vaksin kedaluwarsa = %d: %s", code, body)
	}
	if code, page := p.post(t, "/rme/poli/"+vid+"/selesai", nil, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "kedaluwarsa") {
		t.Errorf("selesai dengan vaksin kedaluwarsa = %d, want 422", code)
	}
	isian.Set("imun_ed", "2099-12-31")
	if code, _ := p.post(t, "/rme/poli/"+vid+"/simpan/sehat", isian, auto); code != http.StatusOK {
		t.Fatalf("simpan = %d", code)
	}
	if code, _ := p.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai kunjungan sehat = %d", code)
	}
	_, page, _ = p.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "terkunci") || !strings.Contains(page, "MR-26-118") {
		t.Error("setelah selesai halaman terkunci dan isian tetap tampil")
	}
}

// TestKunjunganCKGDewasa: peserta lansia CKG; TD dan GDS tinggi wajib diukur ulang, hasil terklasifikasi, dan
// hasil tidak normal dapat dialihkan ke Poli Umum dalam satu klik.
func TestKunjunganCKGDewasa(t *testing.T) {
	srv := testServer(t)
	loket := masuk(t, srv, "loket1")
	_, _, h := loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/daftar/P-0004", url.Values{
		"poli": {"SEHAT|Ns. Contoh E"}, "penjamin": {"BPJS"}, "setuju": {"PASIEN_TERTULIS"}, "jenis": {"CKG"}, "lanjut": {"1"},
	}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar CKG gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	p := masuk(t, srv, "perawat1")
	if code, _ := p.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("mulai = %d", code)
	}
	auto := map[string]string{"X-Autosave": "1"}
	isian := url.Values{"tb": {"165"}, "bb": {"80"}, "lp": {"95"}, "td_sis": {"152"}, "td_dia": {"96"}, "gds": {"250"}, "hb": {"13,1"},
		"mata": {"Normal"}, "telinga": {"Normal"}, "gigi": {"Tidak normal"}, "kulit": {"Normal"}}
	if code, body := p.post(t, "/rme/poli/"+vid+"/simpan/ckg", isian, auto); code != http.StatusOK {
		t.Fatalf("simpan CKG = %d: %s", code, body)
	}
	_, page, _ := p.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"Cek Kesehatan Gratis (lansia)", "Sistolik ulang", "GDS ulang", "Obesitas I", "Obesitas sentral", "Alihkan ke dokter"} {
		if !strings.Contains(page, want) {
			t.Errorf("layar CKG tanpa %q", want)
		}
	}
	if code, page := p.post(t, "/rme/poli/"+vid+"/selesai", nil, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "ukur ulang") {
		t.Errorf("selesai tanpa pengukuran ulang = %d, want 422", code)
	}
	isian.Set("td_sis2", "148")
	isian.Set("td_dia2", "94")
	isian.Set("gds2", "230")
	if code, _ := p.post(t, "/rme/poli/"+vid+"/simpan/ckg", isian, auto); code != http.StatusOK {
		t.Fatal("simpan ulang gagal")
	}
	_, page, _ = p.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"Hipertensi derajat 1", "150/95 mmHg (rerata 2 pengukuran)", "Diabetes melitus"} {
		if !strings.Contains(page, want) {
			t.Errorf("hasil tanpa %q", want)
		}
	}
	if code, _ := p.post(t, "/rme/poli/"+vid+"/alihkan", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("alihkan = %d", code)
	}
	_, page, _ = p.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "Sudah dialihkan ke Poli Umum") {
		t.Error("status pengalihan tidak tampil")
	}
	_, antre, _ := masuk(t, srv, "dokter1").get(t, "/rme/poli?poli=UMUM", nil)
	if !strings.Contains(antre, "Ahmad Fauzi Dummy") {
		t.Error("peserta yang dialihkan harus masuk antrean Poli Umum")
	}
	if code, _ := p.post(t, "/rme/poli/"+vid+"/alihkan", nil, nil); code != http.StatusSeeOther {
		t.Errorf("alihkan kedua tidak boleh membuat kunjungan ganda (= %d)", code)
	}
	// Lansia: skrining geriatri wajib sebelum selesai.
	if code, page := p.post(t, "/rme/poli/"+vid+"/selesai", nil, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "SKILAS belum dijawab") {
		t.Errorf("selesai tanpa geriatri = %d, want 422", code)
	}
	geri := url.Values{"kog_orientasi": {"Tidak"}, "kog_ulang": {"Tidak"}, "mob_kursi": {"Tidak"}, "gizi_bb": {"Tidak"}, "gizi_nafsu": {"Tidak"},
		"gizi_lila": {"Tidak"}, "lihat_masalah": {"Tidak"}, "lihat_jari": {"Ya"}, "dengar_bisik": {"Ya"}, "dep_sedih": {"Tidak"}, "dep_minat": {"Tidak"},
		"aks_bab": {"2"}, "aks_bak": {"2"}, "aks_bersih": {"1"}, "aks_wc": {"2"}, "aks_makan": {"2"}, "aks_pindah": {"3"}, "aks_jalan": {"2"},
		"aks_pakaian": {"2"}, "aks_tangga": {"1"}, "aks_mandi": {"1"}}
	if code, body := p.post(t, "/rme/poli/"+vid+"/simpan/geriatri", geri, auto); code != http.StatusOK {
		t.Fatalf("simpan geriatri = %d: %s", code, body)
	}
	_, page, _ = p.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"Skor AKS <strong class=\"mono\">18</strong>", "Ketergantungan ringan", "Keterbatasan mobilisasi", "Short Physical Performance Battery"} {
		if !strings.Contains(page, want) {
			t.Errorf("hasil geriatri tanpa %q", want)
		}
	}
	if !strings.Contains(page, "Hipertensi derajat 1") {
		t.Error("menyimpan geriatri tidak boleh menghapus isian CKG lain")
	}
	if code, _ := p.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Errorf("selesai CKG = %d", code)
	}
	// Hasil tidak normal: Surat Keterangan Sehat tidak diterbitkan.
	if _, page, _ := p.get(t, "/rme/poli/periksa/"+vid, nil); strings.Contains(page, "/surat-sehat") {
		t.Error("CKG dengan hasil tidak normal tidak boleh menawarkan Surat Keterangan Sehat")
	}
	if code, _, h := p.do(t, p.tahan, http.MethodGet, "/rme/poli/periksa/"+vid+"/surat-sehat", nil, nil); code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "pdf=syarat") {
		t.Errorf("surat sehat untuk hasil tidak normal = %d %q", code, h.Get("Location"))
	}
}

// TestKunjunganCKGBalita: balita contoh 30 bulan memakai paket balita; status gizi dinilai dari tabel Permenkes
// 2/2020, Hb dan GDS wajib pada usia 2 tahun, dan pemeriksaan pilihan sesuai umur.
func TestKunjunganCKGBalita(t *testing.T) {
	srv := testServer(t)
	loket := masuk(t, srv, "loket1")
	_, _, h := loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/daftar/P-0011", url.Values{
		"poli": {"SEHAT|Ns. Contoh E"}, "penjamin": {"BPJS"}, "setuju": {"PASIEN_TERTULIS"}, "jenis": {"CKG"}, "lanjut": {"1"},
	}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar CKG balita gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	p := masuk(t, srv, "perawat1")
	// Pilihan poli menampilkan jumlah pasien aktif; poli yang dipilih diingat saat antrean dibuka lagi.
	if _, antre, _ := p.get(t, "/rme/poli?poli=SEHAT", nil); !strings.Contains(antre, "Aisyah Balita Dummy") ||
		!strings.Contains(antre, `Layanan Sehat dan CKG <span class="lk-num"`) {
		t.Error("antrean Layanan Sehat dan CKG harus menampilkan pasien dan jumlahnya")
	}
	if _, antre, _ := p.get(t, "/rme/poli", nil); !strings.Contains(antre, "Aisyah Balita Dummy") {
		t.Error("antrean tanpa pilihan harus membuka poli terakhir yang dipilih")
	}
	if code, _ := p.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("mulai = %d", code)
	}
	_, page, _ := p.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"(balita dan anak prasekolah)", "30</span> bulan", "Pupil putih", "Hb dan GDS wajib diperiksa"} {
		if !strings.Contains(strings.ToLower(page), strings.ToLower(want)) {
			t.Errorf("layar CKG balita tanpa %q", want)
		}
	}
	if strings.Contains(page, "tes E tumbling") || strings.Contains(page, "Lingkar perut") {
		t.Error("usia 2 tahun tidak memakai tes E dan tidak mengukur lingkar perut")
	}
	auto := map[string]string{"X-Autosave": "1"}
	// Perempuan 30 bulan: BB/U -2 SD 10,0 kg; TB 85 cm berdiri.
	isian := url.Values{"bb": {"9,5"}, "tb": {"85"}, "cara_ukur": {"Berdiri"}, "lk": {"47"}, "kpsp_ya": {"8"}, "hb": {"10,5"}}
	if code, body := p.post(t, "/rme/poli/"+vid+"/simpan/ckg_balita", isian, auto); code != http.StatusOK {
		t.Fatalf("simpan CKG balita = %d: %s", code, body)
	}
	_, page, _ = p.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"Berat badan kurang", "Meragukan", "Anemia", "Perlu pemeriksaan TB", "Permenkes 2/2020", "Alihkan ke dokter"} {
		if !strings.Contains(page, want) {
			t.Errorf("hasil CKG balita tanpa %q", want)
		}
	}
	if code, page := p.post(t, "/rme/poli/"+vid+"/selesai", nil, nil); code != http.StatusUnprocessableEntity ||
		!strings.Contains(page, "Gula darah sewaktu wajib") || !strings.Contains(page, "Tes daya dengar (TDD) belum diisi") {
		t.Errorf("selesai tanpa GDS dan TDD = %d, want 422", code)
	}
	for k, v := range map[string]string{"gds": "95", "lk_status": "Normal", "tdd": "Sesuai umur", "telinga_infeksi": "Tidak ada",
		"telinga_serumen": "Tidak ada", "mata_pupil": "Normal", "gigi_karies": "Ada karies", "tb_risiko": "Tidak ada gejala dan faktor risiko",
		"kusta": "Tidak ada", "skabies": "Tidak ada", "frambusia": "Tidak ada"} {
		isian.Set(k, v)
	}
	if code, _ := p.post(t, "/rme/poli/"+vid+"/simpan/ckg_balita", isian, auto); code != http.StatusOK {
		t.Fatal("simpan ulang gagal")
	}
	if code, page := p.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Errorf("selesai CKG balita = %d: %s", code, page)
	}
	_, page, _ = p.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "terkunci") || !strings.Contains(page, "Ada karies") {
		t.Error("setelah selesai halaman terkunci dan hasil tetap tampil")
	}
}

// TestKunjunganCKGSekolah: peserta usia 13 tahun (SMP kelas 7) memakai paket CKG Sekolah (KMK 770/2025);
// Hb dan GDS wajib, status gizi memakai IMT/U 5–18 tahun, dan hasil tidak normal dapat dialihkan ke Poli Umum.
func TestKunjunganCKGSekolah(t *testing.T) {
	srv := testServer(t)
	loket := masuk(t, srv, "loket1")
	tglLahir13 := time.Now().AddDate(-13, -1, 0).Format("2006-01-02")
	_, _, h := loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/pasien-baru", url.Values{
		"nama": {"Raka Siswa Dummy"}, "jk": {"L"}, "tempat_lahir": {"Kuala Kapuas"}, "tgl_lahir": {tglLahir13},
		"nik": {"9999000000008888"}, "alamat": {"Jl. Contoh Sekolah No. 1"}, "desa": {"Mantangai Hilir"},
	}, nil)
	mp := regexp.MustCompile(`^/rme/loket/daftar/(P-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if mp == nil {
		t.Fatalf("daftar pasien siswa gagal: %q", h.Get("Location"))
	}
	_, _, h = loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/daftar/"+mp[1], url.Values{
		"poli": {"SEHAT|Ns. Contoh E"}, "penjamin": {"UMUM"}, "jenis": {"CKG"}, "lanjut": {"1"},
	}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar CKG sekolah gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	p := masuk(t, srv, "perawat1")
	if code, _ := p.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("mulai = %d", code)
	}
	_, page, _ := p.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"SMP/MTs (13–15 tahun)", "Pemeriksaan CKG anak usia sekolah dan remaja", "Hb wajib diperiksa", "KMK HK.01.07/MENKES/770/2025"} {
		if !strings.Contains(page, want) {
			t.Errorf("layar CKG sekolah tanpa %q", want)
		}
	}
	if strings.Contains(page, "keluhan, tanda, dan gejala DM") || strings.Contains(page, "imunisasi_hpv") {
		t.Error("usia 13 tahun L tidak memakai skrining gejala DM maupun HPV putri")
	}

	auto := map[string]string{"X-Autosave": "1"}
	isian := url.Values{"bb": {"57"}, "tb": {"150"}, "td_sis": {"132"}, "td_dia": {"84"}, "hb": {"11,2"}}
	if code, body := p.post(t, "/rme/poli/"+vid+"/simpan/ckg_sekolah", isian, auto); code != http.StatusOK {
		t.Fatalf("simpan CKG sekolah = %d: %s", code, body)
	}
	_, page, _ = p.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"Obesitas", "Hipertensi tingkat 1", "Anemia ringan", "Perlu pemeriksaan darah lengkap", "Perlu pemeriksaan GDS", "Alihkan ke dokter"} {
		if !strings.Contains(page, want) {
			t.Errorf("hasil CKG sekolah tanpa %q", want)
		}
	}
	if code, page := p.post(t, "/rme/poli/"+vid+"/selesai", nil, nil); code != http.StatusUnprocessableEntity ||
		!strings.Contains(page, "Gula darah sewaktu wajib") || !strings.Contains(page, "Telinga: tes tajam pendengaran") {
		t.Errorf("selesai tanpa GDS dan pemeriksaan wajib = %d, want 422", code)
	}

	for k, v := range map[string]string{
		"gds": "145", "telinga_dengar": "Dapat mengulang kata ≥80% (minimal 4 dari 5)",
		"telinga_serumen": "Tidak ada serumen impaksi", "telinga_infeksi": "Tidak ada infeksi telinga",
		"mata_luar": "Mata sehat", "mata_visus": "Normal (visus 6/6 - 6/9)",
		"gigi_karies": "Karies", "tb_skrining": "Tidak terdapat tanda, gejala dan kontak erat TB",
	} {
		isian.Set(k, v)
	}
	if code, _ := p.post(t, "/rme/poli/"+vid+"/simpan/ckg_sekolah", isian, auto); code != http.StatusOK {
		t.Fatal("simpan ulang CKG sekolah gagal")
	}
	if code, page := p.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Errorf("selesai CKG sekolah = %d: %s", code, page)
	}
	_, page, _ = p.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "terkunci") || !strings.Contains(page, "Pre-Diabetes") {
		t.Error("setelah selesai halaman terkunci dan hasil tetap tampil")
	}
}

// TestMasterPasien: Loket menelusuri pasien wilayah kerja dengan sebagian nama; NIK tetap disamarkan; peran klinis
// tidak membuka daftar ini.
func TestMasterPasien(t *testing.T) {
	srv := testServer(t)
	loket := masuk(t, srv, "loket1")
	code, page, _ := loket.get(t, "/rme/loket/pasien?nama=aisyah", nil)
	if code != http.StatusOK {
		t.Fatalf("master pasien = %d", code)
	}
	for _, want := range []string{"Master pasien", "Aisyah Balita Dummy", "999900********11", "Daftarkan"} {
		if !strings.Contains(page, want) {
			t.Errorf("master pasien tanpa %q", want)
		}
	}
	if strings.Contains(page, "9999000000000011") {
		t.Error("NIK lengkap tidak boleh tampil di daftar")
	}
	if strings.Contains(page, "Siti Aminah Dummy") {
		t.Error("saringan nama tidak diterapkan")
	}
	if code, _, _ := masuk(t, srv, "perawat1").get(t, "/rme/loket/pasien", nil); code != http.StatusForbidden {
		t.Errorf("perawat membuka master pasien = %d, want 403", code)
	}
}

func TestLayarTVAntreanPrivasiDanIzin(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")

	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{
		"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"},
	}, nil)
	match := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if match == nil {
		t.Fatalf("pendaftaran Paulus gagal: %q", h.Get("Location"))
	}
	vid := match[1]

	_, _, h = lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0009", url.Values{
		"poli": {"UMUM|dr. Contoh B"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"},
	}, nil)
	extraMatch := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if extraMatch == nil {
		t.Fatalf("pendaftaran antrean tambahan gagal: %q", h.Get("Location"))
	}
	_, extraTicket, _ := lk.get(t, "/rme/loket/tiket/"+extraMatch[1], nil)
	extraNumber := regexp.MustCompile(`U-\d+`).FindString(extraTicket)
	if extraNumber == "" {
		t.Fatal("nomor antrean tambahan tidak ditemukan")
	}

	assertPrivasiTV := func(body string) {
		t.Helper()
		for _, forbidden := range []string{
			"Paulus Dummy", "Marlina Dummy", "Siti Aminah Dummy", "Budi Santoso Dummy", "Ahmad Fauzi Dummy",
			"Dewi Lestari Dummy", "Yohanes Dummy", "Norhayati Dummy", "Hendra Dummy", "Aisyah Balita Dummy",
			"9999", "RM-", "J06.9", "dr. Contoh A", "dr. Contoh B", "Ns. Contoh E", "dr. Jaga Contoh",
		} {
			if strings.Contains(body, forbidden) {
				t.Errorf("layar TV membocorkan %q", forbidden)
			}
		}
	}
	pageStatus, page, _ := lk.get(t, "/rme/loket/tv", nil)
	if pageStatus != http.StatusOK {
		t.Fatalf("GET layar TV = %d: %.300s", pageStatus, page)
	}
	fragmentStatus, fragment, _ := lk.get(t, "/rme/loket/tv/isi", nil)
	if fragmentStatus != http.StatusOK {
		t.Fatalf("GET isi layar TV = %d: %.300s", fragmentStatus, fragment)
	}
	queryStatus, queryPage, _ := lk.get(t, "/rme/loket/tv?u=pkm-palingkau", nil)
	if queryStatus != http.StatusOK || !strings.Contains(queryPage, "Puskesmas Mantangai") || strings.Contains(queryPage, "Puskesmas Palingkau") {
		t.Error("unit layar TV harus mengikuti sesi, bukan parameter URL")
	}
	for _, body := range []string{page, fragment} {
		assertPrivasiTV(body)
		for _, want := range []string{"Poli Umum", "Berikutnya", "P***** D*****"} {
			if !strings.Contains(body, want) {
				t.Errorf("layar TV tidak memuat %q", want)
			}
		}
	}
	umumSection := regexp.MustCompile(`(?s)<section class="tv-poli" aria-label="Poli Umum">(.*?)</section>`).FindStringSubmatch(fragment)
	if umumSection == nil {
		tags := regexp.MustCompile(`<section[^>]*>`).FindAllString(fragment, -1)
		t.Fatalf("bagian Poli Umum tidak ditemukan di layar TV; bagian: %q", tags)
	}
	paulusMatch := regexp.MustCompile(`<span class="tv-next-number">(U-\d+)</span><span class="tv-next-name">P\*{5} D\*{5}</span>`).FindStringSubmatch(umumSection[1])
	if paulusMatch == nil {
		t.Fatal("antrean Paulus tidak tampil sebagai nama tersamar di bagian Berikutnya")
	}
	paulusNumber := paulusMatch[1]
	nextCount := strings.Count(umumSection[1], `class="tv-next-number"`)
	if nextCount != 3 || strings.Contains(umumSection[1], extraNumber) {
		t.Errorf("daftar berikutnya Poli Umum = %d item, nomor tambahan tampil=%v; want 3 item berurutan: %s", nextCount, strings.Contains(umumSection[1], extraNumber), umumSection[1])
	}
	for _, want := range []string{`hx-get="/rme/loket/tv/isi"`, `hx-trigger="every 10s"`, `hx-swap="innerHTML"`, `<meta http-equiv="refresh" content="60">`} {
		if !strings.Contains(page, want) {
			t.Errorf("halaman TV tanpa %q", want)
		}
	}

	ugd := masuk(t, srv, "loket1")
	_, _, h = ugd.do(t, ugd.tahan, http.MethodPost, "/rme/loket/daftar/P-0005", url.Values{
		"poli": {"UGD|dr. Jaga Contoh"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"},
	}, nil)
	ugdMatch := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if ugdMatch == nil {
		t.Fatalf("pendaftaran UGD gagal: %q", h.Get("Location"))
	}
	_, ugdTicket, _ := ugd.get(t, "/rme/loket/tiket/"+ugdMatch[1], nil)
	ugdNumber := regexp.MustCompile(`D-\d+`).FindString(ugdTicket)
	if ugdNumber == "" {
		t.Fatal("nomor antrean UGD tidak ditemukan")
	}
	_, fragment, _ = lk.get(t, "/rme/loket/tv/isi", nil)
	assertPrivasiTV(fragment)
	if strings.Contains(fragment, "UGD") || strings.Contains(fragment, ugdNumber) {
		t.Error("antrean UGD tampil pada layar TV")
	}

	dok := masuk(t, srv, "dokter1")
	if code, body := dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("dokter memulai pemeriksaan = %d: %.300s", code, body)
	}
	fragmentStatus, fragment, _ = lk.get(t, "/rme/loket/tv/isi", nil)
	if fragmentStatus != http.StatusOK {
		t.Fatalf("isi TV setelah mulai periksa = %d", fragmentStatus)
	}
	assertPrivasiTV(fragment)
	if !strings.Contains(fragment, `<h3>Sedang dipanggil</h3>`) || !strings.Contains(fragment, `<p class="tv-number">`+paulusNumber+`</p>`) {
		t.Error("nomor pasien yang mulai diperiksa tidak tampil di bagian Sedang dipanggil")
	}

	for _, user := range []string{"dokter1", "apoteker1"} {
		client := masuk(t, srv, user)
		for _, path := range []string{"/rme/loket/tv", "/rme/loket/tv/isi"} {
			if code, _, _ := client.get(t, path, nil); code != http.StatusForbidden {
				t.Errorf("%s GET %s = %d, want 403", user, path, code)
			}
		}
	}

	if _, queuePage, _ := lk.get(t, "/rme/loket/antrean", nil); !strings.Contains(queuePage, `target="_blank" rel="noopener">Buka layar TV</a>`) {
		t.Error("halaman antrean tidak memiliki tautan Buka layar TV")
	}
}

// TestRekamMedisPasien: riwayat kunjungan satu pasien dengan pita warna; kunjungan Puskesmas lain tertutup sampai
// dasar pembukaan baku dipilih, dan pembukaannya tercatat; Loket tidak dapat membuka rekam medis.
func TestRekamMedisPasien(t *testing.T) {
	srv := testServer(t)
	daftar := func(unit, pid, poli string) string {
		t.Helper()
		lk := masuk(t, srv, "loket1")
		lk.get(t, "/rme/unit?u="+unit, nil)
		_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/"+pid, url.Values{"poli": {poli}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
		m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
		if m == nil {
			t.Fatalf("daftar %s di %s gagal: %q", pid, unit, h.Get("Location"))
		}
		return m[1]
	}
	vid := daftar("pkm-mantangai", "P-0008", "UMUM|dr. Contoh A")
	daftar("pkm-palingkau", "P-0008", "GIGI|drg. Contoh F")
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {"Batuk tiga hari"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan anamnesis = %d", code)
	}
	code, page, _ := dok.get(t, "/rme/poli/rm/P-0008?v="+vid, nil)
	if code != http.StatusOK {
		t.Fatalf("rekam medis = %d", code)
	}
	for _, want := range []string{"Paulus Dummy", "Batuk tiga hari", "pita-dewasa", "1 kunjungan di Puskesmas lain", "Kembali ke pemeriksaan"} {
		if !strings.Contains(page, want) {
			t.Errorf("rekam medis tanpa %q", want)
		}
	}
	if strings.Contains(page, "pita-gigi") && strings.Contains(page, "drg. Contoh F") && !strings.Contains(page, "Rincian tertutup") {
		t.Error("kunjungan Puskesmas lain harus tertutup")
	}
	if code, _ := dok.post(t, "/rme/poli/rm-lintas", url.Values{"pid": {"P-0008"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("tanpa dasar pembukaan = %d, want 422", code)
	}
	code, page = dok.post(t, "/rme/poli/rm-lintas", formLintas("P-0008", DasarPasien), nil)
	if code != http.StatusOK || !strings.Contains(page, "Puskesmas Palingkau") || strings.Contains(page, "Rincian tertutup") || !strings.Contains(page, "pita-gigi") {
		t.Errorf("buka lintas Puskesmas = %d", code)
	}
	if code, _, _ := masuk(t, srv, "loket1").get(t, "/rme/poli/rm/P-0008", nil); code != http.StatusForbidden {
		t.Errorf("loket membuka rekam medis = %d, want 403", code)
	}
}

// TestApotekAlurResep: resep dari pemeriksaan bertanda tangan masuk antrean Apotek; penyerahan wajib telaah dan
// penerima, memotong stok FEFO, dan tidak bisa diulang. Peran lain tidak membuka Apotek.
func TestApotekAlurResep(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {"92001267"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("tambah resep = %d", code)
	}
	if code, page := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "dosis dan jumlah belum diisi") {
		t.Errorf("selesai dengan resep tanpa dosis/jumlah = %d, want 422", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep/0/ubah", url.Values{"dosis": {"3 x 1 tablet"}, "aturan": {"Bila demam"}, "jumlah": {"10"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("lengkapi resep = %d", code)
	}
	ap := masuk(t, srv, "apoteker1")
	if _, page, _ := ap.get(t, "/rme/apotek", nil); strings.Contains(page, "Paulus Dummy") {
		t.Error("resep belum boleh masuk antrean sebelum pemeriksaan selesai")
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d", code)
	}
	_, page, _ := ap.get(t, "/rme/apotek", nil)
	if !strings.Contains(page, "Paulus Dummy") || !strings.Contains(page, "Menunggu") {
		t.Fatal("resep harus masuk antrean Apotek setelah selesai")
	}
	_, page, _ = ap.get(t, "/rme/apotek/resep/"+vid, nil)
	for _, want := range []string{"Paracetamol", "FEFO", "Telaah resep", "dr. Contoh A"} {
		if !strings.Contains(page, want) {
			t.Errorf("layar telaah tanpa %q", want)
		}
	}
	if code, page := ap.post(t, "/rme/apotek/resep/"+vid+"/serahkan", url.Values{"telaah": {"administratif"}, "penerima": {"Pasien sendiri"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "ketiga telaah") {
		t.Errorf("telaah tidak lengkap = %d", code)
	}
	serah := url.Values{"telaah": {"administratif", "farmasetik", "klinis"}, "penerima": {"Pasien sendiri"}}
	if code, _ := ap.post(t, "/rme/apotek/resep/"+vid+"/serahkan", serah, nil); code != http.StatusSeeOther {
		t.Fatalf("serahkan = %d", code)
	}
	_, page, _ = ap.get(t, "/rme/apotek/resep/"+vid, nil)
	if !strings.Contains(page, "Obat sudah diserahkan") || !strings.Contains(page, "Apt. Contoh J") {
		t.Error("catatan penyerahan tidak tampil")
	}
	code, et, _ := ap.get(t, "/rme/apotek/resep/"+vid+"/etiket", nil)
	for _, want := range []string{"Paracetamol 500 mg Tablet", "3 x 1 tablet", "Bila demam", "OBAT DALAM", "Paulus Dummy", "Jumlah: 10 tablet", "ED ", "/static/css/thermal.css", "v2026.1"} {
		if code != http.StatusOK || !strings.Contains(et, want) {
			t.Errorf("etiket = %d tanpa %q", code, want)
		}
	}
	if code, page := ap.post(t, "/rme/apotek/resep/"+vid+"/serahkan", serah, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "sudah diserahkan") {
		t.Errorf("penyerahan ulang = %d, want ditolak", code)
	}
	if _, page, _ := ap.get(t, "/rme/apotek/stok", nil); !strings.Contains(page, "Kedaluwarsa") {
		t.Error("stok contoh harus menandai batch kedaluwarsa")
	}
	for _, user := range []string{"perawat1", "loket1"} {
		if code, _, _ := masuk(t, srv, user).get(t, "/rme/apotek", nil); code != http.StatusForbidden {
			t.Errorf("%s membuka Apotek = %d, want 403", user, code)
		}
	}
}

// TestApotekTerimaDanKoreksi: apoteker mencari obat, menerima batch, lalu mengoreksi stok dengan alasan.
func TestApotekTerimaDanKoreksi(t *testing.T) {
	ap := masuk(t, testServer(t), "apoteker1")
	if _, page, _ := ap.get(t, "/rme/apotek/terima?q=paracetamol+500", nil); !strings.Contains(page, "/rme/apotek/terima?kfa=92001267") {
		t.Fatal("pencarian obat tidak menampilkan Paracetamol 500 mg")
	}
	ed := time.Now().AddDate(1, 0, 0).Format("2006-01-02")
	f := url.Values{"kfa": {"92001267"}, "batch": {"sbbk-77"}, "ed": {ed}, "jumlah": {"500"}, "sumber": {"GFK Kabupaten"}, "dokumen": {"SBBK/12/2026"}}
	if code, _ := ap.post(t, "/rme/apotek/terima", f, nil); code != http.StatusSeeOther {
		t.Fatalf("terima = %d", code)
	}
	_, page, _ := ap.get(t, "/rme/apotek/stok?ok=terima", nil)
	if !strings.Contains(page, "SBBK-77") || !strings.Contains(page, "SBBK/12/2026") || !strings.Contains(page, "Penerimaan obat tersimpan") {
		t.Fatal("batch baru dan mutasi masuk harus tampil")
	}
	f.Set("jumlah", "0")
	if code, _ := ap.post(t, "/rme/apotek/terima", f, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("jumlah 0 = %d, want 422", code)
	}
	id := regexp.MustCompile(`/rme/apotek/stok/(\d+)/koreksi`).FindStringSubmatch(page)
	if id == nil {
		t.Fatal("formulir koreksi tidak ada")
	}
	if code, page := ap.post(t, "/rme/apotek/stok/"+id[1]+"/koreksi", url.Values{"jenis": {"KOREKSI"}, "fisik": {"1"}, "alasan": {"x"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "alasan minimal") {
		t.Errorf("koreksi tanpa alasan = %d", code)
	}
}

// TestLPLPOLayarDanUnduh: halaman LPLPO tampil dan unduhan CSV berisi kolom standar dengan BOM UTF-8.
func TestLPLPOLayarDanUnduh(t *testing.T) {
	ap := masuk(t, testServer(t), "apoteker1")
	if code, page, _ := ap.get(t, "/rme/apotek/lplpo", nil); code != http.StatusOK || !strings.Contains(page, "Stok optimum") {
		t.Fatalf("halaman LPLPO = %d", code)
	}
	if _, page, _ := ap.get(t, "/rme/apotek/lplpo", nil); !strings.Contains(page, "Unduh Excel (.xlsx)") {
		t.Fatal("tautan Unduh Excel tidak tampil")
	}
	code, body, h := ap.get(t, "/rme/apotek/lplpo.csv?bulan="+time.Now().Format("2006-01"), nil)
	if code != http.StatusOK || !strings.HasPrefix(body, "\ufeff") || !strings.Contains(body, "Kode KFA;Nama obat;Stok awal") ||
		!strings.Contains(h.Get("Content-Disposition"), "lplpo-pkm-mantangai-") {
		t.Errorf("unduh LPLPO = %d %q", code, h.Get("Content-Disposition"))
	}
	bulan := time.Now().Format("2006-01")
	code, body, h = ap.get(t, "/rme/apotek/lplpo.xlsx?bulan="+bulan, nil)
	if code != http.StatusOK || h.Get("Content-Type") != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" ||
		h.Get("Content-Disposition") != `attachment; filename="lplpo-pkm-mantangai-`+bulan+`.xlsx"` ||
		h.Get("Cache-Control") != "no-store" {
		t.Fatalf("unduh LPLPO XLSX = %d, header %v", code, h)
	}
	wb, err := excelize.OpenReader(bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatalf("buka workbook LPLPO: %v", err)
	}
	defer func() { _ = wb.Close() }()
	sheet := wb.GetSheetName(0)
	if sheet != "LPLPO" || len(wb.GetSheetList()) != 1 {
		t.Fatalf("lembar workbook = %v, want [LPLPO]", wb.GetSheetList())
	}
	rows, err := wb.GetRows(sheet)
	if err != nil {
		t.Fatalf("baca workbook LPLPO: %v", err)
	}
	wantHeader := []string{"No", "Kode KFA", "Nama obat", "Stok awal", "Penerimaan", "Persediaan", "Pemakaian", "Rusak/kedaluwarsa", "Koreksi", "Sisa stok", "Stok optimum", "Permintaan"}
	if len(rows) < 3 || strings.Join(rows[2], "\x00") != strings.Join(wantHeader, "\x00") {
		t.Fatalf("header LPLPO = %v", rows)
	}
	if len(rows) < 4 {
		t.Fatal("baris obat LPLPO tidak ada")
	}
	cellType, err := wb.GetCellType(sheet, "A4")
	if err != nil {
		t.Fatalf("baca tipe nomor baris: %v", err)
	}
	if cellType != excelize.CellTypeNumber && cellType != excelize.CellTypeUnset {
		t.Errorf("nomor baris disimpan dengan tipe %v, want angka", cellType)
	}
	adaNol := false
	for row := 4; row <= len(rows); row++ {
		cell := "E" + strconv.Itoa(row)
		value, err := wb.GetCellValue(sheet, cell)
		if err != nil {
			t.Fatalf("baca penerimaan baris %d: %v", row, err)
		}
		if value == "0" {
			cellType, err := wb.GetCellType(sheet, cell)
			if err != nil {
				t.Fatalf("baca tipe penerimaan baris %d: %v", row, err)
			}
			if cellType != excelize.CellTypeNumber && cellType != excelize.CellTypeUnset {
				t.Errorf("nilai nol disimpan dengan tipe %v, want angka", cellType)
			}
			adaNol = true
			break
		}
	}
	if !adaNol {
		t.Fatal("nilai nol pada kolom Penerimaan tidak dipertahankan")
	}
	if formula, err := wb.GetCellFormula(sheet, "C4"); err != nil || formula != "" {
		t.Errorf("nama obat pada workbook tidak boleh berupa formula: %q, err=%v", formula, err)
	}
	panes, err := wb.GetPanes(sheet)
	if err != nil {
		t.Fatalf("baca header beku: %v", err)
	}
	if !panes.Freeze || panes.YSplit != 3 {
		t.Errorf("freeze panes = %+v, want header beku", panes)
	}
	for _, user := range []string{"perawat1", "loket1"} {
		if code, _, _ := masuk(t, testServer(t), user).get(t, "/rme/apotek/lplpo.xlsx", nil); code != http.StatusForbidden {
			t.Errorf("%s mengunduh LPLPO XLSX = %d, want 403", user, code)
		}
		if code, _, _ := masuk(t, testServer(t), user).get(t, "/rme/apotek/lplpo.csv", nil); code != http.StatusForbidden {
			t.Errorf("%s mengunduh LPLPO CSV = %d, want 403", user, code)
		}
	}
}

func TestApotekPeringatanDanUnduhExcel(t *testing.T) {
	ap := masuk(t, testServer(t), "apoteker1")
	code, page, _ := ap.get(t, "/rme/apotek/peringatan", nil)
	for _, want := range []string{"Peringatan stok obat", "DMY1267X", "Sudah kedaluwarsa", "DMY1267A", "Perhatian", "Keluarkan (KELUAR_ED)"} {
		if code != http.StatusOK || !strings.Contains(page, want) {
			t.Errorf("halaman peringatan = %d tanpa %q", code, want)
		}
	}
	code, body, headers := ap.get(t, "/rme/apotek/peringatan.xlsx", nil)
	if code != http.StatusOK ||
		headers.Get("Content-Type") != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" ||
		headers.Get("Content-Disposition") != `attachment; filename="peringatan-stok-pkm-mantangai.xlsx"` ||
		headers.Get("Cache-Control") != "no-store" {
		t.Fatalf("unduh peringatan XLSX = %d, header %v", code, headers)
	}
	wb, err := excelize.OpenReader(bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatalf("buka workbook peringatan: %v", err)
	}
	defer func() { _ = wb.Close() }()
	wantSheets := []string{"Kedaluwarsa", "Mendekati ED", "Stok menipis"}
	if got := wb.GetSheetList(); len(got) != len(wantSheets) || strings.Join(got, "\x00") != strings.Join(wantSheets, "\x00") {
		t.Fatalf("lembar peringatan = %v, want %v", got, wantSheets)
	}
	expired, err := wb.GetCellValue("Kedaluwarsa", "C2")
	if err != nil || expired != "DMY1267X" {
		t.Errorf("batch expired Excel = %q, err=%v", expired, err)
	}
	for _, user := range []string{"perawat1", "loket1"} {
		client := masuk(t, testServer(t), user)
		if code, _, _ := client.get(t, "/rme/apotek/peringatan", nil); code != http.StatusForbidden {
			t.Errorf("%s membuka peringatan = %d, want 403", user, code)
		}
		if code, _, _ := client.get(t, "/rme/apotek/peringatan.xlsx", nil); code != http.StatusForbidden {
			t.Errorf("%s mengunduh peringatan = %d, want 403", user, code)
		}
	}
}

// TestLaboratoriumAlurOrderHasil: dokter memesan lab, analis mengisi lalu memvalidasi dengan PIN, dan hasil tampil di
// layar dokter serta rekam medis. Loket, Apotek, dan perawat tidak membuka Laboratorium.
func TestLaboratoriumAlurOrderHasil(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/penunjang", url.Values{"lab": {"GDS", "HB"}}, nil); code != http.StatusSeeOther && code != http.StatusOK {
		t.Fatalf("simpan order lab = %d", code)
	}
	if _, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil); !strings.Contains(page, "Menunggu hasil laboratorium") {
		t.Error("layar dokter harus menandai hasil lab yang ditunggu")
	}
	if _, page, _ := dok.get(t, "/rme/poli?poli=UMUM", nil); !strings.Contains(page, "Lab menunggu") {
		t.Error("antrean dokter harus menandai order lab yang belum divalidasi")
	}
	l := masuk(t, srv, "lab1")
	_, page, hd := l.getTahan(t, "/rme/lab")
	if !strings.Contains(page, "Paulus Dummy") || !strings.Contains(page, "Belum diisi") {
		t.Fatalf("worklist lab tanpa permintaan baru (Location %q)", hd.Get("Location"))
	}
	if code, page := l.post(t, "/rme/lab/"+vid+"/simpan", url.Values{"aksi": {"simpan"}, "n_GDS": {"45"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan sementara = %d %s", code, page)
	}
	if _, page, _ := l.get(t, "/rme/lab/"+vid, nil); !strings.Contains(page, "Kritis rendah") {
		t.Error("GDS 45 harus bertanda kritis rendah")
	}
	if code, page := l.post(t, "/rme/lab/"+vid+"/simpan", url.Values{"aksi": {"validasi"}, "n_GDS": {"45"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "semua hasil pemeriksaan") {
		t.Errorf("validasi belum lengkap = %d", code)
	}
	if code, page := l.post(t, "/rme/lab/"+vid+"/simpan", url.Values{"aksi": {"validasi"}, "n_GDS": {"45"}, "n_HB": {"14"}, "pin": {"000000"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(strings.ToLower(page), "pin") {
		t.Errorf("validasi PIN salah = %d", code)
	}
	if _, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil); strings.Contains(page, "divalidasi ATLM") {
		t.Error("hasil belum tervalidasi tidak boleh tampil di layar dokter")
	}
	if code, _ := l.post(t, "/rme/lab/"+vid+"/simpan", url.Values{"aksi": {"validasi"}, "n_GDS": {"45"}, "n_HB": {"14"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("validasi = %d", code)
	}
	if _, page, _ := l.get(t, "/rme/lab/"+vid, nil); !strings.Contains(page, "Divalidasi oleh") || !strings.Contains(page, "ATLM Contoh I") {
		t.Error("layar hasil harus menampilkan status tervalidasi")
	}
	ujiPDFdanVerifikasiLab(t, srv, l, vid)
	if code, _ := l.post(t, "/rme/lab/"+vid+"/simpan", url.Values{"aksi": {"simpan"}, "n_GDS": {"100"}, "n_HB": {"14"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("ubah setelah validasi = %d, want 422", code)
	}
	_, page, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"Hasil laboratorium", "divalidasi ATLM Contoh I", "Glukosa sewaktu", "Kritis rendah", "13–17"} {
		if !strings.Contains(page, want) {
			t.Errorf("layar dokter tanpa %q", want)
		}
	}
	if _, page, _ := dok.get(t, "/rme/poli?poli=UMUM", nil); !strings.Contains(page, "Lab: nilai kritis") {
		t.Error("antrean dokter harus menandai hasil lab dengan nilai kritis")
	}
	if _, page, _ := dok.get(t, "/rme/poli/rm/P-0008", nil); !strings.Contains(page, "Hasil lab") || !strings.Contains(page, "Glukosa sewaktu") {
		t.Error("rekam medis pasien harus memuat hasil lab tervalidasi")
	}
	for _, user := range []string{"loket1", "apoteker1", "perawat1"} {
		if code, _, _ := masuk(t, srv, user).get(t, "/rme/lab", nil); code != http.StatusForbidden {
			t.Errorf("%s membuka Laboratorium = %d, want 403", user, code)
		}
	}
	if code, _, _ := l.get(t, "/rme/poli/periksa/"+vid, nil); code != http.StatusForbidden {
		t.Errorf("lab1 membuka isi pemeriksaan = %d, want 403", code)
	}
}

// TestKasirUsulanDariLabDanResep: pasien umum dengan order lab dan resep; setelah pemeriksaan selesai Kasir melihat
// usulan (tanpa hasil lab atau diagnosis), memasukkannya sekali, lalu menerima pembayaran.
func TestKasirUsulanDariLabDanResep(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	dok.post(t, "/rme/poli/"+vid+"/simpan/penunjang", url.Values{"lab": {"GDS", "HB"}}, nil)
	dok.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {"92001267"}}, nil)
	dok.post(t, "/rme/poli/"+vid+"/resep/0/ubah", url.Values{"dosis": {"3 x 1 tablet"}, "jumlah": {"10"}}, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/tindakan", url.Values{"kode": {"JAHIT"}, "qty": {"2"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("tambah tindakan = %d", code)
	}
	if _, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil); !strings.Contains(page, "Jahit luka simpel") || !strings.Contains(page, "86.59") {
		t.Error("layar periksa harus menampilkan tindakan beserta ICD-9-CM")
	}
	if code, _ := lk.post(t, "/rme/poli/"+vid+"/tindakan", url.Values{"kode": {"JAHIT"}, "qty": {"1"}}, nil); code != http.StatusForbidden {
		t.Errorf("loket menambah tindakan = %d, want 403", code)
	}
	if _, page, _ := lk.get(t, "/rme/loket/kasir/"+vid, nil); !strings.Contains(page, "Usulan muncul setelah pemeriksa menyelesaikan") {
		t.Error("sebelum selesai, Kasir harus melihat pesan usulan belum tersedia")
	}
	if code, _ := lk.post(t, "/rme/loket/kasir/"+vid+"/usulan", nil, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("terapkan usulan sebelum selesai = %d, want 422", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d", code)
	}
	_, page, _ := lk.get(t, "/rme/loket/kasir/"+vid, nil)
	for _, want := range []string{"Usulan dari layanan", "Gula Darah", "Hemoglobin/Stick HB", "Obat Paket I", "Jahit Luka", "Masukkan 4 usulan"} {
		if !strings.Contains(page, want) {
			t.Errorf("kasir tanpa %q", want)
		}
	}
	for _, dilarang := range []string{"Glukosa sewaktu", "Paracetamol", "Kritis"} {
		if strings.Contains(page, dilarang) {
			t.Errorf("kasir tidak boleh melihat data klinis %q", dilarang)
		}
	}
	for range 2 {
		if code, _ := lk.post(t, "/rme/loket/kasir/"+vid+"/usulan", nil, nil); code != http.StatusSeeOther {
			t.Fatalf("terapkan usulan = %d", code)
		}
	}
	_, page, _ = lk.get(t, "/rme/loket/kasir/"+vid, nil)
	if !strings.Contains(page, "Terima Rp 100.000") || strings.Contains(page, "Masukkan") {
		t.Errorf("total setelah usulan harus Rp100.000 (A.1 10.000 + Gula Darah 15.000 + Hb 20.000 + Jahit 2 x 20.000 + Paket I 15.000) tanpa ganda")
	}
	if code, _ := lk.post(t, "/rme/loket/kasir/"+vid+"/bayar", url.Values{"metode": {"Tunai"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("bayar = %d", code)
	}
	if code, _ := dok.post(t, "/rme/loket/kasir/"+vid+"/usulan", nil, nil); code != http.StatusForbidden {
		t.Errorf("dokter menerapkan usulan kasir = %d, want 403", code)
	}
}

// TestLaporanLB1: diagnosis kunjungan yang sudah selesai masuk LB-1 bulan berjalan menurut umur dan jenis kelamin;
// blok Z tidak dihitung; unduhan memuat baris acuan bernilai nol; tanpa identitas pasien; hanya Kapus/Admin/PJ.
func TestLaporanLB1(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	for _, kode := range []string{"J06.9", "Z00.0"} {
		if code, _ := dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {kode}}, nil); code != http.StatusSeeOther {
			t.Fatalf("tambah dx %s = %d", kode, code)
		}
	}
	bulan := time.Now().In(loket.WIB).Format("2006-01")
	kp := masuk(t, srv, "kapus1")
	_, sebelum, _ := kp.get(t, "/rme/laporan/formulir-11?bulan="+bulan+"&sembunyi=1", nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d", code)
	}
	code, page, _ := kp.get(t, "/rme/laporan/formulir-11?bulan="+bulan+"&sembunyi=1", nil)
	if code != http.StatusOK || !strings.Contains(page, "J06") || page == sebelum {
		t.Fatalf("LB-1 = %d, harus memuat J06 setelah pemeriksaan selesai", code)
	}
	for _, dilarang := range []string{"Paulus Dummy", "RM-100008", `<td class="mono">Z00</td>`} {
		if strings.Contains(page, dilarang) {
			t.Errorf("LB-1 tidak boleh memuat %q", dilarang)
		}
	}
	code, body, hx := kp.get(t, "/rme/laporan/formulir-11.xlsx?bulan="+bulan, nil)
	if code != http.StatusOK || !strings.Contains(hx.Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("unduh LB-1 = %d %s", code, hx.Get("Content-Type"))
	}
	wb, err := excelize.OpenReader(bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatalf("buka xlsx: %v", err)
	}
	defer func() { _ = wb.Close() }()
	rows, err := wb.GetRows("Formulir 11")
	if err != nil {
		t.Fatal(err)
	}
	nol, j06 := 0, false
	for _, r := range rows[3:] {
		if len(r) < 19 || r[2] == "" {
			continue
		}
		if r[15] == "0" {
			nol++
		}
		if r[2] == "J06" && r[15] == "1" {
			j06 = true
		}
		if r[2] == "Z00" {
			t.Error("blok Z tidak boleh menjadi baris LB-1")
		}
		if strings.Contains(strings.Join(r, " "), "Paulus") {
			t.Error("xlsx LB-1 tidak boleh memuat nama pasien")
		}
	}
	if !j06 || nol < 200 {
		t.Errorf("xlsx: J06 (kelompok Lainnya) terisi %v, baris nol %d (want ≥ 200 baris Formulir 11 bernilai nol)", j06, nol)
	}
	code, page, _ = kp.get(t, "/rme/laporan/formulir-14?bulan="+bulan, nil)
	if code != http.StatusOK || !strings.Contains(page, "J06") || strings.Contains(page, `<td class="mono">Z00</td>`) || strings.Contains(page, "Paulus") {
		t.Errorf("10 besar = %d: harus memuat J06, tanpa Z00 dan tanpa nama pasien", code)
	}
	code, body, hx = kp.get(t, "/rme/laporan/formulir-14.xlsx?bulan="+bulan, nil)
	if code != http.StatusOK || !strings.Contains(hx.Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("unduh 10 besar = %d", code)
	}
	wb2, err := excelize.OpenReader(bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatalf("buka xlsx 10 besar: %v", err)
	}
	defer func() { _ = wb2.Close() }()
	if v, _ := wb2.GetCellValue("Formulir 14", "B4"); v == "" || v == "Z00" {
		t.Errorf("peringkat 1 pada xlsx = %q", v)
	}
	for _, user := range []string{"loket1", "dokter1", "apoteker1", "lab1"} {
		if code, _, _ := masuk(t, srv, user).get(t, "/rme/laporan/formulir-14", nil); code != http.StatusForbidden {
			t.Errorf("%s membuka 10 besar = %d, want 403", user, code)
		}
		if code, _, _ := masuk(t, srv, user).get(t, "/rme/laporan/formulir-11", nil); code != http.StatusForbidden {
			t.Errorf("%s membuka LB-1 = %d, want 403", user, code)
		}
	}
	if code, _, _ := masuk(t, srv, "admin1").get(t, "/rme/laporan/formulir-11", nil); code != http.StatusOK {
		t.Errorf("admin1 membuka LB-1 = %d, want 200", code)
	}
}

func TestEKinerjaMandiriPrivasiIdentitasDanIzin(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{
		"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"},
	}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar kunjungan gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {"J06.9"}}, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("dokter menyelesaikan pemeriksaan = %d", code)
	}

	bulan := time.Now().In(loket.WIB).Format("2006-01")
	code, page, _ := dok.get(t, "/rme/kinerja?bulan="+bulan+"&user=demo-dokter1", nil)
	if code != http.StatusOK {
		t.Fatalf("e-Kinerja dokter = %d", code)
	}
	if !strings.Contains(page, "Kunjungan Sakit") || !strings.Contains(page, "Rekap per hari") || !strings.Contains(page, "Jejak Layanan Saya") {
		t.Fatal("halaman e-Kinerja tidak menampilkan ringkasan layanan")
	}
	for _, dilarang := range []string{"Paulus Dummy", "RM-", "J06.9", "620301"} {
		if strings.Contains(page, dilarang) {
			t.Errorf("halaman e-Kinerja membocorkan %q", dilarang)
		}
	}

	perawat := masuk(t, srv, "perawat1")
	if code, page, _ := perawat.get(t, "/rme/kinerja?bulan="+bulan, nil); code != http.StatusOK {
		t.Fatalf("e-Kinerja perawat = %d", code)
	} else if strings.Contains(page, "Paulus Dummy") {
		t.Error("e-Kinerja perawat membocorkan nama pasien")
	}

	for _, user := range []string{"loket1", "kapus1", "admin1"} {
		if code, _, _ := masuk(t, srv, user).get(t, "/rme/kinerja", nil); code != http.StatusForbidden {
			t.Errorf("%s membuka e-Kinerja = %d, want 403", user, code)
		}
	}

	code, body, hx := dok.get(t, "/rme/kinerja.xlsx?bulan="+bulan, nil)
	if code != http.StatusOK || hx.Get("Cache-Control") != "no-store" {
		t.Fatalf("unduh e-Kinerja = %d cache=%q", code, hx.Get("Cache-Control"))
	}
	wb, err := excelize.OpenReader(bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatalf("buka xlsx e-Kinerja: %v", err)
	}
	defer func() { _ = wb.Close() }()
	for _, sheet := range []string{"Ringkasan", "Per hari"} {
		if _, err := wb.GetRows(sheet); err != nil {
			t.Errorf("lembar %s: %v", sheet, err)
		}
	}
	for _, sheet := range wb.GetSheetList() {
		rows, err := wb.GetRows(sheet)
		if err != nil {
			t.Fatal(err)
		}
		var isi string
		for _, row := range rows {
			isi += strings.Join(row, "\n") + "\n"
		}
		for _, dilarang := range []string{"Paulus Dummy", "RM-", "J06.9", "620301"} {
			if strings.Contains(isi, dilarang) {
				t.Errorf("xlsx e-Kinerja membocorkan %q", dilarang)
			}
		}
	}
}

// TestDasborKapus: dasbor menghitung kunjungan hari ini per poli dan penjamin, penyakit teratas, retribusi, dan
// peringatan stok, tanpa identitas pasien. Kapus diarahkan ke dasbor setelah masuk.
func TestDasborKapus(t *testing.T) {
	srv := testServer(t)
	kp := masuk(t, srv, "kapus1")
	_, sebelum, _ := kp.get(t, "/rme/dasbor", nil)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	if !strings.HasPrefix(h.Get("Location"), "/rme/loket/tiket/") {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	code, page, _ := kp.get(t, "/rme/dasbor", nil)
	if code != http.StatusOK || page == sebelum {
		t.Fatalf("dasbor = %d, harus berubah setelah ada kunjungan baru", code)
	}
	for _, want := range []string{"Kunjungan hari ini", "Poli Umum", "5 penyakit terbanyak", "Retribusi hari ini", "Peringatan stok obat", "Kedaluwarsa"} {
		if !strings.Contains(page, want) {
			t.Errorf("dasbor tanpa %q", want)
		}
	}
	for _, dilarang := range []string{"Paulus Dummy", "RM-100008", "Belum tersedia"} {
		if strings.Contains(page, dilarang) {
			t.Errorf("dasbor tidak boleh memuat %q", dilarang)
		}
	}
	for _, user := range []string{"loket1", "dokter1", "apoteker1", "lab1"} {
		if code, _, _ := masuk(t, srv, user).get(t, "/rme/dasbor", nil); code != http.StatusForbidden {
			t.Errorf("%s membuka dasbor = %d, want 403", user, code)
		}
	}
}

// TestKatalogLaporanHTTP: menu Laporan berisi Dasbor, Laporan PMK 31/2019 (Formulir 1–20), dan Laporan Klaster.
func TestKatalogLaporanHTTP(t *testing.T) {
	srv := testServer(t)
	kp := masuk(t, srv, "kapus1")
	if code, _, h := kp.getTahan(t, "/rme/laporan"); code != http.StatusSeeOther || h.Get("Location") != "/rme/laporan/pmk" {
		t.Errorf("/rme/laporan = %d %q, want ke /rme/laporan/pmk", code, h.Get("Location"))
	}
	code, page, _ := kp.get(t, "/rme/laporan/pmk", nil)
	if code != http.StatusOK {
		t.Fatalf("laporan PMK = %d", code)
	}
	if !strings.Contains(page, "Panduan laporan") {
		t.Error("laporan PMK tanpa panduan laporan")
	}
	for n := 1; n <= 20; n++ {
		if !strings.Contains(page, fmt.Sprintf("<strong>Formulir %d</strong>", n)) {
			t.Errorf("laporan PMK tanpa Formulir %d", n)
		}
	}
	for _, want := range []string{"Laporan Bulanan Kesakitan Umum", "Laporan Bulanan Pemakaian dan Lembar Permintaan Obat (LPLPO)", "Laporan KLB 24 Jam (W1)",
		"Laporan Tahunan Program", "A. Data dasar", "B. Data program", `href="/rme/laporan/formulir-11"`, `href="/rme/laporan/formulir-14"`,
		"Klaster 2 Ibu dan Anak", "Di menu Apotek", "Laporan Klaster", "Dasbor"} {
		if !strings.Contains(page, want) {
			t.Errorf("laporan PMK tanpa %q", want)
		}
	}
	code, page, _ = kp.get(t, "/rme/laporan/klaster", nil)
	for _, want := range []string{"PWS KIA", "Keluarga Berencana", "Lansia", "SPM Usia Produktif", "Calon Pengantin"} {
		if code != http.StatusOK || !strings.Contains(page, want) {
			t.Errorf("laporan klaster = %d tanpa %q", code, want)
		}
	}
	if strings.Contains(page, "<strong>Formulir 11</strong>") {
		t.Error("formulir PMK tidak boleh tampil di Laporan Klaster")
	}
	if code, _, _ := masuk(t, srv, "loket1").get(t, "/rme/laporan/pmk", nil); code != http.StatusForbidden {
		t.Errorf("loket1 membuka laporan = %d, want 403", code)
	}
}

// TestFormulir10Dan13: Formulir 10 menghitung kunjungan, rujukan, resep, antibiotik ISPA, dan lab dari RME; baris
// rawat inap otomatis dari modul Rawat Inap (0 bila tidak ada pasien). Formulir 13 hanya memuat diagnosis gigi.
func TestFormulir10Dan13(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	for _, kode := range []string{"J06.9", "K02.1"} {
		dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {kode}}, nil)
	}
	dok.post(t, "/rme/poli/"+vid+"/simpan/penunjang", url.Values{"lab": {"GDS", "HB"}}, nil)
	dok.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {"92001267"}}, nil)
	dok.post(t, "/rme/poli/"+vid+"/resep/0/ubah", url.Values{"dosis": {"3 x 1"}, "jumlah": {"10"}}, nil)
	dok.post(t, "/rme/poli/"+vid+"/simpan/akhir", url.Values{"rtl": {"Rujuk ke FKRTL"}, "prognosis": {"Baik"}, "cara_keluar": {"Rujuk"}}, nil)
	l := masuk(t, srv, "lab1")
	if code, _ := l.post(t, "/rme/lab/"+vid+"/simpan", url.Values{"aksi": {"validasi"}, "n_GDS": {"100"}, "n_HB": {"14"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("validasi lab = %d", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d", code)
	}
	bulan := time.Now().In(loket.WIB).Format("2006-01")
	kp := masuk(t, srv, "kapus1")
	code, page, _ := kp.get(t, "/rme/laporan/formulir-10?bulan="+bulan, nil)
	if code != http.StatusOK {
		t.Fatalf("Formulir 10 = %d", code)
	}
	for _, want := range []string{"Formulir 10 · Laporan Bulanan Pelayanan Puskesmas", "KUNJUNGAN PUSKESMAS", "RAWAT INAP", "PELAYANAN LABORATORIUM", "PELAYANAN FARMASI", "Isian Puskesmas"} {
		if !strings.Contains(page, want) {
			t.Errorf("Formulir 10 tanpa %q", want)
		}
	}
	code, body, _ := kp.get(t, "/rme/laporan/formulir-10.xlsx?bulan="+bulan, nil)
	wb, err := excelize.OpenReader(bytes.NewReader([]byte(body)))
	if code != http.StatusOK || err != nil {
		t.Fatalf("xlsx Formulir 10 = %d %v", code, err)
	}
	defer func() { _ = wb.Close() }()
	rows, _ := wb.GetRows("Formulir 10")
	nilai := map[string]string{}
	for _, r := range rows[3:] {
		if len(r) >= 3 {
			nilai[r[1]] = r[2]
		}
	}
	for keg, min := range map[string]int{"Fasilitas kesehatan rujukan tingkat lanjut (FKRTL)": 1, "Jumlah resep dari rawat jalan": 1, "Jumlah kasus ISPA non-pneumonia": 1,
		"Jumlah pemeriksaan hematologi": 1, "Jumlah pemeriksaan kimia klinik": 1, "Jumlah item obat semua resep": 1} {
		if n, _ := strconv.Atoi(nilai[keg]); n < min {
			t.Errorf("Formulir 10 %q = %q, want ≥ %d", keg, nilai[keg], min)
		}
	}
	if nilai["Jumlah rujukan dari Posbindu PTM ke puskesmas"] != "" {
		t.Errorf("baris isian harus kosong di Excel, dapat %q", nilai["Jumlah rujukan dari Posbindu PTM ke puskesmas"])
	}
	if nilai["Jumlah penderita rawat inap"] != "0" {
		t.Errorf("baris rawat inap otomatis harus 0 tanpa pasien rawat inap, dapat %q", nilai["Jumlah penderita rawat inap"])
	}
	code, page, _ = kp.get(t, "/rme/laporan/formulir-13?bulan="+bulan, nil)
	if code != http.StatusOK || !strings.Contains(page, "Laporan Bulanan Kesakitan Gigi dan Mulut") || !strings.Contains(page, "Karies gigi") || strings.Contains(page, "J06") {
		t.Errorf("Formulir 13 = %d: harus memuat karies gigi tanpa J06", code)
	}
	if code, _, _ := kp.get(t, "/rme/laporan/formulir-13.xlsx?bulan="+bulan, nil); code != http.StatusOK {
		t.Errorf("xlsx Formulir 13 = %d", code)
	}
	if code, _, _ := lk.get(t, "/rme/laporan/formulir-10", nil); code != http.StatusForbidden {
		t.Errorf("loket membuka Formulir 10 = %d, want 403", code)
	}
}

// TestLaporanBerjenjang: Formulir 11 per desa wilayah kerja dan luar wilayah; rekap wilayah per desa berjumlah sama
// dengan lingkup Puskesmas; Dinkes (dinkes1) melihat lingkup kabupaten per Puskesmas; Kapus tidak boleh kabupaten.
func TestLaporanBerjenjang(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {"I10"}}, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d", code)
	}
	bulan := time.Now().In(loket.WIB).Format("2006-01")
	kp := masuk(t, srv, "kapus1")
	code, page, _ := kp.get(t, "/rme/laporan/wilayah?bulan="+bulan, nil)
	if code != http.StatusOK || !strings.Contains(page, "per desa wilayah kerja") || !strings.Contains(page, "Luar wilayah kerja") {
		t.Fatalf("rekap wilayah = %d", code)
	}
	re := regexp.MustCompile(`<tr><td>(?:<a [^>]*>)?([^<]+)(?:</a>)?</td>\s*<td class="r mono">(\d+)</td>`)
	total := 0
	for _, x := range re.FindAllStringSubmatch(page, -1) {
		n, _ := strconv.Atoi(x[2])
		total += n
	}
	jm := regexp.MustCompile(`JUMLAH · [^<]+</th><th class="r mono">(\d+)</th>`).FindStringSubmatch(page)
	if jm == nil || jm[1] != strconv.Itoa(total) || total == 0 {
		t.Errorf("jumlah baris desa %d, baris JUMLAH %v: harus sama dan > 0", total, jm)
	}
	if code, page, _ := kp.get(t, "/rme/laporan/formulir-11?bulan="+bulan+"&lingkup=luar", nil); code != http.StatusOK || !strings.Contains(page, "pasien luar wilayah kerja") {
		t.Errorf("Formulir 11 lingkup luar = %d", code)
	}
	if _, page, _ := kp.get(t, "/rme/laporan/formulir-11?bulan="+bulan+"&lingkup=kab", nil); strings.Contains(page, "Kabupaten Kapuas (semua") {
		t.Error("kapus tidak boleh memilih lingkup kabupaten")
	}
	dk := masuk(t, srv, "dinkes1")
	code, page, _ = dk.get(t, "/rme/laporan/wilayah?bulan="+bulan+"&lingkup=kab", nil)
	if code != http.StatusOK || !strings.Contains(page, "per Puskesmas") || !strings.Contains(page, "Puskesmas Mantangai") || !strings.Contains(page, "JUMLAH · Kabupaten Kapuas") {
		t.Errorf("rekap kabupaten = %d", code)
	}
	code, page, _ = dk.get(t, "/rme/laporan/formulir-11?bulan="+bulan+"&lingkup=kab", nil)
	if code != http.StatusOK || !strings.Contains(page, "Kabupaten Kapuas ·") && !strings.Contains(page, "· Kabupaten Kapuas") {
		t.Errorf("Formulir 11 lingkup kabupaten = %d", code)
	}
	if code, _, _ := dk.get(t, "/rme/laporan/formulir-11.xlsx?bulan="+bulan+"&lingkup=kab", nil); code != http.StatusOK {
		t.Errorf("xlsx kabupaten = %d", code)
	}
	if code, _, _ := dk.get(t, "/rme/poli", nil); code != http.StatusForbidden {
		t.Errorf("dinkes1 membuka antrean poli = %d, want 403", code)
	}
}

// TestIsianFormulir10: kapus mengisi baris isian Formulir 10 (rujukan Posbindu PTM); nilai tampil dan masuk Excel; isian Puskesmas lain
// tidak terpengaruh; dinkes1 melihat jumlah kabupaten tetapi tidak boleh mengisi.
func TestIsianFormulir10(t *testing.T) {
	srv := testServer(t)
	bulan := time.Now().In(loket.WIB).Format("2006-01")
	kp := masuk(t, srv, "kapus1")
	if _, page, _ := kp.get(t, "/rme/laporan/formulir-10?bulan="+bulan, nil); !strings.Contains(page, `name="b_I.7"`) {
		t.Fatal("kapus harus melihat kolom isian rujukan Posbindu PTM")
	}
	if code, page := kp.post(t, "/rme/laporan/formulir-10/isian", url.Values{"bulan": {bulan}, "b_I.7": {"abc"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "bilangan bulat") {
		t.Errorf("isian tidak sah = %d", code)
	}
	if code, _ := kp.post(t, "/rme/laporan/formulir-10/isian", url.Values{"bulan": {bulan}, "b_I.7": {"7"}, "b_III.1": {"3"}, "l_III.1": {"2"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan isian = %d", code)
	}
	if _, page, _ := kp.get(t, "/rme/laporan/formulir-10?bulan="+bulan+"&ok=isian", nil); !strings.Contains(page, "Isian Puskesmas tersimpan") || !strings.Contains(page, `name="b_I.7" aria-label="Jumlah rujukan dari Posbindu PTM ke puskesmas" value="7"`) {
		t.Error("nilai isian harus tampil kembali")
	}
	_, body, _ := kp.get(t, "/rme/laporan/formulir-10.xlsx?bulan="+bulan, nil)
	wb, err := excelize.OpenReader(bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = wb.Close() }()
	rows, _ := wb.GetRows("Formulir 10")
	ok := false
	for _, r := range rows {
		if len(r) >= 4 && r[1] == "Jumlah penambalan gigi tetap" && r[2] == "3" && r[3] == "2" {
			ok = true
		}
	}
	if !ok {
		t.Error("Excel harus memuat isian penambalan gigi tetap 3/2")
	}
	dk := masuk(t, srv, "dinkes1")
	if _, page, _ := dk.get(t, "/rme/laporan/formulir-10?bulan="+bulan+"&lingkup=kab", nil); strings.Contains(page, `name="b_I.7"`) || !strings.Contains(page, "<strong>7</strong>") {
		t.Error("dinkes1 melihat jumlah isian kabupaten tanpa kolom isian")
	}
	if code, _ := dk.post(t, "/rme/laporan/formulir-10/isian", url.Values{"bulan": {bulan}, "b_I.7": {"1"}}, nil); code != http.StatusForbidden {
		t.Errorf("dinkes1 mengisi = %d, want 403", code)
	}
}

// TestFormulir15Kematian: kematian dari cara keluar "Meninggal"; kapus melihat identitas lengkap, admin1 melihat identitas tersamar
// dan Dinkes ditolak (403); Formulir 5 dapat dibuka.
func TestFormulir15Kematian(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {"I21.9"}}, nil)
	dok.post(t, "/rme/poli/"+vid+"/simpan/akhir", url.Values{"prognosis": {"Buruk"}, "cara_keluar": {"Meninggal"}}, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d", code)
	}
	bulan := time.Now().In(loket.WIB).Format("2006-01")
	kp := masuk(t, srv, "kapus1")
	code, page, _ := kp.get(t, "/rme/laporan/formulir-15?bulan="+bulan, nil)
	if code != http.StatusOK || !strings.Contains(page, "Paulus Dummy") || !strings.Contains(page, "9999000000000008") || !strings.Contains(page, "I21.9") {
		t.Fatalf("Formulir 15 kapus = %d, harus memuat identitas lengkap dan diagnosa", code)
	}
	_, page, _ = masuk(t, srv, "admin1").get(t, "/rme/laporan/formulir-15?bulan="+bulan, nil)
	if strings.Contains(page, "Paulus Dummy") || strings.Contains(page, "9999000000000008") || !strings.Contains(page, "P*** D***") {
		t.Errorf("admin1 harus melihat identitas tersamar")
	}
	for _, path := range []string{"/rme/laporan/formulir-15?bulan=" + bulan + "&lingkup=kab", "/rme/laporan/formulir-15.xlsx?bulan=" + bulan + "&lingkup=kab"} {
		if code, page, _ := masuk(t, srv, "dinkes1").get(t, path, nil); code != http.StatusForbidden || strings.Contains(page, "Paulus Dummy") {
			t.Errorf("dinkes1 %s = %d, want 403 tanpa identitas", path, code)
		}
	}
	if code, _, _ := kp.get(t, "/rme/laporan/formulir-15.xlsx?bulan="+bulan, nil); code != http.StatusOK {
		t.Errorf("xlsx Formulir 15 = %d", code)
	}
	if code, page, _ := kp.get(t, "/rme/laporan/formulir-5?bulan="+bulan, nil); code != http.StatusOK || !strings.Contains(page, "Laporan Bulanan Imunisasi") || !strings.Contains(page, "Polio 1") {
		t.Errorf("Formulir 5 = %d", code)
	}
	if code, _, _ := kp.get(t, "/rme/laporan/formulir-5.xlsx?bulan="+bulan, nil); code != http.StatusOK {
		t.Errorf("xlsx Formulir 5 = %d", code)
	}
	if code, _, _ := lk.get(t, "/rme/laporan/formulir-15", nil); code != http.StatusForbidden {
		t.Errorf("loket membuka Formulir 15 = %d, want 403", code)
	}
}

// TestTutupBukuHTTP: bulan lalu yang lewat batas tanggal 5 tampil "Dikunci sistem"; pengesahan terlambat ditolak
// dengan pesan; isian Formulir 10 bulan itu terkunci; hanya Kapus yang boleh mengesahkan.
func TestTutupBukuHTTP(t *testing.T) {
	srv := testServer(t)
	now := time.Now().In(loket.WIB)
	if now.Day() <= 5 {
		t.Skip("uji ini memakai tanggal setelah batas pengesahan")
	}
	lalu := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, loket.WIB).Format("2006-01")
	kp := masuk(t, srv, "kapus1")
	if _, page, _ := kp.get(t, "/rme/laporan/pmk", nil); !strings.Contains(page, "Dikunci sistem") || strings.Contains(page, "Sahkan laporan") {
		t.Error("bulan lalu setelah tanggal 5 harus dikunci sistem tanpa tombol sahkan")
	}
	_, _, h := kp.do(t, kp.tahan, http.MethodPost, "/rme/laporan/sahkan", url.Values{"bulan": {lalu}}, nil)
	if !strings.Contains(h.Get("Location"), "galat=") {
		t.Errorf("sahkan terlambat harus ditolak, Location %q", h.Get("Location"))
	}
	if code, _ := kp.post(t, "/rme/laporan/formulir-10/isian", url.Values{"bulan": {lalu}, "b_I.7": {"3"}}, nil); code != http.StatusConflict {
		t.Errorf("isian bulan terkunci = %d, want 409", code)
	}
	if code, _ := masuk(t, srv, "admin1").post(t, "/rme/laporan/sahkan", url.Values{"bulan": {lalu}}, nil); code != http.StatusForbidden {
		t.Errorf("admin1 mengesahkan = %d, want 403", code)
	}
	if _, page, _ := masuk(t, srv, "dinkes1").get(t, "/rme/laporan/wilayah?lingkup=kab&bulan="+lalu, nil); !strings.Contains(page, "Tutup buku") || !strings.Contains(page, "Dikunci sistem") {
		t.Error("Dinkes harus melihat status tutup buku per Puskesmas")
	}
}

// TestFormulirIsian: kapus mengisi Formulir 3 (bulanan) dan tabel desa Formulir 20 (tahunan); nilai tampil, rumus
// terhitung, Excel memuat isian; dinkes1 melihat jumlah kabupaten tanpa kolom isian dan tidak boleh mengisi.
func TestFormulirIsian(t *testing.T) {
	srv := testServer(t)
	bulan := time.Now().In(loket.WIB).Format("2006-01")
	tahun := bulan[:4]
	kp := masuk(t, srv, "kapus1")
	code, page, _ := kp.get(t, "/rme/laporan/formulir-3?periode="+bulan, nil)
	if code != http.StatusOK || !strings.Contains(page, `name="v_1.a#1"`) || !strings.Contains(page, "Kesehatan Lingkungan") {
		t.Fatalf("Formulir 3 kapus = %d, harus memuat kolom isian", code)
	}
	if code, page := kp.post(t, "/rme/laporan/formulir-3", url.Values{"periode": {bulan}, "v_1.a#1": {"x"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "bilangan bulat") {
		t.Errorf("isian tidak sah = %d", code)
	}
	if code, _ := kp.post(t, "/rme/laporan/formulir-3", url.Values{"periode": {bulan}, "v_1.a#1": {"12"}, "v_1.b#1": {"0"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan Formulir 3 = %d", code)
	}
	_, page, _ = kp.get(t, "/rme/laporan/formulir-3?periode="+bulan+"&ok=isian", nil)
	if !strings.Contains(page, "Isian Puskesmas tersimpan") || !regexp.MustCompile(`name="v_1\.a#1"[^>]*value="12"`).MatchString(page) || !regexp.MustCompile(`name="v_1\.b#1"[^>]*value="0"`).MatchString(page) {
		t.Error("nilai Formulir 3 harus tampil kembali, termasuk angka 0")
	}

	_, page, _ = kp.get(t, "/rme/laporan/formulir-20?periode="+tahun, nil)
	m := regexp.MustCompile(`name="(v_2\.a#1@[^"]+)"`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("Formulir 20 harus memuat tabel filariasis per desa")
	}
	nama := html.UnescapeString(m[1])
	if code, _ := kp.post(t, "/rme/laporan/formulir-20", url.Values{"periode": {tahun}, nama: {"4"}, strings.Replace(nama, "#1@", "#3@", 1): {"1"}, "v_4.c#1": {"1"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan Formulir 20 = %d", code)
	}
	_, page, _ = kp.get(t, "/rme/laporan/formulir-20?periode="+tahun, nil)
	if !strings.Contains(page, `<option value="1" selected>Ya</option>`) || !strings.Contains(page, `title="Dihitung otomatis">5</span>`) {
		t.Error("Formulir 20: pilihan Ya dan total filariasis 5 harus tampil")
	}
	_, body, _ := kp.get(t, "/rme/laporan/formulir-20.xlsx?periode="+tahun, nil)
	wb, err := excelize.OpenReader(bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = wb.Close() }()
	rows, _ := wb.GetRows("Formulir 20")
	jumlah, ya := false, false
	for _, r := range rows {
		if len(r) >= 5 && r[0] == "JUMLAH" && r[1] == "4" && r[3] == "1" && r[4] == "5" {
			jumlah = true
		}
		if len(r) >= 2 && strings.HasPrefix(r[0], "c. Puskesmas mampu") && r[1] == "Ya" {
			ya = true
		}
	}
	if !jumlah || !ya {
		t.Errorf("Excel Formulir 20: jumlah filariasis %v, pilihan %v", jumlah, ya)
	}

	dk := masuk(t, srv, "dinkes1")
	_, page, _ = dk.get(t, "/rme/laporan/formulir-3?periode="+bulan+"&lingkup=kab", nil)
	if strings.Contains(page, `name="v_1.a#1"`) || !strings.Contains(page, "<strong>12</strong>") || !strings.Contains(page, "Kabupaten") {
		t.Error("dinkes1 melihat jumlah isian kabupaten tanpa kolom isian")
	}
	if code, _ := dk.post(t, "/rme/laporan/formulir-3", url.Values{"periode": {bulan}, "v_1.a#1": {"1"}}, nil); code != http.StatusForbidden {
		t.Errorf("dinkes1 mengisi = %d, want 403", code)
	}
}

// TestFormulir17Mingguan: Formulir 17 memakai periode minggu epidemiologi; isian minggu berjalan tersimpan dan tampil
// kembali per desa.
func TestFormulir17Mingguan(t *testing.T) {
	srv := testServer(t)
	kp := masuk(t, srv, "kapus1")
	minggu := laporan.KunciMinggu(time.Now().In(loket.WIB))
	code, page, _ := kp.get(t, "/rme/laporan/formulir-17?periode="+minggu, nil)
	if code != http.StatusOK || !strings.Contains(page, "Minggu ke-") || !strings.Contains(page, "Diare Akut") {
		t.Fatalf("Formulir 17 = %d, harus memuat pilihan minggu dan daftar penyakit SKDR", code)
	}
	m := regexp.MustCompile(`name="(v_A\.1#1@[^"]+)"`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("Formulir 17 harus memuat tabel kasus diare akut per desa")
	}
	nama := html.UnescapeString(m[1])
	if code, _ := kp.post(t, "/rme/laporan/formulir-17", url.Values{"periode": {minggu}, nama: {"3"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan Formulir 17 = %d", code)
	}
	_, page, _ = kp.get(t, "/rme/laporan/formulir-17?periode="+minggu, nil)
	if !regexp.MustCompile(regexp.QuoteMeta(m[1]) + `"[^>]*value="3"`).MatchString(page) {
		t.Error("isian kasus diare akut minggu ini harus tampil kembali")
	}
}
