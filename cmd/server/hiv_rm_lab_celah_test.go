package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// bukanBerhak mengembalikan perawat dan dokter kedua (bukan pemeriksa) yang sudah memilih unit.
func bukanBerhak(t *testing.T, masukFn func(string) *klien) map[string]*klien {
	t.Helper()
	perawat := masukFn("perawat1")
	perawat.get(t, "/rme/unit?u=pkm-mantangai", nil)
	kedua := masukFn("kapus1")
	sebagaiDokterKedua(t, kedua)
	return map[string]*klien{"perawat": perawat, "dokter lain": kedua}
}

// TestHIVLabSensitifTersembunyiDanTerjaga: order lab sensitif tidak tampil bagi yang tak berhak, tidak terhapus bila ia
// menyimpan bagian penunjang, dan tidak bertambah lewat POST. Dokter pemeriksa tetap melihat dan mengubah semuanya.
func TestHIVLabSensitifTersembunyiDanTerjaga(t *testing.T) {
	srv := testServer(t)
	vid, dok := siapkanKunjunganHIV(t, srv, "UMUM|dr. Contoh A")
	_, per, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(per, `value="AHIV" checked`) || !strings.Contains(per, `value="HBSAG"`) {
		t.Fatal("dokter pemeriksa tidak melihat order AHIV tercentang dan pilihan HBSAG")
	}
	if strings.Contains(per, rajal.TeksLabSensitifAda) {
		t.Error("dokter pemeriksa melihat baris pengganti netral")
	}

	for nama, k := range bukanBerhak(t, func(u string) *klien { return masuk(t, srv, u) }) {
		_, page, _ := k.get(t, "/rme/poli/periksa/"+vid, nil)
		for _, bocor := range []string{`value="AHIV"`, `value="HBSAG"`, `value="HIVSIF"`, namaLabHIVUji, "Anti-HIV"} {
			if strings.Contains(page, bocor) {
				t.Errorf("%s: halaman periksa memuat %q", nama, bocor)
			}
		}
		pen := bagian(t, page, `id="penunjang"`, `id="h-labhasil"`)
		if !strings.Contains(pen, rajal.TeksLabSensitifAda) || !strings.Contains(pen, `value="GDS" checked`) {
			t.Errorf("%s: bagian penunjang tanpa baris netral atau tanpa GDS tercentang", nama)
		}
		if strings.Count(page, rajal.TeksLabSensitifAda) != 1 {
			t.Errorf("%s: baris netral harus satu", nama)
		}

		// Menyimpan penunjang tanpa kotak sensitif, atau dengan memaksa kode sensitif baru: order tersimpan utuh.
		for _, kirim := range []url.Values{
			{"lab": {"GDS"}},
			{"lab": {"GDS", "AHIV", "HBSAG", "HIVSIF"}},
			{},
		} {
			if code, _ := k.post(t, "/rme/poli/"+vid+"/simpan/penunjang", kirim, nil); code != http.StatusSeeOther {
				t.Fatalf("%s: simpan penunjang %v = %d", nama, kirim, code)
			}
			_, dp, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
			if !strings.Contains(dp, `value="AHIV" checked`) {
				t.Errorf("%s: order AHIV terhapus setelah simpan %v", nama, kirim)
			}
			for _, kode := range []string{"HBSAG", "HIVSIF"} {
				if strings.Contains(dp, `value="`+kode+`" checked`) {
					t.Errorf("%s: order %s bertambah lewat POST %v", nama, kode, kirim)
				}
			}
		}
		// Yang tidak sensitif tetap dapat diubah oleh mereka.
		if code, _ := k.post(t, "/rme/poli/"+vid+"/simpan/penunjang", url.Values{"lab": {"GDS", "HB"}}, nil); code != http.StatusSeeOther {
			t.Fatalf("%s: simpan penunjang non-sensitif = %d", nama, code)
		}
		_, dp, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
		if !strings.Contains(dp, `value="AHIV" checked`) || !strings.Contains(dp, `value="GDS" checked`) {
			t.Errorf("%s: GDS atau AHIV hilang setelah simpan non-sensitif", nama)
		}
	}

	// Dokter pemeriksa dapat menambah dan melepas order sensitif.
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/penunjang", url.Values{"lab": {"GDS", "AHIV", "HBSAG"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("dokter simpan penunjang = %d", code)
	}
	_, per, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(per, `value="HBSAG" checked`) || !strings.Contains(per, `value="AHIV" checked`) {
		t.Error("dokter pemeriksa tidak dapat menambah order sensitif")
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/penunjang", url.Values{"lab": {"GDS"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("dokter simpan penunjang = %d", code)
	}
	_, per, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if strings.Contains(per, `value="AHIV" checked`) {
		t.Error("dokter pemeriksa tidak dapat melepas order sensitif")
	}
}

// TestHIVSyaratSelesaiDanStatusResepTanpaNamaObat: syarat resep tetap memblokir Selesaikan, tetapi bagi yang tak berhak
// pesan, status bagian, dan JSON simpan otomatis tidak memuat nama atau jumlah obat. Dokter pemeriksa melihat seperti biasa.
func TestHIVSyaratSelesaiDanStatusResepTanpaNamaObat(t *testing.T) {
	srv := testServer(t)
	vid, dok := siapkanKunjunganHIV(t, srv, "UMUM|dr. Contoh A")

	code, page := dok.post(t, "/rme/poli/"+vid+"/selesai", nil, nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(page, namaARVUji+" 50 mg") || !strings.Contains(page, "Lengkapi resep") {
		t.Fatalf("dokter pemeriksa: selesai = %d, nama obat atau tautan tidak ada: %s", code, bagian(t, page, `id="h-syarat"`, "</section>"))
	}
	_, per, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if st := bagian(t, per, `data-stat="resep"`, "</span>"); !strings.Contains(st, "Dosis belum lengkap") {
		t.Errorf("dokter pemeriksa: status resep = %q", st)
	}

	for nama, k := range bukanBerhak(t, func(u string) *klien { return masuk(t, srv, u) }) {
		code, page := k.post(t, "/rme/poli/"+vid+"/selesai", nil, nil)
		if code != http.StatusUnprocessableEntity { // tetap memblokir, tidak dilonggarkan
			t.Fatalf("%s: selesai = %d, want 422", nama, code)
		}
		syarat := bagian(t, page, `id="h-syarat"`, "</section>")
		if !strings.Contains(syarat, rajal.SyaratResepTerbatas) || strings.Contains(syarat, "#resep") {
			t.Errorf("%s: syarat bukan pesan netral tanpa tautan: %s", nama, syarat)
		}
		for _, bocor := range []string{namaARVUji, "Paracetamol 500 mg", "Dosis belum lengkap", "2 obat"} {
			if strings.Contains(page, bocor) {
				i := strings.Index(page, bocor)
				t.Errorf("%s: respons selesai memuat %q: ...%s...", nama, bocor, page[max(0, i-200):min(len(page), i+100)])
			}
		}
		if st := bagian(t, page, `data-stat="resep"`, "</span>"); !strings.Contains(st, "Terbatas") {
			t.Errorf("%s: status resep = %q", nama, st)
		}
		// JSON simpan otomatis.
		code, js := k.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {"Batuk"}}, map[string]string{"X-Autosave": "1"})
		if code != http.StatusOK || !strings.Contains(js, `"resep"`) {
			t.Fatalf("%s: simpan otomatis = %d %s", nama, code, js)
		}
		for _, bocor := range []string{namaARVUji, "Dosis belum lengkap", "obat\""} {
			if strings.Contains(js, bocor) {
				t.Errorf("%s: JSON simpan otomatis memuat %q: %s", nama, bocor, js)
			}
		}
	}
}

// TestHIVDiagnosisHIVTertutupBagiYangTakBerhak: menambah diagnosis HIV (ada atau belum) dijawab sama dan netral; hapus,
// utamakan, dan ubah kasus pada diagnosis HIV ditolak 403 dengan data tak berubah. Diagnosis non-HIV tetap dapat diubah.
func TestHIVDiagnosisHIVTertutupBagiYangTakBerhak(t *testing.T) {
	srv := testServer(t)
	vid, dok := siapkanKunjunganHIV(t, srv, "UMUM|dr. Contoh A") // dx: 0 = J06.9, 1 = B20.0
	admin := masuk(t, srv, "admin1")
	_, per, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	sebelum := bagian(t, per, `<ol class="dx-list">`, "</ol>")

	for nama, k := range bukanBerhak(t, func(u string) *klien { return masuk(t, srv, u) }) {
		// Kode HIV yang sudah ada dan yang belum: jawaban identik.
		var jawab []string
		for _, kode := range []string{"B20.0", "B24", "B21", "Z21"} {
			code, body := k.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {kode}}, nil)
			if code != http.StatusForbidden {
				t.Errorf("%s: tambah %q = %d, want 403", nama, kode, code)
			}
			jawab = append(jawab, body)
		}
		for _, b := range jawab[1:] {
			if b != jawab[0] {
				t.Errorf("%s: jawaban tambah dx HIV berbeda antara kode ada dan belum ada", nama)
			}
		}
		if !strings.Contains(jawab[0], "Diagnosis ini hanya dapat dicatat oleh dokter pemeriksa atau petugas Poli TB.") ||
			strings.Contains(jawab[0], "sudah ada") {
			t.Errorf("%s: pesan tambah dx HIV tidak netral: %.300s", nama, jawab[0])
		}
		// Hapus, utamakan, kasus pada indeks 1 (B20.0).
		for _, aksi := range []string{"hapus", "utama", "kasus"} {
			code, body := k.post(t, "/rme/poli/"+vid+"/dx/1/"+aksi, url.Values{"kasus": {"L"}}, nil)
			if code != http.StatusForbidden || strings.Contains(body, "B20") {
				t.Errorf("%s: dx/1/%s = %d, want 403 tanpa kode", nama, aksi, code)
			}
		}
		_, per, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
		if sesudah := bagian(t, per, `<ol class="dx-list">`, "</ol>"); sesudah != sebelum {
			t.Errorf("%s: daftar diagnosis berubah\nsebelum: %s\nsesudah: %s", nama, sebelum, sesudah)
		}
	}
	// Audit DENIED tanpa kode, teredam.
	_, jejak, _ := admin.get(t, "/rme/admin/jejak", nil)
	for _, want := range []string{"DENIED tambah diagnosis HIV", "DENIED ubah diagnosis HIV"} {
		if !strings.Contains(jejak, want) {
			t.Errorf("jejak tanpa %q", want)
		}
	}
	for _, b := range strings.Split(jejak, "<tr>") {
		if strings.Contains(b, "DENIED tambah diagnosis HIV") || strings.Contains(b, "DENIED ubah diagnosis HIV") {
			if strings.Contains(b, "B20") || strings.Contains(b, "B24") || strings.Contains(b, "Z21") {
				t.Errorf("entri DENIED memuat kode: %q", b)
			}
		}
	}

	// Diagnosis non-HIV tetap dapat diubah oleh yang tak berhak (ubah kasus pada indeks 0), dan tambah non-HIV tetap jalan.
	perawat := masuk(t, srv, "perawat1")
	perawat.get(t, "/rme/unit?u=pkm-mantangai", nil)
	if code, _ := perawat.post(t, "/rme/poli/"+vid+"/dx/0/kasus", url.Values{"kasus": {"L"}}, nil); code != http.StatusSeeOther {
		t.Errorf("perawat ubah kasus dx non-HIV = %d, want 303", code)
	}
	if code, _ := perawat.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {"J06.9"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("perawat tambah dx non-HIV duplikat = %d, want 422 (aturan lama)", code)
	}
	if code, _ := perawat.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {"A09"}}, nil); code != http.StatusSeeOther {
		t.Errorf("perawat tambah dx non-HIV = %d, want 303", code)
	}

	// Dokter pemeriksa tetap bisa semua.
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {"B24"}}, nil); code != http.StatusSeeOther {
		t.Errorf("dokter tambah B24 = %d", code)
	}
	if code, body := dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {"B20.0"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "sudah ada") {
		t.Errorf("dokter tambah B20.0 ganda = %d", code)
	}
	for _, aksi := range []string{"kasus", "utama"} {
		if code, _ := dok.post(t, "/rme/poli/"+vid+"/dx/1/"+aksi, url.Values{"kasus": {"L"}}, nil); code != http.StatusSeeOther {
			t.Errorf("dokter dx/1/%s = %d", aksi, code)
		}
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/dx/0/hapus", nil, nil); code != http.StatusSeeOther {
		t.Errorf("dokter hapus dx HIV = %d", code)
	}
}
