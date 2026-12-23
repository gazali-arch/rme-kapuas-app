package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// TestKunjunganRumahPuskesmas: sub-layanan "Kunjungan rumah" pada Kunjungan Sehat di Puskesmas memakai isian yang sama
// dengan Pustu, dan kunjungan yang selesai masuk rekap mingguan Puskesmas.
func TestKunjunganRumahPuskesmas(t *testing.T) {
	srv := testServer(t)
	loket := masuk(t, srv, "loket1")
	_, _, h := loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/daftar/P-0004", url.Values{
		"poli": {"SEHAT|Ns. Contoh E"}, "penjamin": {"BPJS"}, "setuju": {"PASIEN_TERTULIS"}, "jenis": {"Sehat"}, "lanjut": {"1"},
	}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar Layanan Sehat gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	p := masuk(t, srv, "perawat1")
	p.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	_, page, _ := p.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, `value="kunjungan_rumah"`) || strings.Contains(page, "Alasan kunjungan") {
		t.Error("sub-layanan Kunjungan rumah harus tersedia; isiannya baru muncul setelah dicentang")
	}
	p.post(t, "/rme/poli/"+vid+"/simpan/sehat", url.Values{"layanan": {"kunjungan_rumah"}}, nil)
	_, page, _ = p.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "Alasan kunjungan") || !strings.Contains(page, "Pengendalian penyakit menular (TBC)") {
		t.Error("isian kunjungan rumah harus tampil setelah sub-layanan dicentang")
	}
	if code, body := p.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Pilih alasan kunjungan rumah") {
		t.Errorf("selesai tanpa isian = %d, harus 422", code)
	}
	if code, _ := p.post(t, "/rme/poli/"+vid+"/simpan/rumah", url.Values{"kr_alasan": {"TINDAK_KADER"}, "kr_kelompok": {"LANSIA"}, "kr_kegiatan": {"EDUKASI"}, "kr_hasil": {"BELUM_AKSES"}, "kr_tindak": {"RUJUK"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan rumah = %d", code)
	}
	if code, body := p.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai kunjungan rumah = %d: %.200s", code, body)
	}
	kap := masuk(t, srv, "kapus1")
	code, page, _ := kap.get(t, "/rme/laporan/kunjungan-rumah", nil)
	if code != http.StatusOK || !strings.Contains(page, "Rekap mingguan kunjungan rumah") || !strings.Contains(page, "Belum mendapat pelayanan lengkap atau belum mengakses layanan") || !strings.Contains(page, "Gedung Puskesmas") {
		t.Fatalf("rekap Puskesmas = %d, harus memuat kunjungan gedung", code)
	}
	if !regexp.MustCompile(`Keluarga berisiko yang dikunjungi</td><td class="r mono">1<`).MatchString(page) {
		t.Error("rekap Puskesmas harus menghitung 1 kunjungan")
	}
	pu := tamu(t, srv)
	if code, j, _ := pu.masukCoba(t, "pustu1", "demo"); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk pustu1 = %d", code)
	}
	if code, _, _ := pu.get(t, "/rme/laporan/kunjungan-rumah", nil); code != http.StatusForbidden {
		t.Errorf("rekap Puskesmas untuk nakes Pustu = %d, want 403", code)
	}
	_, page, _ = pu.get(t, "/rme/pustu/mingguan", nil)
	if !regexp.MustCompile(`dikunjungi Pustu</td><td class="r mono">0<`).MatchString(page) {
		t.Error("kunjungan di gedung Puskesmas tidak boleh masuk rekap Pustu")
	}
}
