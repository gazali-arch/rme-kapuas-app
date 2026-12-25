package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// kunjunganDenganUsulan mendaftarkan pasien umum, mengisi order lab (GDS, Hb), resep, dan menyelesaikan pemeriksaan.
// Usulan: Gula Darah 15.000 + Hb 20.000 + Paket I 15.000 = Rp50.000, di luar A.1 Rp10.000.
func kunjunganDenganUsulan(t *testing.T, srv *httptest.Server, pasien string) (lk *klien, vid string) {
	t.Helper()
	lk = masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/"+pasien, url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	vid = m[1]
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	dok.post(t, "/rme/poli/"+vid+"/simpan/penunjang", url.Values{"lab": {"GDS", "HB"}}, nil)
	dok.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {"92001267"}}, nil)
	dok.post(t, "/rme/poli/"+vid+"/resep/0/ubah", url.Values{"dosis": {"3 x 1 tablet"}, "jumlah": {"10"}}, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d", code)
	}
	return lk, vid
}

func TestKasirBayarTanpaKonfirmasiDitolakSaatAdaUsulan(t *testing.T) {
	srv := testServer(t)
	lk, vid := kunjunganDenganUsulan(t, srv, "P-0008")
	bayar := "/rme/loket/kasir/" + vid + "/bayar"

	for nama, form := range map[string]url.Values{
		"tanpa parameter":        {"metode": {"Tunai"}},
		"usulan tanpa alasan":    {"metode": {"Tunai"}, "usulan": {"tanpa"}},
		"alasan teks bebas":      {"metode": {"Tunai"}, "usulan": {"tanpa"}, "alasan": {"pasien bawa obat"}},
		"alasan kode tak sah":    {"metode": {"Tunai"}, "usulan": {"tanpa"}, "alasan": {"RAHASIA"}},
		"konfirmasi tak dikenal": {"metode": {"Tunai"}, "usulan": {"ya"}},
	} {
		code, body := lk.post(t, bayar, form, nil)
		if code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: bayar = %d, want 422: %.300s", nama, code, body)
		}
		for _, want := range []string{"Usulan belum masuk rincian", "Masukkan usulan lalu bayar", "Bayar tanpa usulan", "Rp 50.000", "Gula Darah", "Hemoglobin/Stick HB", "Obat Paket I", "Pasien membawa obat sendiri", "Pemeriksaan dibatalkan", "Ditanggung program", "Lainnya"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: halaman konfirmasi tanpa %q", nama, want)
			}
		}
		if strings.Contains(body, "Paracetamol") || strings.Contains(body, "Glukosa sewaktu") {
			t.Errorf("%s: konfirmasi kasir memuat data klinis", nama)
		}
	}
	// Belum ada pembayaran yang terjadi.
	if code, _, _ := lk.get(t, "/rme/loket/kuitansi/"+vid, nil); code != http.StatusNotFound {
		t.Errorf("kuitansi tercetak padahal bayar ditolak = %d, want 404", code)
	}
	if _, page, _ := lk.get(t, "/rme/loket/kasir/"+vid, nil); !strings.Contains(page, "Terima Rp 10.000") {
		t.Error("rincian berubah setelah bayar ditolak")
	}
	// Izin peran tetap: dokter tidak dapat membayar.
	if code, _ := masuk(t, srv, "dokter1").post(t, bayar, url.Values{"metode": {"Tunai"}, "usulan": {"tanpa"}, "alasan": {"LAINNYA"}}, nil); code != http.StatusForbidden {
		t.Errorf("dokter membayar = %d, want 403", code)
	}
}

func TestKasirMasukkanUsulanLaluBayar(t *testing.T) {
	srv := testServer(t)
	lk, vid := kunjunganDenganUsulan(t, srv, "P-0008")
	bayar := "/rme/loket/kasir/" + vid + "/bayar"
	if code, body := lk.post(t, bayar, url.Values{"metode": {"Tunai"}, "usulan": {"masukkan"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("masukkan lalu bayar = %d: %.300s", code, body)
	}
	_, kw, _ := lk.get(t, "/rme/loket/kuitansi/"+vid, nil)
	for _, want := range []string{"KW/MANTANGAI/", "Gula Darah", "Hemoglobin/Stick HB", "Obat Paket I", "Rp 60.000"} {
		if !strings.Contains(kw, want) {
			t.Errorf("kuitansi tanpa %q", want)
		}
	}
	// Idempoten: bayar kedua ditolak seperti sebelumnya dan kuitansi tidak berubah.
	code, body := lk.post(t, bayar, url.Values{"metode": {"Tunai"}, "usulan": {"masukkan"}}, nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "Rincian sudah ditutup") {
		t.Errorf("bayar kedua = %d, want 422 'Rincian sudah ditutup'", code)
	}
	if _, kw2, _ := lk.get(t, "/rme/loket/kuitansi/"+vid, nil); kw2 != kw {
		t.Error("kuitansi berubah setelah bayar kedua")
	}
	_, rekap, _ := lk.get(t, "/rme/loket/kasir/rekap?tanggal="+time.Now().In(loket.WIB).Format("2006-01-02"), nil)
	if !strings.Contains(rekap, "Rp 60.000") {
		t.Error("rekap tidak memuat penerimaan Rp 60.000")
	}
}

func TestKasirBayarTanpaUsulanDenganAlasanDanRekap(t *testing.T) {
	srv := testServer(t)
	lk, vid := kunjunganDenganUsulan(t, srv, "P-0008")
	bayar := "/rme/loket/kasir/" + vid + "/bayar"
	if code, body := lk.post(t, bayar, url.Values{"metode": {"Tunai"}, "usulan": {"tanpa"}, "alasan": {"OBAT_SENDIRI"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("bayar tanpa usulan = %d: %.300s", code, body)
	}
	_, kw, _ := lk.get(t, "/rme/loket/kuitansi/"+vid, nil)
	if !strings.Contains(kw, "Rp 10.000") || strings.Contains(kw, "Hemoglobin") || strings.Contains(kw, "Obat Paket") {
		t.Errorf("kuitansi bayar tanpa usulan harus hanya A.1 Rp10.000")
	}
	if code, _ := lk.post(t, bayar, url.Values{"metode": {"Tunai"}, "usulan": {"tanpa"}, "alasan": {"LAINNYA"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("bayar kedua = %d, want 422", code)
	}

	lk2, vid2 := kunjunganDenganUsulan(t, srv, "P-0007")
	if code, body := lk2.post(t, "/rme/loket/kasir/"+vid2+"/bayar", url.Values{"metode": {"QRIS (simulasi)"}, "usulan": {"tanpa"}, "alasan": {"DITANGGUNG_PROGRAM"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("bayar tanpa usulan kedua = %d: %.300s", code, body)
	}

	tgl := time.Now().In(loket.WIB).Format("2006-01-02")
	_, rekap, _ := lk.get(t, "/rme/loket/kasir/rekap?tanggal="+tgl, nil)
	if !strings.Contains(rekap, "Pembayaran tanpa usulan layanan") {
		t.Fatal("rekap tanpa bagian pembayaran tanpa usulan")
	}
	for kode, jumlah := range map[string]string{"OBAT_SENDIRI": "1", "DITANGGUNG_PROGRAM": "1", "PEMERIKSAAN_BATAL": "0", "LAINNYA": "0"} {
		re := regexp.MustCompile(`<td class="mono">` + kode + `</td><td class="r mono">` + jumlah + `</td>`)
		if !re.MatchString(rekap) {
			t.Errorf("rekap: baris %s dengan jumlah %s tidak ditemukan", kode, jumlah)
		}
	}
	if strings.Contains(rekap, "Paulus Dummy") {
		t.Error("rekap memuat nama pasien")
	}
	if code, body, _ := lk.get(t, "/rme/loket/kasir/rekap.xlsx?tanggal="+tgl, nil); code != http.StatusOK || len(body) == 0 {
		t.Errorf("rekap.xlsx = %d", code)
	}
}

// Perilaku lama: tanpa usulan belum masuk, bayar langsung berjalan. JKN tidak terpengaruh.
func TestKasirTanpaUsulanDanJKNTidakBerubah(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	if code, body := lk.post(t, "/rme/loket/kasir/"+m[1]+"/bayar", url.Values{"metode": {"Tunai"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("bayar tanpa usulan = %d: %.300s", code, body)
	}
	// Parameter konfirmasi tanpa usulan belum masuk diabaikan dan tidak menyimpan alasan.
	_, _, h = lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0007", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m2 := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m2 == nil {
		t.Fatalf("daftar kedua gagal: %q", h.Get("Location"))
	}
	if code, body := lk.post(t, "/rme/loket/kasir/"+m2[1]+"/bayar", url.Values{"metode": {"Tunai"}, "usulan": {"tanpa"}, "alasan": {"LAINNYA"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("bayar dengan parameter berlebih = %d: %.300s", code, body)
	}
	_, rekap, _ := lk.get(t, "/rme/loket/kasir/rekap?tanggal="+time.Now().In(loket.WIB).Format("2006-01-02"), nil)
	if !regexp.MustCompile(`<td class="mono">LAINNYA</td><td class="r mono">0</td>`).MatchString(rekap) {
		t.Error("alasan tersimpan padahal tidak ada usulan yang dilewati")
	}

	// JKN: ditanggung, tidak ada konfirmasi usulan dan tidak ada pungutan.
	_, _, h = lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0004", url.Values{
		"poli": {"SEHAT|Ns. Contoh E"}, "penjamin": {"BPJS"}, "setuju": {"PASIEN_TERTULIS"}, "jenis": {"CKG"}, "lanjut": {"1"},
	}, nil)
	mj := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if mj == nil {
		t.Fatalf("daftar JKN gagal: %q", h.Get("Location"))
	}
	code, body := lk.post(t, "/rme/loket/kasir/"+mj[1]+"/bayar", url.Values{"metode": {"Tunai"}}, nil)
	if code != http.StatusUnprocessableEntity || strings.Contains(body, "Usulan belum masuk rincian") {
		t.Errorf("bayar JKN = %d; harus ditolak seperti semula tanpa konfirmasi usulan", code)
	}
	if _, page, _ := lk.get(t, "/rme/loket/kasir/"+mj[1], nil); !strings.Contains(page, "ditanggung JKN") {
		t.Error("halaman kasir JKN berubah")
	}
}
