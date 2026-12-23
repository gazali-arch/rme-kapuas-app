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

// TestGeriatriLanjutTinjauSehatTanpaAnchorMati: peringatan geriatri lanjutan pada layar Sehat hanya menaut ke
// #geriatri_lanjut bila bagiannya dirender (layanan PTM lansia). Tanpa layanan itu, peringatan tetap tampil tanpa tautan.
func TestGeriatriLanjutTinjauSehatTanpaAnchorMati(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)
	p := masuk(t, srv, "perawat1")
	vid := daftarGeri(t, lk, "P-0004", "SEHAT|Ns. Contoh E", "Sehat")
	p.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	aksi := "/rme/poli/" + vid + "/simpan/geriatri_lanjut"
	if code, body := p.post(t, aksi, url.Values{"gl_sppb_total": {"7"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan = %d: %.200s", code, body)
	}
	const pesan = "skor SPPB sudah dicatat, tetapi interpretasinya belum dipilih"
	_, page, _ := p.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, pesan) {
		t.Fatal("peringatan geriatri tidak tampil pada layar Sehat")
	}
	if strings.Contains(page, `id="geriatri_lanjut"`) || strings.Contains(page, `href="#geriatri_lanjut"`) {
		t.Error("tanpa layanan PTM bagian tidak dirender, jadi peringatan tidak boleh menaut ke anchor yang tidak ada")
	}
	p.post(t, "/rme/poli/"+vid+"/simpan/sehat", url.Values{"layanan": {"ptm"}, "tb": {"165"}, "bb": {"62"}, "td_sis": {"120"}, "td_dia": {"80"}}, nil)
	_, page, _ = p.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, pesan) || !strings.Contains(page, `id="geriatri_lanjut"`) || !strings.Contains(page, `href="#geriatri_lanjut"`) {
		t.Error("dengan layanan PTM lansia peringatan harus menaut ke bagian yang dirender")
	}
}

// TestGeriatriLanjutAutosaveTidakMengubahLencanaFisik: galat gl_ pada simpan otomatis tampil di bawah kolomnya
// tetapi tidak membuat lencana Fisik menjadi "Periksa isian" (berbeda dari ghpr, indera, dan anthrax, yang memang ikut).
func TestGeriatriLanjutAutosaveTidakMengubahLencanaFisik(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	vid := daftarGeri(t, lk, "P-0004", "UMUM|dr. Contoh A", "Sakit")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	aksi := "/rme/poli/" + vid + "/simpan/geriatri_lanjut"
	hdr := map[string]string{"X-Autosave": "1"}
	_, bersih := dok.post(t, aksi, url.Values{"gl_minicog_total": {"2"}}, hdr)
	_, salah := dok.post(t, aksi, url.Values{"gl_minicog_total": {"9"}}, hdr)
	if !strings.Contains(salah, `"gl_minicog_total":"`) {
		t.Fatalf("galat per isian tidak ada: %s", salah)
	}
	fisik := regexp.MustCompile(`"fisik":\{[^}]*\}`)
	if a, b := fisik.FindString(bersih), fisik.FindString(salah); a == "" || a != b || strings.Contains(b, "Periksa isian") {
		t.Errorf("lencana Fisik berubah karena galat gl_: bersih %s, salah %s", a, b)
	}
}

// TestGeriatriLanjutSelesaiIsianSalah: skor tidak valid yang tersimpan lewat simpan otomatis diingatkan saat selesai.
func TestGeriatriLanjutSelesaiIsianSalah(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	vid := daftarGeri(t, lk, "P-0004", "UMUM|dr. Contoh A", "Sakit")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	isian := url.Values{"gl_sppb_total": {"99999"}, "gl_sppb_interp": {"Mobilitas normal"}}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/geriatri_lanjut", isian, map[string]string{"X-Autosave": "1"}); code != http.StatusOK {
		t.Fatalf("simpan otomatis = %d", code)
	}
	_, page := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{}, nil)
	if !strings.Contains(page, "Geriatri: ada isian yang belum benar") {
		t.Error("peringatan selesai tanpa catatan isian geriatri yang belum benar")
	}
}
