package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

var layarGFK = []string{"/gfk", "/gfk/stok", "/gfk/stok/terima", "/gfk/lplpo", "/gfk/lplpo/pkm-mantangai", "/gfk/sbbk"}

func masukGFK(t *testing.T, k *klien, user, sandi string, tambah url.Values) (int, jawabMasuk) {
	t.Helper()
	form := url.Values{"username": {user}, "password": {sandi}}
	for key, v := range tambah {
		form[key] = v
	}
	code, body, _ := k.do(t, k.tahan, http.MethodPost, "/login/gfk", form, nil)
	var j jawabMasuk
	if err := json.Unmarshal([]byte(body), &j); err != nil {
		t.Fatalf("jawaban masuk bukan JSON: %v (%s)", err, body)
	}
	return code, j
}

// TestGFKLoginDanAkses: portal GFK memakai akun dan sesi sungguhan, hanya peran gfk yang membuka /gfk, dan tanpa
// sesi diarahkan ke portal GFK.
func TestGFKLoginDanAkses(t *testing.T) {
	srv := testServer(t)
	if code, j := masukGFK(t, tamu(t, srv), "gfk1", "salah", nil); code != http.StatusUnauthorized || j.OK {
		t.Errorf("kata sandi salah = %d %+v, want 401", code, j)
	}
	code, j := masukGFK(t, tamu(t, srv), "gfk1", "demo", nil)
	if code != http.StatusOK || !j.OK || j.Next != "/gfk" {
		t.Fatalf("masuk gfk1 = %d %+v, want OK dan Next /gfk", code, j)
	}
	for next, want := range map[string]string{"/gfk/sbbk": "/gfk/sbbk", "//evil.test/gfk": "/gfk", "/gfkx": "/gfk", "/gfk/../x": "/gfk"} {
		if _, j := masukGFK(t, tamu(t, srv), "gfk1", "demo", url.Values{"next": {next}}); j.Next != want {
			t.Errorf("next=%q menghasilkan %q, want %q", next, j.Next, want)
		}
	}
	if _, page, _ := tamu(t, srv).get(t, "/login/gfk", nil); !strings.Contains(page, "<code>gfk1</code>") || strings.Contains(page, "<code>loket1</code>") {
		t.Error("layar masuk GFK hanya boleh menyebut akun contoh gfk1")
	}
	for _, path := range layarGFK {
		code, _, h := tamu(t, srv).getTahan(t, path)
		if code != http.StatusSeeOther || !strings.HasPrefix(h.Get("Location"), "/login/gfk?next="+url.QueryEscape(path)) {
			t.Errorf("tanpa sesi GET %s = %d %q, want 303 ke /login/gfk", path, code, h.Get("Location"))
		}
	}
	for _, user := range []string{"apoteker1", "kapus1", "admin1", "dokter1", "loket1", "lab1", "pustu1", "dinkes1"} {
		k := masuk(t, srv, user)
		for _, path := range layarGFK {
			if code, _, _ := k.get(t, path, nil); code != http.StatusForbidden {
				t.Errorf("%s membuka %s = %d, want 403", user, path, code)
			}
		}
		if code, _ := k.post(t, "/gfk/sbbk", url.Values{"tujuan": {"pkm-mantangai"}}, nil); code != http.StatusForbidden {
			t.Errorf("%s membuat SBBK = %d, want 403", user, code)
		}
	}
	gk := masuk(t, srv, "gfk1")
	for _, path := range layarGFK {
		if code, page, _ := gk.get(t, path, nil); code != http.StatusOK || !strings.Contains(page, "GFK Kabupaten") || strings.Contains(page, "Terjadi gangguan") {
			t.Errorf("gfk1 membuka %s = %d", path, code)
		}
	}
}

// TestGFKZeroPatientData (AGENTS 3.2): peran gfk ditolak di seluruh layar yang memuat data pasien, kunjungan, resep,
// laporan klinis, atau ruang kerja lain.
func TestGFKZeroPatientData(t *testing.T) {
	srv := testServer(t)
	gk := masuk(t, srv, "gfk1")
	for _, path := range []string{"/rme/loket", "/rme/loket/pasien", "/rme/loket/kasir", "/rme/poli", "/rme/apotek", "/rme/lab", "/rme/igd", "/rme/pustu",
		"/rme/laporan/pmk", "/rme/laporan/wilayah?lingkup=kab", "/rme/dasbor", "/rme/admin/jadwal", "/rme/kinerja", "/rme/manajemen/p1", "/dinkes", "/dinkes/sinkron"} {
		if code, _, _ := gk.get(t, path, nil); code != http.StatusForbidden {
			t.Errorf("gfk1 membuka %s = %d, want 403", path, code)
		}
	}
	// Halaman GFK tidak memuat NIK atau nama pasien dari data contoh Loket.
	for _, path := range layarGFK {
		_, page, _ := gk.get(t, path, nil)
		for _, terlarang := range []string{"NIK", "No. RM", "Diagnosis", "SOAP"} {
			if strings.Contains(page, terlarang) {
				t.Errorf("%s memuat %q", path, terlarang)
			}
		}
	}
}

// TestGFKSBBKTerlihatDiApotekPuskesmas: SBBK dari GFK menambah stok Apotek Puskesmas tujuan, dan apoteker melihat
// penerimaannya di riwayat mutasi tanpa dapat membuka layar GFK.
func TestGFKSBBKTerlihatDiApotekPuskesmas(t *testing.T) {
	srv := testServer(t)
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	kfa := cat.KFAPaket()[0]
	gk := masuk(t, srv, "gfk1")
	code, _, h := gk.do(t, gk.tahan, http.MethodPost, "/gfk/sbbk", url.Values{"tujuan": {"pkm-mantangai"}, "j_" + kfa: {"25"}}, nil)
	if code != http.StatusSeeOther || !strings.HasPrefix(h.Get("Location"), "/gfk/sbbk/cetak?nomor=") {
		t.Fatalf("buat SBBK = %d %q", code, h.Get("Location"))
	}
	if code, page, _ := gk.get(t, h.Get("Location"), nil); code != http.StatusOK || !strings.Contains(page, "Puskesmas Mantangai") {
		t.Errorf("cetak SBBK = %d", code)
	}
	_, stok, _ := masuk(t, srv, "apoteker1").get(t, "/rme/apotek/stok", nil)
	if !strings.Contains(stok, "SBBK SBBK/GFK/") {
		t.Error("riwayat mutasi Apotek Puskesmas harus memuat penerimaan SBBK")
	}
}
