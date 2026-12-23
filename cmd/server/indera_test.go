package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// TestInderaLayarPeriksa: bagian registrasi mata dan telinga tampil tertutup bila kosong, tersimpan lewat HTTP, terbuka bila
// terisi, menampilkan galat per isian, dan memunculkan peringatan lunak saat pemeriksaan diselesaikan.
func TestInderaLayarPeriksa(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	_, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, `id="indera"`) {
		t.Fatal("layar pemeriksaan tanpa bagian registrasi mata dan telinga")
	}
	if strings.Contains(page, `id="indera" open`) {
		t.Error("bagian registrasi mata dan telinga kosong harus tertutup")
	}
	salah := url.Values{"indera_tio_ka": {"18"}, "indera_koreksi_axis_ka": {"181"}, "indera_dx_mata_ka": {"H26.9"}, "indera_kacamata": {"Ya"}, "indera_fungsi_alat": {"Garpu tala", "Audiometri"}}
	const galatAxis = "Lensa uji axis mata kanan: isi bilangan bulat 0 sampai 180, tanpa desimal."
	code, tolak := dok.post(t, "/rme/poli/"+vid+"/simpan/indera", salah, nil)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("simpan indera dengan isian salah = %d, harus 422", code)
	}
	for _, mau := range []string{`value="181"`, `value="18"`, `class="field-err">` + galatAxis} {
		if !strings.Contains(tolak, mau) {
			t.Errorf("halaman penolakan tanpa %q", mau)
		}
	}
	_, page, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if strings.Contains(page, `id="indera" open`) {
		t.Error("isian yang ditolak tidak boleh tersimpan")
	}
	code, auto := dok.post(t, "/rme/poli/"+vid+"/simpan/indera", salah, map[string]string{"X-Autosave": "1"})
	if code != http.StatusOK || !strings.Contains(auto, `"ok":true`) || !strings.Contains(auto, `"indera_koreksi_axis_ka":"`+galatAxis) {
		t.Fatalf("simpan otomatis indera = %d %s, harus tersimpan dengan galat per isian", code, auto)
	}
	isian := url.Values{"indera_tio_ka": {"18"}, "indera_koreksi_axis_ka": {"180"}, "indera_dx_mata_ka": {"H26.9"}, "indera_kacamata": {"Ya"}, "indera_fungsi_alat": {"Garpu tala", "Audiometri"}}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/indera", isian, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan indera = %d", code)
	}
	_, page, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, `id="indera" open`) {
		t.Error("bagian registrasi mata dan telinga terisi harus terbuka")
	}
	for _, mau := range []string{`value="18"`, `value="H26.9"`} {
		if !strings.Contains(page, mau) {
			t.Errorf("layar tanpa %q", mau)
		}
	}
	if !regexp.MustCompile(`value="Garpu tala"\s+checked`).MatchString(page) && !regexp.MustCompile(`checked>\s*Garpu tala`).MatchString(page) {
		t.Error("pilihan ganda Garpu tala tidak tercentang")
	}
	_, page = dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{}, nil)
	for _, mau := range []string{"diagnosis H26.9 (mata kanan) belum ada di daftar diagnosis pemeriksaan", "kacamata diresepkan, tetapi ukuran lensa"} {
		if !strings.Contains(page, mau) {
			t.Errorf("peringatan selesai tanpa %q", mau)
		}
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/indera", salah, nil); code != http.StatusConflict {
		t.Errorf("simpan indera setelah selesai = %d, harus 409 (terkunci)", code)
	}
}
