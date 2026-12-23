package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func daftarGeri(t *testing.T, lk *klien, pasien, poli, jenis string) string {
	t.Helper()
	penjamin := "UMUM"
	if jenis == "Sehat" {
		penjamin = "BPJS"
	}
	code, body, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/"+pasien, url.Values{"poli": {poli}, "penjamin": {penjamin}, "jenis": {jenis}, "lanjut": {"1"}, "setuju": {"PASIEN_TERTULIS"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar %s %s gagal: %d %q", pasien, jenis, code, body)
	}
	return m[1]
}

// TestGeriatriLanjutLayarSakit: bagian tampil untuk lansia (P-0004) pada kunjungan sakit dan tidak untuk dewasa; simpan
// ditolak per isian dengan pesan Indonesia, simpan otomatis tetap menyimpan, peringatan lunak muncul saat selesai.
func TestGeriatriLanjutLayarSakit(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)

	dewasa := daftarGeri(t, lk, "P-0008", "UMUM|dr. Contoh A", "Sakit")
	dok.post(t, "/rme/poli/"+dewasa+"/mulai", nil, nil)
	if _, page, _ := dok.get(t, "/rme/poli/periksa/"+dewasa, nil); strings.Contains(page, `id="geriatri_lanjut"`) {
		t.Error("dewasa tidak boleh mendapat bagian geriatri lanjutan")
	}

	vid := daftarGeri(t, lk, "P-0004", "UMUM|dr. Contoh A", "Sakit")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, `id="geriatri_lanjut"`) {
		t.Fatal("lansia tanpa bagian geriatri lanjutan")
	}
	if strings.Contains(page, `id="geriatri_lanjut" open`) {
		t.Error("bagian kosong harus tertutup")
	}
	aksi := "/rme/poli/" + vid + "/simpan/geriatri_lanjut"
	salah := url.Values{"gl_minicog_total": {"9"}, "gl_ad8_total": {"2"}, "gl_ad8_interp": {"Normal"}}
	if code, tolak := dok.post(t, aksi, salah, nil); code != http.StatusUnprocessableEntity || !strings.Contains(tolak, "Mini-Cog: skor total (0 sampai 5): isi bilangan bulat 0 sampai 5") ||
		!strings.Contains(tolak, `value="9"`) {
		t.Fatalf("simpan dengan isian salah = %d, harus 422 memuat galat per isian dan isian yang diketik", code)
	}
	_, page, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if strings.Contains(page, `id="geriatri_lanjut" open`) {
		t.Error("simpan yang ditolak tidak boleh menyimpan")
	}
	code, auto := dok.post(t, aksi, salah, map[string]string{"X-Autosave": "1"})
	if code != http.StatusOK || !strings.Contains(auto, `"ok":true`) || !strings.Contains(auto, `"gl_minicog_total":"Mini-Cog: skor total (0 sampai 5): isi bilangan bulat 0 sampai 5, tanpa desimal."`) {
		t.Fatalf("simpan otomatis = %d %s, harus tersimpan dengan galat per isian", code, auto)
	}
	ok := url.Values{"gl_minicog_total": {"2"}, "gl_minicog_interp": {"Kemungkinan tidak ada gangguan kognitif"}, "gl_ad8_total": {"2"}, "gl_ad8_interp": {"Normal"}, "gl_presbikusis_ka": {"Ya"}}
	if code, _ := dok.post(t, aksi, ok, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan benar = %d", code)
	}
	_, page, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, `id="geriatri_lanjut" open`) {
		t.Error("bagian terisi harus terbuka")
	}
	_, page = dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{}, nil)
	for _, mau := range []string{`skor Mini-Cog 2 menurut ambang sumber masuk kategori &#34;Kemungkinan gangguan kognitif&#34;`, `skor AD8-INA 2 menurut ambang sumber masuk kategori &#34;Curiga gangguan kognitif atau demensia&#34;`} {
		if !strings.Contains(page, mau) {
			t.Errorf("peringatan selesai tanpa %q", mau)
		}
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d", code)
	}
	if code, _ := dok.post(t, aksi, ok, nil); code != http.StatusConflict {
		t.Errorf("simpan setelah selesai = %d, harus 409 (terkunci)", code)
	}
}

// TestGeriatriLanjutLayarSehat: lansia pada Kunjungan Sehat dapat menyimpan bagian geriatri lanjutan (tidak ditolak
// karena jenis kunjungan), bagian geriatri lama (SKILAS dan AKS) tetap tersimpan, dan bagian khusus sakit tetap ditolak.
func TestGeriatriLanjutLayarSehat(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)
	p := masuk(t, srv, "perawat1")
	vid := daftarGeri(t, lk, "P-0004", "SEHAT|Ns. Contoh E", "Sehat")
	p.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	p.post(t, "/rme/poli/"+vid+"/simpan/sehat", url.Values{"layanan": {"ptm"}, "tb": {"165"}, "bb": {"62"}, "td_sis": {"120"}, "td_dia": {"80"}}, nil)
	_, page, _ := p.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, `id="geriatri_lanjut"`) || !strings.Contains(page, "Skrining PTM dan geriatri lansia") {
		t.Fatal("lansia pada Kunjungan Sehat tanpa bagian geriatri lanjutan")
	}
	aksi := "/rme/poli/" + vid + "/simpan/geriatri_lanjut"
	if code, body := p.post(t, aksi, url.Values{"gl_sppb_total": {"13"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Bagian skrining geriatri lanjutan belum disimpan") {
		t.Errorf("simpan salah pada Sehat = %d, harus 422: %.200s", code, body)
	}
	code, auto := p.post(t, aksi, url.Values{"gl_sppb_total": {"13"}}, map[string]string{"X-Autosave": "1"})
	if code != http.StatusOK || !strings.Contains(auto, `"gl_sppb_total":"SPPB: skor total (0 sampai 12)`) {
		t.Errorf("simpan otomatis pada Sehat = %d %s", code, auto)
	}
	if code, body := p.post(t, aksi, url.Values{"gl_sppb_total": {"7"}, "gl_sppb_interp": {"Mobilitas terbatas"}, "gl_lingkar_betis": {"31,5"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan benar pada Sehat = %d: %.200s", code, body)
	}
	_, page, _ = p.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, `id="geriatri_lanjut" open`) || !strings.Contains(page, `value="31,5"`) {
		t.Error("bagian terisi harus terbuka dengan nilai tersimpan")
	}
	// Bagian lama pada Kunjungan Sehat tidak terpengaruh.
	if code, _ := p.post(t, "/rme/poli/"+vid+"/simpan/geriatri", url.Values{"kog_orientasi": {"Tidak"}}, nil); code != http.StatusSeeOther {
		t.Errorf("simpan geriatri (SKILAS) pada Sehat = %d, harus 303", code)
	}
	if code, _ := p.post(t, "/rme/poli/"+vid+"/simpan/ghpr", url.Values{}, nil); code == http.StatusSeeOther {
		t.Error("bagian GHPR pada Kunjungan Sehat harus tetap ditolak")
	}
}
