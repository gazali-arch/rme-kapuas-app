package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func kirimJSON(t *testing.T, k *klien, path, isi string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, k.srv.URL+path, strings.NewReader(isi))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Autosave", "1")
	resp, err := k.tahan.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// TestPustuLuringKunjunganRumah: kunjungan rumah yang dicatat tanpa sinyal dikirim sebagai draf; kiriman ulang tidak
// menggandakan; kiriman tidak sah ditolak; nakes menandatangani setelah catatan terkirim.
func TestPustuLuringKunjunganRumah(t *testing.T) {
	srv := testServer(t)
	pu := masuk(t, srv, "pustu1")
	if code, _, h := pu.do(t, pu.tahan, http.MethodPost, "/rme/pustu/baru", url.Values{"nama": {"Warga Luring Dummy"}, "jk": {"P"}, "nik": {"9999000000000099"},
		"tempat_lahir": {"Mantangai"}, "tgl_lahir": {"1980-05-01"}, "alamat": {"RT 02"}, "desa": {"Pulau Kaladan"}, "nama_ibu": {"Ibu Warga Luring Dummy"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("pasien baru = %d %q", code, h.Get("Location"))
	}
	if code, page, _ := pu.get(t, "/rme/pustu/luring", nil); code != http.StatusOK || !strings.Contains(page, "Kunjungan rumah tanpa sinyal") || !strings.Contains(page, `id="luring"`) {
		t.Fatalf("halaman tanpa sinyal = %d", code)
	}
	if code, js, _ := pu.get(t, "/rme/pustu/sw.js", nil); code != http.StatusOK || !strings.Contains(js, "e-pustu-v1") {
		t.Errorf("service worker = %d", code)
	}
	code, body, _ := pu.get(t, "/rme/pustu/luring/data.json", nil)
	var data DataLuringUji
	if code != http.StatusOK || json.Unmarshal([]byte(body), &data) != nil || len(data.Titik) == 0 || len(data.Alasan) == 0 {
		t.Fatalf("data tanpa sinyal = %d %s", code, body)
	}
	if strings.Contains(body, `"nik"`) || strings.Contains(body, `"alamat"`) || strings.Contains(body, `"telepon"`) || strings.Contains(body, `"no_bpjs"`) {
		t.Error("data tanpa sinyal hanya boleh memuat nama, jenis kelamin, dan umur")
	}
	pid := ""
	for _, p := range data.Pasien {
		if p.Nama == "Warga Luring Dummy" {
			pid = p.ID
		}
	}
	if pid == "" {
		t.Fatal("warga desa harus ada di daftar unduhan")
	}
	id := "11111111-2222-4333-8444-555555555555"
	waktu := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	isi := func(id, pasien string) string {
		b, _ := json.Marshal(map[string]any{"catatan": []map[string]any{{"id": id, "pasien": pasien, "titik": data.Titik[0].ID, "waktu": waktu,
			"alasan": "TINDAK_KADER", "kelompok": []string{"DEWASA"}, "kegiatan": []string{"EDUKASI"}, "hasil": "BELUM_AKSES", "tindak": "SELESAI", "catatan": "Dicatat di HP"}}})
		return string(b)
	}
	hasil := func(isiJSON string) HasilUji {
		t.Helper()
		code, body := kirimJSON(t, pu, "/rme/pustu/sinkron", isiJSON)
		var j struct {
			Hasil []HasilUji `json:"hasil"`
		}
		if code != http.StatusOK || json.Unmarshal([]byte(body), &j) != nil || len(j.Hasil) != 1 {
			t.Fatalf("sinkron = %d %s", code, body)
		}
		return j.Hasil[0]
	}
	h1 := hasil(isi(id, pid))
	if h1.Status != "tersimpan" || !strings.HasPrefix(h1.Tautan, "/rme/poli/periksa/V-") {
		t.Fatalf("kiriman pertama = %+v", h1)
	}
	if h2 := hasil(isi(id, pid)); h2.Status != "sudah" || h2.Tautan != h1.Tautan {
		t.Errorf("kiriman ulang = %+v, tidak boleh menggandakan", h2)
	}
	if h3 := hasil(isi("22222222-2222-4333-8444-555555555555", "P-9999")); h3.Status != "ditolak" {
		t.Errorf("pasien tidak dikenal = %+v", h3)
	}
	if h4 := hasil(isi("33333333-2222-4333-8444-555555555555", pid)); h4.Status != "ditolak" || !strings.Contains(h4.Pesan, "sudah terdaftar") {
		t.Errorf("kunjungan rumah kedua pada hari yang sama = %+v", h4)
	}
	if h5 := hasil(strings.Replace(isi("44444444-2222-4333-8444-555555555555", pid), "TINDAK_KADER", "TIDAK_ADA", 1)); h5.Status != "ditolak" {
		t.Errorf("alasan di luar daftar = %+v", h5)
	}
	if code, _ := kirimJSON(t, pu, "/rme/pustu/sinkron", "bukan json"); code != http.StatusBadRequest {
		t.Errorf("kiriman rusak = %d, want 400", code)
	}
	if code, _, _ := pu.do(t, pu.tahan, http.MethodPost, "/rme/pustu/sinkron", url.Values{"catatan": {"x"}}, nil); code != http.StatusUnsupportedMediaType {
		t.Errorf("kiriman berformat formulir = %d, want 415", code)
	}
	// Catatan masuk sebagai draf: terbuka dengan isian lengkap dan catatan asal tanpa sinyal, belum selesai.
	_, page, _ := pu.get(t, h1.Tautan, nil)
	if !strings.Contains(page, "Dicatat tanpa sinyal pada") || !strings.Contains(page, "Dicatat di HP") {
		t.Error("draf harus menampilkan catatan asal tanpa sinyal dan isiannya")
	}
	if code, body := pu.post(t, strings.Replace(h1.Tautan, "/periksa/", "/", 1)+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Errorf("tanda tangan draf = %d, want 303: %.200s", code, body)
	}
	// Peran lain tidak boleh memakai jalur ini.
	if code, _, _ := masuk(t, srv, "kader1").get(t, "/rme/pustu/luring/data.json", nil); code != http.StatusForbidden {
		t.Errorf("data tanpa sinyal untuk kader = %d, want 403", code)
	}
}

// DataLuringUji dan HasilUji mencerminkan JSON mode tanpa sinyal tanpa mengimpor paket pustu.
type DataLuringUji struct {
	Titik  []struct{ ID, Nama string } `json:"titik"`
	Pasien []struct{ ID, Nama string } `json:"pasien"`
	Alasan []struct{ Kode string }     `json:"alasan"`
}

type HasilUji struct {
	ID, Status, Pesan, Tautan string
}
