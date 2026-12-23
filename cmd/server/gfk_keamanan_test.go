package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// TestGFKAksesLengkapSemuaRute melengkapi matriks penolakan 403 bagi seluruh peran non-GFK pada rute GFK
// yang belum tercakup TestGFKLoginDanAkses (radar, cetak/PDF SBBK, dan seluruh POST mutasi).
func TestGFKAksesLengkapSemuaRute(t *testing.T) {
	srv := testServer(t)
	gets := []string{"/gfk/radar", "/gfk/sbbk/cetak", "/gfk/sbbk/pdf"}
	posts := []struct {
		path string
		form url.Values
	}{
		{"/gfk/stok/terima", url.Values{"kfa": {"92001267"}, "batch": {"UJI"}, "jumlah": {"1"}}},
		{"/gfk/stok/1/koreksi", url.Values{"jenis": {"KOREKSI"}, "fisik": {"1"}, "alasan": {"uji akses"}}},
		{"/gfk/sbbk", url.Values{"tujuan": {"pkm-mantangai"}}},
	}
	for _, user := range []string{
		"apoteker1", "pustu1", "admin1", "dinkes1", "admindinkes1", "dinkes2",
		"dokter1", "perawat1", "bidan1", "loket1", "kapus1", "lab1", "labkesda1", "kader1",
	} {
		k := masuk(t, srv, user)
		for _, path := range gets {
			if code, _, _ := k.getTahan(t, path); code != http.StatusForbidden {
				t.Errorf("%s GET %s = %d, want 403", user, path, code)
			}
		}
		for _, p := range posts {
			if code, _ := k.post(t, p.path, p.form, nil); code != http.StatusForbidden {
				t.Errorf("%s POST %s = %d, want 403", user, p.path, code)
			}
		}
	}
}

// TestGFKZeroPatientDataLanjutan memverifikasi radar, lembar cetak SBBK, dan endpoint bersama /rme/notifikasi
// tidak membocorkan data pasien ke peran gfk, serta menolak akses ke Labkesda dan halaman periksa.
func TestGFKZeroPatientDataLanjutan(t *testing.T) {
	srv := testServer(t)
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	kfa := cat.KFAPaket()[0]
	gk := masuk(t, srv, "gfk1")

	for _, path := range []string{"/labkesda", "/rme/poli/periksa/V-1"} {
		if code, _, _ := gk.getTahan(t, path); code != http.StatusForbidden {
			t.Errorf("gfk1 GET %s = %d, want 403", path, code)
		}
	}
	if code, body, _ := gk.get(t, "/rme/notifikasi", nil); code != http.StatusOK || !strings.Contains(body, `"total":0`) || !strings.Contains(body, `"butir":[]`) {
		t.Errorf("gfk1 GET /rme/notifikasi = %d %q, want daftar kosong", code, body)
	}
	code, _, h := gk.do(t, gk.tahan, http.MethodPost, "/gfk/sbbk", url.Values{"tujuan": {"pkm-mantangai"}, "j_" + kfa: {"5"}}, nil)
	if code != http.StatusSeeOther {
		t.Fatalf("gfk1 buat SBBK = %d", code)
	}
	for _, path := range []string{"/gfk/radar", h.Get("Location")} {
		code, body, _ := gk.get(t, path, nil)
		if code != http.StatusOK {
			t.Fatalf("gfk1 GET %s = %d", path, code)
		}
		for _, terlarang := range []string{"NIK", "No. RM", "Diagnosis", "SOAP"} {
			if strings.Contains(body, terlarang) {
				t.Errorf("%s memuat %q", path, terlarang)
			}
		}
	}
}

// TestIsolasiDistribusiAntarPuskesmasDanPustu memastikan Apoteker tidak bisa mengirim ke desa Puskesmas lain,
// dapat mengirim ke desa wilayahnya, dan nakes Pustu hanya menerima kiriman desanya satu kali.
func TestIsolasiDistribusiAntarPuskesmasDanPustu(t *testing.T) {
	srv := testServer(t)
	apt := masuk(t, srv, "apoteker1")
	pst := masuk(t, srv, "pustu1")

	code, body, _ := apt.get(t, "/rme/apotek/distribusi", nil)
	if code != http.StatusOK {
		t.Fatalf("apoteker1 GET /rme/apotek/distribusi = %d", code)
	}
	mBatch := regexp.MustCompile(`name="j_(\d+)"`).FindStringSubmatch(body)
	if len(mBatch) < 2 {
		t.Fatal("input batch distribusi tidak ditemukan")
	}
	batchID := mBatch[1]

	// Desa nyata milik Puskesmas lain (Murung Keramat, Puskesmas Panamas) harus ditolak 422.
	if code, _ := apt.post(t, "/rme/apotek/distribusi", url.Values{"desa": {"62.03.01.1006"}, "j_" + batchID: {"1"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("kirim ke desa Puskesmas lain = %d, want 422", code)
	}
	// Kirim valid ke desa penugasan pustu1 (Mantangai -> Pulau Kaladan).
	code, _, h := apt.do(t, apt.tahan, http.MethodPost, "/rme/apotek/distribusi", url.Values{"desa": {auth.DemoPustuDesa}, "j_" + batchID: {"2"}}, nil)
	if code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "ok=kirim") {
		t.Fatalf("kirim ke desa sendiri = %d %q", code, h.Get("Location"))
	}

	code, bodyPustu, _ := pst.get(t, "/rme/pustu", nil)
	if code != http.StatusOK {
		t.Fatalf("pustu1 GET /rme/pustu = %d", code)
	}
	mDO := regexp.MustCompile(`/rme/pustu/kiriman/([^/]+)/terima`).FindStringSubmatch(bodyPustu)
	if len(mDO) < 2 {
		t.Fatal("tombol terima kiriman tidak ditemukan di beranda pustu1")
	}
	doID := mDO[1]

	code, _, h = pst.do(t, pst.tahan, http.MethodPost, "/rme/pustu/kiriman/"+doID+"/terima", url.Values{}, nil)
	if code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "ok=terima") {
		t.Fatalf("pustu1 terima kiriman sah = %d %q", code, h.Get("Location"))
	}
	// Terima ulang dan ID palsu tidak boleh berhasil (dialihkan dengan galat, bukan ok=terima).
	for label, id := range map[string]string{"terima ganda": doID, "ID palsu": "DO-PALSU-000"} {
		_, _, h := pst.do(t, pst.tahan, http.MethodPost, "/rme/pustu/kiriman/"+id+"/terima", url.Values{}, nil)
		if strings.Contains(h.Get("Location"), "ok=terima") {
			t.Errorf("%s tidak boleh menghasilkan ok=terima (%q)", label, h.Get("Location"))
		}
	}
}

// TestGFKSBBKBalapanHTTP memastikan permintaan POST /gfk/sbbk serentak dari satu batch tidak menghasilkan
// HTTP 500, tidak membuat stok negatif, dan setiap SBBK yang berhasil memiliki nomor unik.
func TestGFKSBBKBalapanHTTP(t *testing.T) {
	srv := testServer(t)
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	kfa := cat.KFAPaket()[0]
	gk := masuk(t, srv, "gfk1")

	stokAwal := bacaStokGFK(t, gk, kfa)
	if stokAwal < 10 {
		t.Fatalf("stok awal GFK terlalu kecil: %d", stokAwal)
	}
	// 6 permintaan serentak, masing-masing meminta 40% dari stok awal -> tepat 2 yang boleh berhasil.
	qty := (stokAwal * 4) / 10
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	cookies := gk.ikuti.Jar.Cookies(u)

	type hasil struct {
		status int
		lokasi string
		err    error
	}
	const n = 6
	res := make([]hasil, n)
	var wg sync.WaitGroup
	mulai := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			form := url.Values{"tujuan": {"pkm-mantangai"}, "j_" + kfa: {strconv.Itoa(qty)}}
			req, rerr := http.NewRequest(http.MethodPost, srv.URL+"/gfk/sbbk", strings.NewReader(form.Encode()))
			if rerr != nil {
				res[idx] = hasil{err: fmt.Errorf("buat request: %w", rerr)}
				return
			}
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			for _, c := range cookies {
				req.AddCookie(c)
			}
			<-mulai
			resp, derr := cli.Do(req)
			if derr != nil {
				res[idx] = hasil{err: fmt.Errorf("kirim request: %w", derr)}
				return
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			res[idx] = hasil{status: resp.StatusCode, lokasi: resp.Header.Get("Location")}
		}(i)
	}
	close(mulai)
	wg.Wait()

	berhasil := 0
	ditolak := 0
	lokasiUnik := map[string]bool{}
	for i, r := range res {
		if r.err != nil {
			t.Fatalf("permintaan %d galat: %v", i, r.err)
		}
		switch r.status {
		case http.StatusSeeOther:
			berhasil++
			if lokasiUnik[r.lokasi] {
				t.Errorf("nomor/lokasi SBBK ganda: %s", r.lokasi)
			}
			lokasiUnik[r.lokasi] = true
		case http.StatusUnprocessableEntity:
			ditolak++
		default:
			t.Errorf("permintaan %d status tak terduga = %d", i, r.status)
		}
	}
	stokAkhir := bacaStokGFK(t, gk, kfa)
	if berhasil != 2 || ditolak != n-2 || stokAkhir != stokAwal-2*qty || stokAkhir < 0 {
		t.Errorf("balapan SBBK: berhasil=%d ditolak=%d stokAwal=%d qty=%d stokAkhir=%d; want 2, %d, %d",
			berhasil, ditolak, stokAwal, qty, stokAkhir, n-2, stokAwal-2*qty)
	}
}

func bacaStokGFK(t *testing.T, gk *klien, kfa string) int {
	t.Helper()
	code, body, _ := gk.get(t, "/gfk/sbbk", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /gfk/sbbk = %d", code)
	}
	re := regexp.MustCompile(`KFA ` + regexp.QuoteMeta(kfa) + `</span></td><td class="small">[^<]+</td><td class="r num">(\d+)</td>`)
	m := re.FindStringSubmatch(body)
	if len(m) < 2 {
		t.Fatalf("baris stok KFA %s tidak ditemukan di /gfk/sbbk", kfa)
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		t.Fatalf("angka stok tidak valid %q: %v", m[1], err)
	}
	return n
}
