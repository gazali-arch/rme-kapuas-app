package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/xuri/excelize/v2"
)

// bulanUji mengembalikan bulan berjalan dan n bulan sebelumnya dalam format YYYY-MM (WIB).
func bulanUji(n int) string {
	now := time.Now().In(loket.WIB)
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loket.WIB).AddDate(0, -n, 0).Format("2006-01")
}

// serverBulanStabil menyalakan server uji. Server memakai jam asli (data demo dibuat relatif terhadap jam itu, jadi
// jam tidak dapat diganti tanpa menggeser data), dan bulanUji membaca jam asli yang sama. Agar uji tidak rapuh di
// pergantian bulan, bila jam tinggal kurang dari dua menit sebelum awal bulan WIB, uji menunggu sampai bulan baru
// dimulai sebelum server dibuat. Setelah itu bulanUji dan handler melihat bulan yang sama selama uji berjalan
// (beberapa detik).
func serverBulanStabil(t *testing.T) *httptest.Server {
	t.Helper()
	now := time.Now().In(loket.WIB)
	awalDepan := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, loket.WIB)
	if sisa := awalDepan.Sub(now); sisa < 2*time.Minute {
		time.Sleep(sisa + time.Second)
	}
	return testServer(t)
}

func terpilih(page string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`<option value="(\d{4}-\d{2})" selected>`).FindAllStringSubmatch(page, -1) {
		out = append(out, m[1])
	}
	return out
}

// TestBulanBawaanPerFormulir: Formulir 11, 13, 14 memakai bulan lalu; Formulir 10 memakai bulan berjalan. Setiap
// layar menandai bulan berjalan sebagai sementara dan menyediakan tautan ke bulan yang lain.
func TestBulanBawaanPerFormulir(t *testing.T) {
	srv := serverBulanStabil(t)
	kp := masuk(t, srv, "kapus1")
	ini, lalu := bulanUji(0), bulanUji(1)
	for _, c := range []struct{ rute, want string }{
		{"/rme/laporan/formulir-11", lalu}, {"/rme/laporan/formulir-13", lalu}, {"/rme/laporan/formulir-14", lalu},
		{"/rme/laporan/formulir-10", ini},
	} {
		code, page, _ := kp.get(t, c.rute, nil)
		if code != http.StatusOK {
			t.Fatalf("%s = %d", c.rute, code)
		}
		if got := terpilih(page); len(got) != 1 || got[0] != c.want {
			t.Errorf("%s bawaan = %v, want %s", c.rute, got, c.want)
		}
		if !strings.Contains(page, "bulan berjalan (sementara)</option>") || !strings.Contains(page, "bulan lalu</option>") {
			t.Errorf("%s: pemilih harus menandai bulan berjalan (sementara) dan bulan lalu", c.rute)
		}
		if c.want == lalu {
			if !strings.Contains(page, `href="`+c.rute+`?bulan=`+ini+`">Lihat bulan berjalan`) {
				t.Errorf("%s: tautan Lihat bulan berjalan tidak ada", c.rute)
			}
		} else if !strings.Contains(page, "Bulan berjalan (sementara)") || !strings.Contains(page, `href="`+c.rute+`?bulan=`+lalu+`">Lihat bulan lalu`) {
			t.Errorf("%s: penanda bulan berjalan dan tautan Lihat bulan lalu tidak ada", c.rute)
		}
	}
	// Dasbor harian memakai bulan berjalan dan menautkan Formulir 14 (atau 11 bila belum ada kasus) ke bulan yang sama.
	if _, page, _ := kp.get(t, "/rme/dasbor", nil); !strings.Contains(page, `formulir-14?bulan=`+ini) && !strings.Contains(page, `formulir-11?bulan=`+ini) {
		t.Error("dasbor harus menautkan Formulir 14 atau 11 ke bulan berjalan")
	}
	// Halaman lain memakai label pemilih yang sama.
	for _, rute := range []string{"/rme/laporan/formulir-5", "/rme/laporan/formulir-15", "/rme/laporan/formulir-19", "/rme/laporan/wilayah", "/rme/laporan/pws"} {
		if _, page, _ := kp.get(t, rute, nil); !strings.Contains(page, "bulan berjalan (sementara)</option>") {
			t.Errorf("%s: label pemilih bulan berjalan tidak ada", rute)
		}
	}
}

// TestBulanKeteranganDataDiBerjalan: bulan lalu kosong, bulan berjalan berisi: keterangan dengan tautan.
func TestBulanKeteranganDataDiBerjalan(t *testing.T) {
	srv := serverBulanStabil(t)
	lk := masuk(t, srv, "loket1")
	if code, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("daftar = %d %q", code, h.Get("Location"))
	}
	kp := masuk(t, srv, "kapus1")
	for _, rute := range []string{"/rme/laporan/formulir-11", "/rme/laporan/formulir-14", "/rme/laporan/formulir-10"} {
		_, page, _ := kp.get(t, rute+"?bulan="+bulanUji(2), nil)
		if !strings.Contains(page, "Data bulan ini ada di bulan berjalan") || !strings.Contains(page, `href="`+rute+`?bulan=`+bulanUji(0)+`">Lihat bulan berjalan`) {
			t.Errorf("%s bulan kosong: keterangan data di bulan berjalan tidak tampil", rute)
		}
		if _, page, _ := kp.get(t, rute+"?bulan="+bulanUji(0), nil); strings.Contains(page, "Data bulan ini ada di bulan berjalan") {
			t.Errorf("%s bulan berjalan: keterangan tidak boleh tampil", rute)
		}
	}
}

// TestBulanLamaTanpaSnapshotBukanNol: bulan di luar jendela memori tanpa snapshot menampilkan empty state, tanpa
// tabel dan tanpa angka 0; unduhan ditolak dengan pesan, bukan berkas berisi 0.
func TestBulanLamaTanpaSnapshotBukanNol(t *testing.T) {
	srv := serverBulanStabil(t)
	kp := masuk(t, srv, "kapus1")
	lama := bulanUji(10)
	for _, c := range []struct{ rute, nama string }{
		{"/rme/laporan/formulir-11", "Formulir 11"}, {"/rme/laporan/formulir-13", "Formulir 13"},
		{"/rme/laporan/formulir-14", "Formulir 14"}, {"/rme/laporan/formulir-10", "Formulir 10"},
	} {
		code, page, _ := kp.get(t, c.rute+"?bulan="+lama, nil)
		if code != http.StatusOK {
			t.Fatalf("%s bulan lama = %d, want 200", c.rute, code)
		}
		if !strings.Contains(page, `class="empty"`) || !strings.Contains(page, "Data "+c.nama+" untuk ") || !strings.Contains(page, "belum tersedia.") {
			t.Errorf("%s bulan lama: empty state tidak tampil", c.rute)
		}
		for _, dilarang := range []string{"lk-tbl", "Unduh Excel (.xlsx)", "Belum ada kasus", "<strong>0</strong>", "Angka resmi saat tutup buku"} {
			if strings.Contains(page, dilarang) {
				t.Errorf("%s bulan lama: tidak boleh memuat %q", c.rute, dilarang)
			}
		}
		if got := terpilih(page); len(got) != 1 || got[0] != lama {
			t.Errorf("%s bulan lama: pemilih menunjukkan %v, want %s", c.rute, got, lama)
		}
		if !strings.Contains(page, "Lihat bulan berjalan") {
			t.Errorf("%s bulan lama: aksi Lihat bulan berjalan tidak ada", c.rute)
		}
		if code, body, _ := kp.get(t, c.rute+".xlsx?bulan="+lama, nil); code != http.StatusNotFound || !strings.Contains(body, "belum tersedia") {
			t.Errorf("%s.xlsx bulan lama = %d %q, want 404 dengan pesan", c.rute, code, body)
		}
	}
	// Lingkup kabupaten tidak membaca snapshot per Puskesmas, jadi bulan lama juga belum tersedia.
	dk := masuk(t, srv, "dinkes1")
	if code, page, _ := dk.get(t, "/rme/laporan/formulir-11?lingkup=kab&bulan="+lama, nil); code != http.StatusOK || !strings.Contains(page, "belum tersedia.") || strings.Contains(page, "lk-tbl") {
		t.Errorf("Formulir 11 kabupaten bulan lama = %d, harus empty state", code)
	}
}

// TestBulanTidakValidDitolakAman: nilai ?bulan= yang tidak valid atau belum tiba tidak menimbulkan galat dan tidak
// dipantulkan ke halaman; layar memakai bawaan dan memberi tahu petugas.
func TestBulanTidakValidDitolakAman(t *testing.T) {
	srv := serverBulanStabil(t)
	kp := masuk(t, srv, "kapus1")
	depan := time.Now().In(loket.WIB).AddDate(0, 1, 0).Format("2006-01")
	for _, q := range []string{depan, "2099-01", "2027-13", "2027-00", "abc", "2027-3", "2027-03-01", "<script>alert(1)</script>", "' OR 1=1 --", "%00", strings.Repeat("9", 4000)} {
		for _, c := range []struct{ rute, want string }{
			{"/rme/laporan/formulir-11", bulanUji(1)}, {"/rme/laporan/formulir-14", bulanUji(1)}, {"/rme/laporan/formulir-10", bulanUji(0)},
		} {
			code, page, _ := kp.get(t, c.rute+"?bulan="+url.QueryEscape(q), nil)
			if code != http.StatusOK {
				t.Errorf("%s bulan %.20q = %d, want 200", c.rute, q, code)
				continue
			}
			if !strings.Contains(page, "tidak dikenal atau belum tiba") {
				t.Errorf("%s bulan %.20q: petugas harus diberi tahu", c.rute, q)
			}
			if got := terpilih(page); len(got) != 1 || got[0] != c.want {
				t.Errorf("%s bulan %.20q: bawaan %v, want %s", c.rute, q, got, c.want)
			}
			if strings.Contains(page, "alert(1)") || strings.Contains(page, "OR 1=1") {
				t.Errorf("%s bulan %.20q: nilai masukan dipantulkan", c.rute, q)
			}
		}
		// Unduhan memakai bawaan juga, tanpa galat.
		if code, _, hx := kp.get(t, "/rme/laporan/formulir-11.xlsx?bulan="+url.QueryEscape(q), nil); code != http.StatusOK || !strings.Contains(hx.Get("Content-Disposition"), bulanUji(1)) {
			t.Errorf("formulir-11.xlsx bulan %.20q = %d %q", q, code, hx.Get("Content-Disposition"))
		}
	}
	// Bulan yang valid dan sah tidak memicu pemberitahuan.
	if _, page, _ := kp.get(t, "/rme/laporan/formulir-11?bulan="+bulanUji(0), nil); strings.Contains(page, "tidak dikenal atau belum tiba") {
		t.Error("bulan sah tidak boleh ditolak")
	}
}

// TestBulanXLSXMengikutiBulan: nama berkas, judul lembar, dan tautan unduh mengikuti bulan yang dipilih; tanpa
// ?bulan= mengikuti bawaan formulir.
func TestBulanXLSXMengikutiBulan(t *testing.T) {
	srv := serverBulanStabil(t)
	kp := masuk(t, srv, "kapus1")
	ini, lalu := bulanUji(0), bulanUji(1)
	judul := func(rute, sheet, bulan string) (string, string) {
		t.Helper()
		code, body, hx := kp.get(t, rute+".xlsx?bulan="+bulan, nil)
		if code != http.StatusOK || !strings.Contains(hx.Get("Content-Type"), "spreadsheetml") {
			t.Fatalf("%s.xlsx %s = %d %s", rute, bulan, code, hx.Get("Content-Type"))
		}
		wb, err := excelize.OpenReader(bytes.NewReader([]byte(body)))
		if err != nil {
			t.Fatalf("buka xlsx %s: %v", rute, err)
		}
		defer func() { _ = wb.Close() }()
		a1, err := wb.GetCellValue(sheet, "A1")
		if err != nil {
			t.Fatalf("A1 %s: %v", rute, err)
		}
		return hx.Get("Content-Disposition"), a1
	}
	for _, c := range []struct{ rute, sheet string }{
		{"/rme/laporan/formulir-11", "Formulir 11"}, {"/rme/laporan/formulir-13", "Formulir 13"}, {"/rme/laporan/formulir-14", "Formulir 14"},
	} {
		nama, a1 := judul(c.rute, c.sheet, ini)
		if !strings.Contains(nama, ini+".xlsx") || !strings.Contains(a1, "(sementara, bulan berjalan)") {
			t.Errorf("%s bulan berjalan: %q, A1 %q", c.rute, nama, a1)
		}
		nama, a1 = judul(c.rute, c.sheet, lalu)
		if !strings.Contains(nama, lalu+".xlsx") || strings.Contains(a1, "sementara") {
			t.Errorf("%s bulan lalu: %q, A1 %q", c.rute, nama, a1)
		}
	}
	if code, _, hx := kp.get(t, "/rme/laporan/formulir-10.xlsx?bulan="+ini, nil); code != http.StatusOK || !strings.Contains(hx.Get("Content-Disposition"), "formulir-10-") || !strings.Contains(hx.Get("Content-Disposition"), ini+".xlsx") {
		t.Errorf("formulir-10.xlsx bulan berjalan = %d %q", code, hx.Get("Content-Disposition"))
	}
	// Tanpa ?bulan= unduhan mengikuti bawaan masing-masing formulir.
	for _, c := range []struct{ rute, want string }{
		{"/rme/laporan/formulir-11", lalu}, {"/rme/laporan/formulir-14", lalu}, {"/rme/laporan/formulir-10", ini},
	} {
		if _, _, hx := kp.get(t, c.rute+".xlsx", nil); !strings.Contains(hx.Get("Content-Disposition"), c.want+".xlsx") {
			t.Errorf("%s.xlsx tanpa bulan = %q, want bulan %s", c.rute, hx.Get("Content-Disposition"), c.want)
		}
	}
	// Tombol unduh di layar membawa bulan terpilih dan lingkup sebagai parameter terpisah (bukan "bulan%3d...").
	_, page, _ := kp.get(t, "/rme/laporan/formulir-11?bulan="+ini+"&lingkup=luar", nil)
	if !strings.Contains(page, `formulir-11.xlsx?bulan=`+ini+`&amp;lingkup=luar"`) {
		t.Errorf("tautan unduh Formulir 11 harus memuat bulan dan lingkup terpilih")
	}
	_, page, _ = kp.get(t, "/rme/laporan/formulir-10?bulan="+lalu, nil)
	if !strings.Contains(page, `formulir-10.xlsx?bulan=`+lalu+`"`) {
		t.Errorf("tautan unduh Formulir 10 harus memuat bulan terpilih")
	}
}

// TestIsianFormulir10MengikutiAturanBulan: POST isian memakai aturan bulan yang sama dengan layar. Tanpa bulan,
// isian masuk ke bulan berjalan (bawaan Formulir 10). Bulan tidak valid, belum tiba, atau di luar jendela ditolak
// dengan pesan dan tidak disimpan ke bulan lain.
func TestIsianFormulir10MengikutiAturanBulan(t *testing.T) {
	srv := serverBulanStabil(t)
	kp := masuk(t, srv, "kapus1")
	ini := bulanUji(0)
	const rute = "/rme/laporan/formulir-10/isian"
	nilaiDi := func(bulan string) string {
		t.Helper()
		_, page, _ := kp.get(t, "/rme/laporan/formulir-10?bulan="+bulan, nil)
		m := regexp.MustCompile(`name="b_I\.7"[^>]*value="(\d*)"`).FindStringSubmatch(page)
		if m == nil {
			return ""
		}
		return m[1]
	}
	if code, _ := kp.post(t, rute, url.Values{"b_I.7": {"5"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan tanpa bulan = %d, want 303", code)
	}
	if got := nilaiDi(ini); got != "5" {
		t.Errorf("isian tanpa bulan harus masuk bulan berjalan %s, nilai di sana %q", ini, got)
	}
	if got := nilaiDi(bulanUji(1)); got == "5" {
		t.Error("isian tanpa bulan tidak boleh masuk bulan lalu")
	}
	for _, c := range []struct{ nama, bulan, pesan string }{
		{"di luar jendela", bulanUji(10), "3 bulan terakhir"},
		{"tidak valid", "2026-13", "tidak dikenal atau belum tiba"},
		{"belum tiba", time.Now().In(loket.WIB).AddDate(0, 2, 0).Format("2006-01"), "tidak dikenal atau belum tiba"},
	} {
		code, page := kp.post(t, rute, url.Values{"bulan": {c.bulan}, "b_I.7": {"9"}}, nil)
		if code != http.StatusUnprocessableEntity || !strings.Contains(page, c.pesan) || !strings.Contains(page, "isian tidak disimpan") {
			t.Errorf("bulan %s (%s): kode %d, pesan %q tidak ada", c.bulan, c.nama, code, c.pesan)
		}
	}
	if got := nilaiDi(ini); got != "5" {
		t.Errorf("isian ditolak tidak boleh mengubah bulan berjalan: %q", got)
	}
}
